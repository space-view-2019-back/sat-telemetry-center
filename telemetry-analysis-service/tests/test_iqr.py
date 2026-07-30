"""IQR 异常检测测试。"""

from __future__ import annotations

from app.algorithms.iqr import detect
from app.models.entities import Sample


def test_detect_extreme_outlier() -> None:
    values = [1, 2, 3, 4, 5, 6, 7, 8, 9, 100]
    samples = [Sample(index=i, value=float(v)) for i, v in enumerate(values)]
    out = detect(samples, sensitivity=1.5)
    assert any(a.index == 9 for a in out)
