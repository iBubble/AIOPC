"""结构化时序深度与粘土白模（Clay White-Model）生成模块（优先复用 :29196 ONNX，离线纯 CPU 自动降级）。"""

from __future__ import annotations

import base64
import os
import subprocess
import tempfile
from pathlib import Path
from typing import Any
from urllib.parse import urlparse

import cv2
import httpx
import numpy as np
from PIL import Image

from src.config import MediaWorkerError, load_settings
from src.media_env import resolve_ffmpeg
from src.probe import ensure_output_parent, probe_media, run_ffmpeg
from src.rmbg_client import fetch_foreground_mask


def _even(v: int) -> int:
    return max(2, int(round(v / 2.0)) * 2)


def _normalize_mode(mode: str | None, default: str = "structural_temporal_depth") -> str:
    m = (mode or default).strip().lower()
    if m in {"clay_white_model", "white_model", "clay", "subject_clay", "whitemodel"}:
        return "clay_white_model"
    return "structural_temporal_depth"


def _resolve_subtitle_endpoint(
    whitemodel_endpoint: str | None = None,
    subtitle_endpoint: str | None = None,
    rmbg_endpoint: str | None = None,
) -> str:
    """按显式入参 -> OPC_SRVOR_SUBTITLE_URL -> SRVOR_SUBTITLE_URL -> 默认 :29196 解析侧车地址。"""
    for val in (
        whitemodel_endpoint,
        subtitle_endpoint,
        rmbg_endpoint,
        os.getenv("OPC_SRVOR_SUBTITLE_URL", ""),
        os.getenv("SRVOR_SUBTITLE_URL", ""),
    ):
        cleaned = (val or "").strip().rstrip("/")
        if cleaned:
            return cleaned
    return load_settings().srvor_subtitle_url or "http://127.0.0.1:29196"


def _materialize_srvor_video(resp: httpx.Response, base_url: str, raw_tmp: Path) -> bool:
    """落盘 :29196/v1/whitemodel/generate 返回的视频流、Base64 或同源 URL。"""
    ctype = (resp.headers.get("content-type") or "").lower()
    if resp.status_code == 200 and (ctype.startswith("video/") or ctype == "application/octet-stream"):
        if len(resp.content) > 256:
            raw_tmp.write_bytes(resp.content)
            return True
        return False
    if resp.status_code != 200:
        return False
    try:
        data = resp.json()
    except Exception:
        return False
    if not isinstance(data, dict):
        return False

    for k in ("video_b64", "mp4_b64", "b64"):
        b64 = data.get(k)
        if isinstance(b64, str) and b64.strip():
            try:
                raw_tmp.write_bytes(base64.b64decode(b64.strip()))
                if raw_tmp.stat().st_size > 256:
                    return True
            except Exception:
                pass
    for k in ("output_path", "video_path", "file_path"):
        p_str = data.get(k)
        if isinstance(p_str, str) and Path(p_str).is_file():
            raw_tmp.write_bytes(Path(p_str).read_bytes())
            return raw_tmp.stat().st_size > 256
    base_host = urlparse(base_url).netloc
    for k in ("video_url", "download_url", "url"):
        u_str = data.get(k)
        if isinstance(u_str, str) and u_str.startswith(("http://", "https://")):
            if urlparse(u_str).netloc != base_host:
                continue
            r2 = httpx.get(u_str, timeout=httpx.Timeout(connect=1.5, read=120.0, write=10.0, pool=5.0))
            if r2.status_code == 200 and len(r2.content) > 256:
                raw_tmp.write_bytes(r2.content)
                return True
    return False


