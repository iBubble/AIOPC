"""11 套阿杜原生场景向量/OpenCV 高还原后 5 套独立场景（三步拆解/图解手记/纸页日历/镜头聚焦/观点收纳盒）。"""

from __future__ import annotations

import math

from PIL import Image, ImageDraw

from src.templates.cards_subtitles import ease_out_cubic
from src.templates.draw_utils import get_font, measure_text, parse_rgba
from src.templates.vector_scenes_a import SceneCtx, draw_grid_bg, place_cam_window


def draw_scene_stage_breakdown(ctx: SceneCtx) -> Image.Image:
    """7. 三步拆解舞台：顶部横标题+小人物窗，中部三座独立拆解柱卡，底部汇入结论横幅。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    bg = parse_rgba(ctx.palette.get("bg"), (247, 247, 245, 255))
    acc = parse_rgba(ctx.palette.get("accent"), (36, 98, 234, 255))
    ink = (10, 10, 10, 255)
    canvas = draw_grid_bg(ImageDraw.Draw(Image.new("RGBA", (1, 1))), w, h, bg, (226, 228, 224, 255), int(120 * s))
    d = ImageDraw.Draw(canvas)

    place_cam_window(canvas, ctx.cam_rgb, int(w * 0.85), int(h * 0.21), int(w * 0.19), int(h * 0.28), radius=int(16 * s), label="")
    d.text((int(w * 0.06), int(h * 0.07)), "三步拆解舞台  ·  BREAKDOWN", font=get_font(int(16 * s), bold=True), fill=acc)
    d.text((int(w * 0.06), int(h * 0.13)), ctx.title[:16], font=get_font(int(42 * s), bold=True), fill=ink)

    pts = (ctx.points or ["拆解步骤一", "拆解步骤二", "拆解步骤三"])[:3]
    cw, gap = int(w * 0.265), int(w * 0.035)
    start_x = int(w * 0.07)
    cy0, ch = int(h * 0.34), int(h * 0.32)
    for i, pt in enumerate(pts):
        k = ease_out_cubic((ctx.t - i * 0.3) / 0.38)
        if k <= 0.02:
            continue
        x = start_x + i * (cw + gap)
        y = cy0 + int((1.0 - k) * 28 * s)
        d.rounded_rectangle((x, y, x + cw, y + ch), radius=int(16 * s), fill=(255, 255, 255, 250), outline=acc if i == 1 else (216, 220, 226, 255), width=2)
        d.rounded_rectangle((x + int(18 * s), y + int(18 * s), x + int(68 * s), y + int(48 * s)), radius=int(12 * s), fill=acc)
        d.text((x + int(30 * s), y + int(22 * s)), f"0{i + 1}", font=get_font(int(17 * s), bold=True), fill=(255, 255, 255, 255))
        d.text((x + int(18 * s), y + int(76 * s)), pt[:12], font=get_font(int(24 * s), bold=True), fill=ink)

    # 汇入底部结论条
    u = ctx.t / max(0.35, min(ctx.dur, 3.0))
    ck = ease_out_cubic((u - 0.32) / 0.25)
    if ck > 0.05:
        by = int(h * 0.72)
        d.rounded_rectangle((int(w * 0.07), by, int(w * 0.93), by + int(64 * s)), radius=int(14 * s), fill=(acc[0], acc[1], acc[2], int(235 * ck)))
        d.text((int(w * 0.10), by + int(18 * s)), f"核心结论  →  {ctx.title[:18]}", font=get_font(int(24 * s), bold=True), fill=(255, 255, 255, 255))
    return canvas


def draw_scene_editorial_notebook(ctx: SceneCtx) -> Image.Image:
    """8. 图解手记：三栏纵列笔记结构，顶栏手记眉标，右上角圆角人物，底部收成一页摘要。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    canvas = Image.new("RGBA", (w, h), (247, 247, 245, 255))
    d = ImageDraw.Draw(canvas)
    acc = parse_rgba(ctx.palette.get("accent"), (36, 98, 234, 255))
    ink = (14, 16, 20, 255)

    place_cam_window(canvas, ctx.cam_rgb, int(w * 0.88), int(h * 0.19), int(w * 0.15), int(h * 0.25), radius=int(14 * s), label="")
    d.text((int(w * 0.05), int(h * 0.06)), "编辑手记 ／ NOTEBOOK", font=get_font(int(17 * s), bold=True), fill=acc)
    d.text((int(w * 0.05), int(h * 0.115)), ctx.title[:16], font=get_font(int(40 * s), bold=True), fill=ink)
    d.line((int(w * 0.05), int(h * 0.22), int(w * 0.76), int(h * 0.22)), fill=(215, 218, 222, 255), width=2)

    pts = (ctx.points or ["笔记栏 · 观点", "笔记栏 · 拆解", "笔记栏 · 摘要"])[:3]
    col_w = int(w * 0.275)
    col_gap = int(w * 0.028)
    for i, pt in enumerate(pts):
        k = ease_out_cubic((ctx.t - i * 0.25) / 0.38)
        cx = int(w * 0.05) + i * (col_w + col_gap)
        cy = int(h * 0.27) + int((1.0 - k) * 20 * s)
        ch = int(h * 0.50)
        d.rounded_rectangle((cx, cy, cx + col_w, cy + ch), radius=int(12 * s), fill=(255, 255, 255, 255), outline=(224, 226, 230, 255), width=2)
        d.rectangle((cx, cy, cx + col_w, cy + int(40 * s)), fill=(36, 98, 234, 22 if i != 2 else 230))
        d.text((cx + int(16 * s), cy + int(9 * s)), f"NOTE 0{i + 1}", font=get_font(int(15 * s), bold=True), fill=(255, 255, 255, 255) if i == 2 else acc)
        d.text((cx + int(16 * s), cy + int(68 * s)), pt[:11], font=get_font(int(24 * s), bold=True), fill=ink)
        d.line((cx + int(16 * s), cy + int(116 * s), cx + col_w - int(16 * s), cy + int(116 * s)), fill=(232, 234, 238, 255), width=2)
    return canvas


