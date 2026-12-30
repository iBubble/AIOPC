"""信息图 4 引擎渲染器：podcast-wave（金色声波）、podcast-spectrum（紫色频谱）、presenter-flow（步骤流程图）、presenter-numbers（数字滚动与点阵）。"""

from __future__ import annotations

import math
import subprocess
import tempfile
from pathlib import Path
from typing import Any

import numpy as np
from PIL import Image, ImageDraw, ImageOps

from src.config import MediaWorkerError, load_settings
from src.media_env import resolve_ffmpeg
from src.probe import probe_media
from src.templates.cards_subtitles import draw_subtitle_bar, ease_out_cubic
from src.templates.draw_utils import (
    get_font,
    measure_text,
    parse_rgba,
    resolve_best_cjk_font,
    wrap_two_lines,
)
from src.templates.infographic_utils import build_infographic_segments
from src.templates.media_helpers import (
    PreparedMediaSource,
    iter_decoded_video_frames,
    prepare_media_source,
)


def _iter_source_thumbs(src: PreparedMediaSource, thumb_w: int, thumb_h: int) -> Any:
    """流式输出右下/右侧/左上人物视窗帧，兼容视频与静态人像图。"""
    if src.video_path:
        yield from iter_decoded_video_frames(src.video_path, thumb_w, thumb_h, src.out_fps, src.total_frames, fit_mode="cover")
    else:
        assert src.static_image is not None
        fitted = np.asarray(ImageOps.fit(src.static_image, (thumb_w, thumb_h), method=Image.Resampling.LANCZOS), dtype=np.uint8)
        for _ in range(src.total_frames):
            yield fitted


