"""数据驱动动效模板渲染总调度引擎：统一分发 4 大引擎与 6 套经典预设，输出 H.264+AAC MP4。"""

from __future__ import annotations

import subprocess
import tempfile
from pathlib import Path
from typing import Any

from PIL import Image, ImageOps

from src.chromium_motion import render_chromium_motion_video
from src.config import MediaWorkerError, load_settings
from src.media_env import resolve_ffmpeg
from src.probe import ensure_input_file, ensure_output_parent, probe_media, run_ffmpeg
from src.rmbg_client import RmbgResult, fetch_foreground_mask
from src.templates.draw_utils import resolve_best_cjk_font
from src.templates.glass_orbit import render_glass_orbit_video
from src.templates.infographic import render_infographic_video
from src.templates.overlays import render_overlay_frame
from src.templates.presets import resolve_template_spec
from src.translate_ops import render_translate_zh


def _even(v: int) -> int:
    return max(2, int(round(v / 2.0)) * 2)


def _prepare_static_bg(image_path: str, width: int, height: int, dst_png: Path) -> Image.Image:
    """将静态人像图等比铺满目标画布并落盘，供 FFmpeg 循环与 RMBG 共用。"""
    ensure_input_file(image_path, "静态人像图")
    with Image.open(image_path) as raw:
        img = ImageOps.exif_transpose(raw).convert("RGB")
        fitted = ImageOps.fit(img, (width, height), method=Image.Resampling.LANCZOS)
        fitted.save(dst_png, format="PNG")
        return fitted


def _extract_first_frame_for_rmbg(video_path: str, width: int, height: int) -> Image.Image | None:
    """从源视频抽取首帧用于开场压头大字 RMBG 人物抠像。"""
    with tempfile.NamedTemporaryFile(suffix=".png", delete=False) as tmp:
        tmp_png = Path(tmp.name)
    try:
        try:
            run_ffmpeg(["-ss", "0.1", "-i", video_path, "-frames:v", "1", str(tmp_png)])
        except MediaWorkerError:
            run_ffmpeg(["-i", video_path, "-frames:v", "1", str(tmp_png)])
        with Image.open(tmp_png) as img:
            return ImageOps.pad(img.convert("RGB"), (width, height), method=Image.Resampling.LANCZOS, color=(0, 0, 0))
    except Exception:
        return None
    finally:
        tmp_png.unlink(missing_ok=True)


