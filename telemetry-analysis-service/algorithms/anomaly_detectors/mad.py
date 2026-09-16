"""
MAD 异常检测器
"""
from typing import List, Optional, Tuple

import numpy as np

from algorithms.anomaly_detectors.base import (
    BaseAnomalyDetector,
    AnomalyResult,
    AnomalyRange,
    AnomalyDetectionAlgorithmEnum,
)


class MADDetector(BaseAnomalyDetector):
    """
    MAD (Median Absolute Deviation) 异常检测器

    适用于：
    - 非正态分布数据
    - 对异常值鲁棒的场景

    原理：
    - 基于中位数绝对偏差，对异常值高度鲁棒
    """

    def __init__(self, threshold_multiplier: float = 3.5):
        super().__init__(AnomalyDetectionAlgorithmEnum.MAD)
        self.threshold_multiplier = threshold_multiplier

    def calculate_mad_stats(self, data: np.ndarray) -> Tuple[float, float]:
        median = np.median(data)
        mad = np.median(np.abs(data - median))
        return float(median), float(mad)

    def detect_anomalies(self, data: np.ndarray) -> List[AnomalyResult]:
        if len(data) < self.get_minimum_data_points():
            return []
        median, mad = self.calculate_mad_stats(data)
        if mad == 0:
            return [AnomalyResult(
                is_anomaly=False,
                anomaly_score=0.0,
                algorithm_name=self.name,
                additional_info={
                    'median': float(median),
                    'mad': float(mad),
                    'distance_from_median': float(abs(value - median)),
                    'note': 'MAD=0，数据过于集中，建议使用IQR算法'
                }
            ) for value in data]

        lower_bound = median - self.threshold_multiplier * mad
        upper_bound = median + self.threshold_multiplier * mad
        results = []
        for value in data:
            is_anomaly = value < lower_bound or value > upper_bound
            if is_anomaly:
                distance_from_bound = min(abs(value - lower_bound), abs(value - upper_bound))
                anomaly_score = min(1.0, distance_from_bound / (mad * self.threshold_multiplier))
            else:
                anomaly_score = 0.0
            results.append(AnomalyResult(
                is_anomaly=is_anomaly,
                anomaly_score=anomaly_score,
                algorithm_name=self.name,
                additional_info={
                    'median': median,
                    'mad': mad,
                    'distance_from_median': abs(value - median)
                }
            ))
        return results

    def get_normal_range(self, data: np.ndarray) -> Optional[AnomalyRange]:
        if len(data) < self.get_minimum_data_points():
            return None
        median, mad = self.calculate_mad_stats(data)
        if mad == 0:
            return AnomalyRange(
                lower_bound=float(median),
                upper_bound=float(median),
                algorithm_name=self.name,
                data_points_count=len(data),
                additional_info={
                    'median': float(median),
                    'mad': float(mad),
                    'threshold_multiplier': self.threshold_multiplier
                }
            )
        lower_bound = median - self.threshold_multiplier * mad
        upper_bound = median + self.threshold_multiplier * mad
        return AnomalyRange(
            lower_bound=lower_bound,
            upper_bound=upper_bound,
            algorithm_name=self.name,
            data_points_count=len(data),
            additional_info={
                'median': median,
                'mad': mad,
                'threshold_multiplier': self.threshold_multiplier
            }
        )

    def get_minimum_data_points(self) -> int:
        return 5
