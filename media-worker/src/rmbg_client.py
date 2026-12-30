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


def _post_rmbg_image(
    client: httpx.Client, url: str, png_bytes: bytes, bg_color: str
) -> tuple[int, Image.Image | None, str]:
    """向 /v1/image/rmbg 发送单次抠像请求并解析返回图像。"""
    resp = client.post(
        url,
        files={"image": ("frame.png", png_bytes, "image/png")},
        data={"bg_color": bg_color},
    )
    if resp.status_code == 200 and resp.headers.get("content-type", "").startswith("image/"):
        return 200, Image.open(io.BytesIO(resp.content)), "ok"
    return resp.status_code, None, f"RMBG 响应异常 HTTP {resp.status_code}"


def _fetch_dual_bg_alpha(
    client: httpx.Client, url: str, png_bytes: bytes, target_size: tuple[int, int]
) -> Image.Image | None:
    """兼容仅支持 #RRGGBB 的服务：依次请求 #000000 与 #FFFFFF 背景无损还原 RGBA Alpha。"""
    st_b, img_b, _ = _post_rmbg_image(client, url, png_bytes, "#000000")
    if st_b != 200 or img_b is None:
        return None
    st_w, img_w, _ = _post_rmbg_image(client, url, png_bytes, "#FFFFFF")
    if st_w != 200 or img_w is None:
        return None
    rgb_b = img_b.convert("RGB")
    rgb_w = img_w.convert("RGB")
    if rgb_w.size != rgb_b.size:
        rgb_w = rgb_w.resize(rgb_b.size, Image.Resampling.LANCZOS)
    arr_b = np.asarray(rgb_b, dtype=np.float32)
    arr_w = np.asarray(rgb_w, dtype=np.float32)
    alpha = np.clip(1.0 - np.mean(arr_w - arr_b, axis=2) / 255.0, 0.0, 1.0)
    fg_rgb = np.where(
        alpha[..., None] > 1e-3,
        np.clip(arr_b / np.maximum(alpha[..., None], 1e-3), 0.0, 255.0),
        0.0,
    )
    rgba = np.dstack([fg_rgb, alpha * 255.0]).round().clip(0, 255).astype(np.uint8)
    return _validate_alpha_foreground(Image.fromarray(rgba, mode="RGBA"), target_size)


def fetch_foreground_mask(
    frame_image: Image.Image,
    target_size: tuple[int, int],
    endpoint_override: str | None = None,
    max_retries: int = 2,
) -> RmbgResult:
    """调用 SRVOR_SUBTITLE_URL/v1/image/rmbg 提取人物前景透明层。

    优先请求 bg_color="transparent"；遇 HTTP 400/422 时自动改用 #000000/#FFFFFF 双纯色无损还原 RGBA。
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
                status, raw_img, msg = _post_rmbg_image(client, url, png_bytes, "transparent")
                if status == 200 and raw_img is not None:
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
                if status in (400, 422):
                    fg = _fetch_dual_bg_alpha(client, url, png_bytes, target_size)
                    elapsed = int((time.monotonic() - t0) * 1000)
                    if fg is not None:
                        return RmbgResult(applied=True, foreground=fg, reason="ok_dual_bg", elapsed_ms=elapsed)
                    last_reason = "RMBG 双纯色背景还原缺少有效透明前景通道，已优雅降级"
                    break
                last_reason = msg
                if status < 500:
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
