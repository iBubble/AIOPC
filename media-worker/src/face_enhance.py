"""V5 轻量后置人脸增强评估模块（基于 YuNet 远景裁框 + 亮度域温和锐化/对比度 + 羽化防闪烁）。"""

from __future__ import annotations

import time
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import cv2
import numpy as np

from src.config import MediaWorkerError, load_settings
from src.face_follow import _detect_faces_yunet
from src.media_env import resolve_ffmpeg
from src.probe import ensure_output_parent, probe_media
from src.tail_clip import validate_safe_media_path


@dataclass(frozen=True)
class FaceEnhanceConfig:
    """V5 轻量人脸增强参数门控配置（默认严格关闭，零侵入主渲染路径）。"""

    enabled: bool = False
    sharpen_strength: float = 0.35
    contrast_strength: float = 0.20
    pad_ratio: float = 0.16
    min_face_px: int = 16
    max_face_ratio: float = 0.30
    long_shot_only: bool = True
    feather_ratio: float = 0.28
    ema_alpha: float = 0.45
    hold_frames: int = 2


@dataclass
class _TrackedFaceState:
    """单人脸时序平滑状态，消除帧间裁框跳变与漏检闪烁。"""

    cx: float
    cy: float
    bw: float
    bh: float
    fade: float = 1.0
    missed: int = 0


class FaceEnhanceTracker:
    """帧间人脸框 EMA 平滑与漏检淡出追踪器，防止局部增强闪烁。"""

    def __init__(self, alpha: float = 0.45, hold_frames: int = 2) -> None:
        self.alpha = max(0.05, min(float(alpha), 1.0))
        self.hold_frames = max(0, int(hold_frames))
        self._state: _TrackedFaceState | None = None

    def reset(self) -> None:
        self._state = None

    def update(self, raw_box: tuple[int, int, int, int] | None) -> tuple[int, int, int, int, float] | None:
        if raw_box is None:
            if self._state is None or self._state.missed >= self.hold_frames:
                self._state = None
                return None
            self._state.missed += 1
            self._state.fade = max(0.0, self._state.fade * 0.6)
            if self._state.fade <= 0.05:
                self._state = None
                return None
            s = self._state
            return (int(round(s.cx - s.bw * 0.5)), int(round(s.cy - s.bh * 0.5)), int(round(s.bw)), int(round(s.bh)), s.fade)

        bx, by, bw, bh = raw_box
        ncx, ncy = bx + bw * 0.5, by + bh * 0.5
        if self._state is None:
            self._state = _TrackedFaceState(cx=ncx, cy=ncy, bw=float(bw), bh=float(bh), fade=1.0, missed=0)
        else:
            a = self.alpha
            s = self._state
            s.cx = a * ncx + (1.0 - a) * s.cx
            s.cy = a * ncy + (1.0 - a) * s.cy
            s.bw = a * float(bw) + (1.0 - a) * s.bw
            s.bh = a * float(bh) + (1.0 - a) * s.bh
            s.fade = min(1.0, s.fade + 0.35)
            s.missed = 0
        s = self._state
        return (int(round(s.cx - s.bw * 0.5)), int(round(s.cy - s.bh * 0.5)), int(round(s.bw)), int(round(s.bh)), s.fade)


def _clamp_face_roi(
    bx: int, by: int, bw: int, bh: int, frame_w: int, frame_h: int, pad_ratio: float
) -> tuple[int, int, int, int] | None:
    """带边距扩框并严格钳位至图像合法边界，杜绝越界切片异常。"""
    if frame_w < 8 or frame_h < 8 or bw <= 0 or bh <= 0:
        return None
    pad_x = int(round(bw * max(0.0, pad_ratio)))
    pad_y = int(round(bh * max(0.0, pad_ratio)))
    x0 = max(0, bx - pad_x)
    y0 = max(0, by - pad_y)
    x1 = min(frame_w, bx + bw + pad_x)
    y1 = min(frame_h, by + bh + pad_y)
    if x1 - x0 < 8 or y1 - y0 < 8:
        return None
    return x0, y0, x1, y1


