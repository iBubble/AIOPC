"""符合 OpenTimelineIO Schema 0.16 的标准 .otio JSON 导出器。"""

from __future__ import annotations

import json
import os
from pathlib import Path
from typing import Any
from urllib.parse import quote

from src.probe import ensure_output_parent


def _rational_time(sec: float, rate: float) -> dict[str, Any]:
    """构造标准 OTIO RationalTime.1 对象。"""
    return {
        "OTIO_SCHEMA": "RationalTime.1",
        "rate": float(rate),
        "value": round(float(sec) * float(rate), 4),
    }


def _time_range(start_sec: float, duration_sec: float, rate: float) -> dict[str, Any]:
    """构造标准 OTIO TimeRange.1 对象。"""
    return {
        "OTIO_SCHEMA": "TimeRange.1",
        "start_time": _rational_time(start_sec, rate),
        "duration": _rational_time(duration_sec, rate),
    }


def _to_file_url(path_str: str) -> str:
    """将本地绝对路径转为规范 file:// URI（兼容中文路径）。"""
    if path_str.startswith(("file://", "http://", "https://")):
        return path_str
    return "file://" + quote(str(Path(path_str).resolve()), safe="/:")


def _build_track(
    name: str, kind: str, track_clips: list[dict[str, Any]], fps: float
) -> tuple[dict[str, Any], float]:
    """按时间线偏移构造单个 OTIO Track.1，自动在空隙处插入 Gap.1。"""
    children: list[dict[str, Any]] = []
    cursor_sec = 0.0

    for idx, clip in enumerate(track_clips, start=1):
        start_sec = float(clip["timeline_start_sec"]) if clip.get("timeline_start_sec") is not None else cursor_sec
        dur_sec = float(clip["duration_sec"])
        src_in = float(clip.get("source_in_sec", 0.0))

        if start_sec > cursor_sec + 1e-4:
            gap_dur = start_sec - cursor_sec
            children.append(
                {
                    "OTIO_SCHEMA": "Gap.1",
                    "name": f"gap_{idx}",
                    "metadata": {},
                    "source_range": _time_range(0.0, gap_dur, fps),
                    "effects": [],
                    "markers": [],
                    "enabled": True,
                }
            )
            cursor_sec = start_sec

        media_path = str(clip["media_path"])
        clip_name = str(clip.get("name") or Path(media_path).name or f"{kind.lower()}_{idx}")
        ext_ref = {
            "OTIO_SCHEMA": "ExternalReference.1",
            "name": clip_name,
            "metadata": {"source_path": media_path},
            "available_range": _time_range(0.0, max(src_in + dur_sec, dur_sec), fps),
            "target_url": _to_file_url(media_path),
        }
        children.append(
            {
                "OTIO_SCHEMA": "Clip.2",
                "name": clip_name,
                "metadata": {**dict(clip.get("metadata") or {}), "volume": float(clip.get("volume", 1.0))},
                "source_range": _time_range(src_in, dur_sec, fps),
                "effects": [],
                "markers": [],
                "enabled": True,
                "media_references": {"DEFAULT_MEDIA": ext_ref},
                "active_media_reference_key": "DEFAULT_MEDIA",
            }
        )
        cursor_sec = max(cursor_sec, start_sec + dur_sec)

    track = {
        "OTIO_SCHEMA": "Track.1",
        "name": name,
        "kind": kind,
        "metadata": {},
        "source_range": None,
        "effects": [],
        "markers": [],
        "enabled": True,
        "children": children,
    }
    return track, cursor_sec


def export_otio_timeline(
    project_name: str,
    output_path: str,
    fps: float,
    clips: list[dict[str, Any]],
    subtitles: list[dict[str, Any]],
    metadata: dict[str, Any] | None = None,
) -> dict[str, Any]:
    """生成并落盘符合 OpenTimelineIO Schema 0.16 的标准 .otio JSON 文件。"""
    out = ensure_output_parent(output_path)
    video_clips = [c for c in clips if str(c.get("track_type", "video")) != "audio"]
    audio_clips = [c for c in clips if str(c.get("track_type", "video")) == "audio"]

    tracks_children: list[dict[str, Any]] = []
    v_track, v_dur = _build_track("Video 1", "Video", video_clips, fps)
    tracks_children.append(v_track)

    a_dur = 0.0
    if audio_clips:
        a_track, a_dur = _build_track("Audio 1", "Audio", audio_clips, fps)
        tracks_children.append(a_track)

    markers: list[dict[str, Any]] = []
    sub_end = 0.0
    for idx, cue in enumerate(subtitles, start=1):
        s_t = float(cue["start_sec"])
        e_t = float(cue["end_sec"])
        if e_t <= s_t:
            continue
        sub_end = max(sub_end, e_t)
        markers.append(
            {
                "OTIO_SCHEMA": "Marker.2",
                "name": f"subtitle_{idx:03d}",
                "color": "CYAN",
                "comment": str(cue["text"]),
                "marked_range": _time_range(s_t, e_t - s_t, fps),
                "metadata": {"type": "subtitle", "text": str(cue["text"])},
            }
        )

    v_track["markers"] = markers
    total_dur = round(max(v_dur, a_dur, sub_end), 3)

    timeline = {
        "OTIO_SCHEMA": "Timeline.1",
        "name": project_name,
        "global_start_time": _rational_time(0.0, fps),
        "metadata": {
            "otio_schema_version": "0.16",
            "generator": "AI-OPC Media Worker",
            "fps": float(fps),
            "duration_sec": total_dur,
            **dict(metadata or {}),
        },
        "tracks": {
            "OTIO_SCHEMA": "Stack.1",
            "name": "tracks",
            "metadata": {},
            "source_range": None,
            "effects": [],
            "markers": [],
            "enabled": True,
            "children": tracks_children,
        },
    }
    out.write_text(json.dumps(timeline, ensure_ascii=False, indent=2), encoding="utf-8")
    return {
        "project_name": project_name,
        "otio_schema": "Timeline.1",
        "otio_schema_version": "0.16",
        "output_path": str(out),
        "fps": fps,
        "duration_sec": total_dur,
        "track_count": len(tracks_children),
        "clip_count": len(clips),
        "subtitle_markers": len(markers),
        "size_bytes": os.path.getsize(out),
    }
