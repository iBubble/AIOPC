"""内部媒体处理 /internal/v1/* 路由集合（统一校验 X-Internal-Token）。"""

from __future__ import annotations

from typing import Any

from fastapi import APIRouter, Depends

from src.audio_ops import compute_audio_sync_offset, segment_audio
from src.auth import verify_internal_token
from src.depth_ops import generate_temporal_depth_video, generate_white_model_video
from src.doc_extract import extract_document_text
from src.ecommerce_compose import (
    EcommerceDeliveryPadRequest,
    EcommerceLongImageRequest,
    compose_ecommerce_long_image,
    pad_ecommerce_delivery,
)
from src.edit_render import render_edited_timeline
from src.exporters.jianying import export_jianying_zip
from src.exporters.otio import export_otio_timeline
from src.face_enhance import enhance_video_faces
from src.ffmpeg_ops import extract_video_frames, generate_thumbnail, split_grid_image
from src.image_inpaint_ops import composite_inpaint_output, prepare_inpaint_input, split_grid_advanced
from src.probe import probe_media
from src.scene_upscale import detect_scenes, upscale_video
from src.schemas_media import (
    AudioSegmentRequest,
    AudioSyncOffsetRequest,
    DepthExtractRequest,
    DocExtractTextRequest,
    EditRenderRequest,
    FaceEnhanceEvalRequest,
    FramesRequest,
    GridSplitRequest,
    InpaintCompositeRequest,
    InpaintPrepareRequest,
    JianyingExportV2Request,
    OtioExportV2Request,
    ProbeRequest,
    SceneDetectRequest,
    TailClipExtractRequest,
    ThumbnailRequest,
    UpscaleRequest,
    VideoConcatRequest,
    VideoDownloadURLRequest,
    WhiteModelRequest,
)
from src.schemas_render import (
    TemplateRenderRequest,
    TranslateZhRequest,
)
from src.tail_clip import extract_tail_clip
from src.templates.presets import list_template_presets
from src.templates.renderer import render_template_video
from src.translate_ops import render_translate_zh
from src.video_concat import concat_or_align_videos
from src.ytdlp_ops import download_video_url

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
    """均匀/关键帧抽帧或 6/9/18/25 宫格分镜自动拆格（支持高级裁边与圆镜号平滑擦除）。"""
    if req.mode == "grid_split":
        use_advanced = (
            req.remove_corner_badge
            or req.trim_percent > 0.0
            or req.trim_top_percent is not None
            or req.trim_bottom_percent is not None
        )
        if use_advanced:
            return split_grid_advanced(
                input_path=req.input_path,
                output_dir=req.output_dir,
                grid_count=req.grid_count,
                cols=req.cols,
                rows=req.rows,
                crop_margin=req.crop_margin,
                trim_percent=req.trim_percent,
                trim_top_percent=req.trim_top_percent,
                trim_bottom_percent=req.trim_bottom_percent,
                clear_corner_ratio=req.clear_corner_ratio,
                remove_corner_badge=req.remove_corner_badge,
                image_format=req.image_format,
                time_sec=req.time_sec,
            )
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
    """执行 720p/1080p/4k 画质增强、预览水印与 2K 关键帧元数据生成。"""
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
        quality_tier=req.quality_tier,
        add_watermark=req.add_watermark,
        watermark_text=req.watermark_text,
        preview_output_path=req.preview_output_path,
        preview_watermark=req.preview_watermark,
        keyframe_dir=req.keyframe_dir,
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
    """多段视频无痕拼接或 faceless_align 不露脸配音解说对齐（支持强制静音、去爆音、BGM 混音与每段精裁）。"""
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
        trim_start_frames=req.trim_start_frames,
        fit_modes=req.fit_modes,
        bgm_path=req.bgm_path,
        bgm_volume=req.bgm_volume,
        audio_declick=req.audio_declick,
    )


