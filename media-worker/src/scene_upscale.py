"""换镜切点检测（帧间直方图与亮度差分）及 720P/1080P/4K 画质超分增强模块。"""

from __future__ import annotations

import subprocess
from pathlib import Path
from typing import Any

import numpy as np

from src.config import MediaWorkerError
from src.ffmpeg_ops import extract_video_frames
from src.media_env import resolve_cjk_font, resolve_ffmpeg
from src.probe import ensure_output_parent, probe_media, run_ffmpeg

_SHORT_EDGE_TARGETS: dict[str, int] = {
    "720p": 720,
    "1080p": 1080,
    "4k": 2160,
}

# FFmpeg 4.2.4 兼容多档 Lanczos + hqdn3d + unsharp 画质配置
_QUALITY_PROFILES: dict[tuple[str, str], tuple[str, str]] = {
    ("720p", "standard"): ("1.5:1.5:6:6", "5:5:0.8:3:3:0.4"),
    ("720p", "high"): ("1.8:1.8:6:6", "5:5:0.95:3:3:0.45"),
    ("720p", "ultra"): ("2.2:2.2:7:7", "5:5:1.10:3:3:0.50"),
    ("1080p", "standard"): ("1.6:1.6:6:6", "5:5:0.90:3:3:0.45"),
    ("1080p", "high"): ("2.0:2.0:6:6", "5:5:1.05:3:3:0.50"),
    ("1080p", "ultra"): ("2.4:2.4:7:7", "5:5:1.20:3:3:0.55"),
    ("4k", "standard"): ("2.0:2.0:7:7", "5:5:1.00:3:3:0.50"),
    ("4k", "high"): ("2.4:2.4:8:8", "5:5:1.15:3:3:0.55"),
    ("4k", "ultra"): ("2.8:2.8:9:9", "7:7:1.25:3:3:0.60"),
}


def _escape_drawtext(val: str) -> str:
    return val.replace("\\", "\\\\").replace(":", "\\:").replace("'", "\\'")


def _build_drawtext_filter(text: str, out_h: int) -> str:
    font_size = max(16, int(round(out_h * 0.032)))
    font_path = resolve_cjk_font()
    font_opt = f"fontfile='{_escape_drawtext(font_path)}':" if font_path else ""
    safe_txt = _escape_drawtext(text or "AI-OPC PREVIEW")
    return (
        f"drawtext={font_opt}text='{safe_txt}':fontsize={font_size}:"
        f"fontcolor=white@0.42:shadowcolor=black@0.45:shadowx=2:shadowy=2:"
        f"x=(w-text_w)/2:y=h-text_h-{max(18, int(out_h * 0.04))}"
    )


def _even(val: int) -> int:
    """将像素值规范为不小于 2 的偶数，满足 libx264 yuv420p 要求。"""
    return max(2, int(round(val / 2.0)) * 2)


