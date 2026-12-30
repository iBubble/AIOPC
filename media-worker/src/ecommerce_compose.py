"""纯 CPU 电商真超长图排版与 3:4 交付图模糊延展模块（Pillow，无 NPU 依赖）。

提供两个独立于 GPU/NPU 算力的电商图像交付后处理接口：
1. ``compose_ecommerce_long_image``：输出 1080×auto（高度自适应不裁剪）高清 PNG，
   支持微信暗金（``wechat``）与小红书暖粉（``xiaohongshu``）双主题排版。
2. ``pad_ecommerce_delivery``：将任意宽高比素材等比缩放居中叠加于高斯模糊放大背景之上，
   输出精确 1080×1440（3:4）无裁边商品交付 PNG。
"""

from __future__ import annotations

import logging
import os
from dataclasses import dataclass
from functools import lru_cache
from pathlib import Path
from typing import Any, Callable, Literal, Mapping, Sequence, TypeVar

from PIL import Image, ImageDraw, ImageFilter, ImageFont, ImageOps
from pydantic import BaseModel, Field, model_validator

from src.config import MediaWorkerError
from src.media_env import resolve_cjk_font
from src.probe import ensure_input_file, ensure_output_parent

logger = logging.getLogger("opc.media_worker.ecommerce")

_CANVAS_WIDTH = 1080
_MAX_IMAGE_SIDE = 8192
_MAX_LONG_HEIGHT = 65000
_PAD_X = 48
_CARD_WIDTH = _CANVAS_WIDTH - _PAD_X * 2  # 984px

FontType = ImageFont.FreeTypeFont | ImageFont.ImageFont
ReqT = TypeVar("ReqT", bound=BaseModel)


@dataclass(frozen=True)
class _LayoutTheme:
    """电商超长图视觉主题色板与渠道排版配置。"""

    layout: Literal["wechat", "xiaohongshu"]
    theme_name: str
    background: tuple[int, int, int]
    panel: tuple[int, int, int]
    card: tuple[int, int, int]
    border: tuple[int, int, int]
    accent: tuple[int, int, int]
    accent_text: tuple[int, int, int]
    text: tuple[int, int, int]
    muted: tuple[int, int, int]
    channel_title: str
    subtitle: str
    footer_title: str
    footer_note: str
    main_order: tuple[int, ...]
    detail_order: tuple[int, ...]


_THEMES: dict[str, _LayoutTheme] = {
    "wechat": _LayoutTheme(
        layout="wechat",
        theme_name="微信暗金",
        background=(7, 21, 34),      # #071522
        panel=(16, 37, 56),          # #102538
        card=(11, 29, 45),           # #0B1D2D
        border=(34, 68, 96),         # #224460
        accent=(200, 255, 54),       # #C8FF36
        accent_text=(7, 21, 34),     # #071522
        text=(245, 250, 255),        # #F5FAFF
        muted=(184, 200, 215),       # #B8C8D7
        channel_title="微信朋友圈 · 商品完整介绍",
        subtitle="一张长图，看懂商品与每处细节",
        footer_title="值得分享，也值得认真了解",
        footer_note="AI 生成素材 · 本机 CPU 自动组合超长图",
        main_order=(1, 2, 3, 4, 5, 6, 7, 8, 9),
        detail_order=(1, 2, 3, 4, 5, 6, 7, 8, 9),
    ),
    "xiaohongshu": _LayoutTheme(
        layout="xiaohongshu",
        theme_name="小红书暖粉",
        background=(255, 244, 237),  # #FFF4ED
        panel=(255, 255, 255),       # #FFFFFF
        card=(255, 249, 245),        # #FFF9F5
        border=(244, 214, 202),      # #F4D6CA
        accent=(255, 79, 104),       # #FF4F68
        accent_text=(255, 255, 255), # #FFFFFF
        text=(43, 35, 40),           # #2B2328
        muted=(114, 95, 104),        # #725F68
        channel_title="小红书 · 商品视觉笔记",
        subtitle="从第一眼心动，到每一处细节",
        footer_title="收藏这份商品视觉档案",
        footer_note="AI 生成素材 · 本机 CPU 自动组合超长图",
        main_order=(8, 1, 2, 3, 4, 5, 6, 7, 9),
        detail_order=(7, 2, 5, 1, 3, 4, 6, 8, 9),
    ),
}

_DEFAULT_MAIN_VARIANTS: dict[int, tuple[str, str]] = {
    1: ("正面标准英雄主图", "单一主体居中构图，首屏识别与品牌记忆"),
    2: ("左前方 45° 立体主图", "展示立体结构与左侧外观细节"),
    3: ("右前方 45° 对照主图", "补足右侧结构与轮廓层次"),
    4: ("侧面结构主图", "突出商品厚度与侧边比例"),
    5: ("俯拍陈列主图", "平铺展示顶部细节与已知组成"),
    6: ("低机位质感主图", "强化产品份量感与材质轮廓光"),
    7: ("商品与包装全家福", "清晰确认产品与随附组成关系"),
    8: ("真实使用情境主图", "生活或工作情境下的直观使用联想"),
    9: ("品牌收束概念主图", "大面积留白完成品牌调性总结"),
}

_DEFAULT_DETAIL_VARIANTS: dict[int, tuple[str, str]] = {
    1: ("核心卖点总览页", "建立商品定位、适用人群与核心价值"),
    2: ("材质与工艺页", "局部微距展示真实纹理与表面触感"),
    3: ("结构功能解析页", "结构区域可视化标注与使用逻辑"),
    4: ("尺寸比例感知页", "结合手部或桌面空间建立尺度认知"),
    5: ("核心卖点场景解释页", "将首要卖点转化为实际使用收益"),
    6: ("使用步骤页", "三步连续动作清晰演示上手流程"),
    7: ("多场景适用页", "多生活与工作环境一致性展示"),
    8: ("包装与交付清单页", "确认包装外观与交付组成"),
    9: ("品质信任收束页", "回顾商品身份与品质要点收束"),
}

_LAYOUT_ALIASES: dict[str, Literal["wechat", "xiaohongshu"]] = {
    "wechat": "wechat",
    "weixin": "wechat",
    "channels": "wechat",
    "shipinhao": "wechat",
    "wx": "wechat",
    "xiaohongshu": "xiaohongshu",
    "xhs": "xiaohongshu",
    "red": "xiaohongshu",
}