@router.post("/depth")
def api_depth_extract(req: DepthExtractRequest) -> dict[str, Any]:
    """生成结构化时序深度或粘土白模 MP4（优先调用 :29196 ONNX，离线纯 CPU 自动降级）。"""
    return generate_temporal_depth_video(
        input_path=req.input_path,
        output_path=req.output_path,
        max_width=req.max_width,
        fps=req.fps,
        rmbg_endpoint=req.rmbg_endpoint,
        subtitle_endpoint=req.subtitle_endpoint,
        whitemodel_endpoint=req.whitemodel_endpoint,
        enable_rmbg=req.enable_rmbg,
        use_srvor=req.use_srvor,
        prefer_cpu=req.prefer_cpu,
        mode=req.mode,
        stride=req.stride,
        duration=req.duration,
        keep_audio=req.keep_audio,
        clay_contrast=req.clay_contrast,
        ao_strength=req.ao_strength,
        crf=req.crf,
    )


@router.post("/white-model")
def api_white_model(req: WhiteModelRequest) -> dict[str, Any]:
    """生成高对比无纹理立体粘土白模序列（优先调用 :29196 ONNX，离线纯 CPU Scharr 法线+双光源+AO 降级）。"""
    return generate_white_model_video(
        input_path=req.input_path,
        output_path=req.output_path,
        max_width=req.max_width,
        fps=req.fps,
        rmbg_endpoint=req.rmbg_endpoint,
        subtitle_endpoint=req.subtitle_endpoint,
        whitemodel_endpoint=req.whitemodel_endpoint,
        enable_rmbg=req.enable_rmbg,
        use_srvor=req.use_srvor,
        prefer_cpu=req.prefer_cpu,
        mode=req.mode,
        stride=req.stride,
        duration=req.duration,
        keep_audio=req.keep_audio,
        clay_contrast=req.clay_contrast,
        ao_strength=req.ao_strength,
        crf=req.crf,
    )


@router.post("/video/download-url")
def api_video_download_url(req: VideoDownloadURLRequest) -> dict[str, Any]:
    """安全远程视频 URL 下载（yt-dlp 封装，严格 http/https 白名单、防 SSRF 与时长/体积/超时熔断）。"""
    return download_video_url(
        url=req.url,
        output_path=req.output_path,
        output_dir=req.output_dir,
        filename=req.filename,
        max_duration_sec=req.max_duration_sec,
        max_size_mb=req.max_size_mb,
        timeout_sec=req.timeout_sec,
        format_preference=req.format_preference,
    )


@router.post("/video/edit-render")
def api_video_edit_render(req: EditRenderRequest) -> dict[str, Any]:
    """按智能剪辑候选切片逐段精准裁剪、构图裁切（含人脸追踪/双分屏）、音量/降噪处理并烧录纠错字幕拼接成片。"""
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
        bgm_ducking=req.bgm_ducking,
        crf=req.crf,
        face_track_sample_fps=req.face_track_sample_fps,
        face_track_smoothing=req.face_track_smoothing,
        face_track_deadzone=req.face_track_deadzone,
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
def api_export_jianying(req: JianyingExportV2Request) -> dict[str, Any]:
    """导出标准化剪映专业版多轨草稿 ZIP 包（支持片段变速/关键帧与随包媒体占位符校验）。"""
    return export_jianying_zip(
        project_name=req.project_name,
        output_zip_path=req.output_zip_path or "",
        width=req.width,
        height=req.height,
        fps=req.fps,
        clips=[c.model_dump() for c in req.clips],
        subtitles=[s.model_dump() for s in req.subtitles],
        bundle_media=req.bundle_media,
        strict_bundle=req.strict_bundle,
    )


@router.post("/export/otio")
def api_export_otio(req: OtioExportV2Request) -> dict[str, Any]:
    """导出符合 OpenTimelineIO Schema 0.16 的多轨与 Marker .otio 时间线 JSON。"""
    return export_otio_timeline(
        project_name=req.project_name,
        output_path=req.output_path,
        fps=req.fps,
        clips=[c.model_dump() for c in req.clips],
        subtitles=[s.model_dump() for s in req.subtitles],
        metadata=req.metadata,
        markers=req.markers if req.markers else None,
    )


