"""MAD (Median Absolute Deviation) 异常检测。"""

from __future__ import annotations

import math
import statistics

from app.models.entities import Anomaly, Sample


def detect(samples: list[Sample], sensitivity: float = 3.0) -> list[Anomaly]:
    if len(samples) < 4:
        return []
    values = [s.value for s in samples]
    median = statistics.median(values)
    abs_dev = [abs(v - median) for v in values]
    mad = statistics.median(abs_dev)
    if mad == 0:
        return []
    # 1.4826 是正态分布下 MAD 与标准差的近似换算
    z_score = 0.6745 / mad
    out: list[Anomaly] = []
    for s in samples:
        z = (s.value - median) * z_score
        if abs(z) >= sensitivity:
            out.append(
                Anomaly(
                    index=s.index,
                    value=s.value,
                    score=min(abs(z) / (sensitivity * 2.0), 1.0),
                    reason=f"mad-z={z:.2f}",
                )
            )
    return out
