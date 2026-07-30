"""参数分类器测试。"""

from __future__ import annotations

from app.schemas.analysis import ClassifyRequest, ParamCategory
from app.services.classifier import ParameterClassifier


def test_state_when_two_unique() -> None:
    resp = ParameterClassifier().classify(ClassifyRequest(values=[0, 1, 0, 1, 1]))
    assert resp.category is ParamCategory.STATE


def test_continuous_default() -> None:
    resp = ParameterClassifier().classify(ClassifyRequest(values=[0.1, 0.2, 0.15, 0.3]))
    assert resp.category is ParamCategory.CONTINUOUS
