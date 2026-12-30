"""Pillow 动效排版绘图基础组件：中文字体缓存、均衡双行断行、描边字、胶囊进度条与颜色工具。"""

from __future__ import annotations

import math
import os
from functools import lru_cache
from pathlib import Path
from typing import Any

from PIL import ImageDraw, ImageFont

from src.media_env import resolve_cjk_font


@lru_cache(maxsize=4)
def resolve_best_cjk_font() -> str | None:
    """优先解析随包 NotoSansSC.ttf，再回退系统 Noto CJK / macOS 中文字体。"""
    env_font = os.getenv("OPC_CJK_FONT", "").strip()
    if env_font and os.path.isfile(env_font):
        return env_font
    bundled = Path(__file__).resolve().parent.parent.parent / "assets" / "motion-packs" / "assets" / "fonts" / "NotoSansSC.ttf"
    if bundled.is_file():
        return str(bundled)
    return resolve_cjk_font()


@lru_cache(maxsize=96)
def get_font(size: int, bold: bool = False) -> ImageFont.FreeTypeFont | ImageFont.ImageFont:
    """按字号与字重缓存加载中文字体（自动激活可变字体字重），缺字体时安全回退默认字体。"""
    font_path = resolve_best_cjk_font()
    if font_path:
        try:
            font = ImageFont.truetype(font_path, max(10, int(size)))
            try:
                font.set_variation_by_name("Bold" if bold else "Regular")
            except Exception:
                try:
                    font.set_variation_by_axes([700 if bold else 400])
                except Exception:
                    pass
            return font
        except Exception:
            pass
    return ImageFont.load_default()


def parse_rgba(value: Any, fallback: tuple[int, int, int, int]) -> tuple[int, int, int, int]:
    """将十六进制色值或 RGBA 序列解析为标准 4 元组。"""
    if isinstance(value, (list, tuple)) and len(value) >= 3:
        r, g, b = int(value[0]), int(value[1]), int(value[2])
        a = int(value[3]) if len(value) >= 4 else fallback[3]
        return (max(0, min(255, r)), max(0, min(255, g)), max(0, min(255, b)), max(0, min(255, a)))
    if isinstance(value, str):
        raw = value.strip().lstrip("#")
        if len(raw) == 6:
            return (int(raw[0:2], 16), int(raw[2:4], 16), int(raw[4:6], 16), fallback[3])
        if len(raw) == 8:
            return (int(raw[0:2], 16), int(raw[2:4], 16), int(raw[4:6], 16), int(raw[6:8], 16))
    return fallback


def measure_text(
    draw: ImageDraw.ImageDraw, text: str, font: ImageFont.FreeTypeFont | ImageFont.ImageFont
) -> tuple[int, int]:
    """返回文本渲染宽高。"""
    if not text:
        return (0, 0)
    bbox = draw.textbbox((0, 0), text, font=font)
    return (max(0, int(bbox[2] - bbox[0])), max(0, int(bbox[3] - bbox[1])))


def _char_units(ch: str) -> float:
    if ch.isspace():
        return 0.32
    if ord(ch) <= 0x024F:
        return 0.85 if ch in "MW@%" else 0.56
    return 1.0


def text_visual_units(text: str) -> float:
    """估算中英混排字符串的视觉宽度单位（中文=1.0，英文/数字≈0.56）。"""
    return sum(_char_units(c) for c in text)


def can_break_at(chars: list[str], idx: int) -> bool:
    """判断索引 idx 处是否允许安全断行（保护英文单词、数字小数与末尾标点）。"""
    if idx <= 0 or idx >= len(chars):
        return False
    prev_c, next_c = chars[idx - 1], chars[idx]
    if prev_c.isascii() and prev_c.isalnum() and next_c.isascii() and next_c.isalnum():
        return False
    if prev_c in "$￥¥€£" and next_c.isdigit():
        return False
    if prev_c.isdigit() and next_c in ".:,/" and idx + 1 < len(chars) and chars[idx + 1].isdigit():
        return False
    if next_c in "，。！？、；：,.!?;:）】》」" or prev_c in "（【《「":
        return False
    return True


