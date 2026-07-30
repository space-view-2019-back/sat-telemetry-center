"""3-Sigma 异常检测测试。"""

from __future__ import annotations

from app.algorithms.three_sigma import detect
from app.models.entities import Sample


def test_no_anomaly_when_within_band() -> None:
    samples = [Sample(index=i, value=10.0 + (i * 0.01)) for i in range(20)]
    assert detect(samples, sensitivity=3.0) == []


def test_detect_outlier() -> None:
    samples = [Sample(index=i, value=10.0) for i in range(20)]
    samples[10] = Sample(index=10, value=100.0)
    out = detect(samples, sensitivity=3.0)
    assert any(a.index == 10 for a in out)
