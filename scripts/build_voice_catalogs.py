#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""构建并同步系统预置音色(26条)与共享外部音色(26条)到 catalog 与 output/voices。"""

import argparse
import json
import os
import subprocess
import time
from pathlib import Path

from voice_catalog_specs import EXTERNAL_SHARED_VOICES, NEW_PRESET_VOICES

ROOT = Path(__file__).resolve().parent.parent
OUT_VOICES = ROOT / "output" / "voices"
CATALOG_DIR = ROOT / "assets" / "catalog"
SSH_KEY = os.environ.get("SSH_KEY", str(Path.home() / ".ssh" / "id_ed25519_kungong"))
SSH_PORT = os.environ.get("SSH_PORT", "29080")
SSH_HOST = os.environ.get("SSH_HOST", "root@47.103.55.200")
SSH_BASE = [
    "-i", SSH_KEY, "-p", SSH_PORT,
    "-o", "StrictHostKeyChecking=no",
    "-o", "UserKnownHostsFile=/dev/null",
    "-o", "IdentitiesOnly=yes",
]


def run_cmd(cmd, **kwargs):
    return subprocess.run(cmd, check=True, text=True, **kwargs)


def generate_external_mp3s() -> None:
    OUT_VOICES.mkdir(parents=True, exist_ok=True)
    for item in EXTERNAL_SHARED_VOICES:
        out_path = OUT_VOICES / f"{item['id']}.mp3"
        if out_path.exists() and out_path.stat().st_size > 10000:
            print(f"[skip edge-tts] {out_path.name} ({out_path.stat().st_size} B)")
            continue
        for attempt in range(1, 4):
            try:
                run_cmd([
                    "uvx", "--from", "edge-tts", "edge-tts",
                    "--voice", item["edge_voice"],
                    "--text", item["sample_text"],
                    "--write-media", str(out_path),
                ])
                if out_path.exists() and out_path.stat().st_size > 8000:
                    print(f"[ok edge-tts] {out_path.name} ({out_path.stat().st_size} B)")
                    break
            except subprocess.CalledProcessError as exc:
                print(f"[retry {attempt}] {item['id']} failed: {exc}")
                time.sleep(1.5 * attempt)
        if not out_path.exists() or out_path.stat().st_size <= 8000:
            raise RuntimeError(f"外部音色样音生成失败: {item['id']} ({item['edge_voice']})")


REMOTE_PY = r'''
import json, os, subprocess, urllib.request

BASE = "/tmp/opc_voice_build"
os.makedirs(f"{BASE}/presets", exist_ok=True)
spec = json.load(open(f"{BASE}/spec.json", "r", encoding="utf-8"))

def fetch_voices():
    raw = urllib.request.urlopen("http://127.0.0.1:29110/v1/voices", timeout=15).read()
    return json.loads(raw).get("voices", [])

def probe_mp3(path):
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", path
    ], text=True).strip()
    return round(float(out), 2), os.path.getsize(path)

existing = fetch_voices()
by_id = {v.get("id"): v for v in existing if v.get("id")}
by_name = {v.get("name"): v for v in existing if v.get("name")}

preset_meta = {}
for p in spec["presets"]:
    pid, rid = p["id"], p["remote_voice_id"]
    raw_path = f"{BASE}/presets/{pid}.raw"
    mp3_path = f"{BASE}/presets/{pid}.mp3"
    if not os.path.exists(mp3_path) or os.path.getsize(mp3_path) < 5000:
        url = f"http://127.0.0.1:29110/v1/voices/{rid}/sample"
        data = urllib.request.urlopen(url, timeout=20).read()
        with open(raw_path, "wb") as fh:
            fh.write(data)
        subprocess.run([
            "ffmpeg", "-y", "-hide_banner", "-loglevel", "error",
            "-i", raw_path, "-vn", "-ar", "48000", "-ac", "1",
            "-codec:a", "libmp3lame", "-b:a", "128k", mp3_path,
        ], check=True)
    dur, sz = probe_mp3(mp3_path)
    rm = by_id.get(rid, {})
    preset_meta[pid] = {
        "duration_sec": dur,
        "file_size_bytes": sz,
        "f0_median_hz": rm.get("f0_median_hz"),
        "pitch_label": rm.get("pitch_label", ""),
    }

ext_meta = {}
skip_learn = bool(spec.get("skip_learn"))
for e in spec["externals"]:
    eid = e["id"]
    learn_name = f"共享外部_{eid}"
    mp3_path = f"{BASE}/ext/{eid}.mp3"
    dur, sz = probe_mp3(mp3_path)
    vm = by_name.get(learn_name)
    if not vm and not skip_learn:
        res_txt = subprocess.check_output([
            "curl", "-sS", "-f",
            "-F", f"audio=@{mp3_path}",
            "-F", f"name={learn_name}",
            "http://127.0.0.1:29110/v1/voices/learn",
        ], text=True)
        parsed = json.loads(res_txt)
        vm = parsed.get("voice") if isinstance(parsed.get("voice"), dict) else parsed
    vm = vm or {}
    ext_meta[eid] = {
        "remote_voice_id": vm.get("id") or vm.get("voice_id") or "",
        "duration_sec": dur,
        "file_size_bytes": sz,
        "f0_median_hz": vm.get("f0_median_hz"),
        "pitch_label": vm.get("pitch_label", ""),
        "embedding_dim": vm.get("embedding_dim", 192),
    }

print(json.dumps({"presets": preset_meta, "externals": ext_meta}, ensure_ascii=False))
'''


