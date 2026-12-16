"""模板渲染、剪映草稿导出与 OTIO 时间线导出的 Pydantic 请求模型。"""

from __future__ import annotations

from typing import Any, Literal
from pydantic import BaseModel, Field, model_validator


class SubtitleCue(BaseModel):
    """单条字幕时间轴条目。"""

    start_sec: float = Field(..., ge=0.0)
    end_sec: float = Field(..., gt=0.0)
    text: str = Field(..., min_length=1)


class FloatingCardItem(BaseModel):
    """左右毛玻璃要点浮卡或勾选清单配置项。"""

    side: Literal["left", "right"] = "left"
    badge: str = ""
    title: str = ""
    bullets: list[str] = Field(default_factory=list)
    start_sec: float = Field(default=0.0, ge=0.0)
    end_sec: float = Field(default=10.0, gt=0.0)


class TemplateRenderConfig(BaseModel):
    """数据驱动模板内容配置（标题、眉标、阶段、星轨标签、浮卡与字幕）。"""

    hero_title: str | None = None
    hero_eyebrow: str | None = None
    hero_duration_sec: float = Field(default=2.2, ge=0.0, le=15.0)
    eyebrow: str | None = None
    topic: str | None = None
    stages: list[str] | None = None
    enable_orbit: bool = True
    orbit_tags: list[str] | None = None
    cards: list[FloatingCardItem] | None = None
    subtitles: list[SubtitleCue] = Field(default_factory=list)


class TemplateRenderRequest(BaseModel):
    """动效模板视频渲染请求体。"""

    template_id: Literal[
        "glass_star_orbit",
        "talking_notes",
        "knowledge_blue_card",
        "beauty_fast",
        "minimal_subtitle",
        "cinema_margin",
    ] = "glass_star_orbit"
    video_path: str | None = None
    image_path: str | None = None
    audio_path: str | None = None
    output_path: str = Field(..., min_length=1)
    width: int | None = Field(default=None, ge=320, le=3840)
    height: int | None = Field(default=None, ge=240, le=3840)
    fps: float | None = Field(default=None, ge=10.0, le=60.0)
    duration_sec: float | None = Field(default=None, gt=0.2, le=3600.0)
    enable_rmbg: bool = True
    rmbg_endpoint: str | None = None
    crf: int = Field(default=20, ge=10, le=35)
    config: TemplateRenderConfig = Field(default_factory=TemplateRenderConfig)


class TimelineClipSpec(BaseModel):
    """剪映 / OTIO 通用时间线片段定义。"""

    id: str | None = None
    name: str = Field(default="clip")
    media_path: str = Field(..., min_length=1)
    track_type: Literal["video", "audio"] = "video"
    source_in_sec: float = Field(default=0.0, ge=0.0)
    duration_sec: float = Field(..., gt=0.0)
    timeline_start_sec: float | None = Field(default=None, ge=0.0)
    volume: float = Field(default=1.0, ge=0.0, le=3.0)
    metadata: dict[str, Any] = Field(default_factory=dict)


class JianyingExportRequest(BaseModel):
    """剪映专业版草稿 ZIP 导出请求体（兼容 output_zip_path 与 output_path）。"""

    project_name: str = Field(default="AI-OPC_剪辑工程", min_length=1, max_length=120)
    output_zip_path: str | None = None
    output_path: str | None = None
    width: int = Field(default=1280, ge=320, le=3840)
    height: int = Field(default=720, ge=240, le=3840)
    fps: float = Field(default=30.0, gt=0.0, le=120.0)
    clips: list[TimelineClipSpec] = Field(..., min_length=1)
    subtitles: list[SubtitleCue] = Field(default_factory=list)
    bundle_media: bool = Field(default=False, description="是否将较小本地媒体文件一并打包进草稿 media/ 目录")

    @model_validator(mode="after")
    def _ensure_zip_path(self) -> "JianyingExportRequest":
        out = (self.output_zip_path or self.output_path or "").strip()
        if not out:
            raise ValueError("必须提供 output_zip_path 或 output_path")
        self.output_zip_path = out
        return self


class OtioExportRequest(BaseModel):
    """OpenTimelineIO (Schema 0.16) 导出请求体。"""

    project_name: str = Field(default="AI-OPC_Timeline", min_length=1, max_length=120)
    output_path: str = Field(..., min_length=1)
    fps: float = Field(default=30.0, gt=0.0, le=120.0)
    clips: list[TimelineClipSpec] = Field(..., min_length=1)
    subtitles: list[SubtitleCue] = Field(default_factory=list)
    metadata: dict[str, Any] = Field(default_factory=dict)
