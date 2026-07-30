"""数据模型（领域实体）。"""

from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class Sample:
    """单点遥测样本。"""

    index: int
    value: float


@dataclass(frozen=True)
class Anomaly:
    """异常点。"""

    index: int
    value: float
    score: float
    reason: str | None = None
