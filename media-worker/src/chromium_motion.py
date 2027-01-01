"""Chromium 原生无头渲染管线：加载 motion-packs/<pack>/1.0.0 与液态玻璃并安全替换文本槽位。

纯 CPU 隔离运行；系统缺少可用 Chromium 时自动平滑降级到 19 套独立 OpenCV/Pillow 高还原矢量引擎，
并在返回 meta 中明确标记 render_engine（chromium_motion 或 vector_fallback）。
"""

from __future__ import annotations

import base64
import json
import subprocess
import tempfile
import threading
from pathlib import Path
from typing import Any

from PIL import Image, ImageOps

from src.chromium_cdp import HeadlessChromiumSession, probe_chromium_binary
from src.config import MediaWorkerError, load_settings
from src.media_env import resolve_ffmpeg
from src.probe import probe_media, run_ffmpeg
from src.templates.draw_utils import resolve_best_cjk_font
from src.templates.infographic_utils import extract_keywords
from src.templates.liquid_glass import render_liquid_glass_video
from src.templates.media_helpers import PreparedMediaSource, prepare_media_source
from src.templates.presets import resolve_slot_labels
from src.templates.vector_scenes import render_vector_scene_video

_PACKS_ROOT = Path(__file__).resolve().parent.parent / "assets" / "motion-packs" / "packs"
_LIQUID_IDS = {"liquid-prism", "liquid-dock"}
# 限制同时执行的 Chromium+FFmpeg 渲染进程数，防止长视频高并发引发 OOM
_CHROMIUM_RENDER_SEMAPHORE = threading.Semaphore(2)
_FRAME_WINDOW_SIZE = 8


class _SlidingFrameUriWindow:
    """按帧号滑窗流式读取临时 JPEG 文件为 Data URI，避免全量 Base64 列表驻留内存引发 OOM。"""

    def __init__(self, tmp_dir: Path, total_frames: int, window_size: int = _FRAME_WINDOW_SIZE) -> None:
        self.tmp_dir = tmp_dir
        self.total_frames = max(0, int(total_frames))
        self.window_size = max(1, int(window_size))
        self._cache: dict[int, str] = {}
        self._last_uri: str | None = None
        self.peak_cached: int = 0

    def _load_one(self, frame_idx: int) -> str | None:
        fp = self.tmp_dir / f"src_{frame_idx + 1:06d}.jpg"
        if not fp.is_file():
            return None
        return "data:image/jpeg;base64," + base64.b64encode(fp.read_bytes()).decode("ascii")

    def get_uri(self, frame_idx: int) -> str | None:
        # 先驱逐当前帧号之前的历史缓存并清理已消费临时文件，保证内存与磁盘均呈常量级窗口占用
        stale = [k for k in self._cache if k < frame_idx]
        for k in stale:
            self._cache.pop(k, None)
            (self.tmp_dir / f"src_{k + 1:06d}.jpg").unlink(missing_ok=True)

        win_end = min(self.total_frames, frame_idx + self.window_size)
        for idx in range(frame_idx, win_end):
            if idx not in self._cache and len(self._cache) < self.window_size:
                uri = self._load_one(idx)
                if uri is not None:
                    self._cache[idx] = uri
        self.peak_cached = max(self.peak_cached, len(self._cache))

        if frame_idx in self._cache:
            self._last_uri = self._cache[frame_idx]
            return self._last_uri
        return self._last_uri


def _build_font_css() -> str:
    """将随包 NotoSansSC.ttf 注入网页 @font-face，确保无系统字体时中文零方框。"""
    font_file = resolve_best_cjk_font()
    if not font_file or not Path(font_file).is_file():
        return ""
    uri = Path(font_file).resolve().as_uri()
    families = [
        "Noto Sans CJK SC",
        "WenQuanYi Zen Hei",
        "WenQuanYi Micro Hei",
        "Microsoft YaHei",
        "PingFang SC",
        "SF Pro Display",
        "YSBT",
        "Hannotate SC",
        "Anton",
        "Geist",
    ]
    rules = [f"@font-face{{font-family:'{fam}';src:url('{uri}');font-display:swap;}}" for fam in families]
    return "\n".join(rules)


