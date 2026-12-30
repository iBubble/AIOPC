"""纯 CPU 原生 Headless Chromium 探测与零第三方依赖轻量 CDP 客户端。"""

from __future__ import annotations

import base64
import hashlib
import json
import os
import re
import shutil
import socket
import struct
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any
from urllib.parse import urlparse


def parse_devtools_port_from_line(line: str) -> int | None:
    """从 Chromium stderr 文本行中解析 DevTools 监听端口号。"""
    m = re.search(r"DevTools listening on ws://[^:\s]+:(\d+)/", str(line or ""))
    if not m:
        return None
    port = int(m.group(1))
    return port if 0 < port < 65536 else None


def _find_in_browsers_dir(root: Path) -> str | None:
    if not root.is_dir():
        return None
    patterns = (
        "**/chrome-headless-shell",
        "**/headless_shell",
        "**/chrome",
        "**/chromium",
    )
    for pat in patterns:
        for cand in sorted(root.glob(pat), reverse=True):
            if cand.is_file() and os.access(cand, os.X_OK):
                return str(cand)
    return None


def probe_chromium_binary() -> str | None:
    """按环境变量、PATH、/mnt/data/opc/browsers 与标准系统路径探测纯 CPU 可用 Chromium/Headless Shell。"""
    if os.getenv("OPC_DISABLE_CHROMIUM", "").strip().lower() in {"1", "true", "yes"}:
        return None
    env_bin = os.getenv("OPC_CHROMIUM_BIN", "").strip()
    if env_bin:
        return env_bin if os.path.isfile(env_bin) and os.access(env_bin, os.X_OK) else None

    for name in ("chromium", "chromium-headless-shell", "chromium-browser", "google-chrome", "google-chrome-stable"):
        found = shutil.which(name)
        if found:
            return found

    for bdir in (
        os.getenv("PLAYWRIGHT_BROWSERS_PATH", "").strip(),
        "/mnt/data/opc/browsers",
    ):
        if bdir:
            found = _find_in_browsers_dir(Path(bdir))
            if found:
                return found

    candidates = [
        "/usr/bin/chromium",
        "/usr/bin/chromium-browser",
        "/usr/bin/google-chrome",
        "/usr/lib64/chromium-browser/headless_shell",
        "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
        "/Applications/Chromium.app/Contents/MacOS/Chromium",
    ]
    for cand in candidates:
        if os.path.isfile(cand) and os.access(cand, os.X_OK):
            return cand
    return None