def _try_srvor_whitemodel(
    input_path: str,
    out: Path,
    base_url: str,
    norm_mode: str,
    w: int,
    h: int,
    out_fps: float,
    stride: int,
    duration: float | None,
    keep_audio: bool,
    crf: int,
) -> tuple[bool, str]:
    """尝试调用 :29196/v1/whitemodel/generate（Depth-Anything-V2-Small），失败返回降级原因。"""
    if not base_url:
        return False, "未配置 SRVOR Subtitle 地址"
    url = base_url if base_url.endswith("/v1/whitemodel/generate") else f"{base_url}/v1/whitemodel/generate"
    srvor_mode = "subject_clay" if norm_mode == "clay_white_model" else "full_clay"
    timeout = httpx.Timeout(connect=1.5, read=240.0, write=30.0, pool=5.0)
    try:
        with tempfile.TemporaryDirectory(prefix="opc_srvor_wm_") as td:
            raw_tmp = Path(td) / "srvor_raw.mp4"
            with open(input_path, "rb") as fp, httpx.Client(timeout=timeout) as client:
                form_data = {
                    "mode": srvor_mode,
                    "stride": str(max(1, min(int(stride), 12))),
                    "keep_audio": "true" if keep_audio else "false",
                }
                if duration and duration > 0:
                    form_data["duration"] = f"{duration:.2f}"
                resp = client.post(
                    url,
                    files={"video": (Path(input_path).name, fp, "video/mp4")},
                    data=form_data,
                )
            if not _materialize_srvor_video(resp, base_url, raw_tmp):
                return False, f"SRVOR 白模接口响应无效 HTTP {resp.status_code}"
            probe_media(str(raw_tmp))
            args = [
                "-i", str(raw_tmp),
                "-vf", f"scale={w}:{h}:flags=lanczos,setsar=1,fps={out_fps:.3f},format=yuv420p",
                "-c:v", "libx264", "-preset", "fast", "-crf", str(crf),
                "-pix_fmt", "yuv420p", "-movflags", "+faststart",
            ]
            if not keep_audio:
                args.append("-an")
            else:
                args.extend(["-c:a", "aac", "-b:a", "128k"])
            args.append(str(out))
            run_ffmpeg(args)
            return True, "ok"
    except httpx.ConnectError:
        return False, f"SRVOR 白模服务不可达 ({url})"
    except Exception as exc:
        return False, f"SRVOR 白模调用失败 ({exc.__class__.__name__})"


def _compute_frame_depth(rgb: np.ndarray, y_prior: np.ndarray, fg_alpha: np.ndarray | None) -> np.ndarray:
    """融合 Sobel 焦点梯度、边缘背景色差显著性、地平面透视先验与可选 RMBG 前景估计深度场。"""
    f = rgb.astype(np.float32) / 255.0
    gray = 0.299 * f[:, :, 0] + 0.587 * f[:, :, 1] + 0.114 * f[:, :, 2]

    gx = np.abs(cv2.Sobel(gray, cv2.CV_32F, 1, 0, ksize=3))
    gy = np.abs(cv2.Sobel(gray, cv2.CV_32F, 0, 1, ksize=3))
    grad = np.clip((gx + gy) * 1.4, 0.0, 1.0)
    sharpness = cv2.boxFilter(grad, ddepth=-1, ksize=(5, 5), borderType=cv2.BORDER_REPLICATE)

    border = np.concatenate([f[0, :, :], f[-1, :, :], f[:, 0, :], f[:, -1, :]], axis=0)
    bg_color = np.median(border, axis=0)
    saliency = np.linalg.norm(f - bg_color[None, None, :], axis=2)
    s_max = float(np.percentile(saliency, 98)) or 1.0
    saliency = np.clip(saliency / max(s_max, 0.08), 0.0, 1.0)

    depth = 0.34 * y_prior + 0.32 * saliency + 0.24 * sharpness + 0.10 * gray
    if fg_alpha is not None:
        depth = np.clip(depth * (0.42 + 0.38 * fg_alpha) + 0.48 * fg_alpha, 0.0, 1.0)

    lo = float(np.percentile(depth, 2))
    hi = float(np.percentile(depth, 99))
    span = max(hi - lo, 0.05)
    return np.clip((depth - lo) / span, 0.0, 1.0)


