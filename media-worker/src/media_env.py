"""双平台（openEuler ARM64 与 macOS）FFmpeg/FFprobe/中文字体解析与媒体探针。"""

from __future__ import annotations

import json
import os
import re
import shutil
import subprocess
from pathlib import Path
from typing import Any

from PIL import Image, ImageFont

from src.config import MediaWorkerError

_IMAGE_EXTS = {".png", ".jpg", ".jpeg", ".webp", ".bmp", ".gif", ".tif", ".tiff"}


def resolve_ffmpeg() -> str:
    """解析可用 FFmpeg 可执行路径：FFMPEG_BIN -> PATH -> imageio_ffmpeg。"""
    env_bin = os.getenv("FFMPEG_BIN", "").strip()
    if env_bin and os.path.isfile(env_bin) and os.access(env_bin, os.X_OK):
        return env_bin
    sys_bin = shutil.which("ffmpeg")
    if sys_bin:
        return sys_bin
    try:
        import imageio_ffmpeg  # type: ignore

        exe = imageio_ffmpeg.get_ffmpeg_exe()
        if exe and os.path.isfile(exe):
            return exe
    except Exception:
        pass
    raise MediaWorkerError(
        "未找到可用的 ffmpeg 可执行文件（已尝试 FFMPEG_BIN、PATH 及 imageio_ffmpeg）",
        status_code=503,
        error_code="FFMPEG_NOT_FOUND",
    )


def resolve_ffprobe() -> str | None:
    """解析可用 FFprobe 路径；未安装时返回 None 以便回退 PyAV 或 ffmpeg -i。"""
    env_bin = os.getenv("FFPROBE_BIN", "").strip()
    if env_bin and os.path.isfile(env_bin) and os.access(env_bin, os.X_OK):
        return env_bin
    return shutil.which("ffprobe")


def _can_load_font(path: str) -> bool:
    """实测校验字体文件能否被 Pillow 正常加载，避免仅凭路径存在误判。"""
    if not os.path.isfile(path):
        return False
    try:
        ImageFont.truetype(path, 24)
        return True
    except Exception:
        return False


def resolve_cjk_font() -> str | None:
    """依次检测环境变量、Linux Noto CJK 与 macOS 系统中文字体。"""
    candidates: list[str] = []
    env_font = os.getenv("OPC_CJK_FONT", "").strip()
    if env_font:
        candidates.append(env_font)

    # openEuler / Linux Google Noto CJK 优先列表
    noto_dirs = [
        "/usr/share/fonts/google-noto-cjk",
        "/usr/share/fonts/opentype/noto",
        "/usr/share/fonts/truetype/noto",
        "/usr/share/fonts/noto-cjk",
    ]
    candidates.extend(
        [
            "/usr/share/fonts/google-noto-cjk/NotoSansCJK-Bold.ttc",
            "/usr/share/fonts/google-noto-cjk/NotoSansCJK-Medium.ttc",
            "/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc",
            "/usr/share/fonts/google-noto-cjk/NotoSansCJKsc-Regular.otf",
        ]
    )
    for d in noto_dirs:
        if os.path.isdir(d):
            for entry in sorted(os.listdir(d)):
                if entry.lower().endswith((".ttc", ".otf", ".ttf")):
                    candidates.append(os.path.join(d, entry))

    # macOS 常见中文字体回退列表
    candidates.extend(
        [
            "/System/Library/Fonts/PingFang.ttc",
            "/System/Library/Fonts/Supplemental/PingFang.ttc",
            "/System/Library/Fonts/STHeiti Medium.ttc",
            "/System/Library/Fonts/Hiragino Sans GB.ttc",
            "/System/Library/Fonts/STHeiti Light.ttc",
            "/Library/Fonts/Arial Unicode.ttf",
        ]
    )

    seen: set[str] = set()
    for cand in candidates:
        if cand in seen:
            continue
        seen.add(cand)
        if _can_load_font(cand):
            return cand
    return None


def get_env_health() -> dict[str, Any]:
    """收集 FFmpeg/FFprobe/PyAV/中文字体就绪状态（供 /healthz 返回）。"""
    ffmpeg_path: str | None = None
    ffmpeg_version = ""
    try:
        ffmpeg_path = resolve_ffmpeg()
        out = subprocess.check_output(
            [ffmpeg_path, "-version"], stderr=subprocess.STDOUT, text=True, timeout=5
        )
        ffmpeg_version = out.splitlines()[0].strip() if out else ""
    except Exception:
        ffmpeg_path = None

    ffprobe_path = resolve_ffprobe()
    pyav_available = False
    try:
        import av  # type: ignore  # noqa: F401

        pyav_available = True
    except Exception:
        pyav_available = False

    font_path = resolve_cjk_font()
    return {
        "ok": bool(ffmpeg_path),
        "ffmpeg_ready": bool(ffmpeg_path),
        "ffmpeg_bin": ffmpeg_path,
        "ffmpeg_version": ffmpeg_version,
        "ffprobe_ready": bool(ffprobe_path),
        "ffprobe_bin": ffprobe_path,
        "probe_fallback_pyav": pyav_available,
        "cjk_font_ready": bool(font_path),
        "cjk_font_path": font_path,
    }
