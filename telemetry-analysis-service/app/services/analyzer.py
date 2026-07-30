"""遥测分析服务。"""

from __future__ import annotations

from app.algorithms import iqr, mad, prophet_detect, three_sigma
from app.models.entities import Sample
from app.schemas.analysis import (
    AnomalyPoint,
    DetectAlgorithm,
    DetectRequest,
    DetectResponse,
)


class TelemetryAnalyzer:
    """调度不同异常检测算法。"""

    def detect(self, req: DetectRequest) -> DetectResponse:
        samples = [Sample(index=i, value=v) for i, v in enumerate(req.values)]
        if req.algorithm is DetectAlgorithm.THREE_SIGMA:
            anomalies = three_sigma.detect(samples, sensitivity=req.sensitivity)
        elif req.algorithm is DetectAlgorithm.IQR:
            anomalies = iqr.detect(samples, sensitivity=req.sensitivity)
        elif req.algorithm is DetectAlgorithm.MAD:
            anomalies = mad.detect(samples, sensitivity=req.sensitivity)
        elif req.algorithm is DetectAlgorithm.PROPHET:
            anomalies = prophet_detect.detect(samples, sensitivity=req.sensitivity)
        else:
            raise ValueError(f"unsupported algorithm: {req.algorithm}")

        return DetectResponse(
            algorithm=req.algorithm.value,  # type: ignore[arg-type]
            anomalies=[AnomalyPoint(index=a.index, value=a.value, score=a.score, reason=a.reason) for a in anomalies],
            summary=f"detected {len(anomalies)} anomalies in {len(samples)} samples",
        )
