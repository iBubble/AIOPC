"""媒体探针多后端实现：ffprobe、PyAV 及 ffmpeg -i 正则解析兜底。"""

from __future__ import annotations

import json
import re
import subprocess
from typing import Any

from src.media_env import resolve_ffmpeg, resolve_ffprobe


def parse_fraction(val: str | None) -> float:
    """将 FFprobe 帧率分数字符串（如 30000/1001）解析为浮点数。"""
    if not val or val in {"0/0", "N/A"}:
        return 0.0
    if "/" in val:
        num, den = val.split("/", 1)
        try:
            den_f = float(den)
            return round(float(num) / den_f, 4) if den_f else 0.0
        except ValueError:
            return 0.0
    try:
        return round(float(val), 4)
    except ValueError:
        return 0.0


def probe_via_ffprobe(file_path: str) -> dict[str, Any] | None:
    """优先使用系统 ffprobe 提取完整流与封装元数据。"""
    ffprobe_bin = resolve_ffprobe()
    if not ffprobe_bin:
        return None
    cmd = [
        ffprobe_bin,
        "-v",
        "quiet",
        "-print_format",
        "json",
        "-show_format",
        "-show_streams",
        file_path,
    ]
    proc = subprocess.run(cmd, capture_output=True, text=True, timeout=30)
    if proc.returncode != 0 or not proc.stdout.strip():
        return None
    payload = json.loads(proc.stdout)
    streams = payload.get("streams") or []
    fmt = payload.get("format") or {}
    v_stream = next((s for s in streams if s.get("codec_type") == "video"), None)
    a_stream = next((s for s in streams if s.get("codec_type") == "audio"), None)

    duration = float(fmt.get("duration") or 0.0)
    if duration <= 0 and v_stream and v_stream.get("duration"):
        duration = float(v_stream["duration"])
    if duration <= 0 and a_stream and a_stream.get("duration"):
        duration = float(a_stream["duration"])

    fps = 0.0
    if v_stream:
        fps = parse_fraction(v_stream.get("avg_frame_rate")) or parse_fraction(
            v_stream.get("r_frame_rate")
        )
    return {
        "width": int(v_stream.get("width", 0)) if v_stream else 0,
        "height": int(v_stream.get("height", 0)) if v_stream else 0,
        "fps": fps,
        "duration_sec": round(duration, 4),
        "video_codec": str(v_stream.get("codec_name", "")) if v_stream else "",
        "audio_codec": str(a_stream.get("codec_name", "")) if a_stream else "",
        "audio_sample_rate": int(a_stream.get("sample_rate", 0)) if a_stream else 0,
        "audio_channels": int(a_stream.get("channels", 0)) if a_stream else 0,
        "has_video": v_stream is not None,
        "has_audio": a_stream is not None,
        "bit_rate": int(fmt.get("bit_rate") or 0),
        "probe_backend": "ffprobe",
    }


def probe_via_pyav(file_path: str) -> dict[str, Any] | None:
    """回退方案一：通过 PyAV（av.open）读取容器流元数据。"""
    try:
        import av  # type: ignore
    except Exception:
        return None
    try:
        with av.open(file_path) as container:
            v_stream = container.streams.video[0] if container.streams.video else None
            a_stream = container.streams.audio[0] if container.streams.audio else None
            duration = (container.duration / 1_000_000.0) if container.duration else 0.0
            if duration <= 0 and v_stream and v_stream.duration and v_stream.time_base:
                duration = float(v_stream.duration * v_stream.time_base)
            if duration <= 0 and a_stream and a_stream.duration and a_stream.time_base:
                duration = float(a_stream.duration * a_stream.time_base)

            fps = 0.0
            if v_stream:
                rate = v_stream.average_rate or v_stream.base_rate
                fps = round(float(rate), 4) if rate else 0.0
            return {
                "width": int(v_stream.width) if v_stream else 0,
                "height": int(v_stream.height) if v_stream else 0,
                "fps": fps,
                "duration_sec": round(duration, 4),
                "video_codec": str(v_stream.codec_context.name) if v_stream else "",
                "audio_codec": str(a_stream.codec_context.name) if a_stream else "",
                "audio_sample_rate": int(a_stream.rate or 0) if a_stream else 0,
                "audio_channels": int(a_stream.channels or 0) if a_stream else 0,
                "has_video": v_stream is not None,
                "has_audio": a_stream is not None,
                "bit_rate": int(container.bit_rate or 0),
                "probe_backend": "pyav",
            }
    except Exception:
        return None


def probe_via_ffmpeg_stderr(file_path: str) -> dict[str, Any]:
    """回退方案二：执行 ffmpeg -i 并解析标准错误流媒体信息。"""
    ffmpeg_bin = resolve_ffmpeg()
    proc = subprocess.run(
        [ffmpeg_bin, "-hide_banner", "-i", file_path],
        capture_output=True,
        text=True,
        timeout=30,
    )
    text = proc.stderr or ""
    dur_m = re.search(r"Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)", text)
    duration = 0.0
    if dur_m:
        duration = int(dur_m.group(1)) * 3600 + int(dur_m.group(2)) * 60 + float(dur_m.group(3))

    v_line = next((l for l in text.splitlines() if "Video:" in l), "")
    a_line = next((l for l in text.splitlines() if "Audio:" in l), "")
    width, height, fps, v_codec = 0, 0, 0.0, ""
    if v_line:
        cm = re.search(r"Video:\s*([a-zA-Z0-9_]+)", v_line)
        v_codec = cm.group(1) if cm else ""
        dm = re.search(r",\s*(\d{2,5})x(\d{2,5})(?:\s|,|\[)", v_line)
        if dm:
            width, height = int(dm.group(1)), int(dm.group(2))
        fm = re.search(r"(\d+(?:\.\d+)?)\s*(?:fps|tbr)", v_line)
        if fm:
            fps = round(float(fm.group(1)), 4)

    a_codec, sample_rate, channels = "", 0, 0
    if a_line:
        cm = re.search(r"Audio:\s*([a-zA-Z0-9_]+)", a_line)
        a_codec = cm.group(1) if cm else ""
        sm = re.search(r"(\d+)\s*Hz", a_line)
        sample_rate = int(sm.group(1)) if sm else 0
        if "stereo" in a_line:
            channels = 2
        elif "mono" in a_line:
            channels = 1
        else:
            chm = re.search(r"(\d+)\s*channels", a_line)
            channels = int(chm.group(1)) if chm else 0

    return {
        "width": width,
        "height": height,
        "fps": fps,
        "duration_sec": round(duration, 4),
        "video_codec": v_codec,
        "audio_codec": a_codec,
        "audio_sample_rate": sample_rate,
        "audio_channels": channels,
        "has_video": bool(v_line),
        "has_audio": bool(a_line),
        "bit_rate": 0,
        "probe_backend": "ffmpeg_stderr",
    }