def _render_flow_or_numbers_frame(
    template_id: str,
    w: int,
    h: int,
    t: float,
    dur: float,
    title: str,
    seg: dict[str, Any],
    sub_text: str,
    cam_rgb: np.ndarray,
    cam_box: tuple[int, int, int, int],
    palette: dict[str, Any],
) -> np.ndarray:
    """绘制 presenter-flow（步骤流程图）或 presenter-numbers（数字滚动与点阵）单帧。"""
    is_flow = template_id == "presenter-flow"
    scale = min(w, h) / 720.0
    bg_col = parse_rgba(palette.get("bg"), (244, 242, 233, 255) if is_flow else (30, 39, 40, 255))
    ink_col = parse_rgba(palette.get("ink"), (51, 57, 33, 255) if is_flow else (240, 245, 249, 255))
    acc_col = parse_rgba(palette.get("accent"), (90, 113, 17, 255) if is_flow else (188, 203, 118, 255))
    card_col = parse_rgba(palette.get("card"), (217, 229, 213, 255) if is_flow else (46, 58, 60, 255))
    stage_bg = (23, 32, 38, 255)

    canvas = Image.new("RGBA", (w, h), stage_bg)
    draw = ImageDraw.Draw(canvas)
    cx, cy, cw, ch = cam_box
    panel_x, panel_y = int(w * 0.02), int(h * 0.03)
    panel_w = (cx - int(w * 0.035)) if w >= h else (w - panel_x * 2)
    panel_h = int(h * 0.78) if w >= h else (h - cy - ch - int(h * 0.16))
    if w < h:
        panel_y = cy + ch + int(h * 0.025)
    draw.rectangle((panel_x, panel_y, panel_x + panel_w, panel_y + panel_h), fill=bg_col)

    # 粘贴人物视窗并描边
    cam_img = Image.fromarray(cam_rgb, mode="RGB").convert("RGBA")
    canvas.paste(cam_img, (cx, cy))

    pad_x = panel_x + int(24 * scale)
    eyebrow = "制作手记   /   WORKFLOW" if is_flow else "口播图解   /   IN FOCUS"
    eb_font = get_font(int(17 * scale), bold=True)
    draw.text((pad_x, panel_y + int(18 * scale)), eyebrow, font=eb_font, fill=acc_col)
    line_y = panel_y + int(48 * scale)
    draw.line((pad_x, line_y, panel_x + panel_w - int(24 * scale), line_y), fill=acc_col, width=max(2, int(2 * scale)))

    t_str = (title or "口播要点拆解")[:24]
    t_font = get_font(min(int(42 * scale), max(18, int((panel_w * 0.85) / max(1, len(t_str))))), bold=True)
    draw.text((pad_x, panel_y + int(62 * scale)), t_str, font=t_font, fill=ink_col)

    seg_t = max(0.0, t - float(seg["start"]))
    seg_span = max(0.4, float(seg["end"]) - float(seg["start"]))

    if is_flow:
        nodes: list[str] = list(seg.get("nodes") or ["步骤"])[:3]
        n_count = max(1, len(nodes))
        gap = int(20 * scale)
        avail_w = panel_w - int(48 * scale)
        box_w = min(int(170 * scale), max(72, (avail_w - gap * (n_count - 1)) // n_count))
        box_h = int(76 * scale)
        ny = panel_y + int(panel_h * 0.44)
        active_step = min(n_count - 1, int((seg_t / seg_span) * n_count))
        for i, word in enumerate(nodes):
            delay = 0.25 * i
            prog = ease_out_cubic((seg_t - delay) / 0.35)
            if prog <= 0.02:
                continue
            bx = pad_x + i * (box_w + gap)
            if i > 0:
                draw.line((bx - gap, ny + box_h // 2, bx, ny + box_h // 2), fill=acc_col, width=max(2, int(3 * scale)))
            is_active = i == active_step
            fill_c = acc_col if is_active else card_col
            txt_c = (255, 255, 255, 255) if is_active else ink_col
            dy = int((1.0 - prog) * 14 * scale)
            draw.rounded_rectangle((bx, ny + dy, bx + box_w, ny + dy + box_h), radius=int(10 * scale), fill=fill_c)
            n_font = get_font(min(int(24 * scale), max(13, int((box_w * 0.78) / max(1, len(word))))), bold=True)
            nw, nh = measure_text(draw, word, n_font)
            draw.text((bx + (box_w - nw) // 2, ny + dy + (box_h - nh) // 2 - int(2 * scale)), word, font=n_font, fill=txt_c)
        ctx_font = get_font(int(20 * scale))
        ctx_line = str(seg.get("text") or "")[:24]
        draw.text((pad_x, ny + box_h + int(22 * scale)), ctx_line, font=ctx_font, fill=ink_col)
    else:
        dot_count = int(seg.get("dot_count") or 0)
        if dot_count > 0:
            cols = max(1, math.ceil(math.sqrt(dot_count)))
            gap = min(int(18 * scale), max(4, int(150 * scale / cols)))
            d_sz = max(2, int(gap * 0.52))
            grid_y0 = panel_y + int(panel_h * 0.36)
            reveal_cols = max(1, int(math.ceil(cols * min(1.0, seg_t / min(0.8, seg_span * 0.45)))))
            for idx in range(dot_count):
                r, c = divmod(idx, cols)
                if c >= reveal_cols:
                    continue
                dx = pad_x + c * gap
                dy = grid_y0 + r * gap
                draw.rectangle((dx, dy, dx + d_sz, dy + d_sz), fill=acc_col)

        # 数字滚动 + 重点词强调
        roll_val = seg.get("roll_value")
        focus_txt = str(seg.get("focus") or "重点")
        if roll_val is not None:
            k_roll = ease_out_cubic(seg_t / 0.55)
            cur_num = float(roll_val) * k_roll
            num_disp = f"{int(round(cur_num))}" if abs(float(roll_val) - round(float(roll_val))) < 1e-3 else f"{cur_num:.1f}"
            focus_txt = f"{num_disp}{seg.get('roll_suffix', '')}"
        fx = pad_x + (int(190 * scale) if dot_count > 0 else 0)
        fy = panel_y + int(panel_h * 0.38)
        max_fw = max(80, panel_w - (fx - panel_x) - int(24 * scale))
        f_font = get_font(min(int(58 * scale), max(22, int(max_fw / max(1, len(focus_txt))))), bold=True)
        draw.text((fx, fy), focus_txt, font=f_font, fill=acc_col)
        line_p = ease_out_cubic(seg_t / 0.55)
        draw.rectangle((fx, fy + int(76 * scale), fx + int(max_fw * 0.8 * line_p), fy + int(79 * scale)), fill=acc_col)
        ctx_font = get_font(int(21 * scale))
        draw.text((fx, fy + int(92 * scale)), str(seg.get("text") or "")[:18], font=ctx_font, fill=ink_col)

    # 底部进度条 + 硬字幕
    bar_y = panel_y + panel_h - int(28 * scale)
    bar_w = panel_w - int(48 * scale)
    track_col = (185, 197, 187, 255) if is_flow else (81, 71, 71, 255)
    draw.rectangle((pad_x, bar_y, pad_x + bar_w, bar_y + max(2, int(3 * scale))), fill=track_col)
    prog_all = max(0.0, min(1.0, t / max(0.1, dur)))
    draw.rectangle((pad_x, bar_y, pad_x + int(bar_w * prog_all), bar_y + max(2, int(3 * scale))), fill=acc_col)

    if sub_text:
        draw_subtitle_bar(draw, sub_text, w, h, {"subtitle_bg_rgba": None}, scale, bottom_margin_ratio=0.045)
    return np.asarray(canvas.convert("RGB"), dtype=np.uint8)


def _render_podcast_bg_frame(
    template_id: str,
    w: int,
    h: int,
    t: float,
    dur: float,
    title: str,
    sub_text: str,
    cam_rgb: np.ndarray,
    cam_box: tuple[int, int, int, int],
    palette: dict[str, Any],
) -> np.ndarray:
    """绘制 podcast-wave / podcast-spectrum 舞台底图（波形/频谱占位区保持纯黑以供 FFmpeg colorkey/overlay 实时合成）。"""
    is_wave = template_id == "podcast-wave"
    scale = min(w, h) / 720.0
    bg_col = parse_rgba(palette.get("bg"), (20, 29, 40, 255) if is_wave else (33, 26, 46, 255))
    ink_col = parse_rgba(palette.get("ink"), (240, 245, 249, 255))
    acc_col = parse_rgba(palette.get("accent"), (255, 189, 112, 255) if is_wave else (230, 164, 231, 255))

    canvas = Image.new("RGBA", (w, h), (10, 12, 16, 255))
    draw = ImageDraw.Draw(canvas)
    cx, cy, cw, ch = cam_box
    panel_x, panel_y = int(w * 0.03), int(h * 0.035)
    panel_w = (cx - int(w * 0.05)) if w >= h else (w - panel_x * 2)
    panel_h = int(h * 0.78) if w >= h else int(h * 0.84)
    draw.rounded_rectangle((panel_x, panel_y, panel_x + panel_w, panel_y + panel_h), radius=int(12 * scale), fill=bg_col)
    canvas.paste(Image.fromarray(cam_rgb, mode="RGB").convert("RGBA"), (cx, cy))

    if w >= h:
        tx0, ty0 = panel_x + int(24 * scale), panel_y + int(18 * scale)
        max_tw = panel_w - int(48 * scale)
    else:
        tx0, ty0 = cx + cw + int(20 * scale), cy + int(28 * scale)
        max_tw = max(120, panel_x + panel_w - tx0 - int(20 * scale))

    eb_font = get_font(int(17 * scale), bold=True)
    draw.text((tx0, ty0), "播客现场   /   ON AIR", font=eb_font, fill=acc_col)
    t_str = (title or "播客原声讲解")[:24]
    t_font = get_font(min(int(40 * scale), max(18, int(max_tw / max(1, len(t_str))))), bold=True)
    draw.text((tx0, ty0 + int(32 * scale)), t_str, font=t_font, fill=ink_col)
    sub_label_y = panel_y + int(panel_h * (0.58 if w >= h else 0.30))
    draw.text((panel_x + int(24 * scale), sub_label_y), "原声波形" if is_wave else "原声频谱", font=get_font(int(18 * scale)), fill=acc_col)

    bar_y = panel_y + panel_h - int(26 * scale)
    bar_w = panel_w - int(48 * scale)
    draw.rectangle((panel_x + int(24 * scale), bar_y, panel_x + int(24 * scale) + bar_w, bar_y + max(2, int(3 * scale))), fill=(81, 71, 71, 255))
    draw.rectangle((panel_x + int(24 * scale), bar_y, panel_x + int(24 * scale) + int(bar_w * min(1.0, t / max(0.1, dur))), bar_y + max(2, int(3 * scale))), fill=acc_col)

    if sub_text:
        if w < h:
            s_font = get_font(int(30 * scale), bold=True)
            lines = wrap_two_lines(draw, sub_text, s_font, max_width=panel_w - int(48 * scale))
            sy = panel_y + int(panel_h * 0.62)
            for ln in lines:
                draw.text((panel_x + int(24 * scale), sy), ln, font=s_font, fill=(255, 255, 255, 255))
                sy += int(42 * scale)
        else:
            draw_subtitle_bar(draw, sub_text, w, h, {"subtitle_bg_rgba": None}, scale, bottom_margin_ratio=0.045)
    return np.asarray(canvas.convert("RGB"), dtype=np.uint8)


def render_infographic_video(
    template_id: str,
    preset: dict[str, Any],
    output_path: str,
    video_path: str | None = None,
    image_path: str | None = None,
    audio_path: str | None = None,
    width: int | None = None,
    height: int | None = None,
    fps: float | None = None,
    duration_sec: float | None = None,
    config: dict[str, Any] | None = None,
    crf: int = 20,
) -> dict[str, Any]:
    """渲染 4 套信息图模板（podcast-wave / podcast-spectrum / presenter-flow / presenter-numbers）。"""
    cfg = dict(config or {})
    src = prepare_media_source(
        output_path=output_path,
        video_path=video_path,
        image_path=image_path,
        audio_path=audio_path,
        width=width,
        height=height,
        fps=fps or 24.0,
        duration_sec=duration_sec,
        default_aspect=str(preset.get("aspect_ratio", "16:9")),
    )
    is_podcast = template_id in {"podcast-wave", "podcast-spectrum"}
    is_wave = template_id == "podcast-wave"
    is_flow = template_id == "presenter-flow"
    title = str(cfg.get("hero_title") or cfg.get("topic") or cfg.get("title") or preset["name"])
    subtitles = list(cfg.get("subtitles") or [])
    points = list(cfg.get("points") or cfg.get("stages") or [])
    palette: dict[str, Any] = dict(preset.get("palette") or {})
    if isinstance(cfg.get("palette"), dict):
        palette.update({k: v for k, v in cfg["palette"].items() if v is not None})

    w, h = src.out_w, src.out_h
    if w >= h:
        cam_w, cam_h = int(w * 0.40), int(h * 0.78)
        cam_box = (w - cam_w - int(w * 0.02), int(h * 0.03), cam_w, cam_h)
        wave_box = (int(w * 0.045), int(h * 0.32), int(w * 0.49), int(h * 0.21))
    else:
        cam_size = int(w * 0.25)
        cam_box = (int(w * 0.06), int(h * 0.055), cam_size, cam_size)
        wave_box = (int(w * 0.06), int(h * 0.38), int(w * 0.88), int(h * 0.14))

    segments = build_infographic_segments(subtitles, src.duration_sec, title, points=points, flow_mode=is_flow)
    ffmpeg_bin = resolve_ffmpeg()
    cmd = [ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-y", "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{w}x{h}", "-r", f"{src.out_fps:.3f}", "-i", "pipe:0"]
    audio_idx: int | None = None
    if src.audio_path:
        cmd.extend(["-i", src.audio_path])
        audio_idx = 1
    elif src.video_path and src.has_orig_audio:
        cmd.extend(["-i", src.video_path])
        audio_idx = 1

    if is_podcast:
        wx, wy, ww, wh = wave_box
        ww, wh = max(32, ww // 2 * 2), max(16, wh // 2 * 2)
        if is_wave:
            viz = (
                f"aformat=channel_layouts=mono,"
                f"showwaves=s={ww}x{wh}:mode=line:rate={src.out_fps:.3f}:colors=0xd8d8d8:scale=sqrt,"
                f"format=rgba,colorchannelmixer=rr=1.18:gg=0.88:bb=0.52,colorkey=black:0.06:0"
            )
        else:
            # FFmpeg 4.2.4 showfreqs 不支持 rate 参数，先重采样为 48kHz 再用后置 fps 滤镜对齐输出帧率
            viz = (
                f"aresample=48000,aformat=channel_layouts=mono,"
                f"showfreqs=s={ww}x{wh}:mode=bar:ascale=sqrt:fscale=log:colors=0xe6a4e7,"
                f"fps={src.out_fps:.3f},format=rgba,colorkey=black:0.04:0"
            )
        if audio_idx is not None:
            fc = f"[{audio_idx}:a:0]{viz}[viz];[0:v][viz]overlay={wx}:{wy}:eof_action=pass,format=yuv420p[vout]"
            cmd.extend(["-filter_complex", fc, "-map", "[vout]", "-map", f"{audio_idx}:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
        else:
            fc = f"sine=frequency=220:sample_rate=48000:duration={src.duration_sec:.3f},{viz}[viz];[0:v][viz]overlay={wx}:{wy}:eof_action=pass,format=yuv420p[vout]"
            cmd.extend(["-filter_complex", fc, "-map", "[vout]", "-an"])
    else:
        cmd.extend(["-map", "0:v:0"])
        if audio_idx is not None:
            cmd.extend(["-map", f"{audio_idx}:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
        else:
            cmd.append("-an")

    cmd.extend(["-t", f"{src.duration_sec:.4f}", "-c:v", "libx264", "-preset", "fast", "-crf", str(crf), "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(src.out_path)])
    with tempfile.NamedTemporaryFile(mode="w+b", suffix=".log", delete=False) as err_f:
        err_log = Path(err_f.name)
        try:
            proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=err_f)
            assert proc.stdin is not None
            written = 0
            try:
                for idx, cam_rgb in enumerate(_iter_source_thumbs(src, cam_box[2], cam_box[3])):
                    t_sec = idx / src.out_fps
                    seg = next((s for s in segments if s["start"] <= t_sec < s["end"]), segments[-1])
                    sub_txt = next((str(c.get("text", "")) for c in subtitles if float(c.get("start_sec", 0.0)) <= t_sec <= float(c.get("end_sec", 0.0))), "")
                    frame = (
                        _render_podcast_bg_frame(template_id, w, h, t_sec, src.duration_sec, title, sub_txt, cam_rgb, cam_box, palette)
                        if is_podcast
                        else _render_flow_or_numbers_frame(template_id, w, h, t_sec, src.duration_sec, title, seg, sub_txt, cam_rgb, cam_box, palette)
                    )
                    proc.stdin.write(frame.tobytes())
                    written += 1
            except BrokenPipeError:
                pass
            finally:
                proc.stdin.close()
            ret = proc.wait(timeout=load_settings().ffmpeg_timeout_sec)
            if ret != 0:
                raise MediaWorkerError(f"信息图渲染失败: {err_log.read_text(encoding='utf-8', errors='ignore')[-600:]}", status_code=500)
        finally:
            err_log.unlink(missing_ok=True)

    engine = {
        "podcast-wave": "ffmpeg_showwaves_pillow",
        "podcast-spectrum": "ffmpeg_showfreqs_pillow",
        "presenter-flow": "infographic_flow_pillow",
        "presenter-numbers": "infographic_numbers_pillow",
    }[template_id]
    return {
        "template_id": template_id,
        "template_name": preset["name"],
        "output_path": str(src.out_path),
        "rendered_frames": written,
        "font_path": resolve_best_cjk_font() or "PIL_DEFAULT",
        "render_engine": engine,
        "rmbg": {"applied": False, "reason": "信息图模板不依赖 RMBG", "elapsed_ms": 0},
        "meta": {"render_engine": engine, "segments_count": len(segments), "ffmpeg_filter": "showwaves" if is_wave else ("showfreqs" if is_podcast else "none")},
        "media": probe_media(str(src.out_path)),
    }
