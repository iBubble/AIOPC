"""基础媒体处理接口 Pydantic 请求模型。"""

from __future__ import annotations

from typing import Any, Literal
from pydantic import BaseModel, ConfigDict, Field, field_validator, model_validator


class ProbeRequest(BaseModel):
    """媒体探针请求体（兼容 input_path 与 path 两种字段名）。"""

    input_path: str | None = Field(default=None, description="本地媒体文件绝对路径")
    path: str | None = Field(default=None, description="兼容别名：本地媒体文件绝对路径")

    @model_validator(mode="after")
    def _ensure_path(self) -> "ProbeRequest":
        resolved = (self.input_path or self.path or "").strip()
        if not resolved:
            raise ValueError("必须提供 input_path 或 path")
        self.input_path = resolved
        self.path = resolved
        return self


class ThumbnailRequest(BaseModel):
    """缩略图抽取请求体（兼容 max_side 与 max_width/max_height）。"""

    input_path: str = Field(..., min_length=1)
    output_path: str = Field(..., min_length=1)
    time_sec: float = Field(default=0.0, ge=0.0)
    max_side: int | None = Field(default=None, ge=16, le=4096)
    max_width: int = Field(default=640, ge=16, le=4096)
    max_height: int = Field(default=640, ge=16, le=4096)
    format: Literal["jpg", "jpeg", "png"] | None = None
    quality: int = Field(default=88, ge=10, le=100)

    @model_validator(mode="after")
    def _apply_max_side(self) -> "ThumbnailRequest":
        if self.max_side is not None:
            self.max_width = self.max_side
            self.max_height = self.max_side
        return self


class FramesRequest(BaseModel):
    """抽帧与宫格拆格统一请求体。"""

    input_path: str = Field(..., min_length=1)
    output_dir: str = Field(..., min_length=1)
    mode: Literal["uniform", "keyframe", "grid_split"] = "uniform"
    max_frames: int = Field(default=8, ge=1, le=200)
    interval_sec: float | None = Field(default=None, gt=0.0)
    grid_count: int = Field(default=9, description="支持 6/9/18/25 宫格")
    cols: int | None = Field(default=None, ge=1, le=10)
    rows: int | None = Field(default=None, ge=1, le=10)
    crop_margin: float = Field(default=0.0, ge=0.0, le=0.30)
    trim_percent: float = Field(default=0.0, ge=0.0, le=0.30)
    trim_top_percent: float | None = Field(default=None, ge=0.0, le=0.30)
    trim_bottom_percent: float | None = Field(default=None, ge=0.0, le=0.30)
    clear_corner_ratio: float = Field(default=0.0, ge=0.0, le=0.35)
    remove_corner_badge: bool = Field(default=False)
    image_format: Literal["jpg", "jpeg", "png"] = "png"
    time_sec: float = Field(default=0.0, ge=0.0)


class SceneDetectRequest(BaseModel):
    """换镜切点检测请求体（threshold<=0 时回退默认 0.30，兼容 Go 零值）。"""

    input_path: str = Field(..., min_length=1)
    threshold: float = Field(default=0.30, ge=0.0, le=1.0)
    min_scene_sec: float = Field(default=0.5, ge=0.1, le=30.0)
    sample_fps: float = Field(default=10.0, ge=1.0, le=30.0)

    @field_validator("threshold")
    @classmethod
    def _default_threshold(cls, v: float) -> float:
        return 0.30 if v <= 0.0 else v


class UpscaleRequest(BaseModel):
    """高清画质增强请求体（兼容 720p/1080p/4k 大小写、多档增强、预览水印与 2K 关键帧元数据）。"""

    input_path: str = Field(..., min_length=1)
    output_path: str = Field(..., min_length=1)
    target_resolution: str = Field(default="1080p")
    resolution: str | None = None
    denoise_strength: str | None = None
    sharpen_params: str | None = None
    crf: int = Field(default=18, ge=10, le=35)
    preset: str = Field(default="medium")
    keyframe_enhance: bool = Field(default=False)
    keep_fps: bool = Field(default=True)
    keyframe_lora: str | None = None
    keyframe_interval_sec: float | None = Field(default=None, gt=0.0)
    quality_tier: Literal["standard", "high", "ultra"] = "standard"
    add_watermark: bool = False
    watermark_text: str | None = None
    preview_output_path: str | None = None
    preview_watermark: bool = True
    keyframe_dir: str | None = None

    @model_validator(mode="after")
    def _normalize_res(self) -> "UpscaleRequest":
        res = (self.resolution or self.target_resolution or "1080p").strip().lower()
        if res not in {"720p", "1080p", "4k"}:
            raise ValueError(f"不支持的目标分辨率: {res}，仅支持 720p/1080p/4k")
        self.target_resolution = res
        return self


