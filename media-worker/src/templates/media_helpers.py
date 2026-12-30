"""动效渲染公共媒体管线工具：源探针解析、静图适配、逐帧解码/编码与色板提取。"""

from __future__ import annotations

import subprocess
import tempfile
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Iterator

import numpy as np
from PIL import Image, ImageOps

from src.config import MediaWorkerError, load_settings
from src.media_env import resolve_ffmpeg
from src.probe import ensure_input_file, ensure_output_parent, probe_media, run_ffmpeg
from src.templates.draw_utils import parse_rgba


def even_dim(v: int) -> int:
    """将画布宽高规整为 >=2 的偶数像素。"""
    return max(2, int(round(v / 2.0)) * 2)


@dataclass
class PreparedMediaSource:
    """统一标准化后的渲染源参数与几何信息。"""

    out_path: Path
    out_w: int
    out_h: int
    out_fps: float
    duration_sec: float
    total_frames: int
    video_path: str | None
    image_path: str | None
    audio_path: str | None
    src_w: int
    src_h: int
    has_orig_audio: bool
    static_image: Image.Image | None


def prepare_media_source(
    output_path: str,
    video_path: str | None = None,
    image_path: str | None = None,
    audio_path: str | None = None,
    width: int | None = None,
    height: int | None = None,
    fps: float | None = None,
    duration_sec: float | None = None,
    default_aspect: str = "16:9",
) -> PreparedMediaSource:
    """校验并计算输出宽高、帧率、时长与源画面尺寸。"""
    if not video_path and not image_path:
        raise MediaWorkerError("必须提供 video_path 或 image_path 之一作为画面底源", status_code=400)

    out_p = ensure_output_parent(output_path)
    audio_dur = 0.0
    if audio_path:
        a_meta = probe_media(audio_path)
        if not a_meta["has_audio"]:
            raise MediaWorkerError("audio_path 不含有效音频流", status_code=400)
        audio_dur = float(a_meta["duration_sec"] or 0.0)

    if video_path:
        v_meta = probe_media(video_path)
        if not v_meta["has_video"]:
            raise MediaWorkerError("video_path 不含有效视频流", status_code=400)
        src_w = int(v_meta["width"] or 1280)
        src_h = int(v_meta["height"] or 720)
        out_w = even_dim(width or src_w)
        out_h = even_dim(height or src_h)
        out_fps = float(fps or v_meta["fps"] or 24.0)
        base_dur = float(v_meta["duration_sec"] or 3.0)
        final_dur = float(duration_sec or (min(base_dur, audio_dur) if audio_dur > 0 else base_dur))
        has_orig_audio = bool(v_meta["has_audio"])
        static_img: Image.Image | None = None
    else:
        assert image_path is not None
        ensure_input_file(image_path, "静态人像图")
        with Image.open(image_path) as raw:
            static_img = ImageOps.exif_transpose(raw).convert("RGB")
        src_w, src_h = static_img.size
        if default_aspect == "9:16":
            def_w, def_h = (720, 1280)
        elif src_w >= src_h:
            def_w, def_h = (1280, 720)
        else:
            def_w, def_h = (720, 1280)
        out_w = even_dim(width or def_w)
        out_h = even_dim(height or def_h)
        out_fps = float(fps or 24.0)
        final_dur = float(duration_sec or (audio_dur if audio_dur > 0 else 3.0))
        has_orig_audio = False

    out_fps = max(10.0, min(60.0, out_fps))
    final_dur = max(0.5, final_dur)
    total_frames = max(1, int(round(final_dur * out_fps)))
    return PreparedMediaSource(
        out_path=out_p,
        out_w=out_w,
        out_h=out_h,
        out_fps=out_fps,
        duration_sec=final_dur,
        total_frames=total_frames,
        video_path=video_path,
        image_path=image_path,
        audio_path=audio_path,
        src_w=src_w,
        src_h=src_h,
        has_orig_audio=has_orig_audio,
        static_image=static_img,
    )


def _apply_extract_fit(raw_rgb: Image.Image, target_w: int, target_h: int, fit_mode: str) -> Image.Image:
    """按目标舞台模式适配抽帧尺寸（contain_blur 对齐玻璃星轨模糊背景；contain_pad 对齐黑边填充）。"""
    rgb = raw_rgb.convert("RGB")
    if fit_mode == "contain_blur":
        from src.templates.glass_orbit_sdf import compose_blurred_stage

        staged = compose_blurred_stage(np.asarray(rgb, dtype=np.uint8), target_w, target_h)
        return Image.fromarray(staged, mode="RGB")
    if fit_mode == "contain_pad":
        return ImageOps.pad(rgb, (target_w, target_h), method=Image.Resampling.LANCZOS, color=(0, 0, 0))
    return ImageOps.fit(rgb, (target_w, target_h), method=Image.Resampling.LANCZOS)


def extract_first_frame_rgb(
    src: PreparedMediaSource, target_w: int, target_h: int, fit_mode: str = "cover"
) -> Image.Image | None:
    """抽取输入视频首帧或缩放静态人像图至目标画布尺寸。"""
    if src.static_image is not None:
        return _apply_extract_fit(src.static_image, target_w, target_h, fit_mode)
    if not src.video_path:
        return None
    with tempfile.NamedTemporaryFile(suffix=".png", delete=False) as tmp:
        tmp_png = Path(tmp.name)
    try:
        try:
            run_ffmpeg(["-i", src.video_path, "-frames:v", "1", str(tmp_png)])
        except MediaWorkerError:
            run_ffmpeg(["-ss", "0.1", "-i", src.video_path, "-frames:v", "1", str(tmp_png)])
        if not tmp_png.is_file() or tmp_png.stat().st_size == 0:
            run_ffmpeg(["-ss", "0.1", "-i", src.video_path, "-frames:v", "1", str(tmp_png)])
        with Image.open(tmp_png) as img:
            return _apply_extract_fit(img, target_w, target_h, fit_mode)
    except Exception:
        return None
    finally:
        tmp_png.unlink(missing_ok=True)


