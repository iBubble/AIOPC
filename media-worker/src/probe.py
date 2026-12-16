"""统一媒体探针入口与子进程执行辅助函数。"""

from __future__ import annotations

import os
import subprocess
from pathlib import Path
from typing import Any

from PIL import Image

from src.config import MediaWorkerError, load_settings
from src.media_env import resolve_ffmpeg
from src.probe_backends import probe_via_ffmpeg_stderr, probe_via_ffprobe, probe_via_pyav

_IMAGE_EXTS = {".png", ".jpg", ".jpeg", ".webp", ".bmp", ".gif", ".tif", ".tiff"}


def ensure_input_file(file_path: str, label: str = "输入文件") -> Path:
    """校验输入路径存在且为普通文件，否则抛出 404 业务异常。"""
    p = Path(file_path)
    if not p.is_file():
        raise MediaWorkerError(
            f"{label}不存在: {file_path}",
            status_code=404,
            error_code="FILE_NOT_FOUND",
        )
    return p


def ensure_output_parent(output_path: str) -> Path:
    """自动创建输出文件父目录并返回标准化路径。"""
    p = Path(output_path)
    p.parent.mkdir(parents=True, exist_ok=True)
    return p


def run_ffmpeg(args: list[str], timeout_sec: float | None = None) -> subprocess.CompletedProcess[str]:
    """统一执行 FFmpeg 命令，失败时提取尾部错误上下文并抛出 MediaWorkerError。"""
    ffmpeg_bin = resolve_ffmpeg()
    settings = load_settings()
    cmd = [ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-y", *args]
    try:
        proc = subprocess.run(
            cmd,
            capture_output=True,
            text=True,
            timeout=timeout_sec or settings.ffmpeg_timeout_sec,
        )
    except subprocess.TimeoutExpired as exc:
        raise MediaWorkerError(
            f"FFmpeg 执行超时（>{timeout_sec or settings.ffmpeg_timeout_sec}s）",
            status_code=504,
            error_code="FFMPEG_TIMEOUT",
        ) from exc
    if proc.returncode != 0:
        err_tail = (proc.stderr or proc.stdout or "").strip()[-800:]
        raise MediaWorkerError(
            f"FFmpeg 处理失败（退出码 {proc.returncode}）: {err_tail}",
            status_code=500,
            error_code="FFMPEG_FAILED",
            detail={"returncode": proc.returncode, "stderr": err_tail},
        )
    return proc


def probe_media(file_path: str) -> dict[str, Any]:
    """探针统一入口：图片走 Pillow，音视频依次尝试 ffprobe -> PyAV -> ffmpeg -i。"""
    p = ensure_input_file(file_path)
    size_bytes = os.path.getsize(p)

    if p.suffix.lower() in _IMAGE_EXTS:
        try:
            with Image.open(p) as img:
                w, h = img.size
                fmt = (img.format or p.suffix.lstrip(".")).lower()
            return {
                "path": str(p),
                "media_type": "image",
                "width": int(w),
                "height": int(h),
                "fps": 0.0,
                "duration_sec": 0.0,
                "codec": fmt,
                "video_codec": fmt,
                "audio_codec": "",
                "audio_sample_rate": 0,
                "audio_channels": 0,
                "has_video": True,
                "has_audio": False,
                "bit_rate": 0,
                "size_bytes": size_bytes,
                "probe_backend": "pillow",
            }
        except Exception as exc:
            raise MediaWorkerError(
                f"无法解析图片文件 {file_path}: {exc}",
                status_code=400,
                error_code="INVALID_IMAGE",
            ) from exc

    info = probe_via_ffprobe(str(p)) or probe_via_pyav(str(p)) or probe_via_ffmpeg_stderr(str(p))
    if not info.get("has_video") and not info.get("has_audio"):
        raise MediaWorkerError(
            f"无法识别有效音视频流: {file_path}",
            status_code=400,
            error_code="INVALID_MEDIA",
        )

    media_type = "video" if info["has_video"] else "audio"
    codec = info["video_codec"] if info["has_video"] else info["audio_codec"]
    return {
        "path": str(p),
        "media_type": media_type,
        "width": info["width"],
        "height": info["height"],
        "fps": info["fps"],
        "duration_sec": info["duration_sec"],
        "codec": codec,
        "video_codec": info["video_codec"],
        "audio_codec": info["audio_codec"],
        "audio_sample_rate": info["audio_sample_rate"],
        "audio_channels": info["audio_channels"],
        "has_video": info["has_video"],
        "has_audio": info["has_audio"],
        "bit_rate": info["bit_rate"],
        "size_bytes": size_bytes,
        "probe_backend": info["probe_backend"],
    }
