"""智能剪辑整工程真实精裁、构图、音量/降噪与纠错字幕烧录渲染模块。"""

from __future__ import annotations

import tempfile
from pathlib import Path
from typing import Any

from src.config import MediaWorkerError
from src.face_follow import build_framing_filter
from src.media_env import resolve_cjk_font
from src.probe import ensure_output_parent, probe_media, run_ffmpeg


def _even(v: int) -> int:
    return max(2, int(round(v / 2.0)) * 2)


def _to_float(val: Any, default: float) -> float:
    if val is None or val == "":
        return default
    try:
        return float(val)
    except (TypeError, ValueError):
        return default


def _build_atempo_chain(speed: float) -> str:
    """将任意倍率 [0.25, 4.0] 拆解为 FFmpeg 4.2.4 兼容的 atempo∈[0.5, 2.0] 级联。"""
    if abs(speed - 1.0) < 1e-3:
        return ""
    factors: list[float] = []
    rem = max(0.25, min(4.0, float(speed)))
    while rem > 2.0 + 1e-6:
        factors.append(2.0)
        rem /= 2.0
    while rem < 0.5 - 1e-6:
        factors.append(0.5)
        rem /= 0.5
    factors.append(rem)
    return ",".join(f"atempo={f:.4f}" for f in factors) + ","


