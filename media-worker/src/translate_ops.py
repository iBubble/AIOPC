"""translate-zh 多语言译中烧录引擎：均衡双行中文字幕、保留原声与原始画幅（含 libass 缺失自动回退）。"""

from __future__ import annotations

import os
import tempfile
from pathlib import Path
from typing import Any

import numpy as np
from PIL import Image, ImageDraw, ImageOps

from src.config import MediaWorkerError
from src.probe import probe_media, run_ffmpeg
from src.templates.cards_subtitles import draw_subtitle_bar
from src.templates.draw_utils import balance_two_lines_units, resolve_best_cjk_font
from src.templates.media_helpers import (
    encode_rgb_pipe_to_mp4,
    even_dim,
    iter_decoded_video_frames,
    prepare_media_source,
)


def _fmt_ass_time(sec: float) -> str:
    cs = max(0, int(round(sec * 100)))
    h, rem = divmod(cs, 360_000)
    m, rem = divmod(rem, 6_000)
    s, cs_rem = divmod(rem, 100)
    return f"{h}:{m:02d}:{s:02d}.{cs_rem:02d}"


def _escape_ass(text: str) -> str:
    return str(text).replace("\\", "＼").replace("{", "").replace("}", "").replace("\r", " ").replace("\n", " ")


def _escape_filter_path(path: Path) -> str:
    return str(path).replace("\\", "/").replace(":", "\\:").replace("'", "\\'").replace(",", "\\,").replace("[", "\\[").replace("]", "\\]")


def normalize_translate_cues(
    subtitles: list[dict[str, Any]],
    duration_sec: float,
    bilingual: bool = False,
    max_line_units: float = 14.0,
) -> list[dict[str, Any]]:
    """整理并均衡双行切分多语言译中字幕条目。"""
    normalized: list[dict[str, Any]] = []
    for raw in subtitles:
        txt = str(raw.get("text") or raw.get("translated_text") or "").strip()
        if not txt:
            continue
        raw_start = raw.get("start_sec") if raw.get("start_sec") is not None else raw.get("start")
        raw_end = raw.get("end_sec") if raw.get("end_sec") is not None else raw.get("end")
        start = max(0.0, float(raw_start) if raw_start is not None else 0.0)
        end = float(raw_end) if raw_end is not None else duration_sec
        end = min(duration_sec, max(start + 0.15, end))
        if end <= start:
            continue
        lines = balance_two_lines_units(txt, max_line_units=max_line_units)
        src_txt = str(raw.get("source_text") or "").strip()
        normalized.append(
            {
                "start_sec": round(start, 3),
                "end_sec": round(end, 3),
                "text": txt,
                "lines": lines,
                "balanced_text": "\n".join(lines),
                "source_text": src_txt if bilingual and src_txt and src_txt != txt else "",
            }
        )
    return normalized


