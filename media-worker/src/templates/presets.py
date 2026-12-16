"""六大内置口播与短视频运营动效模板配置预设。"""

from __future__ import annotations

from typing import Any

TEMPLATE_PRESETS: dict[str, dict[str, Any]] = {
    "glass_star_orbit": {
        "id": "glass_star_orbit",
        "name": "玻璃星轨口播",
        "category": "旗舰动效口播",
        "description": "开场压头大字（支持 RMBG 前景遮罩）+ 左上角 4 阶段胶囊进度条 + 3D 透视椭圆虚线星轨 + 左右毛玻璃浮卡 + 居中双行硬字幕",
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
        "accent_rgba": (229, 214, 184, 255),
        "card_bg_rgba": (0, 0, 0, 255),
        "card_border_rgba": None,
        "subtitle_bg_rgba": None,
        "orbit_rgba": None,
        "supports_rmbg": False,
    },
}


def list_template_presets() -> list[dict[str, Any]]:
    """返回所有内置动效模板清单元数据。"""
    return [
        {
            "id": p["id"],
            "name": p["name"],
            "category": p["category"],
            "description": p["description"],
            "supports_rmbg": p["supports_rmbg"],
        }
        for p in TEMPLATE_PRESETS.values()
    ]
