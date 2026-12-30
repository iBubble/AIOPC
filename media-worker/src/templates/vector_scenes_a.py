"""11 套阿杜原生场景向量/OpenCV 高还原独立渲染核心基础模块与前 6 套场景实现。"""

from __future__ import annotations

import math
from dataclasses import dataclass
from typing import Any

import numpy as np
from PIL import Image, ImageDraw, ImageOps

from src.templates.cards_subtitles import ease_out_cubic
from src.templates.draw_utils import get_font, measure_text, parse_rgba


@dataclass
class SceneCtx:
    """单帧阿杜原生场景渲染上下文。"""

    w: int
    h: int
    t: float
    dur: float
    scale: float
    title: str
    eyebrow: str
    points: list[str]
    sub_txt: str
    cam_rgb: np.ndarray
    palette: dict[str, Any]


def draw_grid_bg(draw: ImageDraw.ImageDraw, w: int, h: int, bg: tuple[int, int, int, int], line: tuple[int, int, int, int], step: int) -> Image.Image:
    """绘制带有微妙几何网格线的建筑风舞台画布。"""
    canvas = Image.new("RGBA", (w, h), bg)
    d = ImageDraw.Draw(canvas)
    for gx in range(0, w, max(24, step)):
        d.line((gx, 0, gx, h), fill=line, width=1)
    for gy in range(0, h, max(24, step)):
        d.line((0, gy, w, gy), fill=line, width=1)
    return canvas