def _discover_cjk_font_candidates(bold: bool) -> list[str]:
    """按优先级收集可用中文字体路径：环境变量 -> 内置 NotoSansSC -> 系统 CJK 字体。"""
    candidates: list[str] = []
    env_font = os.getenv("OPC_CJK_FONT", "").strip()
    if env_font:
        candidates.append(env_font)

    assets_root = Path(__file__).resolve().parent.parent / "assets" / "motion-packs"
    bundled_noto = assets_root / "assets" / "fonts" / "NotoSansSC.ttf"
    if bundled_noto.is_file():
        candidates.append(str(bundled_noto))
    elif assets_root.is_dir():
        for match in sorted(assets_root.rglob("NotoSansSC*.ttf")):
            candidates.append(str(match))

    if bold:
        candidates.extend(
            [
                "/usr/share/fonts/google-noto-cjk/NotoSansCJK-Bold.ttc",
                "/usr/share/fonts/google-noto-cjk/NotoSansCJK-Medium.ttc",
                "/usr/share/fonts/google-noto-cjk/NotoSansCJKsc-Bold.otf",
                "/System/Library/Fonts/STHeiti Medium.ttc",
                "/System/Library/Fonts/PingFang.ttc",
            ]
        )

    fallback = resolve_cjk_font()
    if fallback:
        candidates.append(fallback)

    candidates.extend(
        [
            "/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc",
            "/usr/share/fonts/google-noto-cjk/NotoSansCJKsc-Regular.otf",
            "/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
            "/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
            "/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
            "/usr/share/fonts/wqy-zenhei/wqy-zenhei.ttc",
            "/System/Library/Fonts/STHeiti Light.ttc",
            "/System/Library/Fonts/Hiragino Sans GB.ttc",
            "/Library/Fonts/Arial Unicode.ttf",
            "/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
        ]
    )

    deduped: list[str] = []
    seen: set[str] = set()
    for cand in candidates:
        if cand and cand not in seen:
            seen.add(cand)
            deduped.append(cand)
    return deduped


def _apply_font_weight(font: ImageFont.FreeTypeFont, bold: bool) -> None:
    """为可变字体（如 NotoSansSC.ttf）激活 Regular/Bold 字重，避免退化为 Thin 细体。"""
    target_name = "Bold" if bold else "Regular"
    try:
        font.set_variation_by_name(target_name)
        return
    except Exception:
        pass
    try:
        font.set_variation_by_axes([700 if bold else 400])
    except Exception:
        pass


@lru_cache(maxsize=64)
def _resolve_verified_cjk_font(bold: bool) -> str:
    """查找并实测校验可正常渲染中文字符的字体文件路径，缺失时抛出业务异常。"""
    for cand in _discover_cjk_font_candidates(bold=bold):
        if not os.path.isfile(cand):
            continue
        try:
            probe_font = ImageFont.truetype(cand, 28)
            _apply_font_weight(probe_font, bold=bold)
            mask = probe_font.getmask("商品详情测试")
            bbox = mask.getbbox()
            if bbox is not None and (bbox[2] - bbox[0]) > 20:
                return cand
        except Exception:
            continue
    raise MediaWorkerError(
        "缺少可用中文字体（未找到 NotoSansSC.ttf 或系统 CJK 字体），无法排版电商超长图",
        status_code=500,
        error_code="COMMERCE_CJK_FONT_MISSING",
    )


@lru_cache(maxsize=128)
def _get_font(size: int, bold: bool = False) -> ImageFont.FreeTypeFont:
    """按字号与字重缓存加载已验证的 CJK 字体实例。"""
    font_path = _resolve_verified_cjk_font(bold=bold)
    font = ImageFont.truetype(font_path, max(12, int(size)))
    _apply_font_weight(font, bold=bold)
    return font


class EcommerceImageAsset(BaseModel):
    """电商主图/详情图网格单张素材描述。"""

    path: str = Field(..., min_length=1, description="图片绝对或相对路径")
    index: int = Field(default=0, ge=0, le=99, description="1-based 槽位序号（0 表示按输入顺序分配）")
    label: str = Field(default="", description="模块标题（如 正面标准英雄主图）")
    brief: str = Field(default="", description="一句话视觉说明")
    category: Literal["main", "detail", "master", "buyer"] | None = Field(default=None)

    @model_validator(mode="before")
    @classmethod
    def _normalize_asset(cls, raw: Any) -> Any:
        if isinstance(raw, str):
            return {"path": raw}
        if not isinstance(raw, Mapping):
            return raw
        data = dict(raw)
        if not data.get("path"):
            data["path"] = data.get("image_path") or data.get("file_path") or ""
        if not data.get("label"):
            data["label"] = data.get("variant_label") or data.get("title") or ""
        if not data.get("brief"):
            data["brief"] = data.get("visual_brief") or data.get("desc") or ""
        return data


class EcommerceCopySection(BaseModel):
    """电商超长图结构化中文文案卡片段落。"""

    id: str = Field(default="")
    title: str = Field(..., min_length=1, description="文案节标题")
    body: str = Field(default="", description="文案正文（自动换行不截断）")

    @model_validator(mode="before")
    @classmethod
    def _normalize_section(cls, raw: Any) -> Any:
        if not isinstance(raw, Mapping):
            return raw
        data = dict(raw)
        if not data.get("body"):
            data["body"] = data.get("content") or data.get("text") or ""
        if not data.get("title") and data.get("id"):
            data["title"] = str(data["id"])
        return data


class EcommerceDeliveryPadRequest(BaseModel):
    """3:4 交付图高斯模糊延展请求体（输出精确 1080×1440 无裁边 PNG）。"""

    input_path: str | None = Field(default=None, description="待处理商品图路径")
    output_path: str = Field(..., min_length=1, description="输出 PNG 路径")
    width: int = Field(default=1080, ge=64, le=4096, description="目标画布宽度（默认 1080）")
    height: int = Field(default=1440, ge=64, le=4096, description="目标画布高度（默认 1440）")
    blur_sigma: float = Field(default=28.0, ge=0.0, le=120.0, description="背景高斯模糊半径")
    disclosure: str | None = Field(default=None, description="可选 AI 生成声明透传字段")

    @model_validator(mode="before")
    @classmethod
    def _normalize_aliases(cls, raw: Any) -> Any:
        if not isinstance(raw, Mapping):
            return raw
        data = dict(raw)
        if not data.get("input_path"):
            data["input_path"] = data.get("source_path") or data.get("image_path")
        if "width" not in data and data.get("target_width") is not None:
            data["width"] = data["target_width"]
        if "height" not in data and data.get("target_height") is not None:
            data["height"] = data["target_height"]
        if "blur_sigma" not in data and data.get("blur_radius") is not None:
            data["blur_sigma"] = data["blur_radius"]
        return data

    @model_validator(mode="after")
    def _check_input(self) -> "EcommerceDeliveryPadRequest":
        resolved = (self.input_path or "").strip()
        if not resolved:
            raise ValueError("必须提供 input_path（或 source_path / image_path）")
        self.input_path = resolved
        self.output_path = self.output_path.strip()
        return self


