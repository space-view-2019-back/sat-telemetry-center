"""
异常检测算法基础定义
"""
import logging
from abc import ABC, abstractmethod
from dataclasses import dataclass
from enum import Enum
from typing import List, Optional

import numpy as np


class AnomalyDetectionAlgorithmEnum(str, Enum):
    """异常检测算法枚举"""
    THREE_SIGMA = "3-sigma"
    IQR = "iqr"
    MAD = "mad"

    def __str__(self):
        return self.value


@dataclass
class AnomalyResult:
    """异常检测结果"""
    is_anomaly: bool
    anomaly_score: float
    algorithm_name: AnomalyDetectionAlgorithmEnum
    additional_info: dict


@dataclass
class AnomalyRange:
    """异常检测的正常值范围"""
    lower_bound: float
    upper_bound: float
    algorithm_name: AnomalyDetectionAlgorithmEnum
    data_points_count: int
    additional_info: dict


class BaseAnomalyDetector(ABC):
    """异常检测器基类"""

    def __init__(self, name: AnomalyDetectionAlgorithmEnum):
        self.name = name
        self.logger = logging.getLogger(f"AnomalyDetector.{name.value}")

    @abstractmethod
    def detect_anomalies(self, data: np.ndarray) -> List[AnomalyResult]:
        pass

    @abstractmethod
    def get_normal_range(self, data: np.ndarray) -> Optional['AnomalyRange']:
        pass

    @abstractmethod
    def get_minimum_data_points(self) -> int:
        pass