def _inject_safe_slots(source_code: str, slots: list[dict[str, Any]], template_id: str) -> str:
    """按 manifest.json sourceSpans 倒序安全替换为 OPCSLOT 占位符（严禁直拼用户输入入 JS 代码）。"""
    chars = list(source_code)
    text_slots = [s for s in slots if s.get("type") == "text"]
    spans: list[tuple[int, int, int, str]] = []
    for idx, sl in enumerate(text_slots):
        src_txt = str(sl.get("sourceText") or "")
        for sp in sl.get("sourceSpans") or []:
            spans.append((int(sp["start"]), int(sp["end"]), idx, src_txt))
    spans.sort(key=lambda item: item[0], reverse=True)
    for start, end, idx, expected in spans:
        actual = "".join(chars[start:end])
        if actual != expected:
            raise ValueError(f"模板 {template_id} 槽位 {idx} 源文本校验不匹配")
        glyph_override = {8: "话题", 9: "讲解"}.get(idx) if template_id == "paper-calendar" else None
        token = glyph_override if glyph_override is not None else f"OPCSLOT{idx}END"
        chars[start:end] = list(token)
    return "".join(chars)


def _slot_labels_for_template(
    template_id: str,
    title: str,
    points: list[str],
    pack_name: str | None = None,
    scene_idx: int | None = None,
    slot_count: int | None = None,
) -> list[str]:
    """生成全量动效包与扩展场景对应的安全文本槽位列表，避免未命中致多余槽位重复标题。"""
    return resolve_slot_labels(
        template_id=template_id,
        title=title,
        points=points,
        pack_name=pack_name,
        scene_idx=scene_idx,
        slot_count=slot_count,
    )


def _build_liquid_html(template_id: str, vp_w: int, vp_h: int, title: str, eyebrow: str, cues_json: str, font_css: str) -> str:
    """构建 liquid-prism 与 liquid-dock 原生 CSS backdrop-filter 液态玻璃网页场景（自适应横竖屏）。"""
    import html as html_mod

    safe_title = html_mod.escape((title or "自动剪辑")[:22])
    safe_eb = html_mod.escape((eyebrow or ("ON AIR" if template_id == "liquid-dock" else "本期口播"))[:18])
    is_dock = template_id == "liquid-dock"
    is_portrait = vp_h > vp_w
    prism_cam_css = "left:6%;top:5%;width:88%;height:54%;border-radius:20px" if is_portrait else "left:48.5%;top:3%;width:49%;height:94%;border-radius:24px"
    prism_glass_css = "left:8%;top:62%;width:84%;padding:18px 22px;border-radius:18px" if is_portrait else "left:5.5%;top:34%;width:38%;padding:22px 26px;border-radius:20px"
    dock_cam_css = "left:0;top:0;width:100%;height:100%;transform:none;border-radius:0;border:none" if is_portrait else "left:50%;top:0;height:100%;width:auto;aspect-ratio:9/16;transform:translateX(-50%);border-radius:0;border:none"
    css = f"""
{font_css}
*{{box-sizing:border-box;margin:0;padding:0}}
html,body{{width:{vp_w}px;height:{vp_h}px;overflow:hidden;background:#0d1016;font-family:'Noto Sans CJK SC','WenQuanYi Zen Hei','WenQuanYi Micro Hei','Microsoft YaHei',sans-serif;color:#fff}}
#bg{{position:absolute;inset:0;width:100%;height:100%;object-fit:cover;filter:blur(28px) brightness(.62);transform:scale(1.12)}}
#camWrap{{position:absolute;overflow:hidden;background:#111;border:1.5px solid rgba(255,255,255,.32);box-shadow:0 24px 60px rgba(0,0,0,.45)}}
#camWrap img{{width:100%;height:100%;object-fit:cover;display:block}}
.prism-layout #camWrap{{{prism_cam_css}}}
.dock-layout #camWrap{{{dock_cam_css}}}
#glass{{position:absolute;background:rgba(36,42,56,.38);-webkit-backdrop-filter:blur(24px) saturate(1.45);backdrop-filter:blur(24px) saturate(1.45);border:1.2px solid rgba(255,255,255,.45);box-shadow:inset 0 1px 0 rgba(255,255,255,.55),0 18px 45px rgba(0,0,0,.38)}}
.prism-layout #glass{{{prism_glass_css}}}
.dock-layout #glass{{left:50%;bottom:10%;transform:translateX(-50%);min-width:44%;max-width:84%;padding:12px 30px;border-radius:999px;text-align:center}}
#glass small{{display:block;font-size:14px;letter-spacing:.08em;color:rgba(228,236,248,.85);margin-bottom:5px}}
#glass h2{{font-size:{24 if is_portrait else 28}px;font-weight:700;line-height:1.2}}
#subBar{{position:fixed;left:8%;right:8%;bottom:{'8%' if is_portrait else '5%'};text-align:center;font-size:{20 if is_portrait else 24}px;font-weight:700;text-shadow:0 2px 6px rgba(0,0,0,.92)}}
"""
    cls = "dock-layout" if is_dock else "prism-layout"
    dock_js = "document.getElementById('glassTxt').textContent=(cue&&cue.text)||title;" if is_dock else "document.getElementById('subBar').textContent=(cue&&cue.text)||'';"
    return f"""<!doctype html><html><head><meta charset="utf-8"><style>{css}</style></head>
<body class="{cls}"><img id="bg"><div id="camWrap"><img id="cam"></div>
<div id="glass"><small>{safe_eb}</small><h2 id="glassTxt">{safe_title}</h2></div><div id="subBar"></div>
<script>
const CUES={cues_json}, title={json.dumps(title, ensure_ascii=False)};
window.drawEpisode=async(time,_st,_cy,photo)=>{{
  if(photo){{for(const id of ['bg','cam']){{const el=document.getElementById(id);if(el.src!==photo){{el.src=photo;try{{await el.decode()}}catch{{}}}}}}}}
  const cue=CUES.find(c=>time>=c.start_sec&&time<=c.end_sec);
  {dock_js}
}};
</script></body></html>"""


