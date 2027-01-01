#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""远端后台幂等预热注册外部共享音色至 :29110/v1/voices/learn（不阻塞发版）。"""

import json
import os
import subprocess
import urllib.request

BASE = os.environ.get("OPC_BASE", "/mnt/data/opc")
SHARED_JSON = os.path.join(BASE, "assets", "catalog", "shared_voices.json")

doc = json.load(open(SHARED_JSON, "r", encoding="utf-8"))
existing = json.loads(urllib.request.urlopen("http://127.0.0.1:29110/v1/voices", timeout=15).read()).get("voices", [])
by_name = {v.get("name"): v for v in existing if v.get("name")}

for item in doc.get("items", []):
    eid = item["id"]
    learn_name = item.get("external_learn_name") or f"共享外部_{eid}"
    if learn_name in by_name:
        print(f"[skip] {learn_name} -> {by_name[learn_name].get('id')}", flush=True)
        continue
    mp3_path = os.path.join(BASE, item["sample_path"])
    if not os.path.exists(mp3_path):
        print(f"[miss] {mp3_path}", flush=True)
        continue
    out = subprocess.check_output([
        "curl", "-sS", "-f",
        "-F", f"audio=@{mp3_path}",
        "-F", f"name={learn_name}",
        "http://127.0.0.1:29110/v1/voices/learn",
    ], text=True)
    print(f"[learned] {learn_name}: {out.strip()}", flush=True)
print("[done] prewarm finished", flush=True)