class EcommerceLongImageRequest(BaseModel):
    """电商真超长图排版请求体（1080×auto，支持微信暗金 / 小红书暖粉）。"""

    layout: Literal["wechat", "xiaohongshu"] = Field(default="wechat")
    output_path: str = Field(..., min_length=1, description="输出超长图 PNG 路径")
    product_name: str = Field(default="未命名商品", description="商品标题")
    subtitle: str | None = Field(default=None, description="可选副标题")
    master_image_path: str | None = Field(default=None, description="顶部商品母图路径")
    selling_points: str | list[str] = Field(default="", description="核心卖点（字符串或要点列表）")
    main_images: list[EcommerceImageAsset] = Field(default_factory=list, description="已完成主图列表")
    detail_images: list[EcommerceImageAsset] = Field(default_factory=list, description="已完成详情图列表")
    assets: list[EcommerceImageAsset] = Field(default_factory=list, description="可选混合分类资产列表")
    intro: str = Field(default="", description="产品介绍")
    details: str = Field(default="", description="详细说明")
    specs: str = Field(default="", description="规格参数")
    audience: str = Field(default="", description="适用说明")
    visual_matrix: str = Field(default="", description="视觉矩阵说明")
    review: str = Field(default="", description="核验页脚提示文案")
    copy_sections: list[EcommerceCopySection] = Field(default_factory=list, description="自定义 5-8 节文案卡片")
    max_main_images: int = Field(default=9, ge=1, le=9)
    max_detail_images: int = Field(default=9, ge=1, le=9)
    max_copy_sections: int = Field(default=8, ge=1, le=8)

    @model_validator(mode="before")
    @classmethod
    def _normalize_fields(cls, raw: Any) -> Any:
        if not isinstance(raw, Mapping):
            return raw
        data = dict(raw)
        raw_layout = str(data.get("layout") or data.get("channel") or "wechat").strip().lower()
        normalized_layout = _LAYOUT_ALIASES.get(raw_layout)
        if not normalized_layout:
            raise ValueError(f"不支持的超长图布局: {raw_layout}（仅支持 wechat / xiaohongshu）")
        data["layout"] = normalized_layout

        alias_pairs = (
            ("product_name", ("title",)),
            ("master_image_path", ("hero_image_path", "source_image_path")),
            ("selling_points", ("core_selling_points", "highlights")),
            ("intro", ("copy_intro", "product_introduction")),
            ("details", ("copy_detail", "detailed_description")),
            ("specs", ("copy_specs", "specifications")),
            ("audience", ("target_audience",)),
            ("review", ("footer_note",)),
            ("copy_sections", ("sections",)),
            ("assets", ("images",)),
        )
        for canonical, alts in alias_pairs:
            if not data.get(canonical):
                for alt in alts:
                    if data.get(alt):
                        data[canonical] = data[alt]
                        break
        for str_key in ("product_name", "intro", "details", "specs", "audience", "visual_matrix", "review"):
            if data.get(str_key) is None:
                data[str_key] = ""
        if data.get("selling_points") is None:
            data["selling_points"] = ""
        return data

    @model_validator(mode="after")
    def _partition_assets(self) -> "EcommerceLongImageRequest":
        self.output_path = self.output_path.strip()
        self.product_name = (self.product_name or "").strip() or "未命名商品"
        if self.assets:
            if not self.main_images:
                self.main_images = [a for a in self.assets if a.category in (None, "main")]
            if not self.detail_images:
                self.detail_images = [a for a in self.assets if a.category == "detail"]
            if not self.master_image_path:
                master_item = next((a for a in self.assets if a.category == "master"), None)
                if master_item is not None:
                    self.master_image_path = master_item.path
        return self


def _coerce_request(model_cls: type[ReqT], req: ReqT | Mapping[str, Any] | None, kwargs: dict[str, Any]) -> ReqT:
    """统一解析 Pydantic 模型、字典或关键字参数，确保报错信息规范。"""
    try:
        if req is None:
            return model_cls.model_validate(kwargs)
        if isinstance(req, model_cls):
            return req
        if isinstance(req, BaseModel):
            return model_cls.model_validate(req.model_dump())
        if isinstance(req, Mapping):
            merged = {**dict(req), **kwargs} if kwargs else dict(req)
            return model_cls.model_validate(merged)
        return model_cls.model_validate(req)
    except MediaWorkerError:
        raise
    except Exception as exc:
        raise MediaWorkerError(
            f"电商后处理请求参数校验失败: {exc}",
            status_code=422,
            error_code="INVALID_ECOMMERCE_REQUEST",
        ) from exc


def _open_validated_image(path_str: str, label: str = "输入图片") -> Image.Image:
    """安全打开并校验栅格图片尺寸与方向（含 EXIF 自动旋正）。"""
    img_path = ensure_input_file(path_str, label=label)
    try:
        with Image.open(img_path) as raw:
            img = ImageOps.exif_transpose(raw)
            img.load()
    except Exception as exc:
        raise MediaWorkerError(
            f"无法解析{label} {path_str}: {exc}",
            status_code=400,
            error_code="INVALID_IMAGE",
        ) from exc
    w, h = img.size
    if w <= 0 or h <= 0 or w > _MAX_IMAGE_SIDE or h > _MAX_IMAGE_SIDE:
        raise MediaWorkerError(
            f"{label}尺寸无效或超出上限 ({_MAX_IMAGE_SIDE}): {w}x{h}",
            status_code=400,
            error_code="INVALID_IMAGE_SIZE",
        )
    return img


def _has_alpha(img: Image.Image) -> bool:
    """判断图片是否携带透明通道。"""
    return img.mode in {"RGBA", "LA", "PA"} or (img.mode == "P" and "transparency" in img.info)


def _flatten_to_rgb(img: Image.Image, bg_color: tuple[int, int, int] = (245, 245, 245)) -> Image.Image:
    """将含透明通道图片平滑合成到纯色 RGB 画布，避免透明黑底失真。"""
    if img.mode == "RGB":
        return img.copy()
    if _has_alpha(img):
        rgba = img.convert("RGBA")
        base = Image.new("RGB", rgba.size, bg_color)
        base.paste(rgba, (0, 0), rgba.split()[3])
        return base
    return img.convert("RGB")


def _fit_cover_rgb(img: Image.Image, target_w: int, target_h: int) -> Image.Image:
    """等比放大居中裁切填满目标矩形（对应 FFmpeg force_original_aspect_ratio=increase+crop）。"""
    rgb = _flatten_to_rgb(img)
    return ImageOps.fit(rgb, (target_w, target_h), method=Image.Resampling.LANCZOS, centering=(0.5, 0.5))


def _fit_contain_on_blur(
    img: Image.Image,
    target_w: int,
    target_h: int,
    blur_sigma: float = 28.0,
) -> tuple[Image.Image, int, int, int, int]:
    """将原图等比完整缩放居中叠加于高斯模糊放大背景之上，保留产品主体零裁边。"""
    bg = _fit_cover_rgb(img, target_w, target_h)
    if blur_sigma > 0.0:
        bg = bg.filter(ImageFilter.GaussianBlur(radius=float(blur_sigma)))

    scale = min(target_w / img.width, target_h / img.height)
    fg_w = max(1, min(target_w, int(round(img.width * scale))))
    fg_h = max(1, min(target_h, int(round(img.height * scale))))

    use_alpha = _has_alpha(img)
    src_fg = img.convert("RGBA") if use_alpha else img.convert("RGB")
    fg_resized = src_fg.resize((fg_w, fg_h), Image.Resampling.LANCZOS)

    offset_x = (target_w - fg_w) // 2
    offset_y = (target_h - fg_h) // 2
    if use_alpha:
        bg.paste(fg_resized, (offset_x, offset_y), fg_resized.split()[3])
    else:
        bg.paste(fg_resized, (offset_x, offset_y))
    return bg, fg_w, fg_h, offset_x, offset_y