def _build_pack_html(
    pack_dir: Path,
    manifest: dict[str, Any],
    scene_cfg: dict[str, Any],
    template_id: str,
    vp_w: int,
    vp_h: int,
    title: str,
    labels: list[str],
    cues_json: str,
    font_css: str,
) -> str:
    """构建 11 套阿杜原生动效包离线执行 HTML 页面（等比自适应视口防竖屏拉伸 + 安全槽位替换）。"""
    css = (pack_dir / "style.css").read_text(encoding="utf-8") if (pack_dir / "style.css").is_file() else ""
    # 必须按 min(vp_w/1920, vp_h/1080) 等比缩放并居中舞台，严禁非等比 scale(vp_w/1920, vp_h/1080) 导致 9:16 竖屏 3 倍纵向拉伸
    uni_scale = min(vp_w / 1920.0, vp_h / 1080.0)
    offset_x = (vp_w - 1920.0 * uni_scale) * 0.5
    offset_y = (vp_h - 1080.0 * uni_scale) * 0.5
    is_portrait = vp_h > vp_w
    need_backdrop = offset_x > 1.0 or offset_y > 1.0

    scripts: list[str] = []
    for name in ["config.js", "lib.js", *(manifest.get("runtimeFiles") or [])]:
        fp = pack_dir / name
        if fp.is_file():
            scripts.append(fp.read_text(encoding="utf-8"))
    raw_scene = (pack_dir / scene_cfg["sourceCodeFile"]).read_text(encoding="utf-8")
    slotted_scene = _inject_safe_slots(raw_scene, list(scene_cfg.get("slots") or []), template_id)
    scripts.append(slotted_scene)
    joined_scripts = "\n;\n".join(scripts).replace("</script>", "<\\/script>")
    backdrop_css = "#ambientBg{position:absolute;inset:0;width:100%;height:100%;object-fit:cover;filter:blur(26px) brightness(.44);transform:scale(1.1);z-index:0}" if need_backdrop else ""
    backdrop_html = "<img id='ambientBg'>" if need_backdrop else ""
    cap_bottom = "10%" if is_portrait else "14px"
    cap_font_px = 16 if is_portrait else 18
    extra_css = (
        f"{font_css}\n{css}\n"
        f"html,body{{width:{vp_w}px!important;height:{vp_h}px!important;margin:0;overflow:hidden;background:#0b0e14!important}}"
        f"{backdrop_css}"
        f"#stage{{position:absolute!important;left:{offset_x:.2f}px!important;top:{offset_y:.2f}px!important;transform-origin:0 0!important;transform:scale({uni_scale:.6f},{uni_scale:.6f})!important;width:1920px!important;height:1080px!important;z-index:1}}"
        ".cam img{object-fit:cover}"
        f"#caption{{position:fixed;bottom:{cap_bottom};left:8%;right:8%;text-align:center;font:600 {cap_font_px}px 'Noto Sans CJK SC','WenQuanYi Zen Hei','WenQuanYi Micro Hei','Microsoft YaHei',sans-serif;pointer-events:none;z-index:99}}"
        "#caption span:not(:empty){background:rgba(16,21,28,.85);color:#fff;border-radius:6px;padding:4px 12px}"
    )
    harness = f"""
(function(){{
  const CUES={cues_json}, LABELS={json.dumps(labels, ensure_ascii=False)}, TITLE={json.dumps(title, ensure_ascii=False)};
  const sc=SCENES[0];
  let curPhoto='';
  const bindings=[];
  const w0=document.createTreeWalker(sc.el,NodeFilter.SHOW_TEXT);
  while(w0.nextNode()){{const n=w0.currentNode;if(n.data.includes('OPCSLOT'))bindings.push([n,n.data]);}}
  const capEl=document.querySelector('#caption span');
  const abgEl=document.getElementById('ambientBg');
  window.drawEpisode=async(time,sourceTime,_cycle,livePhoto)=>{{
    if(livePhoto)curPhoto=livePhoto;
    window.MACRO_OUTPUT_T=time; window.PACK_BRAND_HTML='AI-OPC';
    sc.el.style.display='block';
    if(typeof sc.update==='function')sc.update(sourceTime);
    if(curPhoto){{
      if(abgEl&&abgEl.getAttribute('src')!==curPhoto){{abgEl.src=curPhoto;try{{await abgEl.decode()}}catch{{}}}}
      await Promise.all([...sc.el.querySelectorAll('img')].map(async el=>{{
        if(el.getAttribute('src')!==curPhoto)el.src=curPhoto;
        try{{await el.decode()}}catch{{}}
      }}));
    }}
    for(const [n,pat] of bindings)n.data=pat.replace(/OPCSLOT(\\d+)END/g,(_,i)=>LABELS[Number(i)]||TITLE);
    const w1=document.createTreeWalker(sc.el,NodeFilter.SHOW_TEXT);
    while(w1.nextNode()){{const n=w1.currentNode;if(n.data.includes('OPCSLOT'))n.data=n.data.replace(/OPCSLOT(\\d+)END/g,(_,i)=>LABELS[Number(i)]||TITLE);}}
    const cue=CUES.find(c=>time>=c.start_sec&&time<=c.end_sec);
    capEl.textContent=cue?cue.text:'';
  }};
}})();
"""
    return (
        f"<!doctype html><html><head><meta charset='utf-8'><style>{extra_css}</style></head>"
        f"<body>{backdrop_html}<div id='stage'><div id='world'></div><div id='fx'></div><div id='ov'></div></div>"
        f"<div id='caption'><span></span></div>"
        f"<script>{joined_scripts}\n;\n{harness}</script></body></html>"
    )


