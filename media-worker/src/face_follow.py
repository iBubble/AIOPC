"""基于 OpenCV Haar 人脸检测与显著性兜底的智能追踪构图与双人分屏模块（纯 CPU）。"""

from __future__ import annotations

import logging
import math
import os
import subprocess
from pathlib import Path
from typing import Any

import cv2
import numpy as np

from src.media_env import resolve_ffmpeg

logger = logging.getLogger("opc.media_worker.face_follow")

_CASCADE_CACHE: list[Any] | None = None
_YUNET_CACHE: tuple[str, Any] | None = None


def _resolve_yunet_path() -> Path | None:
    """解析 YuNet 人脸检测 ONNX 模型路径：OPC_YUNET_MODEL_PATH 优先，默认 assets/models。"""
    env_p = os.getenv("OPC_YUNET_MODEL_PATH", "").strip()
    if env_p:
        p = Path(env_p)
        return p if p.is_file() else None
    default_p = Path(__file__).resolve().parent.parent / "assets" / "models" / "face_detection_yunet_2023mar.onnx"
    return default_p if default_p.is_file() else None


def _load_yunet() -> Any | None:
    """懒加载 OpenCV FaceDetectorYN（YuNet ONNX，MIT），不支持时回退 None。"""
    global _YUNET_CACHE
    yunet_cls = getattr(cv2, "FaceDetectorYN", None)
    model_path = _resolve_yunet_path()
    if yunet_cls is None or model_path is None:
        return None
    key = str(model_path)
    if _YUNET_CACHE is not None and _YUNET_CACHE[0] == key:
        return _YUNET_CACHE[1]
    try:
        det = yunet_cls.create(key, "", (320, 320), 0.55, 0.3, 10)
        _YUNET_CACHE = (key, det)
        return det
    except Exception as exc:
        logger.warning("YuNet 模型加载失败，将降级 Haar/显著性追踪: %s", exc)
        return None


def _detect_faces_yunet(bgr: np.ndarray) -> list[tuple[int, int, int, int, float]]:
    """使用 YuNet ONNX 检测人脸边界框及 5 关键点（眼鼻加权纵向构图焦点）。"""
    det = _load_yunet()
    if det is None or bgr.size == 0:
        return []
    h, w = bgr.shape[:2]
    try:
        det.setInputSize((w, h))
        _, faces = det.detect(bgr)
    except Exception:
        return []
    if faces is None or len(faces) == 0:
        return []
    out: list[tuple[int, int, int, int, float]] = []
    for row in faces:
        bx = int(round(float(row[0])))
        by = int(round(float(row[1])))
        bw = int(round(float(row[2])))
        bh = int(round(float(row[3])))
        if bw <= 4 or bh <= 4:
            continue
        eye_y = (float(row[5]) + float(row[7])) * 0.5
        nose_y = float(row[9])
        cand_y = 0.45 * eye_y + 0.55 * nose_y
        if by <= cand_y <= by + bh:
            focus_y_norm = cand_y / max(h, 1)
        else:
            focus_y_norm = (by + bh * 0.55) / max(h, 1)
        out.append((bx, by, bw, bh, max(0.08, min(0.92, focus_y_norm))))
    return out


def _even(val: int) -> int:
    return max(2, int(round(val / 2.0)) * 2)


def _even_ceil(val: float) -> int:
    v = max(2, int(math.ceil(val)))
    return v if v % 2 == 0 else v + 1


def _load_cascades() -> list[Any]:
    """懒加载 OpenCV 人脸 Haar 分类器；无 objdetect 模块（如 headless 5.1.0）时平滑回退显著性追踪。"""
    global _CASCADE_CACHE
    cascade_cls = getattr(cv2, "CascadeClassifier", None)
    if cascade_cls is None:
        return []
    if _CASCADE_CACHE is not None:
        return _CASCADE_CACHE
    cascades: list[Any] = []
    data_dir = getattr(getattr(cv2, "data", None), "haarcascades", "") or ""
    if data_dir:
        names = (
            "haarcascade_frontalface_default.xml",
            "haarcascade_frontalface_alt2.xml",
            "haarcascade_profileface.xml",
        )
        for fname in names:
            try:
                clf = cascade_cls(data_dir + fname)
                if clf is not None and not clf.empty():
                    cascades.append(clf)
            except Exception:
                continue
    _CASCADE_CACHE = cascades
    return cascades


