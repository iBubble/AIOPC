"""Wave 1.4（动效防拉伸/滑窗防OOM/模板不退化）+ V3（尾片截取）+ V5（轻量人脸增强评估）回归测试套件。"""

from __future__ import annotations

import io
import json
import re
import subprocess
import threading
import time
from pathlib import Path
from typing import Any

import cv2
import numpy as np
import pytest
from fastapi.testclient import TestClient
from PIL import Image, ImageDraw

from src.media_env import resolve_ffmpeg


def _make_synthetic_portrait(w: int = 1280, h: int = 720, cx: int = 640, cy: int = 300, scale: float = 1.0) -> np.ndarray:
    """生成可供真实 YuNet ONNX 模型稳定检出的合成人像 BGR 图像（无需外部测试资源文件）。"""
    img = np.full((h, w, 3), (45, 55, 75), dtype=np.uint8)
    rx, ry = max(8, int(round(36 * scale))), max(10, int(round(46 * scale)))
    cv2.ellipse(img, (cx, cy - int(round(12 * scale))), (int(round(46 * scale)), int(round(58 * scale))), 0, 0, 360, (35, 30, 32), -1)
    cv2.ellipse(img, (cx, cy), (rx, ry), 0, 0, 360, (175, 195, 228), -1)
    cv2.ellipse(img, (cx, cy + int(round(18 * scale))), (int(round(30 * scale)), int(round(24 * scale))), 0, 0, 180, (158, 178, 212), -1)
    ew = max(1, int(round(2 * scale)))
    cv2.line(img, (cx - int(round(22 * scale)), cy - int(round(16 * scale))), (cx - int(round(7 * scale)), cy - int(round(18 * scale))), (40, 35, 35), ew)
    cv2.line(img, (cx + int(round(7 * scale)), cy - int(round(18 * scale))), (cx + int(round(22 * scale)), cy - int(round(16 * scale))), (40, 35, 35), ew)
    for sx in (-1, 1):
        ex = cx + sx * int(round(14 * scale))
        ey = cy - int(round(8 * scale))
        cv2.ellipse(img, (ex, ey), (max(2, int(round(6 * scale))), max(1, int(round(3 * scale)))), 0, 0, 360, (240, 240, 245), -1)
        cv2.circle(img, (ex, ey), max(1, int(round(3 * scale))), (35, 30, 30), -1)
    cv2.line(img, (cx, cy - int(round(8 * scale))), (cx, cy + int(round(9 * scale))), (145, 162, 196), ew)
    cv2.ellipse(img, (cx, cy + int(round(11 * scale))), (max(2, int(round(6 * scale))), max(1, int(round(3 * scale)))), 0, 0, 180, (125, 140, 175), -1)
    cv2.ellipse(img, (cx, cy + int(round(24 * scale))), (max(3, int(round(11 * scale))), max(2, int(round(4 * scale)))), 0, 0, 360, (115, 118, 195), -1)
    return cv2.GaussianBlur(img, (3, 3), 0.7)