def balance_two_lines_units(text: str, max_line_units: float = 14.0) -> list[str]:
    """基于视觉宽度均衡切分中英混排文本为 1~2 行，避免孤立尾字与英文单词截断。"""
    clean = " ".join(str(text or "").strip().split())
    if not clean:
        return []
    if text_visual_units(clean) <= max_line_units:
        return [clean]
    chars = list(clean)
    best_idx = -1
    best_score = 1e9
    for i in range(1, len(chars)):
        if not can_break_at(chars, i):
            continue
        left = "".join(chars[:i]).strip()
        right = "".join(chars[i:]).strip()
        if not left or not right:
            continue
        u_l, u_r = text_visual_units(left), text_visual_units(right)
        punct_bonus = -1.2 if chars[i - 1] in "，。！？、：； " else 0.0
        overflow = max(0.0, u_l - max_line_units, u_r - max_line_units) * 10.0
        score = overflow + abs(u_l - u_r) + punct_bonus
        if score < best_score:
            best_score = score
            best_idx = i
    if best_idx < 0:
        mid = len(chars) // 2
        return ["".join(chars[:mid]).strip(), "".join(chars[mid:]).strip()]
    return ["".join(chars[:best_idx]).strip(), "".join(chars[best_idx:]).strip()]


def wrap_two_lines(
    draw: ImageDraw.ImageDraw, text: str, font: ImageFont.FreeTypeFont | ImageFont.ImageFont, max_width: int
) -> list[str]:
    """按实际像素宽度将字幕智能均衡折分为最多两行。"""
    clean = " ".join(str(text or "").strip().split())
    if not clean:
        return []
    w, _ = measure_text(draw, clean, font)
    if w <= max_width:
        return [clean]
    chars = list(clean)
    best_idx = -1
    best_score = 1e9
    for i in range(1, len(chars)):
        if not can_break_at(chars, i):
            continue
        l_str = "".join(chars[:i]).strip()
        r_str = "".join(chars[i:]).strip()
        if not l_str or not r_str:
            continue
        wl, _ = measure_text(draw, l_str, font)
        wr, _ = measure_text(draw, r_str, font)
        overflow = max(0, wl - max_width, wr - max_width) * 12
        punct_bonus = -max_width * 0.08 if chars[i - 1] in "，。！？、：； " else 0.0
        score = overflow + abs(wl - wr) + punct_bonus
        if score < best_score:
            best_score = score
            best_idx = i
    if best_idx < 0:
        best_idx = len(chars) // 2
    return [ln for ln in ("".join(chars[:best_idx]).strip(), "".join(chars[best_idx:]).strip()) if ln]


def draw_outlined_text(
    draw: ImageDraw.ImageDraw,
    pos: tuple[int, int],
    text: str,
    font: ImageFont.FreeTypeFont | ImageFont.ImageFont,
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
    font = get_font(int(18 * scale), bold=True)
    pad_x, gap, outer_pad = int(14 * scale), int(6 * scale), int(6 * scale)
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
            draw.rounded_rectangle(
                (cx, cy, cx + w_item, cy + pill_h),
                radius=pill_h // 2,
                fill=(accent[0], accent[1], accent[2], 70),
            )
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

    for i in range(0, steps, 2):
        a0 = (i / steps) * 2 * math.pi + phase * 0.2
        a1 = ((i + 1) / steps) * 2 * math.pi + phase * 0.2
        p0 = (rx * math.cos(a0), ry * math.sin(a0))
        p1 = (rx * math.cos(a1), ry * math.sin(a1))
        x0 = cx + p0[0] * cos_t - p0[1] * sin_t
        y0 = cy + p0[0] * sin_t + p0[1] * cos_t
        x1 = cx + p1[0] * cos_t - p1[1] * sin_t
        y1 = cy + p1[0] * sin_t + p1[1] * cos_t
        alpha = int(orbit_color[3] * (0.95 if math.sin(a0) > 0 else 0.42))
        col = (orbit_color[0], orbit_color[1], orbit_color[2], alpha)
        draw.line((x0, y0, x1, y1), fill=col, width=max(1, int(2 * scale)))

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
