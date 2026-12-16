"""AI-OPC 创业谷 Python 媒体侧车 FastAPI 入口（127.0.0.1:29131）。"""

from __future__ import annotations

import logging
from datetime import datetime, timezone
from typing import Any

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse

from src.config import MediaWorkerError, load_settings
from src.media_env import get_env_health
from src.routes import router as internal_router

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(name)s - %(message)s",
)
logger = logging.getLogger("opc.media_worker")

app = FastAPI(
    title="AI-OPC Python Media Worker",
    version="1.0.0",
    description="纯 CPU 跨平台媒体探针、拆格抽帧、音频对齐、动效模板渲染与剪映/OTIO 导出侧车服务",
)


@app.exception_handler(MediaWorkerError)
async def handle_media_worker_error(request: Request, exc: MediaWorkerError) -> JSONResponse:
    """统一捕获业务异常并输出含时间戳与上下文的错误响应。"""
    ts = datetime.now(timezone.utc).isoformat()
    logger.warning(
        "ts=%s error_type=%s path=%s msg=%s",
        ts,
        exc.error_code,
        request.url.path,
        exc.message,
    )
    return JSONResponse(
        status_code=exc.status_code,
        content={
            "timestamp": ts,
            "error_code": exc.error_code,
            "detail": exc.message,
            "context": exc.detail,
        },
    )


@app.exception_handler(Exception)
async def handle_unexpected_error(request: Request, exc: Exception) -> JSONResponse:
    """兜底捕获未预期异常并记录完整堆栈日志。"""
    ts = datetime.now(timezone.utc).isoformat()
    logger.exception("ts=%s error_type=%s path=%s", ts, exc.__class__.__name__, request.url.path)
    return JSONResponse(
        status_code=500,
        content={
            "timestamp": ts,
            "error_code": "INTERNAL_ERROR",
            "detail": f"媒体处理发生未预期异常: {exc.__class__.__name__}: {exc}",
            "context": {"path": request.url.path},
        },
    )


@app.get("/healthz")
def healthz() -> dict[str, Any]:
    """免鉴权健康探活端点，返回 FFmpeg/FFprobe/字体与令牌配置状态。"""
    env_state = get_env_health()
    settings = load_settings()
    return {
        **env_state,
        "service": "opc-media-worker",
        "token_configured": bool(settings.internal_media_token),
        "srvor_subtitle_url": settings.srvor_subtitle_url,
    }


app.include_router(internal_router)


if __name__ == "__main__":
    import uvicorn

    cfg = load_settings()
    uvicorn.run("src.app:app", host=cfg.host, port=cfg.port, reload=False)
