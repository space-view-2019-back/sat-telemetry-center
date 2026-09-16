"""
3-Sigma异常检测预测结果模型
"""

from dataclasses import dataclass


@dataclass
class ThreeSigmaPrediction:
    """3-Sigma异常检测预测结果"""
    is_anomaly: bool  # 是否异常
    anomaly_score: float  # 异常分数 (0-1)
    z_score: float  # Z分数 (标准化分数)
    distance_from_mean: float  # 距离均值的距离


@dataclass
class ThreeSigmaInterval:
    """3-Sigma正常值区间"""
    lower_bound: float  # 下界 (μ - 3σ)
    upper_bound: float  # 上界 (μ + 3σ)
    mean: float  # 均值
    std_dev: float  # 标准差
    sigma_multiplier: float  # Sigma倍数
    data_points_count: int  # 数据点数量 