def pad_ecommerce_delivery(
    req: EcommerceDeliveryPadRequest | Mapping[str, Any] | None = None,
    **kwargs: Any,
) -> dict[str, Any]:
    """纯 CPU 3:4 电商交付图模糊延展：等比缩放保留主体居中，输出精确 1080×1440 PNG。"""
    parsed = _coerce_request(EcommerceDeliveryPadRequest, req, kwargs)
    assert parsed.input_path is not None
    src_img = _open_validated_image(parsed.input_path, label="待延展商品图")
    try:
        src_w, src_h = src_img.size
        out_p = ensure_output_parent(parsed.output_path)
        canvas, fg_w, fg_h, offset_x, offset_y = _fit_contain_on_blur(
            src_img,
            target_w=parsed.width,
            target_h=parsed.height,
            blur_sigma=parsed.blur_sigma,
        )
        canvas.save(out_p, format="PNG", compress_level=6)
    finally:
        src_img.close()

    return {
        "output_path": str(out_p),
        "width": parsed.width,
        "height": parsed.height,
        "source_width": src_w,
        "source_height": src_h,
        "fg_width": fg_w,
        "fg_height": fg_h,
        "offset_x": offset_x,
        "offset_y": offset_y,
        "delivery_aspect": "3:4" if (parsed.width * 4 == parsed.height * 3) else f"{parsed.width}:{parsed.height}",
        "delivery_format": f"{parsed.width}x{parsed.height}",
        "blur_sigma": float(parsed.blur_sigma),
        "padded": bool(fg_w < parsed.width or fg_h < parsed.height),
        "disclosure": parsed.disclosure or "AI生成电商候选图",
        "mime": "image/png",
        "size_bytes": os.path.getsize(out_p),
    }


def _measure_text_px(draw: ImageDraw.ImageDraw, text: str, font: FontType) -> tuple[int, int]:
    """测量单行文本精确渲染宽高（像素）。"""
    if not text:
        return (0, 0)
    bbox = draw.textbbox((0, 0), text, font=font)
    return (max(0, int(bbox[2] - bbox[0])), max(0, int(bbox[3] - bbox[1])))


_NO_LINE_START_PUNCT = frozenset("，。、：；！？）》」】”’.,:;!?)%～…")


def _wrap_paragraph_pixels(draw: ImageDraw.ImageDraw, paragraph: str, font: FontType, max_width_px: int) -> list[str]:
    """按真实像素宽度对单段文本自动换行，不丢字、不截断，并避免行首出现孤立标点。"""
    text = paragraph.strip()
    if not text:
        return []
    lines: list[str] = []
    current = ""
    for ch in text:
        candidate = current + ch
        if current and draw.textlength(candidate, font=font) > max_width_px:
            # 尽量保留末尾完整英文单词，避免单词从中间被硬拆
            if ch.isascii() and ch.isalnum() and " " in current:
                head, tail = current.rsplit(" ", 1)
                if head and draw.textlength(tail + ch, font=font) <= max_width_px:
                    lines.append(head.rstrip())
                    current = tail + ch
                    continue
            # 中文避头点规则：若触发换行的字符是收尾标点，将上一非空字符连同标点移至下一行
            if ch in _NO_LINE_START_PUNCT and len(current) >= 2 and current[-1] != " ":
                trimmed = current[:-1].rstrip()
                if trimmed:
                    lines.append(trimmed)
                    current = current[-1] + ch
                    continue
            lines.append(current.rstrip())
            current = ch.lstrip() if ch == " " else ch
        else:
            current = candidate
    if current:
        lines.append(current.rstrip())
    return lines


def _wrap_text_pixels(draw: ImageDraw.ImageDraw, text: str, font: FontType, max_width_px: int) -> list[str]:
    """对多段中文/英文混排文本执行逐像素自动换行，保留段落间距。"""
    normalized = str(text or "").replace("\u0000", "").replace("\r\n", "\n").replace("\r", "\n").strip()
    if not normalized:
        return []
    raw_paragraphs = [p.strip() for p in normalized.split("\n")]
    out: list[str] = []
    for para in raw_paragraphs:
        if not para:
            if out and out[-1] != "":
                out.append("")
            continue
        out.extend(_wrap_paragraph_pixels(draw, para, font, max_width_px))
    while out and out[-1] == "":
        out.pop()
    return out


def _measure_lines_block(
    draw: ImageDraw.ImageDraw,
    lines: Sequence[str],
    font: FontType,
    line_spacing: int,
) -> tuple[int, int, int, int]:
    """计算换行文本块的 (top_offset, line_step, blank_step, total_height)，杜绝底部裁剪。"""
    if not lines:
        return (0, 0, 0, 0)
    ref_bbox = draw.textbbox((0, 0), "商品详情测试Agypq", font=font)
    top_offset = int(ref_bbox[1])
    ink_h = max(1, int(ref_bbox[3] - ref_bbox[1]))
    line_step = ink_h + max(4, int(line_spacing))
    blank_step = max(10, int(ink_h * 0.45))

    y_rel = 0
    max_bottom = 0
    for idx, line in enumerate(lines):
        if line == "":
            y_rel += blank_step
            continue
        lb = draw.textbbox((0, 0), line, font=font)
        line_bottom = max(ink_h, int(lb[3]) - top_offset)
        max_bottom = max(max_bottom, y_rel + line_bottom)
        if idx < len(lines) - 1:
            y_rel += line_step
    return (top_offset, line_step, blank_step, max(ink_h, max_bottom))


def _draw_wrapped_lines(
    draw: ImageDraw.ImageDraw,
    origin: tuple[int, int],
    lines: Sequence[str],
    font: FontType,
    fill: tuple[int, int, int],
    metrics: tuple[int, int, int, int],
) -> None:
    """按精确度量结果绘制自动换行文本块。"""
    top_offset, line_step, blank_step, _ = metrics
    x, y = origin
    y_cursor = y
    for line in lines:
        if line == "":
            y_cursor += blank_step
            continue
        draw.text((x, y_cursor - top_offset), line, font=font, fill=fill)
        y_cursor += line_step


def _paste_rounded_image(
    canvas: Image.Image,
    tile_img: Image.Image,
    pos: tuple[int, int],
    radius: int = 16,
) -> None:
    """将图片以抗锯齿圆角遮罩贴入主画布。"""
    w, h = tile_img.size
    if radius <= 0:
        canvas.paste(tile_img, pos)
        return
    scale = 2
    mask_2x = Image.new("L", (w * scale, h * scale), 0)
    mask_draw = ImageDraw.Draw(mask_2x)
    mask_draw.rounded_rectangle((0, 0, w * scale - 1, h * scale - 1), radius=radius * scale, fill=255)
    mask = mask_2x.resize((w, h), Image.Resampling.LANCZOS)
    canvas.paste(tile_img, pos, mask)


def _normalize_selling_points(selling_points: str | list[str]) -> list[str]:
    """将核心卖点字符串或列表规整为清晰条目列表。"""
    if isinstance(selling_points, list):
        raw_items = [str(x).strip() for x in selling_points]
    else:
        raw_str = str(selling_points or "").replace("\r\n", "\n")
        raw_items = [p.strip() for chunk in raw_str.split("\n") for p in chunk.split("；")]
    cleaned: list[str] = []
    for item in raw_items:
        s = item.lstrip("•·-— ").strip()
        if s and s not in cleaned:
            cleaned.append(s)
    return cleaned