def _build_elliptical_feather_mask(roi_h: int, roi_w: int, feather_ratio: float) -> np.ndarray:
    """生成椭圆余弦衰减羽化蒙版，确保 ROI 最外圈边界权重恒为 0，无矩形接缝。"""
    ys = np.linspace(-1.0, 1.0, roi_h, dtype=np.float32)[:, None]
    xs = np.linspace(-1.0, 1.0, roi_w, dtype=np.float32)[None, :]
    # 留出最外 1px 边距保证边框像素恒为 0
    if roi_h >= 4 and roi_w >= 4:
        ys = ys * (roi_h / max(1.0, roi_h - 2.0))
        xs = xs * (roi_w / max(1.0, roi_w - 2.0))
    rad = np.sqrt(xs * xs + ys * ys)
    inner = max(0.25, min(0.85, 1.0 - max(0.05, min(0.65, feather_ratio))))
    t = np.clip((rad - inner) / max(1e-4, 1.0 - inner), 0.0, 1.0)
    mask = 0.5 * (1.0 + np.cos(np.pi * t))
    mask[rad >= 1.0] = 0.0
    mask[0, :] = 0.0
    mask[-1, :] = 0.0
    mask[:, 0] = 0.0
    mask[:, -1] = 0.0
    return mask[:, :, None]


def _enhance_roi_luminance(roi_bgr: np.ndarray, sharpen_strength: float, contrast_strength: float) -> np.ndarray:
    """仅在 YCrCb 亮度通道做温和锐化与局部 CLAHE 对比度增强，保持肤色色度不偏移。"""
    s = max(0.0, min(float(sharpen_strength), 0.8))
    c = max(0.0, min(float(contrast_strength), 0.5))
    ycrcb = cv2.cvtColor(roi_bgr, cv2.COLOR_BGR2YCrCb)
    y_u8 = ycrcb[:, :, 0]
    y_f = y_u8.astype(np.float32)

    blur = cv2.GaussianBlur(y_f, (0, 0), sigmaX=1.0)
    y_sharp = y_f + s * (y_f - blur)
    if c > 1e-4:
        clahe = cv2.createCLAHE(clipLimit=1.4, tileGridSize=(4, 4))
        y_clahe = clahe.apply(y_u8).astype(np.float32)
        y_out = (1.0 - c) * y_sharp + c * y_clahe
    else:
        y_out = y_sharp

    ycrcb[:, :, 0] = np.clip(np.rint(y_out), 0, 255).astype(np.uint8)
    return cv2.cvtColor(ycrcb, cv2.COLOR_YCrCb2BGR)


def _select_distant_faces(
    raw_faces: list[tuple[int, int, int, int, float]],
    frame_w: int,
    frame_h: int,
    cfg: FaceEnhanceConfig,
) -> list[tuple[int, int, int, int]]:
    """筛选符合远景尺度门控的人脸框，跳过过小噪点与已清晰的大近景特写。"""
    short_side = max(1, min(frame_w, frame_h))
    selected: list[tuple[int, int, int, int]] = []
    for bx, by, bw, bh, _ in raw_faces:
        if bw < cfg.min_face_px or bh < cfg.min_face_px:
            continue
        if cfg.long_shot_only and (max(bw, bh) / float(short_side)) > cfg.max_face_ratio:
            continue
        selected.append((bx, by, bw, bh))
    return selected


def enhance_face_roi_bgr(
    bgr: np.ndarray,
    *,
    enabled: bool = False,
    config: FaceEnhanceConfig | None = None,
    tracker: FaceEnhanceTracker | None = None,
) -> tuple[np.ndarray, dict[str, Any]]:
    """单帧轻量人脸局部增强入口；受 enabled 参数严格门控，默认零改动直通返回。"""
    cfg = config or FaceEnhanceConfig(enabled=enabled)
    eff_enabled = bool(enabled or cfg.enabled)
    if not eff_enabled or bgr.size == 0:
        return bgr, {"applied": False, "reason": "disabled_by_gate", "faces_detected": 0, "faces_enhanced": 0, "rois": []}

    h, w = bgr.shape[:2]
    raw_faces = _detect_faces_yunet(bgr)
    candidates = _select_distant_faces(raw_faces, w, h, cfg)

    tracked_boxes: list[tuple[int, int, int, int, float]] = []
    if tracker is not None:
        primary = max(candidates, key=lambda b: b[2] * b[3]) if candidates else None
        smoothed = tracker.update(primary)
        if smoothed is not None:
            tracked_boxes.append(smoothed)
    else:
        tracked_boxes = [(bx, by, bw, bh, 1.0) for bx, by, bw, bh in candidates]

    if not tracked_boxes:
        return bgr, {"applied": False, "reason": "no_qualifying_face", "faces_detected": len(raw_faces), "faces_enhanced": 0, "rois": []}

    out = bgr.copy()
    applied_rois: list[tuple[int, int, int, int]] = []
    for bx, by, bw, bh, fade in tracked_boxes:
        roi_box = _clamp_face_roi(bx, by, bw, bh, w, h, cfg.pad_ratio)
        if roi_box is None:
            continue
        x0, y0, x1, y1 = roi_box
        patch = out[y0:y1, x0:x1]
        enh_patch = _enhance_roi_luminance(patch, cfg.sharpen_strength * fade, cfg.contrast_strength * fade)
        mask = _build_elliptical_feather_mask(y1 - y0, x1 - x0, cfg.feather_ratio) * float(fade)
        blended = patch.astype(np.float32) * (1.0 - mask) + enh_patch.astype(np.float32) * mask
        out[y0:y1, x0:x1] = np.clip(np.rint(blended), 0, 255).astype(np.uint8)
        applied_rois.append(roi_box)

    return out, {
        "applied": len(applied_rois) > 0,
        "reason": "ok" if applied_rois else "roi_clipped_empty",
        "faces_detected": len(raw_faces),
        "faces_enhanced": len(applied_rois),
        "rois": applied_rois,
    }


