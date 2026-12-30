"""纯 CPU 宫格高级拆格与局部重绘遮罩预处理/羽化合成模块（Pillow + NumPy + OpenCV）。"""

from __future__ import annotations

import math
import os
import tempfile
from pathlib import Path
from typing import Any

import numpy as np
from PIL import Image, ImageOps

try:
    import cv2

    if hasattr(cv2, "ocl") and hasattr(cv2.ocl, "setUseOpenCL"):
        cv2.ocl.setUseOpenCL(False)
except ImportError:  # pragma: no cover - 无 OpenCV 时走纯 NumPy 降级路径
    cv2 = None  # type: ignore[assignment]

from src.config import MediaWorkerError
from src.ffmpeg_ops import _GRID_LAYOUTS, _clear_top_left_corner
from src.probe import ensure_input_file, ensure_output_parent, probe_media, run_ffmpeg

_MAX_IMAGE_SIDE = 8192


def _inward_distance(mask_bool: np.ndarray, feather_px: float) -> np.ndarray:
    """计算遮罩内部像素到最近遮罩外边界(mask==0)的欧氏距离（图像画布边缘保持不向内衰减）。"""
    if np.all(mask_bool):
        return np.full(mask_bool.shape, feather_px + 1.0, dtype=np.float32)
    pad = max(2, int(math.ceil(feather_px)) + 2)
    padded = np.pad(mask_bool.astype(np.uint8), pad, mode="edge")
    if cv2 is not None:
        dist_pad = cv2.distanceTransform(padded, cv2.DIST_L2, cv2.DIST_MASK_PRECISE)
        return dist_pad[pad:-pad, pad:-pad].astype(np.float32)

    dist = np.where(padded > 0, 1e6, 0.0).astype(np.float32)
    steps = max(2, int(math.ceil(feather_px)) + 2)
    for _ in range(steps):
        c = dist[1:-1, 1:-1]
        card = np.minimum(np.minimum(dist[:-2, 1:-1], dist[2:, 1:-1]), np.minimum(dist[1:-1, :-2], dist[1:-1, 2:])) + 1.0
        diag = np.minimum(np.minimum(dist[:-2, :-2], dist[:-2, 2:]), np.minimum(dist[2:, :-2], dist[2:, 2:])) + 1.4142135
        dist[1:-1, 1:-1] = np.minimum(c, np.minimum(card, diag))
    return dist[pad:-pad, pad:-pad]


def _numpy_idw_inpaint(roi_rgb: np.ndarray, mask_bool: np.ndarray) -> np.ndarray:
    """纯 NumPy 邻域边界逆距离加权修补（OpenCV 不可用时的跨平台降级路径）。"""
    out = roi_rgb.copy()
    h, w = mask_bool.shape
    ys, xs = np.nonzero(mask_bool)
    if ys.size == 0:
        return out
    clean = ~mask_bool
    for y, x in zip(ys.tolist(), xs.tolist()):
        samples: list[tuple[np.ndarray, float]] = []
        for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1), (1, 1), (1, -1), (-1, 1)):
            nx, ny = x + dx, y + dy
            step = 1
            while 0 <= nx < w and 0 <= ny < h:
                if clean[ny, nx]:
                    d2 = float((nx - x) ** 2 + (ny - y) ** 2)
                    samples.append((roi_rgb[ny, nx].astype(np.float32), 1.0 / max(d2, 1.0)))
                    break
                nx += dx
                ny += dy
                step += 1
                if step > max(w, h):
                    break
        if samples:
            w_sum = sum(wt for _, wt in samples)
            color = sum(px * wt for px, wt in samples) / w_sum
            out[y, x] = np.clip(np.rint(color), 0, 255).astype(np.uint8)
    return out