def draw_scene_paper_calendar(ctx: SceneCtx) -> Image.Image:
    """9. 纸页日历：米纸底 + 翻页日历卡头（VOL/日期）展开彩色话题标签，右上圆窗人像。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    bg = parse_rgba(ctx.palette.get("bg"), (241, 239, 233, 255))
    acc = parse_rgba(ctx.palette.get("accent"), (53, 208, 176, 255))
    ink = (23, 25, 26, 255)
    canvas = Image.new("RGBA", (w, h), bg)
    d = ImageDraw.Draw(canvas)

    diam = int(min(w, h) * 0.25)
    place_cam_window(canvas, ctx.cam_rgb, int(w * 0.85), int(h * 0.22), diam, diam, circle=True, label="")

    # 翻页日历卡
    cal_x, cal_y, cal_w, cal_h = int(w * 0.06), int(h * 0.08), int(w * 0.24), int(h * 0.34)
    d.rounded_rectangle((cal_x, cal_y, cal_x + cal_w, cal_y + cal_h), radius=int(18 * s), fill=(255, 255, 255, 252), outline=(214, 210, 200, 255), width=2)
    d.rounded_rectangle((cal_x, cal_y, cal_x + cal_w, cal_y + int(56 * s)), radius=int(18 * s), fill=(217, 87, 60, 255))
    d.text((cal_x + int(22 * s), cal_y + int(16 * s)), "VOL · 本期日历", font=get_font(int(18 * s), bold=True), fill=(255, 255, 255, 255))
    day_num = f"{min(31, max(1, int(ctx.t) + 1)):02d}"
    d.text((cal_x + int(42 * s), cal_y + int(76 * s)), day_num, font=get_font(int(88 * s), bold=True), fill=ink)

    # 日历旁展开话题标签胶囊
    tx0 = int(w * 0.34)
    d.text((tx0, int(h * 0.11)), ctx.title[:16], font=get_font(int(42 * s), bold=True), fill=ink)
    tags = (ctx.points or ["话题", "画面", "声音", "要点"])[:4]
    cx, cy = tx0, int(h * 0.28)
    for idx, tag in enumerate(tags):
        k = ease_out_cubic((ctx.t - idx * 0.25) / 0.35)
        if k <= 0.02:
            continue
        tf = get_font(int(21 * s), bold=True)
        tw, th = measure_text(d, tag[:8], tf)
        pw, ph = tw + int(34 * s), int(46 * s)
        if cx + pw > int(w * 0.72):
            cx = tx0
            cy += ph + int(14 * s)
        pill_col = acc if idx % 2 == 0 else (239, 232, 218, 255)
        t_col = (23, 25, 26, 255)
        d.rounded_rectangle((cx, cy, cx + pw, cy + ph), radius=ph // 2, fill=pill_col, outline=(200, 196, 186, 255))
        d.text((cx + int(17 * s), cy + (ph - th) // 2), tag[:8], font=tf, fill=t_col)
        cx += pw + int(14 * s)
    return canvas


def draw_scene_kinetic_focus(ctx: SceneCtx) -> Image.Image:
    """10. 镜头聚焦：深邃舞台 + 人物视窗局部 1.3x 平滑放大聚焦框 + 对焦角标 + 节拍关键词。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    bg = parse_rgba(ctx.palette.get("bg"), (15, 18, 25, 255))
    acc = parse_rgba(ctx.palette.get("accent"), (91, 140, 255, 255))
    canvas = draw_grid_bg(ImageDraw.Draw(Image.new("RGBA", (1, 1))), w, h, bg, (28, 34, 48, 255), int(100 * s))
    d = ImageDraw.Draw(canvas)

    zoom = 1.0 + 0.32 * (0.5 + 0.5 * math.sin(ctx.t * 1.4 - math.pi / 2))
    cx, cy, cw, ch = int(w * 0.68), int(h * 0.48), int(w * 0.46), int(h * 0.68)
    place_cam_window(canvas, ctx.cam_rgb, cx, cy, cw, ch, radius=int(18 * s), label=f"FOCUS {zoom:.2f}x", zoom=zoom)

    # 聚焦取景框四角标
    x0, y0, x1, y1 = cx - cw // 2 - 8, cy - ch // 2 - 8, cx + cw // 2 + 8, cy + ch // 2 + 8
    arm = int(24 * s)
    for (px, py), (dx, dy) in (((x0, y0), (1, 1)), ((x1, y0), (-1, 1)), ((x0, y1), (1, -1)), ((x1, y1), (-1, -1))):
        d.line((px, py, px + dx * arm, py), fill=acc, width=max(2, int(3 * s)))
        d.line((px, py, px, py + dy * arm), fill=acc, width=max(2, int(3 * s)))

    lx = int(w * 0.06)
    d.text((lx, int(h * 0.12)), "LENS FOCUS · 镜头聚焦", font=get_font(int(16 * s), bold=True), fill=acc)
    d.text((lx, int(h * 0.19)), ctx.title[:12], font=get_font(int(44 * s), bold=True), fill=(255, 255, 255, 255))
    pts = (ctx.points or ["局部聚焦", "细节放大", "节拍记忆"])[:3]
    for i, pt in enumerate(pts):
        k = ease_out_cubic((ctx.t - i * 0.4) / 0.35)
        if k <= 0.02:
            continue
        py = int(h * (0.38 + i * 0.12))
        d.rounded_rectangle((lx, py, lx + int(w * 0.32), py + int(56 * s)), radius=int(12 * s), fill=(25, 30, 41, 235), outline=acc, width=2)
        d.text((lx + int(20 * s), py + int(14 * s)), pt[:14], font=get_font(int(22 * s), bold=True), fill=(240, 244, 255, 255))
    return canvas