def _build_ass_script(
    cues: list[dict[str, Any]], width: int, height: int, font_name: str, font_size: int
) -> str:
    """生成带高对比描边阴影与均衡双行换行的 ASS 字幕脚本。"""
    portrait = height > width * 1.15
    margin_v = max(24, int(height * (0.095 if portrait else 0.065)))
    margin_lr = max(24, int(width * 0.06))
    outline = max(2, int(round(min(width, height) / 360.0 * 2.4)))
    sub_size = max(14, int(font_size * 0.62))

    header = (
        "[Script Info]\n"
        "ScriptType: v4.00+\n"
        f"PlayResX: {width}\n"
        f"PlayResY: {height}\n"
        "WrapStyle: 2\n"
        "ScaledBorderAndShadow: yes\n\n"
        "[V4+ Styles]\n"
        "Format: Name,Fontname,Fontsize,PrimaryColour,SecondaryColour,OutlineColour,BackColour,"
        "Bold,Italic,Underline,StrikeOut,ScaleX,ScaleY,Spacing,Angle,BorderStyle,Outline,Shadow,"
        "Alignment,MarginL,MarginR,MarginV,Encoding\n"
        f"Style: Default,{font_name},{font_size},&H00FFFFFF,&H00FFFFFF,&H000D1117,&H90000000,"
        f"-1,0,0,0,100,100,0,0,1,{outline},1,2,{margin_lr},{margin_lr},{margin_v},1\n"
        f"Style: SubSource,{font_name},{sub_size},&H00D8E0EA,&H00D8E0EA,&H000D1117,&H80000000,"
        f"0,0,0,0,100,100,0,0,1,{max(1, outline - 1)},1,2,{margin_lr},{margin_lr},{max(10, margin_v - font_size - 8)},1\n\n"
        "[Events]\n"
        "Format: Layer,Start,End,Style,Name,MarginL,MarginR,MarginV,Effect,Text\n"
    )
    events: list[str] = []
    for cue in cues:
        st, et = _fmt_ass_time(cue["start_sec"]), _fmt_ass_time(cue["end_sec"])
        body = "\\N".join(_escape_ass(ln) for ln in cue["lines"])
        events.append(f"Dialogue: 1,{st},{et},Default,,0,0,0,,{body}")
        if cue.get("source_text"):
            events.append(f"Dialogue: 0,{st},{et},SubSource,,0,0,0,,{_escape_ass(cue['source_text'])}")
    return header + "\n".join(events) + "\n"


