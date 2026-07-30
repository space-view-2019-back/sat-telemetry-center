"""遥测分析服务入口。"""

from __future__ import annotations

import uvicorn
from fastapi import FastAPI

from app.api import router as api_router
from app.config import get_settings


def create_app() -> FastAPI:
    settings = get_settings()
    app = FastAPI(
        title="Telemetry Analysis Service",
        version="0.1.0",
        description="卫星遥测异常检测分析服务（3-Sigma、IQR、MAD、Prophet）",
    )
    app.include_router(api_router, prefix="/analyze")
    app.state.settings = settings
    return app


app = create_app()


if __name__ == "__main__":
    uvicorn.run("main:app", host="0.0.0.0", port=8002, reload=True)
