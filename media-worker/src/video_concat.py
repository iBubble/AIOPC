"""多段视频无痕拼接、整体换音轨及不露脸配音解说自动对齐模块。"""

from __future__ import annotations

import tempfile
from pathlib import Path
from typing import Any

from src.config import MediaWorkerError
from src.probe import ensure_output_parent, probe_media, run_ffmpeg


def _even(v: int) -> int:
    return max(2, int(round(v / 2.0)) * 2)


def _concat_video_clips(
    input_paths: list[str],
    output_path: Path,
    target_width: int | None = None,
    target_height: int | None = None,
    target_fps: float | None = None,
    replace_audio_path: str | None = None,
    crf: int = 20,
    mute: bool = False,
    trim_durations: list[float] | None = None,
) -> dict[str, Any]:
    """统一多段视频分辨率/帧率并拼接；支持整体替换完整原声。"""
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
    if replace_audio_path and not mute:
        a_meta = probe_media(replace_audio_path)
        if not a_meta["has_audio"]:
            raise MediaWorkerError("replace_audio_path 不含有效音频流", status_code=400)
        audio_input_idx = len(input_paths)
        args.extend(["-i", replace_audio_path])

    keep_orig_audio = (not mute) and (replace_audio_path is None) and any(m["has_audio"] for m in metas)
    filters: list[str] = []
    v_labels: list[str] = []
    a_labels: list[str] = []

    for i, m in enumerate(metas):
        trim_v = ""
        trim_a = ""
        clip_dur = max(0.1, float(m["duration_sec"] or 1.0))
        if trim_durations and i < len(trim_durations) and trim_durations[i] and float(trim_durations[i]) > 0:
            t_dur = min(clip_dur, float(trim_durations[i]))
            if t_dur >= 0.1:
                clip_dur = t_dur
                trim_v = f"trim=duration={t_dur:.3f},setpts=PTS-STARTPTS,"
                trim_a = f"atrim=duration={t_dur:.3f},asetpts=PTS-STARTPTS,"
        vf = (
            f"[{i}:v]{trim_v}scale={w}:{h}:force_original_aspect_ratio=decrease,"
            f"pad={w}:{h}:(ow-iw)/2:(oh-ih)/2:black,setsar=1,fps={fps:.3f},format=yuv420p[v{i}]"
        )
        filters.append(vf)
        v_labels.append(f"[v{i}]")
        if keep_orig_audio:
            if m["has_audio"]:
                filters.append(f"[{i}:a]{trim_a}aformat=sample_rates=44100:channel_layouts=stereo[a{i}]")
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

    args.extend(["-filter_complex", ";".join(filters), "-map", "[vout]"])
    if audio_input_idx is not None:
        args.extend(["-map", f"{audio_input_idx}:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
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
    crf: int = 20,
    mute: bool = False,
    trim_durations: list[float] | None = None,
) -> dict[str, Any]:
    """统一入口：支持多段拼接+原声替换/静音精裁（concat）及不露脸配音对齐（faceless_align）。"""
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