def _compute_clay_white_model(
    depth: np.ndarray,
    fg_alpha: np.ndarray | None,
    clay_contrast: float = 1.18,
    ao_strength: float = 0.55,
) -> np.ndarray:
    """在深度场与前景遮罩上执行 Scharr 法线估计 + 双光源漫反射 + 边界环境光遮蔽（高对比无纹理粘土白模）。"""
    d_u8 = np.clip(depth * 255.0, 0, 255).astype(np.uint8)
    d_bil = cv2.bilateralFilter(d_u8, d=7, sigmaColor=22, sigmaSpace=22).astype(np.float32) / 255.0
    d_smooth = cv2.GaussianBlur(d_bil, (5, 5), 1.0).astype(np.float32)

    # Scharr 表面法线估计
    dz_dx = cv2.Scharr(d_smooth, cv2.CV_32F, 1, 0) * 0.45
    dz_dy = cv2.Scharr(d_smooth, cv2.CV_32F, 0, 1) * 0.45
    nx, ny = -dz_dx, -dz_dy
    nz = np.ones_like(d_smooth, dtype=np.float32)
    norm_len = np.sqrt(nx * nx + ny * ny + nz * nz) + 1e-6
    nx /= norm_len
    ny /= norm_len
    nz /= norm_len

    # 主侧双光源漫反射着色（左上主光 + 右侧轮廓补光）
    l1 = np.array([-0.42, -0.58, 0.70], dtype=np.float32)
    l1 /= np.linalg.norm(l1)
    l2 = np.array([0.68, -0.22, 0.70], dtype=np.float32)
    l2 /= np.linalg.norm(l2)
    diff1 = np.maximum(0.0, nx * l1[0] + ny * l1[1] + nz * l1[2])
    diff2 = np.maximum(0.0, nx * l2[0] + ny * l2[1] + nz * l2[2])
    lighting = 0.22 + 0.66 * diff1 + 0.28 * diff2

    # 边界环境光遮蔽 (AO)
    d_local = cv2.GaussianBlur(d_smooth, (15, 15), 0)
    concavity = np.clip(d_local - d_smooth, 0.0, 1.0)
    edge_mag = np.clip(np.hypot(dz_dx, dz_dy) * 0.45, 0.0, 1.0)
    ao = np.clip(1.0 - float(ao_strength) * (concavity * 3.8 + edge_mag * 0.45), 0.28, 1.0)

    # 亚光粘土灰度与前景立体分离（完全剥离原色彩纹理）
    if fg_alpha is not None:
        fg_mask = np.clip(fg_alpha, 0.0, 1.0)
    else:
        bg_thresh = float(np.percentile(d_smooth, 30))
        fg_mask = np.clip((d_smooth - bg_thresh) / max(1.0 - bg_thresh, 0.12), 0.0, 1.0)
        fg_mask = np.power(fg_mask, 0.75)

    clay_albedo = 0.16 + 0.74 * fg_mask
    clay = np.clip(clay_albedo * lighting * ao, 0.0, 1.0)
    clay = np.clip((clay - 0.5) * float(clay_contrast) + 0.5, 0.0, 1.0)
    return clay


