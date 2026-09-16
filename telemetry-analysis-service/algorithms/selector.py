"""
智能算法选择器
基于数据分布特征自动选择最适合的异常检测算法
"""

import logging
from dataclasses import dataclass
from typing import List, Tuple, Optional, Dict, Any, cast

import numpy as np
from scipy.stats import normaltest, skew, kurtosis

from algorithms.anomaly_detectors import (
    AnomalyDetectionToolkit,
    AnomalyResult,
    AnomalyRange,
    MADDetector,
    IQRDetector,
    AnomalyDetectionAlgorithmEnum
)


@dataclass
class AlgorithmRecommendation:
    """算法推荐结果的封装对象"""
    algorithm: AnomalyDetectionAlgorithmEnum
    is_normal: bool
    reason: str


@dataclass
class AnalysisDetails:
    """数据分布分析的详细信息"""
    data_points: int
    algorithm_selection_reason: str
    mean: Optional[float] = None
    std_dev: Optional[float] = None
    skewness_evaluation: Optional[str] = None
    kurtosis_evaluation: Optional[str] = None
    normality_test_sufficient: Optional[bool] = None


@dataclass
class DistributionAnalysis:
    """数据分布分析结果"""
    is_normal: bool
    normality_test_statistic: float
    normality_test_p_value: float
    skewness: float
    kurtosis: float
    recommended_algorithm: AnomalyDetectionAlgorithmEnum
    analysis_details: AnalysisDetails


