"""内部路由 X-Internal-Token 鉴权依赖。"""

from __future__ import annotations

import hmac
from fastapi import Header, HTTPException, status

from src.config import load_settings


async def verify_internal_token(
    x_internal_token: str | None = Header(default=None, alias="X-Internal-Token"),
) -> str:
    """校验内部调用令牌：生产不可为空，采用恒定时间比对防止时序攻击。"""
    settings = load_settings()
    expected = settings.internal_media_token
    if not expected:
        raise HTTPException(
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            detail="服务未配置 INTERNAL_MEDIA_TOKEN，拒绝访问内部接口",
        )
    if not x_internal_token or not hmac.compare_digest(x_internal_token, expected):
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="无效或缺失 X-Internal-Token 请求头",
        )
    return x_internal_token
