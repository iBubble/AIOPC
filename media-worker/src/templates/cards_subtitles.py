"""动效模板浮卡、开场压头大字、主题标与硬字幕绘制组件。"""

from __future__ import annotations

from typing import Any

import numpy as np
from PIL import Image, ImageDraw

from src.templates.draw_utils import (
    draw_outlined_text,
    get_font,
    measure_text,
    wrap_two_lines,
)


def ease_out_cubic(x: float) -> float:
    """三次缓出插值函数，用于浮卡与标题平滑入场。"""
    c = max(0.0, min(1.0, x))
    return 1.0 - (1.0 - c) ** 3


def _extract_fg_alpha(foreground_mask: Image.Image | np.ndarray, width: int, height: int) -> np.ndarray | None:
    """将 PIL RGBA 或 ndarray 人物前景提取为与 (height, width) 对齐的 float32 Alpha 遮罩。"""
    if isinstance(foreground_mask, Image.Image):
        if "A" not in foreground_mask.getbands():
            return None
        a_img = foreground_mask.getchannel("A")
        if a_img.size != (width, height):
            a_img = a_img.resize((width, height), Image.Resampling.BILINEAR)
        return np.clip(np.asarray(a_img, dtype=np.float32) / 255.0, 0.0, 1.0)
    arr = np.asarray(foreground_mask, dtype=np.float32)
    if arr.ndim == 3:
        arr = arr[:, :, 3] if arr.shape[2] >= 4 else arr[:, :, 0]
    if arr.ndim != 2:
        return None
    if arr.max() > 1.0:
        arr = arr / 255.0
    if arr.shape != (height, width):
        pil_a = Image.fromarray(np.clip(arr * 255.0, 0.0, 255.0).astype(np.uint8), mode="L").resize(
            (width, height), Image.Resampling.BILINEAR
        )
        arr = np.asarray(pil_a, dtype=np.float32) / 255.0
    return np.clip(arr, 0.0, 1.0)


