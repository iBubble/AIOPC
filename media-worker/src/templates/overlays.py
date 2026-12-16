"""六大模板逐帧透明 RGBA 动效叠层合成器。"""

from __future__ import annotations

from typing import Any

from PIL import Image, ImageDraw

from src.templates.cards_subtitles import (
    draw_floating_card,
    draw_hero_title,
    draw_subtitle_bar,
    draw_topic_header,
)
from src.templates.draw_utils import draw_orbit_ring, draw_outlined_text, draw_stage_pills, get_font, measure_text
from src.templates.presets import TEMPLATE_PRESETS


def _find_active_subtitle(subtitles: list[dict[str, Any]], t: float) -> str:
    """按当前播放时间 t 查找命中的字幕文本。"""
    for cue in subtitles:
        if float(cue.get("start_sec", 0.0)) <= t <= float(cue.get("end_sec", 0.0)):
            return str(cue.get("text", ""))
    return ""


def _build_default_cards(template_id: str, duration_sec: float, config: dict[str, Any]) -> list[dict[str, Any]]:
    """当调用方未显式提供浮卡时，按模板语义生成默认演示浮卡配置。"""
    cards = config.get("cards")
    if cards is not None:
        return list(cards)
    if template_id in {"minimal_subtitle", "cinema_margin"}:
        return []
    mid = round(duration_sec * 0.5, 2)
    if template_id == "talking_notes":
        return [
            {"side": "left", "badge": "口播笔记 01", "title": "核心切入", "bullets": ["单刀直入抛出痛点", "节奏紧凑不拖泥带水"], "start_sec": 0.2, "end_sec": max(0.8, mid)},
            {"side": "right", "badge": "口播笔记 02", "title": "落地方法", "bullets": ["结构化要点分步拆解", "清晰结论强化记忆"], "start_sec": mid, "end_sec": duration_sec},
        ]
    if template_id == "beauty_fast":
        return [
            {"side": "right", "badge": "实测清单", "title": "快节奏三步", "bullets": ["轻薄打底不卡粉", "重点提亮立体感", "定妆喷雾持妆一整天"], "start_sec": 0.3, "end_sec": duration_sec},
        ]
    if template_id == "knowledge_blue_card":
        return [
            {"side": "left", "badge": "KEY POINT 01", "title": "核心机制", "bullets": ["底层逻辑可视化拆解", "关键参数一目了然"], "start_sec": 0.2, "end_sec": duration_sec},
        ]
    return [
        {"side": "left", "badge": "01 核心亮点", "title": "玻璃星轨包装", "bullets": ["景深开场压头大字", "3D 透视虚线星轨流转"], "start_sec": 0.4, "end_sec": max(1.0, mid)},
        {"side": "right", "badge": "02 成片交付", "title": "多端直出", "bullets": ["居中双行高对比字幕", "支持剪映与 OTIO 精修"], "start_sec": mid, "end_sec": duration_sec},
    ]


def render_overlay_frame(
    template_id: str,
    width: int,
    height: int,
    t: float,
    duration_sec: float,
    config: dict[str, Any],
    foreground_mask: Image.Image | None = None,
) -> Image.Image:
    """渲染指定时间点 t 的透明 RGBA 动效叠层图像。"""
    preset = TEMPLATE_PRESETS[template_id]
    scale = min(width, height) / 720.0
    canvas = Image.new("RGBA", (width, height), (0, 0, 0, 0))
    draw = ImageDraw.Draw(canvas)
    accent = preset["accent_rgba"]

    # 1. 电影留白上下黑边与片名眉标
    if template_id == "cinema_margin":
        bar_h = int(height * 0.115)
        draw.rectangle((0, 0, width, bar_h), fill=(0, 0, 0, 255))
        draw.rectangle((0, height - bar_h, width, height), fill=(0, 0, 0, 255))
        top_title = str(config.get("topic") or config.get("hero_title") or "CINEMA EDITION")
        tf = get_font(int(18 * scale))
        tw, th = measure_text(draw, top_title, tf)
        draw.text(((width - tw) // 2, (bar_h - th) // 2), top_title, font=tf, fill=accent)

    # 2. 开场压头大字（支持 RMBG 前景人物遮罩压字）
    hero_title = str(config.get("hero_title") or ("口播 | 数字人" if template_id == "glass_star_orbit" else ""))
    hero_eyebrow = str(config.get("hero_eyebrow") or ("画面示例" if template_id == "glass_star_orbit" else ""))
    hero_dur = float(config.get("hero_duration_sec", 2.2))
    if template_id in {"glass_star_orbit", "beauty_fast"} and hero_title:
        draw_hero_title(canvas, hero_title, hero_eyebrow, t, hero_dur, accent, foreground_mask, scale)

    # 3. 左上角 4 阶段胶囊进度条（glass_star_orbit）或主题双行标
    if template_id == "glass_star_orbit":
        stages = list(config.get("stages") or preset["default_stages"])
        active_idx = min(len(stages) - 1, int((t / max(0.1, duration_sec)) * len(stages)))
        draw_stage_pills(draw, stages, active_idx, (int(28 * scale), int(24 * scale)), scale, accent)
    elif template_id in {"talking_notes", "knowledge_blue_card", "beauty_fast"}:
        eyebrow = str(config.get("eyebrow") or preset.get("default_eyebrow", ""))
        topic = str(config.get("topic") or preset.get("default_topic", ""))
        draw_topic_header(draw, eyebrow, topic, accent, scale)
    elif template_id == "minimal_subtitle":
        topic = str(config.get("topic") or "")
        if topic:
            draw_outlined_text(draw, (int(28 * scale), int(22 * scale)), topic, get_font(int(20 * scale)), fill=accent, stroke_width=1)

    # 4. 3D 透视椭圆虚线星轨（glass_star_orbit 与 talking_notes）
    orbit_color = preset.get("orbit_rgba")
    if orbit_color and config.get("enable_orbit", True):
        tags = list(config.get("orbit_tags") or preset.get("default_orbit_tags") or ["星轨笔记", "自动包装", "高效成片"])
        draw_orbit_ring(draw, width, height, t, orbit_color, accent, tags, scale)

    # 5. 左右半透磨砂要点浮卡（含美妆勾选清单）
    cards = _build_default_cards(template_id, duration_sec, config)
    for card in cards:
        draw_floating_card(draw, card, t, width, height, preset, scale, checklist_mode=(template_id == "beauty_fast"))

    # 6. 底部居中硬字幕
    sub_text = _find_active_subtitle(list(config.get("subtitles") or []), t)
    if sub_text:
        margin_ratio = 0.025 if template_id == "cinema_margin" else 0.07
        draw_subtitle_bar(draw, sub_text, width, height, preset, scale, bottom_margin_ratio=margin_ratio)

    return canvas