def _expand_clip_ranges(clips: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """展开单段携带 ranges / ranges_json 的多区间切片配置。"""
    expanded: list[dict[str, Any]] = []
    for clip in clips:
        raw_ranges = clip.get("ranges")
        if not raw_ranges:
            raw_ranges = clip.get("ranges_json")
        if isinstance(raw_ranges, list) and len(raw_ranges) > 0:
            for idx, r in enumerate(raw_ranges):
                if not isinstance(r, dict):
                    continue
                merged = dict(clip)
                merged.pop("ranges", None)
                merged.pop("ranges_json", None)
                if r.get("framing_mode") is not None and r.get("crop_mode") is None:
                    merged.pop("crop_mode", None)
                elif r.get("crop_mode") is not None and r.get("framing_mode") is None:
                    merged.pop("framing_mode", None)
                for key in (
                    "input_path", "start_sec", "end_sec", "start_frame", "end_frame",
                    "fps", "clip_fps", "crop_mode", "framing_mode", "volume", "speed", "subtitles", "label",
                ):
                    if r.get(key) is not None:
                        merged[key] = r[key]
                if "subtitles" not in r and idx > 0:
                    merged["subtitles"] = []
                expanded.append(merged)
        else:
            expanded.append(clip)
    return expanded


def _fmt_srt_time(sec: float) -> str:
    ms = max(0, int(round(sec * 1000)))
    h, rem = divmod(ms, 3_600_000)
    m, rem = divmod(rem, 60_000)
    s, ms = divmod(rem, 1_000)
    return f"{h:02d}:{m:02d}:{s:02d},{ms:03d}"


def _char_visual_width(ch: str) -> float:
    return 1.0 if ord(ch) > 127 else 0.55


def _wrap_subtitle_text(text: str, max_visual_chars: int, max_lines: int = 2) -> str:
    """按中文视觉宽折行（竖屏<=12/方屏<=16/横屏<=24，最多2行）避免画布左右裁切。"""
    clean = " ".join(str(text or "").split()).strip()
    if not clean:
        return ""
    total_w = sum(_char_visual_width(c) for c in clean)
    if total_w <= max_visual_chars:
        return clean

    lines: list[str] = []
    idx = 0
    n = len(clean)
    while idx < n and len(lines) < max_lines:
        is_last = len(lines) == max_lines - 1
        cur_w = 0.0
        end = idx
        last_space = -1
        while end < n:
            cw = _char_visual_width(clean[end])
            if cur_w + cw > max_visual_chars and end > idx:
                break
            cur_w += cw
            if clean[end] in " ,，。！？!?:：;；、":
                last_space = end + 1
            end += 1
        if end < n and last_space > idx + max(1, (end - idx) // 2):
            end = last_space
        # 中文避头点（禁行首标点）：避免句号/逗号等在下一行孤立成行
        punct_head_ban = "。，！？!?:：;；、,.》」』）】”’"
        if not is_last and end < n and clean[end] in punct_head_ban and end - idx > 1 and clean[end - 1] not in punct_head_ban:
            end -= 1
        piece = clean[idx:end].strip()
        if is_last and end < n:
            # 末行仍有剩余时截断到 max_visual_chars-1 并加省略号防止溢出
            trimmed: list[str] = []
            tw = 0.0
            for ch in clean[idx:]:
                cw = _char_visual_width(ch)
                if tw + cw > max_visual_chars - 1.0 and trimmed:
                    break
                trimmed.append(ch)
                tw += cw
            piece = "".join(trimmed).strip() + "…"
            lines.append(piece)
            break
        lines.append(piece)
        idx = end
        while idx < n and clean[idx] == " ":
            idx += 1
    return "\n".join(ln for ln in lines if ln)


def _normalize_and_dedupe_subtitles(cues: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """对字幕做时间戳四舍五入去重、排序与相邻重叠尾时间收紧。"""
    seen: set[tuple[float, float, str]] = set()
    cleaned: list[dict[str, Any]] = []
    for c in cues:
        txt = " ".join(str(c.get("text") or "").split()).strip()
        start = round(max(0.0, _to_float(c.get("start_sec"), 0.0)), 3)
        end = round(max(0.0, _to_float(c.get("end_sec"), 0.0)), 3)
        if not txt or end <= start + 0.01:
            continue
        key = (round(start, 2), round(end, 2), txt)
        if key in seen:
            continue
        seen.add(key)
        cleaned.append({"start_sec": start, "end_sec": end, "text": txt})

    cleaned.sort(key=lambda item: (item["start_sec"], item["end_sec"], item["text"]))
    out: list[dict[str, Any]] = []
    for cur in cleaned:
        if out:
            prev = out[-1]
            if cur["text"] == prev["text"] and cur["start_sec"] <= prev["end_sec"] + 0.05:
                prev["end_sec"] = max(prev["end_sec"], cur["end_sec"])
                continue
            if cur["start_sec"] < prev["end_sec"]:
                prev["end_sec"] = min(prev["end_sec"], cur["start_sec"])
            if prev["end_sec"] <= prev["start_sec"] + 0.01:
                out.pop()
        out.append(cur)
    return out


def _resolve_subtitle_layout(w: int, h: int, font_path: str | None) -> tuple[str, int]:
    """按竖屏/方屏/横屏画幅返回 ASS force_style 与单行最大中文视觉字数。"""
    if w < h:
        base = "FontSize=13,MarginL=28,MarginR=28,MarginV=36,WrapStyle=0,Alignment=2"
        max_chars = 12
    elif w == h:
        base = "FontSize=15,MarginL=28,MarginR=28,MarginV=32,WrapStyle=0,Alignment=2"
        max_chars = 16
    else:
        base = "FontSize=18,MarginL=28,MarginR=28,MarginV=28,WrapStyle=0,Alignment=2"
        max_chars = 24
    style = f"{base},PrimaryColour=&H00FFFFFF,OutlineColour=&H00000000,Outline=2"
    if font_path:
        style = f"FontName={Path(font_path).stem}," + style
    return style, max_chars


def _write_srt(cues: list[dict[str, Any]], srt_path: Path, max_visual_chars: int = 24) -> int:
    lines: list[str] = []
    idx = 0
    for c in cues:
        txt = _wrap_subtitle_text(str(c.get("text") or ""), max_visual_chars=max_visual_chars)
        start = float(c.get("start_sec") or 0.0)
        end = float(c.get("end_sec") or 0.0)
        if not txt or end <= start + 0.01:
            continue
        idx += 1
        lines.append(f"{idx}\n{_fmt_srt_time(start)} --> {_fmt_srt_time(end)}\n{txt}\n")
    srt_path.write_text("\n".join(lines), encoding="utf-8")
    return idx


def _escape_sub_path(path: Path) -> str:
    return str(path).replace("\\", "/").replace(":", "\\:").replace("'", "\\'")


def _resolve_dims(width: int | None, height: int | None, aspect_ratio: str | None) -> tuple[int, int]:
    if width and height:
        return _even(width), _even(height)
    ratio = (aspect_ratio or "16:9").strip()
    if ratio == "9:16":
        return 720, 1280
    if ratio == "1:1":
        return 720, 720
    return 1280, 720


def render_edited_timeline(
    clips: list[dict[str, Any]],
    output_path: str,
    width: int | None = None,
    height: int | None = None,
    aspect_ratio: str | None = None,
    fps: float = 30.0,
    global_volume: float = 1.0,
    denoise: bool = False,
    loudnorm: bool = False,
    subtitles: list[dict[str, Any]] | None = None,
    bgm_path: str | None = None,
    bgm_volume: float = 0.18,
    bgm_ducking: bool = True,
    crf: int = 20,
    face_track_sample_fps: float = 5.0,
    face_track_smoothing: float = 0.28,
    face_track_deadzone: float = 0.025,
) -> dict[str, Any]:
    """按候选切片/多区间数组精准执行输入级裁切 + 智能构图 + 音量/降噪 + 字幕烧录拼接成片。"""
    norm_clips = _expand_clip_ranges(clips)
    if not norm_clips:
        raise MediaWorkerError("clips 不能为空，至少需要 1 个有效剪辑片段", status_code=400)

    out = ensure_output_parent(output_path)
    w, h = _resolve_dims(width, height, aspect_ratio)
    out_fps = max(15.0, min(_to_float(fps, 30.0), 60.0))

    args: list[str] = []
    filters: list[str] = []
    v_labels: list[str] = []
    a_labels: list[str] = []
    merged_subs: list[dict[str, Any]] = []
    face_track_meta: list[dict[str, Any]] = []
    timeline_cursor = 0.0

    for i, clip in enumerate(norm_clips):
        in_path = str(clip.get("input_path") or "").strip()
        if not in_path:
            raise MediaWorkerError(f"第 {i + 1} 段缺少 input_path", status_code=400)
        meta = probe_media(in_path)
        if not meta["has_video"]:
            raise MediaWorkerError(f"第 {i + 1} 段不含视频流: {in_path}", status_code=400)
        src_dur = float(meta["duration_sec"] or 1.0)
        src_fps = _to_float(clip.get("clip_fps") or clip.get("fps"), float(meta["fps"] or 30.0))
        src_fps = max(1.0, src_fps)

        if clip.get("start_sec") is None and clip.get("start_frame") is not None:
            start_s = max(0.0, _to_float(clip.get("start_frame"), 0.0) / src_fps)
        else:
            start_s = max(0.0, _to_float(clip.get("start_sec"), 0.0))
        if (clip.get("end_sec") is None or _to_float(clip.get("end_sec"), 0.0) <= 0.0) and clip.get("end_frame") is not None:
            end_s = _to_float(clip.get("end_frame"), 0.0) / src_fps
        else:
            end_s = _to_float(clip.get("end_sec"), 0.0)
        if end_s <= start_s:
            end_s = src_dur
        end_s = min(end_s, max(src_dur, start_s + 0.1))
        raw_dur = max(0.1, end_s - start_s)
        speed = max(0.25, min(_to_float(clip.get("speed"), 1.0), 4.0))
        out_dur = max(0.1, raw_dur / speed)

        # 使用输入级精准定位 -ss -t（兼容 FFmpeg 4.2.4，规避 trim=start:end 时间偏移）
        args.extend(["-ss", f"{start_s:.3f}", "-t", f"{raw_dur:.3f}", "-i", in_path])
        crop_mode = str(clip.get("framing_mode") or clip.get("crop_mode") or "fill").strip().lower()
        scale_expr, track_info = build_framing_filter(
            input_path=in_path,
            start_sec=start_s,
            duration_sec=raw_dur,
            src_w=int(meta["width"] or w),
            src_h=int(meta["height"] or h),
            out_w=w,
            out_h=h,
            crop_mode=crop_mode,
            sample_fps=face_track_sample_fps,
            smoothing=face_track_smoothing,
            deadzone=face_track_deadzone,
            pad_tag=f"ds{i}",
        )
        face_track_meta.append({"clip_index": i, "start_sec": round(start_s, 3), "end_sec": round(end_s, 3), **track_info})

        pts_expr = f"(PTS-STARTPTS)/{speed:.4f}" if abs(speed - 1.0) >= 1e-3 else "PTS-STARTPTS"
        filters.append(
            f"[{i}:v]setpts=PTS-STARTPTS,{scale_expr},setpts={pts_expr},"
            f"setsar=1,fps={out_fps:.3f},trim=duration={out_dur:.3f},setpts=PTS-STARTPTS,format=yuv420p[v{i}]"
        )
        v_labels.append(f"[v{i}]")

        seg_vol = max(0.0, min(_to_float(clip.get("volume"), 1.0), 4.0))
        eff_vol = max(0.0, min(seg_vol * _to_float(global_volume, 1.0), 4.0))
        if meta["has_audio"]:
            atempo_prefix = _build_atempo_chain(speed)
            filters.append(
                f"[{i}:a]asetpts=PTS-STARTPTS,aformat=sample_rates=44100:channel_layouts=stereo,"
                f"{atempo_prefix}volume={eff_vol:.3f},apad,atrim=duration={out_dur:.3f},asetpts=PTS-STARTPTS[a{i}]"
            )
        else:
            filters.append(f"anullsrc=channel_layout=stereo:sample_rate=44100,atrim=duration={out_dur:.3f},asetpts=PTS-STARTPTS[a{i}]")
        a_labels.append(f"[a{i}]")

        # 收集段内相对或源时间轴纠错字幕并重映射到成品时间轴（严格过滤无关区间旧字幕）
        raw_clip_subs = list(clip.get("subtitles") or [])
        if clip.get("subtitles_relative") is not None:
            is_abs_cues = not bool(clip.get("subtitles_relative"))
        else:
            is_abs_cues = any(_to_float(c.get("end_sec"), 0.0) > raw_dur + 0.25 for c in raw_clip_subs)
        for cue in raw_clip_subs:
            cs = _to_float(cue.get("start_sec"), 0.0)
            ce = _to_float(cue.get("end_sec"), 0.0)
            if ce <= cs:
                continue
            if is_abs_cues:
                if ce <= start_s + 0.02 or cs >= end_s - 0.02:
                    continue
                rel_s = max(0.0, cs - start_s)
                rel_e = min(raw_dur, ce - start_s)
            else:
                rel_s = max(0.0, cs)
                rel_e = min(raw_dur, ce)
            if rel_e > rel_s + 0.01:
                merged_subs.append({
                    "start_sec": timeline_cursor + rel_s / speed,
                    "end_sec": timeline_cursor + rel_e / speed,
                    "text": str(cue.get("text") or "").strip(),
                })
        timeline_cursor += out_dur

    for cue in subtitles or []:
        merged_subs.append(cue)
    merged_subs = _normalize_and_dedupe_subtitles(merged_subs)

    n = len(norm_clips)
    interleaved = "".join(f"{v_labels[i]}{a_labels[i]}" for i in range(n))
    filters.append(f"{interleaved}concat=n={n}:v=1:a=1[vcat][acat]")

    v_final = "[vcat]"
    a_final = "[acat]"
    if denoise or loudnorm:
        a_chain: list[str] = []
        if denoise:
            a_chain.append("afftdn=nf=-25")
        if loudnorm:
            a_chain.append("loudnorm=I=-16:TP=-1.5:LRA=11")
        filters.append(f"{a_final}{','.join(a_chain)}[aproc]")
        a_final = "[aproc]"

    bgm_applied = False
    bgm_ducking_applied = False
    if bgm_path:
        bgm_meta = probe_media(bgm_path)
        if bgm_meta["has_audio"]:
            bgm_idx = n
            args.extend(["-stream_loop", "-1", "-i", bgm_path])
            bv = max(0.02, min(_to_float(bgm_volume, 0.18), 1.0))
            bgm_parts = [
                f"[{bgm_idx}:a]aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo",
                f"atrim=duration={timeline_cursor:.3f}",
                "asetpts=PTS-STARTPTS",
                f"volume={bv:.3f}",
            ]
            if timeline_cursor >= 2.5:
                fade_out_st = max(0.8, timeline_cursor - 1.2)
                bgm_parts.append(f"afade=t=in:st=0:d=0.8,afade=t=out:st={fade_out_st:.3f}:d=1.2")
            filters.append(",".join(bgm_parts) + "[bgm_bed]")
            if bgm_ducking:
                filters.append(
                    f"{a_final}aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo,"
                    "asplit=2[voice_main][voice_sc]"
                )
                filters.append(
                    "[bgm_bed][voice_sc]sidechaincompress=threshold=0.025:ratio=8:attack=15:release=350,"
                    "aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo[bgm_ducked]"
                )
                filters.append(
                    "[voice_main][bgm_ducked]amix=inputs=2:duration=first:dropout_transition=2,"
                    "volume=2.0,alimiter=limit=0.84:level=false,aresample=44100[amixout]"
                )
                bgm_ducking_applied = True
            else:
                filters.append(f"{a_final}aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo[voice_main]")
                filters.append(
                    "[voice_main][bgm_bed]amix=inputs=2:duration=first:dropout_transition=2,"
                    "volume=2.0,alimiter=limit=0.84:level=false,aresample=44100[amixout]"
                )
            a_final = "[amixout]"
            bgm_applied = True

    with tempfile.TemporaryDirectory(prefix="opc_edit_render_") as tmpdir:
        srt_count = 0
        subtitles_burned = False
        base_filters = list(filters)
        base_v_final = v_final
        if merged_subs:
            srt_file = Path(tmpdir) / "burned.srt"
            font_path = resolve_cjk_font()
            style, max_sub_chars = _resolve_subtitle_layout(w, h, font_path)
            srt_count = _write_srt(merged_subs, srt_file, max_visual_chars=max_sub_chars)
            if srt_count > 0:
                filters.append(f"{v_final}subtitles='{_escape_sub_path(srt_file)}':force_style='{style}'[vsub]")
                v_final = "[vsub]"
                subtitles_burned = True

        def _build_args(flt: list[str], vf_label: str) -> list[str]:
            return [
                *args,
                "-filter_complex", ";".join(flt),
                "-map", vf_label, "-map", a_final,
                "-c:v", "libx264", "-preset", "medium", "-crf", str(crf), "-pix_fmt", "yuv420p",
                "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", str(out),
            ]

        try:
            run_ffmpeg(_build_args(filters, v_final))
        except MediaWorkerError:
            if not subtitles_burned:
                raise
            # 当系统 FFmpeg 未编入 libass 时平滑降级输出无烧录字幕的精裁成片
            subtitles_burned = False
            run_ffmpeg(_build_args(base_filters, base_v_final))

    return {
        "mode": "edit_render",
        "output_path": str(out),
        "clip_count": len(norm_clips),
        "source_clip_count": len(clips),
        "subtitle_count": srt_count,
        "subtitles_burned": subtitles_burned,
        "duration_sec": round(timeline_cursor, 3),
        "bgm_ducking_applied": bgm_ducking_applied,
        "audio_limiter_applied": bgm_applied,
        "face_track_meta": face_track_meta,
        "media": probe_media(str(out)),
    }
