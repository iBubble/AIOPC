"""媒体侧车服务配置与自定义异常基类。"""

from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path


class MediaWorkerError(Exception):
    """媒体侧车自定义异常基类，携带 HTTP 状态码与业务错误码。"""

    def __init__(
        self,
        message: str,
        status_code: int = 400,
        error_code: str = "MEDIA_ERROR",
        detail: dict | None = None,
    ) -> None:
        super().__init__(message)
        self.message = message
        self.status_code = status_code
        self.error_code = error_code
        self.detail = detail or {}


@dataclass(frozen=True)
class Settings:
    """运行期不可变配置，从环境变量实时读取。"""

    host: str
    port: int
    internal_media_token: str
    srvor_subtitle_url: str
    default_work_dir: Path
    rmbg_timeout_sec: float
    ffmpeg_timeout_sec: float


def load_settings() -> Settings:
    """加载当前环境变量配置（支持测试动态注入环境变量）。"""
    work_dir = Path(os.getenv("OPC_MEDIA_WORK_DIR", "/tmp/opc-media-worker"))
    return Settings(
        host=os.getenv("MEDIA_WORKER_HOST", "127.0.0.1"),
        port=int(os.getenv("MEDIA_WORKER_PORT", "29131")),
        internal_media_token=os.getenv("INTERNAL_MEDIA_TOKEN", "").strip(),
        srvor_subtitle_url=os.getenv(
            "SRVOR_SUBTITLE_URL", "http://127.0.0.1:29196"
        ).rstrip("/"),
        default_work_dir=work_dir,
        rmbg_timeout_sec=float(os.getenv("RMBG_TIMEOUT_SEC", "8.0")),
        ffmpeg_timeout_sec=float(os.getenv("FFMPEG_TIMEOUT_SEC", "600.0")),
    )