def generate_temporal_depth_video(
    input_path: str,
    output_path: str,
    max_width: int = 768,
    fps: float | None = None,
    rmbg_endpoint: str | None = None,
    subtitle_endpoint: str | None = None,
    whitemodel_endpoint: str | None = None,
    enable_rmbg: bool = True,
    use_srvor: bool = True,
    prefer_cpu: bool = False,
    mode: str = "structural_temporal_depth",
    stride: int = 3,
    duration: float | None = None,
    keep_audio: bool = False,
    clay_contrast: float = 1.18,
    ao_strength: float = 0.55,
    crf: int = 20,
) -> dict[str, Any]:
    """生成时序深度图或粘土白模 MP4（可达时优先调用 :29196 ONNX，离线自动纯 CPU 降级）。"""
    meta = probe_media(input_path)
    if not meta["has_video"]:
        raise MediaWorkerError("输入文件不含有效视频流，无法提取时序深度或白模", status_code=400)
    out = ensure_output_parent(output_path)

    norm_mode = _normalize_mode(mode, "structural_temporal_depth")
    src_w = int(meta["width"] or 640)
    src_h = int(meta["height"] or 360)
    scale = min(1.0, float(max_width) / float(max(src_w, 1)))
    w = _even(max(64, int(round(src_w * scale))))
    h = _even(max(64, int(round(src_h * scale))))
    out_fps = max(8.0, min(float(fps or meta["fps"] or 24.0), 24.0))

    endpoint = _resolve_subtitle_endpoint(whitemodel_endpoint, subtitle_endpoint, rmbg_endpoint)
    degraded_reason = ""
    if use_srvor and not prefer_cpu:
        ok_srvor, srvor_reason = _try_srvor_whitemodel(
            input_path, out, endpoint, norm_mode, w, h, out_fps, stride, duration, keep_audio, crf
        )
        if ok_srvor:
            out_meta = probe_media(str(out))
            return {
                "mode": norm_mode,
                "engine": "srvor_whitemodel_onnx",
                "srvor_used": True,
                "degraded": False,
                "degraded_reason": "",
                "output_path": str(out),
                "width": w,
                "height": h,
                "fps": out_fps,
                "frame_count": max(1, int(round(float(out_meta["duration_sec"] or 0.0) * out_fps))),
                "rmbg_foreground_guided": True,
                "media": out_meta,
            }
        degraded_reason = srvor_reason
    else:
        degraded_reason = "显式指定纯 CPU 模式"


    ffmpeg_bin = resolve_ffmpeg()
    dec_cmd = [ffmpeg_bin, "-hide_banner", "-loglevel", "error"]
    if duration and duration > 0:
        dec_cmd.extend(["-t", f"{duration:.3f}"])
    dec_cmd.extend([
        "-i", input_path,
        "-vf", f"scale={w}:{h}:flags=bilinear,fps={out_fps:.3f}",
        "-f", "rawvideo", "-pix_fmt", "rgb24", "-",
    ])
    enc_cmd = [
        ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-y",
        "-f", "rawvideo", "-pix_fmt", "gray", "-s", f"{w}x{h}", "-r", f"{out_fps:.3f}", "-i", "-",
    ]
    if keep_audio and meta["has_audio"]:
        if duration and duration > 0:
            enc_cmd.extend(["-t", f"{duration:.3f}"])
        enc_cmd.extend(["-i", input_path, "-map", "0:v:0", "-map", "1:a:0", "-c:a", "aac", "-b:a", "128k", "-shortest"])
    else:
        enc_cmd.append("-an")
    enc_cmd.extend([
        "-c:v", "libx264", "-preset", "fast", "-crf", str(crf),
        "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(out),
    ])

    frame_bytes = w * h * 3
    y_prior = np.linspace(0.15, 0.92, h, dtype=np.float32)[:, None] * np.ones((1, w), dtype=np.float32)

    dec = subprocess.Popen(dec_cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    enc = subprocess.Popen(enc_cmd, stdin=subprocess.PIPE, stderr=subprocess.PIPE)

    prev_frame: np.ndarray | None = None
    cached_alpha: np.ndarray | None = None
    rmbg_used = False
    rmbg_disabled = not enable_rmbg
    frame_count = 0
    rmbg_stride = max(1, int(round(out_fps * 1.5)))
    rmbg_ep = (rmbg_endpoint or endpoint) if endpoint else None

    try:
        assert dec.stdout is not None and enc.stdin is not None
        while True:
            buf = dec.stdout.read(frame_bytes)
            if len(buf) < frame_bytes:
                break
            rgb = np.frombuffer(buf, dtype=np.uint8).reshape((h, w, 3))
            if not rmbg_disabled and (frame_count == 0 or frame_count % rmbg_stride == 0):
                res = fetch_foreground_mask(
                    Image.fromarray(rgb, mode="RGB"), (w, h), endpoint_override=rmbg_ep, max_retries=0
                )
                if res.applied and res.foreground is not None:
                    cached_alpha = np.array(res.foreground.getchannel("A"), dtype=np.float32) / 255.0
                    rmbg_used = True
                elif frame_count == 0:
                    rmbg_disabled = True

            cur = _compute_frame_depth(rgb, y_prior, cached_alpha)
            if norm_mode == "clay_white_model":
                cur = _compute_clay_white_model(cur, cached_alpha, clay_contrast=clay_contrast, ao_strength=ao_strength)
            if prev_frame is not None:
                cur = 0.72 * cur + 0.28 * prev_frame
            prev_frame = cur
            enc.stdin.write((np.clip(cur * 255.0, 0, 255)).astype(np.uint8).tobytes())
            frame_count += 1
        enc.stdin.close()
    finally:
        dec.wait(timeout=120)
        enc_stderr = enc.stderr.read().decode("utf-8", errors="replace") if enc.stderr else ""
        enc.wait(timeout=120)

    if enc.returncode != 0 or frame_count == 0:
        raise MediaWorkerError(f"深度/白模视频编码失败: {enc_stderr.strip() or '无有效帧'}", status_code=500)

    engine = "cpu_clay_normal_ao" if norm_mode == "clay_white_model" else "cpu_temporal_depth"
    return {
        "mode": norm_mode,
        "engine": engine,
        "srvor_used": False,
        "degraded": bool(use_srvor and not prefer_cpu),
        "degraded_reason": degraded_reason,
        "output_path": str(out),
        "width": w,
        "height": h,
        "fps": out_fps,
        "frame_count": frame_count,
        "rmbg_foreground_guided": rmbg_used,
        "media": probe_media(str(out)),
    }


def generate_white_model_video(**kwargs: Any) -> dict[str, Any]:
    """粘土白模（clay_white_model）专用入口，与深度提取共享全套参数。"""
    kwargs.setdefault("mode", "clay_white_model")
    return generate_temporal_depth_video(**kwargs)
