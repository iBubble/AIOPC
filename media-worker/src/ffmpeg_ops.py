"""缩略图生成、视频均匀/关键帧抽帧与 6/9/18/25 宫格分镜拆格模块。"""

from __future__ import annotations

import os
import tempfile
from pathlib import Path
from typing import Any

import numpy as np
from PIL import Image, ImageFilter, ImageOps

from src.config import MediaWorkerError
from src.probe import ensure_input_file, ensure_output_parent, probe_media, run_ffmpeg

_GRID_LAYOUTS: dict[int, tuple[int, int]] = {
    6: (3, 2),
    9: (3, 3),
    18: (6, 3),
    25: (5, 5),
}


def _save_resized_image(
    src_img: Image.Image,
    output_path: Path,
    max_width: int,
    max_height: int,
    fmt: str | None = None,
    quality: int = 88,
) -> dict[str, Any]:
    """保持纵横比缩放图像并输出为 JPEG 或 PNG。"""
    img = ImageOps.exif_transpose(src_img)
    img.thumbnail((max_width, max_height), Image.Resampling.LANCZOS)
    ext = (fmt or output_path.suffix.lstrip(".") or "jpg").lower()
    if ext in {"jpg", "jpeg"}:
        out_img = img.convert("RGB")
        out_img.save(output_path, format="JPEG", quality=quality, optimize=True)
        out_fmt = "jpeg"
    elif ext == "png":
        out_img = img.convert("RGBA") if img.mode in {"RGBA", "LA"} else img.convert("RGB")
        out_img.save(output_path, format="PNG", optimize=True)
        out_fmt = "png"
    else:
        raise MediaWorkerError(f"不支持的缩略图输出格式: {ext}", status_code=400, error_code="INVALID_FORMAT")
    return {
        "output_path": str(output_path),
        "width": out_img.width,
        "height": out_img.height,
        "format": out_fmt,
        "size_bytes": os.path.getsize(output_path),
    }


def generate_thumbnail(
    input_path: str,
    output_path: str,
    time_sec: float = 0.0,
    max_width: int = 640,
    max_height: int = 640,
    fmt: str | None = None,
    quality: int = 88,
) -> dict[str, Any]:
    """抽取视频指定时间点或静态图片的等比缩略图。"""
    meta = probe_media(input_path)
    out = ensure_output_parent(output_path)
    if meta["media_type"] == "image":
        with Image.open(input_path) as img:
            res = _save_resized_image(img, out, max_width, max_height, fmt=fmt, quality=quality)
            res["time_sec"] = 0.0
            return res
    if not meta["has_video"]:
        raise MediaWorkerError("纯音频文件无法生成视频缩略图", status_code=400, error_code="NO_VIDEO_STREAM")

    duration = float(meta["duration_sec"] or 0.0)
    clamped_t = max(0.0, min(time_sec, max(0.0, duration - 0.05))) if duration > 0 else max(0.0, time_sec)
    with tempfile.NamedTemporaryFile(suffix=".png", delete=False) as tmp:
        tmp_png = Path(tmp.name)
    try:
        run_ffmpeg(["-ss", f"{clamped_t:.3f}", "-i", input_path, "-frames:v", "1", str(tmp_png)])
        if not tmp_png.is_file() or tmp_png.stat().st_size == 0:
            run_ffmpeg(["-i", input_path, "-frames:v", "1", str(tmp_png)])
        with Image.open(tmp_png) as img:
            res = _save_resized_image(img, out, max_width, max_height, fmt=fmt, quality=quality)
            res["time_sec"] = round(clamped_t, 3)
            return res
    finally:
        tmp_png.unlink(missing_ok=True)


