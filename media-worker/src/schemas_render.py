"""模板渲染、多语言译中、剪映草稿导出与 OTIO 时间线导出的 Pydantic 请求模型。"""

from __future__ import annotations

from typing import Any, Literal, Mapping
from pydantic import BaseModel, ConfigDict, Field, model_validator


class SubtitleCue(BaseModel):
    """单条字幕时间轴条目（兼容 start/end 别名与 translated_text）。"""

    start_sec: float = Field(..., ge=0.0)
    end_sec: float = Field(..., gt=0.0)
    text: str = Field(..., min_length=1)
    source_text: str | None = None

    @model_validator(mode="before")
    @classmethod
    def _normalize_cue(cls, raw: Any) -> Any:
        if not isinstance(raw, Mapping):
            return raw
        data = dict(raw)
        if "start_sec" not in data and data.get("start") is not None:
            data["start_sec"] = data["start"]
        if "end_sec" not in data and data.get("end") is not None:
            data["end_sec"] = data["end"]
        if not data.get("text"):
            data["text"] = data.get("translated_text") or data.get("zh_text") or ""
        return data


class FloatingCardItem(BaseModel):
    """左右毛玻璃要点浮卡或勾选清单配置项。"""

    side: Literal["left", "right"] = "left"
    badge: str = ""
    title: str = ""
    bullets: list[str] = Field(default_factory=list)
    start_sec: float = Field(default=0.0, ge=0.0)
    end_sec: float = Field(default=10.0, gt=0.0)


class TemplateRenderConfig(BaseModel):
    """数据驱动模板内容配置（标题、眉标、阶段、星轨标签、浮卡、字幕及 Wave B 渲染参数）。"""

    model_config = ConfigDict(extra="allow")

    hero_title: str | None = None
    hero_eyebrow: str | None = None
    hero_duration_sec: float = Field(default=2.2, ge=0.0, le=15.0)
    eyebrow: str | None = None
    topic: str | None = None
    title: str | None = None
    stages: list[str] | None = None
    enable_orbit: bool = True
    orbit_tags: list[str] | None = None
    cards: list[FloatingCardItem] | None = None
    points: list[Any] | None = None
    highlights: list[str] | None = None
    subtitles: list[SubtitleCue] = Field(default_factory=list)
    palette: dict[str, Any] | None = None
    render_spec: dict[str, Any] | None = None
    renderer: str | None = None
    pack: str | None = None
    scene: int | None = None
    translate_zh: dict[str, Any] | bool | None = None
    source_language: str | None = None
    target_language: str | None = None
    bilingual: bool = False
    slot_overrides: dict[str, Any] | None = None
    aspect_ratio: str | None = None
    prefer_chromium: bool = True


class TemplateRenderRequest(BaseModel):
    """动效模板视频渲染请求体（支持 6 套经典预设 + 19 套 Wave B 口播引擎全字段透传）。"""

    template_id: str = Field(default="glass_star_orbit", min_length=1)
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
    base_preset: str | None = None
    palette: dict[str, Any] | None = None
    render_spec: dict[str, Any] | None = None
    renderer: str | None = None
    pack: str | None = None
    scene: int | None = None
    subtitles: list[SubtitleCue] | None = None
    translate_zh: dict[str, Any] | bool | None = None
    source_lang: str | None = None
    title: str | None = None
    eyebrow: str | None = None
    stages: list[str] | None = None
    points: list[Any] | None = None
    aspect_ratio: str | None = None
    prefer_chromium: bool = True
    config: TemplateRenderConfig = Field(default_factory=TemplateRenderConfig)

    @model_validator(mode="after")
    def _merge_top_level_fields(self) -> "TemplateRenderRequest":
        cfg = self.config
        if self.base_preset and not getattr(cfg, "base_preset", None):
            setattr(cfg, "base_preset", self.base_preset)
        if self.source_lang and not cfg.source_language:
            cfg.source_language = self.source_lang
        if self.palette and not cfg.palette:
            cfg.palette = self.palette
        if self.render_spec and not cfg.render_spec:
            cfg.render_spec = self.render_spec
        if self.renderer and not cfg.renderer:
            cfg.renderer = self.renderer
        if self.pack and not cfg.pack:
            cfg.pack = self.pack
        if self.scene is not None and cfg.scene is None:
            cfg.scene = self.scene
        if self.subtitles and not cfg.subtitles:
            cfg.subtitles = list(self.subtitles)
        if self.translate_zh is not None and cfg.translate_zh is None:
            cfg.translate_zh = self.translate_zh
        if self.title and not cfg.title:
            cfg.title = self.title
        if self.eyebrow and not cfg.eyebrow:
            cfg.eyebrow = self.eyebrow
        if self.stages and not cfg.stages:
            cfg.stages = list(self.stages)
        if self.points and not cfg.points:
            cfg.points = list(self.points)
        if self.aspect_ratio and not cfg.aspect_ratio:
            cfg.aspect_ratio = self.aspect_ratio
        if not self.prefer_chromium:
            cfg.prefer_chromium = False
        return self


class TranslateZhRequest(BaseModel):
    """多语言译中（translate-zh）独立烧录渲染请求体。"""

    video_path: str | None = None
    image_path: str | None = None
    audio_path: str | None = None
    input_path: str | None = None
    output_path: str = Field(..., min_length=1)
    subtitles: list[SubtitleCue] = Field(default_factory=list)
    source_language: str | None = None
    target_language: str = Field(default="zh")
    bilingual: bool = Field(default=False)
    preserve_aspect: bool = Field(default=True)
    preserve_audio: bool = Field(default=True)
    width: int | None = Field(default=None, ge=240, le=3840)
    height: int | None = Field(default=None, ge=240, le=3840)
    fps: float | None = Field(default=None, ge=10.0, le=60.0)
    duration_sec: float | None = Field(default=None, gt=0.2, le=3600.0)
    font_size: int | None = Field(default=None, ge=14, le=120)
    crf: int = Field(default=20, ge=10, le=35)
    title: str | None = None
    palette: dict[str, Any] | None = None
    translate_zh: dict[str, Any] | bool | None = None

    @model_validator(mode="after")
    def _resolve_input(self) -> "TranslateZhRequest":
        if not self.video_path and self.input_path:
            self.video_path = self.input_path
        return self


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