class AudioSegmentRequest(BaseModel):
    """长音频分段切分请求体。"""

    input_path: str = Field(..., min_length=1)
    output_dir: str = Field(..., min_length=1)
    segment_sec: float = Field(default=10.0, gt=0.2, le=600.0)
    mode: Literal["fixed", "silence"] = "fixed"
    silence_db: float = Field(default=-35.0, ge=-80.0, le=-5.0)
    min_silence_sec: float = Field(default=0.35, ge=0.05, le=10.0)
    sample_rate: int = Field(default=16000, ge=8000, le=48000)
    channels: int = Field(default=1, ge=1, le=2)


class AudioSyncOffsetRequest(BaseModel):
    """多机位音频互相关偏移计算请求体。"""

    reference_path: str = Field(..., min_length=1)
    target_path: str = Field(..., min_length=1)
    sample_rate: int = Field(default=16000, ge=8000, le=48000)
    max_analyze_sec: float = Field(default=60.0, ge=1.0, le=300.0)
    max_offset_sec: float = Field(default=10.0, ge=0.1, le=60.0)


class VideoConcatRequest(BaseModel):
    """多段视频拼接与不露脸配音对齐请求体（兼容 audio_path 别名、mute 强制静音与每段精裁时长）。"""

    input_paths: list[str] = Field(..., min_length=1)
    output_path: str = Field(..., min_length=1)
    mode: Literal["concat", "faceless_align"] = "concat"
    replace_audio_path: str | None = None
    audio_path: str | None = None
    target_width: int | None = Field(default=None, ge=64, le=4096)
    target_height: int | None = Field(default=None, ge=64, le=4096)
    target_fps: float | None = Field(default=None, gt=1.0, le=120.0)
    crf: int = Field(default=16, ge=10, le=35)
    mute: bool = Field(default=False)
    trim_durations: list[float] | None = None
    trim_start_frames: list[int] | None = None
    fit_modes: list[str] | None = None
    bgm_path: str | None = None
    bgm_volume: float = Field(default=0.30, ge=0.0, le=1.0)
    audio_declick: bool = Field(default=True)

    @model_validator(mode="after")
    def _merge_audio_alias(self) -> "VideoConcatRequest":
        if not self.replace_audio_path and self.audio_path:
            self.replace_audio_path = self.audio_path
        return self


class DepthExtractRequest(BaseModel):
    """结构化时序深度 / 粘土白模提取共享请求体（优先复用 :29196，离线纯 CPU 降级）。"""

    input_path: str = Field(..., min_length=1)
    output_path: str = Field(..., min_length=1)
    mode: str = Field(default="structural_temporal_depth")
    max_width: int = Field(default=768, ge=64, le=1920)
    long_side: int | None = Field(default=None, ge=64, le=1920)
    fps: float | None = Field(default=None, ge=1.0, le=60.0)
    rmbg_endpoint: str | None = None
    subtitle_endpoint: str | None = None
    whitemodel_endpoint: str | None = None
    enable_rmbg: bool = True
    use_srvor: bool = True
    prefer_cpu: bool = False
    stride: int = Field(default=3, ge=1, le=12)
    duration: float | None = Field(default=None, ge=0.0, le=3600.0)
    keep_audio: bool = False
    clay_contrast: float = Field(default=1.18, ge=0.5, le=2.5)
    ao_strength: float = Field(default=0.55, ge=0.0, le=1.0)
    crf: int = Field(default=20, ge=10, le=35)

    @model_validator(mode="after")
    def _apply_long_side(self) -> "DepthExtractRequest":
        if self.long_side is not None and "max_width" not in self.model_fields_set:
            self.max_width = self.long_side
        return self