@router.post("/media/grid-split")
def api_media_grid_split(req: GridSplitRequest) -> dict[str, Any]:
    """宫格高级拆格：支持 trim_percent 上下比例裁边与 remove_corner_badge 左上角圆镜号擦除。"""
    return split_grid_advanced(
        input_path=req.input_path,
        output_dir=req.output_dir,
        grid_count=req.grid_count,
        cols=req.cols,
        rows=req.rows,
        crop_margin=req.crop_margin,
        trim_percent=req.trim_percent,
        trim_top_percent=req.trim_top_percent,
        trim_bottom_percent=req.trim_bottom_percent,
        clear_corner_ratio=req.clear_corner_ratio,
        remove_corner_badge=req.remove_corner_badge,
        image_format=req.image_format,
        time_sec=req.time_sec,
    )


@router.post("/media/inpaint-prepare")
def api_media_inpaint_prepare(req: InpaintPrepareRequest) -> dict[str, Any]:
    """局部重绘预处理：校验原图与 PNG Alpha 遮罩，擦除遮罩内像素生成待重绘输入图。"""
    return prepare_inpaint_input(
        original_path=req.original_path or "",
        mask_path=req.mask_path,
        output_path=req.output_path,
        fill_mode=req.fill_mode,
    )


@router.post("/media/inpaint-composite")
def api_media_inpaint_composite(req: InpaintCompositeRequest) -> dict[str, Any]:
    """局部重绘羽化合成：计算遮罩内 MAE/MAD 变化率拦截偷懒图，遮罩外 100% 保原图并羽化写出。"""
    return composite_inpaint_output(
        original_path=req.original_path or "",
        edited_path=req.edited_path or "",
        mask_path=req.mask_path,
        output_path=req.output_path,
        feather_px=req.feather_px,
        min_mad=req.min_mad,
    )


@router.post("/media/translate-zh")
@router.post("/template/translate-zh")
def api_media_translate_zh(req: TranslateZhRequest) -> dict[str, Any]:
    """多语言译中（translate-zh）独立烧录端点：均衡双行中文字幕、保留原声与原始画幅。"""
    return render_translate_zh(
        output_path=req.output_path,
        video_path=req.video_path,
        image_path=req.image_path,
        audio_path=req.audio_path,
        subtitles=[s.model_dump() for s in req.subtitles],
        source_language=req.source_language,
        target_language=req.target_language,
        bilingual=req.bilingual,
        preserve_aspect=req.preserve_aspect,
        preserve_audio=req.preserve_audio,
        width=req.width,
        height=req.height,
        fps=req.fps,
        duration_sec=req.duration_sec,
        font_size=req.font_size,
        crf=req.crf,
        config={"title": req.title, "palette": req.palette, "translate_zh": req.translate_zh},
    )


@router.post("/media/ecommerce-long-image")
def api_media_ecommerce_long_image(req: EcommerceLongImageRequest) -> dict[str, Any]:
    """纯 CPU 电商超长图拼合（1080×auto，支持微信暗金 wechat 与小红书暖粉 xiaohongshu）。"""
    return compose_ecommerce_long_image(req)


@router.post("/media/ecommerce-delivery-pad")
def api_media_ecommerce_delivery_pad(req: EcommerceDeliveryPadRequest) -> dict[str, Any]:
    """纯 CPU 电商 3:4 交付图高斯模糊无裁剪延展（默认 1080×1440 PNG）。"""
    return pad_ecommerce_delivery(req)


@router.post("/video/extract-tail-clip")
def api_video_extract_tail_clip(req: TailClipExtractRequest) -> dict[str, Any]:
    """V3 动态尾片惯性接力：FFmpeg 精确截取末尾 1.0s–5.0s（默认 2.2s）MP4（严格 < 5MB，校验路径安全）。"""
    return extract_tail_clip(
        input_path=req.input_path,
        output_path=req.output_path,
        tail_sec=req.tail_sec,
        keep_audio=req.keep_audio,
        max_size_bytes=int(req.max_size_mb * 1024 * 1024),
    )


@router.post("/video/face-enhance-eval")
def api_video_face_enhance_eval(req: FaceEnhanceEvalRequest) -> dict[str, Any]:
    """V5 轻量人脸增强内部评估端点（默认门控关闭，零侵入主渲染管线）。"""
    return enhance_video_faces(
        input_path=req.input_path,
        output_path=req.output_path,
        enabled=req.enabled,
        sharpen_strength=req.sharpen_strength,
        contrast_strength=req.contrast_strength,
        long_shot_only=req.long_shot_only,
        crf=req.crf,
    )
