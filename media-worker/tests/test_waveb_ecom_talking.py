"""Wave B 纯 CPU 媒体侧车实测套件：电商超长图/3:4延展、口播19套解耦、译中、信息图4引擎、SDF光流与Chromium双轨降级。"""

from __future__ import annotations

import json
import subprocess
from pathlib import Path
from typing import Any

import numpy as np
import pytest
from fastapi.testclient import TestClient
from PIL import Image, ImageDraw

from src.chromium_motion import _build_pack_html, _inject_safe_slots, _slot_labels_for_template
from src.media_env import resolve_ffmpeg
from src.rmbg_client import RmbgResult
from src.templates import renderer as tpl_renderer
from src.templates.glass_orbit_sdf import compose_blurred_stage, render_sdf_frosted_plate
from src.templates.infographic_utils import build_infographic_segments
from src.templates.vector_scenes import SCENE_RENDERERS
from src.templates.vector_scenes_a import SceneCtx


def _make_ecom_assets(root: Path) -> dict[str, Any]:
    """构建电商超长图与 3:4 延展测试所需的商品母图、主图集与详情图集。"""
    master = root / "master.png"
    m_img = Image.new("RGB", (600, 600), (22, 48, 86))
    ImageDraw.Draw(m_img).rounded_rectangle((120, 100, 480, 500), radius=36, fill=(235, 130, 60))
    m_img.save(master, format="PNG")

    main_paths: list[str] = []
    detail_paths: list[str] = []
    for i in range(4):
        mp = root / f"main_{i + 1}.png"
        im = Image.new("RGB", (480, 480), (40 + i * 35, 90 + i * 20, 175 - i * 25))
        ImageDraw.Draw(im).ellipse((120, 120, 360, 360), fill=(240, 210, 90))
        im.save(mp, format="PNG")
        main_paths.append(str(mp))

        dp = root / f"detail_{i + 1}.png"
        di = Image.new("RGB", (480, 640), (95 + i * 25, 45 + i * 30, 110 + i * 15))
        ImageDraw.Draw(di).rectangle((90, 140, 390, 500), fill=(210, 235, 245))
        di.save(dp, format="PNG")
        detail_paths.append(str(dp))

    wide_src = root / "wide_16x9.png"
    w_im = Image.new("RGB", (640, 360), (28, 122, 168))
    ImageDraw.Draw(w_im).rectangle((180, 60, 460, 300), fill=(236, 72, 62))
    w_im.save(wide_src, format="PNG")

    tall_src = root / "tall_9x21.png"
    t_im = Image.new("RGB", (360, 840), (146, 86, 48))
    ImageDraw.Draw(t_im).ellipse((60, 180, 300, 660), fill=(80, 215, 165))
    t_im.save(tall_src, format="PNG")

    return {
        "master": str(master),
        "main": main_paths,
        "detail": detail_paths,
        "wide": str(wide_src),
        "tall": str(tall_src),
    }


def _make_moving_portrait_video(out_mp4: Path, frames: int = 12, fps: int = 12, w: int = 320, h: int = 180) -> Path:
    """用 Pillow + FFmpeg 合成带头部横向微移的真人口播测试视频，激活 Farneback 光流跟踪。"""
    cmd = [
        resolve_ffmpeg(), "-hide_banner", "-loglevel", "error", "-y",
        "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{w}x{h}", "-r", str(fps), "-i", "pipe:0",
        "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", str(out_mp4),
    ]
    proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    assert proc.stdin is not None
    for i in range(frames):
        im = Image.new("RGB", (w, h), (30, 42, 68))
        d = ImageDraw.Draw(im)
        dx = i * 2
        d.ellipse((125 + dx, 24, 195 + dx, 94), fill=(235, 198, 175))
        d.rounded_rectangle((95 + dx, 94, 225 + dx, h), radius=24, fill=(75, 115, 190))
        proc.stdin.write(np.asarray(im, dtype=np.uint8).tobytes())
    proc.stdin.close()
    assert proc.wait(timeout=30) == 0
    return out_mp4


