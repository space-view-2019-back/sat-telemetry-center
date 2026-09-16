"""
卫星遥测参数数据模型
用于存储从API或数据库查询、解析后的遥测参数数据
包含基于Prophet的异常检测功能
"""

from typing import Optional
from datetime import datetime
from dataclasses import dataclass


@dataclass
class ProphetPrediction:
    """
    Prophet预测结果模型
    包含预测值、置信区间和异常标记
    """
    
    # Prophet预测的趋势值
    yhat: Optional[float] = None
    
    # 预测值的下界（置信区间下限）
    yhat_lower: Optional[float] = None
    
    # 预测值的上界（置信区间上限） 
    yhat_upper: Optional[float] = None
    
    # 是否为异常值（True表示异常，False表示正常）
    is_anomaly: Optional[bool] = None
    
    # 异常程度（实际值与正常区间的偏离程度）
    anomaly_score: Optional[float] = None
    
    # 预测时使用的置信度（对应interval_width参数）
    confidence_level: Optional[float] = None
    
    # 预测计算的时间戳
    prediction_time: Optional[datetime] = None


@dataclass
class SuperInterval:
    """
    超级区间模型
    表示某个参数在特定时间段内的整体正常值范围
    """
    
    # 超级区间的下界（所有yhat_lower中的最小值）
    super_lower_bound: Optional[float] = None
    
    # 超级区间的上界（所有yhat_upper中的最大值）
    super_upper_bound: Optional[float] = None
    
    # 计算区间的开始时间
    interval_start_time: Optional[datetime] = None
    
    # 计算区间的结束时间
    interval_end_time: Optional[datetime] = None
    
    # 参与计算的数据点数量
    data_points_count: Optional[int] = None
    
    # 超级区间的计算时间
    calculation_time: Optional[datetime] = None
    
    # 置信度级别
    confidence_level: Optional[float] = None 