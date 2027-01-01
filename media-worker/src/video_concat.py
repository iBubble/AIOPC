"""多段视频无痕拼接、整体换音轨及不露脸配音解说自动对齐模块。"""

from __future__ import annotations

import tempfile
from pathlib import Path
from typing import Any

from src.config import MediaWorkerError
from src.probe import ensure_output_parent, probe_media, run_ffmpeg


def _even(v: int) -> int:
    return max(2, int(round(v / 2.0)) * 2)


def _build_atempo_chain(speed: float) -> str:
    """将任意倍速倍率拆解为 FFmpeg atempo 合法链（每级严格落在 [0.5, 2.0]）。"""
    sp = max(0.25, min(float(speed), 16.0))
    filters: list[str] = []
    while sp > 2.0 + 1e-6:
        filters.append("atempo=2.0")
        sp /= 2.0
    while sp < 0.5 - 1e-6:
        filters.append("atempo=0.5")
        sp /= 0.5
    filters.append(f"atempo={sp:.4f}")
    return ",".join(filters)


def _concat_video_clips(
    input_paths: list[str],
    output_path: Path,
    target_width: int | None = None,
    target_height: int | None = None,
    target_fps: float | None = None,
    replace_audio_path: str | None = None,
    crf: int = 16,
    mute: bool = False,
    trim_durations: list[float] | None = None,
    trim_start_frames: list[int] | None = None,
    fit_modes: list[str] | None = None,
    bgm_path: str | None = None,
    bgm_volume: float = 0.30,
    audio_declick: bool = True,
) -> dict[str, Any]:
    """统一多段视频分辨率/帧率并拼接；支持去重首帧、变速拟合、分段去爆音与整体 BGM 混音。"""
    if not input_paths:
        raise MediaWorkerError("input_paths 不能为空", status_code=400)
    metas = [probe_media(p) for p in input_paths]
    for m in metas:
        if not m["has_video"]:
            raise MediaWorkerError(f"输入文件不含视频流: {m['path']}", status_code=400)

    w = _even(target_width or int(metas[0]["width"] or 1280))
    h = _even(target_height or int(metas[0]["height"] or 720))
    fps = float(target_fps or metas[0]["fps"] or 24.0)
    if fps <= 0:
        fps = 24.0

    args: list[str] = []
    for p in input_paths:
        args.extend(["-i", p])

    audio_input_idx: int | None = None
    bgm_input_idx: int | None = None
    if replace_audio_path and not mute:
        a_meta = probe_media(replace_audio_path)
        if not a_meta["has_audio"]:
            raise MediaWorkerError("replace_audio_path 不含有效音频流", status_code=400)
        audio_input_idx = len(input_paths)
        args.extend(["-i", replace_audio_path])
    elif bgm_path and not replace_audio_path:
        b_meta = probe_media(bgm_path)
        if b_meta["has_audio"]:
            bgm_input_idx = len(input_paths)
            args.extend(["-stream_loop", "-1", "-i", bgm_path])

    keep_orig_audio = (not mute) and (replace_audio_path is None) and any(m["has_audio"] for m in metas)
    filters: list[str] = []
    v_labels: list[str] = []
    a_labels: list[str] = []
    total_dur = 0.0

    for i, m in enumerate(metas):
        v_steps: list[str] = []
        v_post_steps: list[str] = []
        a_steps: list[str] = []
        orig_dur = max(0.1, float(m["duration_sec"] or 1.0))
        clip_fps = float(m.get("fps") or fps or 24.0)
        if clip_fps <= 0:
            clip_fps = 24.0

        skip_frames = 0
        if trim_start_frames and i < len(trim_start_frames) and trim_start_frames[i]:
            skip_frames = max(0, int(trim_start_frames[i]))
        avail_dur = orig_dur
        skip_sec = 0.0
        if skip_frames > 0:
            cand_skip = skip_frames / clip_fps
            if avail_dur - cand_skip >= 0.15:
                skip_sec = cand_skip
                avail_dur = max(0.1, avail_dur - skip_sec)
            else:
                skip_frames = 0

        req_dur = 0.0
        if trim_durations and i < len(trim_durations) and trim_durations[i] and float(trim_durations[i]) > 0:
            req_dur = float(trim_durations[i])
        fmode = "trim"
        if fit_modes and i < len(fit_modes) and fit_modes[i]:
            fmode = str(fit_modes[i]).strip().lower() or "trim"

        clip_dur = avail_dur
        needs_post_trim = skip_frames > 0
        if fmode == "keep":
            if skip_frames > 0:
                v_steps.append(f"trim=start_frame={skip_frames},setpts=PTS-STARTPTS")
                a_steps.append(f"atrim=start={skip_sec:.4f},asetpts=PTS-STARTPTS")
            clip_dur = avail_dur
        elif fmode == "speed" and req_dur >= 0.2:
            if abs(avail_dur - req_dur) > 0.04:
                pts_mul = req_dur / avail_dur
                speed_ratio = avail_dur / req_dur
                if skip_frames > 0:
                    v_steps.append(f"trim=start_frame={skip_frames},setpts=({pts_mul:.6f})*(PTS-STARTPTS)")
                    a_steps.append(f"atrim=start={skip_sec:.4f},asetpts=PTS-STARTPTS")
                else:
                    v_steps.append(f"setpts=({pts_mul:.6f})*(PTS-STARTPTS)")
                a_steps.append(_build_atempo_chain(speed_ratio))
                a_steps.append(f"atrim=duration={req_dur:.3f},asetpts=PTS-STARTPTS")
                if req_dur > avail_dur:
                    v_post_steps.append("tpad=stop_mode=clone:stop_duration=0.15")
                clip_dur = req_dur
                needs_post_trim = True
            else:
                if skip_frames > 0:
                    v_steps.append(f"trim=start_frame={skip_frames},setpts=PTS-STARTPTS")
                    a_steps.append(f"atrim=start={skip_sec:.4f},asetpts=PTS-STARTPTS")
                clip_dur = avail_dur
        elif req_dur >= 0.1:
            if skip_frames > 0:
                v_steps.append(f"trim=start_frame={skip_frames},setpts=PTS-STARTPTS")
                a_steps.append(f"atrim=start={skip_sec:.4f},asetpts=PTS-STARTPTS")
            t_dur = min(avail_dur, req_dur)
            if t_dur < avail_dur - 0.02:
                v_steps.append(f"trim=duration={t_dur:.3f},setpts=PTS-STARTPTS")
                a_steps.append(f"atrim=duration={t_dur:.3f},asetpts=PTS-STARTPTS")
                clip_dur = t_dur
                needs_post_trim = True
        elif skip_frames > 0:
            v_steps.append(f"trim=start_frame={skip_frames},setpts=PTS-STARTPTS")
            a_steps.append(f"atrim=start={skip_sec:.4f},asetpts=PTS-STARTPTS")

        if needs_post_trim:
            # 防止 fps=eof_action=pass 在极少数小数精度截断处丢尾或保留超长帧，显式在 fps 之后锁定单段精确时长
            v_post_steps.append(f"trim=duration={clip_dur:.3f},setpts=PTS-STARTPTS")

        total_dur += clip_dur
        v_prefix = (",".join(v_steps) + ",") if v_steps else ""
        v_post = ("," + ",".join(v_post_steps)) if v_post_steps else ""
        trim_a = (",".join(a_steps) + ",") if a_steps else ""
        vf = (
            f"[{i}:v]{v_prefix}scale={w}:{h}:force_original_aspect_ratio=decrease,"
            f"pad={w}:{h}:(ow-iw)/2:(oh-ih)/2:black,setsar=1,fps={fps:.3f}:eof_action=pass{v_post},format=yuv420p[v{i}]"
        )
        filters.append(vf)
        v_labels.append(f"[v{i}]")
        if keep_orig_audio:
            if m["has_audio"]:
                declick = ""
                if audio_declick and clip_dur >= 0.25:
                    fade_out_st = max(0.05, clip_dur - 0.03)
                    declick = f",afade=t=in:st=0:d=0.03,afade=t=out:st={fade_out_st:.3f}:d=0.03"
                filters.append(
                    f"[{i}:a]{trim_a}aformat=sample_rates=44100:channel_layouts=stereo,"
                    f"apad=whole_dur={clip_dur:.3f},atrim=duration={clip_dur:.3f},asetpts=PTS-STARTPTS{declick}[a{i}]"
                )
            else:
                filters.append(
                    f"anullsrc=channel_layout=stereo:sample_rate=44100,atrim=0:{clip_dur:.3f}[a{i}]"
                )
            a_labels.append(f"[a{i}]")

    n = len(input_paths)
    if keep_orig_audio:
        interleaved = "".join(f"{v_labels[i]}{a_labels[i]}" for i in range(n))
        filters.append(f"{interleaved}concat=n={n}:v=1:a=1[vout][aout]")
    else:
        filters.append(f"{''.join(v_labels)}concat=n={n}:v=1:a=0[vout]")

    if bgm_input_idx is not None:
        bv = max(0.02, min(float(bgm_volume if bgm_volume is not None else 0.30), 1.0))
        bgm_dur = max(0.2, total_dur)
        bgm_parts = [
            f"[{bgm_input_idx}:a]aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo",
            f"atrim=duration={bgm_dur:.3f}",
            "asetpts=PTS-STARTPTS",
            f"volume={bv:.3f}",
        ]
        if bgm_dur >= 2.2:
            bgm_out_st = max(0.6, bgm_dur - 1.2)
            bgm_parts.append(f"afade=t=in:st=0:d=0.5,afade=t=out:st={bgm_out_st:.3f}:d=1.2")
        filters.append(",".join(bgm_parts) + "[bgm_bed]")
        if keep_orig_audio:
            filters.append("[aout]aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo[sfx_main]")
            filters.append(
                "[sfx_main][bgm_bed]amix=inputs=2:duration=first:dropout_transition=2,"
                "volume=2.0,alimiter=limit=0.88:level=false,aresample=44100[amixout]"
            )

    args.extend(["-filter_complex", ";".join(filters), "-map", "[vout]"])
    if audio_input_idx is not None:
        args.extend(["-map", f"{audio_input_idx}:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
    elif bgm_input_idx is not None and keep_orig_audio:
        args.extend(["-map", "[amixout]", "-c:a", "aac", "-b:a", "192k"])
    elif bgm_input_idx is not None:
        args.extend(["-map", "[bgm_bed]", "-c:a", "aac", "-b:a", "192k"])
    elif keep_orig_audio:
        args.extend(["-map", "[aout]", "-c:a", "aac", "-b:a", "192k"])
    else:
        args.append("-an")

    args.extend(
        [
            "-c:v",
            "libx264",
            "-preset",
            "medium",
            "-crf",
            str(crf),
            "-pix_fmt",
            "yuv420p",
            "-movflags",
            "+faststart",
            str(output_path),
        ]
    )
    run_ffmpeg(args)
    out_meta = probe_media(str(output_path))
    return {
        "mode": "concat",
        "output_path": str(output_path),
        "clip_count": len(input_paths),
        "audio_replaced": bool(replace_audio_path),
        "bgm_applied": bgm_input_idx is not None,
        "media": out_meta,
    }


def concat_or_align_videos(
    input_paths: list[str],
    output_path: str,
    mode: str = "concat",
    replace_audio_path: str | None = None,
    target_width: int | None = None,
    target_height: int | None = None,
    target_fps: float | None = None,
    crf: int = 16,
    mute: bool = False,
    trim_durations: list[float] | None = None,
    trim_start_frames: list[int] | None = None,
    fit_modes: list[str] | None = None,
    bgm_path: str | None = None,
    bgm_volume: float = 0.30,
    audio_declick: bool = True,
) -> dict[str, Any]:
    """统一入口：支持多段拼接+原声替换/去重帧/变速拟合/去爆音/BGM混音（concat）及配音对齐（faceless_align）。"""
    out = ensure_output_parent(output_path)
    if mode == "concat":
        return _concat_video_clips(
            input_paths,
            out,
            target_width=target_width,
            target_height=target_height,
            target_fps=target_fps,
            replace_audio_path=replace_audio_path,
            crf=crf,
            mute=mute,
            trim_durations=trim_durations,
            trim_start_frames=trim_start_frames,
            fit_modes=fit_modes,
            bgm_path=bgm_path,
            bgm_volume=bgm_volume,
            audio_declick=audio_declick,
        )

    if mode != "faceless_align":
        raise MediaWorkerError(f"不支持的视频拼接模式: {mode}", status_code=400)
    if not replace_audio_path:
        raise MediaWorkerError("faceless_align 模式必须提供 replace_audio_path 驱动配音", status_code=400)

    audio_meta = probe_media(replace_audio_path)
    if not audio_meta["has_audio"] or float(audio_meta["duration_sec"] or 0.0) <= 0:
        raise MediaWorkerError("配音音频无效或时长为 0", status_code=400)
    a_dur = float(audio_meta["duration_sec"])

    # 若传入多段素材，先无声拼接为一条源画面再做循环/截短对齐
    tmp_base: Path | None = None
    src_video = input_paths[0]
    try:
        if len(input_paths) > 1:
            with tempfile.NamedTemporaryFile(suffix=".mp4", delete=False) as tmp:
                tmp_base = Path(tmp.name)
            _concat_video_clips(input_paths, tmp_base, target_width, target_height, target_fps, None, crf=18)
            src_video = str(tmp_base)

        v_meta = probe_media(src_video)
        if not v_meta["has_video"]:
            raise MediaWorkerError("faceless_align 输入画面不含有效视频流", status_code=400)
        v_dur = float(v_meta["duration_sec"] or 0.0)
        w = _even(target_width or int(v_meta["width"] or 1280))
        h = _even(target_height or int(v_meta["height"] or 720))
        fps = float(target_fps or v_meta["fps"] or 24.0)

        vf = f"scale={w}:{h}:force_original_aspect_ratio=decrease,pad={w}:{h}:(ow-iw)/2:(oh-ih)/2:black,setsar=1,fps={fps:.3f}"
        if v_dur < a_dur - 0.02:
            action = "looped"
            cmd = [
                "-stream_loop",
                "-1",
                "-i",
                src_video,
                "-i",
                replace_audio_path,
                "-t",
                f"{a_dur:.4f}",
                "-map",
                "0:v:0",
                "-map",
                "1:a:0",
                "-vf",
                vf,
                "-c:v",
                "libx264",
                "-preset",
                "medium",
                "-crf",
                str(crf),
                "-pix_fmt",
                "yuv420p",
                "-c:a",
                "aac",
                "-b:a",
                "192k",
                "-movflags",
                "+faststart",
                str(out),
            ]
        else:
            action = "trimmed"
            cmd = [
                "-i",
                src_video,
                "-i",
                replace_audio_path,
                "-t",
                f"{a_dur:.4f}",
                "-map",
                "0:v:0",
                "-map",
                "1:a:0",
                "-vf",
                vf,
                "-c:v",
                "libx264",
                "-preset",
                "medium",
                "-crf",
                str(crf),
                "-pix_fmt",
                "yuv420p",
                "-c:a",
                "aac",
                "-b:a",
                "192k",
                "-movflags",
                "+faststart",
                str(out),
            ]
        run_ffmpeg(cmd)
        out_meta = probe_media(str(out))
        return {
            "mode": "faceless_align",
            "alignment_action": action,
            "source_video_duration_sec": round(v_dur, 3),
            "target_audio_duration_sec": round(a_dur, 3),
            "output_path": str(out),
            "media": out_meta,
        }
    finally:
        if tmp_base:
            tmp_base.unlink(missing_ok=True)
