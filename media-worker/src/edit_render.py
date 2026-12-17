"""智能剪辑整工程真实精裁、构图、音量/降噪与纠错字幕烧录渲染模块。"""

from __future__ import annotations

import tempfile
from pathlib import Path
from typing import Any

from src.config import MediaWorkerError
from src.media_env import resolve_cjk_font
from src.probe import ensure_output_parent, probe_media, run_ffmpeg


def _even(v: int) -> int:
    return max(2, int(round(v / 2.0)) * 2)


def _fmt_srt_time(sec: float) -> str:
    ms = max(0, int(round(sec * 1000)))
    h, rem = divmod(ms, 3_600_000)
    m, rem = divmod(rem, 60_000)
    s, ms = divmod(rem, 1_000)
    return f"{h:02d}:{m:02d}:{s:02d},{ms:03d}"


def _write_srt(cues: list[dict[str, Any]], srt_path: Path) -> int:
    lines: list[str] = []
    idx = 0
    for c in cues:
        txt = str(c.get("text") or "").strip()
        start = float(c.get("start_sec") or 0.0)
        end = float(c.get("end_sec") or 0.0)
        if not txt or end <= start:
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
    crf: int = 20,
) -> dict[str, Any]:
    """按候选切片数组精确执行 trim + 构图裁切 + 音量/降噪 + 字幕烧录拼接成片。"""
    if not clips:
        raise MediaWorkerError("clips 不能为空，至少需要 1 个有效剪辑片段", status_code=400)

    out = ensure_output_parent(output_path)
    w, h = _resolve_dims(width, height, aspect_ratio)
    out_fps = max(15.0, min(float(fps or 30.0), 60.0))

    args: list[str] = []
    filters: list[str] = []
    v_labels: list[str] = []
    a_labels: list[str] = []
    merged_subs: list[dict[str, Any]] = []
    timeline_cursor = 0.0

    for i, clip in enumerate(clips):
        in_path = str(clip.get("input_path") or "").strip()
        if not in_path:
            raise MediaWorkerError(f"第 {i + 1} 段缺少 input_path", status_code=400)
        meta = probe_media(in_path)
        if not meta["has_video"]:
            raise MediaWorkerError(f"第 {i + 1} 段不含视频流: {in_path}", status_code=400)
        src_dur = float(meta["duration_sec"] or 1.0)
        start_s = max(0.0, float(clip.get("start_sec") or 0.0))
        end_s = float(clip.get("end_sec") or 0.0)
        if end_s <= start_s:
            end_s = src_dur
        end_s = min(end_s, max(src_dur, start_s + 0.1))
        seg_dur = max(0.1, end_s - start_s)

        args.extend(["-i", in_path])
        crop_mode = str(clip.get("crop_mode") or clip.get("framing_mode") or "fill").strip().lower()
        if crop_mode in {"fit", "letterbox", "pad"}:
            scale_expr = f"scale={w}:{h}:force_original_aspect_ratio=decrease,pad={w}:{h}:(ow-iw)/2:(oh-ih)/2:black"
        else:
            # fill / crop / portrait_follow / center_crop 均采用居中满屏裁切无黑边
            scale_expr = f"scale={w}:{h}:force_original_aspect_ratio=increase,crop={w}:{h}"

        filters.append(
            f"[{i}:v]trim=start={start_s:.3f}:end={end_s:.3f},setpts=PTS-STARTPTS,"
            f"{scale_expr},setsar=1,fps={out_fps:.3f},format=yuv420p[v{i}]"
        )
        v_labels.append(f"[v{i}]")

        seg_vol = max(0.0, min(float(clip.get("volume") if clip.get("volume") is not None else 1.0), 4.0))
        eff_vol = max(0.0, min(seg_vol * float(global_volume or 1.0), 4.0))
        if meta["has_audio"]:
            filters.append(
                f"[{i}:a]atrim=start={start_s:.3f}:end={end_s:.3f},asetpts=PTS-STARTPTS,"
                f"aformat=sample_rates=44100:channel_layouts=stereo,volume={eff_vol:.3f}[a{i}]"
            )
        else:
            filters.append(f"anullsrc=channel_layout=stereo:sample_rate=44100,atrim=0:{seg_dur:.3f}[a{i}]")
        a_labels.append(f"[a{i}]")

        # 收集段内相对或源时间轴纠错字幕并重映射到成品时间轴
        for cue in clip.get("subtitles") or []:
            cs = float(cue.get("start_sec") or 0.0)
            ce = float(cue.get("end_sec") or 0.0)
            if ce <= cs:
                continue
            rel_s = max(0.0, cs - start_s) if cs >= start_s else cs
            rel_e = min(seg_dur, (ce - start_s) if ce > start_s else ce)
            if rel_e > rel_s:
                merged_subs.append({
                    "start_sec": timeline_cursor + rel_s,
                    "end_sec": timeline_cursor + rel_e,
                    "text": str(cue.get("text") or "").strip(),
                })
        timeline_cursor += seg_dur

    for cue in subtitles or []:
        merged_subs.append(cue)

    n = len(clips)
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

    if bgm_path:
        bgm_meta = probe_media(bgm_path)
        if bgm_meta["has_audio"]:
            bgm_idx = n
            args.extend(["-stream_loop", "-1", "-i", bgm_path])
            bv = max(0.02, min(float(bgm_volume or 0.18), 1.0))
            filters.append(f"[{bgm_idx}:a]atrim=0:{timeline_cursor:.3f},volume={bv:.3f}[bgm]")
            filters.append(f"{a_final}[bgm]amix=inputs=2:duration=first:dropout_transition=2[amixout]")
            a_final = "[amixout]"

    with tempfile.TemporaryDirectory(prefix="opc_edit_render_") as tmpdir:
        srt_count = 0
        subtitles_burned = False
        base_filters = list(filters)
        base_v_final = v_final
        if merged_subs:
            srt_file = Path(tmpdir) / "burned.srt"
            srt_count = _write_srt(merged_subs, srt_file)
            if srt_count > 0:
                font_path = resolve_cjk_font()
                style = "FontSize=20,PrimaryColour=&H00FFFFFF,OutlineColour=&H00000000,Outline=2,MarginV=28"
                if font_path:
                    style = f"FontName={Path(font_path).stem}," + style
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
        "clip_count": len(clips),
        "subtitle_count": srt_count,
        "subtitles_burned": subtitles_burned,
        "duration_sec": round(timeline_cursor, 3),
        "media": probe_media(str(out)),
    }
