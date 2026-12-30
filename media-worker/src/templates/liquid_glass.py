"""液态玻璃双引擎（liquid-prism 棱镜卡 / liquid-dock 悬浮胶囊）高保真 SDF 折射渲染器。"""

from __future__ import annotations

from typing import Any

import numpy as np
from PIL import Image, ImageDraw, ImageOps

from src.probe import probe_media
from src.templates.cards_subtitles import draw_subtitle_bar
from src.templates.draw_utils import get_font, measure_text, resolve_best_cjk_font, wrap_two_lines
from src.templates.glass_orbit_sdf import (
    compose_blurred_stage,
    gaussian_blur_rgb,
    get_cv2,
    render_sdf_frosted_plate,
)
from src.templates.media_helpers import (
    encode_rgb_pipe_to_mp4,
    iter_decoded_video_frames,
    prepare_media_source,
    resolve_palette_accent,
)


def _round_corners_rgba(rgb: np.ndarray, radius: int) -> Image.Image:
    """将 RGB 画面裁剪为平滑抗锯齿圆角 RGBA 图像。"""
    h, w = rgb.shape[:2]
    mask = Image.new("L", (w, h), 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, w - 1, h - 1), radius=max(4, radius), fill=255)
    img = Image.fromarray(rgb, mode="RGB").convert("RGBA")
    img.putalpha(mask)
    return img