def sync_and_learn_remote(skip_learn: bool = False) -> dict:
    spec_payload = {
        "skip_learn": skip_learn,
        "presets": [{"id": p["id"], "remote_voice_id": p["remote_voice_id"]} for p in NEW_PRESET_VOICES],
        "externals": [{"id": e["id"]} for e in EXTERNAL_SHARED_VOICES],
    }
    spec_file = ROOT / "scripts" / ".voice_spec_tmp.json"
    spec_file.write_text(json.dumps(spec_payload, ensure_ascii=False), encoding="utf-8")
    try:
        run_cmd(["ssh", *SSH_BASE, SSH_HOST, "mkdir -p /tmp/opc_voice_build/ext /tmp/opc_voice_build/presets"])
        scp_base = [
            "-i", SSH_KEY, "-P", SSH_PORT,
            "-o", "StrictHostKeyChecking=no",
            "-o", "UserKnownHostsFile=/dev/null",
            "-o", "IdentitiesOnly=yes",
        ]
        run_cmd(["scp", *scp_base, str(spec_file), f"{SSH_HOST}:/tmp/opc_voice_build/spec.json"])
        ext_files = [str(OUT_VOICES / f"{e['id']}.mp3") for e in EXTERNAL_SHARED_VOICES]
        run_cmd(["rsync", "-az", "-e", f"ssh {' '.join(SSH_BASE)}", *ext_files, f"{SSH_HOST}:/tmp/opc_voice_build/ext/"])

        proc = subprocess.run(
            ["ssh", *SSH_BASE, SSH_HOST, "python3 -"],
            input=REMOTE_PY,
            text=True,
            capture_output=True,
            check=True,
        )
        lines = [ln.strip() for ln in proc.stdout.splitlines() if ln.strip().startswith("{")]
        if not lines:
            raise RuntimeError(f"远端脚本未返回 JSON: stdout={proc.stdout} stderr={proc.stderr}")
        meta = json.loads(lines[-1])

        preset_files = [f"{SSH_HOST}:/tmp/opc_voice_build/presets/{p['id']}.mp3" for p in NEW_PRESET_VOICES]
        run_cmd(["scp", *scp_base, *preset_files, str(OUT_VOICES) + "/"])
        run_cmd(["ssh", *SSH_BASE, SSH_HOST, "rm -rf /tmp/opc_voice_build"])
        return meta
    finally:
        if spec_file.exists():
            spec_file.unlink()


def write_catalog_files(remote_meta: dict) -> None:
    preset_path = CATALOG_DIR / "preset_voices.json"
    existing_doc = json.loads(preset_path.read_text(encoding="utf-8"))
    base_items = [it for it in existing_doc.get("items", []) if it.get("id", "").startswith("preset_0") and int(it["id"].split("_")[1]) <= 8]
    for it in base_items:
        it.setdefault("library_category", "system")
        it.setdefault("source", "system")

    p_meta = remote_meta["presets"]
    expanded_presets = list(base_items)
    for spec in NEW_PRESET_VOICES:
        pid = spec["id"]
        rm = p_meta[pid]
        expanded_presets.append({
            "id": pid,
            "name": spec["name"],
            "remote_voice_id": spec["remote_voice_id"],
            "source": "system",
            "library_category": "system",
            "dialect": spec["dialect"],
            "language": spec["language"],
            "gender": spec["gender"],
            "age_group": spec["age_group"],
            "style_tag": spec["style_tag"],
            "description": spec["description"],
            "duration_sec": rm["duration_sec"],
            "f0_median_hz": rm.get("f0_median_hz"),
            "pitch_label": rm.get("pitch_label", ""),
            "sample_rate": 48000,
            "sample_path": f"output/voices/{pid}.mp3",
            "sample_url": f"/output/voices/{pid}.mp3",
            "file_size_bytes": rm["file_size_bytes"],
        })

    preset_doc = {
        "schema_version": "1.1.0",
        "generated_at": "2027-01-01",
        "count": len(expanded_presets),
        "items": expanded_presets,
    }
    preset_path.write_text(json.dumps(preset_doc, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    e_meta = remote_meta["externals"]
    shared_items = []
    for spec in EXTERNAL_SHARED_VOICES:
        eid = spec["id"]
        rm = e_meta[eid]
        shared_items.append({
            "id": eid,
            "name": spec["name"],
            "remote_voice_id": rm.get("remote_voice_id", ""),
            "external_learn_name": f"共享外部_{eid}",
            "source": "external_shared",
            "library_category": "shared",
            "provider": "edge_neural",
            "provider_label": "外部精选 · Edge Neural",
            "external_voice_code": spec["edge_voice"],
            "dialect": spec["dialect"],
            "language": spec["language"],
            "gender": spec["gender"],
            "age_group": spec["age_group"],
            "style_tag": spec["style_tag"],
            "description": spec["description"],
            "duration_sec": rm["duration_sec"],
            "f0_median_hz": rm.get("f0_median_hz"),
            "pitch_label": rm.get("pitch_label", ""),
            "embedding_dim": rm.get("embedding_dim", 192),
            "sample_rate": 24000,
            "sample_path": f"output/voices/{eid}.mp3",
            "sample_url": f"/output/voices/{eid}.mp3",
            "file_size_bytes": rm["file_size_bytes"],
        })

    shared_doc = {
        "schema_version": "1.0.0",
        "generated_at": "2027-01-01",
        "count": len(shared_items),
        "items": shared_items,
    }
    (CATALOG_DIR / "shared_voices.json").write_text(
        json.dumps(shared_doc, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    print(f"完成写入 preset_voices.json ({len(expanded_presets)} 条) 与 shared_voices.json ({len(shared_items)} 条)")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--skip-learn", action="store_true", help="跳过远端耗时的增量学习，仅匹配已有声纹并立即生成目录")
    args = parser.parse_args()
    generate_external_mp3s()
    meta = sync_and_learn_remote(skip_learn=args.skip_learn)
    write_catalog_files(meta)

