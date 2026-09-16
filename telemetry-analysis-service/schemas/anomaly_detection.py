"""
智能异常检测相关的数据模型
"""
from typing import Optional
from pydantic import BaseModel
from algorithms.anomaly_detectors import AnomalyRange
from algorithms.selector import AlgorithmRecommendation


class SmartAnomalyDetectionResult(BaseModel):
    """
    智能异常检测结果模型，用于API响应
    """
    recommendation: AlgorithmRecommendation
    normal_range: Optional[AnomalyRange] = None
