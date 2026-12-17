"""换镜切点检测（帧间直方图与亮度差分）及 720P/1080P/4K 画质超分增强模块。"""

from __future__ import annotations

import subprocess
from typing import Any

import numpy as np

from src.config import MediaWorkerError
from src.media_env import resolve_ffmpeg
from src.probe import ensure_output_parent, probe_media, run_ffmpeg

_SHORT_EDGE_TARGETS: dict[str, int] = {
    "720p": 720,
    "1080p": 1080,
    "4k": 2160,
}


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
    denoise_strength: str = "1.5:1.5:6:6",
    sharpen_params: str = "5:5:0.8:3:3:0.4",
    crf: int = 18,
    preset: str = "medium",
    keyframe_enhance: bool = False,
    keep_fps: bool = True,
    keyframe_lora: str | None = None,
    keyframe_interval_sec: float | None = None,
) -> dict[str, Any]:
    """执行 720p/1080p/4k 短边分辨率超分与 Lanczos + hqdn3d + unsharp 画质增强。"""
    key = target_resolution.lower().strip()
    if key not in _SHORT_EDGE_TARGETS:
        raise MediaWorkerError(f"不支持的目标分辨率档位: {target_resolution}，支持 720p/1080p/4k", status_code=400)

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

    out = ensure_output_parent(output_path)
    # 严格兼容 FFmpeg 4.2.4 滤镜语法：scale(lanczos) -> hqdn3d -> unsharp
    vf = f"scale={out_w}:{out_h}:flags=lanczos,hqdn3d={denoise_strength},unsharp={sharpen_params}"
    if not keep_fps:
        vf += ",fps=30"
    args = [
        "-i",
        input_path,
        "-vf",
        vf,
        "-c:v",
        "libx264",
        "-preset",
        preset,
        "-crf",
        str(crf),
        "-pix_fmt",
        "yuv420p",
        "-movflags",
        "+faststart",
    ]
    if meta["has_audio"]:
        args.extend(["-c:a", "aac", "-b:a", "192k"])
    else:
        args.append("-an")
    args.append(str(out))
    run_ffmpeg(args)

    out_meta = probe_media(str(out))
    return {
        "output_path": str(out),
        "target_resolution": key,
        "source_size": [src_w, src_h],
        "output_size": [out_meta["width"], out_meta["height"]],
        "keep_fps": keep_fps,
        "filter_chain": vf,
        "keyframe_enhance": {
            "requested": keyframe_enhance,
            "lora": keyframe_lora or "",
            "interval_sec": keyframe_interval_sec,
            "mode": "cpu_ffmpeg_placeholder" if keyframe_enhance else "disabled",
        },
        "media": out_meta,
    }