def render_liquid_prism_frame(
    raw_rgb: np.ndarray,
    w: int,
    h: int,
    title: str,
    eyebrow: str,
    sub_txt: str,
    accent: tuple[int, int, int, int],
) -> np.ndarray:
    """渲染 liquid-prism（左侧模糊底+SDF折射棱镜标题卡，右侧圆角人物分栏，底部硬字幕）。"""
    scale = min(w, h) / 720.0
    # 左侧环境模糊底图 + 暗角遮罩
    small = np.asarray(Image.fromarray(raw_rgb).resize((max(16, w // 8), max(16, h // 8)), Image.Resampling.BILINEAR), dtype=np.uint8)
    blurred = gaussian_blur_rgb(small, 5.5)
    bg_full = np.asarray(Image.fromarray(blurred).resize((w, h), Image.Resampling.BILINEAR), dtype=np.float32) * 0.62
    canvas = Image.fromarray(np.clip(bg_full, 0, 255).astype(np.uint8), mode="RGB").convert("RGBA")

    # 右侧大圆角人物视窗
    if w >= h:
        cam_x, cam_y = int(w * 0.485), int(h * 0.03)
        cam_w, cam_h = int(w * 0.49), int(h * 0.94)
        card_x, card_y = int(w * 0.055), int(h * 0.34)
        card_w, card_h = int(w * 0.38), int(h * 0.22)
    else:
        cam_x, cam_y = int(w * 0.06), int(h * 0.06)
        cam_w, cam_h = int(w * 0.88), int(h * 0.54)
        card_x, card_y = int(w * 0.08), int(h * 0.63)
        card_w, card_h = int(w * 0.84), int(h * 0.16)

    cam_fit = np.asarray(ImageOps.fit(Image.fromarray(raw_rgb), (cam_w, cam_h), method=Image.Resampling.LANCZOS), dtype=np.uint8)
    cam_rgba = _round_corners_rgba(cam_fit, int(24 * scale))
    canvas.alpha_composite(cam_rgba, (cam_x, cam_y))
    ImageDraw.Draw(canvas).rounded_rectangle(
        (cam_x, cam_y, cam_x + cam_w, cam_y + cam_h),
        radius=int(24 * scale),
        outline=(255, 255, 255, 95),
        width=max(1, int(2 * scale)),
    )

    # 左侧 SDF 液态棱镜玻璃卡
    stage_rgb = np.asarray(canvas.convert("RGB"), dtype=np.uint8)
    plate = render_sdf_frosted_plate(stage_rgb, card_x, card_y, card_w, card_h, int(20 * scale), accent[:3], ink_rgb=(28, 32, 42))
    p_draw = ImageDraw.Draw(plate)
    eb_str = (eyebrow or "本期口播")[:16]
    t_str = (title or "自动剪辑")[:18]
    eb_font = get_font(int(17 * scale), bold=False)
    t_font = get_font(min(int(40 * scale), max(20, int((card_w * 0.78) / max(1, len(t_str))))), bold=True)
    p_draw.text((int(26 * scale), int(26 * scale)), eb_str, font=eb_font, fill=(225, 232, 244, 215))
    p_draw.text((int(26 * scale), int(56 * scale)), t_str, font=t_font, fill=(255, 255, 255, 255))
    canvas.alpha_composite(plate, (card_x, card_y))

    if sub_txt:
        draw_subtitle_bar(ImageDraw.Draw(canvas), sub_txt, w, h, {"subtitle_bg_rgba": None}, scale, bottom_margin_ratio=0.05)
    return np.asarray(canvas.convert("RGB"), dtype=np.uint8)


def render_liquid_dock_frame(
    raw_rgb: np.ndarray,
    w: int,
    h: int,
    title: str,
    eyebrow: str,
    sub_txt: str,
    accent: tuple[int, int, int, int],
) -> np.ndarray:
    """渲染 liquid-dock（全画幅居中人像+模糊扩展，下方液态玻璃悬浮胶囊实时显示口播字幕）。"""
    scale = min(w, h) / 720.0
    stage_rgb = compose_blurred_stage(raw_rgb, w, h)
    canvas = Image.fromarray(stage_rgb, mode="RGB").convert("RGBA")

    dock_txt = sub_txt.strip() or title.strip() or "AI-OPC 口播包装"
    d_font = get_font(int(26 * scale), bold=True)
    eb_font = get_font(int(13 * scale), bold=True)
    tmp_draw = ImageDraw.Draw(canvas)
    lines = wrap_two_lines(tmp_draw, dock_txt, d_font, max_width=int(w * 0.66))
    tw_max = max((measure_text(tmp_draw, ln, d_font)[0] for ln in lines), default=int(180 * scale))
    dock_w = min(int(w * 0.84), max(int(360 * scale), tw_max + int(88 * scale)))
    dock_h = int((76 + (len(lines) - 1) * 34) * scale)
    dock_x = (w - dock_w) // 2
    dock_y = int(h * 0.84) - dock_h

    plate = render_sdf_frosted_plate(stage_rgb, dock_x, dock_y, dock_w, dock_h, dock_h // 2, accent[:3], ink_rgb=(32, 36, 44))
    p_draw = ImageDraw.Draw(plate)
    eb_label = (eyebrow or "ON AIR")[:18]
    ew, _ = measure_text(p_draw, eb_label, eb_font)
    p_draw.text(((dock_w - ew) // 2, int(11 * scale)), eb_label, font=eb_font, fill=(235, 242, 252, 215))
    sy = int(31 * scale)
    for ln in lines:
        lw, _ = measure_text(p_draw, ln, d_font)
        p_draw.text(((dock_w - lw) // 2, sy), ln, font=d_font, fill=(255, 255, 255, 255))
        sy += int(32 * scale)
    canvas.alpha_composite(plate, (dock_x, dock_y))
    return np.asarray(canvas.convert("RGB"), dtype=np.uint8)


def render_liquid_glass_video(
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
    engine_label: str = "vector_fallback",
) -> dict[str, Any]:
    """渲染液态玻璃系列（vector_fallback / SDF 折射双轨降级路径）。"""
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
    accent = resolve_palette_accent(preset, cfg, default=(160, 210, 255, 255))
    title = str(cfg.get("hero_title") or cfg.get("topic") or cfg.get("title") or preset["name"])
    eyebrow = str(cfg.get("hero_eyebrow") or cfg.get("eyebrow") or ("ON AIR" if template_id == "liquid-dock" else "本期口播"))
    subtitles = list(cfg.get("subtitles") or [])

    def _frames() -> Any:
        if src.video_path:
            raw_iter = iter_decoded_video_frames(src.video_path, src.out_w, src.out_h, src.out_fps, src.total_frames, fit_mode="keep_aspect")
        else:
            assert src.static_image is not None
            fitted = np.asarray(src.static_image, dtype=np.uint8)
            raw_iter = (fitted for _ in range(src.total_frames))
        for idx, raw_rgb in enumerate(raw_iter):
            t_sec = idx / src.out_fps
            sub_txt = next((str(c.get("text", "")) for c in subtitles if float(c.get("start_sec", 0.0)) <= t_sec <= float(c.get("end_sec", 0.0))), "")
            if template_id == "liquid-dock":
                yield render_liquid_dock_frame(raw_rgb, src.out_w, src.out_h, title, eyebrow, sub_txt, accent)
            else:
                yield render_liquid_prism_frame(raw_rgb, src.out_w, src.out_h, title, eyebrow, sub_txt, accent)

    written = encode_rgb_pipe_to_mp4(src, _frames(), crf=crf)
    return {
        "template_id": template_id,
        "template_name": preset["name"],
        "output_path": str(src.out_path),
        "rendered_frames": written,
        "font_path": resolve_best_cjk_font() or "PIL_DEFAULT",
        "render_engine": engine_label,
        "rmbg": {"applied": False, "reason": "液态玻璃不依赖 RMBG", "elapsed_ms": 0},
        "meta": {"render_engine": engine_label, "cv2_available": get_cv2() is not None, "sdf_refraction": True},
        "media": probe_media(str(src.out_path)),
    }
