"""标准化剪映专业版草稿（多视频/多音频/多字幕轨、变速与关键帧、bundle_media 占位符校验）ZIP 导出器。"""

from __future__ import annotations

import json
import os
import time
import uuid
import zipfile
from collections import defaultdict
from pathlib import Path
from typing import Any

from src.config import MediaWorkerError
from src.probe import ensure_output_parent

_DRAFT_PLACEHOLDER = "##_draftpath_placeholder_0E685133-18CE-45ED-8CB8-2904A212EC80_##"

_KEYFRAME_PROP_MAP: dict[str, str] = {
    "volume": "KFTypeVolume",
    "scale": "KFTypeScaleX",
    "scale_x": "KFTypeScaleX",
    "scale_y": "KFTypeScaleY",
    "position_x": "KFTypePositionX",
    "x": "KFTypePositionX",
    "position_y": "KFTypePositionY",
    "y": "KFTypePositionY",
    "alpha": "KFTypeAlpha",
    "opacity": "KFTypeAlpha",
    "rotation": "KFTypeRotation",
}


def _sec_to_us(sec: float) -> int:
    """将秒数转换为剪映标准微秒整数。"""
    return max(0, int(round(sec * 1_000_000)))


def _as_float(val: Any, default: float) -> float:
    if val is None or val == "":
        return default
    return float(val)


def _as_int(val: Any, default: int) -> int:
    if val is None or val == "":
        return default
    return int(val)


def _build_text_material(mat_id: str, text: str) -> dict[str, Any]:
    """构造剪映专业版字幕文本素材条目。"""
    rich_content = json.dumps(
        {
            "text": text,
            "styles": [{"fill": {"content": {"solid": {"color": [1.0, 1.0, 1.0]}}}, "range": [0, len(text)], "size": 8.0}],
        },
        ensure_ascii=False,
    )
    return {
        "id": mat_id,
        "type": "subtitle",
        "content": rich_content,
        "text_alpha": 1.0,
        "alignment": 1,
        "font_size": 8.0,
        "global_alpha": 1.0,
        "letter_spacing": 0.0,
        "line_spacing": 0.02,
    }


def _build_common_keyframes(raw_kfs: list[Any]) -> tuple[list[dict[str, Any]], int]:
    """将片段关键帧列表转换为剪映 common_keyframes 分组结构。"""
    grouped: dict[str, list[dict[str, Any]]] = defaultdict(list)
    total = 0
    for item in raw_kfs:
        if not isinstance(item, dict):
            continue
        raw_prop = str(item.get("property") or item.get("prop") or "volume").strip().lower()
        prop_type = _KEYFRAME_PROP_MAP.get(raw_prop, raw_prop or "KFTypeVolume")
        t_us = _sec_to_us(_as_float(item.get("time_sec") if item.get("time_sec") is not None else item.get("time"), 0.0))
        val = _as_float(item.get("value"), 1.0)
        easing = str(item.get("easing") or "Line")
        grouped[prop_type].append(
            {
                "id": str(uuid.uuid4()).upper(),
                "time_offset": t_us,
                "values": [val],
                "curveType": easing,
                "left_control": {"x": 0.0, "y": 0.0},
                "right_control": {"x": 0.0, "y": 0.0},
            }
        )
        total += 1
    out: list[dict[str, Any]] = []
    for prop_type, kf_list in grouped.items():
        kf_list.sort(key=lambda k: k["time_offset"])
        out.append({"id": str(uuid.uuid4()).upper(), "material_id": "", "property_type": prop_type, "keyframe_list": kf_list})
    return out, total


def _verify_bundle_placeholders(
    materials: list[dict[str, Any]],
    bundled_arcs: set[str],
    bundle_media: bool,
) -> bool:
    """校验随包打包媒体的占位符路径规范性及与压缩包实体的 1:1 对应关系。"""
    if not bundle_media:
        return True
    prefix = f"{_DRAFT_PLACEHOLDER}/media/"
    for mat in materials:
        p = str(mat.get("path") or "")
        if p.startswith(_DRAFT_PLACEHOLDER):
            if not p.startswith(prefix):
                return False
            rel = p[len(_DRAFT_PLACEHOLDER) + 1 :]
            if ".." in rel.split("/") or rel not in bundled_arcs:
                return False
    return True