def _extract_components_numpy(bright: np.ndarray) -> list[tuple[int, int, int, int, int, float, float]]:
    """纯 NumPy 4-邻域连通域统计（OpenCV 不可用时的降级路径），返回 (bx, by, bw, bh, area, cx, cy)。"""
    rh, rw = bright.shape
    visited = np.zeros((rh, rw), dtype=bool)
    results: list[tuple[int, int, int, int, int, float, float]] = []
    ys, xs = np.nonzero(bright)
    for sy, sx in zip(ys.tolist(), xs.tolist()):
        if visited[sy, sx]:
            continue
        stack = [(sy, sx)]
        visited[sy, sx] = True
        min_x = max_x = sx
        min_y = max_y = sy
        sum_x = sum_y = area = 0
        while stack:
            cy, cx = stack.pop()
            area += 1
            sum_x += cx
            sum_y += cy
            min_x, max_x = min(min_x, cx), max(max_x, cx)
            min_y, max_y = min(min_y, cy), max(max_y, cy)
            for ny, nx in ((cy - 1, cx), (cy + 1, cx), (cy, cx - 1), (cy, cx + 1)):
                if 0 <= ny < rh and 0 <= nx < rw and not visited[ny, nx] and bright[ny, nx]:
                    visited[ny, nx] = True
                    stack.append((ny, nx))
        results.append((min_x, min_y, max_x - min_x + 1, max_y - min_y + 1, area, sum_x / area, sum_y / area))
    return results


def _detect_bright_corner_badge(roi_rgb: np.ndarray, cell_w: int, cell_h: int) -> tuple[float, float, float, float] | None:
    """检测左上角独立高亮度圆形镜号边界，返回 (cx, cy, rx, ry)。"""
    rh, rw = roi_rgb.shape[:2]
    c_min = roi_rgb.min(axis=2)
    c_max = roi_rgb.max(axis=2)
    bright = ((c_min >= 220) & ((c_max - c_min) <= 32)).astype(np.uint8)
    if int(bright.sum()) < 9:
        return None
    min_dim = min(cell_w, cell_h)
    if cv2 is not None:
        num, _, stats, centroids = cv2.connectedComponentsWithStats(bright, connectivity=4)
        comps = [
            (int(stats[i][0]), int(stats[i][1]), int(stats[i][2]), int(stats[i][3]), int(stats[i][4]), float(centroids[i][0]), float(centroids[i][1]))
            for i in range(1, num)
        ]
    else:
        comps = _extract_components_numpy(bright)

    for bx, by, bw, bh, area, cx, cy in comps:
        if bx + bw >= rw - 1 or by + bh >= rh - 1:
            continue
        if bw < max(4, min_dim * 0.04) or bh < max(4, min_dim * 0.04):
            continue
        if bw > rw * 0.92 or bh > rh * 0.92 or not (0.70 <= bw / max(bh, 1) <= 1.40):
            continue
        if area >= bw * bh * 0.42:
            return (cx, cy, bw * 0.5, bh * 0.5)
    return None


def _remove_corner_badge(cell: Image.Image) -> tuple[Image.Image, bool]:
    """对单格左上角约 12%x12% 圆形镜号区域执行邻域纹理修补与软掩码平滑擦除，避免破坏画面主体。"""
    rgb = np.array(cell.convert("RGB"), dtype=np.uint8)
    h, w = rgb.shape[:2]
    if w < 16 or h < 16:
        return cell, False

    bw = max(6.0, w * 0.125)
    bh = max(6.0, h * 0.125)
    det_w = min(w, max(12, int(round(max(w * 0.15, min(w, h) * 0.17)))))
    det_h = min(h, max(12, int(round(max(h * 0.15, min(w, h) * 0.17)))))
    work_w = min(w, max(det_w + 16, int(round(w * 0.25))))
    work_h = min(h, max(det_h + 16, int(round(h * 0.25))))

    yy, xx = np.mgrid[0:work_h, 0:work_w].astype(np.float32)
    hx, hy = bw * 0.5, bh * 0.5
    dx = np.maximum(0.0, xx - hx) / max(hx, 1.0)
    dy = np.maximum(0.0, yy - hy) / max(hy, 1.0)
    corner_dist = np.sqrt(dx * dx + dy * dy)

    detected = _detect_bright_corner_badge(rgb[:det_h, :det_w], w, h)
    if detected is not None:
        cx, cy, rx, ry = detected
        rx_pad, ry_pad = max(rx + 2.5, 3.0), max(ry + 2.5, 3.0)
        det_dist = np.sqrt(((xx - cx) / rx_pad) ** 2 + ((yy - cy) / ry_pad) ** 2)
        badge_dist = np.minimum(corner_dist, det_dist)
    else:
        badge_dist = corner_dist

    hard_mask = badge_dist <= 1.0
    if not np.any(hard_mask):
        return cell, False

    # 仅在遮罩边界内侧做 0.80 -> 1.0 软过渡，遮罩外 100% 保持原像素不变
    t = np.clip((1.0 - badge_dist) / 0.20, 0.0, 1.0)
    soft_alpha = np.where(hard_mask, t * t * (3.0 - 2.0 * t), 0.0).astype(np.float32)

    roi = rgb[:work_h, :work_w]
    if cv2 is not None:
        inpaint_rad = max(3, int(round(min(bw, bh) * 0.25)))
        repaired_roi = cv2.inpaint(roi, hard_mask.astype(np.uint8) * 255, inpaint_rad, cv2.INPAINT_TELEA)
    else:
        repaired_roi = _numpy_idw_inpaint(roi, hard_mask)

    a = soft_alpha[:, :, None]
    blended = np.rint(roi.astype(np.float32) * (1.0 - a) + repaired_roi.astype(np.float32) * a)
    out = rgb.copy()
    out[:work_h, :work_w] = np.clip(blended, 0, 255).astype(np.uint8)
    return Image.fromarray(out, mode="RGB"), True


