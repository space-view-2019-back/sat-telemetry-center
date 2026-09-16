"""
IQR 异常检测器
"""
from typing import List, Optional, Tuple

import numpy as np

from algorithms.anomaly_detectors.base import (
    BaseAnomalyDetector,
    AnomalyResult,
    AnomalyRange,
    AnomalyDetectionAlgorithmEnum,
)


class IQRDetector(BaseAnomalyDetector):
    """
    IQR (Interquartile Range) 异常检测器

    适用于：
    - 任何分布的数据
    - 对异常值鲁棒的场景

    原理：
    - 基于四分位数，使用Q1-1.5*IQR和Q3+1.5*IQR作为异常值界限
    """

    def __init__(self, multiplier: float = 1.5):
        super().__init__(AnomalyDetectionAlgorithmEnum.IQR)
        self.multiplier = multiplier

    def calculate_iqr_stats(self, data: np.ndarray) -> Tuple[float, float, float, float, float]:
        q1 = np.percentile(data, 25)
        q3 = np.percentile(data, 75)
        iqr = q3 - q1
        lower_bound = q1 - self.multiplier * iqr
        upper_bound = q3 + self.multiplier * iqr
        return float(q1), float(q3), float(iqr), float(lower_bound), float(upper_bound)

    def detect_anomalies(self, data: np.ndarray) -> List[AnomalyResult]:
        if len(data) < self.get_minimum_data_points():
            return []
        q1, q3, iqr, lower_bound, upper_bound = self.calculate_iqr_stats(data)
        results = []
        for value in data:
            is_anomaly = value < lower_bound or value > upper_bound
            if is_anomaly:
                if value < lower_bound:
                    anomaly_score = min(1.0, (lower_bound - value) / (iqr if iqr > 0 else 1))
                else:
                    anomaly_score = min(1.0, (value - upper_bound) / (iqr if iqr > 0 else 1))
            else:
                anomaly_score = 0.0
            results.append(AnomalyResult(
                is_anomaly=is_anomaly,
                anomaly_score=anomaly_score,
                algorithm_name=self.name,
                additional_info={
                    'q1': q1, 'q3': q3, 'iqr': iqr,
                    'distance_from_q1': abs(value - q1),
                    'distance_from_q3': abs(value - q3)
                }
            ))
        return results

    def get_normal_range(self, data: np.ndarray) -> Optional[AnomalyRange]:
        if len(data) < self.get_minimum_data_points():
            return None
        q1, q3, iqr, lower_bound, upper_bound = self.calculate_iqr_stats(data)
        return AnomalyRange(
            lower_bound=lower_bound,
            upper_bound=upper_bound,
            algorithm_name=self.name,
            data_points_count=len(data),
            additional_info={
                'q1': q1, 'q3': q3, 'iqr': iqr,
                'multiplier': self.multiplier
            }
        )

    def get_minimum_data_points(self) -> int:
        return 5
