"""3-Sigma 异常检测。"""

from __future__ import annotations

import math

from app.models.entities import Anomaly, Sample


def detect(samples: list[Sample], sensitivity: float = 3.0) -> list[Anomaly]:
    if not samples:
        return []
    values = [s.value for s in samples]
    mean = sum(values) / len(values)
    var = sum((v - mean) ** 2 for v in values) / len(values)
    std = math.sqrt(var)
    if std == 0:
        return []

    out: list[Anomaly] = []
    for s in samples:
        z = abs(s.value - mean) / std
        if z >= sensitivity:
            out.append(
                Anomaly(
                    index=s.index,
                    value=s.value,
                    score=min(z / (sensitivity * 2.0), 1.0),
                    reason=f"z={z:.2f} >= {sensitivity}",
                )
            )
    return out