def _load_and_validate_mask(original_path: str, mask_path: str) -> tuple[Image.Image, np.ndarray]:
    """校验原图与 PNG Alpha 遮罩存在性、尺寸上限(<=8192)、宽高一致及含 alpha > 0 有效区。"""
    ensure_input_file(original_path, "原图文件")
    ensure_input_file(mask_path, "遮罩 PNG 文件")

    try:
        with Image.open(original_path) as raw_orig:
            orig_img = ImageOps.exif_transpose(raw_orig)
            orig_img.load()
    except Exception as exc:
        raise MediaWorkerError(f"无法解析原图 {original_path}: {exc}", status_code=400, error_code="INVALID_IMAGE") from exc

    ow, oh = orig_img.size
    if ow <= 0 or oh <= 0 or ow > _MAX_IMAGE_SIDE or oh > _MAX_IMAGE_SIDE:
        raise MediaWorkerError(f"原图尺寸无效或超限 (<=8192): {ow}x{oh}", status_code=400, error_code="INVALID_IMAGE_SIZE")

    try:
        with Image.open(mask_path) as raw_mask:
            fmt = (raw_mask.format or "").upper()
            if fmt != "PNG":
                raise MediaWorkerError(f"遮罩必须为 PNG 格式，实际为: {fmt or 'UNKNOWN'}", status_code=400, error_code="INVALID_MASK_FORMAT")
            has_alpha = raw_mask.mode in {"RGBA", "LA", "PA"} or (raw_mask.mode == "P" and "transparency" in raw_mask.info)
            if not has_alpha:
                raise MediaWorkerError("遮罩 PNG 必须包含 Alpha 通道", status_code=400, error_code="MASK_NO_ALPHA")
            mw, mh = raw_mask.size
            if mw <= 0 or mh <= 0 or mw > _MAX_IMAGE_SIDE or mh > _MAX_IMAGE_SIDE:
                raise MediaWorkerError(f"遮罩尺寸无效或超限 (<=8192): {mw}x{mh}", status_code=400, error_code="INVALID_MASK_SIZE")
            if (mw, mh) != (ow, oh):
                raise MediaWorkerError(
                    f"遮罩尺寸 ({mw}x{mh}) 必须与原图 ({ow}x{oh}) 完全一致",
                    status_code=400,
                    error_code="MASK_SIZE_MISMATCH",
                )
            alpha = np.array(raw_mask.convert("RGBA").getchannel("A"), dtype=np.uint8)
    except MediaWorkerError:
        raise
    except Exception as exc:
        raise MediaWorkerError(f"无法解析遮罩 PNG {mask_path}: {exc}", status_code=400, error_code="INVALID_MASK") from exc

    if int(np.count_nonzero(alpha > 0)) == 0:
        raise MediaWorkerError("遮罩不包含任何 alpha > 0 的待重绘区域", status_code=400, error_code="EMPTY_MASK")
    return orig_img, alpha


