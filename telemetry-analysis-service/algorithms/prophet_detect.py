"""Prophet 异常检测（占位实现）。

真正的 Prophet 推理依赖可选依赖 [ml]。在未安装时，提供一个线性回归近似实现，
保证接口稳定。生产部署时建议安装 `prophet` 与 `statsmodels`。
"""

from __future__ import annotations

from app.models.entities import Anomaly, Sample


def detect(samples: list[Sample], sensitivity: float = 3.0) -> list[Anomaly]:
    try:
        from prophet import Prophet  # type: ignore
    except Exception:
        return _linear_fallback(samples, sensitivity)

    import pandas as pd  # type: ignore

    df = pd.DataFrame({"ds": [s.index for s in samples], "y": [s.value for s in samples]})
    m = Prophet(interval_width=0.95)
    m.fit(df)
    future = m.make_future_dataframe(periods=0)
    forecast = m.predict(future)
    out: list[Anomaly] = []
    for s, yhat, lo, hi in zip(
        samples,
        forecast["yhat"].tolist(),
        forecast["yhat_lower"].tolist(),
        forecast["yhat_upper"].tolist(),
    ):
        if s.value < lo or s.value > hi:
            distance = max(lo - s.value, s.value - hi) / max(hi - lo, 1e-9)
            out.append(
                Anomaly(
                    index=s.index,
                    value=s.value,
                    score=min(distance, 1.0),
                    reason="prophet_interval",
                )
            )
    return out


def _linear_fallback(samples: list[Sample], sensitivity: float) -> list[Anomaly]:
    if len(samples) < 2:
        return []
    xs = [s.index for s in samples]
    ys = [s.value for s in samples]
    n = len(xs)
    mean_x = sum(xs) / n
    mean_y = sum(ys) / n
    num = sum((x - mean_x) * (y - mean_y) for x, y in zip(xs, ys))
    den = sum((x - mean_x) ** 2 for x in xs) or 1e-9
    slope = num / den
    intercept = mean_y - slope * mean_x
    residuals = [y - (slope * x + intercept) for x, y in zip(xs, ys)]
    var = sum(r ** 2 for r in residuals) / n
    std = var ** 0.5
    if std == 0:
        return []
    out: list[Anomaly] = []
    for s, r in zip(samples, residuals):
        z = abs(r) / std
        if z >= sensitivity:
            out.append(
                Anomaly(
                    index=s.index,
                    value=s.value,
                    score=min(z / (sensitivity * 2.0), 1.0),
                    reason="linear_fallback",
                )
            )
    return out
