"""分析服务的请求/响应模型。"""

from __future__ import annotations

from enum import Enum
from typing import Literal

from pydantic import BaseModel, Field


class ParamCategory(str, Enum):
    """参数类型分类。"""

    CONTINUOUS = "continuous"
    DISCRETE = "discrete"
    STATE = "state"
    UNKNOWN = "unknown"


class ClassifyRequest(BaseModel):
    values: list[float] = Field(..., min_length=1, description="样本值序列")
    name: str | None = Field(default=None, description="参数名（可选）")


class ClassifyResponse(BaseModel):
    category: ParamCategory
    confidence: float = Field(ge=0.0, le=1.0)
    rationale: str | None = None


class DetectAlgorithm(str, Enum):
    THREE_SIGMA = "3sigma"
    IQR = "iqr"
    MAD = "mad"
    PROPHET = "prophet"


class AnomalyPoint(BaseModel):
    index: int
    value: float
    score: float
    reason: str | None = None


class DetectRequest(BaseModel):
    values: list[float] = Field(..., min_length=8, description="时间序列样本")
    algorithm: DetectAlgorithm = DetectAlgorithm.THREE_SIGMA
    sensitivity: float = Field(default=3.0, ge=0.5, le=10.0)


class DetectResponse(BaseModel):
    algorithm: Literal["3sigma", "iqr", "mad", "prophet"]
    anomalies: list[AnomalyPoint]
    summary: str