def iter_decoded_video_frames(
    video_path: str, width: int, height: int, fps: float, total_frames: int, fit_mode: str = "contain"
) -> Iterator[np.ndarray]:
    """流式通过 FFmpeg 解码源视频为目标尺寸 uint8 RGB 数组。"""
    ffmpeg_bin = resolve_ffmpeg()
    dec_w, dec_h = width, height
    if fit_mode == "cover":
        vf = f"scale={width}:{height}:force_original_aspect_ratio=increase,crop={width}:{height},setsar=1,fps={fps:.3f}"
    elif fit_mode == "keep_aspect":
        v_meta = probe_media(video_path)
        sw = max(2, int(v_meta["width"] or width))
        sh = max(2, int(v_meta["height"] or height))
        sc = min(1.0, max(width, height) / max(sw, sh))
        dec_w, dec_h = even_dim(int(round(sw * sc))), even_dim(int(round(sh * sc)))
        vf = f"scale={dec_w}:{dec_h},setsar=1,fps={fps:.3f}"
    else:
        vf = (
            f"scale={width}:{height}:force_original_aspect_ratio=decrease,"
            f"pad={width}:{height}:(ow-iw)/2:(oh-ih)/2:black,setsar=1,fps={fps:.3f}"
        )
    cmd = [
        ffmpeg_bin,
        "-hide_banner",
        "-loglevel",
        "error",
        "-i",
        video_path,
        "-an",
        "-vf",
        vf,
        "-frames:v",
        str(total_frames),
        "-pix_fmt",
        "rgb24",
        "-f",
        "rawvideo",
        "pipe:1",
    ]
    frame_bytes = dec_w * dec_h * 3
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    assert proc.stdout is not None
    last_frame: np.ndarray | None = None
    try:
        for _ in range(total_frames):
            raw = proc.stdout.read(frame_bytes)
            if len(raw) != frame_bytes:
                if last_frame is not None:
                    yield last_frame
                    continue
                break
            arr = np.frombuffer(raw, dtype=np.uint8).reshape((dec_h, dec_w, 3)).copy()
            last_frame = arr
            yield arr
    finally:
        if proc.stdout:
            proc.stdout.close()
        proc.wait(timeout=30)


def encode_rgb_pipe_to_mp4(
    src: PreparedMediaSource,
    frames_iter: Iterator[np.ndarray],
    crf: int = 20,
) -> int:
    """将 RGB24 逐帧流编码为 H.264 + AAC 标准 MP4，返回实际写入帧数。"""
    ffmpeg_bin = resolve_ffmpeg()
    cmd = [
        ffmpeg_bin,
        "-hide_banner",
        "-loglevel",
        "error",
        "-y",
        "-f",
        "rawvideo",
        "-pix_fmt",
        "rgb24",
        "-s",
        f"{src.out_w}x{src.out_h}",
        "-r",
        f"{src.out_fps:.3f}",
        "-i",
        "pipe:0",
    ]
    has_audio_map = False
    if src.audio_path:
        cmd.extend(["-i", src.audio_path, "-map", "0:v:0", "-map", "1:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
        has_audio_map = True
    elif src.video_path and src.has_orig_audio:
        cmd.extend(["-i", src.video_path, "-map", "0:v:0", "-map", "1:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
        has_audio_map = True
    else:
        cmd.extend(["-map", "0:v:0", "-an"])
    if not has_audio_map:
        pass
    cmd.extend(
        [
            "-t",
            f"{src.duration_sec:.4f}",
            "-c:v",
            "libx264",
            "-preset",
            "fast",
            "-crf",
            str(crf),
            "-pix_fmt",
            "yuv420p",
            "-movflags",
            "+faststart",
            str(src.out_path),
        ]
    )

    written = 0
    with tempfile.NamedTemporaryFile(mode="w+b", suffix=".log", delete=False) as err_f:
        err_log = Path(err_f.name)
        try:
            proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=err_f)
            assert proc.stdin is not None
            try:
                for frame in frames_iter:
                    proc.stdin.write(frame.tobytes())
                    written += 1
            except BrokenPipeError:
                pass
            finally:
                proc.stdin.close()
            ret = proc.wait(timeout=load_settings().ffmpeg_timeout_sec)
            if ret != 0:
                msg = err_log.read_text(encoding="utf-8", errors="ignore")[-800:]
                raise MediaWorkerError(f"视频编码失败 (code={ret}): {msg}", status_code=500)
        finally:
            err_log.unlink(missing_ok=True)
    return written


def resolve_palette_accent(
    preset: dict[str, Any], config: dict[str, Any], default: tuple[int, int, int, int] = (244, 114, 150, 255)
) -> tuple[int, int, int, int]:
    """合并 config.palette / render_spec.palette / preset.accent_rgba 提取最终主题强调色。"""
    pal = config.get("palette")
    if not isinstance(pal, dict):
        rs = config.get("render_spec")
        pal = rs.get("palette") if isinstance(rs, dict) else None
    if isinstance(pal, dict) and pal.get("accent"):
        return parse_rgba(pal["accent"], preset.get("accent_rgba", default))
    return tuple(preset.get("accent_rgba", default))  # type: ignore[return-value]
