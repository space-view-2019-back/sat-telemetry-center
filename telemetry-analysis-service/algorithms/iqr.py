"""IQR 异常检测（基于四分位距）。"""

from __future__ import annotations

from app.models.entities import Anomaly, Sample


def _quantile(values: list[float], q: float) -> float:
    if not values:
        raise ValueError("empty")
    s = sorted(values)
    pos = (len(s) - 1) * q
    lo = int(pos)
    hi = min(lo + 1, len(s) - 1)
    frac = pos - lo
    return s[lo] * (1 - frac) + s[hi] * frac


def detect(samples: list[Sample], sensitivity: float = 1.5) -> list[Anomaly]:
    if len(samples) < 4:
        return []
    values = [s.value for s in samples]
    q1 = _quantile(values, 0.25)
    q3 = _quantile(values, 0.75)
    iqr = q3 - q1
    if iqr == 0:
        return []
    low = q1 - sensitivity * iqr
    high = q3 + sensitivity * iqr
    out: list[Anomaly] = []
    for s in samples:
        if s.value < low or s.value > high:
            distance = max(low - s.value, s.value - high) / iqr
            out.append(
                Anomaly(
                    index=s.index,
                    value=s.value,
                    score=min(distance / (sensitivity * 2.0), 1.0),
                    reason=f"outside [{low:.2f}, {high:.2f}]",
                )
            )
    return out