def detect_scenes(
    input_path: str,
    threshold: float = 0.30,
    min_scene_sec: float = 0.5,
    sample_fps: float = 10.0,
) -> dict[str, Any]:
    """通过低分辨率流式逐帧直方图与亮度均值差分检测换镜候选切点。

    内存分析：单帧固定采样尺寸 160x90 RGB24（仅 43.2 KB），逐帧流式消费，
    全程峰值内存占用 < 5 MB，安全支持小时级长视频分析。
    """
    meta = probe_media(input_path)
    if not meta["has_video"]:
        raise MediaWorkerError("输入文件不含视频流，无法检测场景切点", status_code=400)

    src_fps = float(meta["fps"] or 24.0)
    duration = float(meta["duration_sec"] or 0.0)
    eff_fps = max(1.0, min(sample_fps, src_fps if src_fps > 0 else sample_fps))
    w, h = 160, 90
    frame_bytes = w * h * 3

    ffmpeg_bin = resolve_ffmpeg()
    cmd = [
        ffmpeg_bin,
        "-hide_banner",
        "-loglevel",
        "error",
        "-i",
        input_path,
        "-vf",
        f"fps={eff_fps:.4f},scale={w}:{h}:flags=fast_bilinear",
        "-f",
        "rawvideo",
        "-pix_fmt",
        "rgb24",
        "pipe:1",
    ]
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    assert proc.stdout is not None

    prev_hist: np.ndarray | None = None
    prev_luma: float | None = None
    cuts: list[dict[str, Any]] = []
    last_cut_sec = -min_scene_sec
    idx = 0
    try:
        while True:
            raw = proc.stdout.read(frame_bytes)
            if len(raw) < frame_bytes:
                break
            frame = np.frombuffer(raw, dtype=np.uint8).reshape((h, w, 3)).astype(np.float32)
            luma = 0.299 * frame[:, :, 0] + 0.587 * frame[:, :, 1] + 0.114 * frame[:, :, 2]
            mean_luma = float(luma.mean()) / 255.0
            hist, _ = np.histogram(luma, bins=32, range=(0.0, 256.0))
            hist_norm = hist.astype(np.float32) / max(1.0, float(hist.sum()))

            ts = idx / eff_fps
            if prev_hist is not None and prev_luma is not None:
                # 直方图 L1 距离范围 [0, 2]，除以 2 归一到 [0, 1]
                hist_diff = float(np.abs(hist_norm - prev_hist).sum()) * 0.5
                luma_diff = abs(mean_luma - prev_luma)
                score = round(0.7 * hist_diff + 0.3 * luma_diff, 4)
                if score >= threshold and (ts - last_cut_sec) >= min_scene_sec and ts > 0.05:
                    cuts.append(
                        {
                            "timestamp_sec": round(ts, 3),
                            "frame_index": int(round(ts * src_fps)),
                            "score": score,
                            "hist_diff": round(hist_diff, 4),
                            "luma_diff": round(luma_diff, 4),
                        }
                    )
                    last_cut_sec = ts
            prev_hist = hist_norm
            prev_luma = mean_luma
            idx += 1
    finally:
        proc.stdout.close()
        stderr_data = proc.stderr.read().decode("utf-8", errors="ignore") if proc.stderr else ""
        proc.wait(timeout=30)
        if proc.returncode != 0 and idx == 0:
            raise MediaWorkerError(f"换镜检测解码失败: {stderr_data[-400:]}", status_code=500)

    total_dur = round(max(duration, idx / eff_fps), 3)
    boundaries = [0.0] + [c["timestamp_sec"] for c in cuts] + [total_dur]
    segments = []
    for seg_i in range(len(boundaries) - 1):
        s_t, e_t = boundaries[seg_i], boundaries[seg_i + 1]
        if e_t <= s_t:
            continue
        segments.append(
            {
                "index": seg_i + 1,
                "start_sec": round(s_t, 3),
                "end_sec": round(e_t, 3),
                "duration_sec": round(e_t - s_t, 3),
                "start_frame": int(round(s_t * src_fps)),
                "end_frame": int(round(e_t * src_fps)),
            }
        )
    return {
        "duration_sec": total_dur,
        "source_fps": src_fps,
        "sample_fps": eff_fps,
        "analyzed_frames": idx,
        "threshold": threshold,
        "cuts": cuts,
        "segments": segments,
    }