class WhiteModelRequest(DepthExtractRequest):
    """粘土白模（clay_white_model）专用请求体，与 /depth 共享参数。"""

    mode: str = Field(default="clay_white_model")


class EditRenderClipItem(BaseModel):
    """智能剪辑整工程渲染单段切片描述（支持帧级入出点、多区间 ranges_json、变速与人脸追踪构图）。"""

    model_config = ConfigDict(extra="allow")

    input_path: str = Field(..., min_length=1)
    start_sec: float | None = Field(default=None, ge=0.0)
    end_sec: float | None = Field(default=None, ge=0.0)
    start_frame: int | None = Field(default=None, ge=0)
    end_frame: int | None = Field(default=None, ge=0)
    clip_fps: float | None = Field(default=None, gt=0.0, le=120.0)
    crop_mode: str | None = Field(default=None)
    framing_mode: str | None = None
    volume: float = Field(default=1.0, ge=0.0, le=4.0)
    speed: float = Field(default=1.0, ge=0.25, le=4.0)
    ranges: list[dict[str, Any]] | None = None
    ranges_json: list[dict[str, Any]] | None = None
    label: str | None = None
    subtitles: list[dict[str, Any]] = Field(default_factory=list)


class EditRenderRequest(BaseModel):
    """智能剪辑整工程按候选切片精准裁剪、构图、音量/降噪与字幕烧录请求体。"""

    model_config = ConfigDict(extra="allow")

    clips: list[EditRenderClipItem] = Field(..., min_length=1)
    output_path: str = Field(..., min_length=1)
    width: int | None = Field(default=None, ge=128, le=3840)
    height: int | None = Field(default=None, ge=128, le=3840)
    aspect_ratio: str | None = Field(default=None)
    fps: float = Field(default=30.0, ge=10.0, le=60.0)
    volume: float = Field(default=1.0, ge=0.0, le=4.0)
    denoise: bool = False
    loudnorm: bool = False
    subtitles: list[dict[str, Any]] = Field(default_factory=list)
    bgm_path: str | None = None
    bgm_volume: float = Field(default=0.18, ge=0.0, le=1.0)
    bgm_ducking: bool = True
    crf: int = Field(default=20, ge=10, le=35)
    face_track_sample_fps: float = Field(default=5.0, ge=1.0, le=15.0)
    face_track_smoothing: float = Field(default=0.28, gt=0.0, le=1.0)
    face_track_deadzone: float = Field(default=0.025, ge=0.0, le=0.25)


class DocExtractTextRequest(BaseModel):
    """文档纯文本安全提取请求体。"""

    input_path: str = Field(..., min_length=1)
    max_chars: int = Field(default=24000, ge=500, le=100000)


class GridSplitRequest(BaseModel):
    """宫格高级拆格请求体（支持上下比例裁边与左上角圆形镜号平滑擦除）。"""

    input_path: str = Field(..., min_length=1)
    output_dir: str = Field(..., min_length=1)
    grid_count: int = Field(default=9, description="支持 6/9/18/25 宫格")
    cols: int | None = Field(default=None, ge=1, le=10)
    rows: int | None = Field(default=None, ge=1, le=10)
    crop_margin: float = Field(default=0.0, ge=0.0, le=0.30)
    trim_percent: float = Field(default=0.0, ge=0.0, le=0.30)
    trim_top_percent: float | None = Field(default=None, ge=0.0, le=0.30)
    trim_bottom_percent: float | None = Field(default=None, ge=0.0, le=0.30)
    clear_corner_ratio: float = Field(default=0.0, ge=0.0, le=0.35)
    remove_corner_badge: bool = Field(default=False)
    image_format: Literal["jpg", "jpeg", "png"] = "png"
    time_sec: float = Field(default=0.0, ge=0.0)


