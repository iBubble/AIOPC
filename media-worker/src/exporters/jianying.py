"""标准化剪映专业版草稿（draft_content.json + draft_meta_info.json + 路径说明）ZIP 导出器。"""

from __future__ import annotations

import json
import os
import time
import uuid
import zipfile
from pathlib import Path
from typing import Any

from src.probe import ensure_output_parent

_DRAFT_PLACEHOLDER = "##_draftpath_placeholder_0E685133-18CE-45ED-8CB8-2904A212EC80_##"


def _sec_to_us(sec: float) -> int:
    """将秒数转换为剪映标准微秒整数。"""
    return max(0, int(round(sec * 1_000_000)))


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


def export_jianying_zip(
    project_name: str,
    output_zip_path: str,
    width: int,
    height: int,
    fps: float,
    clips: list[dict[str, Any]],
    subtitles: list[dict[str, Any]],
    bundle_media: bool = False,
) -> dict[str, Any]:
    """生成剪映专业版标准草稿目录并打包为可下载 ZIP。"""
    out_zip = ensure_output_parent(output_zip_path)
    draft_id = str(uuid.uuid4()).upper()
    now_us = int(time.time() * 1_000_000)

    video_materials: list[dict[str, Any]] = []
    audio_materials: list[dict[str, Any]] = []
    text_materials: list[dict[str, Any]] = []
    video_segments: list[dict[str, Any]] = []
    audio_segments: list[dict[str, Any]] = []
    text_segments: list[dict[str, Any]] = []
    bundled_files: list[tuple[str, Path]] = []
    path_notes: list[str] = []

    cursor_video_us = 0
    cursor_audio_us = 0

    for idx, clip in enumerate(clips, start=1):
        mat_id = str(uuid.uuid4()).upper()
        seg_id = str(uuid.uuid4()).upper()
        raw_path = str(clip["media_path"])
        src_in_us = _sec_to_us(float(clip.get("source_in_sec", 0.0)))
        dur_us = _sec_to_us(float(clip["duration_sec"]))
        track_type = str(clip.get("track_type", "video"))
        clip_name = str(clip.get("name") or Path(raw_path).name or f"clip_{idx}")

        effective_path = raw_path
        if bundle_media and Path(raw_path).is_file():
            arc_rel = f"media/{idx:02d}_{Path(raw_path).name}"
            bundled_files.append((arc_rel, Path(raw_path)))
            effective_path = f"{_DRAFT_PLACEHOLDER}/{arc_rel}"
        path_notes.append(f"- [{track_type.upper()}] {clip_name} -> {raw_path}")

        if track_type == "audio":
            start_us = _sec_to_us(float(clip["timeline_start_sec"])) if clip.get("timeline_start_sec") is not None else cursor_audio_us
            cursor_audio_us = max(cursor_audio_us, start_us + dur_us)
            audio_materials.append({"id": mat_id, "name": clip_name, "path": effective_path, "duration": dur_us, "type": "extract_music"})
            audio_segments.append(
                {
                    "id": seg_id,
                    "material_id": mat_id,
                    "source_timerange": {"start": src_in_us, "duration": dur_us},
                    "target_timerange": {"start": start_us, "duration": dur_us},
                    "volume": float(clip.get("volume", 1.0)),
                    "speed": 1.0,
                    "visible": True,
                }
            )
        else:
            start_us = _sec_to_us(float(clip["timeline_start_sec"])) if clip.get("timeline_start_sec") is not None else cursor_video_us
            cursor_video_us = max(cursor_video_us, start_us + dur_us)
            video_materials.append(
                {
                    "id": mat_id,
                    "material_name": clip_name,
                    "path": effective_path,
                    "duration": dur_us,
                    "width": width,
                    "height": height,
                    "type": "video",
                }
            )
            video_segments.append(
                {
                    "id": seg_id,
                    "material_id": mat_id,
                    "source_timerange": {"start": src_in_us, "duration": dur_us},
                    "target_timerange": {"start": start_us, "duration": dur_us},
                    "volume": float(clip.get("volume", 1.0)),
                    "speed": 1.0,
                    "visible": True,
                }
            )

    max_sub_us = 0
    for cue in subtitles:
        s_us = _sec_to_us(float(cue["start_sec"]))
        e_us = _sec_to_us(float(cue["end_sec"]))
        if e_us <= s_us:
            continue
        mat_id = str(uuid.uuid4()).upper()
        text_materials.append(_build_text_material(mat_id, str(cue["text"])))
        text_segments.append(
            {
                "id": str(uuid.uuid4()).upper(),
                "material_id": mat_id,
                "source_timerange": {"start": 0, "duration": e_us - s_us},
                "target_timerange": {"start": s_us, "duration": e_us - s_us},
                "visible": True,
            }
        )
        max_sub_us = max(max_sub_us, e_us)

    total_us = max(cursor_video_us, cursor_audio_us, max_sub_us)
    tracks: list[dict[str, Any]] = [{"id": str(uuid.uuid4()).upper(), "type": "video", "attribute": 0, "flag": 0, "segments": video_segments}]
    if audio_segments:
        tracks.append({"id": str(uuid.uuid4()).upper(), "type": "audio", "attribute": 0, "flag": 0, "segments": audio_segments})
    if text_segments:
        tracks.append({"id": str(uuid.uuid4()).upper(), "type": "text", "attribute": 0, "flag": 0, "segments": text_segments})

    draft_content = {
        "id": draft_id,
        "version": 360000,
        "new_version": "110.0.0",
        "name": project_name,
        "fps": fps,
        "duration": total_us,
        "canvas_config": {"width": width, "height": height, "ratio": "original"},
        "materials": {"videos": video_materials, "audios": audio_materials, "texts": text_materials},
        "tracks": tracks,
        "extra_info": {"generator": "AI-OPC Media Worker", "schema": "jianying-pro-v1"},
    }
    draft_meta_info = {
        "draft_id": draft_id,
        "draft_name": project_name,
        "draft_fold_path": "",
        "draft_root_path": "",
        "draft_removable_storage_device": "",
        "tm_draft_create": now_us,
        "tm_draft_modified": now_us,
        "tm_duration": total_us,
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
        "draft_id": draft_id,
        "project_name": project_name,
        "output_zip_path": str(out_zip),
        "duration_sec": round(total_us / 1_000_000, 3),
        "video_clips": len(video_segments),
        "audio_clips": len(audio_segments),
        "subtitle_count": len(text_segments),
        "files_in_zip": files_in_zip,
        "size_bytes": os.path.getsize(out_zip),
    }
