"""SRVOR 字幕侧车 /v1/image/rmbg 人物前景抠像客户端（带重试与优雅降级）。"""

from __future__ import annotations

import io
import time
from dataclasses import dataclass

import httpx
import numpy as np
from PIL import Image

from src.config import load_settings


@dataclass
class RmbgResult:
    """前景抠像结果，不可达或无效透明通道时自动降级。"""

    applied: bool
    foreground: Image.Image | None
    reason: str
    elapsed_ms: int = 0


def _validate_alpha_foreground(img: Image.Image, target_size: tuple[int, int]) -> Image.Image | None:
    """验证返回图像包含有效人物透明遮罩，并缩放到目标画布尺寸。"""
    rgba = img.convert("RGBA")
    if rgba.size != target_size:
        rgba = rgba.resize(target_size, Image.Resampling.LANCZOS)
    alpha = np.array(rgba.getchannel("A"), dtype=np.uint8)
    fg_ratio = float((alpha > 32).mean())
    # 全透明或全不透明均说明未返回可用透明抠像前景
    if fg_ratio < 0.02 or fg_ratio > 0.96:
        return None
    return rgba


def fetch_foreground_mask(
    frame_image: Image.Image,
    target_size: tuple[int, int],
    endpoint_override: str | None = None,
    max_retries: int = 2,
) -> RmbgResult:
    """调用 SRVOR_SUBTITLE_URL/v1/image/rmbg 提取人物前景透明层。

    遵循指数退避重试，发生连接拒绝、超时或非透明输出时安全优雅降级。
    """
    settings = load_settings()
    base_url = (endpoint_override or settings.srvor_subtitle_url).rstrip("/")
    if not base_url:
        return RmbgResult(applied=False, foreground=None, reason="未配置 SRVOR_SUBTITLE_URL")

    url = base_url if base_url.endswith("/v1/image/rmbg") else f"{base_url}/v1/image/rmbg"
    buf = io.BytesIO()
    frame_image.convert("RGB").save(buf, format="PNG")
    png_bytes = buf.getvalue()

    t0 = time.monotonic()
    last_reason = "未知错误"
    for attempt in range(max_retries + 1):
        try:
            with httpx.Client(timeout=settings.rmbg_timeout_sec) as client:
                resp = client.post(
                    url,
                    files={"image": ("frame.png", png_bytes, "image/png")},
                    data={"bg_color": "transparent"},
                )
            if resp.status_code == 200 and resp.headers.get("content-type", "").startswith("image/"):
                raw_img = Image.open(io.BytesIO(resp.content))
                fg = _validate_alpha_foreground(raw_img, target_size)
                elapsed = int((time.monotonic() - t0) * 1000)
                if fg is not None:
                    return RmbgResult(applied=True, foreground=fg, reason="ok", elapsed_ms=elapsed)
                return RmbgResult(
                    applied=False,
                    foreground=None,
                    reason="RMBG 返回图像缺少有效透明前景通道，已优雅降级",
                    elapsed_ms=elapsed,
                )
            last_reason = f"RMBG 响应异常 HTTP {resp.status_code}"
            if resp.status_code < 500:
                break
        except httpx.ConnectError:
            last_reason = f"RMBG 服务不可达 ({url})，已优雅降级"
            break
        except Exception as exc:
            last_reason = f"RMBG 调用失败: {exc.__class__.__name__}"

        if attempt < max_retries:
            time.sleep(0.25 * (2**attempt))

    elapsed = int((time.monotonic() - t0) * 1000)
    return RmbgResult(applied=False, foreground=None, reason=last_reason, elapsed_ms=elapsed)
