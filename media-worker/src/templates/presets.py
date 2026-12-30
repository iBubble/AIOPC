"""口播与短视频动效模板预设清单（保留 6 套兼容基线 + 完整 19 套 Wave B 原版体系，消除 6 套坍缩）。"""

from __future__ import annotations

from typing import Any

from src.config import MediaWorkerError
from src.templates.presets_catalog import WAVEB_TEMPLATES

LEGACY_TEMPLATES: dict[str, dict[str, Any]] = {
    "glass_star_orbit": {
        "id": "glass_star_orbit",
        "name": "玻璃星轨口播",
        "category": "旗舰动效口播",
        "description": "开场压头大字（支持 RMBG+光流遮罩）+ 左上角 4 阶段胶囊进度条 + 3D 肩部遮罩绕人星轨 + SDF 折射毛玻璃浮卡 + 居中双行硬字幕",
        "renderer": "glass_orbit",
        "pack": "glass-orbit-presenter",
        "scene": 0,
        "aspect_ratio": "16:9",
        "accent_rgba": (244, 114, 150, 255),
        "card_bg_rgba": (24, 20, 24, 192),
        "card_border_rgba": (255, 242, 238, 120),
        "subtitle_bg_rgba": None,
        "orbit_rgba": (255, 224, 214, 168),
        "default_stages": ["01素材", "02包装", "03成片", "04场景"],
        "default_orbit_tags": ["入场 0.4s", "星轨景深", "玻璃浮卡", "双行字幕"],
        "supports_rmbg": True,
    },
    "talking_notes": {
        "id": "talking_notes",
        "name": "口播笔记",
        "category": "横屏卡片包装",
        "description": "左上角主题双行标 + 左右编号磨砂浮卡 + 底部环绕星轨 + 黑底圆角条字幕",
        "renderer": "pillow_overlay",
        "pack": "talking_notes",
        "scene": 0,
        "aspect_ratio": "16:9",
        "accent_rgba": (244, 114, 150, 255),
        "card_bg_rgba": (20, 22, 28, 200),
        "card_border_rgba": (255, 255, 255, 110),
        "subtitle_bg_rgba": (10, 12, 16, 212),
        "orbit_rgba": (255, 214, 220, 145),
        "default_eyebrow": "本期口播",
        "default_topic": "数字人口播",
        "supports_rmbg": False,
    },
    "knowledge_blue_card": {
        "id": "knowledge_blue_card",
        "name": "知识蓝卡",
        "category": "知识科普包装",
        "description": "深蓝磨砂知识卡片 + 冰蓝强调条 + 顶部知识点进度提示 + 深蓝圆角条字幕",
        "renderer": "pillow_overlay",
        "pack": "knowledge_blue_card",
        "scene": 0,
        "aspect_ratio": "9:16",
        "accent_rgba": (56, 189, 248, 255),
        "card_bg_rgba": (15, 29, 58, 208),
        "card_border_rgba": (125, 211, 252, 140),
        "subtitle_bg_rgba": (12, 24, 48, 215),
        "orbit_rgba": None,
        "default_eyebrow": "知识拆解",
        "default_topic": "核心原理要点",
        "supports_rmbg": False,
    },
    "beauty_fast": {
        "id": "beauty_fast",
        "name": "美妆快节奏",
        "category": "种草快节奏",
        "description": "高亮开场大字 + 右侧实时打勾清单浮卡 + 玫瑰粉高亮字幕",
        "renderer": "pillow_overlay",
        "pack": "beauty_fast",
        "scene": 0,
        "aspect_ratio": "16:9",
        "accent_rgba": (251, 113, 133, 255),
        "card_bg_rgba": (34, 18, 28, 194),
        "card_border_rgba": (253, 164, 175, 150),
        "subtitle_bg_rgba": (26, 12, 22, 185),
        "orbit_rgba": None,
        "default_eyebrow": "高光清单",
        "default_topic": "三步上妆技巧",
        "supports_rmbg": True,
    },
    "minimal_subtitle": {
        "id": "minimal_subtitle",
        "name": "极简字幕",
        "category": "基础包装",
        "description": "无干扰干净描边硬字幕 + 左上角克制微标",
        "renderer": "pillow_overlay",
        "pack": "minimal_subtitle",
        "scene": 0,
        "aspect_ratio": "9:16",
        "accent_rgba": (226, 232, 240, 255),
        "card_bg_rgba": None,
        "card_border_rgba": None,
        "subtitle_bg_rgba": None,
        "orbit_rgba": None,
        "supports_rmbg": False,
    },
    "cinema_margin": {
        "id": "cinema_margin",
        "name": "电影留白",
        "category": "电影质感",
        "description": "上下经典电影遮幅留白 + 底部留白区优雅字幕 + 顶部居中片名眉标",
        "renderer": "pillow_overlay",
        "pack": "cinema_margin",
        "scene": 0,
        "aspect_ratio": "16:9",
        "accent_rgba": (229, 214, 184, 255),
        "card_bg_rgba": (0, 0, 0, 255),
        "card_border_rgba": None,
        "subtitle_bg_rgba": None,
        "orbit_rgba": None,
        "supports_rmbg": False,
    },
}

