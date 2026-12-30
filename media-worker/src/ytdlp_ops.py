"""基于 yt-dlp 与 SSRF 防护的安全远程视频 URL 下载及元数据提取模块。"""

from __future__ import annotations

import importlib.util
import ipaddress
import json
import os
import shutil
import socket
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import Any
from urllib.parse import urlparse

import httpx

from src.config import MediaWorkerError, load_settings
from src.media_env import resolve_ffmpeg
from src.probe import ensure_output_parent, probe_media

MAX_DURATION_SEC = 3600.0
MAX_SIZE_BYTES = 500 * 1024 * 1024
MAX_TIMEOUT_SEC = 600.0

_BLOCKED_NETWORKS = (
    ipaddress.ip_network("0.0.0.0/8"),
    ipaddress.ip_network("10.0.0.0/8"),
    ipaddress.ip_network("100.64.0.0/10"),
    ipaddress.ip_network("127.0.0.0/8"),
    ipaddress.ip_network("169.254.0.0/16"),
    ipaddress.ip_network("172.16.0.0/12"),
    ipaddress.ip_network("192.0.0.0/24"),
    ipaddress.ip_network("192.168.0.0/16"),
    ipaddress.ip_network("198.18.0.0/15"),
    ipaddress.ip_network("224.0.0.0/4"),
    ipaddress.ip_network("240.0.0.0/4"),
    ipaddress.ip_network("::1/128"),
    ipaddress.ip_network("::/128"),
    ipaddress.ip_network("fc00::/7"),
    ipaddress.ip_network("fe80::/10"),
    ipaddress.ip_network("ff00::/8"),
)

# 仅限单测显式 monkeypatch 放行本地回环测试服务，生产恒为 False
_ALLOW_LOOPBACK_FOR_TEST = False


def _is_blocked_ip(ip_obj: ipaddress.IPv4Address | ipaddress.IPv6Address) -> bool:
    if isinstance(ip_obj, ipaddress.IPv6Address) and ip_obj.ipv4_mapped is not None:
        ip_obj = ip_obj.ipv4_mapped
    if (
        ip_obj.is_loopback
        or ip_obj.is_private
        or ip_obj.is_link_local
        or ip_obj.is_multicast
        or ip_obj.is_reserved
        or ip_obj.is_unspecified
    ):
        return True
    return any(ip_obj in net for net in _BLOCKED_NETWORKS)


def validate_safe_public_url(raw_url: str) -> str:
    """严格校验 http/https 白名单并通过 DNS 解析拦截内网/回环/链路本地/保留 IP，防御 SSRF。"""
    cleaned = (raw_url or "").strip()
    if not cleaned or cleaned.startswith("-") or any(ord(ch) < 32 for ch in cleaned):
        raise MediaWorkerError("视频链接格式非法", status_code=400, error_code="INVALID_URL")

    parsed = urlparse(cleaned)
    scheme = (parsed.scheme or "").lower()
    if scheme not in {"http", "https"}:
        raise MediaWorkerError(
            f"仅支持 http/https 协议链接，拒绝协议: {parsed.scheme or 'empty'}",
            status_code=400,
            error_code="INVALID_URL_SCHEME",
        )
    host = (parsed.hostname or "").strip().lower()
    if not host:
        raise MediaWorkerError("视频链接缺少主机名", status_code=400, error_code="INVALID_URL")

    if not _ALLOW_LOOPBACK_FOR_TEST and (
        host == "localhost" or host.endswith((".localhost", ".local", ".internal"))
    ):
        raise MediaWorkerError(
            f"安全拦截：禁止访问本地或内网域名 ({host})",
            status_code=403,
            error_code="SSRF_BLOCKED",
        )

    try:
        ip_lit = ipaddress.ip_address(host)
    except ValueError:
        ip_lit = None

    if ip_lit is not None:
        if not _ALLOW_LOOPBACK_FOR_TEST and _is_blocked_ip(ip_lit):
            raise MediaWorkerError(
                f"安全拦截：禁止访问内网/回环/保留 IP ({ip_lit})",
                status_code=403,
                error_code="SSRF_BLOCKED",
            )
        return cleaned

    try:
        infos = socket.getaddrinfo(host, parsed.port or (443 if scheme == "https" else 80), type=socket.SOCK_STREAM)
    except socket.gaierror as exc:
        raise MediaWorkerError(f"无法解析目标主机域名 ({host}): {exc}", status_code=400, error_code="DNS_FAILED") from exc
    if not infos:
        raise MediaWorkerError(f"域名解析结果为空 ({host})", status_code=400, error_code="DNS_FAILED")
    for info in infos:
        addr_str = str(info[4][0]).split("%")[0]
        ip_obj = ipaddress.ip_address(addr_str)
        if not _ALLOW_LOOPBACK_FOR_TEST and _is_blocked_ip(ip_obj):
            raise MediaWorkerError(
                f"安全拦截：域名 {host} 解析指向内网/回环/保留 IP ({ip_obj})",
                status_code=403,
                error_code="SSRF_BLOCKED",
            )
    return cleaned


