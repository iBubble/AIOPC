#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""生成 Kokoro-82M-v1.1-zh 精选 50 条中文共享音色（shared_ext_27..76）并输出 MP3 与实测元数据。"""

import json, os, subprocess, tempfile, wave, array, math
from pathlib import Path
import lameenc, numpy as np, sherpa_onnx
from voice_catalog_specs_kokoro import KOKORO_EXTRA_VOICES

ROOT = Path(__file__).resolve().parent.parent
OUT_VOICES = ROOT / "output" / "voices"
SCRATCH_DIR = Path(os.environ.get("SCRATCH_DIR", "/tmp"))
MODEL_DIR = SCRATCH_DIR / "kokoro_v1_1" / "kokoro-multi-lang-v1_1"
OUT_META = SCRATCH_DIR / "kokoro_extra_meta.json"


def build_tts():
    return sherpa_onnx.OfflineTts(
        sherpa_onnx.OfflineTtsConfig(
            model=sherpa_onnx.OfflineTtsModelConfig(
                kokoro=sherpa_onnx.OfflineTtsKokoroModelConfig(
                    model=str(MODEL_DIR / "model.onnx"),
                    voices=str(MODEL_DIR / "voices.bin"),
                    tokens=str(MODEL_DIR / "tokens.txt"),
                    lexicon=f"{MODEL_DIR / 'lexicon-us-en.txt'},{MODEL_DIR / 'lexicon-zh.txt'}",
                    data_dir=str(MODEL_DIR / "espeak-ng-data"),
                    dict_dir=str(MODEL_DIR / "dict"),
                ),
                num_threads=4,
                provider="cpu",
            ),
            rule_fsts=f"{MODEL_DIR / 'date-zh.fst'},{MODEL_DIR / 'number-zh.fst'},{MODEL_DIR / 'phone-zh.fst'}",
        )
    )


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


def measure_mp3_f0(path: Path) -> tuple[float, float | None]:
    with tempfile.NamedTemporaryFile(suffix=".wav", delete=False) as tf:
        wav_p = tf.name
    try:
        subprocess.run(["afconvert", "-f", "WAVE", "-d", "LEI16", str(path), wav_p], check=True, capture_output=True)
        with wave.open(wav_p, "rb") as w:
            sr = w.getframerate()
            n = w.getnframes()
            samples = array.array("h", w.readframes(n))
        dur = round(n / float(sr), 2) if sr else 0.0
        peak = max((abs(x) for x in samples), default=0)
        rms = math.sqrt(sum(x * x for x in samples) / max(len(samples), 1))
        if dur < 2.0 or peak < 600 or rms < 250:
            raise RuntimeError(f"Kokoro 样音质量异常: {path.name} dur={dur} peak={peak} rms={rms:.1f}")
        arr = np.asarray(samples, dtype=np.float32) / 32768.0
        win, hop = int(sr * 0.04), int(sr * 0.02)
        min_lag, max_lag = sr // 480, sr // 65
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
            if best_r > 0.58 and best_lag > 0:
                f0s.append(sr / best_lag)
        f0 = round(float(np.median(f0s)), 1) if f0s else None
        return dur, f0
    finally:
        if os.path.exists(wav_p):
            os.unlink(wav_p)


def save_mp3(samples: list[float] | np.ndarray, sr: int, out_path: Path) -> None:
    arr = np.asarray(samples, dtype=np.float32)
    peak = float(np.max(np.abs(arr))) if len(arr) else 0.0
    if peak > 0.05:
        arr = arr * min(1.0, 0.78 / peak)
    pcm16 = np.clip(arr * 32767.0, -32768, 32767).astype(np.int16)
    enc = lameenc.Encoder()
    enc.set_bit_rate(64)
    enc.set_in_sample_rate(sr)
    enc.set_channels(1)
    enc.set_quality(2)
    mp3_bytes = enc.encode(pcm16.tobytes()) + enc.flush()
    out_path.write_bytes(mp3_bytes)


def main() -> None:
    OUT_VOICES.mkdir(parents=True, exist_ok=True)
    tts = build_tts()
    meta = {}
    for item in KOKORO_EXTRA_VOICES:
        out_path = OUT_VOICES / f"{item['id']}.mp3"
        if not (out_path.exists() and out_path.stat().st_size > 10000):
            audio = tts.generate(item["sample_text"], sid=item["sid"], speed=1.0)
            save_mp3(audio.samples, audio.sample_rate, out_path)
        dur, f0 = measure_mp3_f0(out_path)
        meta[item["id"]] = {
            "duration_sec": dur,
            "f0_median_hz": f0,
            "pitch_label": pitch_label_from_f0(f0),
            "file_size_bytes": out_path.stat().st_size,
            "sample_rate": 24000,
        }
        print(f"[kokoro-ok] {item['id']} ({item['code']}) {dur}s f0={f0} {out_path.stat().st_size}B", flush=True)
    OUT_META.parent.mkdir(parents=True, exist_ok=True)
    OUT_META.write_text(json.dumps(meta, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"KOKORO_ALL_OK count={len(meta)} -> {OUT_META}")


if __name__ == "__main__":
    main()