class InpaintPrepareRequest(BaseModel):
    """局部重绘预处理请求体：校验原图与 PNG Alpha 遮罩并擦除遮罩内像素。"""

    original_path: str | None = Field(default=None, description="原图绝对路径")
    input_path: str | None = Field(default=None, description="兼容别名：原图绝对路径")
    mask_path: str = Field(..., min_length=1, description="PNG Alpha 遮罩路径（alpha > 0 为擦除区域）")
    output_path: str = Field(..., min_length=1, description="擦除后待重绘输入图输出路径（PNG）")
    fill_mode: Literal["gray", "transparent", "white", "black"] = Field(default="gray")

    @model_validator(mode="after")
    def _resolve_original(self) -> "InpaintPrepareRequest":
        resolved = (self.original_path or self.input_path or "").strip()
        if not resolved:
            raise ValueError("必须提供 original_path 或 input_path")
        self.original_path = resolved
        return self


class InpaintCompositeRequest(BaseModel):
    """局部重绘羽化合成与低变化拦截请求体。"""

    original_path: str | None = Field(default=None, description="原图绝对路径")
    input_path: str | None = Field(default=None, description="兼容别名：原图绝对路径")
    edited_path: str | None = Field(default=None, description="重绘输出图绝对路径")
    inpainted_path: str | None = Field(default=None, description="兼容别名：重绘输出图绝对路径")
    mask_path: str = Field(..., min_length=1, description="PNG Alpha 遮罩路径（alpha > 0 为合成区域）")
    output_path: str = Field(..., min_length=1, description="最终合成 PNG 输出路径")
    feather_px: float = Field(default=6.0, ge=0.0, le=64.0)
    min_mad: float = Field(default=2.5, ge=0.0, le=255.0)
    mae_threshold: float | None = Field(default=None, ge=0.0, le=255.0)

    @model_validator(mode="after")
    def _resolve_paths(self) -> "InpaintCompositeRequest":
        orig = (self.original_path or self.input_path or "").strip()
        edited = (self.edited_path or self.inpainted_path or "").strip()
        if not orig:
            raise ValueError("必须提供 original_path 或 input_path")
        if not edited:
            raise ValueError("必须提供 edited_path 或 inpainted_path")
        self.original_path = orig
        self.edited_path = edited
        if self.mae_threshold is not None:
            self.min_mad = self.mae_threshold
        return self



class VideoDownloadURLRequest(BaseModel):
    """安全远程视频 URL 下载请求体（基于 yt-dlp，含 SSRF/时长/体积/超时熔断）。"""

    url: str = Field(..., min_length=1)
    output_path: str | None = None
    output_dir: str | None = None
    filename: str | None = None
    max_duration_sec: float = Field(default=3600.0, gt=1.0, le=3600.0)
    max_size_mb: float = Field(default=500.0, gt=1.0, le=500.0)
    timeout_sec: float = Field(default=180.0, ge=5.0, le=600.0)
    format_preference: str | None = None


class TimelineClipExtendedSpec(BaseModel):
    """扩展剪映/OTIO 多轨片段模型，完全兼容 schemas_render.TimelineClipSpec。"""

    model_config = ConfigDict(extra="allow")

    id: str | None = None
    name: str = Field(default="clip")
    media_path: str = Field(..., min_length=1)
    track_type: Literal["video", "audio", "subtitle", "text"] = "video"
    track_index: int = Field(default=0, ge=0, le=32)
    source_in_sec: float = Field(default=0.0, ge=0.0)
    duration_sec: float = Field(..., gt=0.0)
    timeline_start_sec: float | None = Field(default=None, ge=0.0)
    volume: float = Field(default=1.0, ge=0.0, le=4.0)
    speed: float = Field(default=1.0, ge=0.1, le=10.0)
    keyframes: list[dict[str, Any]] = Field(default_factory=list)
    metadata: dict[str, Any] = Field(default_factory=dict)


