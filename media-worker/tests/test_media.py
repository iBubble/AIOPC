"""AI-OPC Python 媒体侧车全量 9 大接口与鉴权端到端实测套件。"""

from __future__ import annotations

import json
import zipfile
from pathlib import Path
from typing import Any

import numpy as np
from fastapi.testclient import TestClient
from PIL import Image


def test_healthz_and_auth_401(client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any]) -> None:
    """校验 /healthz 免鉴权及内部路由缺失/错误 X-Internal-Token 均返回 401。"""
    resp = client.get("/healthz")
    assert resp.status_code == 200
    body = resp.json()
    assert body["ok"] is True
    assert body["ffmpeg_ready"] is True
    assert body["cjk_font_ready"] is True
    assert body["token_configured"] is True

    # 缺失令牌 -> 401
    r_missing = client.post("/internal/v1/probe", json={"path": sample_assets["clip_a"]})
    assert r_missing.status_code == 401

    # 错误令牌 -> 401
    r_wrong = client.post(
        "/internal/v1/probe",
        headers={"X-Internal-Token": "wrong-token"},
        json={"path": sample_assets["clip_a"]},
    )
    assert r_wrong.status_code == 401

    # 合法令牌 -> 200
    r_ok = client.post("/internal/v1/probe", headers=auth_headers, json={"path": sample_assets["clip_a"]})
    assert r_ok.status_code == 200


def test_probe_video_audio_image(client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any]) -> None:
    """校验视频、音频、图片三类媒体的探针字段完整性与准确性。"""
    r_vid = client.post("/internal/v1/probe", headers=auth_headers, json={"path": sample_assets["clip_a"]})
    assert r_vid.status_code == 200
    v = r_vid.json()
    assert v["media_type"] == "video"
    assert v["width"] == 640 and v["height"] == 360
    assert v["fps"] >= 23.0
    assert 1.8 <= v["duration_sec"] <= 2.3
    assert v["has_video"] is True and v["has_audio"] is True
    assert v["audio_sample_rate"] == 44100
    assert v["size_bytes"] > 0

    r_aud = client.post("/internal/v1/probe", headers=auth_headers, json={"path": sample_assets["long_wav"]})
    assert r_aud.status_code == 200
    a = r_aud.json()
    assert a["media_type"] == "audio"
    assert a["audio_sample_rate"] == 16000 and a["audio_channels"] == 1
    assert 4.6 <= a["duration_sec"] <= 5.0

    r_img = client.post("/internal/v1/probe", headers=auth_headers, json={"path": sample_assets["grid_img"]})
    assert r_img.status_code == 200
    im = r_img.json()
    assert im["media_type"] == "image" and im["width"] == 900 and im["height"] == 600