def _detect_faces(gray: np.ndarray) -> list[tuple[int, int, int, int]]:
    """依次尝试正面及侧脸级联分类器检测人脸边界框。"""
    h, w = gray.shape[:2]
    min_side = max(18, int(min(h, w) * 0.06))
    for clf in _load_cascades():
        try:
            faces = clf.detectMultiScale(
                gray,
                scaleFactor=1.1,
                minNeighbors=4,
                minSize=(min_side, min_side),
            )
        except Exception:
            continue
        if len(faces) > 0:
            return [(int(x), int(y), int(fw), int(fh)) for (x, y, fw, fh) in faces]
    return []


def _detect_saliency_center(
    bgr: np.ndarray, x_start: int = 0, x_end: int | None = None
) -> tuple[float, float]:
    """无人脸时的梯度+边缘色彩显著性加权中心兜底，平坦画面回退构图中心。"""
    h, w = bgr.shape[:2]
    x1 = max(x_start + 1, min(w, x_end if x_end is not None else w))
    roi = bgr[:, x_start:x1]
    if roi.size == 0:
        return (x_start + x1) * 0.5 / max(w, 1), 0.45

    f = roi.astype(np.float32) / 255.0
    gray = 0.114 * f[:, :, 0] + 0.587 * f[:, :, 1] + 0.299 * f[:, :, 2]
    gx = cv2.Sobel(gray, cv2.CV_32F, 1, 0, ksize=3)
    gy = cv2.Sobel(gray, cv2.CV_32F, 0, 1, ksize=3)
    grad = np.hypot(gx, gy)

    border = np.concatenate([f[0, :, :], f[-1, :, :], f[:, 0, :], f[:, -1, :]], axis=0)
    bg_col = np.median(border, axis=0)
    col_diff = np.linalg.norm(f - bg_col[None, None, :], axis=2)

    sal = np.clip(grad * 0.65 + col_diff * 0.85, 0.0, 2.0)
    if float(sal.max()) < 0.06 or float(sal.sum()) < 1.0:
        return (x_start + x1) * 0.5 / max(w, 1), 0.45

    sal = np.power(sal, 1.5)
    rh, rw = sal.shape
    ys, xs = np.mgrid[0:rh, 0:rw]
    total = float(sal.sum())
    cx_local = float((sal * xs).sum() / total)
    cy_local = float((sal * ys).sum() / total)
    cx_norm = (x_start + cx_local) / max(w, 1)
    cy_norm = cy_local / max(h, 1)
    return max(0.05, min(0.95, cx_norm)), max(0.08, min(0.92, cy_norm))


def _ema_deadzone_step(
    prev_x: float | None,
    prev_y: float | None,
    raw_x: float,
    raw_y: float,
    alpha: float,
    deadzone: float,
) -> tuple[float, float]:
    """死区抑制微抖 + 指数移动平均（EMA）平滑构图中心。"""
    if prev_x is None or prev_y is None:
        return raw_x, raw_y
    dx = raw_x - prev_x
    dy = raw_y - prev_y
    if abs(dx) < deadzone and abs(dy) < deadzone:
        return prev_x, prev_y
    eff_x = prev_x if abs(dx) < deadzone else (alpha * raw_x + (1.0 - alpha) * prev_x)
    eff_y = prev_y if abs(dy) < deadzone else (alpha * raw_y + (1.0 - alpha) * prev_y)
    return max(0.05, min(0.95, eff_x)), max(0.08, min(0.92, eff_y))


def _sample_segment_frames(
    input_path: str,
    start_sec: float,
    duration_sec: float,
    src_w: int,
    src_h: int,
    sample_fps: float = 5.0,
) -> list[tuple[float, np.ndarray]]:
    """使用 FFmpeg 流式抽样片段低分帧（宽度 <= 320px），兼顾速度与低内存。"""
    an_w = _even(min(320, max(96, src_w)))
    an_h = _even(max(72, int(round(src_h * (an_w / max(src_w, 1))))))
    eff_fps = max(1.0, min(float(sample_fps), 15.0))
    frame_bytes = an_w * an_h * 3
    ffmpeg_bin = resolve_ffmpeg()
    cmd = [
        ffmpeg_bin,
        "-hide_banner",
        "-loglevel",
        "error",
        "-ss",
        f"{max(0.0, start_sec):.3f}",
        "-t",
        f"{max(0.1, duration_sec):.3f}",
        "-i",
        input_path,
        "-vf",
        f"fps={eff_fps:.3f},scale={an_w}:{an_h}:flags=fast_bilinear",
        "-f",
        "rawvideo",
        "-pix_fmt",
        "bgr24",
        "pipe:1",
    ]
    frames: list[tuple[float, np.ndarray]] = []
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    assert proc.stdout is not None
    idx = 0
    try:
        while idx < 300:
            raw = proc.stdout.read(frame_bytes)
            if len(raw) < frame_bytes:
                break
            bgr = np.frombuffer(raw, dtype=np.uint8).reshape((an_h, an_w, 3)).copy()
            frames.append((round(idx / eff_fps, 3), bgr))
            idx += 1
    finally:
        proc.stdout.close()
        if proc.stderr:
            proc.stderr.close()
        proc.wait(timeout=30)
    return frames