def export_jianying_zip(
    project_name: str,
    output_zip_path: str,
    width: int,
    height: int,
    fps: float,
    clips: list[dict[str, Any]],
    subtitles: list[dict[str, Any]],
    bundle_media: bool = False,
    strict_bundle: bool = False,
) -> dict[str, Any]:
    """生成剪映专业版多轨标准草稿目录并打包为可下载 ZIP。"""
    out_zip = ensure_output_parent(output_zip_path)
    draft_id = str(uuid.uuid4()).upper()
    now_us = int(time.time() * 1_000_000)

    video_materials: list[dict[str, Any]] = []
    audio_materials: list[dict[str, Any]] = []
    text_materials: list[dict[str, Any]] = []
    speed_materials: list[dict[str, Any]] = []
    video_tracks_map: dict[int, list[dict[str, Any]]] = defaultdict(list)
    audio_tracks_map: dict[int, list[dict[str, Any]]] = defaultdict(list)
    text_tracks_map: dict[int, list[dict[str, Any]]] = defaultdict(list)
    track_cursors: dict[tuple[str, int], int] = defaultdict(int)

    bundled_files: list[tuple[str, Path]] = []
    missing_media: list[str] = []
    path_notes: list[str] = []
    keyframe_count = 0

    for idx, clip in enumerate(clips, start=1):
        meta = dict(clip.get("metadata") or {})
        raw_t = str(clip.get("track_type") or "video").strip().lower()
        track_type = "text" if raw_t in {"subtitle", "text"} else ("audio" if raw_t == "audio" else "video")
        track_idx = max(0, _as_int(clip.get("track_index") if clip.get("track_index") is not None else meta.get("track_index"), 0))

        mat_id = str(uuid.uuid4()).upper()
        seg_id = str(uuid.uuid4()).upper()
        raw_path = str(clip["media_path"])
        src_in_us = _sec_to_us(_as_float(clip.get("source_in_sec"), 0.0))
        dur_us = _sec_to_us(_as_float(clip.get("duration_sec"), 0.0))
        speed = max(0.1, min(10.0, _as_float(clip.get("speed") if clip.get("speed") is not None else meta.get("speed"), 1.0)))
        target_dur_us = dur_us if abs(speed - 1.0) < 1e-4 else max(1, int(round(dur_us / speed)))
        volume = max(0.0, min(4.0, float(clip.get("volume", 1.0))))
        clip_name = str(clip.get("name") or Path(raw_path).name or f"clip_{idx}")

        speed_id = str(uuid.uuid4()).upper()
        speed_materials.append({"id": speed_id, "mode": 0, "speed": round(speed, 4), "type": "speed"})
        raw_kfs = clip.get("keyframes") if clip.get("keyframes") is not None else meta.get("keyframes")
        common_kfs, kf_added = _build_common_keyframes(raw_kfs if isinstance(raw_kfs, list) else [])
        keyframe_count += kf_added

        start_us = (
            _sec_to_us(float(clip["timeline_start_sec"]))
            if clip.get("timeline_start_sec") is not None
            else track_cursors[(track_type, track_idx)]
        )
        track_cursors[(track_type, track_idx)] = max(track_cursors[(track_type, track_idx)], start_us + target_dur_us)

        if track_type == "text":
            text_materials.append(_build_text_material(mat_id, str(meta.get("text") or clip_name)))
            text_tracks_map[track_idx].append(
                {
                    "id": seg_id, "material_id": mat_id,
                    "source_timerange": {"start": 0, "duration": target_dur_us},
                    "target_timerange": {"start": start_us, "duration": target_dur_us},
                    "common_keyframes": common_kfs, "visible": True,
                }
            )
            continue

        effective_path = raw_path
        if bundle_media:
            p_real = Path(raw_path)
            if p_real.is_file():
                arc_rel = f"media/{idx:02d}_{p_real.name}"
                bundled_files.append((arc_rel, p_real))
                effective_path = f"{_DRAFT_PLACEHOLDER}/{arc_rel}"
            else:
                missing_media.append(raw_path)
        path_notes.append(f"- [{track_type.upper()}#{track_idx + 1}] {clip_name} -> {raw_path}")

        seg_obj = {
            "id": seg_id, "material_id": mat_id,
            "source_timerange": {"start": src_in_us, "duration": dur_us},
            "target_timerange": {"start": start_us, "duration": target_dur_us},
            "volume": volume, "speed": round(speed, 4),
            "extra_material_refs": [speed_id], "common_keyframes": common_kfs, "visible": True,
        }
        if track_type == "audio":
            audio_materials.append({"id": mat_id, "name": clip_name, "path": effective_path, "duration": dur_us, "type": "extract_music"})
            audio_tracks_map[track_idx].append(seg_obj)
        else:
            video_materials.append({"id": mat_id, "material_name": clip_name, "path": effective_path, "duration": dur_us, "width": width, "height": height, "type": "video"})
            video_tracks_map[track_idx].append(seg_obj)

    if strict_bundle and missing_media:
        raise MediaWorkerError(f"bundle_media 缺失物理源文件: {missing_media[0]}", status_code=400, error_code="BUNDLE_MEDIA_MISSING")

    max_sub_us = 0
    for cue in subtitles:
        s_us = _sec_to_us(float(cue["start_sec"]))
        e_us = _sec_to_us(float(cue["end_sec"]))
        if e_us <= s_us:
            continue
        t_idx = max(0, int(cue.get("track_index") or 0))
        mat_id = str(uuid.uuid4()).upper()
        text_materials.append(_build_text_material(mat_id, str(cue["text"])))
        text_tracks_map[t_idx].append(
            {
                "id": str(uuid.uuid4()).upper(), "material_id": mat_id,
                "source_timerange": {"start": 0, "duration": e_us - s_us},
                "target_timerange": {"start": s_us, "duration": e_us - s_us},
                "visible": True,
            }
        )
        max_sub_us = max(max_sub_us, e_us)

    total_us = max([max_sub_us, *track_cursors.values()]) if (track_cursors or max_sub_us) else 0
    tracks: list[dict[str, Any]] = []
    for t_idx in sorted(video_tracks_map):
        tracks.append({"id": str(uuid.uuid4()).upper(), "type": "video", "attribute": 0, "flag": 0, "segments": video_tracks_map[t_idx]})
    for t_idx in sorted(audio_tracks_map):
        tracks.append({"id": str(uuid.uuid4()).upper(), "type": "audio", "attribute": 0, "flag": 0, "segments": audio_tracks_map[t_idx]})
    for t_idx in sorted(text_tracks_map):
        tracks.append({"id": str(uuid.uuid4()).upper(), "type": "text", "attribute": 0, "flag": 0, "segments": text_tracks_map[t_idx]})

    bundled_arcs = {arc for arc, _ in bundled_files}
    placeholder_verified = _verify_bundle_placeholders(video_materials + audio_materials, bundled_arcs, bundle_media)
    if bundle_media and not placeholder_verified:
        raise MediaWorkerError("bundle_media 占位符路径校验未通过", status_code=500, error_code="BUNDLE_PLACEHOLDER_INVALID")

    draft_content = {
        "id": draft_id, "version": 360000, "new_version": "110.0.0", "name": project_name,
        "fps": fps, "duration": total_us,
        "canvas_config": {"width": width, "height": height, "ratio": "original"},
        "materials": {"videos": video_materials, "audios": audio_materials, "texts": text_materials, "speeds": speed_materials},
        "tracks": tracks,
        "extra_info": {
            "generator": "AI-OPC Media Worker", "schema": "jianying-pro-v2",
            "bundle_media": bundle_media, "placeholder_verified": placeholder_verified, "missing_media": missing_media,
        },
    }
    draft_meta_info = {
        "draft_id": draft_id, "draft_name": project_name, "draft_fold_path": "", "draft_root_path": "",
        "draft_removable_storage_device": "", "tm_draft_create": now_us, "tm_draft_modified": now_us, "tm_duration": total_us,
        "draft_materials": [
            {"type": 0, "value": [{"id": m["id"], "file_Path": m["path"], "duration": m["duration"], "width": width, "height": height} for m in video_materials]},
            {"type": 3, "value": [{"id": m["id"], "file_Path": m["path"], "duration": m["duration"]} for m in audio_materials]},
            {"type": 8, "value": [{"id": m["id"], "extra_info": m["content"]} for m in text_materials]},
        ],
    }
    readme_text = (
        f"# 剪映专业版草稿导入与素材路径说明\n"
        f"工程名称：{project_name}\n草稿编号：{draft_id}\n分辨率：{width}x{height} @ {fps}fps\n"
        f"总时长：{round(total_us / 1_000_000, 3)} 秒\n\n"
        f"## 导入步骤\n"
        f"1. 将本压缩包解压为独立文件夹，复制至剪映专业版草稿目录（macOS: ~/Movies/JianyingPro/User Data/Projects/com.lveditor.draft/ ；Windows: JianyingPro Drafts/）。\n"
        f"2. 打开剪映专业版即可在草稿列表看到「{project_name}」；如提示素材离线，按以下清单一键重新链接即可。\n\n"
        f"## 原始素材路径清单\n" + "\n".join(path_notes) + "\n"
    )

    files_in_zip = ["draft_content.json", "draft_meta_info.json", "README_路径说明.txt"]
    with zipfile.ZipFile(out_zip, mode="w", compression=zipfile.ZIP_DEFLATED) as zf:
        zf.writestr("draft_content.json", json.dumps(draft_content, ensure_ascii=False, indent=2))
        zf.writestr("draft_meta_info.json", json.dumps(draft_meta_info, ensure_ascii=False, indent=2))
        zf.writestr("README_路径说明.txt", readme_text)
        for arc_rel, real_p in bundled_files:
            zf.write(real_p, arcname=arc_rel)
            files_in_zip.append(arc_rel)

    return {
        "draft_id": draft_id, "project_name": project_name, "output_zip_path": str(out_zip),
        "duration_sec": round(total_us / 1_000_000, 3),
        "video_clips": sum(len(s) for s in video_tracks_map.values()),
        "audio_clips": sum(len(s) for s in audio_tracks_map.values()),
        "subtitle_count": sum(len(s) for s in text_tracks_map.values()),
        "video_tracks": len(video_tracks_map), "audio_tracks": len(audio_tracks_map), "text_tracks": len(text_tracks_map),
        "keyframe_count": keyframe_count, "bundle_media": bundle_media,
        "bundled_media_count": len(bundled_files), "placeholder_verified": placeholder_verified, "missing_media": missing_media,
        "files_in_zip": files_in_zip, "size_bytes": os.path.getsize(out_zip),
    }