def _laplacian_sharpness(bgr: np.ndarray, roi: tuple[int, int, int, int]) -> float:
    x0, y0, x1, y1 = roi
    gray = cv2.cvtColor(bgr[y0:y1, x0:x1], cv2.COLOR_BGR2GRAY)
    return float(cv2.Laplacian(gray, cv2.CV_32F).var())


def evaluate_face_enhance_sequence(
    frames: list[np.ndarray],
    *,
    enabled: bool = True,
    config: FaceEnhanceConfig | None = None,
) -> dict[str, Any]:
    """对连续帧序列执行 V5 轻量人脸增强评估，统计清晰度增益、边界接缝与帧间闪烁指标。"""
    cfg = config or FaceEnhanceConfig(enabled=enabled)
    tracker = FaceEnhanceTracker(alpha=cfg.ema_alpha, hold_frames=cfg.hold_frames)
    enhanced_frames: list[np.ndarray] = []
    gains: list[float] = []
    border_diffs: list[float] = []
    enhanced_cnt = 0
    t0 = time.perf_counter()

    for bgr in frames:
        out, info = enhance_face_roi_bgr(bgr, enabled=enabled, config=cfg, tracker=tracker)
        enhanced_frames.append(out)
        if info["applied"] and info["rois"]:
            enhanced_cnt += 1
            roi = info["rois"][0]
            x0, y0, x1, y1 = roi
            raw_s = max(1e-3, _laplacian_sharpness(bgr, roi))
            enh_s = _laplacian_sharpness(out, roi)
            gains.append(enh_s / raw_s)
            rim = np.concatenate([
                np.abs(out[y0, x0:x1].astype(np.int16) - bgr[y0, x0:x1].astype(np.int16)).ravel(),
                np.abs(out[y1 - 1, x0:x1].astype(np.int16) - bgr[y1 - 1, x0:x1].astype(np.int16)).ravel(),
                np.abs(out[y0:y1, x0].astype(np.int16) - bgr[y0:y1, x0].astype(np.int16)).ravel(),
                np.abs(out[y0:y1, x1 - 1].astype(np.int16) - bgr[y0:y1, x1 - 1].astype(np.int16)).ravel(),
            ])
            border_diffs.append(float(rim.max()) if rim.size else 0.0)

    elapsed_ms = (time.perf_counter() - t0) * 1000.0
    raw_deltas = [float(np.abs(frames[i].astype(np.float32) - frames[i - 1].astype(np.float32)).mean()) for i in range(1, len(frames))]
    enh_deltas = [float(np.abs(enhanced_frames[i].astype(np.float32) - enhanced_frames[i - 1].astype(np.float32)).mean()) for i in range(1, len(enhanced_frames))]
    avg_raw_d = sum(raw_deltas) / max(1, len(raw_deltas))
    avg_enh_d = sum(enh_deltas) / max(1, len(enh_deltas))

    return {
        "enabled": bool(enabled or cfg.enabled),
        "total_frames": len(frames),
        "enhanced_frames": enhanced_cnt,
        "avg_elapsed_ms": round(elapsed_ms / max(1, len(frames)), 3),
        "sharpness_gain_ratio": round(sum(gains) / max(1, len(gains)), 4) if gains else 1.0,
        "boundary_max_diff": round(max(border_diffs), 4) if border_diffs else 0.0,
        "temporal_flicker_ratio": round(avg_enh_d / max(1e-3, avg_raw_d), 4) if raw_deltas else 1.0,
        "enhanced_outputs": enhanced_frames,
    }