@dataclass
class _OrderedTile:
    """排好序的网格单格素材描述。"""

    index: int
    path: str
    label: str
    brief: str


@dataclass
class _CopyCard:
    """待绘制的中文文案卡片数据。"""

    section_id: str
    title: str
    body: str


@dataclass
class _PlannedBlock:
    """两阶段排版引擎中的可度量布局块。"""

    height: int
    draw: Callable[[Image.Image, ImageDraw.ImageDraw, int], None]


def _order_grid_items(
    items: Sequence[EcommerceImageAsset],
    order_seq: tuple[int, ...],
    defaults: Mapping[int, tuple[str, str]],
    fallback_prefix: str,
    max_items: int,
) -> list[_OrderedTile]:
    """按渠道推荐展示序重排已完成主图/详情图并补全默认标题说明。"""
    if not items:
        return []
    rank_map = {idx: pos for pos, idx in enumerate(order_seq)}
    normalized: list[tuple[int, int, _OrderedTile]] = []
    for seq_i, raw in enumerate(items, start=1):
        slot_idx = raw.index if raw.index > 0 else seq_i
        def_label, def_brief = defaults.get(slot_idx, (f"{fallback_prefix} {slot_idx:02d}", "统一商品身份下的独立视觉模块"))
        tile = _OrderedTile(
            index=slot_idx,
            path=raw.path.strip(),
            label=raw.label.strip() or def_label,
            brief=raw.brief.strip() or def_brief,
        )
        normalized.append((rank_map.get(slot_idx, 900 + slot_idx), seq_i, tile))
    normalized.sort(key=lambda entry: (entry[0], entry[1]))
    return [entry[2] for entry in normalized[:max_items]]


def _resolve_hero_path(
    req: EcommerceLongImageRequest,
    ordered_main: Sequence[_OrderedTile],
    ordered_detail: Sequence[_OrderedTile],
) -> str:
    """解析顶部商品母图路径：优先显式母图，其次按渠道主推图，再兜底详情图。"""
    if req.master_image_path and req.master_image_path.strip():
        return req.master_image_path.strip()
    if ordered_main:
        preferred = (8, 2, 1) if req.layout == "xiaohongshu" else (1,)
        by_idx = {item.index: item.path for item in ordered_main}
        for target_idx in preferred:
            if target_idx in by_idx:
                return by_idx[target_idx]
        return ordered_main[0].path
    if ordered_detail:
        return ordered_detail[0].path
    raise MediaWorkerError(
        "至少需要提供商品母图、主图或详情图中的一张有效图片才能组合电商超长图",
        status_code=400,
        error_code="COMMERCE_LONG_IMAGE_ASSETS_MISSING",
    )


def _prepare_copy_cards(
    req: EcommerceLongImageRequest,
    ordered_main: Sequence[_OrderedTile],
    ordered_detail: Sequence[_OrderedTile],
) -> tuple[list[_CopyCard], str]:
    """整理最多 5-8 节中文文案卡片与核验页脚文本。"""
    default_review = "发布前请人工复核商品名称、文字、规格、功效、认证、价格、包装清单和平台规则。"
    review_text = req.review.strip()

    cards: list[_CopyCard] = []
    if req.copy_sections:
        for idx, sec in enumerate(req.copy_sections, start=1):
            sec_id = (sec.id or f"section-{idx}").strip().lower()
            title = sec.title.strip()
            body = sec.body.strip()
            if sec_id == "review" or "复核" in title:
                if body and not review_text:
                    review_text = body
                continue
            if sec_id == "hero" and body == req.product_name:
                continue
            if body:
                cards.append(_CopyCard(section_id=sec_id, title=title, body=body))
    else:
        selling_list = _normalize_selling_points(req.selling_points)
        selling_body = "\n".join(f"• {pt}" for pt in selling_list)
        matrix_body = req.visual_matrix.strip()
        if not matrix_body and (ordered_main or ordered_detail):
            parts = ["商品外观以用户上传原图为唯一事实来源。"]
            if ordered_main:
                parts.append("主图视角：" + " · ".join(item.label for item in ordered_main))
            if ordered_detail:
                parts.append("详情模块：" + " · ".join(item.label for item in ordered_detail))
            matrix_body = "\n".join(parts)

        candidates = [
            ("product-introduction", "产品介绍", req.intro.strip()),
            ("core-selling-points", "核心卖点", selling_body),
            ("detailed-description", "详细说明", req.details.strip()),
            ("specifications", "规格参数表", req.specs.strip()),
            ("audience", "适用说明", req.audience.strip()),
            ("visual-matrix", "商品视觉矩阵", matrix_body),
        ]
        for sec_id, title, body in candidates:
            if body:
                cards.append(_CopyCard(section_id=sec_id, title=title, body=body))

    if not cards:
        cards.append(
            _CopyCard(
                section_id="overview",
                title="商品视觉档案概览",
                body=f"商品「{req.product_name}」已完成视觉素材整理，共收录 {len(ordered_main)} 张主图与 {len(ordered_detail)} 张详情图。",
            )
        )
    return cards[: req.max_copy_sections], (review_text or default_review)


def _fit_tile_image(
    src_img: Image.Image,
    target_w: int,
    target_h: int,
    min_ratio_keep: float,
    max_ratio_keep: float,
    blur_sigma: float = 22.0,
) -> Image.Image:
    """智能适配槽位图：比例接近时直接等比裁切填满，差异较大时使用模糊底图防裁主体。"""
    ratio = src_img.width / max(1, src_img.height)
    if min_ratio_keep <= ratio <= max_ratio_keep:
        return _fit_cover_rgb(src_img, target_w, target_h)
    fitted, _, _, _, _ = _fit_contain_on_blur(src_img, target_w, target_h, blur_sigma=blur_sigma)
    return fitted


