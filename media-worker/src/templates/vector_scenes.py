"""11 套阿杜原生场景统一矢量/OpenCV 高还原回退调度器（保障无 Chromium 环境 100% 视觉差异化出片）。"""

from __future__ import annotations

from typing import Any, Callable

import numpy as np
from PIL import Image, ImageDraw

from src.probe import probe_media
from src.templates.cards_subtitles import draw_subtitle_bar
from src.templates.draw_utils import resolve_best_cjk_font
from src.templates.glass_orbit_sdf import get_cv2
from src.templates.infographic_utils import extract_keywords
from src.templates.media_helpers import (
    encode_rgb_pipe_to_mp4,
    iter_decoded_video_frames,
    prepare_media_source,
)
from src.templates.vector_scenes_a import (
    SceneCtx,
    draw_scene_classic_performance,
    draw_scene_editorial_performance,
    draw_scene_kinetic_performance,
    draw_scene_paper_balance,
    draw_scene_paper_ball,
    draw_scene_stage_performance,
)
from src.templates.vector_scenes_b import (
    draw_scene_continuous_container,
    draw_scene_editorial_notebook,
    draw_scene_kinetic_focus,
    draw_scene_paper_calendar,
    draw_scene_stage_breakdown,
)

SCENE_RENDERERS: dict[str, Callable[[SceneCtx], Image.Image]] = {
    "stage-performance": draw_scene_stage_performance,
    "editorial-performance": draw_scene_editorial_performance,
    "kinetic-performance": draw_scene_kinetic_performance,
    "paper-balance": draw_scene_paper_balance,
    "classic-performance": draw_scene_classic_performance,
    "paper-ball-performance": draw_scene_paper_ball,
    "stage-breakdown": draw_scene_stage_breakdown,
    "editorial-notebook": draw_scene_editorial_notebook,
    "paper-calendar": draw_scene_paper_calendar,
    "kinetic-focus": draw_scene_kinetic_focus,
    "continuous-container": draw_scene_continuous_container,
}


def render_vector_scene_video(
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
    fallback_reason: str = "",
) -> dict[str, Any]:
    """渲染指定阿杜原生场景的独立矢量/OpenCV 动效视频，确保 11 套绝不坍缩。"""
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
    palette: dict[str, Any] = dict(preset.get("palette") or {})
    if isinstance(cfg.get("palette"), dict):
        palette.update({k: v for k, v in cfg["palette"].items() if v is not None})

    subtitles = list(cfg.get("subtitles") or [])
    title = str(cfg.get("hero_title") or cfg.get("topic") or cfg.get("title") or preset["name"])
    eyebrow = str(cfg.get("hero_eyebrow") or cfg.get("eyebrow") or "")
    raw_pts = [str(p).strip() for p in (cfg.get("points") or cfg.get("stages") or []) if str(p).strip()]
    if not raw_pts:
        transcript = " ".join(str(c.get("text") or "") for c in subtitles)
        raw_pts = extract_keywords(transcript, limit=6)

    drawer = SCENE_RENDERERS.get(template_id, draw_scene_stage_performance)
    scale = min(src.out_w, src.out_h) / 720.0

    def _frames() -> Any:
        if src.video_path:
            raw_iter = iter_decoded_video_frames(src.video_path, src.out_w, src.out_h, src.out_fps, src.total_frames, fit_mode="keep_aspect")
        else:
            assert src.static_image is not None
            fitted = np.asarray(src.static_image, dtype=np.uint8)
            raw_iter = (fitted for _ in range(src.total_frames))

        for idx, cam_rgb in enumerate(raw_iter):
            t_sec = idx / src.out_fps
            sub_txt = next((str(c.get("text", "")) for c in subtitles if float(c.get("start_sec", 0.0)) <= t_sec <= float(c.get("end_sec", 0.0))), "")
            ctx = SceneCtx(
                w=src.out_w,
                h=src.out_h,
                t=t_sec,
                dur=src.duration_sec,
                scale=scale,
                title=title,
                eyebrow=eyebrow,
                points=raw_pts,
                sub_txt=sub_txt,
                cam_rgb=cam_rgb,
                palette=palette,
            )
            canvas = drawer(ctx)
            if sub_txt:
                draw_subtitle_bar(
                    ImageDraw.Draw(canvas),
                    sub_txt,
                    src.out_w,
                    src.out_h,
                    {"subtitle_bg_rgba": (16, 21, 28, 218)},
                    scale,
                    bottom_margin_ratio=0.04,
                )
            yield np.asarray(canvas.convert("RGB"), dtype=np.uint8)

    written = encode_rgb_pipe_to_mp4(src, _frames(), crf=crf)
    return {
        "template_id": template_id,
        "template_name": preset["name"],
        "output_path": str(src.out_path),
        "rendered_frames": written,
        "font_path": resolve_best_cjk_font() or "PIL_DEFAULT",
        "render_engine": "vector_fallback",
        "rmbg": {"applied": False, "reason": "矢量场景不依赖 RMBG", "elapsed_ms": 0},
        "meta": {
            "render_engine": "vector_fallback",
            "scene_renderer": template_id,
            "pack": preset.get("pack"),
            "scene": preset.get("scene"),
            "cv2_available": get_cv2() is not None,
            "chromium_fallback_reason": fallback_reason or "chromium_unavailable",
        },
        "media": probe_media(str(src.out_path)),
    }