def enhance_video_faces(
    input_path: str,
    output_path: str,
    *,
    enabled: bool = False,
    sharpen_strength: float = 0.35,
    contrast_strength: float = 0.20,
    long_shot_only: bool = True,
    crf: int = 20,
) -> dict[str, Any]:
    """试验性视频逐帧人脸轻量增强（受 enabled 参数门控，关闭时不触发任何编解码）。"""
    if not enabled:
        return {
            "applied": False,
            "reason": "disabled_by_gate",
            "input_path": input_path,
            "output_path": output_path,
        }

    import subprocess
    import tempfile

    safe_in = validate_safe_media_path(input_path, must_exist=True, label="输入视频")
    safe_out = validate_safe_media_path(output_path, must_exist=False, allowed_exts={".mp4"}, label="输出视频")
    ensure_output_parent(str(safe_out))

    meta = probe_media(str(safe_in))
    if not meta.get("has_video"):
        raise MediaWorkerError("输入文件不含有效视频流", status_code=400, error_code="NO_VIDEO_STREAM")
    w = max(2, int(meta["width"] or 0))
    h = max(2, int(meta["height"] or 0))
    fps = float(meta["fps"] or 24.0)
    ffmpeg_bin = resolve_ffmpeg()
    cfg = FaceEnhanceConfig(
        enabled=True,
        sharpen_strength=sharpen_strength,
        contrast_strength=contrast_strength,
        long_shot_only=long_shot_only,
    )
    tracker = FaceEnhanceTracker(alpha=cfg.ema_alpha, hold_frames=cfg.hold_frames)

    dec_cmd = [ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-i", str(safe_in), "-f", "rawvideo", "-pix_fmt", "bgr24", "pipe:1"]
    enc_cmd = [ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-y", "-f", "rawvideo", "-pix_fmt", "bgr24", "-s", f"{w}x{h}", "-r", f"{fps:.3f}", "-i", "pipe:0"]
    if meta.get("has_audio"):
        enc_cmd.extend(["-i", str(safe_in), "-map", "0:v:0", "-map", "1:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
    else:
        enc_cmd.extend(["-map", "0:v:0", "-an"])
    enc_cmd.extend(["-c:v", "libx264", "-preset", "fast", "-crf", str(crf), "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(safe_out)])

    frame_bytes = w * h * 3
    total_frames = 0
    enhanced_frames = 0
    t_start = time.perf_counter()
    with tempfile.NamedTemporaryFile(mode="w+b", suffix=".log", delete=False) as err_f:
        err_log = Path(err_f.name)
        dec_proc = subprocess.Popen(dec_cmd, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        enc_proc = subprocess.Popen(enc_cmd, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=err_f)
        assert dec_proc.stdout is not None and enc_proc.stdin is not None
        try:
            while len(raw := dec_proc.stdout.read(frame_bytes)) == frame_bytes:
                bgr = np.frombuffer(raw, dtype=np.uint8).reshape((h, w, 3))
                out_bgr, info = enhance_face_roi_bgr(bgr, enabled=True, config=cfg, tracker=tracker)
                if info["applied"]:
                    enhanced_frames += 1
                enc_proc.stdin.write(out_bgr.tobytes())
                total_frames += 1
        finally:
            dec_proc.stdout.close()
            enc_proc.stdin.close()
            dec_proc.wait(timeout=30)
            ret = enc_proc.wait(timeout=load_settings().ffmpeg_timeout_sec)
            err_tail = err_log.read_text(encoding="utf-8", errors="ignore")[-500:]
            err_log.unlink(missing_ok=True)
        if ret != 0:
            raise MediaWorkerError(f"人脸增强试验视频编码失败: {err_tail}", status_code=500, error_code="FFMPEG_FAILED")

    return {
        "applied": True,
        "reason": "ok",
        "input_path": str(safe_in),
        "output_path": str(safe_out),
        "total_frames": total_frames,
        "enhanced_frames": enhanced_frames,
        "elapsed_ms": round((time.perf_counter() - t_start) * 1000.0, 2),
        "media": probe_media(str(safe_out)),
    }