class SmartAlgorithmSelector:
    """
    智能算法选择器

    根据数据的统计特性自动选择最适合的异常检测算法：
    - 正态分布且偏度小的数据：使用3σ算法
    - 偏度明显的数据：使用MAD算法
    - 分布未知或轻度偏斜：使用IQR算法

    选择逻辑：
    - 如果 p_normal > 0.05 AND abs(skewness) < 0.5 → 3σ算法
    - 如果 abs(skewness) >= 0.5 → MAD算法
    - 否则（分布未知或轻度偏斜）→ IQR算法
    """

    def __init__(self,
                 normality_alpha: float = 0.05,
                 skewness_threshold: float = 0.5,
                 min_data_points: int = 40):
        self.normality_alpha = normality_alpha
        self.skewness_threshold = skewness_threshold
        self.min_data_points = min_data_points

        self.anomaly_detection_toolkit = AnomalyDetectionToolkit()
        self.logger = logging.getLogger("SmartAlgorithmSelector")

    def analyze_distribution(self, data: np.ndarray) -> DistributionAnalysis:
        if len(data) < 3:
            return DistributionAnalysis(
                is_normal=False,
                normality_test_statistic=0.0,
                normality_test_p_value=0.0,
                skewness=0.0,
                kurtosis=0.0,
                recommended_algorithm=AnomalyDetectionAlgorithmEnum.IQR,
                analysis_details=AnalysisDetails(
                    data_points=len(data),
                    algorithm_selection_reason=f"数据量不足（{len(data)}个点），无法进行有效分析"
                )
            )

        mean = np.mean(data)
        std_dev = np.std(data, ddof=1)
        data_skewness = skew(data)
        data_kurtosis = kurtosis(data, fisher=True)

        normality_test_stat = 0.0
        normality_test_p = 0.0

        if len(data) >= self.min_data_points:
            try:
                normality_test_stat, normality_test_p = normaltest(data)
                self.logger.info(f"正态性检验结果: 统计量={normality_test_stat:.4f}, "
                                 f"p值={normality_test_p:.4f}")
            except Exception as e:
                self.logger.warning(f"正态性检验失败: {e}")
                normality_test_p = 0.0

        recommendation = self._determine_recommendation(
            normality_test_p, data_skewness, len(data)
        )

        analysis_details = AnalysisDetails(
            data_points=len(data),
            mean=float(mean),
            std_dev=float(std_dev),
            skewness_evaluation=self._evaluate_skewness(data_skewness),
            kurtosis_evaluation=self._evaluate_kurtosis(data_kurtosis),
            normality_test_sufficient=len(data) >= self.min_data_points,
            algorithm_selection_reason=recommendation.reason
        )

        return DistributionAnalysis(
            is_normal=recommendation.is_normal,
            normality_test_statistic=normality_test_stat,
            normality_test_p_value=normality_test_p,
            skewness=data_skewness,
            kurtosis=data_kurtosis,
            recommended_algorithm=recommendation.algorithm,
            analysis_details=analysis_details
        )

    def _determine_recommendation(self,
                                  normality_test_p: float,
                                  skewness: float,
                                  data_points: int) -> AlgorithmRecommendation:
        if data_points < self.min_data_points:
            return AlgorithmRecommendation(
                algorithm=AnomalyDetectionAlgorithmEnum.IQR,
                is_normal=False,
                reason=f"数据量不足（{data_points}个点），使用稳定的IQR算法"
            )

        if normality_test_p > self.normality_alpha and abs(skewness) < self.skewness_threshold:
            return AlgorithmRecommendation(
                algorithm=AnomalyDetectionAlgorithmEnum.THREE_SIGMA,
                is_normal=True,
                reason="数据近似正态分布：推荐使用3σ"
            )
        elif abs(skewness) >= self.skewness_threshold:
            return AlgorithmRecommendation(
                algorithm=AnomalyDetectionAlgorithmEnum.MAD,
                is_normal=False,
                reason="数据偏态明显：推荐使用MAD"
            )
        else:
            return AlgorithmRecommendation(
                algorithm=AnomalyDetectionAlgorithmEnum.IQR,
                is_normal=False,
                reason="分布未知或轻度偏斜：推荐使用IQR"
            )

    def select_and_detect(self, data: np.ndarray) -> Tuple[List[AnomalyResult], DistributionAnalysis]:
        distribution_analysis = self.analyze_distribution(data)
        algorithm_name = distribution_analysis.recommended_algorithm

        if algorithm_name == AnomalyDetectionAlgorithmEnum.MAD:
            detector = self.anomaly_detection_toolkit.get_detector(AnomalyDetectionAlgorithmEnum.MAD)
            if detector:
                mad_detector = cast(MADDetector, detector)
                _, mad = mad_detector.calculate_mad_stats(data)
                if mad == 0:
                    algorithm_name = AnomalyDetectionAlgorithmEnum.IQR
                    distribution_analysis.recommended_algorithm = AnomalyDetectionAlgorithmEnum.IQR
                    original_reason = distribution_analysis.analysis_details.algorithm_selection_reason
                    distribution_analysis.analysis_details.algorithm_selection_reason = (
                        f"原推荐MAD算法，但MAD=0表明数据过于集中，自动切换到IQR算法。原因：{original_reason}"
                    )
                    self.logger.info(f"检测到MAD=0，自动从MAD算法切换到IQR算法")

        if algorithm_name == AnomalyDetectionAlgorithmEnum.IQR:
            detector = self.anomaly_detection_toolkit.get_detector(AnomalyDetectionAlgorithmEnum.IQR)
            if detector:
                iqr_detector = cast(IQRDetector, detector)
                q1, q3, iqr, _, _ = iqr_detector.calculate_iqr_stats(data)
                if iqr == 0:
                    algorithm_name = AnomalyDetectionAlgorithmEnum.THREE_SIGMA
                    distribution_analysis.recommended_algorithm = AnomalyDetectionAlgorithmEnum.THREE_SIGMA
                    original_reason = distribution_analysis.analysis_details.algorithm_selection_reason
                    distribution_analysis.analysis_details.algorithm_selection_reason = (
                        f"原推荐IQR算法，但IQR=0表明数据过于集中，IQR算法过于敏感，自动切换到3-sigma算法。原因：{original_reason}"
                    )
                    self.logger.info(f"检测到IQR=0，自动从IQR算法切换到3-sigma算法")

        try:
            anomaly_results = self.anomaly_detection_toolkit.detect_anomalies(data, algorithm_name)
            self.logger.info(f"使用 {algorithm_name.value} 算法检测异常")
            return anomaly_results, distribution_analysis
        except Exception as e:
            self.logger.error(f"使用 {algorithm_name.value} 算法检测异常失败: {e}")
            return [], distribution_analysis

    def get_normal_range(self, data: np.ndarray, algorithm_name: Optional[AnomalyDetectionAlgorithmEnum] = None) -> Optional[AnomalyRange]:
        if algorithm_name is None:
            distribution_analysis = self.analyze_distribution(data)
            algorithm_name = distribution_analysis.recommended_algorithm
        return self.anomaly_detection_toolkit.get_normal_range(data, algorithm_name)

    def _evaluate_skewness(self, skewness: float) -> str:
        if abs(skewness) < 0.5:
            return "近似对称"
        elif abs(skewness) < 1.0:
            return "轻度偏斜"
        elif abs(skewness) < 2.0:
            return "中度偏斜"
        else:
            return "严重偏斜"

    def _evaluate_kurtosis(self, kurtosis: float) -> str:
        if kurtosis < -1:
            return "扁平分布"
        elif kurtosis < 1:
            return "正常峰度"
        elif kurtosis < 3:
            return "轻度尖峰"
        else:
            return "严重尖峰"

    def get_algorithm_statistics(self) -> Dict[str, Any]:
        return {
            'available_algorithms': self.anomaly_detection_toolkit.list_algorithms(),
            'normality_alpha': self.normality_alpha,
            'skewness_threshold': self.skewness_threshold,
            'min_data_points': self.min_data_points,
            'algorithm_config': {
                'normal_distribution': {
                    'primary': AnomalyDetectionAlgorithmEnum.THREE_SIGMA.value,
                    'fallback': AnomalyDetectionAlgorithmEnum.IQR.value,
                },
                'skewed_distribution': {
                    'primary': AnomalyDetectionAlgorithmEnum.MAD.value,
                    'fallback': AnomalyDetectionAlgorithmEnum.IQR.value,
                },
                'unknown_distribution': {
                    'primary': AnomalyDetectionAlgorithmEnum.IQR.value,
                    'fallback': AnomalyDetectionAlgorithmEnum.MAD.value,
                },
                'insufficient_data': {
                    'primary': AnomalyDetectionAlgorithmEnum.IQR.value,
                    'fallback': AnomalyDetectionAlgorithmEnum.MAD.value,
                }
            },
            'selection_logic': {
                '3-sigma': f"p_normal > {self.normality_alpha} AND |skewness| < {self.skewness_threshold}",
                'mad': f"|skewness| >= {self.skewness_threshold}",
                'iqr': "分布未知或轻度偏斜（其他情况）"
            }
        }