def _clear_top_left_corner(cell: Image.Image, ratio: float) -> Image.Image:
    """使用相邻背景平滑采样清除宫格分镜左上角镜号标识区域。"""
    if ratio <= 0:
        return cell
    w, h = cell.size
    cw = max(1, min(int(w * ratio), w - 2))
    ch = max(1, min(int(h * ratio), h - 2))
    arr = np.array(cell.convert("RGB"), dtype=np.uint8)
    right_strip = arr[:ch, cw : min(w, cw + max(4, cw // 3))]
    bottom_strip = arr[ch : min(h, ch + max(4, ch // 3)), :cw]
    samples = []
    if right_strip.size:
        samples.append(right_strip.reshape(-1, 3))
    if bottom_strip.size:
        samples.append(bottom_strip.reshape(-1, 3))
    fill_rgb = np.median(np.concatenate(samples, axis=0), axis=0).astype(np.uint8) if samples else np.array([128, 128, 128], dtype=np.uint8)
    arr[:ch, :cw] = fill_rgb
    cleaned = Image.fromarray(arr, mode="RGB")
    # 对接缝边界做轻量羽化，减少突兀感
    patch = cleaned.crop((0, 0, min(w, cw + 4), min(h, ch + 4))).filter(ImageFilter.GaussianBlur(radius=1.5))
    cleaned.paste(patch, (0, 0))
    return cleaned


def split_grid_image(
    input_path: str,
    output_dir: str,
    grid_count: int = 9,
    cols: int | None = None,
    rows: int | None = None,
    crop_margin: float = 0.0,
    clear_corner_ratio: float = 0.0,
    image_format: str = "png",
    time_sec: float = 0.0,
) -> dict[str, Any]:
    """将 6/9/18/25 宫格分镜图（或视频首帧）自动拆格、裁边并可选清除左上角镜号。"""
    meta = probe_media(input_path)
    out_dir = Path(output_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    if cols and rows:
        grid_cols, grid_rows = cols, rows
    elif grid_count in _GRID_LAYOUTS:
        grid_cols, grid_rows = _GRID_LAYOUTS[grid_count]
    else:
        raise MediaWorkerError(f"不支持的宫格数量: {grid_count}，仅支持 6/9/18/25 或指定 cols/rows", status_code=400)
    if not (0.0 <= crop_margin <= 0.30):
        raise MediaWorkerError("crop_margin 必须在 0.0~0.30 之间", status_code=400)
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
                    mx = int(round((x1 - x0) * crop_margin))
                    my = int(round((y1 - y0) * crop_margin))
                    crop_box = (x0 + mx, y0 + my, max(x0 + mx + 2, x1 - mx), max(y0 + my + 2, y1 - my))
                    cell = img.crop(crop_box)
                    if clear_corner_ratio > 0:
                        cell = _clear_top_left_corner(cell, clear_corner_ratio)
                    fp = out_dir / f"cell_{idx:02d}.{ext}"
                    cell.save(fp, format="JPEG" if ext == "jpg" else "PNG", quality=92)
                    frames.append({"index": idx, "row": r, "col": c, "path": str(fp), "width": cell.width, "height": cell.height})
    finally:
        if tmp_frame:
            tmp_frame.unlink(missing_ok=True)
    return {"mode": "grid_split", "cols": grid_cols, "rows": grid_rows, "count": len(frames), "frames": frames}


def extract_video_frames(
    input_path: str,
    output_dir: str,
    mode: str = "uniform",
    max_frames: int = 8,
    interval_sec: float | None = None,
    image_format: str = "jpg",
) -> dict[str, Any]:
    """从视频按均匀间隔或关键帧（I帧）抽取静态帧清单。"""
    meta = probe_media(input_path)
    if not meta["has_video"]:
        raise MediaWorkerError("输入文件不含视频流", status_code=400, error_code="NO_VIDEO_STREAM")
    out_dir = Path(output_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    ext = "png" if image_format.lower() == "png" else "jpg"
    duration = max(0.1, float(meta["duration_sec"] or 0.1))
    frames: list[dict[str, Any]] = []

    if mode == "keyframe":
        pattern = str(out_dir / f"keyframe_%04d.{ext}")
        run_ffmpeg(["-i", input_path, "-vf", "select=eq(pict_type\\,I)", "-vsync", "vfr", "-frames:v", str(max_frames), pattern])
        files = sorted(out_dir.glob(f"keyframe_*.{ext}"))
        if not files:
            fallback = out_dir / f"keyframe_0001.{ext}"
            run_ffmpeg(["-i", input_path, "-frames:v", "1", str(fallback)])
            files = [fallback]
        step = duration / max(1, len(files))
        for i, fp in enumerate(files):
            with Image.open(fp) as im:
                frames.append({"index": i + 1, "timestamp_sec": round(i * step, 3), "path": str(fp), "width": im.width, "height": im.height})
        return {"mode": "keyframe", "count": len(frames), "frames": frames}

    # 均匀抽帧模式
    if interval_sec and interval_sec > 0:
        timestamps = [round(t, 3) for t in np.arange(0.0, duration, interval_sec).tolist()][:max_frames]
    else:
        n = max(1, max_frames)
        timestamps = [round((i + 0.5) * duration / n, 3) for i in range(n)] if n > 1 else [round(duration * 0.5, 3)]
    for i, ts in enumerate(timestamps, start=1):
        clamped = min(ts, max(0.0, duration - 0.05))
        fp = out_dir / f"frame_{i:04d}.{ext}"
        run_ffmpeg(["-ss", f"{clamped:.3f}", "-i", input_path, "-frames:v", "1", str(fp)])
        with Image.open(fp) as im:
            frames.append({"index": i, "timestamp_sec": round(clamped, 3), "path": str(fp), "width": im.width, "height": im.height})
    return {"mode": "uniform", "count": len(frames), "frames": frames}