def track_subject_centers(
    input_path: str,
    start_sec: float,
    duration_sec: float,
    src_w: int,
    src_h: int,
    sample_fps: float = 5.0,
    smoothing: float = 0.28,
    deadzone: float = 0.025,
    dual: bool = False,
) -> dict[str, Any]:
    """计算单主体或双主体（dual_split）归一化平滑追踪轨迹。"""
    sampled = _sample_segment_frames(input_path, start_sec, duration_sec, src_w, src_h, sample_fps)
    if not sampled:
        base_pt = {"time_sec": 0.0, "x_norm": 0.5, "y_norm": 0.45, "source": "center"}
        return {
            "samples": [base_pt],
            "dual_samples": [{"time_sec": 0.0, "left": (0.28, 0.45), "right": (0.72, 0.45), "source": "center"}],
            "detection_ratio": 0.0,
            "sample_count": 0,
        }

    alpha = max(0.05, min(float(smoothing), 1.0))
    dz = max(0.0, min(float(deadzone), 0.25))
    sx: float | None = None
    sy: float | None = None
    lx: float | None = None
    ly: float | None = None
    rx: float | None = None
    ry: float | None = None
    face_hits = 0
    yunet_hits = 0
    haar_hits = 0
    samples: list[dict[str, Any]] = []
    dual_samples: list[dict[str, Any]] = []

    for ts, bgr in sampled:
        fh, fw = bgr.shape[:2]
        yunet_faces = _detect_faces_yunet(bgr)
        faces_with_fy: list[tuple[int, int, int, int, float]]
        if yunet_faces:
            faces_with_fy = yunet_faces
            face_hits += 1
            yunet_hits += 1
            face_mode_tag = "yunet"
        else:
            gray = cv2.cvtColor(bgr, cv2.COLOR_BGR2GRAY)
            haar_faces = _detect_faces(gray)
            if haar_faces:
                faces_with_fy = [(x, y, fw0, fh0, (y + fh0 * 0.62) / max(fh, 1)) for (x, y, fw0, fh0) in haar_faces]
                face_hits += 1
                haar_hits += 1
                face_mode_tag = "haar"
            else:
                faces_with_fy = []
                face_mode_tag = "saliency"

        if not dual:
            if faces_with_fy:
                def _score(box: tuple[int, int, int, int, float]) -> float:
                    bx, by, bw, bh, _ = box
                    area = float(bw * bh)
                    if sx is None or sy is None:
                        return area
                    dist = math.hypot((bx + bw * 0.5) / fw - sx, (by + bh * 0.5) / fh - sy)
                    return area * max(0.35, 1.2 - dist)

                bx, _by, bw, _bh, ty = max(faces_with_fy, key=_score)
                tx = (bx + bw * 0.5) / max(fw, 1)
                src_tag = f"{face_mode_tag}_face"
            else:
                tx, ty = _detect_saliency_center(bgr)
                src_tag = "saliency"
            sx, sy = _ema_deadzone_step(sx, sy, tx, ty, alpha, dz)
            samples.append({"time_sec": ts, "x_norm": round(sx, 4), "y_norm": round(sy, 4), "source": src_tag})
        else:
            mid_x = fw // 2
            if len(faces_with_fy) >= 2:
                ordered = sorted(faces_with_fy, key=lambda b: b[0] + b[2] * 0.5)
                b1, b2 = ordered[0], ordered[-1]
                ltx, lty = (b1[0] + b1[2] * 0.5) / fw, b1[4]
                rtx, rty = (b2[0] + b2[2] * 0.5) / fw, b2[4]
                d_src = f"{face_mode_tag}_dual"
            elif len(faces_with_fy) == 1:
                b1 = faces_with_fy[0]
                fx = (b1[0] + b1[2] * 0.5) / fw
                fy = b1[4]
                if fx <= 0.5:
                    ltx, lty = fx, fy
                    rtx, rty = _detect_saliency_center(bgr, x_start=mid_x, x_end=fw)
                else:
                    ltx, lty = _detect_saliency_center(bgr, x_start=0, x_end=mid_x)
                    rtx, rty = fx, fy
                d_src = f"{face_mode_tag}_plus_saliency"
            else:
                ltx, lty = _detect_saliency_center(bgr, x_start=0, x_end=mid_x)
                rtx, rty = _detect_saliency_center(bgr, x_start=mid_x, x_end=fw)
                d_src = "saliency_dual"
            lx, ly = _ema_deadzone_step(lx, ly, ltx, lty, alpha, dz)
            rx, ry = _ema_deadzone_step(rx, ry, rtx, rty, alpha, dz)
            dual_samples.append({
                "time_sec": ts,
                "left": (round(lx, 4), round(ly, 4)),
                "right": (round(rx, 4), round(ry, 4)),
                "source": d_src,
            })

    detector_backend = "yunet" if yunet_hits > 0 else ("haar" if haar_hits > 0 else "saliency")
    return {
        "samples": samples,
        "dual_samples": dual_samples,
        "detection_ratio": round(face_hits / max(len(sampled), 1), 3),
        "sample_count": len(sampled),
        "detector_backend": detector_backend,
    }


