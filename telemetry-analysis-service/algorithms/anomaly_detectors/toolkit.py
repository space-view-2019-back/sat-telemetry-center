"""
异常检测工具包
提供统一的接口来使用不同的异常检测算法
"""
import logging
from typing import List, Optional

import numpy as np

from algorithms.anomaly_detectors.base import (
    BaseAnomalyDetector,
    AnomalyResult,
    AnomalyRange,
    AnomalyDetectionAlgorithmEnum,
)
from algorithms.anomaly_detectors.three_sigma import ThreeSigmaDetector
from algorithms.anomaly_detectors.iqr import IQRDetector
from algorithms.anomaly_detectors.mad import MADDetector


class AnomalyDetectionToolkit:
    """异常检测工具包"""

    def __init__(self):
        self.detectors = {
            AnomalyDetectionAlgorithmEnum.THREE_SIGMA: ThreeSigmaDetector(),
            AnomalyDetectionAlgorithmEnum.IQR: IQRDetector(),
            AnomalyDetectionAlgorithmEnum.MAD: MADDetector()
        }
        self.logger = logging.getLogger("AnomalyDetectionToolkit")

    def get_detector(self, algorithm_name: AnomalyDetectionAlgorithmEnum) -> Optional[BaseAnomalyDetector]:
        return self.detectors.get(algorithm_name)

    def detect_anomalies(self, data: np.ndarray, algorithm_name: AnomalyDetectionAlgorithmEnum) -> List[AnomalyResult]:
        detector = self.get_detector(algorithm_name)
        if not detector:
            raise ValueError(f"Unknown algorithm: {algorithm_name.value}")
        return detector.detect_anomalies(data)

    def get_normal_range(self, data: np.ndarray, algorithm_name: AnomalyDetectionAlgorithmEnum) -> Optional[AnomalyRange]:
        detector = self.get_detector(algorithm_name)
        if not detector:
            raise ValueError(f"Unknown algorithm: {algorithm_name.value}")
        return detector.get_normal_range(data)

    def list_algorithms(self) -> List[AnomalyDetectionAlgorithmEnum]:
        return list(self.detectors.keys())