def _resolve_ytdlp_base_cmd() -> list[str] | None:
    exe = shutil.which("yt-dlp")
    if exe:
        return [exe]
    if importlib.util.find_spec("yt_dlp") is not None:
        return [sys.executable, "-m", "yt_dlp"]
    return None


def _run_subprocess(cmd: list[str], timeout_sec: float) -> subprocess.CompletedProcess[str]:
    try:
        return subprocess.run(cmd, capture_output=True, text=True, timeout=timeout_sec)
    except subprocess.TimeoutExpired as exc:
        raise MediaWorkerError(
            f"视频下载超时熔断（>{timeout_sec:.0f}s）",
            status_code=504,
            error_code="DOWNLOAD_TIMEOUT",
        ) from exc


def _download_direct_http(url: str, dst: Path, max_bytes: int, timeout_sec: float) -> dict[str, Any]:
    """当 yt-dlp 不可用或直连媒体流时执行带逐跳 SSRF 校验的流式下载。"""
    def _on_request(req: httpx.Request) -> None:
        validate_safe_public_url(str(req.url))

    total = 0
    ctype = ""
    timeout = httpx.Timeout(connect=15.0, read=min(60.0, timeout_sec), write=15.0, pool=10.0)
    with httpx.Client(timeout=timeout, follow_redirects=True, max_redirects=5, event_hooks={"request": [_on_request]}) as client:
        with client.stream("GET", url, headers={"User-Agent": "AI-OPC-MediaWorker/1.0"}) as resp:
            if resp.status_code >= 400:
                raise MediaWorkerError(f"远端 URL 返回错误 HTTP {resp.status_code}", status_code=502, error_code="UPSTREAM_HTTP_ERROR")
            ctype = (resp.headers.get("content-type") or "").split(";")[0].strip().lower()
            if ctype.startswith(("text/html", "application/xhtml", "application/xml")):
                raise MediaWorkerError("目标 URL 返回网页 HTML 且未启用 yt-dlp 解析", status_code=422, error_code="NON_VIDEO_URL")
            clen = resp.headers.get("content-length")
            if clen and clen.isdigit() and int(clen) > max_bytes:
                raise MediaWorkerError(f"视频体积超限（>{max_bytes // (1024 * 1024)}MB）", status_code=413, error_code="VIDEO_TOO_LARGE")

            dst.parent.mkdir(parents=True, exist_ok=True)
            with open(dst, "wb") as fh:
                for chunk in resp.iter_bytes(chunk_size=65536):
                    total += len(chunk)
                    if total > max_bytes:
                        raise MediaWorkerError(f"下载体积超过上限 {max_bytes // (1024 * 1024)}MB", status_code=413, error_code="VIDEO_TOO_LARGE")
                    if total <= 512 and chunk.lstrip().lower().startswith((b"<!doctype html", b"<html")):
                        raise MediaWorkerError("目标 URL 响应体为 HTML 网页而非视频流", status_code=422, error_code="NON_VIDEO_URL")
                    fh.write(chunk)
    return {"title": dst.stem, "extractor": "direct_http", "platform": "http", "webpage_url": url, "size_bytes": total}


_FORMAT_PRESETS: dict[str, str] = {
    "default": "bestvideo[ext=mp4]+bestaudio[ext=m4a]/best[ext=mp4]/best",
    "mp4_best": "bestvideo[ext=mp4]+bestaudio[ext=m4a]/best[ext=mp4]/best",
    "1080p": "bestvideo[height<=1080][ext=mp4]+bestaudio[ext=m4a]/best[height<=1080][ext=mp4]/best",
    "720p": "bestvideo[height<=720][ext=mp4]+bestaudio[ext=m4a]/best[height<=720][ext=mp4]/best",
}


def _resolve_target_path(output_path: str | None, output_dir: str | None, filename: str | None) -> Path:
    if output_path and output_path.strip():
        return ensure_output_parent(output_path.strip())
    base_dir = Path(output_dir.strip()) if (output_dir and output_dir.strip()) else (load_settings().default_work_dir / "downloads")
    base_dir.mkdir(parents=True, exist_ok=True)
    safe_name = Path((filename or "downloaded_video.mp4").strip()).name
    if not safe_name.lower().endswith((".mp4", ".mov", ".mkv", ".webm")):
        safe_name += ".mp4"
    return base_dir / safe_name