def test_chromium_motion_portrait_no_stretch_and_liquid_layout(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验 9:16 竖屏舞台采用等比缩放 (sx==sy) 消除 3 倍纵向拉伸，且液态玻璃支持竖屏分栏。"""
    import src.chromium_motion as cm_mod
    from src.chromium_motion import _build_liquid_html, _build_pack_html, _slot_labels_for_template

    pack_dir = Path(__file__).resolve().parent.parent / "assets" / "motion-packs" / "packs" / "stage-performance" / "1.0.0"
    manifest = json.loads((pack_dir / "manifest.json").read_text(encoding="utf-8"))
    sc_cfg = manifest["scenes"][0]
    labels = _slot_labels_for_template("stage-performance", "竖屏无拉伸标题", ["要点一", "要点二", "要点三"])

    html_9x16 = _build_pack_html(pack_dir, manifest, sc_cfg, "stage-performance", 540, 960, "竖屏无拉伸标题", labels, "[]", "")
    m = re.search(r"#stage\{[^}]*transform:scale\(([0-9.]+),([0-9.]+)\)", html_9x16)
    assert m is not None, "未在 #stage 样式中找到 transform:scale"
    sx, sy = float(m.group(1)), float(m.group(2))
    assert abs(sx - sy) < 1e-6, f"竖屏缩放必须等比，禁止拉伸: sx={sx}, sy={sy}"
    assert abs(sx - (540.0 / 1920.0)) < 1e-4
    assert "ambientBg" in html_9x16

    html_16x9 = _build_pack_html(pack_dir, manifest, sc_cfg, "stage-performance", 960, 540, "横屏标题", labels, "[]", "")
    m_h = re.search(r"#stage\{[^}]*transform:scale\(([0-9.]+),([0-9.]+)\)", html_16x9)
    assert m_h is not None and abs(float(m_h.group(1)) - 0.5) < 1e-4 and abs(float(m_h.group(2)) - 0.5) < 1e-4

    liq_html = _build_liquid_html("liquid-prism", 540, 960, "竖屏棱镜卡", "ON AIR", "[]", "")
    assert "top:62%;width:84%" in liq_html

    # 端到端 Mock Chromium 渲染 9:16 竖屏输出 720x1280 MP4
    buf = io.BytesIO()
    Image.new("RGB", (540, 960), (28, 46, 82)).save(buf, format="JPEG", quality=85)
    fake_jpeg = buf.getvalue()
    seen_vp: list[tuple[int, int]] = []

    class _FakeSession:
        def __init__(self, _bin: str, vp_w: int, vp_h: int) -> None:
            seen_vp.append((vp_w, vp_h))

        def __enter__(self) -> "_FakeSession":
            return self

        def __exit__(self, *_: Any) -> None:
            return None

        def set_content(self, _html: str) -> None:
            return None

        def eval_js(self, _expr: str) -> None:
            return None

        def capture_jpeg(self, quality: int = 89) -> bytes:
            return fake_jpeg

    monkeypatch.setattr(cm_mod, "probe_chromium_binary", lambda: "/mock/chromium")
    monkeypatch.setattr(cm_mod, "HeadlessChromiumSession", _FakeSession)
    out_mp4 = tmp_path / "portrait_9x16.mp4"
    r = client.post(
        "/internal/v1/template/render",
        headers=auth_headers,
        json={
            "template_id": "stage-performance",
            "image_path": sample_assets["portrait"],
            "audio_path": sample_assets["long_wav"],
            "output_path": str(out_mp4),
            "width": 720, "height": 1280, "fps": 10.0, "duration_sec": 0.5,
        },
    )
    assert r.status_code == 200, r.text
    d = r.json()
    assert seen_vp == [(540, 960)]
    assert d["media"]["width"] == 720 and d["media"]["height"] == 1280 and d["media"]["has_audio"] is True


def test_chromium_motion_sliding_window_and_semaphore(
    sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验按帧号滑窗流式读帧严格限制内存峰值 <= window_size，及 Semaphore(2) 并发上限控制。"""
    import src.chromium_motion as cm_mod
    from src.chromium_motion import _CHROMIUM_RENDER_SEMAPHORE, _SlidingFrameUriWindow, render_chromium_motion_video
    from src.templates.presets import resolve_template_spec

    # 1. 验证 36 帧长序列仅保持 <= 4 帧滑窗缓存并自动释放旧帧临时文件
    frames_dir = tmp_path / "win_frames"
    frames_dir.mkdir(parents=True, exist_ok=True)
    for n in range(1, 37):
        fp = frames_dir / f"src_{n:06d}.jpg"
        Image.new("RGB", (64, 48), (n * 5 % 255, 80, 140)).save(fp, format="JPEG", quality=70)

    win = _SlidingFrameUriWindow(frames_dir, total_frames=36, window_size=4)
    for idx in range(36):
        uri = win.get_uri(idx)
        assert uri is not None and uri.startswith("data:image/jpeg;base64,")
        assert len(win._cache) <= 4
        if idx >= 1:
            assert not (frames_dir / f"src_{idx:06d}.jpg").exists()
    assert win.peak_cached <= 4

    # 2. 验证 5 线程并发渲染时 Semaphore(2) 将同时运行数严格限制为 <= 2
    assert isinstance(_CHROMIUM_RENDER_SEMAPHORE, threading.Semaphore)
    buf = io.BytesIO()
    Image.new("RGB", (320, 180), (40, 90, 150)).save(buf, format="JPEG", quality=80)
    fake_jpeg = buf.getvalue()
    state = {"active": 0, "peak": 0}
    lock = threading.Lock()

    class _SlowSession:
        def __init__(self, _b: str, _w: int, _h: int) -> None:
            pass

        def __enter__(self) -> "_SlowSession":
            with lock:
                state["active"] += 1
                state["peak"] = max(state["peak"], state["active"])
            time.sleep(0.06)
            return self

        def __exit__(self, *_: Any) -> None:
            with lock:
                state["active"] -= 1

        def set_content(self, _html: str) -> None:
            return None

        def eval_js(self, _expr: str) -> None:
            return None

        def capture_jpeg(self, quality: int = 89) -> bytes:
            return fake_jpeg

    monkeypatch.setattr(cm_mod, "probe_chromium_binary", lambda: "/mock/chromium")
    monkeypatch.setattr(cm_mod, "HeadlessChromiumSession", _SlowSession)
    _, preset = resolve_template_spec("stage-performance")

    errors: list[Exception] = []

    def _worker(i: int) -> None:
        try:
            render_chromium_motion_video(
                template_id="stage-performance",
                preset=preset,
                output_path=str(tmp_path / f"conc_{i}.mp4"),
                image_path=sample_assets["portrait"],
                width=320, height=180, fps=10.0, duration_sec=0.5,
            )
        except Exception as exc:
            errors.append(exc)

    threads = [threading.Thread(target=_worker, args=(i,)) for i in range(5)]
    for t in threads:
        t.start()
    for t in threads:
        t.join(timeout=60)
    assert not errors
    assert 1 <= state["peak"] <= 2


def test_presets_source_scene_not_degraded_and_all_slot_tables_complete(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验扩展模板映射至 source-scene 不再退化为普通字幕，且全 17 个场景槽位表均精确命中。"""
    from src.chromium_motion import _slot_labels_for_template
    from src.templates.presets import resolve_template_spec

    # 1. source-scene 扩展映射不再被跳过而滞留 pillow_overlay
    c1, s1 = resolve_template_spec("vertical_quote_card", renderer_override="source-scene", pack_override="liquid-prism", scene_override=0, base_preset="knowledge_blue_card")
    assert c1 == "liquid-prism" and s1["renderer"] == "liquid_glass"

    c2, s2 = resolve_template_spec("podcast_wave_card", renderer_override="source-scene", pack_override="podcast-wave", scene_override=0, base_preset="glass_star_orbit")
    assert c2 == "podcast-wave" and s2["renderer"] == "infographic"

    c3, s3 = resolve_template_spec("custom_extended_tpl", renderer_override="source-scene", pack_override="stage-performance", scene_override=2, base_preset="minimal_subtitle")
    assert c3 == "stage-breakdown" and s3["renderer"] == "chromium_motion" and s3["scene"] == 2

    c4, s4 = resolve_template_spec("custom_extended_no_pack", renderer_override="source-scene", base_preset="minimal_subtitle")
    assert c4 == "classic-performance" and s4["renderer"] == "chromium_motion"

    # 端到端渲染扩展模板，确认引擎绝非 pillow_overlay
    monkeypatch.setenv("OPC_DISABLE_CHROMIUM", "1")
    out_ext = tmp_path / "ext_source_scene.mp4"
    r_ext = client.post(
        "/internal/v1/template/render",
        headers=auth_headers,
        json={
            "template_id": "custom_extended_tpl",
            "base_preset": "minimal_subtitle",
            "renderer": "source-scene",
            "pack": "continuous-performance",
            "scene": 1,
            "image_path": sample_assets["portrait"],
            "output_path": str(out_ext),
            "width": 640, "height": 360, "fps": 10.0, "duration_sec": 0.5,
        },
    )
    assert r_ext.status_code == 200, r_ext.text
    assert r_ext.json()["render_engine"] == "vector_fallback"

    # 2. 遍历 7 套动效包全部 17 个场景，验证槽位数量精确对齐且未用默认标题重复填充
    packs_root = Path(__file__).resolve().parent.parent / "assets" / "motion-packs" / "packs"
    checked_scenes = 0
    for manifest_p in sorted(packs_root.glob("*/1.0.0/manifest.json")):
        pack_name = manifest_p.parent.parent.name
        manifest = json.loads(manifest_p.read_text(encoding="utf-8"))
        for sc_idx, sc_cfg in enumerate(manifest.get("scenes") or []):
            text_slots = [sl for sl in (sc_cfg.get("slots") or []) if sl.get("type") == "text"]
            labels = _slot_labels_for_template(
                pack_name, "唯一默认标题测试", ["要点甲", "要点乙", "要点丙"],
                pack_name=pack_name, scene_idx=sc_idx, slot_count=len(text_slots),
            )
            assert len(labels) == len(text_slots), f"{pack_name} scene {sc_idx} 槽位数不一致"
            assert labels.count("唯一默认标题测试") <= 3, f"{pack_name} scene {sc_idx} 发生默认标题重复填充"
            checked_scenes += 1
    assert checked_scenes == 17


def test_extract_tail_clip_accuracy_audio_size_and_path_security(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验 V3 POST /internal/v1/video/extract-tail-clip 的尾段精度、静音/保音、体积 < 5MB 及路径安全拦截。"""
    assert client.post(
        "/internal/v1/video/extract-tail-clip",
        json={"input_path": sample_assets["clip_a"], "output_path": str(tmp_path / "unauth.mp4")},
    ).status_code == 401

    # 1. 路径安全拦截：相对路径、.. 穿越、前导 '-' 参数注入、系统目录、符号链接逃逸与根目录白名单
    sym_etc = tmp_path / "etc_link.mp4"
    sym_etc.symlink_to("/etc/passwd")
    for bad_in, bad_out, exp_code in (
        ("relative/clip.mp4", str(tmp_path / "o.mp4"), 400),
        (str(tmp_path / ".." / "clip.mp4"), str(tmp_path / "o.mp4"), 400),
        ("-i_evil.mp4", str(tmp_path / "o.mp4"), 400),
        ("/etc/passwd", str(tmp_path / "o.mp4"), 403),
        (str(sym_etc), str(tmp_path / "o.mp4"), 403),
        (sample_assets["clip_a"], str(tmp_path / "bad.mkv"), 400),
    ):
        resp = client.post(
            "/internal/v1/video/extract-tail-clip",
            headers=auth_headers,
            json={"input_path": bad_in, "output_path": bad_out},
        )
        assert resp.status_code == exp_code, f"{bad_in} -> {resp.status_code}: {resp.text}"

    allowed_dir = tmp_path / "allowed"
    allowed_dir.mkdir()
    monkeypatch.setenv("OPC_MEDIA_ALLOWED_ROOTS", str(allowed_dir))
    r_wl = client.post(
        "/internal/v1/video/extract-tail-clip",
        headers=auth_headers,
        json={"input_path": sample_assets["clip_a"], "output_path": str(allowed_dir / "out.mp4")},
    )
    assert r_wl.status_code == 403 and r_wl.json()["error_code"] == "PATH_NOT_ALLOWED"
    monkeypatch.delenv("OPC_MEDIA_ALLOWED_ROOTS", raising=False)

    # 2. 参数范围校验：tail_sec 必须在 1.0s–5.0s（默认 2.2s）
    for bad_sec in (0.4, 5.5):
        r_range = client.post(
            "/internal/v1/video/extract-tail-clip",
            headers=auth_headers,
            json={"input_path": sample_assets["clip_a"], "output_path": str(tmp_path / "bad_dur.mp4"), "tail_sec": bad_sec},
        )
        assert r_range.status_code == 422

    # 3. 构造前 1.2s 纯红 + 后 2.6s 纯蓝（总长 3.8s，带音轨）测试视频，校验默认 2.2s 精确截取末尾纯蓝段且 actual_duration_sec >= 2.0
    rb_mp4 = tmp_path / "red_then_blue.mp4"
    subprocess.run(
        [
            resolve_ffmpeg(), "-hide_banner", "-loglevel", "error", "-y",
            "-f", "lavfi", "-i", "color=c=0xE02020:s=320x180:r=24:d=1.2",
            "-f", "lavfi", "-i", "color=c=0x2040E0:s=320x180:r=24:d=2.6",
            "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=3.8",
            "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]",
            "-map", "[v]", "-map", "2:a", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
            "-c:a", "aac", "-shortest", str(rb_mp4),
        ],
        check=True,
    )

    tail_default = tmp_path / "tail_default.mp4"
    r_def = client.post(
        "/internal/v1/video/extract-tail-clip",
        headers=auth_headers,
        json={"input_path": str(rb_mp4), "output_path": str(tail_default), "mute": True},
    )
    assert r_def.status_code == 200, r_def.text
    dd = r_def.json()
    assert dd["requested_tail_sec"] == 2.2
    assert 2.0 <= dd["actual_duration_sec"] <= 2.3 and dd["within_size_limit"] is True and dd["size_bytes"] < 5 * 1024 * 1024
    assert dd["keep_audio"] is False and dd["media"]["has_audio"] is False

    # 抽尾片首帧校验像素主色为蓝色（B >> R），证明精确裁到末尾而非首段红色
    tail_png = tmp_path / "tail_first.png"
    subprocess.run([resolve_ffmpeg(), "-hide_banner", "-loglevel", "error", "-y", "-i", str(tail_default), "-frames:v", "1", str(tail_png)], check=True)
    with Image.open(tail_png) as tim:
        mean_rgb = np.asarray(tim.convert("RGB"), dtype=np.float32).mean(axis=(0, 1))
        assert mean_rgb[2] > mean_rgb[0] + 100.0, f"尾片像素未命中末尾蓝段: {mean_rgb}"

    # 4. 保音模式 + 3.2s 尾片 + 严控体积上限测试（验证 le=5.0 放宽与 <5MB 压缩）
    tail_audio = tmp_path / "tail_audio.mp4"
    r_aud = client.post(
        "/internal/v1/video/extract-tail-clip",
        headers=auth_headers,
        json={"input_path": str(rb_mp4), "output_path": str(tail_audio), "tail_sec": 3.2, "keep_audio": True, "max_size_mb": 0.25},
    )
    assert r_aud.status_code == 200, r_aud.text
    da = r_aud.json()
    assert da["keep_audio"] is True and da["media"]["has_audio"] is True
    assert 3.0 <= da["actual_duration_sec"] <= 3.35 and da["size_bytes"] < int(0.25 * 1024 * 1024)

    # 5. 短源视频（1.5s < 2.0s）走默认 2.2s 时应如实返回 actual_duration_sec < 2.0，供上层安全降级回静态尾帧
    short_mp4 = tmp_path / "short_1_5s.mp4"
    subprocess.run(
        [
            resolve_ffmpeg(), "-hide_banner", "-loglevel", "error", "-y",
            "-f", "lavfi", "-i", "color=c=0x208060:s=320x180:r=24:d=1.5",
            "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", str(short_mp4),
        ],
        check=True,
    )
    tail_short = tmp_path / "tail_short.mp4"
    r_short = client.post(
        "/internal/v1/video/extract-tail-clip",
        headers=auth_headers,
        json={"input_path": str(short_mp4), "output_path": str(tail_short)},
    )
    assert r_short.status_code == 200, r_short.text
    ds = r_short.json()
    assert 1.35 <= ds["actual_duration_sec"] <= 1.65 and ds["actual_duration_sec"] < 2.0


def test_face_enhance_v5_gate_boundary_no_flicker_and_eval(
    client: TestClient, auth_headers: dict[str, str], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验 V5 轻量人脸增强的参数门控零侵入、YuNet 远景锐化增益、ROI 边界安全与序列防闪烁平滑。"""
    import src.face_enhance as fe_mod
    from src.face_enhance import (
        FaceEnhanceConfig,
        enhance_face_roi_bgr,
        evaluate_face_enhance_sequence,
    )

    distant_bgr = _make_synthetic_portrait(w=1280, h=720, cx=640, cy=300, scale=1.0)

    # 1. 参数门控关闭时 100% 零修改直通返回，且不会触发 YuNet 推理
    with monkeypatch.context() as mp:
        mp.setattr(fe_mod, "_detect_faces_yunet", lambda _b: (_ for _ in ()).throw(AssertionError("门控关闭不应调用 YuNet")))
        gated_out, gated_meta = enhance_face_roi_bgr(distant_bgr, enabled=False)
        assert gated_meta["applied"] is False and gated_meta["reason"] == "disabled_by_gate"
        assert np.array_equal(gated_out, distant_bgr)

    r_gate = client.post(
        "/internal/v1/video/face-enhance-eval",
        headers=auth_headers,
        json={"input_path": str(tmp_path / "unused.mp4"), "output_path": str(tmp_path / "unused_out.mp4"), "enabled": False},
    )
    assert r_gate.status_code == 200 and r_gate.json()["applied"] is False

    # 2. 使用真实 YuNet 推理，评估远景人像序列（含横向缓移与无接缝验证）
    seq_frames = [_make_synthetic_portrait(w=1280, h=720, cx=620 + i * 4, cy=300, scale=1.0) for i in range(6)]
    eval_res = evaluate_face_enhance_sequence(seq_frames, enabled=True, config=FaceEnhanceConfig(enabled=True))
    assert eval_res["enhanced_frames"] == 6
    assert eval_res["sharpness_gain_ratio"] > 1.05
    assert eval_res["boundary_max_diff"] == 0.0
    assert eval_res["temporal_flicker_ratio"] <= 1.35

    # 验证单帧非人脸边缘背景像素零改变
    single_out, single_meta = enhance_face_roi_bgr(distant_bgr, enabled=True)
    assert single_meta["applied"] is True and single_meta["faces_enhanced"] >= 1
    assert np.array_equal(single_out[:80, :80], distant_bgr[:80, :80])

    # 3. 边界越界保护测试：负坐标框、右/下边缘溢出框与近景大脸门控跳过
    edge_bgr = _make_synthetic_portrait(w=320, h=180, cx=160, cy=90, scale=0.8)
    with monkeypatch.context() as mp:
        mp.setattr(fe_mod, "_detect_faces_yunet", lambda _b: [(-12, -10, 48, 54, 0.2), (288, 145, 52, 50, 0.8)])
        edge_out, edge_meta = enhance_face_roi_bgr(edge_bgr, enabled=True, config=FaceEnhanceConfig(enabled=True, max_face_ratio=0.45))
        assert edge_meta["applied"] is True and edge_meta["faces_enhanced"] == 2
        for x0, y0, x1, y1 in edge_meta["rois"]:
            assert 0 <= x0 < x1 <= 320 and 0 <= y0 < y1 <= 180
        assert edge_out.shape == edge_bgr.shape

        # 近景特写大脸（占短边 > 30%）在 long_shot_only=True 时应安全跳过避免过度锐化皮肤纹理
        mp.setattr(fe_mod, "_detect_faces_yunet", lambda _b: [(60, 10, 160, 160, 0.5)])
        closeup_out, closeup_meta = enhance_face_roi_bgr(edge_bgr, enabled=True, config=FaceEnhanceConfig(enabled=True, long_shot_only=True))
        assert closeup_meta["applied"] is False and np.array_equal(closeup_out, edge_bgr)

    # 4. 验证瞬时漏检（Dropout）平滑淡出不突跳，以及 /video/face-enhance-eval 端到端 MP4 输出
    calls = {"idx": 0}
    real_detect = fe_mod._detect_faces_yunet

    def _dropout_detect(bgr: np.ndarray) -> list[tuple[int, int, int, int, float]]:
        calls["idx"] += 1
        if calls["idx"] == 3:
            return []
        return real_detect(bgr)

    with monkeypatch.context() as mp:
        mp.setattr(fe_mod, "_detect_faces_yunet", _dropout_detect)
        drop_eval = evaluate_face_enhance_sequence(seq_frames[:5], enabled=True)
        assert drop_eval["enhanced_frames"] == 5 and drop_eval["temporal_flicker_ratio"] <= 1.35

    vid_in = tmp_path / "distant_face.mp4"
    cmd = [
        resolve_ffmpeg(), "-hide_banner", "-loglevel", "error", "-y",
        "-f", "rawvideo", "-pix_fmt", "bgr24", "-s", "1280x720", "-r", "12", "-i", "pipe:0",
        "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", str(vid_in),
    ]
    proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    assert proc.stdin is not None
    for fr in seq_frames:
        proc.stdin.write(fr.tobytes())
    proc.stdin.close()
    assert proc.wait(timeout=30) == 0

    vid_out = tmp_path / "distant_face_enh.mp4"
    r_eval = client.post(
        "/internal/v1/video/face-enhance-eval",
        headers=auth_headers,
        json={"input_path": str(vid_in), "output_path": str(vid_out), "enabled": True},
    )
    assert r_eval.status_code == 200, r_eval.text
    de = r_eval.json()
    assert de["applied"] is True and de["enhanced_frames"] == 6 and de["media"]["has_video"] is True