def _build_piecewise_expr(times: list[float], vals: list[int], max_val: int) -> str:
    """将采样时间序列压缩为 FFmpeg 4.2.4 兼容的分段线性 crop 坐标表达式。"""
    if max_val <= 0 or not vals:
        return "0"
    clamped = [max(0, min(max_val, int(v))) for v in vals]
    if max(clamped) - min(clamped) <= 4 or len(clamped) == 1:
        return str(int(round(sum(clamped) / len(clamped))))

    max_pts = 14
    if len(clamped) > max_pts:
        step = (len(clamped) - 1) / float(max_pts - 1)
        idxs = [int(round(k * step)) for k in range(max_pts)]
        times = [times[i] for i in idxs]
        clamped = [clamped[i] for i in idxs]

    expr = str(clamped[-1])
    for i in range(len(clamped) - 2, -1, -1):
        t0, t1 = times[i], times[i + 1]
        v0, v1 = clamped[i], clamped[i + 1]
        dt = max(0.05, t1 - t0)
        if v0 == v1:
            seg = str(v0)
        else:
            seg = f"({v0}+({v1 - v0})*(t-{t0:.3f})/{dt:.3f})"
        expr = f"if(lt(t,{t1:.3f}),{seg},{expr})"
    return f"clip({expr},0,{max_val})"


def _cover_scale_dims(src_w: int, src_h: int, target_w: int, target_h: int, zoom: float = 1.0) -> tuple[int, int]:
    """计算保证完全覆盖 target_w x target_h 且为偶数的缩放尺寸（FFmpeg 4.2.4 安全）。"""
    scale = max(target_w / max(src_w, 1), target_h / max(src_h, 1)) * max(1.0, zoom)
    sw = max(target_w, _even_ceil(src_w * scale))
    sh = max(target_h, _even_ceil(src_h * scale))
    return sw, sh


