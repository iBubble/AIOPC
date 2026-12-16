"""Pillow 动效排版绘图基础组件：中文字体缓存、描边字、毛玻璃浮卡、胶囊进度条与 3D 星轨。"""

from __future__ import annotations

import math
from functools import lru_cache
from typing import Any

from PIL import ImageDraw, ImageFont

from src.media_env import resolve_cjk_font


@lru_cache(maxsize=64)
def get_font(size: int) -> ImageFont.FreeTypeFont | ImageFont.ImageFont:
    """按字号缓存加载中文字体，缺字体时安全回退默认位图字体。"""
    font_path = resolve_cjk_font()
    if font_path:
        try:
            return ImageFont.truetype(font_path, max(10, int(size)))
        except Exception:
            pass
    return ImageFont.load_default()


def measure_text(draw: ImageDraw.ImageDraw, text: str, font: ImageFont.ImageFont) -> tuple[int, int]:
    """返回文本渲染宽高。"""
    if not text:
        return (0, 0)
    bbox = draw.textbbox((0, 0), text, font=font)
    return (max(0, bbox[2] - bbox[0]), max(0, bbox[3] - bbox[1]))


def wrap_two_lines(
    draw: ImageDraw.ImageDraw, text: str, font: ImageFont.ImageFont, max_width: int
) -> list[str]:
    """将中文/混合字幕智能折分为最多两行，保持居中视觉均衡。"""
    clean = " ".join(text.strip().split())
    if not clean:
        return []
    w, _ = measure_text(draw, clean, font)
    if w <= max_width:
        return [clean]
    # 尽量在中间标点或中点处折行，避免第二行只剩一两个字
    mid = len(clean) // 2
    best_split = mid
    for offset in range(0, min(8, mid)):
        for pos in (mid - offset, mid + offset):
            if 1 < pos < len(clean) - 1 and clean[pos] in " ，。！？、：；|/- ":
                best_split = pos + 1
                break
        else:
            continue
        break
    line1 = clean[:best_split].strip()
    line2 = clean[best_split:].strip()
    return [l for l in (line1, line2) if l]


def draw_outlined_text(
    draw: ImageDraw.ImageDraw,
    pos: tuple[int, int],
    text: str,
    font: ImageFont.ImageFont,
    fill: tuple[int, int, int, int] = (255, 255, 255, 255),
    stroke_fill: tuple[int, int, int, int] = (12, 14, 18, 235),
    stroke_width: int = 3,
) -> None:
    """绘制清晰描边文本，确保复杂视频背景高可读性。"""
    draw.text(
        pos,
        text,
        font=font,
        fill=fill,
        stroke_width=max(0, stroke_width),
        stroke_fill=stroke_fill,
    )


def draw_stage_pills(
    draw: ImageDraw.ImageDraw,
    stages: list[str],
    active_idx: int,
    origin: tuple[int, int],
    scale: float,
    accent: tuple[int, int, int, int],
) -> None:
    """绘制玻璃星轨左上角 4 阶段半透胶囊进度条，当前阶段纯白底黑字高亮。"""
    if not stages:
        return
    font = get_font(int(18 * scale))
    pad_x, pad_y, gap = int(14 * scale), int(7 * scale), int(6 * scale)
    outer_pad = int(6 * scale)
    widths = [measure_text(draw, s, font)[0] + pad_x * 2 for s in stages]
    pill_h = int(32 * scale)
    total_w = sum(widths) + gap * (len(stages) - 1) + outer_pad * 2
    total_h = pill_h + outer_pad * 2
    x0, y0 = origin

    draw.rounded_rectangle(
        (x0, y0, x0 + total_w, y0 + total_h),
        radius=total_h // 2,
        fill=(18, 16, 22, 195),
        outline=(255, 240, 236, 110),
        width=max(1, int(1.5 * scale)),
    )
    cx = x0 + outer_pad
    cy = y0 + outer_pad
    for idx, label in enumerate(stages):
        w_item = widths[idx]
        if idx == active_idx:
            draw.rounded_rectangle((cx, cy, cx + w_item, cy + pill_h), radius=pill_h // 2, fill=(255, 255, 255, 248))
            text_color = (18, 18, 22, 255)
        elif idx < active_idx:
            draw.rounded_rectangle((cx, cy, cx + w_item, cy + pill_h), radius=pill_h // 2, fill=(accent[0], accent[1], accent[2], 70))
            text_color = (245, 245, 248, 235)
        else:
            text_color = (205, 208, 216, 210)
        tw, th = measure_text(draw, label, font)
        draw.text((cx + (w_item - tw) // 2, cy + (pill_h - th) // 2 - int(2 * scale)), label, font=font, fill=text_color)
        cx += w_item + gap


def draw_orbit_ring(
    draw: ImageDraw.ImageDraw,
    w: int,
    h: int,
    t: float,
    orbit_color: tuple[int, int, int, int],
    accent: tuple[int, int, int, int],
    tags: list[str],
    scale: float,
) -> None:
    """绘制围绕人物腰胸部的 3D 透视倾斜椭圆虚线星轨与流转悬浮微标签。"""
    cx, cy = w * 0.5, h * 0.62
    rx, ry = w * 0.41, h * 0.13
    tilt = math.radians(-7.5)
    cos_t, sin_t = math.cos(tilt), math.sin(tilt)
    steps = 120
    phase = t * 0.55

    # 绘制虚线椭圆轨迹（仅绘制下弧与两侧，避免硬压人物面部）
    for i in range(0, steps, 2):
        a0 = (i / steps) * 2 * math.pi + phase * 0.2
        a1 = ((i + 1) / steps) * 2 * math.pi + phase * 0.2
        p0 = (rx * math.cos(a0), ry * math.sin(a0))
        p1 = (rx * math.cos(a1), ry * math.sin(a1))
        x0 = cx + p0[0] * cos_t - p0[1] * sin_t
        y0 = cy + p0[0] * sin_t + p0[1] * cos_t
        x1 = cx + p1[0] * cos_t - p1[1] * sin_t
        y1 = cy + p1[0] * sin_t + p1[1] * cos_t
        # 后半弧略透明增强 3D 景深透视感
        alpha = int(orbit_color[3] * (0.95 if math.sin(a0) > 0 else 0.42))
        col = (orbit_color[0], orbit_color[1], orbit_color[2], alpha)
        draw.line((x0, y0, x1, y1), fill=col, width=max(1, int(2 * scale)))

    # 轨道上悬浮流转的微毛玻璃指标胶囊
    tag_font = get_font(int(16 * scale))
    for idx, tag in enumerate(tags[:4]):
        ang = phase + idx * (2 * math.pi / max(1, len(tags[:4])))
        px = cx + (rx * math.cos(ang)) * cos_t - (ry * math.sin(ang)) * sin_t
        py = cy + (rx * math.cos(ang)) * sin_t + (ry * math.sin(ang)) * cos_t
        depth_alpha = 225 if math.sin(ang) >= -0.15 else 135
        tw, th = measure_text(draw, tag, tag_font)
        bw, bh = tw + int(22 * scale), th + int(12 * scale)
        bx, by = int(px - bw / 2), int(py - bh / 2)
        draw.rounded_rectangle(
            (bx, by, bx + bw, by + bh),
            radius=bh // 2,
            fill=(24, 20, 26, min(200, depth_alpha)),
            outline=(accent[0], accent[1], accent[2], min(220, depth_alpha)),
            width=max(1, int(1.5 * scale)),
        )
        draw.text((bx + int(11 * scale), by + int(5 * scale)), tag, font=tag_font, fill=(255, 255, 255, depth_alpha))