def upscale_video(
    input_path: str,
    output_path: str,
    target_resolution: str = "1080p",
    denoise_strength: str | None = None,
    sharpen_params: str | None = None,
    crf: int = 18,
    preset: str = "medium",
    keyframe_enhance: bool = False,
    keep_fps: bool = True,
    keyframe_lora: str | None = None,
    keyframe_interval_sec: float | None = None,
    quality_tier: str = "standard",
    add_watermark: bool = False,
    watermark_text: str | None = None,
    preview_output_path: str | None = None,
    preview_watermark: bool = True,
    keyframe_dir: str | None = None,
) -> dict[str, Any]:
    """执行 720p/1080p/4k 短边分辨率超分、可选水印/无水印预览及 NPU5 2K 关键帧元数据生成。"""
    key = target_resolution.lower().strip()
    if key not in _SHORT_EDGE_TARGETS:
        raise MediaWorkerError(f"不支持的目标分辨率档位: {target_resolution}，支持 720p/1080p/4k", status_code=400)

    tier = (quality_tier or "standard").lower().strip()
    if tier not in {"standard", "high", "ultra"}:
        tier = "standard"

    meta = probe_media(input_path)
    if not meta["has_video"] or meta["width"] <= 0 or meta["height"] <= 0:
        raise MediaWorkerError("输入文件不含有效视频流，无法执行高清增强", status_code=400)

    src_w, src_h = int(meta["width"]), int(meta["height"])
    target_short = _SHORT_EDGE_TARGETS[key]
    if src_w <= src_h:
        out_w = _even(target_short)
        out_h = _even(int(round(src_h * (out_w / src_w))))
    else:
        out_h = _even(target_short)
        out_w = _even(int(round(src_w * (out_h / src_h))))

    prof_dn, prof_sh = _QUALITY_PROFILES[(key, tier)]
    eff_dn = (denoise_strength or "").strip() or prof_dn
    eff_sh = (sharpen_params or "").strip() or prof_sh

    out = ensure_output_parent(output_path)
    # 严格兼容 FFmpeg 4.2.4 滤镜语法：scale(lanczos) -> setsar=1 -> hqdn3d -> unsharp
    base_vf = f"scale={out_w}:{out_h}:flags=lanczos,setsar=1,hqdn3d={eff_dn},unsharp={eff_sh}"
    if not keep_fps:
        base_vf += ",fps=30"

    vf = base_vf
    watermark_applied = False
    if add_watermark:
        vf = f"{base_vf},{_build_drawtext_filter(watermark_text or 'AI-OPC 预览水印', out_h)}"
        watermark_applied = True

    def _run_encode(target_out: Path, flt: str, enc_preset: str, enc_crf: int) -> None:
        cmd = [
            "-i", input_path, "-vf", flt,
            "-c:v", "libx264", "-preset", enc_preset, "-crf", str(enc_crf),
            "-pix_fmt", "yuv420p", "-movflags", "+faststart",
        ]
        if meta["has_audio"]:
            cmd.extend(["-c:a", "aac", "-b:a", "192k"])
        else:
            cmd.append("-an")
        cmd.append(str(target_out))
        run_ffmpeg(cmd)

    try:
        _run_encode(out, vf, preset, crf)
    except MediaWorkerError:
        if not watermark_applied:
            raise
        watermark_applied = False
        vf = base_vf
        _run_encode(out, base_vf, preset, crf)

    preview_path_str = ""
    preview_wm_applied = False
    if preview_output_path:
        p_out = ensure_output_parent(preview_output_path)
        prev_scale = min(1.0, 960.0 / max(out_w, out_h, 1))
        pw = _even(max(320, int(round(out_w * prev_scale))))
        ph = _even(max(180, int(round(out_h * prev_scale))))
        p_vf = f"scale={pw}:{ph}:flags=lanczos,setsar=1,hqdn3d={eff_dn},unsharp={eff_sh}"
        if preview_watermark:
            p_vf_wm = f"{p_vf},{_build_drawtext_filter(watermark_text or 'AI-OPC PREVIEW', ph)}"
            try:
                _run_encode(p_out, p_vf_wm, "veryfast", max(crf, 23))
                preview_wm_applied = True
            except MediaWorkerError:
                _run_encode(p_out, p_vf, "veryfast", max(crf, 23))
        else:
            _run_encode(p_out, p_vf, "veryfast", max(crf, 23))
        preview_path_str = str(p_out)

    src_dur = float(meta["duration_sec"] or 0.0)
    eff_lora = keyframe_lora or ("qwen2511-upscale-2k" if keyframe_enhance else "")
    eff_interval = keyframe_interval_sec or (max(1.0, round(src_dur / 4.0, 2)) if src_dur > 0 else 2.0)
    kf_timestamps: list[float] = []
    extracted_kfs: list[dict[str, Any]] = []
    if keyframe_enhance:
        if src_dur > 0:
            t_cur = min(0.2, src_dur * 0.1)
            while t_cur < src_dur and len(kf_timestamps) < 12:
                kf_timestamps.append(round(t_cur, 3))
                t_cur += eff_interval
        else:
            kf_timestamps = [0.0]
        if keyframe_dir:
            Path(keyframe_dir).mkdir(parents=True, exist_ok=True)
            res_kf = extract_video_frames(input_path, keyframe_dir, mode="keyframe", max_frames=min(8, max(1, len(kf_timestamps))))
            extracted_kfs = list(res_kf.get("frames") or [])

    out_meta = probe_media(str(out))
    return {
        "engine": "ffmpeg_lanczos_hqdn3d_unsharp",
        "output_path": str(out),
        "target_resolution": key,
        "quality_tier": tier,
        "source_size": [src_w, src_h],
        "output_size": [out_meta["width"], out_meta["height"]],
        "keep_fps": keep_fps,
        "filter_chain": vf,
        "watermark_free": not watermark_applied,
        "watermark_applied": watermark_applied,
        "preview_output_path": preview_path_str,
        "preview_watermark_applied": preview_wm_applied,
        "keyframe_enhance": {
            "requested": keyframe_enhance,
            "lora": eff_lora,
            "npu_target": "npu5_qwen_edit_29105" if keyframe_enhance else "",
            "interval_sec": eff_interval if keyframe_enhance else None,
            "recommended_timestamps_sec": kf_timestamps,
            "extracted_keyframes": extracted_kfs,
            "mode": "qwen2511_2k_keyframe_metadata" if keyframe_enhance else "disabled",
        },
        "media": out_meta,
    }
