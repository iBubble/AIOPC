"""长音频分段切分与多机位音频 FFT 互相关偏移计算模块。"""

from __future__ import annotations

import os
import re
import subprocess
from pathlib import Path
from typing import Any

import numpy as np

from src.config import MediaWorkerError
from src.media_env import resolve_ffmpeg
from src.probe import ensure_input_file, probe_media, run_ffmpeg


def _detect_silence_midpoints(
    input_path: str, silence_db: float = -35.0, min_silence_sec: float = 0.35
) -> list[float]:
    """使用 FFmpeg silencedetect 滤镜（兼容 4.2.4）检测静音区间中点时间戳。"""
    ffmpeg_bin = resolve_ffmpeg()
    cmd = [
        ffmpeg_bin,
        "-hide_banner",
        "-i",
        input_path,
        "-vn",
        "-sn",
        "-dn",
        "-af",
        f"silencedetect=noise={silence_db}dB:d={min_silence_sec}",
        "-f",
        "null",
        "-",
    ]
    proc = subprocess.run(cmd, capture_output=True, text=True, timeout=300)
    text = proc.stderr or ""
    starts = [float(m.group(1)) for m in re.finditer(r"silence_start:\s*([0-9.]+)", text)]
    ends = [float(m.group(1)) for m in re.finditer(r"silence_end:\s*([0-9.]+)", text)]
    mids: list[float] = []
    for s, e in zip(starts, ends):
        if e > s:
            mids.append(round((s + e) * 0.5, 3))
    return mids


def _plan_segments(
    total_dur: float,
    segment_sec: float,
    mode: str,
    silence_mids: list[float],
    min_segment_sec: float,
) -> list[tuple[float, float]]:
    """根据定长或静音切点规划最终不重叠时间区间列表。"""
    if total_dur <= 0:
        return []
    if mode != "silence" or not silence_mids:
        bounds: list[tuple[float, float]] = []
        cur = 0.0
        while cur < total_dur - 0.05:
            nxt = min(total_dur, cur + segment_sec)
            if total_dur - nxt < min_segment_sec and nxt < total_dur:
                nxt = total_dur
            bounds.append((round(cur, 3), round(nxt, 3)))
            cur = nxt
        return bounds

    # 静音优先切分：在不超过 segment_sec 的前提下尽量落到静音中点
    cuts = [0.0]
    cur = 0.0
    while total_dur - cur > segment_sec + 0.05:
        target = cur + segment_sec
        cands = [m for m in silence_mids if (cur + min_segment_sec) <= m <= target]
        nxt = cands[-1] if cands else target
        cuts.append(round(nxt, 3))
        cur = nxt
    cuts.append(round(total_dur, 3))
    return [(cuts[i], cuts[i + 1]) for i in range(len(cuts) - 1) if cuts[i + 1] - cuts[i] >= 0.05]


