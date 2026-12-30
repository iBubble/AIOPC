"""玻璃星轨与液态玻璃共用核心算法：OpenCV/NumPy 探针、真实高斯模糊扩展、SDF 折射斜角高光与光流头遮罩。"""

from __future__ import annotations

import os
from functools import lru_cache
from typing import Any

import numpy as np
from PIL import Image, ImageFilter

_cv2: Any
try:
    import cv2 as _cv2  # type: ignore
except Exception:
    _cv2 = None


def get_cv2() -> Any:
    """按环境变量开关探测 OpenCV 模块；缺失或禁用时返回 None 以触发平滑降级。"""
    if os.getenv("OPC_DISABLE_OPENCV", "").strip().lower() in {"1", "true", "yes"}:
        return None
    return _cv2


def gaussian_blur_rgb(arr: np.ndarray, sigma: float) -> np.ndarray:
    """对 uint8 RGB 数组执行高斯模糊（优先 OpenCV，缺失时回退 Pillow GaussianBlur）。"""
    if sigma <= 0.25:
        return arr
    cv2 = get_cv2()
    if cv2 is not None:
        return cv2.GaussianBlur(arr, (0, 0), float(sigma))
    pil_img = Image.fromarray(arr).filter(ImageFilter.GaussianBlur(radius=float(sigma)))
    return np.asarray(pil_img, dtype=np.uint8)


