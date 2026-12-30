"""符合 OpenTimelineIO Schema 0.16 的多轨与 Marker 标准 .otio JSON 导出器。"""

from __future__ import annotations

import json
import os
from collections import defaultdict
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


def _as_float(val: Any, default: float) -> float:
    if val is None or val == "":
        return default
    return float(val)


def _as_int(val: Any, default: int) -> int:
    if val is None or val == "":
        return default
    return int(val)


def _build_marker(
    name: str, start_sec: float, duration_sec: float, fps: float, color: str, comment: str, meta: dict[str, Any]
) -> dict[str, Any]:
    return {
        "OTIO_SCHEMA": "Marker.2",
        "name": name,
        "color": (color or "CYAN").upper(),
        "comment": comment,
        "marked_range": _time_range(start_sec, max(0.0, duration_sec), fps),
        "metadata": meta,
    }


def _build_track(
    name: str, kind: str, track_clips: list[dict[str, Any]], fps: float
) -> tuple[dict[str, Any], float]:
    """按时间线偏移构造单个 OTIO Track.1，支持 Gap.1 空隙填充与 LinearTimeWarp.1 变速效果。"""
    children: list[dict[str, Any]] = []
    cursor_sec = 0.0

    for idx, clip in enumerate(track_clips, start=1):
        meta = dict(clip.get("metadata") or {})
        start_sec = float(clip["timeline_start_sec"]) if clip.get("timeline_start_sec") is not None else cursor_sec
        dur_sec = float(clip["duration_sec"])
        src_in = float(clip.get("source_in_sec", 0.0))
        speed = max(0.1, min(10.0, _as_float(clip.get("speed") if clip.get("speed") is not None else meta.get("speed"), 1.0)))
        timeline_dur = dur_sec if abs(speed - 1.0) < 1e-4 else dur_sec / speed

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
        effects: list[dict[str, Any]] = []
        if abs(speed - 1.0) >= 1e-4:
            effects.append(
                {
                    "OTIO_SCHEMA": "LinearTimeWarp.1",
                    "name": "speed",
                    "effect_name": "LinearTimeWarp",
                    "time_scalar": round(speed, 4),
                    "metadata": {},
                }
            )
        raw_kfs = clip.get("keyframes") if clip.get("keyframes") is not None else meta.get("keyframes")
        clip_meta = {**meta, "volume": float(clip.get("volume", 1.0))}
        if isinstance(raw_kfs, list) and raw_kfs:
            clip_meta["keyframes"] = raw_kfs

        children.append(
            {
                "OTIO_SCHEMA": "Clip.2",
                "name": clip_name,
                "metadata": clip_meta,
                "source_range": _time_range(src_in, dur_sec, fps),
                "effects": effects,
                "markers": [],
                "enabled": True,
                "media_references": {"DEFAULT_MEDIA": ext_ref},
                "active_media_reference_key": "DEFAULT_MEDIA",
            }
        )
        cursor_sec = max(cursor_sec, start_sec + timeline_dur)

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
    markers: list[dict[str, Any]] | None = None,
) -> dict[str, Any]:
    """生成并落盘符合 OpenTimelineIO Schema 0.16 的多轨与 Marker .otio JSON 文件。"""
    out = ensure_output_parent(output_path)
    v_groups: dict[int, list[dict[str, Any]]] = defaultdict(list)
    a_groups: dict[int, list[dict[str, Any]]] = defaultdict(list)
    for c in clips:
        meta = dict(c.get("metadata") or {})
        t_idx = max(0, _as_int(c.get("track_index") if c.get("track_index") is not None else meta.get("track_index"), 0))
        if str(c.get("track_type", "video")).lower() == "audio":
            a_groups[t_idx].append(c)
        else:
            v_groups[t_idx].append(c)

    if not v_groups:
        v_groups[0] = []

    tracks_children: list[dict[str, Any]] = []
    v_track_map: dict[int, dict[str, Any]] = {}
    a_track_map: dict[int, dict[str, Any]] = {}
    max_dur = 0.0

    for idx_pos, t_idx in enumerate(sorted(v_groups), start=1):
        tr, tdur = _build_track(f"Video {idx_pos}", "Video", v_groups[t_idx], fps)
        tracks_children.append(tr)
        v_track_map[t_idx] = tr
        max_dur = max(max_dur, tdur)

    for idx_pos, t_idx in enumerate(sorted(a_groups), start=1):
        tr, tdur = _build_track(f"Audio {idx_pos}", "Audio", a_groups[t_idx], fps)
        tracks_children.append(tr)
        a_track_map[t_idx] = tr
        max_dur = max(max_dur, tdur)

    sub_markers_count = 0
    extra_markers_count = 0
    default_v_track = v_track_map[min(v_track_map)]

    for idx, cue in enumerate(subtitles, start=1):
        s_t = float(cue["start_sec"])
        e_t = float(cue["end_sec"])
        if e_t <= s_t:
            continue
        max_dur = max(max_dur, e_t)
        t_idx = max(0, int(cue.get("track_index") or 0))
        target_tr = v_track_map.get(t_idx, default_v_track)
        target_tr["markers"].append(
            _build_marker(f"subtitle_{idx:03d}", s_t, e_t - s_t, fps, "CYAN", str(cue["text"]), {"type": "subtitle", "text": str(cue["text"])})
        )
        sub_markers_count += 1

    raw_markers = markers if markers is not None else (metadata or {}).get("markers")
    if isinstance(raw_markers, list):
        for idx, mk in enumerate(raw_markers, start=1):
            if not isinstance(mk, dict):
                continue
            s_t = _as_float(mk.get("start_sec"), 0.0)
            dur_t = _as_float(mk.get("duration_sec"), max(0.0, _as_float(mk.get("end_sec"), s_t) - s_t))
            t_kind = str(mk.get("track_kind") or "Video").strip().lower()
            t_idx = max(0, int(mk.get("track_index") or 0))
            target_tr = a_track_map.get(t_idx, default_v_track) if t_kind == "audio" else v_track_map.get(t_idx, default_v_track)
            target_tr["markers"].append(
                _build_marker(
                    str(mk.get("name") or f"marker_{idx:03d}"), s_t, dur_t, fps,
                    str(mk.get("color") or "YELLOW"), str(mk.get("comment") or mk.get("label") or ""),
                    dict(mk.get("metadata") or {"type": str(mk.get("type") or "marker")}),
                )
            )
            max_dur = max(max_dur, s_t + dur_t)
            extra_markers_count += 1

    total_dur = round(max_dur, 3)
    timeline = {
        "OTIO_SCHEMA": "Timeline.1", "name": project_name,
        "global_start_time": _rational_time(0.0, fps),
        "metadata": {
            "otio_schema_version": "0.16", "generator": "AI-OPC Media Worker",
            "fps": float(fps), "duration_sec": total_dur, **dict(metadata or {}),
        },
        "tracks": {
            "OTIO_SCHEMA": "Stack.1", "name": "tracks", "metadata": {},
            "source_range": None, "effects": [], "markers": [], "enabled": True, "children": tracks_children,
        },
    }
    out.write_text(json.dumps(timeline, ensure_ascii=False, indent=2), encoding="utf-8")
    return {
        "project_name": project_name, "otio_schema": "Timeline.1", "otio_schema_version": "0.16",
        "output_path": str(out), "fps": fps, "duration_sec": total_dur,
        "track_count": len(tracks_children), "video_tracks": len(v_track_map), "audio_tracks": len(a_track_map),
        "clip_count": len(clips), "subtitle_markers": sub_markers_count,
        "markers_count": sub_markers_count + extra_markers_count, "size_bytes": os.path.getsize(out),
    }
