"""玻璃星轨口播（glass-orbit-presenter / glass_star_orbit）独立升级渲染器。

特性：真实高斯模糊背景延展 + SDF 折射斜角高光毛玻璃 + SRVOR RMBG 首帧结合 OpenCV Farneback
光流传播动态头遮罩（cv2 缺失时平滑回退）+ 3D 肩部遮罩绕人星轨。
"""

from __future__ import annotations

import math
from typing import Any, Callable

import numpy as np
from PIL import Image, ImageDraw

from src.rmbg_client import RmbgResult
from src.templates.cards_subtitles import draw_hero_title, draw_subtitle_bar, ease_out_cubic
from src.templates.draw_utils import draw_stage_pills, get_font, measure_text
from src.templates.glass_orbit_sdf import (
    HeadFlowTracker,
    compose_blurred_stage,
    get_cv2,
    render_sdf_frosted_plate,
    shoulder_occlusion_mask,
)
from src.templates.media_helpers import (
    encode_rgb_pipe_to_mp4,
    extract_first_frame_rgb,
    iter_decoded_video_frames,
    prepare_media_source,
    resolve_palette_accent,
)


def _orbit_point(w: int, h: int, angle: float) -> tuple[float, float, float, float]:
    depth = math.cos(angle)
    persp = 1.0 / (1.0 - 0.24 * depth)
    tilt = math.radians(-6.5)
    rx = w * 0.41 * math.sin(angle) * persp
    ry = h * 0.115 * depth * persp
    px = w * 0.5 + rx * math.cos(tilt) - ry * math.sin(tilt)
    py = h * 0.64 + rx * math.sin(tilt) + ry * math.cos(tilt)
    return px, py, depth, persp


