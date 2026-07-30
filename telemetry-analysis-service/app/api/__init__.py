"""API 路由聚合。"""

from __future__ import annotations

from fastapi import APIRouter

from app.api.analyze import router as analyze_router
from app.api.health import router as health_router

router = APIRouter()
router.include_router(health_router)
router.include_router(analyze_router, prefix="/api")
