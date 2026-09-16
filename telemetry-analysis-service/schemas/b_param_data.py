"""
卫星遥测参数数据模型
用于存储遥测参数数据
"""

from typing import Optional
from datetime import datetime
from pydantic import BaseModel
from models.b_param import BParam
from schemas.three_sigma_prediction import ThreeSigmaPrediction
from schemas.prophet_prediction import ProphetPrediction


class BParamData(BaseModel):
    """
    存储遥测参数解析或查询出来的值
    对应于Java中的 BParamData DTO
    """

    # 源码值
    raw_value: Optional[str] = None

    # 工程值
    param_value: Optional[float] = None

    # 工程值（描述类型-带详情 非描述类型-带符号）
    param_value_detail: Optional[str] = None

    # 实时/延时标志 true-延时 false-实时
    delay_flag: Optional[bool] = None

    # 异常标识 1-超出门限错误 2-状态类错误 3-随时间变化错误 4-关联判读错误
    error_flag: Optional[int] = None

    # 星上时间 (格式: yyyy-MM-dd HH:mm:ss.SSS)
    satellite_time: Optional[datetime] = None

    # 校准后星上时间
    corrected_satellite_time: Optional[datetime] = None

    # 入库时间
    insert_time: Optional[datetime] = None

    # b_param表id
    param_id: Optional[int] = None

    # b_satellite表id
    satellite_id: Optional[int] = None

    # 测控/数传任务id
    task_id: Optional[int] = None

    # 包ID，用于自定义参数划分到具体包下面
    package_id: Optional[int] = None

    # 数据对应的遥测参数（关联的BParam对象）
    param: Optional[BParam] = None

    # 参数名
    para_name: Optional[str] = None

    # 参数代号
    para_code: Optional[str] = None

    # MAD预测结果
    mad_prediction: Optional[object] = None

    # IQR预测结果
    iqr_prediction: Optional[object] = None

    # 布林带预测结果
    bollinger_prediction: Optional[object] = None

    # 3-Sigma预测结果
    three_sigma_prediction: Optional[ThreeSigmaPrediction] = None

    # Prophet预测结果
    prophet_prediction: Optional[ProphetPrediction] = None
