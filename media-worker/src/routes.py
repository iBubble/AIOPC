"""内部媒体处理 /internal/v1/* 路由集合（统一校验 X-Internal-Token）。"""

from __future__ import annotations

from typing import Any

from fastapi import APIRouter, Depends

from src.audio_ops import compute_audio_sync_offset, segment_audio
from src.auth import verify_internal_token
from src.depth_ops import generate_temporal_depth_video
from src.doc_extract import extract_document_text
from src.edit_render import render_edited_timeline
from src.exporters.jianying import export_jianying_zip
from src.exporters.otio import export_otio_timeline
from src.ffmpeg_ops import extract_video_frames, generate_thumbnail, split_grid_image
from src.probe import probe_media
from src.scene_upscale import detect_scenes, upscale_video
from src.schemas_media import (
    AudioSegmentRequest,
    AudioSyncOffsetRequest,
    DepthExtractRequest,
    DocExtractTextRequest,
    EditRenderRequest,
    FramesRequest,
    ProbeRequest,
    SceneDetectRequest,
    ThumbnailRequest,
    UpscaleRequest,
    VideoConcatRequest,
)
from src.schemas_render import JianyingExportRequest, OtioExportRequest, TemplateRenderRequest
from src.templates.presets import list_template_presets
from src.templates.renderer import render_template_video
from src.video_concat import concat_or_align_videos

router = APIRouter(prefix="/internal/v1", dependencies=[Depends(verify_internal_token)])


@router.get("/templates")
def api_list_templates() -> dict[str, Any]:
    """查询全部内置动效模板清单。"""
    return {"templates": list_template_presets()}


@router.post("/probe")
def api_probe(req: ProbeRequest) -> dict[str, Any]:
    """探测视频/音频/图片元数据。"""
    return probe_media(req.input_path or req.path or "")


@router.post("/thumbnail")
def api_thumbnail(req: ThumbnailRequest) -> dict[str, Any]:
    """抽取视频指定时刻或图片等比缩略图。"""
    return generate_thumbnail(
        input_path=req.input_path,
        output_path=req.output_path,
        time_sec=req.time_sec,
        max_width=req.max_width,
        max_height=req.max_height,
        fmt=req.format,
        quality=req.quality,
    )


@router.post("/frames")
def api_frames(req: FramesRequest) -> dict[str, Any]:
    """均匀/关键帧抽帧或 6/9/18/25 宫格分镜自动拆格。"""
    if req.mode == "grid_split":
        return split_grid_image(
            input_path=req.input_path,
            output_dir=req.output_dir,
            grid_count=req.grid_count,
            cols=req.cols,
            rows=req.rows,
            crop_margin=req.crop_margin,
            clear_corner_ratio=req.clear_corner_ratio,
            image_format=req.image_format,
            time_sec=req.time_sec,
        )
    return extract_video_frames(
        input_path=req.input_path,
        output_dir=req.output_dir,
        mode=req.mode,
        max_frames=req.max_frames,
        interval_sec=req.interval_sec,
        image_format=req.image_format,
    )


@router.post("/scene-detect")
def api_scene_detect(req: SceneDetectRequest) -> dict[str, Any]:
    """基于帧间直方图与亮度差分检测换镜候选切点。"""
    return detect_scenes(
        input_path=req.input_path,
        threshold=req.threshold,
        min_scene_sec=req.min_scene_sec,
        sample_fps=req.sample_fps,
    )


@router.post("/upscale")
def api_upscale(req: UpscaleRequest) -> dict[str, Any]:
    """执行 720p/1080p/4k 画质增强与超分。"""
    return upscale_video(
        input_path=req.input_path,
        output_path=req.output_path,
        target_resolution=req.target_resolution,
        denoise_strength=req.denoise_strength,
        sharpen_params=req.sharpen_params,
        crf=req.crf,
        preset=req.preset,
        keyframe_enhance=req.keyframe_enhance,
        keep_fps=req.keep_fps,
        keyframe_lora=req.keyframe_lora,
        keyframe_interval_sec=req.keyframe_interval_sec,
    )


@router.post("/audio/segment")
def api_audio_segment(req: AudioSegmentRequest) -> dict[str, Any]:
    """将长音频按定长或静音切点切分为 WAV 片段。"""
    return segment_audio(
        input_path=req.input_path,
        output_dir=req.output_dir,
        segment_sec=req.segment_sec,
        mode=req.mode,
        silence_db=req.silence_db,
        min_silence_sec=req.min_silence_sec,
        sample_rate=req.sample_rate,
        channels=req.channels,
    )