def compose_blurred_stage(frame_rgb: np.ndarray, out_w: int, out_h: int) -> np.ndarray:
    """按源画面比例铺满舞台：当存在宽高比差异时，两侧以镜像+真实高斯模糊+羽化无缝填充。"""
    fh, fw = frame_rgb.shape[:2]
    if fw == out_w and fh == out_h:
        return frame_rgb
    scale = min(out_w / max(1, fw), out_h / max(1, fh))
    cam_w = max(2, int(round(fw * scale / 2.0)) * 2)
    cam_h = max(2, int(round(fh * scale / 2.0)) * 2)
    cam_w = min(out_w, cam_w)
    cam_h = min(out_h, cam_h)
    cv2 = get_cv2()
    if cv2 is not None:
        camera = cv2.resize(frame_rgb, (cam_w, cam_h), interpolation=cv2.INTER_AREA)
    else:
        camera = np.asarray(Image.fromarray(frame_rgb).resize((cam_w, cam_h), Image.Resampling.BILINEAR), dtype=np.uint8)

    # 先构建全画幅高斯模糊环境底图（18px+ 强模糊与暗角），再居中叠放并羽化边缘
    bg_small_w, bg_small_h = max(16, out_w // 8), max(16, out_h // 8)
    if cv2 is not None:
        bg_small = cv2.resize(frame_rgb, (bg_small_w, bg_small_h), interpolation=cv2.INTER_AREA)
        bg_full = cv2.resize(gaussian_blur_rgb(bg_small, 4.5), (out_w, out_h), interpolation=cv2.INTER_LINEAR)
    else:
        bg_small = Image.fromarray(frame_rgb).resize((bg_small_w, bg_small_h), Image.Resampling.BILINEAR)
        bg_blur = bg_small.filter(ImageFilter.GaussianBlur(radius=4.5))
        bg_full = np.asarray(bg_blur.resize((out_w, out_h), Image.Resampling.BILINEAR), dtype=np.uint8)
    canvas = (bg_full.astype(np.float32) * 0.68).clip(0, 255).astype(np.uint8)

    x0 = (out_w - cam_w) // 2
    y0 = (out_h - cam_h) // 2
    feather = min(36, cam_w // 8)
    if feather > 2 and x0 > 0:
        alpha_x = np.ones((1, cam_w, 1), dtype=np.float32)
        ramp = np.linspace(0.0, 1.0, feather, dtype=np.float32)[None, :, None]
        alpha_x[:, :feather, :] = ramp
        alpha_x[:, -feather:, :] = ramp[:, ::-1, :]
        roi = canvas[y0 : y0 + cam_h, x0 : x0 + cam_w].astype(np.float32)
        blended = camera.astype(np.float32) * alpha_x + roi * (1.0 - alpha_x)
        canvas[y0 : y0 + cam_h, x0 : x0 + cam_w] = blended.clip(0, 255).astype(np.uint8)
    else:
        canvas[y0 : y0 + cam_h, x0 : x0 + cam_w] = camera
    return canvas


@lru_cache(maxsize=48)
def sdf_glass_fields(
    width: int, height: int, radius: int, accent_rgb: tuple[int, int, int]
) -> tuple[np.ndarray, np.ndarray, np.ndarray, np.ndarray, np.ndarray, np.ndarray]:
    """计算圆角矩形有向距离场（SDF）的斜角折射偏移、边缘高光与环境泛光场。"""
    w = max(8, int(width))
    h = max(8, int(height))
    r = max(2, min(int(radius), min(w, h) // 2 - 1))
    x = np.linspace(-w / 2.0, w / 2.0, w, dtype=np.float32)[None, :]
    y = np.linspace(-h / 2.0, h / 2.0, h, dtype=np.float32)[:, None]
    dx = np.abs(x) - (w / 2.0 - r)
    dy = np.abs(y) - (h / 2.0 - r)
    dist = np.hypot(np.maximum(dx, 0.0), np.maximum(dy, 0.0)) + np.minimum(np.maximum(dx, dy), 0.0) - r

    inside = np.clip(0.6 - dist, 0.0, 1.0).astype(np.float32)
    bevel = np.exp(-np.abs(dist + 3.4) / 4.7) * inside
    tint = np.clip(0.50 + 0.14 * (y / h + 0.5) - 0.12 * bevel, 0.26, 0.72).astype(np.float32)
    shade = (0.56 + 0.31 * (0.5 - y / h) + 0.13 * (0.5 - x / w)).astype(np.float32)
    rim = np.exp(-np.abs(dist + 0.4) / 1.48) * shade
    bloom = np.exp(-np.abs(dist) / 5.7) * 0.17 * shade
    shine = np.exp(-np.abs(dist + 5.0) / 2.0) * inside * (np.clip(0.5 - y / h, 0.0, 1.0) ** 2)

    fill_alpha = np.clip(inside + (1.0 - inside) * bloom, 0.0, 1.0).astype(np.float32)
    colour = np.array(accent_rgb, dtype=np.float32)
    highlight = (rim * 0.59 + bloom * 0.53)[:, :, None] * colour[None, None, :] + shine[:, :, None] * 52.0

    refract_x = np.clip(bevel * 7.0 + inside * 1.8, 0.0, 9.0) * (x / max(w / 2.0, 1.0))
    refract_y = np.clip(bevel * 7.0 + inside * 1.8, 0.0, 9.0) * (y / max(h / 2.0, 1.0))
    sample_x = refract_x + np.arange(w, dtype=np.float32)[None, :]
    sample_y = refract_y + np.arange(h, dtype=np.float32)[:, None]
    return inside, tint, fill_alpha, highlight, sample_x, sample_y


def render_sdf_frosted_plate(
    scene_rgb: np.ndarray,
    x: int,
    y: int,
    card_w: int,
    card_h: int,
    radius: int,
    accent_rgb: tuple[int, int, int],
    ink_rgb: tuple[int, int, int] = (25, 19, 23),
) -> Image.Image:
    """结合真实下采样高斯模糊背景与 SDF 折射坐标场，输出高质感毛玻璃板（RGBA）。"""
    sh, sw = scene_rgb.shape[:2]
    inside, tint, fill_alpha, highlight, sx, sy = sdf_glass_fields(card_w, card_h, radius, accent_rgb)

    pad = 16
    left = max(0, x - pad)
    top = max(0, y - pad)
    right = min(sw, x + card_w + pad)
    bottom = min(sh, y + card_h + pad)
    if left >= right or top >= bottom:
        return Image.new("RGBA", (card_w, card_h), (ink_rgb[0], ink_rgb[1], ink_rgb[2], 180))

    crop = scene_rgb[top:bottom, left:right]
    ch, cw = crop.shape[:2]
    dw, dh = max(4, (cw + 3) // 4), max(4, (ch + 3) // 4)
    cv2 = get_cv2()
    if cv2 is not None:
        small = cv2.resize(crop, (dw, dh), interpolation=cv2.INTER_AREA)
        blurred = cv2.GaussianBlur(small, (0, 0), 2.25)
        map_x = np.clip((sx + x - left) / 4.0, 0.0, float(dw - 1)).astype(np.float32)
        map_y = np.clip((sy + y - top) / 4.0, 0.0, float(dh - 1)).astype(np.float32)
        sampled = cv2.remap(blurred, map_x, map_y, cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE).astype(np.float32)
    else:
        pil_small = Image.fromarray(crop).resize((dw, dh), Image.Resampling.BILINEAR)
        blurred = np.asarray(pil_small.filter(ImageFilter.GaussianBlur(radius=2.25)), dtype=np.float32)
        ix = np.clip(np.rint((sx + x - left) / 4.0).astype(np.int32), 0, dw - 1)
        iy = np.clip(np.rint((sy + y - top) / 4.0).astype(np.int32), 0, dh - 1)
        sampled = blurred[iy, ix]

    ink = np.array(ink_rgb, dtype=np.float32)[None, None, :]
    color = sampled * (1.0 - tint[:, :, None]) + ink * tint[:, :, None] + highlight
    rgb = np.clip(color, 0.0, 255.0) * inside[:, :, None] + np.clip(highlight, 0.0, 255.0) * (1.0 - inside[:, :, None])
    rgba = np.empty((card_h, card_w, 4), dtype=np.uint8)
    rgba[:, :, :3] = np.clip(rgb, 0.0, 255.0).astype(np.uint8)
    rgba[:, :, 3] = np.clip(fill_alpha * 255.0, 0.0, 255.0).astype(np.uint8)
    return Image.fromarray(rgba, mode="RGBA")


@lru_cache(maxsize=16)
def shoulder_occlusion_mask(width: int, height: int) -> np.ndarray:
    """生成人物胸肩轮廓遮罩（float32 0~1），使 3D 星轨后半弧与后方浮卡自然绕过人物肩部背后。"""
    band_top = int(height * 0.45)
    band_h = max(16, height - band_top)
    edge = np.array(
        [
            [0.36, 0.0], [0.64, 0.0], [0.71, 0.14], [0.78, 0.25], [0.85, 0.40],
            [0.90, 0.60], [0.94, 0.85], [0.96, 1.0], [0.04, 1.0], [0.06, 0.85],
            [0.10, 0.60], [0.15, 0.40], [0.22, 0.25], [0.29, 0.14],
        ],
        dtype=np.float32,
    )
    pts = np.rint(edge * np.array([[width - 1, band_h - 1]], dtype=np.float32)).astype(np.int32)
    cv2 = get_cv2()
    if cv2 is not None:
        mask = np.zeros((band_h, width), dtype=np.uint8)
        cv2.fillPoly(mask, [pts], 255)
        blurred = cv2.GaussianBlur(mask, (11, 11), 2.15)
        return (blurred.astype(np.float32) / 255.0)[:, :, None]
    from PIL import ImageDraw

    pil_mask = Image.new("L", (width, band_h), 0)
    ImageDraw.Draw(pil_mask).polygon([(int(px), int(py)) for px, py in pts], fill=255)
    pil_mask = pil_mask.filter(ImageFilter.GaussianBlur(radius=2.5))
    return (np.asarray(pil_mask, dtype=np.float32) / 255.0)[:, :, None]


class HeadFlowTracker:
    """结合首帧 SRVOR RMBG 与 OpenCV Farneback 光流的纯 Alpha 头肩前景遮罩传播器。

    仅输出与动态舞台对齐的单通道 Alpha 遮罩用于开场文字镂空，绝不覆写人物 RGB 像素。
    """

    def __init__(self, initial_fg_rgba: Image.Image | None, width: int, height: int) -> None:
        self.width = width
        self.height = height
        self.top = 0
        self.bottom = max(16, min(height, int(round(height * 0.54))))
        self.prev_gray: np.ndarray | None = None
        self.base_fg: Image.Image | None = initial_fg_rgba
        self.alpha: np.ndarray | None = None
        self.tail_decay: np.ndarray | None = None
        self.tracking_mode = "none"
        if initial_fg_rgba is not None:
            fg = initial_fg_rgba.resize((width, height), Image.Resampling.LANCZOS) if initial_fg_rgba.size != (width, height) else initial_fg_rgba
            self.base_fg = fg
            a_full = np.asarray(fg.getchannel("A"), dtype=np.float32) / 255.0
            alpha_crop = a_full[: self.bottom, :].copy()
            fade_rows = min(16, self.bottom // 6)
            if fade_rows > 1:
                decay = np.linspace(1.0, 0.0, fade_rows, dtype=np.float32)[:, None]
                alpha_crop[-fade_rows:, :] *= decay
                self.tail_decay = decay
            self.alpha = alpha_crop
            self.tracking_mode = "rmbg_farneback_flow" if get_cv2() is not None else "rmbg_static_fallback"

    def alpha_mask_for_frame(self, frame_rgb: np.ndarray, frame_idx: int) -> np.ndarray | None:
        """返回与画布同尺寸 (height, width) 的 float32 Alpha 遮罩，下半屏恒为 0 防硬边撕裂。"""
        if self.alpha is None:
            return None
        cv2 = get_cv2()
        if cv2 is not None and frame_idx == 0:
            self.prev_gray = cv2.cvtColor(frame_rgb[: self.bottom, :], cv2.COLOR_RGB2GRAY)
        elif cv2 is not None and frame_idx > 0:
            gray = cv2.cvtColor(frame_rgb[: self.bottom, :], cv2.COLOR_RGB2GRAY)
            if self.prev_gray is not None and self.prev_gray.shape == gray.shape:
                if float(np.mean(np.abs(gray.astype(np.int16) - self.prev_gray.astype(np.int16)))) >= 0.8:
                    flow = cv2.calcOpticalFlowFarneback(
                        self.prev_gray, gray, None, 0.5, 2, 17, 3, 5, 1.1, 0
                    )
                    flow = np.clip(flow, -6.0, 6.0)
                    h_c, w_c = gray.shape
                    grid_y, grid_x = np.mgrid[0:h_c, 0:w_c].astype(np.float32)
                    warped = cv2.remap(
                        self.alpha,
                        grid_x - flow[:, :, 0],
                        grid_y - flow[:, :, 1],
                        cv2.INTER_LINEAR,
                        borderMode=cv2.BORDER_REPLICATE,
                    )
                    # 轻量时序融合平滑光流噪声，同时保留当前 alpha 连续性
                    next_alpha = np.clip(0.75 * warped + 0.25 * self.alpha, 0.0, 1.0)
                    if self.tail_decay is not None:
                        next_alpha[-len(self.tail_decay) :, :] = np.minimum(
                            next_alpha[-len(self.tail_decay) :, :], self.tail_decay
                        )
                    self.alpha = next_alpha
                    self.prev_gray = gray
            else:
                self.prev_gray = gray

        out_mask = np.zeros((self.height, self.width), dtype=np.float32)
        out_mask[: self.bottom, :] = self.alpha
        return out_mask

    def foreground_for_frame(self, frame_rgb: np.ndarray, frame_idx: int) -> Image.Image | None:
        """向后兼容封装：基于实时 Alpha 遮罩与当前真实帧 RGB 合成透明层，禁止回退静态底图。"""
        mask = self.alpha_mask_for_frame(frame_rgb, frame_idx)
        if mask is None:
            return None
        out_rgba = np.zeros((self.height, self.width, 4), dtype=np.uint8)
        out_rgba[: self.bottom, :, :3] = frame_rgb[: self.bottom, :]
        out_rgba[: self.bottom, :, 3] = np.clip(mask[: self.bottom, :] * 255.0, 0.0, 255.0).astype(np.uint8)
        return Image.fromarray(out_rgba, mode="RGBA")