def _render_pillow_overlay_legacy(
    template_id: str,
    preset: dict[str, Any],
    output_path: str,
    video_path: str | None,
    image_path: str | None,
    audio_path: str | None,
    width: int | None,
    height: int | None,
    fps: float | None,
    duration_sec: float | None,
    enable_rmbg: bool,
    rmbg_endpoint: str | None,
    cfg: dict[str, Any],
    crf: int,
) -> dict[str, Any]:
    """渲染兼容基线 Pillow 叠层模板（talking_notes/knowledge_blue_card/beauty_fast/minimal_subtitle/cinema_margin）。"""
    out = ensure_output_parent(output_path)
    tmp_files: list[Path] = []
    has_orig_audio = False
    audio_dur = 0.0
    if audio_path:
        a_meta = probe_media(audio_path)
        if not a_meta["has_audio"]:
            raise MediaWorkerError("audio_path 不含有效音频流", status_code=400)
        audio_dur = float(a_meta["duration_sec"] or 0.0)

    try:
        if video_path:
            v_meta = probe_media(video_path)
            if not v_meta["has_video"]:
                raise MediaWorkerError("video_path 不含有效视频流", status_code=400)
            out_w = _even(width or int(v_meta["width"] or 1280))
            out_h = _even(height or int(v_meta["height"] or 720))
            out_fps = float(fps or v_meta["fps"] or 24.0)
            base_dur = float(v_meta["duration_sec"] or 3.0)
            final_dur = float(duration_sec or (min(base_dur, audio_dur) if audio_dur > 0 else base_dur))
            has_orig_audio = bool(v_meta["has_audio"])
            bg_inputs = ["-i", video_path]
            rmbg_frame = _extract_first_frame_for_rmbg(video_path, out_w, out_h) if enable_rmbg else None
        else:
            assert image_path is not None
            img_meta = probe_media(image_path)
            default_w = 1280 if img_meta["width"] >= img_meta["height"] else 720
            default_h = 720 if img_meta["width"] >= img_meta["height"] else 1280
            out_w = _even(width or default_w)
            out_h = _even(height or default_h)
            out_fps = float(fps or 24.0)
            final_dur = float(duration_sec or (audio_dur if audio_dur > 0 else 3.0))
            with tempfile.NamedTemporaryFile(suffix=".png", delete=False) as tmp_bg:
                bg_png = Path(tmp_bg.name)
            tmp_files.append(bg_png)
            rmbg_frame = _prepare_static_bg(image_path, out_w, out_h, bg_png)
            bg_inputs = ["-loop", "1", "-framerate", f"{out_fps:.3f}", "-t", f"{final_dur:.4f}", "-i", str(bg_png)]

        out_fps = max(10.0, min(60.0, out_fps))
        final_dur = max(0.5, final_dur)
        total_frames = max(1, int(round(final_dur * out_fps)))
        if enable_rmbg and preset.get("supports_rmbg") and rmbg_frame is not None:
            rmbg_res = fetch_foreground_mask(rmbg_frame, (out_w, out_h), endpoint_override=rmbg_endpoint)
        else:
            rmbg_res = RmbgResult(applied=False, foreground=None, reason="模板或参数未启用 RMBG")

        ffmpeg_bin = resolve_ffmpeg()
        cmd = [ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-y", *bg_inputs]
        cmd.extend(["-f", "rawvideo", "-pix_fmt", "rgba", "-s", f"{out_w}x{out_h}", "-r", f"{out_fps:.3f}", "-i", "pipe:0"])
        if audio_path:
            cmd.extend(["-i", audio_path])
        fc = (
            f"[0:v]scale={out_w}:{out_h}:force_original_aspect_ratio=decrease,"
            f"pad={out_w}:{out_h}:(ow-iw)/2:(oh-ih)/2:black,setsar=1,fps={out_fps:.3f}[bg];"
            f"[bg][1:v]overlay=0:0:shortest=1,format=yuv420p[vout]"
        )
        cmd.extend(["-filter_complex", fc, "-map", "[vout]"])
        if audio_path:
            cmd.extend(["-map", "2:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
        elif has_orig_audio:
            cmd.extend(["-map", "0:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
        else:
            cmd.append("-an")
        cmd.extend(["-t", f"{final_dur:.4f}", "-c:v", "libx264", "-preset", "fast", "-crf", str(crf), "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(out)])

        with tempfile.NamedTemporaryFile(mode="w+b", suffix=".log", delete=False) as err_f:
            err_log = Path(err_f.name)
            tmp_files.append(err_log)
            proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=err_f)
            assert proc.stdin is not None
            try:
                for frame_i in range(total_frames):
                    t_sec = frame_i / out_fps
                    overlay = render_overlay_frame(template_id, out_w, out_h, t_sec, final_dur, cfg, foreground_mask=rmbg_res.foreground)
                    proc.stdin.write(overlay.tobytes())
            except BrokenPipeError:
                pass
            finally:
                proc.stdin.close()
            ret = proc.wait(timeout=load_settings().ffmpeg_timeout_sec)
        if ret != 0:
            raise MediaWorkerError(f"动效模板合成失败 (code={ret}): {err_log.read_text('utf-8', 'ignore')[-600:]}", status_code=500)
        return {
            "template_id": template_id,
            "template_name": preset["name"],
            "output_path": str(out),
            "rendered_frames": total_frames,
            "font_path": resolve_best_cjk_font() or "PIL_DEFAULT",
            "render_engine": "pillow_overlay",
            "rmbg": {"applied": rmbg_res.applied, "reason": rmbg_res.reason, "elapsed_ms": rmbg_res.elapsed_ms},
            "meta": {"render_engine": "pillow_overlay"},
            "media": probe_media(str(out)),
        }
    finally:
        for p in tmp_files:
            p.unlink(missing_ok=True)


def render_template_video(
    template_id: str,
    output_path: str,
    video_path: str | None = None,
    image_path: str | None = None,
    audio_path: str | None = None,
    width: int | None = None,
    height: int | None = None,
    fps: float | None = None,
    duration_sec: float | None = None,
    enable_rmbg: bool = True,
    rmbg_endpoint: str | None = None,
    config: dict[str, Any] | None = None,
    crf: int = 20,
) -> dict[str, Any]:
    """统一分发 4 大引擎与 19+6 套口播模板，输出可播放 H.264 + AAC MP4 文件。"""
    cfg = dict(config or {})
    canonical_id, preset = resolve_template_spec(
        template_id,
        renderer_override=cfg.get("renderer"),
        pack_override=cfg.get("pack"),
        scene_override=cfg.get("scene"),
        base_preset=cfg.get("base_preset"),
    )
    engine = str(preset.get("renderer") or "pillow_overlay")

    if engine == "translate-zh" or canonical_id == "translate-zh":
        res = render_translate_zh(
            output_path=output_path,
            video_path=video_path,
            image_path=image_path,
            audio_path=audio_path,
            subtitles=list(cfg.get("subtitles") or []),
            source_language=cfg.get("source_language"),
            target_language=str(cfg.get("target_language") or "zh"),
            bilingual=bool(cfg.get("bilingual", False)),
            width=width,
            height=height,
            fps=fps,
            duration_sec=duration_sec,
            crf=crf,
            config=cfg,
        )
        res["template_id"] = template_id if template_id in {"translate_zh", "translate-zh"} else canonical_id
        return res

    if engine == "glass_orbit":
        return render_glass_orbit_video(
            template_id=canonical_id,
            preset=preset,
            output_path=output_path,
            video_path=video_path,
            image_path=image_path,
            audio_path=audio_path,
            width=width,
            height=height,
            fps=fps,
            duration_sec=duration_sec,
            enable_rmbg=enable_rmbg,
            rmbg_endpoint=rmbg_endpoint,
            config=cfg,
            crf=crf,
            rmbg_fetcher=fetch_foreground_mask,
        )

    if engine == "infographic":
        return render_infographic_video(
            template_id=canonical_id,
            preset=preset,
            output_path=output_path,
            video_path=video_path,
            image_path=image_path,
            audio_path=audio_path,
            width=width,
            height=height,
            fps=fps,
            duration_sec=duration_sec,
            config=cfg,
            crf=crf,
        )

    if engine in {"chromium_motion", "liquid_glass"}:
        return render_chromium_motion_video(
            template_id=canonical_id,
            preset=preset,
            output_path=output_path,
            video_path=video_path,
            image_path=image_path,
            audio_path=audio_path,
            width=width,
            height=height,
            fps=fps,
            duration_sec=duration_sec,
            config=cfg,
            crf=crf,
        )

    return _render_pillow_overlay_legacy(
        template_id=canonical_id,
        preset=preset,
        output_path=output_path,
        video_path=video_path,
        image_path=image_path,
        audio_path=audio_path,
        width=width,
        height=height,
        fps=fps,
        duration_sec=duration_sec,
        enable_rmbg=enable_rmbg,
        rmbg_endpoint=rmbg_endpoint,
        cfg=cfg,
        crf=crf,
    )
