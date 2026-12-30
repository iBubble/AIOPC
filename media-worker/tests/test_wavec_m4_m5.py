"""Wave C（M4+M5）纯 CPU media-worker 全面升级回归实测套件。"""

from __future__ import annotations

import json
import socket
import subprocess
import threading
import zipfile
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any

import numpy as np
import pytest
from fastapi.testclient import TestClient
from PIL import Image, ImageDraw

from src.media_env import resolve_ffmpeg


def _make_moving_subject_video(out_mp4: Path, frames: int = 24, fps: int = 24, w: int = 480, h: int = 270) -> Path:
    """合成带左右显著移动高对比前景块与正弦音轨的 H.264+AAC 测试视频。"""
    cmd = [
        resolve_ffmpeg(), "-hide_banner", "-loglevel", "error", "-y",
        "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{w}x{h}", "-r", str(fps), "-i", "pipe:0",
        "-f", "lavfi", "-i", f"sine=frequency=520:sample_rate=44100:duration={frames / fps:.3f}",
        "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
        "-c:a", "aac", "-b:a", "96k", "-shortest", str(out_mp4),
    ]
    proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    assert proc.stdin is not None
    for i in range(frames):
        im = Image.new("RGB", (w, h), (26, 36, 56))
        d = ImageDraw.Draw(im)
        cx = int(80 + (w - 160) * (i / max(1, frames - 1)))
        d.ellipse((cx - 34, 48, cx + 34, 116), fill=(242, 200, 175))
        d.rounded_rectangle((cx - 48, 116, cx + 48, h - 18), radius=16, fill=(225, 92, 58))
        proc.stdin.write(np.asarray(im, dtype=np.uint8).tobytes())
    proc.stdin.close()
    assert proc.wait(timeout=30) == 0
    return out_mp4