def split_grid_advanced(
    input_path: str,
    output_dir: str,
    grid_count: int = 9,
    cols: int | None = None,
    rows: int | None = None,
    crop_margin: float = 0.0,
    trim_percent: float = 0.0,
    trim_top_percent: float | None = None,
    trim_bottom_percent: float | None = None,
    clear_corner_ratio: float = 0.0,
    remove_corner_badge: bool = False,
    image_format: str = "png",
    time_sec: float = 0.0,
) -> dict[str, Any]:
    """增强版 6/9/18/25 宫格拆格：支持上下比例裁边(trim_percent)与左上角圆形镜号平滑擦除。"""
    meta = probe_media(input_path)
    out_dir = Path(output_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    if cols and rows:
        grid_cols, grid_rows = cols, rows
    elif grid_count in _GRID_LAYOUTS:
        grid_cols, grid_rows = _GRID_LAYOUTS[grid_count]
    else:
        raise MediaWorkerError(f"不支持的宫格数量: {grid_count}，仅支持 6/9/18/25 或指定 cols/rows", status_code=400)

    top_trim = trim_percent if trim_top_percent is None else trim_top_percent
    bot_trim = trim_percent if trim_bottom_percent is None else trim_bottom_percent
    if not (0.0 <= crop_margin <= 0.30) or not (0.0 <= top_trim <= 0.30) or not (0.0 <= bot_trim <= 0.30):
        raise MediaWorkerError("crop_margin 与 trim_percent 必须在 0.0~0.30 之间", status_code=400)
    if not (0.0 <= clear_corner_ratio <= 0.35):
        raise MediaWorkerError("clear_corner_ratio 必须在 0.0~0.35 之间", status_code=400)

    tmp_frame: Path | None = None
    src_path = Path(input_path)
    if meta["media_type"] != "image":
        with tempfile.NamedTemporaryFile(suffix=".png", delete=False) as tmp:
            tmp_frame = Path(tmp.name)
        run_ffmpeg(["-ss", f"{max(0.0, time_sec):.3f}", "-i", input_path, "-frames:v", "1", str(tmp_frame)])
        src_path = tmp_frame

    ext = "jpg" if image_format.lower() in {"jpg", "jpeg"} else "png"
    frames: list[dict[str, Any]] = []
    badges_removed = 0
    try:
        with Image.open(src_path) as raw_img:
            img = ImageOps.exif_transpose(raw_img).convert("RGB")
            cell_w = img.width / grid_cols
            cell_h = img.height / grid_rows
            idx = 0
            for r in range(grid_rows):
                for c in range(grid_cols):
                    idx += 1
                    x0, y0 = int(round(c * cell_w)), int(round(r * cell_h))
                    x1, y1 = int(round((c + 1) * cell_w)), int(round((r + 1) * cell_h))
                    cw, ch = x1 - x0, y1 - y0
                    mx = int(round(cw * crop_margin))
                    my = int(round(ch * crop_margin))
                    top_px = my + int(round(ch * top_trim))
                    bot_px = my + int(round(ch * bot_trim))
                    cx0 = min(x1 - 2, x0 + mx)
                    cx1 = max(cx0 + 2, x1 - mx)
                    cy0 = min(y1 - 2, y0 + top_px)
                    cy1 = max(cy0 + 2, y1 - bot_px)
                    cell = img.crop((cx0, cy0, cx1, cy1))
                    badge_removed = False
                    if remove_corner_badge:
                        cell, badge_removed = _remove_corner_badge(cell)
                        if badge_removed:
                            badges_removed += 1
                    elif clear_corner_ratio > 0:
                        cell = _clear_top_left_corner(cell, clear_corner_ratio)
                        badge_removed = True
                        badges_removed += 1
                    fp = out_dir / f"cell_{idx:02d}.{ext}"
                    cell.save(fp, format="JPEG" if ext == "jpg" else "PNG", quality=92)
                    frames.append({
                        "index": idx, "row": r, "col": c, "path": str(fp),
                        "width": cell.width, "height": cell.height, "badge_removed": badge_removed,
                    })
    finally:
        if tmp_frame:
            tmp_frame.unlink(missing_ok=True)
    return {
        "mode": "grid_split",
        "cols": grid_cols,
        "rows": grid_rows,
        "count": len(frames),
        "trim_percent": round(trim_percent, 4),
        "trim_top_percent": round(top_trim, 4),
        "trim_bottom_percent": round(bot_trim, 4),
        "remove_corner_badge": remove_corner_badge,
        "badges_removed_count": badges_removed,
        "frames": frames,
    }


def prepare_inpaint_input(
    original_path: str,
    mask_path: str,
    output_path: str,
    fill_mode: str = "gray",
) -> dict[str, Any]:
    """校验原图与 PNG Alpha 遮罩，擦除遮罩内(alpha>0)像素生成待重绘输入 PNG。"""
    orig_img, alpha = _load_and_validate_mask(original_path, mask_path)
    out_p = ensure_output_parent(output_path)
    mask_bool = alpha > 0
    masked_pixels = int(np.count_nonzero(mask_bool))
    total_pixels = int(alpha.size)
    fill_rgb_map = {"gray": (192, 192, 192), "white": (255, 255, 255), "black": (0, 0, 0), "transparent": (192, 192, 192)}
    if fill_mode not in fill_rgb_map:
        raise MediaWorkerError(f"不支持的 fill_mode: {fill_mode}", status_code=400, error_code="INVALID_FILL_MODE")
    fill_rgb = fill_rgb_map[fill_mode]

    if fill_mode == "transparent":
        rgba = np.array(orig_img.convert("RGBA"), dtype=np.uint8)
        out_rgba = rgba.copy()
        a_norm = (alpha.astype(np.float32) / 255.0)[:, :, None]
        erased_rgb = np.rint(rgba[:, :, :3].astype(np.float32) * (1.0 - a_norm) + np.array(fill_rgb, dtype=np.float32) * a_norm)
        out_rgba[mask_bool, :3] = np.clip(erased_rgb[mask_bool], 0, 255).astype(np.uint8)
        out_rgba[mask_bool, 3] = np.clip(rgba[mask_bool, 3].astype(np.int32) - alpha[mask_bool].astype(np.int32), 0, 255).astype(np.uint8)
        Image.fromarray(out_rgba, mode="RGBA").save(out_p, format="PNG")
    else:
        has_orig_alpha = orig_img.mode in {"RGBA", "LA", "PA"} or (orig_img.mode == "P" and "transparency" in orig_img.info)
        if has_orig_alpha:
            out_arr = np.array(orig_img.convert("RGBA"), dtype=np.uint8)
            rgb_view = out_arr[:, :, :3]
        else:
            out_arr = np.array(orig_img.convert("RGB"), dtype=np.uint8)
            rgb_view = out_arr
        m = (alpha[mask_bool].astype(np.float32) / 255.0)[:, None]
        filled = np.rint(rgb_view[mask_bool].astype(np.float32) * (1.0 - m) + np.array(fill_rgb, dtype=np.float32) * m)
        rgb_view[mask_bool] = np.clip(filled, 0, 255).astype(np.uint8)
        Image.fromarray(out_arr, mode="RGBA" if has_orig_alpha else "RGB").save(out_p, format="PNG")

    return {
        "output_path": str(out_p),
        "width": orig_img.width,
        "height": orig_img.height,
        "fill_mode": fill_mode,
        "fill_rgb": list(fill_rgb),
        "masked_pixels": masked_pixels,
        "total_pixels": total_pixels,
        "mask_ratio": round(masked_pixels / max(total_pixels, 1), 6),
        "size_bytes": os.path.getsize(out_p),
    }


def composite_inpaint_output(
    original_path: str,
    edited_path: str,
    mask_path: str,
    output_path: str,
    feather_px: float = 6.0,
    min_mad: float = 2.5,
) -> dict[str, Any]:
    """计算遮罩区 MAE/MAD 像素变化率(低变化拦截)，并将遮罩外 100% 保原图、遮罩边界羽化融合写出 PNG。"""
    if feather_px < 0.0 or feather_px > 64.0:
        raise MediaWorkerError("feather_px 必须在 0.0~64.0 之间", status_code=400, error_code="INVALID_FEATHER")
    if min_mad < 0.0 or min_mad > 255.0:
        raise MediaWorkerError("min_mad 必须在 0.0~255.0 之间", status_code=400, error_code="INVALID_THRESHOLD")

    orig_img, alpha = _load_and_validate_mask(original_path, mask_path)
    ensure_input_file(edited_path, "重绘输出图文件")
    out_p = ensure_output_parent(output_path)

    try:
        with Image.open(edited_path) as raw_edited:
            edited_img = ImageOps.exif_transpose(raw_edited)
            edited_img.load()
    except Exception as exc:
        raise MediaWorkerError(f"无法解析重绘输出图 {edited_path}: {exc}", status_code=400, error_code="INVALID_EDITED_IMAGE") from exc

    ew, eh = edited_img.size
    if ew <= 0 or eh <= 0 or ew > _MAX_IMAGE_SIDE or eh > _MAX_IMAGE_SIDE:
        raise MediaWorkerError(f"重绘输出图尺寸无效或超限 (<=8192): {ew}x{eh}", status_code=400, error_code="INVALID_EDITED_SIZE")

    edited_resized = edited_img.size != orig_img.size
    if edited_resized:
        edited_img = edited_img.resize(orig_img.size, Image.Resampling.LANCZOS)

    has_orig_alpha = orig_img.mode in {"RGBA", "LA", "PA"} or (orig_img.mode == "P" and "transparency" in orig_img.info)
    if has_orig_alpha:
        out_arr = np.array(orig_img.convert("RGBA"), dtype=np.uint8)
        orig_rgb = out_arr[:, :, :3]
    else:
        out_arr = np.array(orig_img.convert("RGB"), dtype=np.uint8)
        orig_rgb = out_arr
    edited_rgb = np.array(edited_img.convert("RGB"), dtype=np.uint8)

    mask_bool = alpha > 0
    masked_pixels = int(np.count_nonzero(mask_bool))
    total_pixels = int(alpha.size)

    diff = np.abs(orig_rgb[mask_bool].astype(np.float32) - edited_rgb[mask_bool].astype(np.float32))
    mad = float(diff.mean())
    per_pixel_diff = diff.mean(axis=1)
    changed_fraction = float((per_pixel_diff > 12.0).mean())
    low_change = bool(mad < float(min_mad))

    base_alpha = alpha.astype(np.float32) / 255.0
    if feather_px > 0.0:
        dist = _inward_distance(mask_bool, feather_px)
        t = np.clip(dist / float(feather_px), 0.0, 1.0)
        ramp = t * t * (3.0 - 2.0 * t)
        blend_alpha = np.where(mask_bool, base_alpha * ramp, 0.0).astype(np.float32)
    else:
        blend_alpha = np.where(mask_bool, base_alpha, 0.0).astype(np.float32)

    # 仅更新遮罩内像素；遮罩外(alpha == 0)完全不触碰，保证 100% 原图像素无损一致
    a = blend_alpha[mask_bool, None]
    blended = np.rint(
        orig_rgb[mask_bool].astype(np.float32) * (1.0 - a)
        + edited_rgb[mask_bool].astype(np.float32) * a
    )
    if has_orig_alpha:
        out_arr[mask_bool, :3] = np.clip(blended, 0, 255).astype(np.uint8)
        Image.fromarray(out_arr, mode="RGBA").save(out_p, format="PNG")
    else:
        out_arr[mask_bool] = np.clip(blended, 0, 255).astype(np.uint8)
        Image.fromarray(out_arr, mode="RGB").save(out_p, format="PNG")

    return {
        "output_path": str(out_p),
        "width": orig_img.width,
        "height": orig_img.height,
        "feather_px": float(feather_px),
        "min_mad": float(min_mad),
        "mad": round(mad, 4),
        "mae": round(mad, 4),
        "low_change": low_change,
        "changed_fraction": round(changed_fraction, 4),
        "masked_pixels": masked_pixels,
        "total_pixels": total_pixels,
        "edited_resized": edited_resized,
        "size_bytes": os.path.getsize(out_p),
    }
