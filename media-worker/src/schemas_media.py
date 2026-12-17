"""基础媒体处理接口 Pydantic 请求模型。"""

from __future__ import annotations

from typing import Any, Literal
from pydantic import BaseModel, Field, field_validator, model_validator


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
    clear_corner_ratio: float = Field(default=0.0, ge=0.0, le=0.35)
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
    """高清画质增强请求体（兼容 720p/1080p/4k 大小写及 resolution 别名）。"""

    input_path: str = Field(..., min_length=1)
    output_path: str = Field(..., min_length=1)
    target_resolution: str = Field(default="1080p")
    resolution: str | None = None
    denoise_strength: str = Field(default="1.5:1.5:6:6")
    sharpen_params: str = Field(default="5:5:0.8:3:3:0.4")
    crf: int = Field(default=18, ge=10, le=35)
    preset: str = Field(default="medium")
    keyframe_enhance: bool = Field(default=False)
    keep_fps: bool = Field(default=True)
    keyframe_lora: str | None = None
    keyframe_interval_sec: float | None = Field(default=None, gt=0.0)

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
    crf: int = Field(default=20, ge=10, le=35)
    mute: bool = Field(default=False)
    trim_durations: list[float] | None = None

    @model_validator(mode="after")
    def _merge_audio_alias(self) -> "VideoConcatRequest":
        if not self.replace_audio_path and self.audio_path:
            self.replace_audio_path = self.audio_path
        return self


class DepthExtractRequest(BaseModel):
    """结构化时序深度视频提取请求体。"""

    input_path: str = Field(..., min_length=1)
    output_path: str = Field(..., min_length=1)
    max_width: int = Field(default=768, ge=64, le=1920)
    fps: float | None = Field(default=None, ge=1.0, le=60.0)
    rmbg_endpoint: str | None = None
    enable_rmbg: bool = True
    crf: int = Field(default=20, ge=10, le=35)


class EditRenderClipItem(BaseModel):
    """智能剪辑整工程渲染单段切片描述。"""

    input_path: str = Field(..., min_length=1)
    start_sec: float = Field(default=0.0, ge=0.0)
    end_sec: float = Field(default=0.0, ge=0.0)
    crop_mode: str = Field(default="fill")
    framing_mode: str | None = None
    volume: float = Field(default=1.0, ge=0.0, le=4.0)
    subtitles: list[dict[str, Any]] = Field(default_factory=list)


class EditRenderRequest(BaseModel):
    """智能剪辑整工程按候选切片精准裁剪、构图、音量/降噪与字幕烧录请求体。"""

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
    crf: int = Field(default=20, ge=10, le=35)


class DocExtractTextRequest(BaseModel):
    """文档纯文本安全提取请求体。"""

    input_path: str = Field(..., min_length=1)
    max_chars: int = Field(default=24000, ge=500, le=100000)
