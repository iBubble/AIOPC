#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""异步并发生成 Edge Neural 扩充共享音色样音（shared_ext_77..125）并实测声学元数据。"""

import asyncio, json, os, subprocess, tempfile, wave
from pathlib import Path
import edge_tts
import numpy as np
from voice_catalog_specs_extra import EDGE_EXTRA_VOICES

ROOT = Path(__file__).resolve().parent.parent
OUT_VOICES = ROOT / "output" / "voices"
SCRATCH_META = Path(os.environ.get("SCRATCH_DIR", "/tmp")) / "edge_extra_meta.json"


def analyze_mp3(path: Path) -> dict:
    with tempfile.NamedTemporaryFile(suffix=".wav", delete=False) as tf:
        wav_p = tf.name
    try:
        subprocess.run(["afconvert", "-f", "WAVE", "-d", "LEI16", str(path), wav_p], check=True, capture_output=True)
        with wave.open(wav_p, "rb") as w:
            sr = w.getframerate()
            n = w.getnframes()
            pcm = np.frombuffer(w.readframes(n), dtype=np.int16)
        dur = round(n / float(sr), 2) if sr else 0.0
        peak = int(np.max(np.abs(pcm))) if len(pcm) else 0
        rms = float(np.sqrt(np.mean(pcm.astype(np.float64) ** 2))) if len(pcm) else 0.0
        if dur < 1.5 or peak < 400 or rms < 150:
            raise RuntimeError(f"音频质量异常: {path.name} dur={dur}s peak={peak} rms={rms:.1f}")
        f0 = estimate_f0(pcm.astype(np.float32) / 32768.0, sr)
        return {"duration_sec": dur, "f0_median_hz": f0, "pitch_label": pitch_label_from_f0(f0), "file_size_bytes": path.stat().st_size, "sample_rate": sr}
    finally:
        if os.path.exists(wav_p):
            os.unlink(wav_p)


def estimate_f0(arr: np.ndarray, sr: int) -> float | None:
    if sr <= 0 or len(arr) < sr // 2:
        return None
    win, hop = int(sr * 0.04), int(sr * 0.02)
    min_lag, max_lag = max(1, sr // 480), max(2, sr // 65)
    f0s = []
    for i in range(0, len(arr) - win, hop):
        seg = arr[i : i + win]
        if float(np.mean(seg * seg)) < 0.0004:
            continue
        best_lag, best_r = 0, 0.0
        for lag in range(min_lag, min(max_lag, win // 2)):
            a, b = seg[:-lag], seg[lag:]
            r = float(np.dot(a, b)) / (float(np.linalg.norm(a) * np.linalg.norm(b)) + 1e-9)
            if r > best_r:
                best_r, best_lag = r, lag
        if best_r > 0.55 and best_lag > 0:
            f0s.append(sr / best_lag)
    return round(float(np.median(f0s)), 1) if f0s else None


def pitch_label_from_f0(f0: float | None) -> str:
    if not f0 or f0 <= 0:
        return ""
    hz = round(f0)
    if f0 >= 250:
        return f"高亢清透高音 (~{hz} Hz)"
    if f0 >= 185:
        return f"清亮中音 (~{hz} Hz)"
    if f0 >= 140:
        return f"温暖中低音 (~{hz} Hz)"
    return f"浑厚低音 (~{hz} Hz)"


async def synth_one(sem: asyncio.Semaphore, item: dict) -> tuple[str, dict]:
    out_path = OUT_VOICES / f"{item['id']}.mp3"
    async with sem:
        if not (out_path.exists() and out_path.stat().st_size > 10000):
            for attempt in range(1, 5):
                try:
                    comm = edge_tts.Communicate(item["sample_text"], item["edge_voice"])
                    await comm.save(str(out_path))
                    if out_path.exists() and out_path.stat().st_size > 8000:
                        break
                except Exception as exc:
                    if attempt == 4:
                        raise RuntimeError(f"{item['id']} ({item['edge_voice']}) 合成失败: {exc}") from exc
                    await asyncio.sleep(1.5 * attempt)
        meta = analyze_mp3(out_path)
        print(f"[edge-ok] {item['id']} | {item['edge_voice']} | {meta['duration_sec']}s | f0={meta['f0_median_hz']}", flush=True)
        return item["id"], meta


async def main() -> None:
    OUT_VOICES.mkdir(parents=True, exist_ok=True)
    sem = asyncio.Semaphore(6)
    pairs = await asyncio.gather(*(synth_one(sem, it) for it in EDGE_EXTRA_VOICES))
    SCRATCH_META.parent.mkdir(parents=True, exist_ok=True)
    SCRATCH_META.write_text(json.dumps(dict(pairs), ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"EDGE_ALL_OK count={len(pairs)} -> {SCRATCH_META}")


if __name__ == "__main__":
    asyncio.run(main())