def draw_hero_title(
    canvas: Image.Image,
    title: str,
    eyebrow: str,
    t: float,
    hero_duration: float,
    accent: tuple[int, int, int, int],
    foreground_mask: Image.Image | np.ndarray | None,
    scale: float,
) -> None:
    """绘制开场压头大字；仅使用前景 Alpha 对标题图层做镂空遮挡，绝不覆写动态底图人物 RGB。"""
    if not title or t > hero_duration:
        return
    w, h = canvas.size
    fade_in = ease_out_cubic(t / 0.35)
    fade_out = 1.0 if t < hero_duration - 0.3 else max(0.0, (hero_duration - t) / 0.3)
    alpha = int(255 * min(fade_in, fade_out))
    if alpha <= 4:
        return

    layer = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    draw = ImageDraw.Draw(layer)
    # 无前景抠像时添加顶部柔和暗带，保证大字高可读且不糊主体
    if foreground_mask is None:
        band_h = int(h * 0.31)
        draw.rectangle((0, 0, w, band_h), fill=(12, 14, 20, int(115 * (alpha / 255.0))))

    title_font = get_font(int(min(w, h) * 0.145))
    tw, th = measure_text(draw, title, title_font)
    tx = max(int(20 * scale), (w - tw) // 2)
    # 下移开场大字避开左上角 4 阶段胶囊进度条（720p 下约 83px，较原 57px 下移 26px）
    ty = int(h * (0.15 if foreground_mask is not None else 0.115))
    draw_outlined_text(
        draw,
        (tx, ty),
        title,
        title_font,
        fill=(255, 255, 255, alpha),
        stroke_fill=(14, 16, 22, int(alpha * 0.85)),
        stroke_width=max(2, int(4 * scale)),
    )

    if eyebrow:
        eb_font = get_font(int(20 * scale))
        ew, eh = measure_text(draw, eyebrow, eb_font)
        bx1 = w - int(32 * scale)
        bx0 = bx1 - ew - int(28 * scale)
        by0 = int(28 * scale)
        by1 = by0 + eh + int(14 * scale)
        draw.rounded_rectangle(
            (bx0, by0, bx1, by1),
            radius=int(10 * scale),
            fill=(accent[0], accent[1], accent[2], int(alpha * 0.92)),
        )
        draw.text((bx0 + int(14 * scale), by0 + int(6 * scale)), eyebrow, font=eb_font, fill=(255, 255, 255, alpha))

    # 仅按人物 Alpha 镂空文字图层，保留画布每一帧真实的动态人物与背景像素
    if foreground_mask is not None:
        fg_alpha = _extract_fg_alpha(foreground_mask, w, h)
        if fg_alpha is not None:
            layer_arr = np.asarray(layer, dtype=np.uint8).copy()
            layer_arr[:, :, 3] = np.clip(
                layer_arr[:, :, 3].astype(np.float32) * (1.0 - fg_alpha), 0.0, 255.0
            ).astype(np.uint8)
            layer = Image.fromarray(layer_arr, mode="RGBA")
    canvas.alpha_composite(layer)


def draw_topic_header(
    draw: ImageDraw.ImageDraw,
    eyebrow: str,
    topic: str,
    accent: tuple[int, int, int, int],
    scale: float,
    origin: tuple[int, int] | None = None,
) -> None:
    """绘制左上角主题双行标（眉标 + 粗体主标）。"""
    x0, y0 = origin or (int(32 * scale), int(26 * scale))
    if eyebrow:
        eb_font = get_font(int(18 * scale))
        draw_outlined_text(draw, (x0, y0), eyebrow, eb_font, fill=accent, stroke_width=max(1, int(2 * scale)))
        y0 += int(26 * scale)
    if topic:
        tp_font = get_font(int(30 * scale))
        draw_outlined_text(draw, (x0, y0), topic, tp_font, fill=(255, 255, 255, 255), stroke_width=max(2, int(3 * scale)))


def draw_floating_card(
    draw: ImageDraw.ImageDraw,
    card: dict[str, Any],
    t: float,
    w: int,
    h: int,
    preset: dict[str, Any],
    scale: float,
    checklist_mode: bool = False,
) -> None:
    """绘制左右半透磨砂要点浮卡（支持入场位移、编号眉标与勾选清单动效）。"""
    s_t = float(card.get("start_sec", 0.0))
    e_t = float(card.get("end_sec", 9999.0))
    if not (s_t <= t <= e_t):
        return
    bg = preset.get("card_bg_rgba") or (24, 20, 24, 192)
    border = preset.get("card_border_rgba") or (255, 255, 255, 110)
    accent = preset["accent_rgba"]

    prog = ease_out_cubic((t - s_t) / 0.35)
    side = str(card.get("side", "left")).lower()
    card_w = int(w * 0.31)
    pad = int(16 * scale)
    badge = str(card.get("badge", "")).strip()
    title = str(card.get("title", "")).strip()
    bullets = [str(b) for b in (card.get("bullets") or [])][:4]

    b_font = get_font(int(16 * scale))
    t_font = get_font(int(22 * scale))
    item_font = get_font(int(17 * scale))
    card_h = pad * 2 + (int(24 * scale) if badge else 0) + (int(32 * scale) if title else 0) + len(bullets) * int(28 * scale) + int(6 * scale)

    slide = int((1.0 - prog) * 36 * scale)
    x0 = (int(28 * scale) - slide) if side == "left" else (w - card_w - int(28 * scale) + slide)
    y0 = int(h * 0.28)
    alpha_k = prog

    draw.rounded_rectangle(
        (x0, y0, x0 + card_w, y0 + card_h),
        radius=int(12 * scale),
        fill=(bg[0], bg[1], bg[2], int(bg[3] * alpha_k)),
        outline=(border[0], border[1], border[2], int(border[3] * alpha_k)),
        width=max(1, int(1.5 * scale)),
    )
    # 左侧竖向主题色细条
    draw.rounded_rectangle(
        (x0 + int(6 * scale), y0 + int(12 * scale), x0 + int(10 * scale), y0 + card_h - int(12 * scale)),
        radius=2,
        fill=(accent[0], accent[1], accent[2], int(235 * alpha_k)),
    )

    cy = y0 + pad
    tx = x0 + pad + int(6 * scale)
    if badge:
        draw.text((tx, cy), badge, font=b_font, fill=(accent[0], accent[1], accent[2], int(255 * alpha_k)))
        cy += int(24 * scale)
    if title:
        draw.text((tx, cy), title, font=t_font, fill=(255, 255, 255, int(255 * alpha_k)))
        cy += int(32 * scale)

    span = max(0.4, e_t - s_t)
    for idx, line in enumerate(bullets):
        checked = checklist_mode and ((t - s_t) >= span * (idx / max(1, len(bullets))))
        prefix = "✓ " if checked else ("○ " if checklist_mode else "• ")
        col = (accent[0], accent[1], accent[2], int(255 * alpha_k)) if checked else (238, 240, 246, int(240 * alpha_k))
        draw.text((tx, cy), f"{prefix}{line}", font=item_font, fill=col)
        cy += int(28 * scale)


def draw_subtitle_bar(
    draw: ImageDraw.ImageDraw,
    text: str,
    w: int,
    h: int,
    preset: dict[str, Any],
    scale: float,
    bottom_margin_ratio: float = 0.075,
) -> None:
    """绘制底部居中双行硬字幕，支持黑底圆角条或高对比描边模式。"""
    if not text or not text.strip():
        return
    font = get_font(int(30 * scale))
    lines = wrap_two_lines(draw, text, font, max_width=int(w * 0.82))
    if not lines:
        return
    line_sizes = [measure_text(draw, ln, font) for ln in lines]
    line_h = max(sz[1] for sz in line_sizes) + int(10 * scale)
    block_h = line_h * len(lines)
    max_lw = max(sz[0] for sz in line_sizes)
    base_y = h - int(h * bottom_margin_ratio) - block_h

    sub_bg = preset.get("subtitle_bg_rgba")
    if sub_bg:
        pad_x, pad_y = int(24 * scale), int(10 * scale)
        bx0 = (w - max_lw) // 2 - pad_x
        by0 = base_y - pad_y
        draw.rounded_rectangle(
            (bx0, by0, bx0 + max_lw + pad_x * 2, by0 + block_h + pad_y * 2),
            radius=int(12 * scale),
            fill=sub_bg,
        )

    for idx, (ln, (lw, _)) in enumerate(zip(lines, line_sizes)):
        lx = (w - lw) // 2
        ly = base_y + idx * line_h
        draw_outlined_text(
            draw,
            (lx, ly),
            ln,
            font,
            fill=(255, 255, 255, 255),
            stroke_fill=(10, 12, 16, 235),
            stroke_width=max(2, int(3 * scale)) if not sub_bg else max(1, int(1.5 * scale)),
        )