def test_ecommerce_long_image_wechat_and_xiaohongshu(
    client: TestClient, auth_headers: dict[str, str], tmp_path: Path
) -> None:
    """校验微信暗金(#071522/#C8FF36)与小红书暖粉(#FFF4ED/#FF4F68) 1080xauto 真超长图排版。"""
    assets = _make_ecom_assets(tmp_path)
    assert client.post("/internal/v1/media/ecommerce-long-image", json={"output_path": str(tmp_path / "noauth.png")}).status_code == 401

    cases = [
        ("wechat", "wechat", "微信暗金", (7, 21, 34), (200, 255, 54)),
        ("xhs", "xiaohongshu", "小红书暖粉", (255, 244, 237), (255, 79, 104)),
    ]
    for layout_in, exp_layout, exp_theme, exp_bg, exp_accent in cases:
        out_png = tmp_path / f"long_{exp_layout}.png"
        resp = client.post(
            "/internal/v1/media/ecommerce-long-image",
            headers=auth_headers,
            json={
                "layout": layout_in,
                "output_path": str(out_png),
                "product_name": "云雾轻羽双层保温杯 Pro",
                "master_image_path": assets["master"],
                "selling_points": ["316L 食品级内胆长效锁温 24 小时", "一盖双饮设计兼顾车载与办公"],
                "main_images": assets["main"],
                "detail_images": assets["detail"],
                "intro": "面向通勤与户外场景打造轻量化双饮保温杯，兼顾单手开盖与密封防漏。",
                "details": "内胆一体旋压无焊缝，瓶身磨砂涂层防滑耐刮，适合长段落中文自动换行完整排版。",
                "specs": "容量 520ml · 净重 248g · 316L 不锈钢内胆 · 硅胶防漏圈",
                "audience": "都市通勤族、自驾出行用户及健身人群。",
            },
        )
        assert resp.status_code == 200, resp.text
        data = resp.json()
        assert data["layout"] == exp_layout and data["theme_name"] == exp_theme
        assert data["width"] == 1080 and data["height"] > 2400
        assert data["delivery_aspect"] == "ultra-long" and data["main_count"] == 4 and data["detail_count"] == 4
        assert data["copy_section_count"] >= 5 and Path(data["font_path"]).is_file()

        with Image.open(out_png) as im:
            assert im.size == (1080, data["height"])
            arr = np.asarray(im.convert("RGB"))
            assert tuple(int(v) for v in arr[8, 8]) == exp_bg
            accent_hit = np.all(np.abs(arr.astype(np.int16) - np.array(exp_accent, dtype=np.int16)) <= 3, axis=2)
            assert int(accent_hit.sum()) > 500
            # 验证底部页脚存在真实文字/面板渲染且未裁黑边
            assert float(arr[-120:-20].std()) > 5.0


def test_ecommerce_delivery_pad_blur_extend(client: TestClient, auth_headers: dict[str, str], tmp_path: Path) -> None:
    """校验 3:4 电商交付图高斯模糊无裁边延展（16:9 宽图与 9:21 竖图均精确输出 1080x1440）。"""
    assets = _make_ecom_assets(tmp_path)
    for tag, src_key, expect_vert_pad in (("wide", "wide", True), ("tall", "tall", False)):
        out_p = tmp_path / f"pad_{tag}.png"
        resp = client.post(
            "/internal/v1/media/ecommerce-delivery-pad",
            headers=auth_headers,
            json={"input_path": assets[src_key], "output_path": str(out_p), "blur_sigma": 24.0},
        )
        assert resp.status_code == 200, resp.text
        d = resp.json()
        assert d["width"] == 1080 and d["height"] == 1440
        assert d["delivery_aspect"] == "3:4" and d["delivery_format"] == "1080x1440" and d["padded"] is True
        with Image.open(out_p) as im:
            arr = np.asarray(im.convert("RGB"))
            assert arr.shape == (1440, 1080, 3)
            if expect_vert_pad:
                assert d["offset_y"] > 300 and int(arr[20, 540].sum()) > 60
                assert float(arr[10 : d["offset_y"] - 10, :].mean()) > 30.0
            else:
                assert d["offset_x"] > 150 and int(arr[720, 20].sum()) > 60
                assert float(arr[:, 10 : d["offset_x"] - 10].mean()) > 30.0