def _plan_header_hero_block(
    measure_draw: ImageDraw.ImageDraw,
    req: EcommerceLongImageRequest,
    theme: _LayoutTheme,
    hero_path: str,
    main_count: int,
    detail_count: int,
    cleanup_images: list[Image.Image],
) -> _PlannedBlock:
    """规划顶部区域：渠道徽标 + 商品标题 + 副标题 + 商品母图 + 标题卖点卡。"""
    pill_font = _get_font(24, bold=True)
    tag_font = _get_font(22, bold=False)
    title_font = _get_font(58, bold=True)
    sub_font = _get_font(30, bold=False)
    card_eye_font = _get_font(28, bold=True)
    card_body_font = _get_font(32, bold=False)

    title_lines = _wrap_text_pixels(measure_draw, req.product_name, title_font, _CARD_WIDTH)
    title_m = _measure_lines_block(measure_draw, title_lines, title_font, line_spacing=14)
    subtitle_text = (req.subtitle or "").strip() or theme.subtitle
    sub_lines = _wrap_text_pixels(measure_draw, subtitle_text, sub_font, _CARD_WIDTH)
    sub_m = _measure_lines_block(measure_draw, sub_lines, sub_font, line_spacing=10)

    raw_hero = _open_validated_image(hero_path, label="顶部商品母图")
    try:
        ratio = raw_hero.width / max(1, raw_hero.height)
        hero_h = 984 if ratio <= 1.12 else max(620, min(984, int(round(_CARD_WIDTH / ratio))))
        hero_tile = _fit_tile_image(raw_hero, _CARD_WIDTH, hero_h, 0.88, 1.15, blur_sigma=22.0)
        cleanup_images.append(hero_tile)
    finally:
        raw_hero.close()

    selling_items = _normalize_selling_points(req.selling_points)[:6]
    if not selling_items:
        selling_items = [
            f"收录 {main_count} 张多视角商品主图 · {detail_count} 张商品详情说明页",
            "严格基于商品原图外观呈现真实材质与结构细节",
        ]
    bullet_text = "\n".join(f"• {item}" for item in selling_items)
    card_inner_w = _CARD_WIDTH - 80
    card_lines = _wrap_text_pixels(measure_draw, bullet_text, card_body_font, card_inner_w)
    card_m = _measure_lines_block(measure_draw, card_lines, card_body_font, line_spacing=14)
    eye_w, eye_h = _measure_text_px(measure_draw, "核心亮点 · 商品卖点卡", card_eye_font)
    card_h = 30 + eye_h + 18 + card_m[3] + 32

    pill_w, _ = _measure_text_px(measure_draw, theme.channel_title, pill_font)
    pill_box_w = pill_w + 40
    pill_box_h = 50
    y_title = 44 + pill_box_h + 26
    y_sub = y_title + title_m[3] + 18
    y_hero = y_sub + sub_m[3] + 28
    y_card = y_hero + hero_h + 28
    total_h = y_card + card_h + 36

    def _draw(canvas: Image.Image, draw: ImageDraw.ImageDraw, y0: int) -> None:
        draw.rounded_rectangle(
            (_PAD_X, y0 + 44, _PAD_X + pill_box_w, y0 + 44 + pill_box_h),
            radius=25,
            fill=theme.accent,
        )
        pb = draw.textbbox((0, 0), theme.channel_title, font=pill_font)
        draw.text(
            (_PAD_X + 20 - pb[0], y0 + 44 + (pill_box_h - (pb[3] - pb[1])) // 2 - pb[1]),
            theme.channel_title,
            font=pill_font,
            fill=theme.accent_text,
        )
        tag_txt = "1080×auto 高清档案"
        tb = draw.textbbox((0, 0), tag_txt, font=tag_font)
        draw.text(
            (_CANVAS_WIDTH - _PAD_X - (tb[2] - tb[0]) - tb[0], y0 + 44 + (pill_box_h - (tb[3] - tb[1])) // 2 - tb[1]),
            tag_txt,
            font=tag_font,
            fill=theme.muted,
        )

        _draw_wrapped_lines(draw, (_PAD_X, y0 + y_title), title_lines, title_font, theme.text, title_m)
        _draw_wrapped_lines(draw, (_PAD_X, y0 + y_sub), sub_lines, sub_font, theme.muted, sub_m)

        _paste_rounded_image(canvas, hero_tile, (_PAD_X, y0 + y_hero), radius=24)
        draw.rounded_rectangle(
            (_PAD_X, y0 + y_hero, _PAD_X + _CARD_WIDTH - 1, y0 + y_hero + hero_h - 1),
            radius=24,
            outline=theme.border,
            width=2,
        )

        cy = y0 + y_card
        draw.rounded_rectangle(
            (_PAD_X, cy, _PAD_X + _CARD_WIDTH - 1, cy + card_h - 1),
            radius=20,
            fill=theme.panel,
            outline=theme.border,
            width=2,
        )
        draw.rounded_rectangle((_PAD_X + 14, cy + 22, _PAD_X + 22, cy + card_h - 22), radius=4, fill=theme.accent)
        eb = draw.textbbox((0, 0), "核心亮点 · 商品卖点卡", font=card_eye_font)
        draw.text((_PAD_X + 42 - eb[0], cy + 30 - eb[1]), "核心亮点 · 商品卖点卡", font=card_eye_font, fill=theme.accent)
        _draw_wrapped_lines(draw, (_PAD_X + 42, cy + 30 + eye_h + 18), card_lines, card_body_font, theme.text, card_m)

    return _PlannedBlock(height=total_h, draw=_draw)


@dataclass
class _MeasuredTile:
    """已完成尺寸预计算的单格网格视图对象。"""

    image: Image.Image
    caption_lines: list[str]
    caption_m: tuple[int, int, int, int]
    brief_lines: list[str]
    brief_m: tuple[int, int, int, int]
    tile_height: int


def _plan_grid_block(
    measure_draw: ImageDraw.ImageDraw,
    theme: _LayoutTheme,
    section_num: str,
    section_title: str,
    section_subtitle: str,
    items: Sequence[_OrderedTile],
    img_height: int,
    min_ratio_keep: float,
    max_ratio_keep: float,
    cleanup_images: list[Image.Image],
) -> _PlannedBlock | None:
    """规划两列精选图文网格（主图 1:1 或详情页 3:4），按行自适应高度。"""
    if not items:
        return None

    badge_font = _get_font(22, bold=True)
    sec_title_font = _get_font(42, bold=True)
    sec_sub_font = _get_font(26, bold=False)
    cap_font = _get_font(26, bold=True)
    brief_font = _get_font(22, bold=False)

    col_gap = 24
    tile_w = (_CARD_WIDTH - col_gap) // 2  # 480px
    tile_pad = 16
    img_w = tile_w - tile_pad * 2  # 448px

    measured_tiles: list[_MeasuredTile] = []
    for item in items:
        raw_img = _open_validated_image(item.path, label=f"{section_title}-{item.label}")
        try:
            tile_img = _fit_tile_image(raw_img, img_w, img_height, min_ratio_keep, max_ratio_keep, blur_sigma=20.0)
            cleanup_images.append(tile_img)
        finally:
            raw_img.close()

        cap_lines = _wrap_text_pixels(measure_draw, f"{item.index:02d}  {item.label}", cap_font, img_w)
        cap_m = _measure_lines_block(measure_draw, cap_lines, cap_font, line_spacing=8)
        brief_lines = _wrap_text_pixels(measure_draw, item.brief, brief_font, img_w)
        brief_m = _measure_lines_block(measure_draw, brief_lines, brief_font, line_spacing=8)
        tile_h = tile_pad + img_height + 18 + cap_m[3] + (10 + brief_m[3] if brief_lines else 0) + 20
        measured_tiles.append(
            _MeasuredTile(
                image=tile_img,
                caption_lines=cap_lines,
                caption_m=cap_m,
                brief_lines=brief_lines,
                brief_m=brief_m,
                tile_height=tile_h,
            )
        )

    title_lines = _wrap_text_pixels(measure_draw, section_title, sec_title_font, _CARD_WIDTH - 76)
    title_m = _measure_lines_block(measure_draw, title_lines, sec_title_font, line_spacing=8)
    sub_lines = _wrap_text_pixels(measure_draw, section_subtitle, sec_sub_font, _CARD_WIDTH)
    sub_m = _measure_lines_block(measure_draw, sub_lines, sec_sub_font, line_spacing=8)

    header_h = 20 + max(42, title_m[3]) + 12 + sub_m[3] + 24
    rows: list[tuple[int, _MeasuredTile, _MeasuredTile | None]] = []
    grid_h = 0
    for idx in range(0, len(measured_tiles), 2):
        left = measured_tiles[idx]
        right = measured_tiles[idx + 1] if idx + 1 < len(measured_tiles) else None
        row_h = max(left.tile_height, right.tile_height if right else left.tile_height)
        rows.append((row_h, left, right))
        grid_h += row_h + col_gap

    total_h = header_h + max(0, grid_h - col_gap) + 32

    def _draw(canvas: Image.Image, draw: ImageDraw.ImageDraw, y0: int) -> None:
        hy = y0 + 20
        draw.rounded_rectangle((_PAD_X, hy, _PAD_X + 56, hy + 42), radius=12, fill=theme.accent)
        bb = draw.textbbox((0, 0), section_num, font=badge_font)
        draw.text(
            (_PAD_X + (56 - (bb[2] - bb[0])) // 2 - bb[0], hy + (42 - (bb[3] - bb[1])) // 2 - bb[1]),
            section_num,
            font=badge_font,
            fill=theme.accent_text,
        )
        _draw_wrapped_lines(draw, (_PAD_X + 72, hy + 2), title_lines, sec_title_font, theme.text, title_m)
        sy = hy + max(42, title_m[3]) + 12
        _draw_wrapped_lines(draw, (_PAD_X, sy), sub_lines, sec_sub_font, theme.muted, sub_m)

        ry = y0 + header_h
        for row_h, left, right in rows:
            for col_i, tile in enumerate((left, right)):
                tx = _PAD_X + col_i * (tile_w + col_gap)
                draw.rounded_rectangle(
                    (tx, ry, tx + tile_w - 1, ry + row_h - 1),
                    radius=18,
                    fill=theme.card,
                    outline=theme.border,
                    width=2,
                )
                if tile is None:
                    placeholder = "统一商品身份 · 精选视觉延续"
                    pb = draw.textbbox((0, 0), placeholder, font=brief_font)
                    draw.text(
                        (tx + (tile_w - (pb[2] - pb[0])) // 2 - pb[0], ry + (row_h - (pb[3] - pb[1])) // 2 - pb[1]),
                        placeholder,
                        font=brief_font,
                        fill=theme.muted,
                    )
                    continue
                _paste_rounded_image(canvas, tile.image, (tx + tile_pad, ry + tile_pad), radius=12)
                cy = ry + tile_pad + img_height + 18
                _draw_wrapped_lines(draw, (tx + tile_pad, cy), tile.caption_lines, cap_font, theme.text, tile.caption_m)
                if tile.brief_lines:
                    _draw_wrapped_lines(
                        draw,
                        (tx + tile_pad, cy + tile.caption_m[3] + 10),
                        tile.brief_lines,
                        brief_font,
                        theme.muted,
                        tile.brief_m,
                    )
            ry += row_h + col_gap

    return _PlannedBlock(height=total_h, draw=_draw)


def _plan_copy_cards_block(
    measure_draw: ImageDraw.ImageDraw,
    theme: _LayoutTheme,
    section_num: str,
    copy_cards: Sequence[_CopyCard],
) -> _PlannedBlock:
    """规划最多 5-8 节自动换行不截断中文文案卡片区块。"""
    badge_font = _get_font(22, bold=True)
    sec_title_font = _get_font(42, bold=True)
    sec_sub_font = _get_font(26, bold=False)
    card_title_font = _get_font(38, bold=True)
    card_body_font = _get_font(34, bold=False)

    inner_w = _CARD_WIDTH - 80
    card_gap = 24
    prepared: list[tuple[list[str], tuple[int, int, int, int], list[str], tuple[int, int, int, int], int]] = []
    cards_total_h = 0
    for card in copy_cards:
        t_lines = _wrap_text_pixels(measure_draw, card.title, card_title_font, inner_w)
        t_m = _measure_lines_block(measure_draw, t_lines, card_title_font, line_spacing=10)
        b_lines = _wrap_text_pixels(measure_draw, card.body, card_body_font, inner_w)
        b_m = _measure_lines_block(measure_draw, b_lines, card_body_font, line_spacing=16)
        card_h = 34 + t_m[3] + 18 + 2 + 22 + b_m[3] + 38
        prepared.append((t_lines, t_m, b_lines, b_m, card_h))
        cards_total_h += card_h + card_gap

    header_h = 20 + 44 + 12 + 34 + 24
    total_h = header_h + max(0, cards_total_h - card_gap) + 36

    def _draw(canvas: Image.Image, draw: ImageDraw.ImageDraw, y0: int) -> None:
        del canvas
        hy = y0 + 20
        draw.rounded_rectangle((_PAD_X, hy, _PAD_X + 56, hy + 42), radius=12, fill=theme.accent)
        bb = draw.textbbox((0, 0), section_num, font=badge_font)
        draw.text(
            (_PAD_X + (56 - (bb[2] - bb[0])) // 2 - bb[0], hy + (42 - (bb[3] - bb[1])) // 2 - bb[1]),
            section_num,
            font=badge_font,
            fill=theme.accent_text,
        )
        tb = draw.textbbox((0, 0), "商品详细资料档案", font=sec_title_font)
        draw.text((_PAD_X + 72 - tb[0], hy + (42 - (tb[3] - tb[1])) // 2 - tb[1]), "商品详细资料档案", font=sec_title_font, fill=theme.text)
        sb = draw.textbbox((0, 0), "依据商品实填信息结构化排版 · 全文自动换行完整呈现", font=sec_sub_font)
        draw.text((_PAD_X - sb[0], hy + 56 - sb[1]), "依据商品实填信息结构化排版 · 全文自动换行完整呈现", font=sec_sub_font, fill=theme.muted)

        cy = y0 + header_h
        for idx, (t_lines, t_m, b_lines, b_m, card_h) in enumerate(prepared):
            bg_col = theme.panel if idx % 2 == 0 else theme.card
            draw.rounded_rectangle(
                (_PAD_X, cy, _PAD_X + _CARD_WIDTH - 1, cy + card_h - 1),
                radius=20,
                fill=bg_col,
                outline=theme.border,
                width=2,
            )
            draw.rounded_rectangle((_PAD_X + 40, cy + 36, _PAD_X + 48, cy + 36 + max(28, t_m[3] - 4)), radius=4, fill=theme.accent)
            _draw_wrapped_lines(draw, (_PAD_X + 64, cy + 34), t_lines, card_title_font, theme.accent, t_m)
            rule_y = cy + 34 + t_m[3] + 18
            draw.line((_PAD_X + 40, rule_y, _PAD_X + _CARD_WIDTH - 40, rule_y), fill=theme.border, width=2)
            _draw_wrapped_lines(draw, (_PAD_X + 40, rule_y + 24), b_lines, card_body_font, theme.text, b_m)
            cy += card_h + card_gap

    return _PlannedBlock(height=total_h, draw=_draw)


def _plan_footer_block(measure_draw: ImageDraw.ImageDraw, theme: _LayoutTheme, review_text: str) -> _PlannedBlock:
    """规划自适应高度的核验页脚区块，确保底部声明与复核文字完整不裁剪。"""
    pill_font = _get_font(22, bold=True)
    title_font = _get_font(42, bold=True)
    body_font = _get_font(30, bold=False)
    note_font = _get_font(24, bold=False)

    t_lines = _wrap_text_pixels(measure_draw, theme.footer_title, title_font, _CARD_WIDTH)
    t_m = _measure_lines_block(measure_draw, t_lines, title_font, line_spacing=10)
    b_lines = _wrap_text_pixels(measure_draw, review_text, body_font, _CARD_WIDTH)
    b_m = _measure_lines_block(measure_draw, b_lines, body_font, line_spacing=14)
    n_lines = _wrap_text_pixels(measure_draw, f"{theme.footer_note} · {_CANVAS_WIDTH}×auto", note_font, _CARD_WIDTH)
    n_m = _measure_lines_block(measure_draw, n_lines, note_font, line_spacing=8)

    pill_w, _ = _measure_text_px(measure_draw, "发布前人工核验提示", pill_font)
    pill_box_w = pill_w + 32
    y_title = 44 + 42 + 24
    y_body = y_title + t_m[3] + 20
    y_note = y_body + b_m[3] + 22
    total_h = y_note + n_m[3] + 56

    def _draw(canvas: Image.Image, draw: ImageDraw.ImageDraw, y0: int) -> None:
        del canvas
        draw.rectangle((0, y0, _CANVAS_WIDTH - 1, y0 + total_h - 1), fill=theme.panel)
        draw.rectangle((0, y0, _CANVAS_WIDTH - 1, y0 + 5), fill=theme.accent)
        draw.rounded_rectangle((_PAD_X, y0 + 44, _PAD_X + pill_box_w, y0 + 44 + 42), radius=21, fill=theme.accent)
        pb = draw.textbbox((0, 0), "发布前人工核验提示", font=pill_font)
        draw.text(
            (_PAD_X + 16 - pb[0], y0 + 44 + (42 - (pb[3] - pb[1])) // 2 - pb[1]),
            "发布前人工核验提示",
            font=pill_font,
            fill=theme.accent_text,
        )
        _draw_wrapped_lines(draw, (_PAD_X, y0 + y_title), t_lines, title_font, theme.accent, t_m)
        _draw_wrapped_lines(draw, (_PAD_X, y0 + y_body), b_lines, body_font, theme.text, b_m)
        _draw_wrapped_lines(draw, (_PAD_X, y0 + y_note), n_lines, note_font, theme.muted, n_m)

    return _PlannedBlock(height=total_h, draw=_draw)


def compose_ecommerce_long_image(
    req: EcommerceLongImageRequest | Mapping[str, Any] | None = None,
    **kwargs: Any,
) -> dict[str, Any]:
    """纯 CPU 拼合微信暗金 / 小红书暖粉 1080×auto 电商真超长详情图（PNG）。"""
    parsed = _coerce_request(EcommerceLongImageRequest, req, kwargs)
    theme = _THEMES[parsed.layout]
    font_path = _resolve_verified_cjk_font(bold=False)

    ordered_main = _order_grid_items(
        parsed.main_images, theme.main_order, _DEFAULT_MAIN_VARIANTS, "主图", parsed.max_main_images
    )
    ordered_detail = _order_grid_items(
        parsed.detail_images, theme.detail_order, _DEFAULT_DETAIL_VARIANTS, "详情页", parsed.max_detail_images
    )
    hero_path = _resolve_hero_path(parsed, ordered_main, ordered_detail)
    copy_cards, review_text = _prepare_copy_cards(parsed, ordered_main, ordered_detail)

    cleanup_images: list[Image.Image] = []
    probe_canvas = Image.new("RGB", (64, 64), theme.background)
    measure_draw = ImageDraw.Draw(probe_canvas)
    try:
        blocks: list[_PlannedBlock] = [
            _plan_header_hero_block(
                measure_draw, parsed, theme, hero_path, len(ordered_main), len(ordered_detail), cleanup_images
            )
        ]
        sec_idx = 1
        main_block = _plan_grid_block(
            measure_draw,
            theme,
            f"{sec_idx:02d}",
            "多视角商品主图",
            f"共 {len(ordered_main)} 张 · 差异化机位、构图与展示目的",
            ordered_main,
            img_height=448,
            min_ratio_keep=0.88,
            max_ratio_keep=1.15,
            cleanup_images=cleanup_images,
        )
        if main_block is not None:
            blocks.append(main_block)
            sec_idx += 1

        detail_block = _plan_grid_block(
            measure_draw,
            theme,
            f"{sec_idx:02d}",
            "商品详情与视觉说明",
            f"共 {len(ordered_detail)} 张 · 材质、结构、尺度与场景分模块展开",
            ordered_detail,
            img_height=597,
            min_ratio_keep=0.68,
            max_ratio_keep=0.82,
            cleanup_images=cleanup_images,
        )
        if detail_block is not None:
            blocks.append(detail_block)
            sec_idx += 1

        blocks.append(_plan_copy_cards_block(measure_draw, theme, f"{sec_idx:02d}", copy_cards))
        blocks.append(_plan_footer_block(measure_draw, theme, review_text))

        total_height = sum(b.height for b in blocks)
        if total_height <= 0 or total_height > _MAX_LONG_HEIGHT:
            raise MediaWorkerError(
                f"电商超长图计算高度异常或超限 ({total_height}px > {_MAX_LONG_HEIGHT}px)",
                status_code=400,
                error_code="COMMERCE_LONG_IMAGE_INVALID",
            )

        out_p = ensure_output_parent(parsed.output_path)
        # 内存分析：单幅 1080×auto（常见 4000~14000px）RGB 画布约占 13~45MB；超 100MB 时需控制并发并在退出前即时销毁图像句柄
        canvas = Image.new("RGB", (_CANVAS_WIDTH, total_height), theme.background)
        try:
            draw = ImageDraw.Draw(canvas)
            y_cursor = 0
            for block in blocks:
                block.draw(canvas, draw, y_cursor)
                y_cursor += block.height
            canvas.save(out_p, format="PNG", compress_level=6)
        finally:
            canvas.close()
    finally:
        probe_canvas.close()
        for im in cleanup_images:
            try:
                im.close()
            except Exception:
                pass

    return {
        "output_path": str(out_p),
        "layout": parsed.layout,
        "theme_name": theme.theme_name,
        "width": _CANVAS_WIDTH,
        "height": total_height,
        "delivery_aspect": "ultra-long",
        "delivery_format": f"{_CANVAS_WIDTH}x{total_height}",
        "font_path": font_path,
        "main_count": len(ordered_main),
        "detail_count": len(ordered_detail),
        "copy_section_count": len(copy_cards),
        "sections_rendered": [c.title for c in copy_cards],
        "mime": "image/png",
        "size_bytes": os.path.getsize(out_p),
    }


__all__ = [
    "EcommerceCopySection",
    "EcommerceDeliveryPadRequest",
    "EcommerceImageAsset",
    "EcommerceLongImageRequest",
    "compose_ecommerce_long_image",
    "pad_ecommerce_delivery",
]
