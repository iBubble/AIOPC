"""Pytest 共享夹具：动态合成真实测试音视频、九宫格图与静态人像素材。"""

from __future__ import annotations

import wave
from pathlib import Path
from typing import Any

import numpy as np
import pytest
from fastapi.testclient import TestClient
from PIL import Image, ImageDraw

from src.app import app
from src.probe import run_ffmpeg

TEST_TOKEN = "test-internal-media-token-2026"


def write_wav_pcm16(path: Path, samples_f32: np.ndarray, sample_rate: int = 16000) -> Path:
    """将 float32 单声道数组（-1~1）写入标准 16-bit PCM WAV 文件。"""
    clipped = np.clip(samples_f32, -1.0, 1.0)
    pcm = (clipped * 32767.0).astype(np.int16)
    with wave.open(str(path), "wb") as wf:
        wf.setnchannels(1)
        wf.setsampwidth(2)
        wf.setframerate(sample_rate)
        wf.writeframes(pcm.tobytes())
    return path


def make_color_video_with_audio(
    out_mp4: Path,
    color: str,
    duration_sec: float = 2.0,
    size: str = "640x360",
    fps: int = 24,
    tone_hz: int = 440,
) -> Path:
    """使用 FFmpeg 合成带明确画幅颜色与正弦音轨的真实 H.264+AAC MP4 文件。"""
    run_ffmpeg(
        [
            "-f",
            "lavfi",
            "-i",
            f"color=c={color}:s={size}:r={fps}:d={duration_sec}",
            "-f",
            "lavfi",
            "-i",
            f"sine=frequency={tone_hz}:sample_rate=44100:duration={duration_sec}",
            "-c:v",
            "libx264",
            "-preset",
            "ultrafast",
            "-pix_fmt",
            "yuv420p",
            "-c:a",
            "aac",
            "-b:a",
            "128k",
            "-shortest",
            str(out_mp4),
        ]
    )
    return out_mp4


@pytest.fixture()
def client(monkeypatch: pytest.MonkeyPatch) -> TestClient:
    """注入测试内部鉴权令牌并返回 FastAPI TestClient。"""
    monkeypatch.setenv("INTERNAL_MEDIA_TOKEN", TEST_TOKEN)
    # 测试默认指向未监听端口验证 RMBG 不可达时优雅降级
    monkeypatch.setenv("SRVOR_SUBTITLE_URL", "http://127.0.0.1:19999")
    return TestClient(app)


@pytest.fixture()
def auth_headers() -> dict[str, str]:
    """返回携带合法内部令牌的请求头。"""
    return {"X-Internal-Token": TEST_TOKEN}


@pytest.fixture(scope="session")
def sample_assets(tmp_path_factory: pytest.TempPathFactory) -> dict[str, Any]:
    """一次生成可供全套用例复用的真实音视频与图片素材，加快测试执行。"""
    root = tmp_path_factory.mktemp("opc_media_samples")

    clip_a = make_color_video_with_audio(root / "clip_a.mp4", "0x204080", duration_sec=2.0, size="640x360", tone_hz=440)
    clip_b = make_color_video_with_audio(root / "clip_b.mp4", "0xD05020", duration_sec=2.0, size="640x360", tone_hz=660)

    # 拼出一段 2 场景突变视频用于换镜切点检测（2.0s 处发生显著颜色与亮度跳变）
    scene_video = root / "two_scenes.mp4"
    run_ffmpeg(
        [
            "-f",
            "lavfi",
            "-i",
            "color=c=0x101830:s=320x180:r=24:d=1.8",
            "-f",
            "lavfi",
            "-i",
            "color=c=0xF5E6C8:s=320x180:r=24:d=1.8",
            "-filter_complex",
            "[0:v][1:v]concat=n=2:v=1:a=0[v]",
            "-map",
            "[v]",
            "-c:v",
            "libx264",
            "-preset",
            "ultrafast",
            "-pix_fmt",
            "yuv420p",
            str(scene_video),
        ]
    )

    # 构造 9 宫格分镜图（每格不同纯色 + 左上角高亮白色镜号块）
    grid_img = root / "grid_3x3.png"
    canvas = Image.new("RGB", (900, 600), (255, 255, 255))
    draw = ImageDraw.Draw(canvas)
    colors = [(40, 80, 140), (140, 60, 80), (50, 130, 90), (160, 120, 40), (90, 70, 150), (40, 130, 150), (150, 90, 60), (70, 110, 80), (120, 60, 130)]
    for r in range(3):
        for c in range(3):
            x0, y0 = c * 300, r * 200
            draw.rectangle((x0, y0, x0 + 299, y0 + 199), fill=colors[r * 3 + c])
            draw.rectangle((x0 + 10, y0 + 10, x0 + 48, y0 + 38), fill=(255, 255, 255))
    canvas.save(grid_img, format="PNG")

    # 构造静态人像测试图（含背景与中央人物剪影）
    portrait = root / "portrait.png"
    p_img = Image.new("RGB", (720, 480), (34, 42, 62))
    p_draw = ImageDraw.Draw(p_img)
    p_draw.ellipse((280, 70, 440, 230), fill=(235, 198, 175))
    p_draw.rounded_rectangle((220, 230, 500, 480), radius=48, fill=(85, 115, 185))
    p_img.save(portrait, format="PNG")

    # 构造 6 秒带中间静音段的长音频（用于定长/静音切分及不露脸对齐）
    sr = 16000
    t_seg = np.linspace(0, 2.0, sr * 2, endpoint=False)
    speech1 = 0.5 * np.sin(2 * np.pi * 440 * t_seg)
    silence = np.zeros(int(sr * 0.8), dtype=np.float32)
    speech2 = 0.5 * np.sin(2 * np.pi * 587 * t_seg)
    long_wav = write_wav_pcm16(root / "long_speech.wav", np.concatenate([speech1, silence, speech2]), sr)

    # 构造带丰富伪随机多频脉冲的参考音轨与精准延迟 +350ms 的机位音轨
    rng = np.random.default_rng(2026)
    base_sig = np.zeros(sr * 4, dtype=np.float32)
    burst = rng.standard_normal(int(sr * 1.2)).astype(np.float32) * 0.4
    base_sig[int(sr * 0.6) : int(sr * 0.6) + burst.size] = burst
    delay_samples = int(sr * 0.350)  # +350ms
    delayed_sig = np.concatenate([np.zeros(delay_samples, dtype=np.float32), base_sig])[: sr * 4]
    ref_wav = write_wav_pcm16(root / "sync_ref.wav", base_sig, sr)
    tgt_wav = write_wav_pcm16(root / "sync_tgt_plus350ms.wav", delayed_sig, sr)

    return {
        "root": root,
        "clip_a": str(clip_a),
        "clip_b": str(clip_b),
        "scene_video": str(scene_video),
        "grid_img": str(grid_img),
        "portrait": str(portrait),
        "long_wav": str(long_wav),
        "ref_wav": str(ref_wav),
        "tgt_wav": str(tgt_wav),
    }