def draw_scene_continuous_container(ctx: SceneCtx) -> Image.Image:
    """11. 观点收纳盒：概念胶囊连续位移并收进同一蓝色观点收纳容器，右侧人物口播。"""
    s, w, h = ctx.scale, ctx.w, ctx.h
    canvas = draw_grid_bg(ImageDraw.Draw(Image.new("RGBA", (1, 1))), w, h, (247, 247, 245, 255), (228, 230, 226, 255), int(120 * s))
    d = ImageDraw.Draw(canvas)
    acc = parse_rgba(ctx.palette.get("accent"), (36, 98, 234, 255))
    ink = (10, 10, 10, 255)
    place_cam_window(canvas, ctx.cam_rgb, int(w * 0.78), int(h * 0.48), int(w * 0.28), int(h * 0.72), radius=int(20 * s))

    lx = int(w * 0.06)
    d.text((lx, int(h * 0.09)), "观点收纳盒  ·  CONTAINERS", font=get_font(int(16 * s), bold=True), fill=acc)
    d.text((lx, int(h * 0.15)), ctx.title[:14], font=get_font(int(42 * s), bold=True), fill=ink)

    # 统一内容容器大框
    box_x, box_y, box_w, box_h = lx, int(h * 0.31), int(w * 0.50), int(h * 0.46)
    d.rounded_rectangle((box_x, box_y, box_x + box_w, box_y + box_h), radius=int(20 * s), fill=(255, 255, 255, 250), outline=acc, width=3)
    d.rounded_rectangle((box_x, box_y, box_x + box_w, box_y + int(48 * s)), radius=int(20 * s), fill=acc)
    d.text((box_x + int(22 * s), box_y + int(12 * s)), "统一观点容器  ·  IN ONE BOX", font=get_font(int(18 * s), bold=True), fill=(255, 255, 255, 255))

    pts = (ctx.points or ["听原声观点", "提炼核心概念", "收纳汇总呈现"])[:3]
    for i, pt in enumerate(pts):
        k = ease_out_cubic((ctx.t - i * 0.35) / 0.55)
        start_x = box_x - int(80 * s) * (1.0 - k)
        iy = box_y + int((68 + i * 68) * s)
        d.rounded_rectangle((start_x + int(20 * s), iy, start_x + box_w - int(20 * s), iy + int(52 * s)), radius=int(12 * s), fill=(236, 242, 254, 255), outline=(190, 210, 250, 255))
        d.text((start_x + int(38 * s), iy + int(13 * s)), f"✓  {pt[:16]}", font=get_font(int(21 * s), bold=True), fill=ink)
    return canvas
