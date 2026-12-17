"""结构化时序深度图生成模块（纯 CPU numpy/PIL + FFmpeg，可选 RMBG 前景深度抬升）。"""

from __future__ import annotations

import subprocess
from pathlib import Path
from typing import Any

import numpy as np
from PIL import Image

from src.config import MediaWorkerError
from src.media_env import resolve_ffmpeg
from src.probe import ensure_output_parent, probe_media
from src.rmbg_client import fetch_foreground_mask


def _even(v: int) -> int:
    return max(2, int(round(v / 2.0)) * 2)


def _compute_frame_depth(rgb: np.ndarray, y_prior: np.ndarray, fg_alpha: np.ndarray | None) -> np.ndarray:
    """融合空间焦点梯度、边界颜色显著性、地平面透视先验与可选前景遮罩估计结构化深度场。"""
    f = rgb.astype(np.float32) / 255.0
    gray = 0.299 * f[:, :, 0] + 0.587 * f[:, :, 1] + 0.114 * f[:, :, 2]

    # 1. 多方向 Sobel 近似梯度能量（焦内前景边缘锐利度更高）
    gx = np.abs(np.diff(gray, axis=1, prepend=gray[:, :1]))
    gy = np.abs(np.diff(gray, axis=0, prepend=gray[:1, :]))
    grad = np.clip((gx + gy) * 2.8, 0.0, 1.0)
    # 简易 3x3 盒滤波平滑梯度形成局部清晰度包络
    pad = np.pad(grad, 1, mode="edge")
    sharpness = (
        pad[:-2, :-2] + pad[:-2, 1:-1] + pad[:-2, 2:]
        + pad[1:-1, :-2] + pad[1:-1, 1:-1] + pad[1:-1, 2:]
        + pad[2:, :-2] + pad[2:, 1:-1] + pad[2:, 2:]
    ) / 9.0

    # 2. 边界背景色差显著性（主体区域与四周背景差异越大越靠前）
    border = np.concatenate([f[0, :, :], f[-1, :, :], f[:, 0, :], f[:, -1, :]], axis=0)
    bg_color = np.median(border, axis=0)
    saliency = np.linalg.norm(f - bg_color[None, None, :], axis=2)
    s_max = float(np.percentile(saliency, 98)) or 1.0
    saliency = np.clip(saliency / max(s_max, 0.08), 0.0, 1.0)

    # 3. 综合结构化深度：地平面透视 + 主体显著性 + 焦内锐度 + 微弱亮度层次
    depth = 0.34 * y_prior + 0.32 * saliency + 0.24 * sharpness + 0.10 * gray
    if fg_alpha is not None:
        # 人物前景显著抬升至近景亮层，背景平滑压低
        depth = np.clip(depth * (0.45 + 0.35 * fg_alpha) + 0.48 * fg_alpha, 0.0, 1.0)

    lo = float(np.percentile(depth, 2))
    hi = float(np.percentile(depth, 99))
    span = max(hi - lo, 0.05)
    norm = np.clip((depth - lo) / span, 0.0, 1.0)
    return norm


def generate_temporal_depth_video(
    input_path: str,
    output_path: str,
    max_width: int = 768,
    fps: float | None = None,
    rmbg_endpoint: str | None = None,
    enable_rmbg: bool = True,
    crf: int = 20,
) -> dict[str, Any]:
    """将输入视频逐帧转化为时序平滑的结构化深度图序列 MP4。"""
    meta = probe_media(input_path)
    if not meta["has_video"]:
        raise MediaWorkerError("输入文件不含有效视频流，无法提取时序深度", status_code=400)
    out = ensure_output_parent(output_path)

    src_w = int(meta["width"] or 640)
    src_h = int(meta["height"] or 360)
    scale = min(1.0, float(max_width) / float(max(src_w, 1)))
    w = _even(max(64, int(round(src_w * scale))))
    h = _even(max(64, int(round(src_h * scale))))
    out_fps = float(fps or meta["fps"] or 24.0)
    out_fps = max(8.0, min(out_fps, 24.0))

    ffmpeg_bin = resolve_ffmpeg()

    dec_cmd = [
        ffmpeg_bin, "-hide_banner", "-loglevel", "error",
        "-i", input_path,
        "-vf", f"scale={w}:{h}:flags=bilinear,fps={out_fps:.3f}",
        "-f", "rawvideo", "-pix_fmt", "rgb24", "-",
    ]
    enc_cmd = [
        ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-y",
        "-f", "rawvideo", "-pix_fmt", "gray", "-s", f"{w}x{h}", "-r", f"{out_fps:.3f}", "-i", "-",
        "-an", "-c:v", "libx264", "-preset", "fast", "-crf", str(crf),
        "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(out),
    ]

    frame_bytes = w * h * 3
    y_prior = np.linspace(0.15, 0.92, h, dtype=np.float32)[:, None] * np.ones((1, w), dtype=np.float32)

    dec = subprocess.Popen(dec_cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    enc = subprocess.Popen(enc_cmd, stdin=subprocess.PIPE, stderr=subprocess.PIPE)

    prev_depth: np.ndarray | None = None
    cached_alpha: np.ndarray | None = None
    rmbg_used = False
    rmbg_disabled = not enable_rmbg
    frame_count = 0
    rmbg_stride = max(1, int(round(out_fps * 1.5)))

    try:
        assert dec.stdout is not None and enc.stdin is not None
        while True:
            buf = dec.stdout.read(frame_bytes)
            if len(buf) < frame_bytes:
                break
            rgb = np.frombuffer(buf, dtype=np.uint8).reshape((h, w, 3))
            if not rmbg_disabled and (frame_count == 0 or frame_count % rmbg_stride == 0):
                res = fetch_foreground_mask(Image.fromarray(rgb, mode="RGB"), (w, h), endpoint_override=rmbg_endpoint, max_retries=0)
                if res.applied and res.foreground is not None:
                    cached_alpha = np.array(res.foreground.getchannel("A"), dtype=np.float32) / 255.0
                    rmbg_used = True
                elif frame_count == 0:
                    rmbg_disabled = True

            cur_depth = _compute_frame_depth(rgb, y_prior, cached_alpha)
            if prev_depth is not None:
                cur_depth = 0.72 * cur_depth + 0.28 * prev_depth
            prev_depth = cur_depth
            enc.stdin.write((np.clip(cur_depth * 255.0, 0, 255)).astype(np.uint8).tobytes())
            frame_count += 1
        enc.stdin.close()
    finally:
        dec.wait(timeout=120)
        enc_stderr = (enc.stderr.read().decode("utf-8", errors="replace") if enc.stderr else "")
        enc.wait(timeout=120)

    if enc.returncode != 0 or frame_count == 0:
        raise MediaWorkerError(f"时序深度视频编码失败: {enc_stderr.strip() or '无有效帧'}", status_code=500)

    return {
        "mode": "structural_temporal_depth",
        "output_path": str(out),
        "width": w,
        "height": h,
        "fps": out_fps,
        "frame_count": frame_count,
        "rmbg_foreground_guided": rmbg_used,
        "media": probe_media(str(out)),
    }