def segment_audio(
    input_path: str,
    output_dir: str,
    segment_sec: float = 10.0,
    mode: str = "fixed",
    silence_db: float = -35.0,
    min_silence_sec: float = 0.35,
    sample_rate: int = 16000,
    channels: int = 1,
) -> dict[str, Any]:
    """将长音频按定长或静音切点切分为标准化 PCM WAV 片段列表。"""
    meta = probe_media(input_path)
    if not meta["has_audio"]:
        raise MediaWorkerError("输入文件不含音频流，无法分段", status_code=400, error_code="NO_AUDIO_STREAM")
    if segment_sec <= 0.2:
        raise MediaWorkerError("segment_sec 必须大于 0.2 秒", status_code=400)

    total_dur = float(meta["duration_sec"] or 0.0)
    out_dir = Path(output_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    mids = _detect_silence_midpoints(input_path, silence_db, min_silence_sec) if mode == "silence" else []
    spans = _plan_segments(total_dur, segment_sec, mode, mids, min_segment_sec=min(1.0, segment_sec * 0.3))
    if not spans and total_dur > 0:
        spans = [(0.0, round(max(0.05, total_dur), 3))]

    segments: list[dict[str, Any]] = []
    for idx, (s_t, e_t) in enumerate(spans, start=1):
        seg_dur = round(e_t - s_t, 3)
        fp = out_dir / f"seg_{idx:04d}.wav"
        run_ffmpeg(
            [
                "-ss",
                f"{s_t:.3f}",
                "-t",
                f"{seg_dur:.3f}",
                "-i",
                input_path,
                "-vn",
                "-sn",
                "-dn",
                "-acodec",
                "pcm_s16le",
                "-ar",
                str(sample_rate),
                "-ac",
                str(channels),
                str(fp),
            ]
        )
        segments.append(
            {
                "index": idx,
                "path": str(fp),
                "start_sec": s_t,
                "end_sec": e_t,
                "duration_sec": seg_dur,
                "sample_rate": sample_rate,
                "channels": channels,
                "size_bytes": os.path.getsize(fp),
            }
        )
    return {
        "mode": mode,
        "total_duration_sec": round(total_dur, 3),
        "silence_midpoints_found": len(mids),
        "count": len(segments),
        "segments": segments,
    }


def _decode_mono_f32(file_path: str, sample_rate: int, max_sec: float) -> np.ndarray:
    """将音视频文件解码为限定时长的单声道 float32 PCM 数组。"""
    ensure_input_file(file_path, "音频/视频文件")
    ffmpeg_bin = resolve_ffmpeg()
    cmd = [
        ffmpeg_bin,
        "-hide_banner",
        "-loglevel",
        "error",
        "-i",
        file_path,
        "-t",
        f"{max_sec:.3f}",
        "-vn",
        "-sn",
        "-dn",
        "-ac",
        "1",
        "-ar",
        str(sample_rate),
        "-f",
        "f32le",
        "pipe:1",
    ]
    proc = subprocess.run(cmd, capture_output=True, timeout=120)
    if proc.returncode != 0 or not proc.stdout:
        err = proc.stderr.decode("utf-8", errors="ignore")[-400:]
        raise MediaWorkerError(f"解码音频流失败: {err}", status_code=400)
    return np.frombuffer(proc.stdout, dtype=np.float32).copy()


def compute_audio_sync_offset(
    reference_path: str,
    target_path: str,
    sample_rate: int = 16000,
    max_analyze_sec: float = 60.0,
    max_offset_sec: float = 10.0,
) -> dict[str, Any]:
    """基于 numpy FFT 互相关计算多机位音频相对偏移毫秒数。

    符号约定：offset_ms > 0 表示 target 比 reference 晚出现（延迟）offset_ms 毫秒；
    offset_ms < 0 表示 target 比 reference 早出现 |offset_ms| 毫秒。
    """
    ref = _decode_mono_f32(reference_path, sample_rate, max_analyze_sec)
    tgt = _decode_mono_f32(target_path, sample_rate, max_analyze_sec)
    if ref.size < 16 or tgt.size < 16:
        raise MediaWorkerError("音频样本过短，无法执行互相关偏移计算", status_code=400)

    ref = ref - float(ref.mean())
    tgt = tgt - float(tgt.mean())
    ref_norm = float(np.linalg.norm(ref))
    tgt_norm = float(np.linalg.norm(tgt))
    if ref_norm < 1e-6 or tgt_norm < 1e-6:
        return {
            "offset_ms": 0.0,
            "offset_samples": 0.0,
            "confidence": 0.0,
            "peak_ratio": 0.0,
            "sample_rate": sample_rate,
            "is_valid": False,
        }

    n_lin = ref.size + tgt.size - 1
    n_fft = 1 << (n_lin - 1).bit_length()
    spec_ref = np.fft.rfft(ref.astype(np.float64), n=n_fft)
    spec_tgt = np.fft.rfft(tgt.astype(np.float64), n=n_fft)
    corr = np.fft.irfft(spec_tgt * np.conj(spec_ref), n=n_fft)

    max_lag = min(int(max_offset_sec * sample_rate), ref.size - 1, tgt.size - 1)
    # 排列为 lag ∈ [-max_lag, ..., 0, ..., +max_lag]
    window = np.concatenate([corr[-max_lag:], corr[: max_lag + 1]]) if max_lag > 0 else corr[:1]
    peak_idx = int(np.argmax(window))
    best_lag = peak_idx - max_lag

    # 三点抛物线插值实现亚采样级精度微调
    sub_delta = 0.0
    if 0 < peak_idx < window.size - 1:
        y0, y1, y2 = float(window[peak_idx - 1]), float(window[peak_idx]), float(window[peak_idx + 1])
        denom = y0 - 2.0 * y1 + y2
        if abs(denom) > 1e-12:
            sub_delta = max(-0.5, min(0.5, 0.5 * (y0 - y2) / denom))

    exact_lag = best_lag + sub_delta
    offset_ms = round(exact_lag * 1000.0 / sample_rate, 3)
    peak_val = float(window[peak_idx])
    confidence = round(max(0.0, min(1.0, peak_val / (ref_norm * tgt_norm))), 4)
    noise_floor = float(np.median(np.abs(window))) + 1e-9
    peak_ratio = round(peak_val / noise_floor, 2)

    direction = "aligned" if abs(offset_ms) < 5.0 else ("target_delayed" if offset_ms > 0 else "target_early")
    return {
        "offset_ms": offset_ms,
        "offset_samples": round(exact_lag, 3),
        "confidence": confidence,
        "peak_ratio": peak_ratio,
        "sample_rate": sample_rate,
        "is_valid": confidence > 0.05,
        "direction": direction,
        "recommended_trim_sec": round(abs(offset_ms) / 1000.0, 4),
    }