def _run_chromium_pipeline(
    src: PreparedMediaSource,
    template_id: str,
    preset: dict[str, Any],
    cfg: dict[str, Any],
    chromium_bin: str,
    crf: int,
) -> dict[str, Any]:
    """启动纯 CPU Headless Chromium 以 24fps 截屏直喂 FFmpeg 合成。"""
    pack_name = str(cfg.get("pack") or preset.get("pack") or template_id)
    raw_scene = cfg.get("scene")
    scene_idx = int(raw_scene) if raw_scene is not None else int(preset.get("scene", 0))
    title = str(cfg.get("hero_title") or cfg.get("topic") or cfg.get("title") or preset["name"])
    eyebrow = str(cfg.get("hero_eyebrow") or cfg.get("eyebrow") or "")
    subtitles = list(cfg.get("subtitles") or [])
    cues_json = json.dumps(subtitles, ensure_ascii=False)
    font_css = _build_font_css()

    vp_w = min(960, src.out_w) if src.out_w >= src.out_h else min(540, src.out_w)
    vp_h = max(2, int(round(vp_w * src.out_h / max(1, src.out_w) / 2.0)) * 2)

    if template_id in _LIQUID_IDS:
        html_doc = _build_liquid_html(template_id, vp_w, vp_h, title, eyebrow, cues_json, font_css)
        src_start, src_dur = 0.0, src.duration_sec
    else:
        pack_dir = _PACKS_ROOT / pack_name / "1.0.0"
        manifest_path = pack_dir / "manifest.json"
        if not manifest_path.is_file():
            raise FileNotFoundError(f"未找到动效包清单: {manifest_path}")
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        scenes = manifest.get("scenes") or []
        if scene_idx < 0 or scene_idx >= len(scenes):
            raise IndexError(f"场景索引越界: {scene_idx}")
        scene_cfg = scenes[scene_idx]
        src_start = float((scene_cfg.get("source") or {}).get("start", 0.0))
        src_end = float((scene_cfg.get("source") or {}).get("end", src_start + 10.0))
        src_dur = max(0.5, src_end - src_start)
        raw_pts = [str(p).strip() for p in (cfg.get("points") or cfg.get("stages") or []) if str(p).strip()]
        if not raw_pts:
            raw_pts = extract_keywords(" ".join(str(c.get("text") or "") for c in subtitles), limit=3)
        text_slot_count = sum(1 for s in (scene_cfg.get("slots") or []) if s.get("type") == "text")
        labels = _slot_labels_for_template(
            template_id,
            title,
            raw_pts,
            pack_name=pack_name,
            scene_idx=scene_idx,
            slot_count=text_slot_count,
        )
        raw_ov = cfg.get("slot_overrides")
        overrides: dict[str, Any] = raw_ov if isinstance(raw_ov, dict) else {}
        for k, v in overrides.items():
            if str(k).isdigit() and 0 <= int(k) < len(labels):
                labels[int(k)] = str(v)
        html_doc = _build_pack_html(pack_dir, manifest, scene_cfg, template_id, vp_w, vp_h, title, labels, cues_json, font_css)

    cycles = max(1, round(src.duration_sec / src_dur))
    period = src.duration_sec / cycles
    ffmpeg_bin = resolve_ffmpeg()

    with _CHROMIUM_RENDER_SEMAPHORE, tempfile.TemporaryDirectory(prefix="opc_cm_frames_") as tmp_str:
        tmp_dir = Path(tmp_str)
        frame_window: _SlidingFrameUriWindow | None = None
        static_uri: str | None = None
        if src.video_path:
            run_ffmpeg(
                [
                    "-i", src.video_path, "-an",
                    "-vf", f"fps={src.out_fps:.3f},scale=640:640:force_original_aspect_ratio=decrease,scale='trunc(iw/2)*2':'trunc(ih/2)*2'",
                    "-frames:v", str(src.total_frames), "-q:v", "4", str(tmp_dir / "src_%06d.jpg"),
                ]
            )
            frame_window = _SlidingFrameUriWindow(tmp_dir, src.total_frames, window_size=_FRAME_WINDOW_SIZE)
        else:
            assert src.static_image is not None
            thumb = ImageOps.fit(src.static_image, (640, int(round(640 * src.src_h / max(1, src.src_w)))), method=Image.Resampling.LANCZOS)
            p_jpg = tmp_dir / "portrait.jpg"
            thumb.save(p_jpg, format="JPEG", quality=88)
            static_uri = "data:image/jpeg;base64," + base64.b64encode(p_jpg.read_bytes()).decode("ascii")

        cmd = [ffmpeg_bin, "-hide_banner", "-loglevel", "error", "-y", "-f", "image2pipe", "-vcodec", "mjpeg", "-framerate", f"{src.out_fps:.3f}", "-i", "pipe:0"]
        if src.audio_path:
            cmd.extend(["-i", src.audio_path, "-map", "0:v:0", "-map", "1:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
        elif src.video_path and src.has_orig_audio:
            cmd.extend(["-i", src.video_path, "-map", "0:v:0", "-map", "1:a:0", "-c:a", "aac", "-b:a", "192k", "-shortest"])
        else:
            cmd.extend(["-map", "0:v:0", "-an"])
        cmd.extend(
            [
                "-vf", f"scale={src.out_w}:{src.out_h}:flags=lanczos,setsar=1,format=yuv420p",
                "-t", f"{src.duration_sec:.4f}", "-c:v", "libx264", "-preset", "fast", "-crf", str(crf),
                "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(src.out_path),
            ]
        )
        err_log = tmp_dir / "ffmpeg.log"
        with HeadlessChromiumSession(chromium_bin, vp_w, vp_h) as browser, open(err_log, "w+b") as err_f:
            browser.set_content(html_doc)
            proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=err_f)
            assert proc.stdin is not None
            try:
                for n in range(src.total_frames):
                    t_sec = n / src.out_fps
                    cycle = int(t_sec // period)
                    src_t = src_start + ((t_sec % period) / period) * max(0.05, src_dur - 0.03)
                    uri = frame_window.get_uri(n) if frame_window is not None else (static_uri if n == 0 else None)
                    browser.eval_js(f"window.drawEpisode({t_sec:.5f},{src_t:.5f},{cycle},{json.dumps(uri)})")
                    proc.stdin.write(browser.capture_jpeg(quality=89))
            finally:
                proc.stdin.close()
            ret = proc.wait(timeout=load_settings().ffmpeg_timeout_sec)
            if ret != 0:
                raise MediaWorkerError(f"Chromium 管道编码失败 (code={ret}): {err_log.read_text('utf-8', 'ignore')[-500:]}", status_code=500)

    return {
        "template_id": template_id,
        "template_name": preset["name"],
        "output_path": str(src.out_path),
        "rendered_frames": src.total_frames,
        "font_path": resolve_best_cjk_font() or "PIL_DEFAULT",
        "render_engine": "chromium_motion",
        "rmbg": {"applied": False, "reason": "动效包场景不依赖 RMBG", "elapsed_ms": 0},
        "meta": {"render_engine": "chromium_motion", "chromium_bin": chromium_bin, "pack": pack_name, "scene": scene_idx},
        "media": probe_media(str(src.out_path)),
    }


def render_chromium_motion_video(
    template_id: str,
    preset: dict[str, Any],
    output_path: str,
    video_path: str | None = None,
    image_path: str | None = None,
    audio_path: str | None = None,
    width: int | None = None,
    height: int | None = None,
    fps: float | None = None,
    duration_sec: float | None = None,
    config: dict[str, Any] | None = None,
    crf: int = 20,
) -> dict[str, Any]:
    """优先调用纯 CPU 原生 Headless Chromium 渲染，不可用或失败时自动回退高还原矢量引擎。"""
    cfg = dict(config or {})
    prefer_chromium = bool(cfg.get("prefer_chromium", True))
    chromium_bin = probe_chromium_binary() if prefer_chromium else None
    fallback_reason = ""
    if chromium_bin:
        try:
            src = prepare_media_source(
                output_path=output_path,
                video_path=video_path,
                image_path=image_path,
                audio_path=audio_path,
                width=width,
                height=height,
                fps=fps or 24.0,
                duration_sec=duration_sec,
                default_aspect=str(preset.get("aspect_ratio", "16:9")),
            )
            return _run_chromium_pipeline(src, template_id, preset, cfg, chromium_bin, crf)
        except Exception as exc:
            fallback_reason = f"chromium_failed:{exc.__class__.__name__}:{str(exc)[:160]}"
    else:
        fallback_reason = "chromium_disabled_or_missing"

    if template_id in _LIQUID_IDS:
        res = render_liquid_glass_video(
            template_id=template_id,
            preset=preset,
            output_path=output_path,
            video_path=video_path,
            image_path=image_path,
            audio_path=audio_path,
            width=width,
            height=height,
            fps=fps,
            duration_sec=duration_sec,
            config=cfg,
            crf=crf,
            engine_label="vector_fallback",
        )
        res["meta"]["chromium_fallback_reason"] = fallback_reason
        return res

    return render_vector_scene_video(
        template_id=template_id,
        preset=preset,
        output_path=output_path,
        video_path=video_path,
        image_path=image_path,
        audio_path=audio_path,
        width=width,
        height=height,
        fps=fps,
        duration_sec=duration_sec,
        config=cfg,
        crf=crf,
        fallback_reason=fallback_reason,
    )