class _StdlibWebSocket:
    """零第三方依赖 RFC6455 客户端，仅用于本机 loopback CDP 通信。"""

    def __init__(self, ws_url: str, timeout: float = 15.0) -> None:
        parsed = urlparse(ws_url)
        host = parsed.hostname or "127.0.0.1"
        port = parsed.port or 80
        path = parsed.path + (f"?{parsed.query}" if parsed.query else "")
        self.sock = socket.create_connection((host, port), timeout=timeout)
        self.sock.settimeout(timeout)
        key = base64.b64encode(os.urandom(16)).decode("ascii")
        req = (
            f"GET {path} HTTP/1.1\r\n"
            f"Host: {host}:{port}\r\n"
            f"Upgrade: websocket\r\nConnection: Upgrade\r\n"
            f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n"
        )
        self.sock.sendall(req.encode("ascii"))
        buf = b""
        while b"\r\n\r\n" not in buf:
            chunk = self.sock.recv(4096)
            if not chunk:
                raise RuntimeError("CDP WebSocket 握手失败")
            buf += chunk
        if b"101" not in buf.split(b"\r\n", 1)[0]:
            raise RuntimeError("CDP WebSocket 未返回 101 Switching Protocols")
        self._buf = buf.split(b"\r\n\r\n", 1)[1]
        self._expected_accept = base64.b64encode(
            hashlib.sha1((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").encode("ascii")).digest()
        ).decode("ascii")

    def _read_exact(self, n: int) -> bytes:
        while len(self._buf) < n:
            chunk = self.sock.recv(max(4096, n - len(self._buf)))
            if not chunk:
                raise EOFError("CDP 连接已关闭")
            self._buf += chunk
        out = self._buf[:n]
        self._buf = self._buf[n:]
        return out

    def send_text(self, text: str) -> None:
        payload = text.encode("utf-8")
        mask = os.urandom(4)
        header = bytearray([0x81])
        length = len(payload)
        if length < 126:
            header.append(0x80 | length)
        elif length < 65536:
            header.append(0x80 | 126)
            header.extend(struct.pack("!H", length))
        else:
            header.append(0x80 | 127)
            header.extend(struct.pack("!Q", length))
        header.extend(mask)
        masked = bytes(b ^ mask[i % 4] for i, b in enumerate(payload))
        self.sock.sendall(bytes(header) + masked)

    def recv_text(self) -> str:
        chunks: list[bytes] = []
        while True:
            b1, b2 = self._read_exact(2)
            fin = bool(b1 & 0x80)
            opcode = b1 & 0x0F
            length = b2 & 0x7F
            if length == 126:
                length = struct.unpack("!H", self._read_exact(2))[0]
            elif length == 127:
                length = struct.unpack("!Q", self._read_exact(8))[0]
            if b2 & 0x80:
                mask = self._read_exact(4)
                raw = self._read_exact(length)
                data = bytes(b ^ mask[i % 4] for i, b in enumerate(raw))
            else:
                data = self._read_exact(length)
            if opcode == 0x8:
                raise EOFError("CDP WebSocket closed")
            if opcode == 0x9:
                # pong
                self.sock.sendall(b"\x8A\x80" + os.urandom(4))
                continue
            if opcode == 0xA:
                continue
            chunks.append(data)
            if fin:
                return b"".join(chunks).decode("utf-8")

    def close(self) -> None:
        try:
            self.sock.close()
        except Exception:
            pass


class HeadlessChromiumSession:
    """纯 CPU Headless Chromium CDP 会话管理器，支持零外网拦截与逐帧 24fps 截屏。"""

    def __init__(self, binary_path: str, viewport_w: int = 960, viewport_h: int = 540) -> None:
        self.binary_path = binary_path
        self.viewport_w = viewport_w
        self.viewport_h = viewport_h
        self._tmp_dir: tempfile.TemporaryDirectory[str] | None = None
        self._proc: subprocess.Popen[bytes] | None = None
        self._ws: _StdlibWebSocket | None = None
        self._msg_id = 0
        self._session_id: str | None = None

    def __enter__(self) -> "HeadlessChromiumSession":
        self._tmp_dir = tempfile.TemporaryDirectory(prefix="opc_chrome_")
        profile = Path(self._tmp_dir.name)
        bin_name = os.path.basename(self.binary_path).lower()
        is_headless_shell = "headless-shell" in bin_name or "headless_shell" in bin_name
        cmd = [self.binary_path]
        if not is_headless_shell:
            cmd.append("--headless")
        cmd.extend([
            "--no-sandbox",
            "--disable-gpu",
            "--disable-dev-shm-usage",
            "--no-first-run",
            "--disable-background-networking",
            "--mute-audio",
            "--hide-scrollbars",
            "--remote-debugging-port=0",
            f"--user-data-dir={profile}",
            "about:blank",
        ])
        self._proc = subprocess.Popen(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
        stderr_lines: list[str] = []
        stderr_port: list[int | None] = [None]

        def _drain_stderr() -> None:
            if not self._proc or not self._proc.stderr:
                return
            try:
                for raw in iter(self._proc.stderr.readline, b""):
                    line = raw.decode("utf-8", "ignore").strip()
                    if line:
                        stderr_lines.append(line)
                        if len(stderr_lines) > 30:
                            stderr_lines.pop(0)
                        parsed = parse_devtools_port_from_line(line)
                        if parsed is not None and stderr_port[0] is None:
                            stderr_port[0] = parsed
            except Exception:
                pass

        threading.Thread(target=_drain_stderr, daemon=True).start()

        port_file = profile / "DevToolsActivePort"
        ws_url = ""
        deadline = time.monotonic() + 12.0
        while time.monotonic() < deadline:
            if self._proc.poll() is not None:
                err = "\n".join(stderr_lines)[-400:]
                raise RuntimeError(f"Chromium 启动退出 ({self._proc.returncode}): {err}")
            port = stderr_port[0]
            if port is None and port_file.is_file():
                lines = port_file.read_text(encoding="utf-8", errors="ignore").splitlines()
                if lines and lines[0].strip().isdigit():
                    port = int(lines[0].strip())
            if port is not None:
                try:
                    with urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list", timeout=1.5) as resp:
                        pages = json.loads(resp.read().decode("utf-8"))
                    target = next((p for p in pages if p.get("type") == "page" and p.get("webSocketDebuggerUrl")), None)
                    if not target:
                        for method in ("PUT", "GET"):
                            try:
                                req_new = urllib.request.Request(f"http://127.0.0.1:{port}/json/new?about:blank", method=method)
                                with urllib.request.urlopen(req_new, timeout=1.5) as r_new:
                                    cand = json.loads(r_new.read().decode("utf-8"))
                                if cand.get("webSocketDebuggerUrl"):
                                    target = cand
                                    break
                            except urllib.error.HTTPError:
                                continue
                    if target:
                        ws_url = str(target["webSocketDebuggerUrl"])
                        break
                except Exception:
                    pass
            time.sleep(0.08)

        if not ws_url:
            self.__exit__()
            raise RuntimeError(f"Chromium DevTools 端口探测超时: {' | '.join(stderr_lines[-5:])}")
        try:
            self._ws = _StdlibWebSocket(ws_url, timeout=25.0)
            self.call("Page.enable")
            self.call("Runtime.enable")
            self.call(
                "Emulation.setDeviceMetricsOverride",
                {"width": self.viewport_w, "height": self.viewport_h, "deviceScaleFactor": 1, "mobile": False},
            )
            self.call(
                "Fetch.enable",
                {"patterns": [{"urlPattern": "http://*"}, {"urlPattern": "https://*"}]},
            )
        except Exception:
            self.__exit__()
            raise
        return self

    def __exit__(self, *_: Any) -> None:
        if self._ws is not None:
            self._ws.close()
            self._ws = None
        if self._proc is not None:
            if self._proc.stderr is not None:
                try:
                    self._proc.stderr.close()
                except Exception:
                    pass
            try:
                self._proc.terminate()
                self._proc.wait(timeout=3.0)
            except Exception:
                try:
                    self._proc.kill()
                except Exception:
                    pass
            self._proc = None
        if self._tmp_dir is not None:
            self._tmp_dir.cleanup()
            self._tmp_dir = None

    def call(self, method: str, params: dict[str, Any] | None = None) -> dict[str, Any]:
        assert self._ws is not None
        self._msg_id += 1
        req_id = self._msg_id
        payload: dict[str, Any] = {"id": req_id, "method": method, "params": params or {}}
        if self._session_id:
            payload["sessionId"] = self._session_id
        self._ws.send_text(json.dumps(payload))
        while True:
            msg = json.loads(self._ws.recv_text())
            if msg.get("method") == "Fetch.requestPaused":
                rid = (msg.get("params") or {}).get("requestId")
                if rid:
                    self._msg_id += 1
                    self._ws.send_text(
                        json.dumps({"id": self._msg_id, "method": "Fetch.failRequest", "params": {"requestId": rid, "errorReason": "BlockedByClient"}})
                    )
                continue
            if msg.get("id") == req_id:
                if "error" in msg:
                    raise RuntimeError(f"CDP {method} 失败: {msg['error']}")
                return msg.get("result") or {}

    def set_content(self, html_doc: str) -> None:
        tree = self.call("Page.getFrameTree")
        frame_id = tree["frameTree"]["frame"]["id"]
        self.call("Page.setDocumentContent", {"frameId": frame_id, "html": html_doc})

    def eval_js(self, expression: str, await_promise: bool = True) -> Any:
        res = self.call(
            "Runtime.evaluate",
            {"expression": expression, "awaitPromise": await_promise, "returnByValue": True},
        )
        if "exceptionDetails" in res:
            raise RuntimeError(f"JS 执行异常: {res['exceptionDetails']}")
        return (res.get("result") or {}).get("value")

    def capture_jpeg(self, quality: int = 89) -> bytes:
        res = self.call("Page.captureScreenshot", {"format": "jpeg", "quality": quality})
        return base64.b64decode(res["data"])
