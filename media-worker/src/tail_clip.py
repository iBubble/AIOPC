"""V3 动态尾片惯性接力提取模块（FFmpeg 精确末尾裁切 + 体积硬控 < 5MB + 输入路径安全校验）。"""

from __future__ import annotations

import json
import os
import stat
import subprocess
import tempfile
from pathlib import Path
from typing import Any

from src.config import MediaWorkerError
from src.media_env import resolve_ffprobe
from src.probe import ensure_output_parent, probe_media, run_ffmpeg

_FIVE_MB_BYTES = 5 * 1024 * 1024
_ALLOWED_INPUT_VIDEO_EXTS = {".mp4", ".mov", ".mkv", ".webm", ".avi", ".m4v", ".ts", ".flv"}
_BLOCKED_SYSTEM_PREFIXES = (
    "/etc",
    "/private/etc",
    "/proc",
    "/sys",
    "/dev",
    "/bin",
    "/sbin",
    "/usr/bin",
    "/usr/sbin",
    "/boot",
    "/System",
    "/Library",
)


def _even(val: int) -> int:
    return max(2, int(round(val / 2.0)) * 2)


def _configured_allowed_roots() -> list[Path]:
    """读取可选白名单根目录环境变量 OPC_MEDIA_ALLOWED_ROOTS。"""
    raw = (os.getenv("OPC_MEDIA_ALLOWED_ROOTS") or os.getenv("OPC_ALLOWED_MEDIA_ROOTS") or "").strip()
    if not raw:
        return []
    parts = [p.strip() for chunk in raw.split(",") for p in chunk.split(os.pathsep) if p.strip()]
    return [Path(p).resolve(strict=False) for p in parts]


def validate_safe_media_path(
    raw_path: str,
    *,
    must_exist: bool = False,
    allowed_exts: set[str] | None = None,
    label: str = "文件路径",
) -> Path:
    """严格校验媒体文件路径安全性，拦截路径穿越、FFmpeg 参数注入、特殊设备文件与敏感系统目录。"""
    cleaned = (raw_path or "").strip()
    if not cleaned or any(ord(ch) < 32 for ch in cleaned):
        raise MediaWorkerError(f"{label}包含空值或控制字符", status_code=400, error_code="INVALID_PATH")
    if cleaned.startswith("-"):
        raise MediaWorkerError(f"{label}非法：禁止以 '-' 开头", status_code=400, error_code="INVALID_PATH")

    raw_p = Path(cleaned)
    if not raw_p.is_absolute():
        raise MediaWorkerError(f"{label}必须为绝对路径: {cleaned}", status_code=400, error_code="INVALID_PATH")
    if ".." in raw_p.parts:
        raise MediaWorkerError(f"{label}禁止包含路径穿越段 '..': {cleaned}", status_code=400, error_code="INVALID_PATH")

    resolved = raw_p.resolve(strict=False)
    res_str = str(resolved)
    for prefix in _BLOCKED_SYSTEM_PREFIXES:
        if res_str == prefix or res_str.startswith(prefix + "/"):
            raise MediaWorkerError(
                f"安全拦截：{label}禁止访问系统目录 ({resolved})",
                status_code=403,
                error_code="PATH_NOT_ALLOWED",
            )

    allowed_roots = _configured_allowed_roots()
    if allowed_roots and not any(resolved.is_relative_to(root) for root in allowed_roots):
        raise MediaWorkerError(
            f"安全拦截：{label}超出允许根目录白名单 ({resolved})",
            status_code=403,
            error_code="PATH_NOT_ALLOWED",
        )

    if allowed_exts and resolved.suffix.lower() not in allowed_exts:
        raise MediaWorkerError(
            f"{label}扩展名不受支持: {resolved.suffix or '无'}",
            status_code=400,
            error_code="INVALID_EXTENSION",
        )

    if must_exist:
        if not resolved.exists():
            raise MediaWorkerError(f"{label}不存在: {resolved}", status_code=404, error_code="FILE_NOT_FOUND")
        st = resolved.stat()
        if not stat.S_ISREG(st.st_mode):
            raise MediaWorkerError(f"{label}必须为普通文件: {resolved}", status_code=400, error_code="UNSAFE_FILE_TYPE")
    return resolved


def _compute_scaled_dims(src_w: int, src_h: int, max_long_edge: int | None) -> tuple[int, int] | None:
    """按长边上限等比计算偶数输出尺寸，避免在滤镜表达式中引入平台差异。"""
    if not max_long_edge or src_w <= 0 or src_h <= 0 or max(src_w, src_h) <= max_long_edge:
        return None
    scale = max_long_edge / float(max(src_w, src_h))
    return _even(int(round(src_w * scale))), _even(int(round(src_h * scale)))


def _measure_video_duration(video_path: Path, fallback_dur: float) -> float:
    """优先精确读取视频轨真实时长，防止音轨编码填充（AAC priming）高估尾片实际视频长度。"""
    ffprobe_bin = resolve_ffprobe()
    if ffprobe_bin:
        try:
            proc = subprocess.run(
                [ffprobe_bin, "-v", "quiet", "-select_streams", "v:0", "-print_format", "json", "-show_streams", str(video_path)],
                capture_output=True, text=True, timeout=15,
            )
            if proc.returncode == 0 and proc.stdout.strip():
                streams = (json.loads(proc.stdout) or {}).get("streams") or []
                if streams and streams[0].get("duration"):
                    dur = float(streams[0]["duration"])
                    if dur > 0:
                        return round(dur, 4)
        except Exception:
            pass
    try:
        import av  # type: ignore

        with av.open(str(video_path)) as container:
            if container.streams.video:
                vs = container.streams.video[0]
                if vs.duration and vs.time_base:
                    dur = float(vs.duration * vs.time_base)
                    if dur > 0:
                        return round(dur, 4)
                rate = vs.average_rate or vs.base_rate
                if vs.frames > 0 and rate:
                    return round(float(vs.frames / float(rate)), 4)
    except Exception:
        pass
    return round(max(0.0, float(fallback_dur)), 4)