TEMPLATE_PRESETS: dict[str, dict[str, Any]] = {**LEGACY_TEMPLATES, **WAVEB_TEMPLATES}

TEMPLATE_ALIASES: dict[str, str] = {
    "glass-star-orbit": "glass_star_orbit",
    "glass_orbit_presenter": "glass-orbit-presenter",
    "podcast_wave": "podcast-wave",
    "podcast_spectrum": "podcast-spectrum",
    "presenter_flow": "presenter-flow",
    "presenter_numbers": "presenter-numbers",
    "liquid_prism": "liquid-prism",
    "liquid_dock": "liquid-dock",
    "translate_zh": "translate-zh",
    "stage_performance": "stage-performance",
    "editorial_performance": "editorial-performance",
    "kinetic_performance": "kinetic-performance",
    "paper_balance": "paper-balance",
    "classic_performance": "classic-performance",
    "paper_ball_performance": "paper-ball-performance",
    "stage_breakdown": "stage-breakdown",
    "editorial_notebook": "editorial-notebook",
    "paper_calendar": "paper-calendar",
    "kinetic_focus": "kinetic-focus",
    "continuous_container": "continuous-container",
}


_RENDERER_ALIASES: dict[str, str] = {
    "glass-orbit": "glass_orbit",
    "glass_orbit": "glass_orbit",
    "adu-scene": "chromium_motion",
    "adu_scene": "chromium_motion",
    "chromium-motion": "chromium_motion",
    "chromium_motion": "chromium_motion",
    "liquid-glass": "liquid_glass",
    "liquid_glass": "liquid_glass",
    "infographic": "infographic",
    "translate-zh": "translate-zh",
    "translate_zh": "translate-zh",
    "pillow_overlay": "pillow_overlay",
}


def resolve_template_spec(
    template_id: str,
    renderer_override: str | None = None,
    pack_override: str | None = None,
    scene_override: int | None = None,
    base_preset: str | None = None,
) -> tuple[str, dict[str, Any]]:
    """解析模板 ID（支持规范 ID、Go 后端扩展别名与 base_preset 回退）并返回配置副本。"""
    raw = template_id.strip()
    canonical = raw if raw in TEMPLATE_PRESETS else TEMPLATE_ALIASES.get(raw.lower(), "")
    if not canonical and base_preset and base_preset.strip():
        bp_raw = base_preset.strip()
        canonical = bp_raw if bp_raw in TEMPLATE_PRESETS else TEMPLATE_ALIASES.get(bp_raw.lower(), "")
    if not canonical or canonical not in TEMPLATE_PRESETS:
        raise MediaWorkerError(
            f"未知动效模板: {template_id}，支持: {', '.join(TEMPLATE_PRESETS.keys())}",
            status_code=400,
            error_code="UNKNOWN_TEMPLATE",
        )
    spec = dict(TEMPLATE_PRESETS[canonical])
    if renderer_override and renderer_override.strip():
        r = renderer_override.strip().lower()
        if r not in {"source-scene", "auto"} and r in _RENDERER_ALIASES:
            spec["renderer"] = _RENDERER_ALIASES[r]
    if pack_override and pack_override.strip():
        spec["pack"] = pack_override.strip()
    if scene_override is not None:
        spec["scene"] = int(scene_override)
    return canonical, spec


def list_template_presets() -> list[dict[str, Any]]:
    """返回全部内置（6 兼容预设 + 19 原版 Wave B）动效模板清单元数据。"""
    items: list[dict[str, Any]] = []
    for p in TEMPLATE_PRESETS.values():
        items.append(
            {
                "id": p["id"],
                "name": p["name"],
                "category": p["category"],
                "description": p["description"],
                "supports_rmbg": bool(p.get("supports_rmbg", False)),
                "renderer": p.get("renderer", "pillow_overlay"),
                "pack": p.get("pack", p["id"]),
                "scene": int(p.get("scene", 0)),
                "aspect_ratio": p.get("aspect_ratio", "16:9"),
                "palette": p.get("palette") or {},
            }
        )
    return items
