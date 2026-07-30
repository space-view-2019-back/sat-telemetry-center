"""MAD 异常检测测试。"""

from __future__ import annotations

from app.algorithms.mad import detect
from app.models.entities import Sample


def test_detect_outlier() -> None:
    values = [10, 11, 9, 10, 11, 9, 10, 50]
    samples = [Sample(index=i, value=float(v)) for i, v in enumerate(values)]
    out = detect(samples, sensitivity=3.0)
    assert any(a.index == 7 for a in out)