def test_thumbnail_video_and_image(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验视频抽帧缩略图与图片缩略图均严格保持原始纵横比。"""
    out_jpg = tmp_path / "thumb_video.jpg"
    r1 = client.post(
        "/internal/v1/thumbnail",
        headers=auth_headers,
        json={"input_path": sample_assets["clip_a"], "output_path": str(out_jpg), "time_sec": 0.5, "max_width": 320, "max_height": 320},
    )
    assert r1.status_code == 200
    d1 = r1.json()
    assert d1["width"] == 320 and d1["height"] == 180 and d1["format"] == "jpeg"
    assert out_jpg.is_file() and out_jpg.stat().st_size > 500

    out_png = tmp_path / "thumb_img.png"
    r2 = client.post(
        "/internal/v1/thumbnail",
        headers=auth_headers,
        json={"input_path": sample_assets["grid_img"], "output_path": str(out_png), "max_width": 300, "max_height": 300, "format": "png"},
    )
    assert r2.status_code == 200
    d2 = r2.json()
    assert d2["width"] == 300 and d2["height"] == 200 and d2["format"] == "png"


def test_frames_grid_split_and_uniform(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验 9 宫格拆格+裁边+清除左上角镜号，以及视频均匀抽帧。"""
    grid_dir = tmp_path / "grid_cells"
    r_grid = client.post(
        "/internal/v1/frames",
        headers=auth_headers,
        json={
            "input_path": sample_assets["grid_img"],
            "output_dir": str(grid_dir),
            "mode": "grid_split",
            "grid_count": 9,
            "crop_margin": 0.05,
            "clear_corner_ratio": 0.22,
            "image_format": "png",
        },
    )
    assert r_grid.status_code == 200
    dg = r_grid.json()
    assert dg["count"] == 9 and dg["cols"] == 3 and dg["rows"] == 3
    # 验证第 1 格左上角原纯白镜号区域 (255,255,255) 已被邻域蓝色平滑替换
    with Image.open(dg["frames"][0]["path"]) as cell1:
        assert cell1.width == 270 and cell1.height == 180
        corner_mean = np.array(cell1.crop((4, 4, 24, 24))).mean()
        assert corner_mean < 160.0

    uni_dir = tmp_path / "uniform_frames"
    r_uni = client.post(
        "/internal/v1/frames",
        headers=auth_headers,
        json={"input_path": sample_assets["clip_a"], "output_dir": str(uni_dir), "mode": "uniform", "max_frames": 4},
    )
    assert r_uni.status_code == 200
    assert r_uni.json()["count"] == 4


def test_scene_detect_and_upscale(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验换镜切点检测精度及 720p Lanczos+hqdn3d+unsharp 超分增强。"""
    r_sc = client.post(
        "/internal/v1/scene-detect",
        headers=auth_headers,
        json={"input_path": sample_assets["scene_video"], "threshold": 0.25, "min_scene_sec": 0.5, "sample_fps": 10.0},
    )
    assert r_sc.status_code == 200
    sc = r_sc.json()
    assert len(sc["cuts"]) >= 1
    assert any(1.4 <= c["timestamp_sec"] <= 2.2 for c in sc["cuts"])
    assert len(sc["segments"]) >= 2

    up_mp4 = tmp_path / "upscaled_720p.mp4"
    r_up = client.post(
        "/internal/v1/upscale",
        headers=auth_headers,
        json={
            "input_path": sample_assets["clip_a"],
            "output_path": str(up_mp4),
            "target_resolution": "720p",
            "preset": "ultrafast",
            "keyframe_enhance": True,
            "keyframe_lora": "qwen2511-upscale-2k",
        },
    )
    assert r_up.status_code == 200
    up = r_up.json()
    assert up["output_size"] == [1280, 720]
    assert "lanczos" in up["filter_chain"] and "hqdn3d" in up["filter_chain"] and "unsharp" in up["filter_chain"]
    assert up["keyframe_enhance"]["requested"] is True
    assert up["media"]["width"] == 1280 and up["media"]["height"] == 720 and up["media"]["has_audio"] is True


def test_audio_segment_and_sync_offset(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验长音频定长/静音分段 WAV 生成及多机位互相关 +350ms 偏移精度。"""
    seg_fixed = tmp_path / "seg_fixed"
    r_fix = client.post(
        "/internal/v1/audio/segment",
        headers=auth_headers,
        json={"input_path": sample_assets["long_wav"], "output_dir": str(seg_fixed), "segment_sec": 2.0, "mode": "fixed"},
    )
    assert r_fix.status_code == 200
    assert r_fix.json()["count"] >= 2
    assert all(Path(s["path"]).is_file() for s in r_fix.json()["segments"])

    seg_sil = tmp_path / "seg_silence"
    r_sil = client.post(
        "/internal/v1/audio/segment",
        headers=auth_headers,
        json={"input_path": sample_assets["long_wav"], "output_dir": str(seg_sil), "segment_sec": 3.0, "mode": "silence"},
    )
    assert r_sil.status_code == 200
    assert r_sil.json()["silence_midpoints_found"] >= 1
    assert r_sil.json()["count"] == 2

    # 精确校验 +350ms 延迟偏移（允许误差 <= 5ms）
    r_sync = client.post(
        "/internal/v1/audio/sync-offset",
        headers=auth_headers,
        json={"reference_path": sample_assets["ref_wav"], "target_path": sample_assets["tgt_wav"], "sample_rate": 16000},
    )
    assert r_sync.status_code == 200
    sync = r_sync.json()
    assert sync["is_valid"] is True
    assert abs(sync["offset_ms"] - 350.0) <= 5.0
    assert sync["confidence"] >= 0.7


def test_video_concat_and_faceless_align(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验多段数字人无痕拼接+换原声，及不露脸配音短画面循环/长画面截短对齐。"""
    merged = tmp_path / "concat_replaced.mp4"
    r_cat = client.post(
        "/internal/v1/video/concat",
        headers=auth_headers,
        json={
            "input_paths": [sample_assets["clip_a"], sample_assets["clip_b"]],
            "output_path": str(merged),
            "mode": "concat",
            "replace_audio_path": sample_assets["long_wav"],
        },
    )
    assert r_cat.status_code == 200
    c_meta = r_cat.json()["media"]
    assert c_meta["has_video"] is True and c_meta["has_audio"] is True
    assert 3.7 <= c_meta["duration_sec"] <= 4.3

    # 短视频 (2.0s) 对齐长音频 (4.8s) -> 应自动循环补足至 ~4.8s
    looped = tmp_path / "faceless_looped.mp4"
    r_loop = client.post(
        "/internal/v1/video/concat",
        headers=auth_headers,
        json={
            "input_paths": [sample_assets["clip_a"]],
            "output_path": str(looped),
            "mode": "faceless_align",
            "replace_audio_path": sample_assets["long_wav"],
        },
    )
    assert r_loop.status_code == 200
    assert r_loop.json()["alignment_action"] == "looped"
    assert 4.5 <= r_loop.json()["media"]["duration_sec"] <= 5.1

    # 长视频 (4.0s) 对齐短音频 (2.0s clip_a 音轨) -> 应截短至 ~2.0s
    trimmed = tmp_path / "faceless_trimmed.mp4"
    r_trim = client.post(
        "/internal/v1/video/concat",
        headers=auth_headers,
        json={
            "input_paths": [sample_assets["clip_a"], sample_assets["clip_b"]],
            "output_path": str(trimmed),
            "mode": "faceless_align",
            "replace_audio_path": sample_assets["clip_a"],
        },
    )
    assert r_trim.status_code == 200
    assert r_trim.json()["alignment_action"] == "trimmed"
    assert 1.8 <= r_trim.json()["media"]["duration_sec"] <= 2.3


def test_template_render_glass_star_orbit_and_talking_notes(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """实测玻璃星轨口播（视频+RMBG优雅降级）与口播笔记（人像图+音频）真实 MP4 渲染并探针验收。"""
    r_tpls = client.get("/internal/v1/templates", headers=auth_headers)
    assert r_tpls.status_code == 200
    tpl_ids = {t["id"] for t in r_tpls.json()["templates"]}
    assert {"glass_star_orbit", "talking_notes", "knowledge_blue_card", "beauty_fast", "minimal_subtitle", "cinema_margin"} <= tpl_ids

    # 1. 玻璃星轨口播：源视频 + 开场压头字 + 4阶段胶囊 + 3D虚线星轨 + 浮卡 + 双行字幕
    gso_mp4 = tmp_path / "glass_star_orbit.mp4"
    r_gso = client.post(
        "/internal/v1/template/render",
        headers=auth_headers,
        json={
            "template_id": "glass_star_orbit",
            "video_path": sample_assets["clip_a"],
            "output_path": str(gso_mp4),
            "width": 640,
            "height": 360,
            "fps": 15.0,
            "enable_rmbg": True,
            "config": {
                "hero_title": "口播 | 数字人",
                "hero_eyebrow": "画面示例",
                "hero_duration_sec": 1.2,
                "stages": ["01素材", "02包装", "03成片", "04场景"],
                "subtitles": [{"start_sec": 0.0, "end_sec": 2.0, "text": "AI-OPC 玻璃星轨口播模板自动渲染真实成片测试"}],
            },
        },
    )
    assert r_gso.status_code == 200
    gso = r_gso.json()
    assert gso["rmbg"]["applied"] is False  # RMBG 不可达时优雅降级不报错
    p_gso = client.post("/internal/v1/probe", headers=auth_headers, json={"path": str(gso_mp4)}).json()
    assert p_gso["width"] == 640 and p_gso["height"] == 360
    assert p_gso["video_codec"] == "h264" and p_gso["has_audio"] is True
    assert 1.8 <= p_gso["duration_sec"] <= 2.3

    # 2. 口播笔记：静态人像图 + 驱动音频合成真实带音轨 MP4
    notes_mp4 = tmp_path / "talking_notes.mp4"
    r_notes = client.post(
        "/internal/v1/template/render",
        headers=auth_headers,
        json={
            "template_id": "talking_notes",
            "image_path": sample_assets["portrait"],
            "audio_path": sample_assets["long_wav"],
            "output_path": str(notes_mp4),
            "width": 640,
            "height": 360,
            "fps": 15.0,
            "duration_sec": 2.0,
            "config": {
                "eyebrow": "本期口播",
                "topic": "数字人口播笔记",
                "subtitles": [{"start_sec": 0.0, "end_sec": 2.0, "text": "静态人像与音频一键合成带编号浮卡的口播笔记成片"}],
            },
        },
    )
    assert r_notes.status_code == 200
    p_notes = client.post("/internal/v1/probe", headers=auth_headers, json={"path": str(notes_mp4)}).json()
    assert p_notes["width"] == 640 and p_notes["height"] == 360
    assert p_notes["video_codec"] == "h264" and p_notes["has_audio"] is True
    assert 1.8 <= p_notes["duration_sec"] <= 2.3

    # 3. 烟雾验证其余 4 模板均能正常渲染有效 MP4
    for tid in ("knowledge_blue_card", "beauty_fast", "minimal_subtitle", "cinema_margin"):
        out_p = tmp_path / f"{tid}.mp4"
        r = client.post(
            "/internal/v1/template/render",
            headers=auth_headers,
            json={
                "template_id": tid,
                "image_path": sample_assets["portrait"],
                "output_path": str(out_p),
                "width": 480,
                "height": 270,
                "fps": 12.0,
                "duration_sec": 0.8,
                "enable_rmbg": False,
                "config": {"topic": tid, "subtitles": [{"start_sec": 0.0, "end_sec": 0.8, "text": f"模板 {tid} 字幕验证"}]},
            },
        )
        assert r.status_code == 200 and out_p.is_file() and out_p.stat().st_size > 1000


def test_export_jianying_zip_and_otio(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验剪映专业版草稿 ZIP 结构与 OpenTimelineIO Schema 0.16 标准 JSON。"""
    clips = [
        {"name": "shot_01", "media_path": sample_assets["clip_a"], "track_type": "video", "source_in_sec": 0.0, "duration_sec": 2.0, "timeline_start_sec": 0.0},
        {"name": "shot_02", "media_path": sample_assets["clip_b"], "track_type": "video", "source_in_sec": 0.2, "duration_sec": 1.8, "timeline_start_sec": 2.5},
        {"name": "voice_01", "media_path": sample_assets["long_wav"], "track_type": "audio", "source_in_sec": 0.0, "duration_sec": 4.3, "timeline_start_sec": 0.0},
    ]
    subs = [
        {"start_sec": 0.0, "end_sec": 2.0, "text": "第一句中文字幕"},
        {"start_sec": 2.5, "end_sec": 4.3, "text": "第二句中文字幕"},
    ]

    jy_zip = tmp_path / "opc_jianying_draft.zip"
    r_jy = client.post(
        "/internal/v1/export/jianying",
        headers=auth_headers,
        json={"project_name": "OPC测试工程", "output_zip_path": str(jy_zip), "width": 1280, "height": 720, "fps": 30.0, "clips": clips, "subtitles": subs},
    )
    assert r_jy.status_code == 200
    assert jy_zip.is_file()
    with zipfile.ZipFile(jy_zip, "r") as zf:
        names = set(zf.namelist())
        assert {"draft_content.json", "draft_meta_info.json", "README_路径说明.txt"} <= names
        dc = json.loads(zf.read("draft_content.json").decode("utf-8"))
        dm = json.loads(zf.read("draft_meta_info.json").decode("utf-8"))
        assert dc["canvas_config"]["width"] == 1280 and dc["duration"] == 4_300_000
        assert len(dc["materials"]["videos"]) == 2 and len(dc["materials"]["audios"]) == 1 and len(dc["materials"]["texts"]) == 2
        assert dm["draft_id"] == dc["id"] and dm["draft_name"] == "OPC测试工程"

    otio_file = tmp_path / "opc_timeline.otio"
    r_otio = client.post(
        "/internal/v1/export/otio",
        headers=auth_headers,
        json={"project_name": "OPC_OTIO_Test", "output_path": str(otio_file), "fps": 30.0, "clips": clips, "subtitles": subs},
    )
    assert r_otio.status_code == 200
    otio_data = json.loads(otio_file.read_text(encoding="utf-8"))
    assert otio_data["OTIO_SCHEMA"] == "Timeline.1"
    assert otio_data["metadata"]["otio_schema_version"] == "0.16"
    assert otio_data["tracks"]["OTIO_SCHEMA"] == "Stack.1"
    v_track = otio_data["tracks"]["children"][0]
    assert v_track["OTIO_SCHEMA"] == "Track.1" and v_track["kind"] == "Video"
    # 两段视频之间留了 0.5s 空隙，应自动插入 Gap.1
    schemas = [ch["OTIO_SCHEMA"] for ch in v_track["children"]]
    assert schemas == ["Clip.2", "Gap.1", "Clip.2"]
    assert len(v_track["markers"]) == 2 and v_track["markers"][0]["OTIO_SCHEMA"] == "Marker.2"


def test_go_client_contract_compatibility(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: Any
) -> None:
    """校验与 Go 后端 internal/media/client.go 字段契约 100% 兼容及空令牌 503 拒绝。"""
    # Go Client.Probe 传递 input_path
    r_p = client.post("/internal/v1/probe", headers=auth_headers, json={"input_path": sample_assets["clip_a"]})
    assert r_p.status_code == 200 and r_p.json()["width"] == 640

    # Go Client.Thumbnail 传递 max_side
    t_out = tmp_path / "go_thumb.jpg"
    r_t = client.post(
        "/internal/v1/thumbnail",
        headers=auth_headers,
        json={"input_path": sample_assets["clip_a"], "output_path": str(t_out), "time_sec": 0.2, "max_side": 240},
    )
    assert r_t.status_code == 200 and r_t.json()["width"] == 240 and r_t.json()["height"] == 135

    # Go Client.SceneDetect 零值 threshold=0 自动使用默认 0.30
    r_s = client.post(
        "/internal/v1/scene-detect",
        headers=auth_headers,
        json={"input_path": sample_assets["scene_video"], "threshold": 0.0},
    )
    assert r_s.status_code == 200 and len(r_s.json()["cuts"]) >= 1

    # 未配置 INTERNAL_MEDIA_TOKEN 时返回 503 拒绝访问
    monkeypatch.setenv("INTERNAL_MEDIA_TOKEN", "")
    r_503 = client.post("/internal/v1/probe", headers=auth_headers, json={"input_path": sample_assets["clip_a"]})
    assert r_503.status_code == 503


def test_rmbg_foreground_applied_and_negative_sync_offset(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: Any
) -> None:
    """校验 RMBG 成功返回透明前景时压头大字景深合成生效，及负向多机位同步偏移精度。"""
    from PIL import ImageDraw
    from src.rmbg_client import RmbgResult
    from src.templates import renderer as tpl_renderer

    fg = Image.new("RGBA", (640, 360), (0, 0, 0, 0))
    d = ImageDraw.Draw(fg)
    d.ellipse((250, 50, 390, 190), fill=(240, 200, 180, 255))
    d.rounded_rectangle((200, 190, 440, 360), radius=36, fill=(70, 100, 175, 255))
    monkeypatch.setattr(
        tpl_renderer,
        "fetch_foreground_mask",
        lambda frame, size, endpoint_override=None: RmbgResult(applied=True, foreground=fg, reason="ok", elapsed_ms=12),
    )

    out_mp4 = tmp_path / "glass_rmbg_ok.mp4"
    r = client.post(
        "/internal/v1/template/render",
        headers=auth_headers,
        json={
            "template_id": "glass_star_orbit",
            "image_path": sample_assets["portrait"],
            "audio_path": sample_assets["long_wav"],
            "output_path": str(out_mp4),
            "width": 640,
            "height": 360,
            "fps": 12.0,
            "duration_sec": 1.2,
            "enable_rmbg": True,
            "config": {"hero_title": "景深压字", "hero_duration_sec": 1.0},
        },
    )
    assert r.status_code == 200
    assert r.json()["rmbg"]["applied"] is True
    assert r.json()["media"]["width"] == 640 and r.json()["media"]["has_audio"] is True

    # 反向互相关（target 比 reference 提前 350ms -> 应计算约 -350ms）
    r_neg = client.post(
        "/internal/v1/audio/sync-offset",
        headers=auth_headers,
        json={"reference_path": sample_assets["tgt_wav"], "target_path": sample_assets["ref_wav"], "sample_rate": 16000},
    )
    assert r_neg.status_code == 200
    assert abs(r_neg.json()["offset_ms"] - (-350.0)) <= 5.0


def test_grid_6_keyframe_and_jianying_bundle_media(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验 6 宫格 (3x2) 拆格、关键帧抽帧及剪映 bundle_media 随包打包路径占位符。"""
    r_g6 = client.post(
        "/internal/v1/frames",
        headers=auth_headers,
        json={"input_path": sample_assets["grid_img"], "output_dir": str(tmp_path / "g6"), "mode": "grid_split", "grid_count": 6},
    )
    assert r_g6.status_code == 200 and r_g6.json()["cols"] == 3 and r_g6.json()["rows"] == 2 and r_g6.json()["count"] == 6

    r_kf = client.post(
        "/internal/v1/frames",
        headers=auth_headers,
        json={"input_path": sample_assets["scene_video"], "output_dir": str(tmp_path / "kf"), "mode": "keyframe", "max_frames": 5},
    )
    assert r_kf.status_code == 200 and r_kf.json()["count"] >= 1

    z_path = tmp_path / "bundled_draft.zip"
    r_jb = client.post(
        "/internal/v1/export/jianying",
        headers=auth_headers,
        json={
            "project_name": "打包测试",
            "output_path": str(z_path),
            "clips": [{"name": "c1", "media_path": sample_assets["clip_a"], "track_type": "video", "duration_sec": 2.0}],
            "bundle_media": True,
        },
    )
    assert r_jb.status_code == 200
    with zipfile.ZipFile(z_path, "r") as zf:
        names = zf.namelist()
        assert any(n.startswith("media/") for n in names)
        dc = json.loads(zf.read("draft_content.json").decode("utf-8"))
        assert dc["materials"]["videos"][0]["path"].startswith("##_draftpath_placeholder_")


def test_depth_edit_render_doc_extract_and_muted_trim_concat(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验新增 /depth、/video/edit-render、/doc/extract-text 与 /video/concat(mute+trim_durations)。"""
    # 1. 结构化时序深度视频提取（无音轨且真实有效帧）
    depth_mp4 = tmp_path / "depth_out.mp4"
    r_depth = client.post(
        "/internal/v1/depth",
        headers=auth_headers,
        json={"input_path": sample_assets["clip_a"], "output_path": str(depth_mp4), "max_width": 320, "enable_rmbg": False},
    )
    assert r_depth.status_code == 200, r_depth.text
    dd = r_depth.json()
    assert dd["mode"] == "structural_temporal_depth" and dd["frame_count"] >= 10
    assert dd["media"]["has_video"] is True and dd["media"]["has_audio"] is False

    # 2. 整工程精裁、构图裁切与音量/字幕渲染
    edit_mp4 = tmp_path / "edit_out.mp4"
    r_edit = client.post(
        "/internal/v1/video/edit-render",
        headers=auth_headers,
        json={
            "output_path": str(edit_mp4),
            "aspect_ratio": "9:16",
            "fps": 24,
            "volume": 1.1,
            "clips": [
                {"input_path": sample_assets["clip_a"], "start_sec": 0.2, "end_sec": 1.0, "crop_mode": "fill", "volume": 1.0},
                {"input_path": sample_assets["clip_a"], "start_sec": 1.0, "end_sec": 1.7, "crop_mode": "fit", "volume": 0.8},
            ],
            "subtitles": [{"start_sec": 0.1, "end_sec": 1.2, "text": "OPC工作站精裁字幕"}],
        },
    )
    assert r_edit.status_code == 200, r_edit.text
    ed = r_edit.json()
    assert ed["clip_count"] == 2 and ed["media"]["width"] == 720 and ed["media"]["height"] == 1280
    assert 1.2 <= ed["media"]["duration_sec"] <= 1.9

    # 3. 强制静音 + 每段精准裁切拼接
    muted_mp4 = tmp_path / "muted_trim.mp4"
    r_mc = client.post(
        "/internal/v1/video/concat",
        headers=auth_headers,
        json={
            "input_paths": [sample_assets["clip_a"], sample_assets["clip_a"]],
            "output_path": str(muted_mp4),
            "mode": "concat",
            "mute": True,
            "trim_durations": [0.6, 0.5],
        },
    )
    assert r_mc.status_code == 200, r_mc.text
    md = r_mc.json()["media"]
    assert md["has_video"] is True and md["has_audio"] is False
    assert 0.9 <= md["duration_sec"] <= 1.4

    # 4. 文档纯文本安全提取（DOCX XML + TXT）
    docx_path = tmp_path / "sample.docx"
    with zipfile.ZipFile(docx_path, "w") as zf:
        zf.writestr(
            "word/document.xml",
            '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">'
            "<w:body><w:p><w:r><w:t>OPC工作站年度营销策划案</w:t></w:r></w:p></w:body></w:document>",
        )
    r_doc = client.post(
        "/internal/v1/doc/extract-text",
        headers=auth_headers,
        json={"input_path": str(docx_path)},
    )
    assert r_doc.status_code == 200, r_doc.text
    assert "OPC工作站年度营销策划案" in r_doc.json()["text"]
    assert r_doc.json()["extractor"] == "docx_xml"


def test_video_concat_sfx_and_bgm_mix(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验多段精裁保留各段音效(de-click)并叠加循环 BGM 混音，以及仅铺 BGM 模式。"""
    mix_mp4 = tmp_path / "sfx_bgm_mix.mp4"
    r_mix = client.post(
        "/internal/v1/video/concat",
        headers=auth_headers,
        json={
            "input_paths": [sample_assets["clip_a"], sample_assets["clip_b"]],
            "output_path": str(mix_mp4),
            "mode": "concat",
            "mute": False,
            "audio_declick": True,
            "trim_durations": [1.2, 1.2],
            "bgm_path": sample_assets["long_wav"],
            "bgm_volume": 0.30,
        },
    )
    assert r_mix.status_code == 200, r_mix.text
    d_mix = r_mix.json()
    assert d_mix["bgm_applied"] is True
    assert d_mix["media"]["has_video"] is True and d_mix["media"]["has_audio"] is True
    assert 2.1 <= d_mix["media"]["duration_sec"] <= 2.7

    bgm_only_mp4 = tmp_path / "bgm_only.mp4"
    r_bgm = client.post(
        "/internal/v1/video/concat",
        headers=auth_headers,
        json={
            "input_paths": [sample_assets["clip_a"], sample_assets["clip_b"]],
            "output_path": str(bgm_only_mp4),
            "mode": "concat",
            "mute": True,
            "trim_durations": [0.8, 0.8],
            "bgm_path": sample_assets["long_wav"],
            "bgm_volume": 0.80,
        },
    )
    assert r_bgm.status_code == 200, r_bgm.text
    d_bgm = r_bgm.json()
    assert d_bgm["bgm_applied"] is True
    assert d_bgm["media"]["has_video"] is True and d_bgm["media"]["has_audio"] is True
    assert 1.3 <= d_bgm["media"]["duration_sec"] <= 1.9


def test_video_concat_chain_dedup_and_speed_fit(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验连续镜头的去重首帧(trim_start_frames=1)、变速精准时长收敛(fast/slow)与去爆音混音拼接。"""
    chain_mp4 = tmp_path / "chain_speed_fit.mp4"
    r_chain = client.post(
        "/internal/v1/video/concat",
        headers=auth_headers,
        json={
            "input_paths": [sample_assets["clip_a"], sample_assets["clip_b"]],
            "output_path": str(chain_mp4),
            "mode": "concat",
            "crf": 16,
            "mute": False,
            "audio_declick": True,
            "trim_start_frames": [0, 1],
            "trim_durations": [0.9, 1.4],
            "fit_modes": ["speed", "speed"],
            "bgm_path": sample_assets["long_wav"],
            "bgm_volume": 0.30,
        },
    )
    assert r_chain.status_code == 200, r_chain.text
    dc = r_chain.json()
    assert dc["bgm_applied"] is True
    assert dc["media"]["has_video"] is True and dc["media"]["has_audio"] is True
    # clip_a -> 0.9s，clip_b(去1帧后速度压缩) -> 1.4s，合计精确落于 2.3s 左右（彻底防止尾帧克隆回 4.0s）
    assert 2.15 <= dc["media"]["duration_sec"] <= 2.45, f"unexpected duration: {dc['media']}"

    slow_trim_mp4 = tmp_path / "chain_slow_and_trim.mp4"
    r_slow = client.post(
        "/internal/v1/video/concat",
        headers=auth_headers,
        json={
            "input_paths": [sample_assets["clip_a"], sample_assets["clip_b"]],
            "output_path": str(slow_trim_mp4),
            "mode": "concat",
            "crf": 16,
            "mute": False,
            "audio_declick": True,
            "trim_start_frames": [0, 1],
            "trim_durations": [2.6, 1.0],
            "fit_modes": ["speed", "trim"],
        },
    )
    assert r_slow.status_code == 200, r_slow.text
    ds = r_slow.json()
    assert ds["media"]["has_video"] is True and ds["media"]["has_audio"] is True
    # clip_a(慢放至2.6s) + clip_b(去1帧原速截断至1.0s) = 3.6s
    assert 3.45 <= ds["media"]["duration_sec"] <= 3.75, f"unexpected slow+trim duration: {ds['media']}"