def extract_tail_clip(
    input_path: str,
    output_path: str,
    tail_sec: float = 2.2,
    keep_audio: bool = False,
    max_size_bytes: int = _FIVE_MB_BYTES,
) -> dict[str, Any]:
    """使用 FFmpeg 精确截出视频末尾 1.0s–5.0s（默认 2.2s）MP4 片段，硬控体积严格 < 5MB。"""
    safe_in = validate_safe_media_path(
        input_path,
        must_exist=True,
        allowed_exts=_ALLOWED_INPUT_VIDEO_EXTS,
        label="输入视频",
    )
    safe_out = validate_safe_media_path(
        output_path,
        must_exist=False,
        allowed_exts={".mp4"},
        label="尾片输出路径",
    )
    ensure_output_parent(str(safe_out))

    meta = probe_media(str(safe_in))
    if not meta.get("has_video"):
        raise MediaWorkerError("输入文件不含有效视频流", status_code=400, error_code="NO_VIDEO_STREAM")
    src_dur = _measure_video_duration(safe_in, float(meta.get("duration_sec") or 0.0))
    if src_dur <= 0.0:
        raise MediaWorkerError("输入视频时长无效，无法截取尾片", status_code=400, error_code="INVALID_DURATION")

    req_tail = max(1.0, min(float(tail_sec), 5.0))
    eff_tail = min(req_tail, src_dur)
    start_sec = max(0.0, src_dur - eff_tail)
    effective_audio = bool(keep_audio and meta.get("has_audio"))

    eff_max_bytes = max(32 * 1024, min(int(max_size_bytes), _FIVE_MB_BYTES))
    audio_kbps = 128 if effective_audio else 0
    total_kbps = max(160, int((eff_max_bytes * 8 * 0.85) / max(eff_tail, 0.5) / 1000))
    base_v_kbps = max(96, total_kbps - audio_kbps)

    src_w = int(meta.get("width") or 0)
    src_h = int(meta.get("height") or 0)
    # 逐档降码率/长边重试：首档保留原画幅精编，若超限则自动压缩以确保严格 < 5MB
    profiles: tuple[tuple[int, int | None, float], ...] = (
        (22, None, 1.0),
        (28, 1280, 0.72),
        (33, 720, 0.45),
    )

    tmp_fd, tmp_name = tempfile.mkstemp(prefix=".tail_tmp_", suffix=".mp4", dir=str(safe_out.parent))
    os.close(tmp_fd)
    tmp_path = Path(tmp_name)
    try:
        chosen_size = 0
        for crf, max_edge, rate_scale in profiles:
            cap_kbps = max(80, int(base_v_kbps * rate_scale))
            scaled = _compute_scaled_dims(src_w, src_h, max_edge)
            vf_parts = [f"scale={scaled[0]}:{scaled[1]}:flags=lanczos"] if scaled else []
            vf_parts.append("setsar=1")
            cmd = [
                "-ss", f"{start_sec:.4f}",
                "-i", str(safe_in),
                "-t", f"{eff_tail:.4f}",
                "-vf", ",".join(vf_parts),
                "-c:v", "libx264", "-preset", "fast", "-crf", str(crf),
                "-maxrate", f"{cap_kbps}k", "-bufsize", f"{cap_kbps * 2}k",
                "-pix_fmt", "yuv420p", "-movflags", "+faststart",
            ]
            if effective_audio:
                cmd.extend(["-c:a", "aac", "-b:a", "128k"])
            else:
                cmd.append("-an")
            cmd.append(str(tmp_path))
            run_ffmpeg(cmd)
            chosen_size = tmp_path.stat().st_size if tmp_path.is_file() else 0
            if 0 < chosen_size < eff_max_bytes:
                tmp_path.replace(safe_out)
                break
        else:
            raise MediaWorkerError(
                f"尾片输出体积 {chosen_size} 字节超出上限 {eff_max_bytes} 字节",
                status_code=422,
                error_code="TAIL_CLIP_TOO_LARGE",
            )
    finally:
        tmp_path.unlink(missing_ok=True)

    out_meta = probe_media(str(safe_out))
    actual_dur = _measure_video_duration(safe_out, float(out_meta.get("duration_sec") or 0.0))
    return {
        "input_path": str(safe_in),
        "output_path": str(safe_out),
        "start_sec": round(start_sec, 4),
        "requested_tail_sec": round(req_tail, 4),
        "actual_duration_sec": actual_dur,
        "source_duration_sec": round(src_dur, 4),
        "keep_audio": effective_audio,
        "size_bytes": int(out_meta["size_bytes"]),
        "max_size_bytes": eff_max_bytes,
        "within_size_limit": int(out_meta["size_bytes"]) < _FIVE_MB_BYTES,
        "media": out_meta,
    }