def render_translate_zh(
    output_path: str,
    video_path: str | None = None,
    image_path: str | None = None,
    audio_path: str | None = None,
    subtitles: list[dict[str, Any]] | None = None,
    source_language: str | None = None,
    target_language: str = "zh",
    bilingual: bool = False,
    preserve_aspect: bool = True,
    preserve_audio: bool = True,
    width: int | None = None,
    height: int | None = None,
    fps: float | None = None,
    duration_sec: float | None = None,
    font_size: int | None = None,
    crf: int = 20,
    config: dict[str, Any] | None = None,
) -> dict[str, Any]:
    """执行 translate-zh 多语言译中烧录：均衡双行中文字幕 + 保留原声与原画幅。"""
    cfg = dict(config or {})
    tz_raw = cfg.get("translate_zh")
    tz_cfg: dict[str, Any] = tz_raw if isinstance(tz_raw, dict) else {}
    bilingual = bool(bilingual or cfg.get("bilingual") or tz_cfg.get("bilingual", False))
    src_lang = source_language or cfg.get("source_language") or tz_cfg.get("source_language") or "auto"
    raw_subs = list(subtitles if subtitles is not None else (cfg.get("subtitles") or []))

    src = prepare_media_source(
        output_path=output_path,
        video_path=video_path,
        image_path=image_path,
        audio_path=audio_path,
        width=None if (preserve_aspect and width is None) else width,
        height=None if (preserve_aspect and height is None) else height,
        fps=fps,
        duration_sec=duration_sec,
        default_aspect="preserve",
    )
    out_w, out_h = src.out_w, src.out_h
    if preserve_aspect and src.video_path and width is None and height is None:
        out_w, out_h = even_dim(src.src_w), even_dim(src.src_h)

    portrait = out_h > out_w * 1.15
    max_units = 12.0 if portrait else 16.0
    cues = normalize_translate_cues(raw_subs, src.duration_sec, bilingual=bilingual, max_line_units=max_units)
    eff_font_size = font_size or max(22, int(round(min(out_w, out_h) * (0.048 if portrait else 0.052))))
    font_path = resolve_best_cjk_font()
    font_name = Path(font_path).stem if font_path else "Noto Sans CJK SC"
    font_dir = str(Path(font_path).parent) if font_path else "/usr/share/fonts"

    render_engine = "ffmpeg_ass_translate_zh"
    ass_burned = False
    if cues:
        with tempfile.TemporaryDirectory(prefix="opc_translate_zh_") as tmpdir:
            ass_file = Path(tmpdir) / "translate_zh.ass"
            ass_file.write_text(_build_ass_script(cues, out_w, out_h, font_name, eff_font_size), encoding="utf-8")
            ass_expr = f"ass='{_escape_filter_path(ass_file)}':fontsdir='{_escape_filter_path(Path(font_dir))}'"
            vf = (
                f"scale={out_w}:{out_h}:force_original_aspect_ratio=decrease,"
                f"pad={out_w}:{out_h}:(ow-iw)/2:(oh-ih)/2:black,setsar=1,fps={src.out_fps:.3f},{ass_expr},format=yuv420p"
            )
            ff_args: list[str] = []
            if src.video_path:
                ff_args.extend(["-i", src.video_path])
            else:
                assert src.image_path is not None
                ff_args.extend(["-loop", "1", "-framerate", f"{src.out_fps:.3f}", "-t", f"{src.duration_sec:.4f}", "-i", src.image_path])
            if src.audio_path:
                ff_args.extend(["-i", src.audio_path, "-vf", vf, "-map", "0:v:0", "-map", "1:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
            elif src.video_path and src.has_orig_audio and preserve_audio:
                ff_args.extend(["-vf", vf, "-map", "0:v:0", "-map", "0:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
            else:
                ff_args.extend(["-vf", vf, "-map", "0:v:0", "-an"])
            ff_args.extend(["-t", f"{src.duration_sec:.4f}", "-c:v", "libx264", "-preset", "fast", "-crf", str(crf), "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(src.out_path)])
            try:
                if os.getenv("OPC_DISABLE_LIBASS", "").strip().lower() in {"1", "true", "yes"}:
                    raise MediaWorkerError("disabled libass for test")
                run_ffmpeg(ff_args)
                ass_burned = True
            except MediaWorkerError:
                ass_burned = False

    if not ass_burned:
        render_engine = "pillow_overlay_translate_zh"
        scale = min(out_w, out_h) / 720.0

        def _frames() -> Any:
            if src.video_path:
                raw_iter = iter_decoded_video_frames(src.video_path, out_w, out_h, src.out_fps, src.total_frames, fit_mode="contain")
            else:
                assert src.static_image is not None
                fitted = np.asarray(ImageOps.fit(src.static_image, (out_w, out_h), method=Image.Resampling.LANCZOS), dtype=np.uint8)
                raw_iter = (fitted for _ in range(src.total_frames))
            for idx, frame_rgb in enumerate(raw_iter):
                t_sec = idx / src.out_fps
                active = next((c for c in cues if c["start_sec"] <= t_sec <= c["end_sec"]), None)
                if active:
                    canvas = Image.fromarray(frame_rgb, mode="RGB").convert("RGBA")
                    draw_subtitle_bar(ImageDraw.Draw(canvas), active["balanced_text"], out_w, out_h, {"subtitle_bg_rgba": None}, scale, bottom_margin_ratio=0.065)
                    yield np.asarray(canvas.convert("RGB"), dtype=np.uint8)
                else:
                    yield frame_rgb

        encode_rgb_pipe_to_mp4(src, _frames(), crf=crf)

    out_meta = probe_media(str(src.out_path))
    return {
        "template_id": "translate-zh",
        "template_name": "多语言译中",
        "output_path": str(src.out_path),
        "rendered_frames": src.total_frames,
        "font_path": font_path or "PIL_DEFAULT",
        "render_engine": render_engine,
        "preserved_audio": bool(out_meta.get("has_audio")),
        "preserved_aspect": preserve_aspect,
        "subtitle_count": len(cues),
        "balanced_subtitles": [{"start_sec": c["start_sec"], "end_sec": c["end_sec"], "lines": c["lines"]} for c in cues],
        "rmbg": {"applied": False, "reason": "多语言译中不依赖 RMBG", "elapsed_ms": 0},
        "meta": {"render_engine": render_engine, "source_language": src_lang, "target_language": target_language, "bilingual": bilingual},
        "media": out_meta,
    }