def download_video_url(
    url: str,
    output_path: str | None = None,
    output_dir: str | None = None,
    filename: str | None = None,
    max_duration_sec: float = MAX_DURATION_SEC,
    max_size_mb: float = 500.0,
    timeout_sec: float = 180.0,
    format_preference: str | None = None,
) -> dict[str, Any]:
    """安全下载远程 HTTP/HTTPS 视频 URL（严格防 SSRF、禁止 --exec、限时限体积与结构化探针返回）。"""
    safe_url = validate_safe_public_url(url)
    eff_max_dur = max(1.0, min(float(max_duration_sec), MAX_DURATION_SEC))
    eff_max_bytes = max(1024 * 1024, min(int(float(max_size_mb) * 1024 * 1024), MAX_SIZE_BYTES))
    eff_timeout = max(5.0, min(float(timeout_sec), MAX_TIMEOUT_SEC))
    target = _resolve_target_path(output_path, output_dir, filename)

    base_cmd = _resolve_ytdlp_base_cmd()
    info: dict[str, Any] = {}
    if base_cmd is None:
        info = _download_direct_http(safe_url, target, eff_max_bytes, eff_timeout)
    else:
        fmt = _FORMAT_PRESETS.get((format_preference or "default").strip().lower(), _FORMAT_PRESETS["default"])
        probe_cmd = [
            *base_cmd, "--ignore-config", "--no-playlist", "--no-warnings",
            "--dump-single-json", "--skip-download", "--socket-timeout", "20", "--", safe_url,
        ]
        meta_proc = _run_subprocess(probe_cmd, min(45.0, eff_timeout))
        if meta_proc.returncode == 0 and meta_proc.stdout.strip():
            try:
                raw_info = json.loads(meta_proc.stdout.splitlines()[-1])
                if isinstance(raw_info, dict):
                    info = raw_info
            except Exception:
                info = {}
        dur_hint = float(info.get("duration") or 0.0)
        if dur_hint > eff_max_dur:
            raise MediaWorkerError(f"视频时长 {dur_hint:.1f}s 超过安全上限 {eff_max_dur:.0f}s", status_code=422, error_code="VIDEO_TOO_LONG")
        size_hint = int(info.get("filesize") or info.get("filesize_approx") or 0)
        if size_hint > eff_max_bytes:
            raise MediaWorkerError(f"视频预计体积超限（>{eff_max_bytes // (1024 * 1024)}MB）", status_code=413, error_code="VIDEO_TOO_LARGE")
        for u_key in ("webpage_url", "url"):
            u_val = info.get(u_key)
            if isinstance(u_val, str) and u_val.startswith(("http://", "https://")):
                validate_safe_public_url(u_val)

        with tempfile.TemporaryDirectory(prefix="opc_ytdlp_") as tmpdir:
            out_tpl = str(Path(tmpdir) / "video.%(ext)s")
            dl_cmd = [
                *base_cmd, "--ignore-config", "--no-playlist", "--no-warnings", "--restrict-filenames",
                "--socket-timeout", "20", "--max-filesize", str(eff_max_bytes),
                "--ffmpeg-location", resolve_ffmpeg(), "--merge-output-format", "mp4",
                "-f", fmt, "-o", out_tpl, "--", safe_url,
            ]
            dl_proc = _run_subprocess(dl_cmd, eff_timeout)
            if dl_proc.returncode != 0:
                err_tail = (dl_proc.stderr or dl_proc.stdout or "").strip()[-500:]
                raise MediaWorkerError(f"yt-dlp 下载失败: {err_tail}", status_code=502, error_code="YTDLP_FAILED")
            candidates = sorted(Path(tmpdir).glob("video.*"), key=lambda p: p.stat().st_size, reverse=True)
            if not candidates:
                raise MediaWorkerError("yt-dlp 未产生有效视频文件", status_code=502, error_code="YTDLP_EMPTY")
            shutil.move(str(candidates[0]), str(target))

    final_size = os.path.getsize(target)
    if final_size > eff_max_bytes:
        target.unlink(missing_ok=True)
        raise MediaWorkerError("下载文件体积超过安全上限", status_code=413, error_code="VIDEO_TOO_LARGE")
    media = probe_media(str(target))
    if not media.get("has_video"):
        target.unlink(missing_ok=True)
        raise MediaWorkerError("下载结果不含有效视频流", status_code=422, error_code="INVALID_VIDEO_STREAM")
    if float(media.get("duration_sec") or 0.0) > eff_max_dur + 2.0:
        target.unlink(missing_ok=True)
        raise MediaWorkerError("视频实际时长超出允许上限", status_code=422, error_code="VIDEO_TOO_LONG")

    return {
        "url": safe_url,
        "output_path": str(target),
        "title": str(info.get("title") or target.stem),
        "extractor": "yt-dlp" if base_cmd else "direct_http",
        "platform": str(info.get("extractor_key") or info.get("extractor") or "http"),
        "webpage_url": str(info.get("webpage_url") or safe_url),
        "uploader": str(info.get("uploader") or ""),
        "thumbnail_url": str(info.get("thumbnail") or ""),
        "duration_sec": media["duration_sec"],
        "size_bytes": final_size,
        "width": media["width"],
        "height": media["height"],
        "fps": media["fps"],
        "has_video": media["has_video"],
        "has_audio": media["has_audio"],
        "media": media,
    }
