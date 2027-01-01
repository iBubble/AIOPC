#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""将新增的 Kokoro 50 条中文音色与 Edge Neural 49 条国际音色合并入 assets/catalog/shared_voices.json（总计 125 条）。"""

import json, os
from pathlib import Path
from voice_catalog_specs_extra import EDGE_EXTRA_VOICES
from voice_catalog_specs_kokoro import KOKORO_EXTRA_VOICES

ROOT = Path(__file__).resolve().parent.parent
SHARED_JSON = ROOT / "assets" / "catalog" / "shared_voices.json"
SCRATCH_DIR = Path(os.environ.get("SCRATCH_DIR", "/tmp"))


def main() -> None:
    doc = json.loads(SHARED_JSON.read_text(encoding="utf-8"))
    base_items = [it for it in doc.get("items", []) if it.get("id") in {f"shared_ext_{i:02d}" for i in range(1, 27)}]
    if len(base_items) != 26:
        raise RuntimeError(f"期望保留 26 条基础外部精选音色，实际找到 {len(base_items)} 条")

    kokoro_meta = json.loads((SCRATCH_DIR / "kokoro_extra_meta.json").read_text(encoding="utf-8"))
    edge_meta = json.loads((SCRATCH_DIR / "edge_extra_meta.json").read_text(encoding="utf-8"))

    kokoro_items = []
    for sp in KOKORO_EXTRA_VOICES:
        eid = sp["id"]
        m = kokoro_meta[eid]
        kokoro_items.append({
            "id": eid,
            "name": sp["name"],
            "remote_voice_id": "",
            "external_learn_name": f"共享外部_{eid}",
            "source": "external_shared",
            "library_category": "shared",
            "provider": "kokoro_zh",
            "provider_label": "外部精选 · Kokoro 中文",
            "external_voice_code": sp["code"],
            "dialect": "standard",
            "language": "zh",
            "gender": sp["gender"],
            "age_group": sp["age_group"],
            "style_tag": sp["style_tag"],
            "description": sp["description"],
            "duration_sec": m["duration_sec"],
            "f0_median_hz": m.get("f0_median_hz"),
            "pitch_label": m.get("pitch_label", ""),
            "embedding_dim": 192,
            "sample_rate": m.get("sample_rate", 24000),
            "sample_path": f"output/voices/{eid}.mp3",
            "sample_url": f"/output/voices/{eid}.mp3",
            "file_size_bytes": m["file_size_bytes"],
        })

    edge_items = []
    for sp in EDGE_EXTRA_VOICES:
        eid = sp["id"]
        m = edge_meta[eid]
        edge_items.append({
            "id": eid,
            "name": sp["name"],
            "remote_voice_id": "",
            "external_learn_name": f"共享外部_{eid}",
            "source": "external_shared",
            "library_category": "shared",
            "provider": "edge_neural",
            "provider_label": "外部精选 · Edge Neural",
            "external_voice_code": sp["edge_voice"],
            "dialect": sp["dialect"],
            "language": sp["language"],
            "gender": sp["gender"],
            "age_group": sp["age_group"],
            "style_tag": sp["style_tag"],
            "description": sp["description"],
            "duration_sec": m["duration_sec"],
            "f0_median_hz": m.get("f0_median_hz"),
            "pitch_label": m.get("pitch_label", ""),
            "embedding_dim": 192,
            "sample_rate": m.get("sample_rate", 24000),
            "sample_path": f"output/voices/{eid}.mp3",
            "sample_url": f"/output/voices/{eid}.mp3",
            "file_size_bytes": m["file_size_bytes"],
        })

    merged = base_items + kokoro_items + edge_items
    out_doc = {
        "schema_version": "1.1.0",
        "generated_at": "2027-01-01",
        "count": len(merged),
        "items": merged,
    }
    SHARED_JSON.write_text(json.dumps(out_doc, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"MERGED_OK total={len(merged)} (base={len(base_items)}, kokoro={len(kokoro_items)}, edge={len(edge_items)})")


if __name__ == "__main__":
    main()
