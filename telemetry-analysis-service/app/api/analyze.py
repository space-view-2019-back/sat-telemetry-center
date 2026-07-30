"""参数分类与异常检测接口。"""

from __future__ import annotations

from fastapi import APIRouter, HTTPException, status

from app.schemas.analysis import (
    ClassifyRequest,
    ClassifyResponse,
    DetectRequest,
    DetectResponse,
)
from app.services.analyzer import TelemetryAnalyzer
from app.services.classifier import ParameterClassifier

router = APIRouter(prefix="/v1", tags=["analyze"])

_classifier = ParameterClassifier()
_analyzer = TelemetryAnalyzer()


@router.post("/classify", response_model=ClassifyResponse)
async def classify_param(req: ClassifyRequest) -> ClassifyResponse:
    """对遥测参数类型做基础分类（连续/离散/状态）。"""
    try:
        return _classifier.classify(req)
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e)) from e


@router.post("/detect", response_model=DetectResponse)
async def detect_anomaly(req: DetectRequest) -> DetectResponse:
    """基于所选算法对序列做异常检测。"""
    try:
        return _analyzer.detect(req)
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e)) from e