def _draw_orbit_half(
    canvas: Image.Image,
    t: float,
    front: bool,
    accent: tuple[int, int, int, int],
    orbit_col: tuple[int, int, int, int],
    tags: list[str],
    scale: float,
) -> None:
    """绘制 3D 椭圆星轨的前半弧（胸前）或后半弧（肩后）及流转微胶囊。"""
    w, h = canvas.size
    draw = ImageDraw.Draw(canvas)
    phase = t * 0.45
    steps = 120
    for i in range(0, steps, 2):
        a0 = (i / steps) * math.tau + phase * 0.22
        a1 = ((i + 1) / steps) * math.tau + phase * 0.22
        p0 = _orbit_point(w, h, a0)
        p1 = _orbit_point(w, h, a1)
        is_front = p0[2] >= 0.0
        if is_front != front:
            continue
        alpha = int(orbit_col[3] * (0.95 if front else 0.45))
        draw.line((p0[0], p0[1], p1[0], p1[1]), fill=(orbit_col[0], orbit_col[1], orbit_col[2], alpha), width=max(1, int((2.2 if front else 1.4) * scale)))

    tag_font = get_font(int(15 * scale), bold=True)
    for idx, tag in enumerate(tags[:4]):
        ang = phase + idx * (math.tau / max(1, len(tags[:4])))
        px, py, depth, persp = _orbit_point(w, h, ang)
        if (depth >= 0.0) != front:
            continue
        tw, th = measure_text(draw, tag, tag_font)
        bw = max(int(88 * scale), tw + int(24 * scale))
        bh = max(int(28 * scale), th + int(12 * scale))
        bx = int(max(4, min(w - bw - 4, px - bw / 2)))
        by = int(max(4, min(h - bh - 4, py - bh / 2)))
        plate = render_sdf_frosted_plate(
            np.asarray(canvas.convert("RGB"), dtype=np.uint8),
            bx,
            by,
            bw,
            bh,
            bh // 2,
            accent[:3],
        )
        p_draw = ImageDraw.Draw(plate)
        p_draw.text(((bw - tw) // 2, (bh - th) // 2 - int(1 * scale)), tag, font=tag_font, fill=(255, 255, 255, 235 if front else 165))
        canvas.alpha_composite(plate, (bx, by))


def _composite_sdf_card(
    canvas: Image.Image,
    bg_rgb: np.ndarray,
    card: dict[str, Any],
    t: float,
    preset: dict[str, Any],
    accent: tuple[int, int, int, int],
    scale: float,
) -> None:
    """绘制带有 SDF 折射斜角高光的左右毛玻璃要点浮卡。"""
    s_t = float(card.get("start_sec", 0.0))
    e_t = float(card.get("end_sec", 9999.0))
    if not (s_t <= t <= e_t):
        return
    w, h = canvas.size
    prog = ease_out_cubic((t - s_t) / 0.38)
    fade_out = ease_out_cubic((e_t - t) / 0.25)
    alpha_k = min(prog, fade_out)
    if alpha_k <= 0.02:
        return

    side = str(card.get("side", "left")).lower()
    card_w = max(140, int(w * 0.28))
    pad = int(15 * scale)
    badge = str(card.get("badge", "")).strip()
    title = str(card.get("title", "")).strip()
    bullets = [str(b) for b in (card.get("bullets") or [])][:4]
    b_font = get_font(int(15 * scale), bold=True)
    t_font = get_font(int(21 * scale), bold=True)
    i_font = get_font(int(16 * scale))
    card_h = max(86, pad * 2 + (int(22 * scale) if badge else 0) + (int(30 * scale) if title else 0) + len(bullets) * int(26 * scale))

    slide = int((1.0 - prog) * 32 * scale)
    x0 = max(6, min(w - card_w - 6, (int(26 * scale) - slide) if side == "left" else (w - card_w - int(26 * scale) + slide)))
    y0 = int(h * 0.29)

    plate = render_sdf_frosted_plate(bg_rgb, x0, y0, card_w, card_h, int(14 * scale), accent[:3])
    p_draw = ImageDraw.Draw(plate)
    p_draw.rounded_rectangle(
        (int(6 * scale), int(12 * scale), int(10 * scale), card_h - int(12 * scale)),
        radius=2,
        fill=(accent[0], accent[1], accent[2], 235),
    )
    cy = pad
    tx = pad + int(6 * scale)
    if badge:
        p_draw.text((tx, cy), badge, font=b_font, fill=accent)
        cy += int(22 * scale)
    if title:
        p_draw.text((tx, cy), title, font=t_font, fill=(255, 255, 255, 255))
        cy += int(30 * scale)
    for line in bullets:
        p_draw.text((tx, cy), f"• {line}", font=i_font, fill=(238, 240, 246, 240))
        cy += int(26 * scale)

    if alpha_k < 0.99:
        arr = np.asarray(plate, dtype=np.uint8).copy()
        arr[:, :, 3] = (arr[:, :, 3].astype(np.float32) * alpha_k).astype(np.uint8)
        plate = Image.fromarray(arr, mode="RGBA")
    canvas.alpha_composite(plate, (x0, y0))


def _apply_shoulder_occlusion(
    canvas: Image.Image, torso_under: np.ndarray, shoulder_alpha: np.ndarray
) -> None:
    """将肩部原人像像素按胸肩轮廓遮罩重新盖回后半弧星轨之上，形成真实 3D 绕身景深。"""
    w, h = canvas.size
    band_top = int(h * 0.45)
    arr = np.asarray(canvas, dtype=np.uint8).copy()
    region = arr[band_top:h, :, :3].astype(np.float32)
    blended = torso_under.astype(np.float32) * shoulder_alpha + region * (1.0 - shoulder_alpha)
    arr[band_top:h, :, :3] = np.clip(blended, 0.0, 255.0).astype(np.uint8)
    canvas.paste(Image.fromarray(arr, mode="RGBA"))


def _default_orbit_cards(duration_sec: float, config: dict[str, Any]) -> list[dict[str, Any]]:
    cards = config.get("cards")
    if cards is not None:
        return list(cards)
    mid = round(duration_sec * 0.5, 2)
    left_start = min(0.25, round(duration_sec * 0.12, 2))
    right_start = min(mid, round(duration_sec * 0.3, 2)) if duration_sec <= 2.5 else mid
    return [
        {
            "side": "left",
            "badge": "01 核心亮点",
            "title": "玻璃星轨包装",
            "bullets": ["SDF 折射斜角高光", "3D 肩部绕身星轨"],
            "start_sec": left_start,
            "end_sec": max(1.0, mid + 0.35),
        },
        {
            "side": "right",
            "badge": "02 成片交付",
            "title": "多端直出",
            "bullets": ["动态头遮罩景深压字", "均衡双行高对比字幕"],
            "start_sec": right_start,
            "end_sec": duration_sec,
        },
    ]


def render_glass_orbit_video(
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
    enable_rmbg: bool = True,
    rmbg_endpoint: str | None = None,
    config: dict[str, Any] | None = None,
    crf: int = 20,
    rmbg_fetcher: Callable[..., RmbgResult] | None = None,
) -> dict[str, Any]:
    """渲染升级版玻璃星轨口播（高斯模糊背景 + SDF折射 + RMBG光流头遮罩 + 3D肩部星轨）。"""
    cfg = dict(config or {})
    src = prepare_media_source(
        output_path=output_path,
        video_path=video_path,
        image_path=image_path,
        audio_path=audio_path,
        width=width,
        height=height,
        fps=fps,
        duration_sec=duration_sec,
        default_aspect=str(preset.get("aspect_ratio", "16:9")),
    )
    first_frame = extract_first_frame_rgb(src, src.out_w, src.out_h, fit_mode="contain_blur")
    if enable_rmbg and first_frame is not None and rmbg_fetcher is not None:
        rmbg_res = rmbg_fetcher(first_frame, (src.out_w, src.out_h), endpoint_override=rmbg_endpoint)
    else:
        rmbg_res = RmbgResult(applied=False, foreground=None, reason="模板或参数未启用 RMBG")

    accent = resolve_palette_accent(preset, cfg, default=(244, 114, 150, 255))
    orbit_col = tuple(preset.get("orbit_rgba") or (255, 224, 214, 175))
    scale = min(src.out_w, src.out_h) / 720.0
    stages = list(cfg.get("stages") or preset.get("default_stages") or ["01素材", "02包装", "03成片", "04场景"])
    tags = list(cfg.get("orbit_tags") or preset.get("default_orbit_tags") or ["入场 0.4s", "3D 星轨", "SDF 玻璃", "双行字幕"])
    cards = _default_orbit_cards(src.duration_sec, cfg)
    subtitles = list(cfg.get("subtitles") or [])
    hero_title = str(cfg.get("hero_title") or cfg.get("title") or "口播 | 数字人")
    hero_eyebrow = str(cfg.get("hero_eyebrow") or cfg.get("eyebrow") or "画面示例")
    hero_dur = float(cfg.get("hero_duration_sec", 2.2))
    enable_orbit = bool(cfg.get("enable_orbit", True))

    tracker = HeadFlowTracker(rmbg_res.foreground if rmbg_res.applied else None, src.out_w, src.out_h)
    shoulder_mask = shoulder_occlusion_mask(src.out_w, src.out_h)
    band_top = int(src.out_h * 0.45)

    def _frame_stream() -> Any:
        if src.video_path:
            raw_iter = iter_decoded_video_frames(src.video_path, src.out_w, src.out_h, src.out_fps, src.total_frames, fit_mode="keep_aspect")
        else:
            assert src.static_image is not None
            static_stage = compose_blurred_stage(np.asarray(src.static_image, dtype=np.uint8), src.out_w, src.out_h)
            raw_iter = (static_stage for _ in range(src.total_frames))

        for idx, raw_rgb in enumerate(raw_iter):
            t_sec = idx / src.out_fps
            stage_rgb = compose_blurred_stage(raw_rgb, src.out_w, src.out_h) if src.video_path else raw_rgb
            canvas = Image.fromarray(stage_rgb, mode="RGB").convert("RGBA")

            # 1. 开场压头大字（仅用 RMBG + 光流动态头 Alpha 镂空标题文字）
            if hero_title and t_sec <= hero_dur:
                fg_mask = tracker.alpha_mask_for_frame(stage_rgb, idx) if src.video_path else tracker.alpha_mask_for_frame(stage_rgb, 0)
                draw_hero_title(canvas, hero_title, hero_eyebrow, t_sec, hero_dur, accent, fg_mask, scale)

            # 2. 3D 肩部遮罩绕人星轨（后半弧被胸肩遮挡，前半弧浮于身前）
            if enable_orbit:
                torso_under = np.asarray(canvas, dtype=np.uint8)[band_top:src.out_h, :, :3].copy()
                _draw_orbit_half(canvas, t_sec, False, accent, orbit_col, tags, scale)
                _apply_shoulder_occlusion(canvas, torso_under, shoulder_mask)
                _draw_orbit_half(canvas, t_sec, True, accent, orbit_col, tags, scale)

            # 3. 左上角 4 阶段胶囊进度条 + 左右 SDF 折射斜角高光毛玻璃浮卡
            draw_stage_pills(ImageDraw.Draw(canvas), stages, min(len(stages) - 1, int((t_sec / max(0.1, src.duration_sec)) * len(stages))), (int(28 * scale), int(24 * scale)), scale, accent)
            stage_after = np.asarray(canvas.convert("RGB"), dtype=np.uint8)
            for card in cards:
                _composite_sdf_card(canvas, stage_after, card, t_sec, preset, accent, scale)

            # 4. 底部居中双行硬字幕
            sub_txt = next((str(c.get("text", "")) for c in subtitles if float(c.get("start_sec", 0.0)) <= t_sec <= float(c.get("end_sec", 0.0))), "")
            if sub_txt:
                draw_subtitle_bar(ImageDraw.Draw(canvas), sub_txt, src.out_w, src.out_h, preset, scale, bottom_margin_ratio=0.07)

            yield np.asarray(canvas.convert("RGB"), dtype=np.uint8)

    rendered = encode_rgb_pipe_to_mp4(src, _frame_stream(), crf=crf)
    from src.probe import probe_media
    from src.templates.draw_utils import resolve_best_cjk_font

    has_cv2 = get_cv2() is not None
    engine = "glass_orbit_sdf_cv2" if has_cv2 else "glass_orbit_sdf_numpy"
    return {
        "template_id": template_id,
        "template_name": preset["name"],
        "output_path": str(src.out_path),
        "rendered_frames": rendered,
        "font_path": resolve_best_cjk_font() or "PIL_DEFAULT",
        "render_engine": engine,
        "rmbg": {"applied": rmbg_res.applied, "reason": rmbg_res.reason, "elapsed_ms": rmbg_res.elapsed_ms},
        "meta": {
            "render_engine": engine,
            "cv2_available": has_cv2,
            "head_tracking_mode": tracker.tracking_mode,
            "sdf_glass": True,
            "shoulder_occlusion": True,
        },
        "media": probe_media(str(src.out_path)),
    }
