"""
分析结果数据模型
合并健康状态类、错误计数类和时间类参数的分析结果
"""
from typing import Optional
from pydantic import BaseModel
from algorithms.classifier import ParamTypeEnum


class HealthStatusAnalysis(BaseModel):
    """
    健康状态类参数分析结果

    当参数分类为 STATUS_HEALTH 时，解析 proc_desc，
    从枚举值中识别代表"正常/健康"的状态作为准确值（默认基准值），
    并基于描述特征推荐最适合的异常检测算法标识。
    """
    param_id: int
    para_code: Optional[str] = None
    para_name: Optional[str] = None
    param_type: ParamTypeEnum
    accurate_value: Optional[str] = None
    recommended_algorithm: str
    proc_desc: Optional[str] = None


class CounterErrorAnalysis(BaseModel):
    """
    错误计数类参数分析结果

    当参数分类为 COUNTER_ERROR 时，基于参数特征推荐最适合的异常检测算法，
    并给出基准值（错误计数类参数正常情况下值应为 0，非零即为异常信号）。
    """
    param_id: int
    para_code: Optional[str] = None
    para_name: Optional[str] = None
    param_type: ParamTypeEnum
    accurate_value: Optional[int] = 0
    recommended_algorithm: str
    proc_desc: Optional[str] = None


class TimeParamAnalysis(BaseModel):
    """
    时间类参数分析结果

    当参数分类为 TIME 时，基于参数特征推荐最适合的异常检测算法。
    时间类参数是连续时序数据，异常表现为突变、跳变或停滞。
    """
    param_id: int
    para_code: Optional[str] = None
    para_name: Optional[str] = None
    param_type: ParamTypeEnum
    accurate_value: Optional[str] = None
    recommended_algorithm: str
    proc_desc: Optional[str] = None