def build_framing_filter(
    input_path: str,
    start_sec: float,
    duration_sec: float,
    src_w: int,
    src_h: int,
    out_w: int,
    out_h: int,
    crop_mode: str,
    sample_fps: float = 5.0,
    smoothing: float = 0.28,
    deadzone: float = 0.025,
    pad_tag: str = "ds",
) -> tuple[str, dict[str, Any]]:
    """根据构图模式生成 FFmpeg 4.2.4 兼容视频滤镜片段并返回追踪元数据。"""
    mode = (crop_mode or "fill").strip().lower()
    if mode in {"fit", "letterbox", "pad", "keep_full"}:
        flt = f"scale={out_w}:{out_h}:force_original_aspect_ratio=decrease,pad={out_w}:{out_h}:(ow-iw)/2:(oh-ih)/2:black"
        return flt, {"mode": "keep_full", "engine": "static_pad"}

    if mode in {"fill", "crop", "crop_fill", "center_crop"}:
        sw, sh = _cover_scale_dims(src_w, src_h, out_w, out_h, zoom=1.0)
        cx, cy = (sw - out_w) // 2, (sh - out_h) // 2
        flt = f"scale={sw}:{sh}:flags=lanczos,crop={out_w}:{out_h}:{cx}:{cy}"
        return flt, {"mode": "crop_fill", "engine": "static_cover"}

    if mode == "dual_split":
        track = track_subject_centers(
            input_path, start_sec, duration_sec, src_w, src_h, sample_fps, smoothing, deadzone, dual=True
        )
        d_samples = track["dual_samples"]
        times = [float(s["time_sec"]) for s in d_samples]
        vertical_stack = out_h >= out_w
        if vertical_stack:
            p1_w, p1_h = out_w, _even(out_h // 2)
            p2_w, p2_h = out_w, out_h - p1_h
            stack_op = "vstack=inputs=2"
        else:
            p1_w, p1_h = _even(out_w // 2), out_h
            p2_w, p2_h = out_w - p1_w, out_h
            stack_op = "hstack=inputs=2"

        sw1, sh1 = _cover_scale_dims(src_w, src_h, p1_w, p1_h, zoom=1.0)
        sw2, sh2 = _cover_scale_dims(src_w, src_h, p2_w, p2_h, zoom=1.0)
        x1s = [int(round(s["left"][0] * sw1 - p1_w * 0.5)) for s in d_samples]
        y1s = [int(round(s["left"][1] * sh1 - p1_h * 0.5)) for s in d_samples]
        x2s = [int(round(s["right"][0] * sw2 - p2_w * 0.5)) for s in d_samples]
        y2s = [int(round(s["right"][1] * sh2 - p2_h * 0.5)) for s in d_samples]
        ex1 = _build_piecewise_expr(times, x1s, sw1 - p1_w)
        ey1 = _build_piecewise_expr(times, y1s, sh1 - p1_h)
        ex2 = _build_piecewise_expr(times, x2s, sw2 - p2_w)
        ey2 = _build_piecewise_expr(times, y2s, sh2 - p2_h)
        tag = pad_tag or "ds"
        flt = (
            f"format=yuv444p,split=2[{tag}_a][{tag}_b];"
            f"[{tag}_a]scale={sw1}:{sh1}:flags=lanczos,crop={p1_w}:{p1_h}:x='{ex1}':y='{ey1}'[{tag}_p1];"
            f"[{tag}_b]scale={sw2}:{sh2}:flags=lanczos,crop={p2_w}:{p2_h}:x='{ex2}':y='{ey2}'[{tag}_p2];"
            f"[{tag}_p1][{tag}_p2]{stack_op}"
        )
        return flt, {
            "mode": "dual_split",
            "engine": "opencv_haar_saliency_ema",
            "detector_backend": track.get("detector_backend", "saliency"),
            "layout": "vertical_top_bottom" if vertical_stack else "horizontal_left_right",
            "detection_ratio": track["detection_ratio"],
            "sample_count": track["sample_count"],
            "keyframes": d_samples[:12],
        }

    # face_track / portrait_follow
    is_portrait = mode == "portrait_follow"
    sw0, sh0 = _cover_scale_dims(src_w, src_h, out_w, out_h, zoom=1.0)
    pan_room = max(sw0 - out_w, sh0 - out_h)
    zoom = 1.18 if (is_portrait and pan_room < max(24, int(out_w * 0.1))) else (1.08 if is_portrait else 1.0)
    sw, sh = _cover_scale_dims(src_w, src_h, out_w, out_h, zoom=zoom)

    track = track_subject_centers(
        input_path, start_sec, duration_sec, src_w, src_h, sample_fps, smoothing, deadzone, dual=False
    )
    samples = track["samples"]
    times = [float(s["time_sec"]) for s in samples]
    y_offset = 0.04 if is_portrait else 0.0
    xs = [int(round(float(s["x_norm"]) * sw - out_w * 0.5)) for s in samples]
    ys = [int(round((float(s["y_norm"]) - y_offset) * sh - out_h * 0.5)) for s in samples]
    x_expr = _build_piecewise_expr(times, xs, sw - out_w)
    y_expr = _build_piecewise_expr(times, ys, sh - out_h)
    flt = f"scale={sw}:{sh}:flags=lanczos,crop={out_w}:{out_h}:x='{x_expr}':y='{y_expr}'"
    return flt, {
        "mode": "portrait_follow" if is_portrait else "face_track",
        "engine": "opencv_haar_saliency_ema",
        "detector_backend": track.get("detector_backend", "saliency"),
        "zoom": zoom,
        "detection_ratio": track["detection_ratio"],
        "sample_count": track["sample_count"],
        "scaled_size": [sw, sh],
        "crop_keyframes": [
            {"time_sec": s["time_sec"], "x_norm": s["x_norm"], "y_norm": s["y_norm"], "crop_x": max(0, min(sw - out_w, x)), "crop_y": max(0, min(sh - out_h, y)), "source": s["source"]}
            for s, x, y in zip(samples[:16], xs[:16], ys[:16])
        ],
    }