class SubtitleCueExtended(BaseModel):
    """扩展字幕轨时间轴条目，支持 start/end 别名与多字幕轨道序号。"""

    model_config = ConfigDict(extra="allow")

    start_sec: float = Field(..., ge=0.0)
    end_sec: float = Field(..., gt=0.0)
    text: str = Field(..., min_length=1)
    source_text: str | None = None
    track_index: int = Field(default=0, ge=0, le=32)

    @model_validator(mode="before")
    @classmethod
    def _normalize_cue(cls, raw: Any) -> Any:
        if not isinstance(raw, dict):
            return raw
        data = dict(raw)
        if "start_sec" not in data and data.get("start") is not None:
            data["start_sec"] = data["start"]
        if "end_sec" not in data and data.get("end") is not None:
            data["end_sec"] = data["end"]
        if not data.get("text"):
            data["text"] = data.get("translated_text") or data.get("zh_text") or ""
        return data


class JianyingExportV2Request(BaseModel):
    """支持多视频/多音频/多字幕轨、变速关键帧与严格媒体打包校验的剪映草稿请求。"""

    model_config = ConfigDict(extra="allow")

    project_name: str = Field(default="AI-OPC_剪辑工程", min_length=1, max_length=120)
    output_zip_path: str | None = None
    output_path: str | None = None
    width: int = Field(default=1280, ge=320, le=3840)
    height: int = Field(default=720, ge=240, le=3840)
    fps: float = Field(default=30.0, gt=0.0, le=120.0)
    clips: list[TimelineClipExtendedSpec] = Field(..., min_length=1)
    subtitles: list[SubtitleCueExtended] = Field(default_factory=list)
    bundle_media: bool = Field(default=False)
    strict_bundle: bool = Field(default=False)

    @model_validator(mode="after")
    def _ensure_zip_path(self) -> "JianyingExportV2Request":
        out = (self.output_zip_path or self.output_path or "").strip()
        if not out:
            raise ValueError("必须提供 output_zip_path 或 output_path")
        self.output_zip_path = out
        return self


class OtioExportV2Request(BaseModel):
    """支持多视频/多音频轨与自定义 Marker 的 OpenTimelineIO 请求。"""

    model_config = ConfigDict(extra="allow")

    project_name: str = Field(default="AI-OPC_Timeline", min_length=1, max_length=120)
    output_path: str = Field(..., min_length=1)
    fps: float = Field(default=30.0, gt=0.0, le=120.0)
    clips: list[TimelineClipExtendedSpec] = Field(..., min_length=1)
    subtitles: list[SubtitleCueExtended] = Field(default_factory=list)
    metadata: dict[str, Any] = Field(default_factory=dict)
    markers: list[dict[str, Any]] = Field(default_factory=list)


class TailClipExtractRequest(BaseModel):
    """V3 动态尾片惯性接力裁切请求体：精确提取末尾 1.0s–5.0s（默认 2.2s）MP4（严格 < 5MB）。"""

    input_path: str = Field(..., min_length=1)
    output_path: str = Field(..., min_length=1)
    tail_sec: float = Field(default=2.2, ge=1.0, le=5.0)
    duration_sec: float | None = Field(default=None, ge=1.0, le=5.0)
    keep_audio: bool = Field(default=False)
    preserve_audio: bool | None = Field(default=None)
    mute: bool | None = Field(default=None)
    max_size_mb: float = Field(default=4.9, gt=0.05, le=5.0)

    @model_validator(mode="after")
    def _reconcile_tail_options(self) -> "TailClipExtractRequest":
        if self.duration_sec is not None and "tail_sec" not in self.model_fields_set:
            self.tail_sec = self.duration_sec
        if self.mute is True:
            self.keep_audio = False
        elif self.preserve_audio is not None:
            self.keep_audio = bool(self.preserve_audio)
        elif self.mute is False and "keep_audio" not in self.model_fields_set:
            self.keep_audio = True
        return self


class FaceEnhanceEvalRequest(BaseModel):
    """V5 轻量人脸增强评估试验请求体（默认 enabled=False 严控门控，零侵入主流程）。"""

    input_path: str = Field(..., min_length=1)
    output_path: str = Field(..., min_length=1)
    enabled: bool = Field(default=False)
    sharpen_strength: float = Field(default=0.35, ge=0.0, le=0.8)
    contrast_strength: float = Field(default=0.20, ge=0.0, le=0.5)
    long_shot_only: bool = Field(default=True)
    crf: int = Field(default=20, ge=10, le=35)
