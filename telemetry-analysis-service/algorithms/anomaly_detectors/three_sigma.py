"""
3-Sigma 异常检测器
"""
from typing import List, Optional, Tuple

import numpy as np

from algorithms.anomaly_detectors.base import (
    BaseAnomalyDetector,
    AnomalyResult,
    AnomalyRange,
    AnomalyDetectionAlgorithmEnum,
)


class ThreeSigmaDetector(BaseAnomalyDetector):
    """
    3-Sigma异常检测器

    适用于：
    - 近似正态分布的数据
    - 稳定的时间序列数据

    原理：
    - 基于正态分布假设，99.7%的数据应在μ±3σ范围内
    - 超出此范围的数据被认为是异常值
    """

    def __init__(self, sigma_multiplier: float = 3.0):
        super().__init__(AnomalyDetectionAlgorithmEnum.THREE_SIGMA)
        self.sigma_multiplier = sigma_multiplier

    def calculate_sigma_stats(self, data: np.ndarray) -> Tuple[float, float, float, float]:
        mean = np.mean(data)
        std_dev = np.std(data, ddof=1)
        lower_bound = mean - self.sigma_multiplier * std_dev
        upper_bound = mean + self.sigma_multiplier * std_dev
        return float(mean), float(std_dev), float(lower_bound), float(upper_bound)

    def detect_anomalies(self, data: np.ndarray) -> List[AnomalyResult]:
        if len(data) < self.get_minimum_data_points():
            return []

        mean, std_dev, lower_bound, upper_bound = self.calculate_sigma_stats(data)
        results = []
        for value in data:
            is_anomaly = value < lower_bound or value > upper_bound
            z_score = (value - mean) / std_dev if std_dev > 0 else 0
            anomaly_score = min(1.0, abs(z_score) / self.sigma_multiplier) if is_anomaly else 0.0
            results.append(AnomalyResult(
                is_anomaly=is_anomaly,
                anomaly_score=anomaly_score,
                algorithm_name=self.name,
                additional_info={
                    'z_score': z_score,
                    'distance_from_mean': abs(value - mean),
                    'mean': mean,
                    'std_dev': std_dev
                }
            ))
        return results

    def get_normal_range(self, data: np.ndarray) -> Optional[AnomalyRange]:
        if len(data) < self.get_minimum_data_points():
            return None
        mean, std_dev, lower_bound, upper_bound = self.calculate_sigma_stats(data)
        return AnomalyRange(
            lower_bound=lower_bound,
            upper_bound=upper_bound,
            algorithm_name=self.name,
            data_points_count=len(data),
            additional_info={
                'mean': mean,
                'std_dev': std_dev,
                'sigma_multiplier': self.sigma_multiplier
            }
        )

    def get_minimum_data_points(self) -> int:
        return 10