def place_cam_window(
    canvas: Image.Image,
    cam_rgb: np.ndarray,
    cx: int,
    cy: int,
    cw: int,
    ch: int,
    radius: int = 20,
    circle: bool = False,
    label: str = "// on air · 口播",
    zoom: float = 1.0,
) -> None:
    """将人物视频帧按指定坐标、圆角/圆形及缩放比例安全贴入舞台并附带标签栏。"""
    cw, ch = max(24, int(cw)), max(24, int(ch))
    src_img = Image.fromarray(cam_rgb, mode="RGB")
    if zoom > 1.02:
        sw, sh = src_img.size
        crop_w, crop_h = max(16, int(sw / zoom)), max(16, int(sh / zoom))
        x0 = (sw - crop_w) // 2
        y0 = max(0, int((sh - crop_h) * 0.25))
        src_img = src_img.crop((x0, y0, x0 + crop_w, y0 + crop_h))
    fitted = ImageOps.fit(src_img, (cw, ch), method=Image.Resampling.LANCZOS).convert("RGBA")
    mask = Image.new("L", (cw, ch), 0)
    md = ImageDraw.Draw(mask)
    if circle:
        md.ellipse((0, 0, cw - 1, ch - 1), fill=255)
    else:
        md.rounded_rectangle((0, 0, cw - 1, ch - 1), radius=max(4, radius), fill=255)
    fitted.putalpha(mask)
    x0, y0 = int(cx - cw // 2), int(cy - ch // 2)
    canvas.alpha_composite(fitted, (x0, y0))

    d = ImageDraw.Draw(canvas)
    if circle:
        d.ellipse((x0, y0, x0 + cw, y0 + ch), outline=(255, 255, 255, 245), width=max(2, cw // 45))
    elif label and cw > 150:
        f = get_font(max(10, int(cw * 0.042)))
        lw, lh = measure_text(d, label, f)
        bx, by = x0 + 12, y0 + 12
        d.rounded_rectangle((bx, by, bx + lw + 18, by + lh + 10), radius=12, fill=(10, 12, 16, 155))
        d.text((bx + 9, by + 4), label, font=f, fill=(255, 255, 255, 235))


def draw_scene_stage_performance(ctx: SceneCtx) -> Image.Image:
    """1. 纵深舞台：透视舞台地板 + 人物窗口从右向左让位 + 连线分项卡片。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    bg = parse_rgba(ctx.palette.get("bg"), (247, 247, 245, 255))
    acc = parse_rgba(ctx.palette.get("accent"), (36, 98, 234, 255))
    ink = parse_rgba(ctx.palette.get("ink"), (10, 10, 10, 255))
    canvas = draw_grid_bg(ImageDraw.Draw(Image.new("RGBA", (1, 1))), w, h, bg, (226, 228, 224, 255), int(120 * s))
    d = ImageDraw.Draw(canvas)
    # 底部透视舞台地板
    floor_y = int(h * 0.76)
    d.polygon([(int(w * 0.08), floor_y), (int(w * 0.92), floor_y), (w, h), (0, h)], fill=(234, 236, 233, 255), outline=(205, 208, 212, 255))
    # 人物横移：随归一化时间从右向左让位给方法分项卡片与连线
    u = ctx.t / max(0.35, min(ctx.dur, 3.0))
    slide_p = ease_out_cubic((u - 0.12) / 0.35)
    cam_x = int(w * (0.76 - 0.56 * slide_p))
    place_cam_window(canvas, ctx.cam_rgb, cam_x, int(h * 0.48), int(w * 0.25), int(h * 0.64), radius=int(20 * s))

    tx = int(w * (0.08 if slide_p < 0.35 else 0.36))
    d.text((tx, int(h * 0.08)), ctx.eyebrow or "// C01 · 纵深舞台", font=get_font(int(16 * s), bold=True), fill=acc)
    d.text((tx, int(h * 0.14)), ctx.title[:16], font=get_font(int(44 * s), bold=True), fill=ink)
    d.line((tx, int(h * 0.26), tx + int(w * 0.38), int(h * 0.26)), fill=acc, width=max(2, int(4 * s)))

    # 3 个连接子卡片
    if slide_p > 0.20:
        pts = (ctx.points or ["方法拆解", "场景连线", "一键复用"])[:3]
        bx0, by0 = int(w * 0.37), int(h * 0.50)
        bw, bgap = int(w * 0.175), int(w * 0.022)
        d.line((bx0 + bw // 2, by0 - int(45 * s), bx0 + (bw + bgap) * (len(pts) - 1) + bw // 2, by0 - int(45 * s)), fill=acc, width=max(2, int(3 * s)))
        for idx, pt in enumerate(pts):
            k = ease_out_cubic((u - (0.25 + idx * 0.08)) / 0.25)
            if k <= 0.05:
                continue
            x = bx0 + idx * (bw + bgap)
            y = by0 + int((1.0 - k) * 30 * s)
            d.line((x + bw // 2, by0 - int(45 * s), x + bw // 2, y), fill=acc, width=max(2, int(2 * s)))
            d.rounded_rectangle((x, y, x + bw, y + int(76 * s)), radius=int(12 * s), fill=(255, 255, 255, 248), outline=acc if idx == 0 else (218, 220, 224, 255), width=2)
            pf = get_font(int(20 * s), bold=True)
            pw, ph = measure_text(d, pt[:8], pf)
            d.text((x + (bw - pw) // 2, y + (int(76 * s) - ph) // 2), pt[:8], font=pf, fill=acc if idx == 0 else ink)
    return canvas


def draw_scene_editorial_performance(ctx: SceneCtx) -> Image.Image:
    """2. 杂志分屏：左栏杂志排版索引目录依次展开，右栏高对比竖框人物。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    bg = parse_rgba(ctx.palette.get("bg"), (247, 247, 245, 255))
    acc = parse_rgba(ctx.palette.get("accent"), (36, 98, 234, 255))
    ink = parse_rgba(ctx.palette.get("ink"), (10, 10, 10, 255))
    canvas = Image.new("RGBA", (w, h), bg)
    d = ImageDraw.Draw(canvas)
    split_x = int(w * 0.56)
    d.line((split_x, int(h * 0.07), split_x, int(h * 0.90)), fill=(216, 218, 222, 255), width=2)
    place_cam_window(canvas, ctx.cam_rgb, int(w * 0.78), int(h * 0.48), int(w * 0.36), int(h * 0.78), radius=int(16 * s))

    lx = int(w * 0.06)
    d.text((lx, int(h * 0.09)), f"EDITORIAL  ·  {ctx.eyebrow or '本期专题'}", font=get_font(int(16 * s), bold=True), fill=acc)
    d.text((lx, int(h * 0.15)), ctx.title[:14], font=get_font(int(48 * s), bold=True), fill=ink)
    pts = (ctx.points or ["开场钩子提炼", "核心观点结构化", "要点复盘收束"])[:4]
    active_i = min(len(pts) - 1, int((ctx.t / max(0.1, ctx.dur)) * len(pts)))
    for i, pt in enumerate(pts):
        ry = int(h * (0.36 + i * 0.12))
        prog = ease_out_cubic((ctx.t - i * 0.35) / 0.4)
        if prog <= 0.02:
            continue
        row_bg = acc if i == active_i else (255, 255, 255, 255)
        txt_col = (255, 255, 255, 255) if i == active_i else ink
        d.rounded_rectangle((lx, ry, split_x - int(36 * s), ry + int(58 * s)), radius=int(10 * s), fill=row_bg, outline=(224, 226, 230, 255))
        d.text((lx + int(18 * s), ry + int(16 * s)), f"0{i + 1}   {pt[:14]}", font=get_font(int(21 * s), bold=True), fill=txt_col)
    return canvas


def draw_scene_kinetic_performance(ctx: SceneCtx) -> Image.Image:
    """3. 节拍字效舞台：暗夜蓝黑网格舞台，节拍大字逐词弹入，人物缩为圆形视窗。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    bg = parse_rgba(ctx.palette.get("bg"), (15, 18, 25, 255))
    acc = parse_rgba(ctx.palette.get("accent"), (91, 140, 255, 255))
    canvas = draw_grid_bg(ImageDraw.Draw(Image.new("RGBA", (1, 1))), w, h, bg, (28, 34, 48, 255), int(110 * s))
    d = ImageDraw.Draw(canvas)
    # 圆形人物视窗（随节拍轻微呼吸缩放）
    pulse = 1.0 + 0.03 * math.sin(ctx.t * 4.2)
    diam = int(min(w, h) * 0.38 * pulse)
    place_cam_window(canvas, ctx.cam_rgb, int(w * 0.78), int(h * 0.42), diam, diam, circle=True, label="")

    lx = int(w * 0.07)
    d.rounded_rectangle((lx, int(h * 0.12), lx + int(170 * s), int(h * 0.12 + 32 * s)), radius=int(16 * s), fill=acc)
    d.text((lx + int(18 * s), int(h * 0.12 + 6 * s)), "KINETIC BEAT", font=get_font(int(15 * s), bold=True), fill=(255, 255, 255, 255))

    words = [ctx.title[:8], *(ctx.points or ["听原声", "抓节拍", "出成片"])[:3]]
    for idx, word in enumerate(words):
        prog = ease_out_cubic((ctx.t - idx * 0.35) / 0.32)
        if prog <= 0.02:
            continue
        wy = int(h * (0.24 + idx * 0.135))
        slide_x = int((1.0 - prog) * -45 * s)
        col = acc if idx == 1 else (247, 247, 245, 255)
        d.text((lx + slide_x, wy), word[:12], font=get_font(int((48 if idx == 0 else 36) * s), bold=True), fill=col)
    return canvas


def draw_scene_paper_balance(ctx: SceneCtx) -> Image.Image:
    """4. 纸面天平：米白纸面 + 动态倾斜天平杆对照两个核心概念 + 3D 右侧人物卡。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    bg = parse_rgba(ctx.palette.get("bg"), (244, 242, 236, 255))
    acc = parse_rgba(ctx.palette.get("accent"), (47, 211, 180, 255))
    danger = parse_rgba(ctx.palette.get("danger"), (217, 87, 60, 255))
    ink = (22, 24, 26, 255)
    canvas = Image.new("RGBA", (w, h), bg)
    d = ImageDraw.Draw(canvas)
    place_cam_window(canvas, ctx.cam_rgb, int(w * 0.77), int(h * 0.48), int(w * 0.28), int(h * 0.72), radius=int(18 * s))

    lx = int(w * 0.07)
    d.text((lx, int(h * 0.10)), "Q · 对比观察", font=get_font(int(17 * s)), fill=(130, 132, 136, 255))
    d.text((lx, int(h * 0.16)), ctx.title[:14], font=get_font(int(44 * s), bold=True), fill=ink)

    # 动态天平支柱与摆动横梁
    bx, by = int(w * 0.30), int(h * 0.56)
    d.line((bx, by, bx, by + int(155 * s)), fill=ink, width=max(3, int(6 * s)))
    d.line((bx - int(72 * s), by + int(155 * s), bx + int(72 * s), by + int(155 * s)), fill=ink, width=max(4, int(8 * s)))
    angle = math.radians(-10.0 * math.cos(ctx.t * 1.4) + 3.0)
    half_len = int(w * 0.17)
    p1 = (bx - math.cos(angle) * half_len, by - math.sin(angle) * half_len)
    p2 = (bx + math.cos(angle) * half_len, by + math.sin(angle) * half_len)
    d.line((p1[0], p1[1], p2[0], p2[1]), fill=ink, width=max(3, int(7 * s)))

    left_lbl = (ctx.points[0] if len(ctx.points) > 0 else "传统方式")[:6]
    right_lbl = (ctx.points[1] if len(ctx.points) > 1 else "自动化")[:6]
    for (px, py), lbl, col in ((p1, left_lbl, danger), (p2, right_lbl, acc)):
        d.line((px, py, px, py + int(42 * s)), fill=ink, width=2)
        pw, ph = int(116 * s), int(46 * s)
        d.rounded_rectangle((px - pw // 2, py + int(42 * s), px + pw // 2, py + int(42 * s) + ph), radius=int(10 * s), fill=(255, 255, 255, 245), outline=col, width=3)
        lf = get_font(int(20 * s), bold=True)
        tw, th = measure_text(d, lbl, lf)
        d.text((px - tw // 2, py + int(42 * s) + (ph - th) // 2), lbl, font=lf, fill=col)
    return canvas


def draw_scene_classic_performance(ctx: SceneCtx) -> Image.Image:
    """5. 原片节奏：强视觉冲击大字开场缩放 + 蓝线进度 + 逐层叠放要点白卡。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    bg = (247, 247, 245, 255)
    acc = parse_rgba(ctx.palette.get("accent"), (36, 98, 234, 255))
    ink = (10, 10, 10, 255)
    canvas = draw_grid_bg(ImageDraw.Draw(Image.new("RGBA", (1, 1))), w, h, bg, (230, 232, 228, 255), int(130 * s))
    d = ImageDraw.Draw(canvas)
    place_cam_window(canvas, ctx.cam_rgb, int(w * 0.23), int(h * 0.48), int(w * 0.30), int(h * 0.74), radius=int(20 * s))

    rx = int(w * 0.43)
    slam = 1.0 + 0.14 * (1.0 - ease_out_cubic(ctx.t / 0.45))
    d.text((rx, int(h * 0.11)), ctx.eyebrow or "原片节奏 · CLASSIC", font=get_font(int(17 * s), bold=True), fill=acc)
    d.text((rx, int(h * 0.17)), ctx.title[:14], font=get_font(int(50 * s * slam), bold=True), fill=ink)
    bar_p = ease_out_cubic(ctx.t / 0.9)
    d.rectangle((rx, int(h * 0.31), rx + int(w * 0.44 * bar_p), int(h * 0.31 + 5 * s)), fill=acc)

    pts = (ctx.points or ["开场抛出核心问题", "展开原声论据细节", "收束形成结论卡片"])[:3]
    for i, pt in enumerate(pts):
        k = ease_out_cubic((ctx.t - 0.5 - i * 0.35) / 0.4)
        if k <= 0.02:
            continue
        cy = int(h * (0.37 + i * 0.155)) + int((1.0 - k) * 28 * s)
        d.rounded_rectangle((rx, cy, int(w * 0.93), cy + int(76 * s)), radius=int(14 * s), fill=(255, 255, 255, 250), outline=(218, 222, 228, 255), width=2)
        d.rounded_rectangle((rx + int(16 * s), cy + int(18 * s), rx + int(52 * s), cy + int(54 * s)), radius=int(18 * s), fill=acc)
        d.text((rx + int(27 * s), cy + int(23 * s)), str(i + 1), font=get_font(int(19 * s), bold=True), fill=(255, 255, 255, 255))
        d.text((rx + int(70 * s), cy + int(23 * s)), pt[:18], font=get_font(int(24 * s), bold=True), fill=ink)
    return canvas


def draw_scene_paper_ball(ctx: SceneCtx) -> Image.Image:
    """6. 纸面聚合：深森墨绿舞台 + 发光弹跳小球轨迹 + 辐射网络收拢素材卡片。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    bg = parse_rgba(ctx.palette.get("bg"), (27, 34, 32, 255))
    acc = parse_rgba(ctx.palette.get("accent"), (53, 208, 176, 255))
    canvas = Image.new("RGBA", (w, h), bg)
    d = ImageDraw.Draw(canvas)
    center = (int(w * 0.35), int(h * 0.48))
    place_cam_window(canvas, ctx.cam_rgb, int(w * 0.78), int(h * 0.48), int(w * 0.28), int(h * 0.70), radius=int(22 * s))

    # 辐射网络节点收拢到核心光球
    gather = ease_out_cubic(ctx.t / max(0.8, ctx.dur * 0.6))
    nodes = (ctx.points or ["素材", "声音", "画面", "节奏", "文字", "观点"])[:6]
    for i, lbl in enumerate(nodes):
        ang = i * (math.tau / len(nodes)) + ctx.t * 0.35
        rad = int(min(w, h) * (0.28 - 0.11 * gather))
        nx = int(center[0] + math.cos(ang) * rad)
        ny = int(center[1] + math.sin(ang) * rad)
        d.line((center[0], center[1], nx, ny), fill=(acc[0], acc[1], acc[2], 145), width=2)
        nw, nh = int(106 * s), int(44 * s)
        d.rounded_rectangle((nx - nw // 2, ny - nh // 2, nx + nw // 2, ny + nh // 2), radius=int(12 * s), fill=(37, 46, 43, 240), outline=acc, width=2)
        lf = get_font(int(17 * s), bold=True)
        tw, th = measure_text(d, lbl[:5], lf)
        d.text((nx - tw // 2, ny - th // 2), lbl[:5], font=lf, fill=(239, 232, 218, 255))

    # 核心发光小球与跳动轨迹
    orb_y = center[1] - int(abs(math.sin(ctx.t * 4.0)) * 22 * s)
    r_orb = int(26 * s)
    d.ellipse((center[0] - r_orb - 10, orb_y - r_orb - 10, center[0] + r_orb + 10, orb_y + r_orb + 10), fill=(acc[0], acc[1], acc[2], 70))
    d.ellipse((center[0] - r_orb, orb_y - r_orb, center[0] + r_orb, orb_y + r_orb), fill=acc)
    d.text((int(w * 0.06), int(h * 0.08)), ctx.title[:16], font=get_font(int(40 * s), bold=True), fill=(239, 232, 218, 255))
    return canvas