@router.post("/audio/sync-offset")
def api_audio_sync_offset(req: AudioSyncOffsetRequest) -> dict[str, Any]:
    """计算多机位音频相对偏移毫秒数。"""
    return compute_audio_sync_offset(
        reference_path=req.reference_path,
        target_path=req.target_path,
        sample_rate=req.sample_rate,
        max_analyze_sec=req.max_analyze_sec,
        max_offset_sec=req.max_offset_sec,
    )


@router.post("/video/concat")
def api_video_concat(req: VideoConcatRequest) -> dict[str, Any]:
    """多段视频无痕拼接或 faceless_align 不露脸配音解说对齐（支持强制静音与每段精裁）。"""
    return concat_or_align_videos(
        input_paths=req.input_paths,
        output_path=req.output_path,
        mode=req.mode,
        replace_audio_path=req.replace_audio_path,
        target_width=req.target_width,
        target_height=req.target_height,
        target_fps=req.target_fps,
        crf=req.crf,
        mute=req.mute,
        trim_durations=req.trim_durations,
    )


@router.post("/depth")
def api_depth_extract(req: DepthExtractRequest) -> dict[str, Any]:
    """生成结构化时序深度图序列 MP4（融合梯度、显著性、地平面先验与可选 RMBG 前景分层）。"""
    return generate_temporal_depth_video(
        input_path=req.input_path,
        output_path=req.output_path,
        max_width=req.max_width,
        fps=req.fps,
        rmbg_endpoint=req.rmbg_endpoint,
        enable_rmbg=req.enable_rmbg,
        crf=req.crf,
    )


@router.post("/video/edit-render")
def api_video_edit_render(req: EditRenderRequest) -> dict[str, Any]:
    """按智能剪辑候选切片逐段精准裁剪、构图裁切、音量/降噪处理并烧录纠错字幕拼接成片。"""
    return render_edited_timeline(
        clips=[c.model_dump() for c in req.clips],
        output_path=req.output_path,
        width=req.width,
        height=req.height,
        aspect_ratio=req.aspect_ratio,
        fps=req.fps,
        global_volume=req.volume,
        denoise=req.denoise,
        loudnorm=req.loudnorm,
        subtitles=req.subtitles,
        bgm_path=req.bgm_path,
        bgm_volume=req.bgm_volume,
        crf=req.crf,
    )


@router.post("/doc/extract-text")
def api_doc_extract_text(req: DocExtractTextRequest) -> dict[str, Any]:
    """安全提取 TXT/MD/CSV/DOCX/XLSX/PPTX/PDF 可读纯文本。"""
    return extract_document_text(input_path=req.input_path, max_chars=req.max_chars)


@router.post("/template/render")
def api_template_render(req: TemplateRenderRequest) -> dict[str, Any]:
    """数据驱动口播/短视频动效模板渲染器，输出真实 H.264+AAC MP4。"""
    return render_template_video(
        template_id=req.template_id,
        output_path=req.output_path,
        video_path=req.video_path,
        image_path=req.image_path,
        audio_path=req.audio_path,
        width=req.width,
        height=req.height,
        fps=req.fps,
        duration_sec=req.duration_sec,
        enable_rmbg=req.enable_rmbg,
        rmbg_endpoint=req.rmbg_endpoint,
        config=req.config.model_dump(),
        crf=req.crf,
    )


@router.post("/export/jianying")
def api_export_jianying(req: JianyingExportRequest) -> dict[str, Any]:
    """导出标准化剪映专业版草稿 ZIP 包。"""
    return export_jianying_zip(
        project_name=req.project_name,
        output_zip_path=req.output_zip_path or "",
        width=req.width,
        height=req.height,
        fps=req.fps,
        clips=[c.model_dump() for c in req.clips],
        subtitles=[s.model_dump() for s in req.subtitles],
        bundle_media=req.bundle_media,
    )


@router.post("/export/otio")
def api_export_otio(req: OtioExportRequest) -> dict[str, Any]:
    """导出符合 OpenTimelineIO Schema 0.16 的 .otio 时间线 JSON。"""
    return export_otio_timeline(
        project_name=req.project_name,
        output_path=req.output_path,
        fps=req.fps,
        clips=[c.model_dump() for c in req.clips],
        subtitles=[s.model_dump() for s in req.subtitles],
        metadata=req.metadata,
    )
