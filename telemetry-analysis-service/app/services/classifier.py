"""参数类型分类器。"""

from __future__ import annotations

from app.schemas.analysis import ClassifyRequest, ClassifyResponse, ParamCategory


class ParameterClassifier:
    """基于样本特征做简单分类。"""

    def classify(self, req: ClassifyRequest) -> ClassifyResponse:
        if not req.values:
            raise ValueError("values is empty")
        uniq = set(req.values)
        if len(uniq) <= 2 and all(isinstance(v, (int, float)) for v in uniq):
            return ClassifyResponse(
                category=ParamCategory.STATE,
                confidence=0.8,
                rationale=f"only {len(uniq)} unique values",
            )
        if all(float(v).is_integer() for v in req.values):
            return ClassifyResponse(
                category=ParamCategory.DISCRETE,
                confidence=0.7,
                rationale="all integer values",
            )
        return ClassifyResponse(
            category=ParamCategory.CONTINUOUS,
            confidence=0.9,
            rationale="non-integer real values",
        )