def test_talking_19_catalog_and_scene_differentiation(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验口播 19 套目录解耦完整性、11 套阿杜矢量渲染视觉差异化及液态玻璃端到端输出。"""
    r_list = client.get("/internal/v1/templates", headers=auth_headers)
    assert r_list.status_code == 200
    items = r_list.json()["templates"]
    by_id = {item["id"]: item for item in items}
    expected_19 = {
        "glass-orbit-presenter",
        "stage-performance", "editorial-performance", "kinetic-performance", "paper-balance",
        "classic-performance", "paper-ball-performance", "stage-breakdown", "editorial-notebook",
        "paper-calendar", "kinetic-focus", "continuous-container",
        "podcast-wave", "podcast-spectrum", "presenter-flow", "presenter-numbers",
        "liquid-prism", "liquid-dock", "translate-zh",
    }
    assert len(items) >= 25 and expected_19 <= set(by_id.keys())
    assert by_id["podcast-wave"]["renderer"] == "infographic"
    assert by_id["liquid-prism"]["renderer"] == "liquid_glass"

    # 验证 11 套阿杜场景渲染帧两两存在显著像素差异，绝未坍缩为少量雷同框
    with Image.open(sample_assets["portrait"]) as p_im:
        cam_rgb = np.asarray(p_im.convert("RGB").resize((320, 180)), dtype=np.uint8)
    rendered_scenes: list[tuple[str, np.ndarray]] = []
    for scene_id, fn in SCENE_RENDERERS.items():
        ctx = SceneCtx(
            w=320, h=180, t=0.8, dur=2.0, scale=0.25, title="口播视觉差异检验",
            eyebrow="ON AIR", points=["要点一", "要点二", "要点三"], sub_txt="测试字幕",
            cam_rgb=cam_rgb, palette=by_id[scene_id].get("palette") or {},
        )
        rendered_scenes.append((scene_id, np.asarray(fn(ctx).convert("RGB"), dtype=np.int16)))
    assert len(rendered_scenes) == 11
    for i in range(len(rendered_scenes)):
        for j in range(i + 1, len(rendered_scenes)):
            mad = float(np.abs(rendered_scenes[i][1] - rendered_scenes[j][1]).mean())
            assert mad > 3.5, f"{rendered_scenes[i][0]} 与 {rendered_scenes[j][0]} 画面雷同 (MAD={mad:.2f})"

    # 禁用 Chromium 时，阿杜场景与液态玻璃通过 /internal/v1/template/render 端到端产出合法 MP4
    monkeypatch.setenv("OPC_DISABLE_CHROMIUM", "1")
    for tpl_id in ("paper-balance", "liquid-prism", "liquid-dock"):
        out_mp4 = tmp_path / f"{tpl_id}.mp4"
        r = client.post(
            "/internal/v1/template/render",
            headers=auth_headers,
            json={
                "template_id": tpl_id,
                "image_path": sample_assets["portrait"],
                "audio_path": sample_assets["long_wav"],
                "output_path": str(out_mp4),
                "width": 640, "height": 360, "fps": 10.0, "duration_sec": 0.6,
                "title": "液态玻璃测试", "points": ["结构清晰", "动效自然", "稳定出片"],
                "subtitles": [{"start_sec": 0.0, "end_sec": 0.6, "text": "口播双轨验证"}],
            },
        )
        assert r.status_code == 200, r.text
        d = r.json()
        assert d["render_engine"] == "vector_fallback"
        assert d["media"]["has_video"] is True and d["media"]["has_audio"] is True


def test_translate_zh_bilingual_and_libass_fallback(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验 translate-zh 多语言译中保留原声与原画幅、均衡双行切分及 libass 禁用自动回退。"""
    subs = [
        {"start_sec": 0.0, "end_sec": 1.0, "source_text": "We build local AI workflows for creators.", "text": "我们为创作者构建全本地运行的智能剪辑工作流系统"}
    ]
    out_ass = tmp_path / "translate_primary.mp4"
    r_main = client.post(
        "/internal/v1/media/translate-zh",
        headers=auth_headers,
        json={
            "video_path": sample_assets["clip_a"],
            "output_path": str(out_ass),
            "subtitles": subs,
            "source_language": "en",
            "bilingual": True,
            "duration_sec": 0.8,
        },
    )
    assert r_main.status_code == 200, r_main.text
    dm = r_main.json()
    assert dm["preserved_audio"] is True and dm["preserved_aspect"] is True
    assert dm["media"]["width"] == 640 and dm["media"]["height"] == 360 and dm["media"]["has_audio"] is True
    assert dm["subtitle_count"] == 1 and len(dm["balanced_subtitles"][0]["lines"]) == 2
    assert dm["render_engine"] in {"ffmpeg_ass_translate_zh", "pillow_overlay_translate_zh"}

    # 通过 /internal/v1/template/render + 别名 translate_zh 并强制禁用 libass 校验回退路径与像素烧录
    monkeypatch.setenv("OPC_DISABLE_LIBASS", "1")
    out_fb = tmp_path / "translate_fallback.mp4"
    r_fb = client.post(
        "/internal/v1/template/render",
        headers=auth_headers,
        json={
            "template_id": "translate_zh",
            "video_path": sample_assets["clip_a"],
            "output_path": str(out_fb),
            "fps": 10.0, "duration_sec": 0.8,
            "subtitles": [{"start": 0.0, "end": 0.8, "translated_text": "自动识别外语口播并烧录均衡双行中文字幕"}],
        },
    )
    assert r_fb.status_code == 200, r_fb.text
    dfb = r_fb.json()
    assert dfb["render_engine"] == "pillow_overlay_translate_zh"
    assert dfb["preserved_audio"] is True and dfb["media"]["width"] == 640 and dfb["media"]["height"] == 360

    # 抽帧校验底部字幕区像素已产生高对比白字烧录，不再是原始纯蓝底 (0x204080)
    frame_png = tmp_path / "tz_frame.png"
    subprocess.run([resolve_ffmpeg(), "-hide_banner", "-loglevel", "error", "-y", "-ss", "0.3", "-i", str(out_fb), "-frames:v", "1", str(frame_png)], check=True)
    with Image.open(frame_png) as im_f:
        bottom = np.asarray(im_f.convert("RGB"))[int(im_f.height * 0.72) :, :]
        assert int(bottom.max()) >= 200


def test_infographic_four_engines_end_to_end(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验信息图 4 引擎（播客金色声波 / 紫色频谱 / 步骤流程图 / 数字滚动点阵）完整出片与数值解析。"""
    segs = build_infographic_segments(
        [{"start_sec": 0.0, "end_sec": 1.0, "text": "已有64个案例实现三倍提效"}],
        duration_sec=1.0,
        title="效率拆解",
        flow_mode=False,
    )
    assert segs[0]["dot_count"] == 64 and segs[0]["roll_value"] == 64.0 and segs[0]["roll_suffix"] == "个"

    cases = [
        ("podcast-wave", "ffmpeg_showwaves_pillow", "showwaves", "金色声波标题", [{"start_sec": 0.0, "end_sec": 0.8, "text": "声音驱动金色波形"}]),
        ("podcast-spectrum", "ffmpeg_showfreqs_pillow", "showfreqs", "紫色频谱标题", [{"start_sec": 0.0, "end_sec": 0.8, "text": "声音驱动紫色频谱"}]),
        ("presenter-flow", "infographic_flow_pillow", "none", "三步流程", [{"start_sec": 0.0, "end_sec": 0.8, "text": "采集素材 拆解要点 合成成片"}]),
        ("presenter-numbers", "infographic_numbers_pillow", "none", "数据洞察", [{"start_sec": 0.0, "end_sec": 0.8, "text": "共有81套标准方案"}]),
    ]
    for tpl_id, exp_engine, exp_filter, title, subs in cases:
        out_mp4 = tmp_path / f"{tpl_id}.mp4"
        r = client.post(
            "/internal/v1/template/render",
            headers=auth_headers,
            json={
                "template_id": tpl_id,
                "image_path": sample_assets["portrait"],
                "audio_path": sample_assets["long_wav"],
                "output_path": str(out_mp4),
                "width": 640, "height": 360, "fps": 10.0, "duration_sec": 0.8,
                "title": title, "points": ["步骤一", "步骤二", "步骤三"], "subtitles": subs,
            },
        )
        assert r.status_code == 200, r.text
        d = r.json()
        assert d["render_engine"] == exp_engine and d["meta"]["ffmpeg_filter"] == exp_filter
        assert d["media"]["has_video"] is True and d["media"]["has_audio"] is True

    # 抽帧核验 podcast-wave 波形区域存在金色波形像素（R > G > B）
    wave_png = tmp_path / "wave_frame.png"
    subprocess.run([resolve_ffmpeg(), "-hide_banner", "-loglevel", "error", "-y", "-ss", "0.4", "-i", str(tmp_path / "podcast-wave.mp4"), "-frames:v", "1", str(wave_png)], check=True)
    with Image.open(wave_png) as wim:
        roi = np.asarray(wim.convert("RGB"))[115:190, 28:341]
        gold_hits = (roi[:, :, 0] > 160) & (roi[:, :, 0] > roi[:, :, 1]) & (roi[:, :, 1] > roi[:, :, 2])
        assert int(gold_hits.sum()) > 15


def test_glass_orbit_sdf_optical_flow_and_cv2_fallback(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验玻璃星轨高斯模糊舞台、SDF 折射高光、RMBG+Farneback 光流动态头遮罩及 OpenCV 禁用平滑降级。"""
    # 1. 直接核验竖屏 9:16 图在 16:9 舞台两侧生成非黑模糊背景，及 SDF 毛玻璃板输出合法 RGBA 折射高光
    vert_rgb = np.full((320, 180, 3), 120, dtype=np.uint8)
    vert_rgb[:160, :, 0] = 220
    stage_rgb = compose_blurred_stage(vert_rgb, 640, 360)
    assert stage_rgb.shape == (360, 640, 3) and int(stage_rgb[:, :100].mean()) > 40
    plate = render_sdf_frosted_plate(stage_rgb, 24, 90, 180, 110, 14, (255, 163, 192))
    assert plate.mode == "RGBA" and plate.size == (180, 110) and float(np.asarray(plate)[:, :, 3].std()) > 5.0

    # 2. 合成头部微移视频 + Mock RMBG 掩码验证 OpenCV 光流路径与 OPC_DISABLE_OPENCV=1 降级路径
    moving_mp4 = _make_moving_portrait_video(tmp_path / "moving_portrait.mp4")
    fg = Image.new("RGBA", (640, 360), (0, 0, 0, 0))
    fd = ImageDraw.Draw(fg)
    fd.ellipse((250, 48, 390, 188), fill=(235, 198, 175, 255))
    fd.rounded_rectangle((190, 188, 450, 360), radius=36, fill=(75, 115, 190, 255))
    monkeypatch.setattr(
        tpl_renderer,
        "fetch_foreground_mask",
        lambda frame, size, endpoint_override=None: RmbgResult(applied=True, foreground=fg, reason="ok", elapsed_ms=9),
    )

    for disable_cv2, exp_engine, exp_track in (
        ("0", "glass_orbit_sdf_cv2", "rmbg_farneback_flow"),
        ("1", "glass_orbit_sdf_numpy", "rmbg_static_fallback"),
    ):
        monkeypatch.setenv("OPC_DISABLE_OPENCV", disable_cv2)
        out_mp4 = tmp_path / f"glass_cv2_{disable_cv2}.mp4"
        r = client.post(
            "/internal/v1/template/render",
            headers=auth_headers,
            json={
                "template_id": "glass-orbit-presenter",
                "video_path": str(moving_mp4),
                "audio_path": sample_assets["long_wav"],
                "output_path": str(out_mp4),
                "width": 640, "height": 360, "fps": 10.0, "duration_sec": 0.9,
                "enable_rmbg": True,
                "config": {"hero_title": "玻璃星轨", "hero_duration_sec": 0.9, "subtitles": [{"start_sec": 0.0, "end_sec": 0.9, "text": "动态头遮罩绕人星轨"}]},
            },
        )
        assert r.status_code == 200, r.text
        d = r.json()
        assert d["render_engine"] == exp_engine and d["rmbg"]["applied"] is True
        assert d["meta"]["head_tracking_mode"] == exp_track
        assert d["meta"]["sdf_glass"] is True and d["meta"]["shoulder_occlusion"] is True
        assert d["media"]["has_video"] is True and d["media"]["has_audio"] is True


def test_chromium_slot_injection_and_graceful_fallback(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验 11 套阿杜动效包安全槽位替换、Chromium 管道渲染及启动异常自动平滑降级。"""
    import io
    import src.chromium_motion as cm_mod

    # 1. 遍历 11 套阿杜原生场景的真实 manifest.json + sourceCodeFile，校验 OPCSLOT 槽位安全替换零报错
    packs_root = Path(__file__).resolve().parent.parent / "assets" / "motion-packs" / "packs"
    r_list = client.get("/internal/v1/templates", headers=auth_headers)
    by_id = {it["id"]: it for it in r_list.json()["templates"]}
    for scene_id in SCENE_RENDERERS:
        spec = by_id[scene_id]
        pack_dir = packs_root / spec["pack"] / "1.0.0"
        manifest = json.loads((pack_dir / "manifest.json").read_text(encoding="utf-8"))
        sc_cfg = manifest["scenes"][int(spec["scene"])]
        raw_js = (pack_dir / sc_cfg["sourceCodeFile"]).read_text(encoding="utf-8")
        slotted = _inject_safe_slots(raw_js, list(sc_cfg.get("slots") or []), scene_id)
        assert "OPCSLOT" in slotted or scene_id == "paper-calendar"
        labels = _slot_labels_for_template(scene_id, "安全注入标题", ["要点A", "要点B", "要点C"])
        html_doc = _build_pack_html(pack_dir, manifest, sc_cfg, scene_id, 640, 360, "安全注入标题", labels, "[]", "")
        assert "window.drawEpisode" in html_doc and "安全注入标题" in html_doc

    # 2. 验证 Chromium 槽位管道端到端输出 render_engine="chromium_motion"
    buf = io.BytesIO()
    Image.new("RGB", (640, 360), (42, 92, 168)).save(buf, format="JPEG", quality=85)
    fake_jpeg = buf.getvalue()
    captured: dict[str, Any] = {"html": "", "calls": []}

    class _FakeChromiumSession:
        def __init__(self, binary: str, width: int, height: int) -> None:
            self.binary = binary

        def __enter__(self) -> "_FakeChromiumSession":
            return self

        def __exit__(self, *args: Any) -> None:
            return None

        def set_content(self, html_doc: str) -> None:
            captured["html"] = html_doc

        def eval_js(self, expr: str) -> Any:
            captured["calls"].append(expr)
            return None

        def capture_jpeg(self, quality: int = 89) -> bytes:
            return fake_jpeg

    monkeypatch.setattr(cm_mod, "probe_chromium_binary", lambda: "/mock/chromium")
    monkeypatch.setattr(cm_mod, "HeadlessChromiumSession", _FakeChromiumSession)
    out_cm = tmp_path / "chromium_ok.mp4"
    r_cm = client.post(
        "/internal/v1/template/render",
        headers=auth_headers,
        json={
            "template_id": "stage-performance",
            "image_path": sample_assets["portrait"],
            "audio_path": sample_assets["long_wav"],
            "output_path": str(out_cm),
            "width": 640, "height": 360, "fps": 10.0, "duration_sec": 0.5,
            "config": {"title": "基础标题", "slot_overrides": {"0": "自定义槽位覆盖</script>"}},
        },
    )
    assert r_cm.status_code == 200, r_cm.text
    dcm = r_cm.json()
    assert dcm["render_engine"] == "chromium_motion" and dcm["meta"]["chromium_bin"] == "/mock/chromium"
    assert dcm["media"]["has_video"] is True and dcm["media"]["has_audio"] is True
    assert "自定义槽位覆盖" in captured["html"] and len(captured["calls"]) == 5

    # 3. 模拟服务器缺失动态库 (libatomic.so.1) 导致 Chromium 启动失败时平滑降级为 vector_fallback
    class _BrokenChromiumSession(_FakeChromiumSession):
        def __enter__(self) -> "_FakeChromiumSession":
            raise RuntimeError("error while loading shared libraries: libatomic.so.1")

    monkeypatch.setattr(cm_mod, "HeadlessChromiumSession", _BrokenChromiumSession)
    out_fb = tmp_path / "chromium_broken_fallback.mp4"
    r_fb = client.post(
        "/internal/v1/template/render",
        headers=auth_headers,
        json={
            "template_id": "editorial-performance",
            "image_path": sample_assets["portrait"],
            "output_path": str(out_fb),
            "width": 640, "height": 360, "fps": 10.0, "duration_sec": 0.5,
        },
    )
    assert r_fb.status_code == 200, r_fb.text
    dfb = r_fb.json()
    assert dfb["render_engine"] == "vector_fallback"
    assert "chromium_failed:RuntimeError" in dfb["meta"]["chromium_fallback_reason"]
    assert dfb["media"]["has_video"] is True


def test_glass_orbit_portrait_to_landscape_no_flicker_or_crop_mismatch(
    tmp_path: Path, sample_assets: dict[str, Any]
) -> None:
    """回归校验：9:16 竖屏动态视频渲染 16:9 玻璃星轨时，RMBG 对齐含模糊边距的舞台且无闪烁与第 1/53 帧突跳。"""
    import subprocess
    import numpy as np
    from src.media_env import resolve_ffmpeg
    from src.rmbg_client import RmbgResult
    from src.templates.glass_orbit import render_glass_orbit_video
    from src.templates.presets import resolve_template_spec

    ffmpeg_bin = resolve_ffmpeg()
    src_mp4 = tmp_path / "portrait_motion.mp4"
    w_src, h_src, fps, n_frames = 360, 640, 24.0, 72
    cmd = [
        ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-y",
        "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{w_src}x{h_src}", "-r", f"{fps:.0f}", "-i", "pipe:0",
        "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", str(src_mp4),
    ]
    proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    assert proc.stdin is not None
    for i in range(n_frames):
        frame = np.full((h_src, w_src, 3), 32, dtype=np.uint8)
        cx = 180 + int(16 * np.sin(i / 8.0))
        frame[120:600, cx - 55 : cx + 55] = (215, 185, 165)
        proc.stdin.write(frame.tobytes())
    proc.stdin.close()
    assert proc.wait(timeout=30) == 0

    captured_frames: list[tuple[int, int, np.ndarray]] = []

    def _mock_rmbg(img: Image.Image, target_size: tuple[int, int], endpoint_override: str | None = None) -> RmbgResult:
        arr_in = np.asarray(img.convert("RGB"), dtype=np.uint8)
        captured_frames.append((img.size[0], img.size[1], arr_in))
        # 验证 first_frame 已按 contain_blur 保留两侧背景边距，而非 ImageOps.fit 居中放大铺满
        assert img.size == (1280, 720)
        assert float(arr_in[:, :120].mean()) < float(arr_in[:, 600:680].mean())
        fg = np.zeros((target_size[1], target_size[0], 4), dtype=np.uint8)
        fg[100:680, 500:780, :3] = 255
        fg[100:680, 500:780, 3] = 255
        return RmbgResult(applied=True, foreground=Image.fromarray(fg, mode="RGBA"), reason="mock", elapsed_ms=1)

    _, preset = resolve_template_spec("glass-orbit-presenter")
    out_mp4 = tmp_path / "orbit_out.mp4"
    res = render_glass_orbit_video(
        template_id="glass-orbit-presenter",
        preset=preset,
        output_path=str(out_mp4),
        video_path=str(src_mp4),
        audio_path=sample_assets["long_wav"],
        width=1280, height=720, fps=24.0, duration_sec=3.0,
        enable_rmbg=True,
        config={"hero_title": "测试压头大字", "hero_duration_sec": 2.2, "cards": []},
        rmbg_fetcher=_mock_rmbg,
    )
    assert res["media"]["has_video"] is True and len(captured_frames) == 1

    # 流式解码输出帧计算相邻帧差，断言第 1 帧与 t=2.2s(第53帧附近) 均无突跳及下半屏无撕裂
    dec = subprocess.Popen(
        [ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-i", str(out_mp4), "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1"],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    )
    assert dec.stdout is not None
    out_frames: list[np.ndarray] = []
    fbytes = 1280 * 720 * 3
    while len(raw := dec.stdout.read(fbytes)) == fbytes:
        out_frames.append(np.frombuffer(raw, dtype=np.uint8).reshape((720, 1280, 3)).astype(np.float32))
    dec.stdout.close()
    assert dec.wait(timeout=30) == 0 and len(out_frames) >= 65

    full_diffs = [float(np.mean(np.abs(out_frames[i] - out_frames[i - 1]))) for i in range(1, len(out_frames))]
    lower_diffs = [float(np.mean(np.abs(out_frames[i][450:, :] - out_frames[i - 1][450:, :]))) for i in range(1, len(out_frames))]
    assert full_diffs[0] < 8.0, f"第1帧发生突跳: {full_diffs[0]}"
    assert max(full_diffs[48:58]) < 8.0, f"t=2.2s 大字退出处发生突跳: {full_diffs[48:58]}"
    assert max(lower_diffs) < 8.0, f"下半屏发生块状撕裂突跳: {max(lower_diffs)}"