def test_white_model_and_depth_srvor_and_cpu_clay_fallback(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验粘土白模与时序深度双引擎：离线/prefer_cpu 走纯 CPU 降级，可达时走 :29196 ONNX。"""
    # 1. 纯 CPU 粘土白模降级（服务不可达 -> degraded=True, engine=cpu_clay_normal_ao）
    clay_cpu_mp4 = tmp_path / "clay_cpu.mp4"
    r_cpu = client.post(
        "/internal/v1/white-model",
        headers=auth_headers,
        json={
            "input_path": sample_assets["clip_a"],
            "output_path": str(clay_cpu_mp4),
            "long_side": 256,
            "fps": 12.0,
            "duration": 0.8,
            "whitemodel_endpoint": "http://127.0.0.1:19999",
            "enable_rmbg": False,
        },
    )
    assert r_cpu.status_code == 200, r_cpu.text
    d_cpu = r_cpu.json()
    assert d_cpu["mode"] == "clay_white_model" and d_cpu["engine"] == "cpu_clay_normal_ao"
    assert d_cpu["srvor_used"] is False and d_cpu["degraded"] is True
    assert d_cpu["media"]["has_video"] is True and d_cpu["media"]["has_audio"] is False
    assert d_cpu["width"] == 256 and d_cpu["frame_count"] >= 6

    # 抽帧校验粘土白模为灰度（R≈G≈B）且具明暗立体对比
    clay_png = tmp_path / "clay_frame.png"
    subprocess.run([resolve_ffmpeg(), "-hide_banner", "-loglevel", "error", "-y", "-i", str(clay_cpu_mp4), "-frames:v", "1", str(clay_png)], check=True)
    with Image.open(clay_png) as cim:
        carr = np.asarray(cim.convert("RGB"), dtype=np.int16)
        assert float(np.abs(carr[:, :, 0] - carr[:, :, 1]).max()) <= 4.0
        assert float(carr.std()) > 5.0

    # 2. 显式 prefer_cpu=True 共享 /depth 接口切粘土白模
    r_pref = client.post(
        "/internal/v1/depth",
        headers=auth_headers,
        json={
            "input_path": sample_assets["clip_a"],
            "output_path": str(tmp_path / "depth_clay_pref.mp4"),
            "mode": "clay_white_model",
            "prefer_cpu": True,
            "max_width": 240,
            "duration": 0.6,
        },
    )
    assert r_pref.status_code == 200 and r_pref.json()["degraded"] is False and r_pref.json()["engine"] == "cpu_clay_normal_ao"

    # 3. 启动本地 Mock :29196 /v1/whitemodel/generate 核验 SRVOR ONNX 主链路与参数透传
    mp4_bytes = Path(sample_assets["clip_a"]).read_bytes()
    seen_bodies: list[bytes] = []

    class _SrvorHandler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            length = int(self.headers.get("Content-Length") or 0)
            seen_bodies.append(self.rfile.read(length))
            if self.path != "/v1/whitemodel/generate":
                self.send_response(404)
                self.end_headers()
                return
            self.send_response(200)
            self.send_header("Content-Type", "video/mp4")
            self.send_header("Content-Length", str(len(mp4_bytes)))
            self.end_headers()
            self.wfile.write(mp4_bytes)

        def log_message(self, fmt: str, *args: Any) -> None:
            return None

    srv = ThreadingHTTPServer(("127.0.0.1", 0), _SrvorHandler)
    th = threading.Thread(target=srv.serve_forever, daemon=True)
    th.start()
    try:
        ep = f"http://127.0.0.1:{srv.server_address[1]}"
        r_wm = client.post(
            "/internal/v1/white-model",
            headers=auth_headers,
            json={
                "input_path": sample_assets["clip_a"],
                "output_path": str(tmp_path / "clay_srvor.mp4"),
                "whitemodel_endpoint": ep,
                "max_width": 320,
                "stride": 3,
                "keep_audio": True,
            },
        )
        assert r_wm.status_code == 200, r_wm.text
        dw = r_wm.json()
        assert dw["engine"] == "srvor_whitemodel_onnx" and dw["srvor_used"] is True and dw["degraded"] is False
        assert dw["media"]["has_audio"] is True and dw["width"] == 320
        assert b"subject_clay" in seen_bodies[-1]
    finally:
        srv.shutdown()
        srv.server_close()


def test_edit_render_ranges_frames_speed_and_face_follow_modes(
    client: TestClient, auth_headers: dict[str, str], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验 edit-render 多区间 ranges_json、帧级裁切、atempo 变速、face_track/portrait_follow/dual_split 构图与精准时长。"""
    src_mp4 = _make_moving_subject_video(tmp_path / "moving_subj.mp4", frames=36, fps=24)  # 1.5s
    out_9x16 = tmp_path / "edited_9x16.mp4"
    # 段1展开 ranges_json 为 2 区间：frame [0..12] (0.5s / speed 1.0 = 0.5s) + [0.6..1.4] (0.8s / speed 2.0 = 0.4s)
    # 段2：dual_split [0.2..0.6] (0.4s / speed 0.5 = 0.8s) -> 合计精准 1.70s
    r = client.post(
        "/internal/v1/video/edit-render",
        headers=auth_headers,
        json={
            "output_path": str(out_9x16),
            "aspect_ratio": "9:16",
            "fps": 24.0,
            "clips": [
                {
                    "input_path": str(src_mp4),
                    "ranges_json": [
                        {"start_frame": 0, "end_frame": 12, "clip_fps": 24.0, "framing_mode": "face_track", "speed": 1.0, "subtitles": [{"start_sec": 0.0, "end_sec": 0.4, "text": "段1跟踪"}]},
                        {"start_sec": 0.6, "end_sec": 1.4, "framing_mode": "portrait_follow", "speed": 2.0},
                    ],
                },
                {
                    "input_path": str(src_mp4),
                    "start_sec": 0.2,
                    "end_sec": 0.6,
                    "framing_mode": "dual_split",
                    "speed": 0.5,
                    "volume": 0.8,
                },
            ],
        },
    )
    assert r.status_code == 200, r.text
    d = r.json()
    assert d["source_clip_count"] == 2 and d["clip_count"] == 3
    assert abs(d["duration_sec"] - 1.7) <= 0.05
    assert abs(d["media"]["duration_sec"] - 1.7) <= 0.25
    assert d["media"]["width"] == 720 and d["media"]["height"] == 1280 and d["media"]["has_audio"] is True
    modes = [m["mode"] for m in d["face_track_meta"]]
    assert modes == ["face_track", "portrait_follow", "dual_split"]
    assert d["face_track_meta"][0]["sample_count"] >= 2 and len(d["face_track_meta"][0]["crop_keyframes"]) >= 2
    assert d["face_track_meta"][2]["layout"] == "vertical_top_bottom"

    # 模拟生产机 opencv-python-headless 5.1.0 缺少 CascadeClassifier，验证平滑回退显著性追踪与 16:9 多段 dual_split 隔离
    import src.face_follow as ff_mod

    monkeypatch.delattr(ff_mod.cv2, "CascadeClassifier", raising=False)
    out_16x9 = tmp_path / "edited_16x9_dual.mp4"
    r_h = client.post(
        "/internal/v1/video/edit-render",
        headers=auth_headers,
        json={
            "output_path": str(out_16x9),
            "width": 640,
            "height": 360,
            "fps": 24.0,
            "clips": [
                {"input_path": str(src_mp4), "start_sec": 0.0, "end_sec": 0.5, "framing_mode": "dual_split"},
                {"input_path": str(src_mp4), "start_sec": 0.5, "end_sec": 1.0, "framing_mode": "dual_split"},
                {"input_path": str(src_mp4), "start_sec": 0.2, "end_sec": 0.7, "framing_mode": "face_track"},
            ],
        },
    )
    assert r_h.status_code == 200, r_h.text
    dh = r_h.json()
    assert dh["face_track_meta"][0]["layout"] == "horizontal_left_right"
    assert dh["face_track_meta"][2]["mode"] == "face_track"
    assert dh["face_track_meta"][2]["crop_keyframes"][0]["source"] == "saliency"
    assert abs(dh["media"]["duration_sec"] - 1.5) <= 0.20


def test_upscale_tiers_watermark_preview_and_2k_metadata(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验超分 720p/1080p/4k 多档画质配置、无水印成片+水印预览双出、以及 NPU5 2K 关键帧元数据。"""
    out_mp4 = tmp_path / "upscaled_high_720p.mp4"
    prev_mp4 = tmp_path / "upscaled_preview.mp4"
    kf_dir = tmp_path / "upscale_kfs"
    r = client.post(
        "/internal/v1/upscale",
        headers=auth_headers,
        json={
            "input_path": sample_assets["clip_a"],
            "output_path": str(out_mp4),
            "target_resolution": "720p",
            "quality_tier": "high",
            "preset": "ultrafast",
            "add_watermark": False,
            "preview_output_path": str(prev_mp4),
            "preview_watermark": True,
            "keyframe_enhance": True,
            "keyframe_dir": str(kf_dir),
        },
    )
    assert r.status_code == 200, r.text
    d = r.json()
    assert d["engine"] == "ffmpeg_lanczos_hqdn3d_unsharp" and d["quality_tier"] == "high"
    assert d["output_size"] == [1280, 720] and d["watermark_free"] is True and d["watermark_applied"] is False
    assert Path(d["preview_output_path"]).is_file() and d["media"]["has_audio"] is True
    kfe = d["keyframe_enhance"]
    assert kfe["requested"] is True and kfe["lora"] == "qwen2511-upscale-2k"
    assert kfe["npu_target"] == "npu5_qwen_edit_29105"
    assert len(kfe["recommended_timestamps_sec"]) >= 1 and len(kfe["extracted_keyframes"]) >= 1


def test_video_download_url_ssrf_and_limits(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验 video/download-url 的 SSRF 防护（私有IP/DNS重绑定/协议白名单）、禁 --exec 与时长/体积熔断。"""
    assert client.post("/internal/v1/video/download-url", json={"url": "https://example.com/v.mp4"}).status_code == 401

    for bad_url, exp_code in (
        ("file:///etc/passwd", 400),
        ("ftp://example.com/a.mp4", 400),
        ("-http://evil.example/v.mp4", 400),
        ("http://127.0.0.1:29131/secret.mp4", 403),
        ("http://169.254.169.254/latest/meta-data", 403),
        ("http://10.0.0.8/inner.mp4", 403),
        ("http://localhost:8080/x.mp4", 403),
        ("http://[::1]/x.mp4", 403),
    ):
        resp = client.post("/internal/v1/video/download-url", headers=auth_headers, json={"url": bad_url})
        assert resp.status_code == exp_code, f"{bad_url} -> {resp.status_code}: {resp.text}"

    # 模拟公网域名 DNS 解析指向内网 IP（DNS Rebinding SSRF 防护）
    with monkeypatch.context() as mp:
        mp.setattr(
            socket,
            "getaddrinfo",
            lambda host, port, *a, **kw: [(socket.AF_INET, socket.SOCK_STREAM, 6, "", ("127.0.0.1", 80))],
        )
        r_dns = client.post("/internal/v1/video/download-url", headers=auth_headers, json={"url": "https://rebind.example.com/v.mp4"})
        assert r_dns.status_code == 403 and r_dns.json()["error_code"] == "SSRF_BLOCKED"

    # 启动本地视频流服务，分别测试 direct_http 回退与 yt-dlp 命令安全参数/超长熔断
    mp4_bytes = Path(sample_assets["clip_a"]).read_bytes()

    class _VideoStreamHandler(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            if self.path == "/page.html":
                body = b"<!doctype html><html><body>not a video</body></html>"
                self.send_response(200)
                self.send_header("Content-Type", "text/html")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            self.send_response(200)
            self.send_header("Content-Type", "video/mp4")
            self.send_header("Content-Length", str(len(mp4_bytes)))
            self.end_headers()
            self.wfile.write(mp4_bytes)

        def log_message(self, fmt: str, *args: Any) -> None:
            return None

    srv = ThreadingHTTPServer(("127.0.0.1", 0), _VideoStreamHandler)
    th = threading.Thread(target=srv.serve_forever, daemon=True)
    th.start()
    try:
        base_url = f"http://127.0.0.1:{srv.server_address[1]}"
        monkeypatch.setattr("src.ytdlp_ops._ALLOW_LOOPBACK_FOR_TEST", True)
        monkeypatch.setattr("src.ytdlp_ops._resolve_ytdlp_base_cmd", lambda: None)

        r_ok = client.post(
            "/internal/v1/video/download-url",
            headers=auth_headers,
            json={"url": f"{base_url}/demo.mp4", "output_dir": str(tmp_path / "dl"), "filename": "clip.mp4"},
        )
        assert r_ok.status_code == 200, r_ok.text
        dok = r_ok.json()
        assert dok["extractor"] == "direct_http" and dok["has_video"] is True and dok["width"] == 640

        r_html = client.post(
            "/internal/v1/video/download-url",
            headers=auth_headers,
            json={"url": f"{base_url}/page.html", "output_path": str(tmp_path / "bad.mp4")},
        )
        assert r_html.status_code == 422 and r_html.json()["error_code"] == "NON_VIDEO_URL"

        # 校验 yt-dlp 路径：严禁 --exec，强制 --ignore-config/--no-playlist/--，并校验时长超限拦截
        seen_cmds: list[list[str]] = []
        meta_payload = {"dur": 12.0}

        def _fake_run_sub(cmd: list[str], timeout_sec: float) -> subprocess.CompletedProcess[str]:
            seen_cmds.append(list(cmd))
            if "--dump-single-json" in cmd:
                info = {"title": "测试短剧", "extractor_key": "TestPlatform", "duration": meta_payload["dur"], "webpage_url": f"{base_url}/watch"}
                return subprocess.CompletedProcess(cmd, 0, stdout=json.dumps(info), stderr="")
            out_opt = cmd[cmd.index("-o") + 1]
            Path(out_opt.replace("%(ext)s", "mp4")).write_bytes(mp4_bytes)
            return subprocess.CompletedProcess(cmd, 0, stdout="ok", stderr="")

        monkeypatch.setattr("src.ytdlp_ops._resolve_ytdlp_base_cmd", lambda: ["/usr/bin/yt-dlp"])
        monkeypatch.setattr("src.ytdlp_ops._run_subprocess", _fake_run_sub)

        r_yt = client.post(
            "/internal/v1/video/download-url",
            headers=auth_headers,
            json={"url": f"{base_url}/watch", "output_path": str(tmp_path / "yt_ok.mp4"), "format_preference": "1080p"},
        )
        assert r_yt.status_code == 200, r_yt.text
        dyt = r_yt.json()
        assert dyt["extractor"] == "yt-dlp" and dyt["title"] == "测试短剧" and dyt["platform"] == "TestPlatform"
        for argv in seen_cmds:
            assert "--exec" not in argv and "--ignore-config" in argv and "--no-playlist" in argv and "--" in argv

        meta_payload["dur"] = 5000.0
        r_long = client.post(
            "/internal/v1/video/download-url",
            headers=auth_headers,
            json={"url": f"{base_url}/watch", "output_path": str(tmp_path / "yt_long.mp4"), "max_duration_sec": 300.0},
        )
        assert r_long.status_code == 422 and r_long.json()["error_code"] == "VIDEO_TOO_LONG"
    finally:
        srv.shutdown()
        srv.server_close()


def test_doc_extract_security_and_formats(client: TestClient, auth_headers: dict[str, str], tmp_path: Path) -> None:
    """校验 doc/extract-text 的 PPTX 自然页序/SRT/HTML 提取，以及 Zip 路径穿越、Zip Bomb 与 XML 炸弹拦截。"""
    pptx_p = tmp_path / "deck.pptx"
    with zipfile.ZipFile(pptx_p, "w") as zf:
        for idx, txt in ((1, "首屏引入"), (2, "产品拆解"), (10, "结尾总结")):
            zf.writestr(
                f"ppt/slides/slide{idx}.xml",
                f'<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">'
                f"<p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>{txt}</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>",
            )
    r_pptx = client.post("/internal/v1/doc/extract-text", headers=auth_headers, json={"input_path": str(pptx_p)})
    assert r_pptx.status_code == 200, r_pptx.text
    ptxt = r_pptx.json()["text"]
    assert ptxt.index("首屏引入") < ptxt.index("产品拆解") < ptxt.index("结尾总结")

    srt_p = tmp_path / "sub.srt"
    srt_p.write_text("1\n00:00:00,100 --> 00:00:02,000\n<b>第一句对白</b>\n\n2\n00:00:02,200 --> 00:00:04,000\n第二句对白\n", encoding="utf-8")
    r_srt = client.post("/internal/v1/doc/extract-text", headers=auth_headers, json={"input_path": str(srt_p)})
    assert r_srt.status_code == 200 and r_srt.json()["extractor"] == "subtitle_text"
    assert "第一句对白" in r_srt.json()["text"] and "-->" not in r_srt.json()["text"]

    # 1. ZIP 路径穿越拦截
    trav_docx = tmp_path / "traversal.docx"
    with zipfile.ZipFile(trav_docx, "w") as zf:
        zf.writestr("../../etc/passwd", "root:x:0:0")
    r_trav = client.post("/internal/v1/doc/extract-text", headers=auth_headers, json={"input_path": str(trav_docx)})
    assert r_trav.status_code == 400 and r_trav.json()["error_code"] == "ZIP_PATH_TRAVERSAL"

    # 2. Zip Bomb 高压缩比拦截
    bomb_docx = tmp_path / "zipbomb.docx"
    with zipfile.ZipFile(bomb_docx, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        zf.writestr("word/document.xml", "<w:document/>" + ("A" * (2 * 1024 * 1024)))
    r_bomb = client.post("/internal/v1/doc/extract-text", headers=auth_headers, json={"input_path": str(bomb_docx)})
    assert r_bomb.status_code == 400 and r_bomb.json()["error_code"] == "ZIP_BOMB_DETECTED"

    # 3. XML DOCTYPE / ENTITY 实体扩展炸弹拦截
    xxe_docx = tmp_path / "xxe.docx"
    with zipfile.ZipFile(xxe_docx, "w") as zf:
        zf.writestr("word/document.xml", '<?xml version="1.0"?><!DOCTYPE foo [<!ENTITY xxe "boom">]><root>&xxe;</root>')
    r_xxe = client.post("/internal/v1/doc/extract-text", headers=auth_headers, json={"input_path": str(xxe_docx)})
    assert r_xxe.status_code == 400 and r_xxe.json()["error_code"] == "UNSAFE_XML"


def test_multitrack_jianying_otio_and_audio_sync_direction(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验多轨剪映草稿(变速/关键帧/strict_bundle)、多轨 OTIO(LinearTimeWarp/Marker)与多机位同步方向字段。"""
    clips = [
        {
            "name": "v_main", "media_path": sample_assets["clip_a"], "track_type": "video", "track_index": 0,
            "duration_sec": 2.0, "speed": 1.5,
            "keyframes": [{"property": "volume", "time_sec": 0.2, "value": 0.75}, {"property": "scale", "time_sec": 0.8, "value": 1.2}],
        },
        {"name": "v_pip", "media_path": sample_assets["clip_b"], "track_type": "video", "track_index": 1, "duration_sec": 1.5, "timeline_start_sec": 0.5},
        {"name": "bgm", "media_path": sample_assets["long_wav"], "track_type": "audio", "track_index": 0, "duration_sec": 3.0, "volume": 0.4},
    ]
    subs = [
        {"start_sec": 0.1, "end_sec": 1.2, "text": "主轨字幕", "track_index": 0},
        {"start_sec": 1.4, "end_sec": 2.2, "text": "角标字幕", "track_index": 1},
    ]

    jy_zip = tmp_path / "jy_v2.zip"
    r_jy = client.post(
        "/internal/v1/export/jianying",
        headers=auth_headers,
        json={"project_name": "WaveC多轨", "output_zip_path": str(jy_zip), "fps": 30.0, "clips": clips, "subtitles": subs, "bundle_media": True, "strict_bundle": True},
    )
    assert r_jy.status_code == 200, r_jy.text
    dj = r_jy.json()
    assert dj["video_tracks"] == 2 and dj["audio_tracks"] == 1 and dj["text_tracks"] == 2
    assert dj["keyframe_count"] == 2 and dj["placeholder_verified"] is True and dj["bundled_media_count"] == 3
    with zipfile.ZipFile(jy_zip, "r") as zf:
        dc = json.loads(zf.read("draft_content.json").decode("utf-8"))
        assert dc["extra_info"]["schema"] == "jianying-pro-v2"
        assert len(dc["materials"]["speeds"]) == 3
        assert len(dc["tracks"][0]["segments"][0]["common_keyframes"]) == 2

    # strict_bundle=True 遇缺失源文件须精准返回 400
    r_miss = client.post(
        "/internal/v1/export/jianying",
        headers=auth_headers,
        json={"output_zip_path": str(tmp_path / "jy_miss.zip"), "clips": [{"media_path": str(tmp_path / "not_exist.mp4"), "duration_sec": 1.0}], "bundle_media": True, "strict_bundle": True},
    )
    assert r_miss.status_code == 400 and r_miss.json()["error_code"] == "BUNDLE_MEDIA_MISSING"

    otio_p = tmp_path / "wavec.otio"
    r_ot = client.post(
        "/internal/v1/export/otio",
        headers=auth_headers,
        json={
            "project_name": "WaveC_OTIO", "output_path": str(otio_p), "fps": 30.0, "clips": clips, "subtitles": subs,
            "markers": [{"name": "高光点", "start_sec": 0.6, "duration_sec": 0.2, "color": "RED", "comment": "切换特写"}],
        },
    )
    assert r_ot.status_code == 200, r_ot.text
    ot = json.loads(otio_p.read_text(encoding="utf-8"))
    v0 = ot["tracks"]["children"][0]
    assert v0["children"][0]["effects"][0]["OTIO_SCHEMA"] == "LinearTimeWarp.1"
    assert any(m["name"] == "高光点" for m in v0["markers"])

    # 验证多机位音频偏移方向与推荐裁切秒数
    r_sync = client.post(
        "/internal/v1/audio/sync-offset",
        headers=auth_headers,
        json={"reference_path": sample_assets["ref_wav"], "target_path": sample_assets["tgt_wav"], "sample_rate": 16000},
    )
    assert r_sync.status_code == 200, r_sync.text
    ds = r_sync.json()
    assert ds["direction"] == "target_delayed" and abs(ds["recommended_trim_sec"] - 0.35) <= 0.005


def test_rmbg_dual_bg_400_lossless_recovery_and_depth_full_clay(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验 rmbg_client 遇 transparent=400 自动双纯色无损还原 RGBA，及 /depth 透传 full_clay 至 :29196。"""
    import io
    from src.rmbg_client import fetch_foreground_mask

    # 构造带不透明核心 (alpha=255) 与半透明羽化边缘 (alpha=128) 的真实前景合成黑白双底 PNG
    w, h = 80, 60
    fg_rgb = np.zeros((h, w, 3), dtype=np.float32)
    fg_rgb[:, :] = np.array([210.0, 90.0, 60.0])
    true_alpha = np.zeros((h, w), dtype=np.float32)
    true_alpha[12:48, 20:60] = 1.0
    true_alpha[10:12, 20:60] = 0.5  # 半透明羽化边验证

    def _png_on_bg(bg_val: float) -> bytes:
        comp = np.rint(fg_rgb * true_alpha[:, :, None] + bg_val * (1.0 - true_alpha[:, :, None])).clip(0, 255).astype(np.uint8)
        b = io.BytesIO()
        Image.fromarray(comp, mode="RGB").save(b, format="PNG")
        return b.getvalue()

    black_png, white_png = _png_on_bg(0.0), _png_on_bg(255.0)
    mp4_bytes = Path(sample_assets["clip_a"]).read_bytes()
    wm_bodies: list[bytes] = []

    class _CompatHandler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
            if self.path == "/v1/image/rmbg":
                if b"transparent" in body:
                    self.send_response(400)
                    self.end_headers()
                    return
                out = black_png if b"#000000" in body else white_png
                self.send_response(200)
                self.send_header("Content-Type", "image/png")
                self.send_header("Content-Length", str(len(out)))
                self.end_headers()
                self.wfile.write(out)
                return
            if self.path == "/v1/whitemodel/generate":
                wm_bodies.append(body)
                self.send_response(200)
                self.send_header("Content-Type", "video/mp4")
                self.send_header("Content-Length", str(len(mp4_bytes)))
                self.end_headers()
                self.wfile.write(mp4_bytes)
                return
            self.send_response(404)
            self.end_headers()

        def log_message(self, fmt: str, *args: Any) -> None:
            return None

    srv = ThreadingHTTPServer(("127.0.0.1", 0), _CompatHandler)
    th = threading.Thread(target=srv.serve_forever, daemon=True)
    th.start()
    try:
        ep = f"http://127.0.0.1:{srv.server_address[1]}"
        probe_img = Image.new("RGB", (w, h), (100, 120, 140))
        res = fetch_foreground_mask(probe_img, (w, h), endpoint_override=ep, max_retries=0)
        assert res.applied is True and res.reason == "ok_dual_bg" and res.foreground is not None
        rec = np.asarray(res.foreground, dtype=np.uint8)
        assert int(rec[25, 35, 3]) >= 253 and int(rec[2, 2, 3]) <= 2
        assert 118 <= int(rec[11, 35, 3]) <= 138
        assert np.all(np.abs(rec[25, 35, :3].astype(np.int16) - np.array([210, 90, 60])) <= 2)

        # 验证离线/prefer_cpu 下 /depth 复用双背景 rmbg 还原标记 rmbg_foreground_guided=True
        r_cpu = client.post(
            "/internal/v1/depth",
            headers=auth_headers,
            json={"input_path": sample_assets["clip_a"], "output_path": str(tmp_path / "d_rmbg.mp4"), "prefer_cpu": True, "rmbg_endpoint": ep, "max_width": 160, "duration": 0.4},
        )
        assert r_cpu.status_code == 200 and r_cpu.json()["rmbg_foreground_guided"] is True

        # 验证 /depth 默认走 :29196/v1/whitemodel/generate 时透传 mode="full_clay"
        r_depth = client.post(
            "/internal/v1/depth",
            headers=auth_headers,
            json={"input_path": sample_assets["clip_a"], "output_path": str(tmp_path / "d_srvor.mp4"), "whitemodel_endpoint": ep, "max_width": 320},
        )
        assert r_depth.status_code == 200, r_depth.text
        dd = r_depth.json()
        assert dd["engine"] == "srvor_whitemodel_onnx" and dd["srvor_used"] is True and dd["degraded"] is False
        assert b"full_clay" in wm_bodies[-1]
    finally:
        srv.shutdown()
        srv.server_close()


def test_edit_render_portrait_subtitle_dedupe_wrap_and_range_filter(
    client: TestClient, auth_headers: dict[str, str], sample_assets: dict[str, Any], tmp_path: Path
) -> None:
    """校验竖屏 9:16 字幕样式/中文<=12字折行、clip与顶层重复去重、重叠收紧及非本区间旧字幕过滤。"""
    from src.edit_render import _normalize_and_dedupe_subtitles, _resolve_subtitle_layout, _wrap_subtitle_text

    style_v, max_v = _resolve_subtitle_layout(720, 1280, None)
    assert "FontSize=13" in style_v and "MarginL=28" in style_v and "MarginR=28" in style_v and max_v == 12
    wrapped = _wrap_subtitle_text("这是一段非常长的测试口播中文字幕需要自动换行防止左右截断", max_visual_chars=max_v)
    assert 1 <= len(wrapped.splitlines()) <= 2 and all(len(ln) <= 13 for ln in wrapped.splitlines())

    deduped = _normalize_and_dedupe_subtitles([
        {"start_sec": 0.0, "end_sec": 1.2, "text": "重复字幕"},
        {"start_sec": 0.004, "end_sec": 1.204, "text": "重复字幕"},
        {"start_sec": 0.8, "end_sec": 1.6, "text": "第二句重叠"},
    ])
    assert len(deduped) == 2 and deduped[0]["end_sec"] <= deduped[1]["start_sec"]

    # clip_a 2.0s，仅截取 [1.0, 2.0]：绝对时间旧字幕 [0.1, 0.8] 须被丢弃；clip 与顶层重复句须去重为 2 条
    out_v = tmp_path / "portrait_subs_9x16.mp4"
    r = client.post(
        "/internal/v1/video/edit-render",
        headers=auth_headers,
        json={
            "output_path": str(out_v),
            "aspect_ratio": "9:16",
            "fps": 24.0,
            "clips": [
                {
                    "input_path": sample_assets["clip_a"],
                    "start_sec": 1.0,
                    "end_sec": 2.0,
                    "framing_mode": "keep_full",
                    "subtitles": [
                        {"start_sec": 0.1, "end_sec": 0.8, "text": "无关前段旧字幕"},
                        {"start_sec": 1.0, "end_sec": 1.7, "text": "这是一段超过十二字需要自动折行的竖屏口播字幕"},
                    ],
                }
            ],
            "subtitles": [
                {"start_sec": 0.0, "end_sec": 0.7, "text": "这是一段超过十二字需要自动折行的竖屏口播字幕"},
                {"start_sec": 0.5, "end_sec": 1.0, "text": "尾段压尾不重叠字幕"},
            ],
        },
    )
    assert r.status_code == 200, r.text
    d = r.json()
    assert d["subtitle_count"] == 2 and d["media"]["width"] == 720 and d["media"]["height"] == 1280


def test_face_follow_yunet_detects_real_portrait(tmp_path: Path) -> None:
    """校验 YuNet ONNX 模型加载、真实人像 5 关键点检测及 track_subject_centers 优先路由。"""
    import cv2
    from src.face_follow import _detect_faces_yunet, _load_yunet, _resolve_yunet_path, build_framing_filter, track_subject_centers
    from src.probe import run_ffmpeg

    model_p = _resolve_yunet_path()
    assert model_p is not None and model_p.is_file()
    assert _load_yunet() is not None

    portrait = Path(__file__).resolve().parents[2] / "output" / "avatars" / "avatar_01_beauty_host.png"
    assert portrait.is_file(), f"缺少测试人像: {portrait}"
    bgr = cv2.imread(str(portrait))
    assert bgr is not None
    faces = _detect_faces_yunet(bgr)
    assert len(faces) >= 1 and faces[0][2] > 40

    vid = tmp_path / "yunet_host.mp4"
    run_ffmpeg([
        "-loop", "1", "-framerate", "24", "-i", str(portrait),
        "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo",
        "-t", "1.5", "-vf", "scale=720:1280:force_original_aspect_ratio=increase,crop=720:1280",
        "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", str(vid),
    ])
    tr = track_subject_centers(str(vid), 0.0, 1.5, 720, 1280, sample_fps=4.0, dual=False)
    assert tr["detector_backend"] == "yunet" and tr["detection_ratio"] >= 0.8
    assert tr["samples"][0]["source"] == "yunet_face"
    _flt, meta = build_framing_filter(str(vid), 0.0, 1.5, 720, 1280, 720, 720, "face_track", sample_fps=4.0)
    assert meta["detector_backend"] == "yunet"


def test_edit_render_bgm_sidechain_ducking(client: TestClient, auth_headers: dict[str, str], tmp_path: Path) -> None:
    """校验 BGM 混音默认启用 sidechaincompress 侧链闪避 + alimiter 限幅，且人声期 BGM 能量显著下降。"""
    import numpy as np
    from src.media_env import resolve_ffmpeg
    from src.probe import run_ffmpeg

    voice_vid = tmp_path / "voice_6s.mp4"
    bgm_wav = tmp_path / "bgm_6s.wav"
    run_ffmpeg([
        "-f", "lavfi", "-i", "color=c=navy:s=320x240:r=24:d=6",
        "-f", "lavfi", "-t", "3", "-i", "sine=frequency=440:sample_rate=44100",
        "-f", "lavfi", "-t", "3", "-i", "anullsrc=channel_layout=mono:sample_rate=44100",
        "-filter_complex", "[1:a]atrim=duration=3,asetpts=PTS-STARTPTS[a1];[2:a]atrim=duration=3,asetpts=PTS-STARTPTS[a2];[a1][a2]concat=n=2:v=0:a=1,volume=4.0,aformat=channel_layouts=stereo[aout]",
        "-map", "0:v", "-map", "[aout]", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", str(voice_vid),
    ])
    run_ffmpeg([
        "-f", "lavfi", "-t", "6", "-i", "sine=frequency=880:sample_rate=44100",
        "-af", "atrim=duration=6,volume=4.0,aformat=channel_layouts=stereo", str(bgm_wav),
    ])

    out_duck = tmp_path / "ducked_out.mp4"
    r = client.post(
        "/internal/v1/video/edit-render",
        headers=auth_headers,
        json={
            "output_path": str(out_duck),
            "aspect_ratio": "16:9",
            "fps": 24.0,
            "clips": [{"input_path": str(voice_vid), "start_sec": 0.0, "end_sec": 6.0, "framing_mode": "keep_full"}],
            "bgm_path": str(bgm_wav),
            "bgm_volume": 0.4,
            "bgm_ducking": True,
        },
    )
    assert r.status_code == 200, r.text
    d = r.json()
    assert d["bgm_ducking_applied"] is True and d["audio_limiter_applied"] is True and d["media"]["has_audio"] is True

    pcm_raw = subprocess.check_output(
        [resolve_ffmpeg(), "-v", "error", "-i", str(out_duck), "-vn", "-ac", "1", "-ar", "16000", "-f", "f32le", "-"]
    )
    samples = np.frombuffer(pcm_raw, dtype=np.float32)

    def _tone_amp(seg: np.ndarray, freq: float) -> float:
        t = np.arange(len(seg), dtype=np.float64) / 16000.0
        return float(np.abs(np.mean(seg.astype(np.float64) * np.exp(-2j * np.pi * freq * t))) * 2.0)

    # 避开 0-0.8s 淡入与 4.8-6.0s 淡出窗口，在稳态区间测 880Hz BGM 能量压低幅度与削波峰值
    amp_880_during_voice = _tone_amp(samples[int(1.0 * 16000):int(2.6 * 16000)], 880.0)
    amp_880_during_silence = _tone_amp(samples[int(3.6 * 16000):int(4.6 * 16000)], 880.0)
    peak = float(np.max(np.abs(samples)))
    assert amp_880_during_silence > 0.10
    assert amp_880_during_voice < amp_880_during_silence * 0.40
    assert peak <= 0.90


def test_chromium_cdp_probe_and_stderr_port_parsing(tmp_path: Path, monkeypatch: Any) -> None:
    """校验 CDP 调试端口解析、OPC_DISABLE_CHROMIUM、OPC_CHROMIUM_BIN 与浏览器目录搜索。"""
    import shutil
    from src.chromium_cdp import parse_devtools_port_from_line, probe_chromium_binary

    assert parse_devtools_port_from_line("DevTools listening on ws://127.0.0.1:41235/devtools/browser/abc") == 41235
    assert parse_devtools_port_from_line("random log") is None

    fake_bin = tmp_path / "browsers" / "chromium_headless_shell-123" / "chrome-headless-shell"
    fake_bin.parent.mkdir(parents=True, exist_ok=True)
    fake_bin.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
    fake_bin.chmod(0o755)

    monkeypatch.setenv("OPC_DISABLE_CHROMIUM", "1")
    assert probe_chromium_binary() is None

    monkeypatch.delenv("OPC_DISABLE_CHROMIUM", raising=False)
    monkeypatch.setenv("OPC_CHROMIUM_BIN", str(fake_bin))
    assert probe_chromium_binary() == str(fake_bin)

    monkeypatch.delenv("OPC_CHROMIUM_BIN", raising=False)
    monkeypatch.setattr(shutil, "which", lambda _name: None)
    monkeypatch.setenv("PLAYWRIGHT_BROWSERS_PATH", str(tmp_path / "browsers"))
    assert probe_chromium_binary() == str(fake_bin)
