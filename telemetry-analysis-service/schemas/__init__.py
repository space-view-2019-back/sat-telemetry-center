# schemas 包 - 数据传输对象层
# 定义API的数据契约（请求/响应体），负责数据验证、序列化和API文档生成

from .satellite_telemetry import (
    TelemetryTypeEnum,
    TimeTypeEnum,
    ParamDataQueryConditionDTO,
    ParamDataDetail,
    ParamDataItem,
    SatelliteTelemetryResponse
)
from .b_param_data import BParamData
from .analysis_results import HealthStatusAnalysis, CounterErrorAnalysis, TimeParamAnalysis

__all__ = [
    "TelemetryTypeEnum",
    "TimeTypeEnum",
    "ParamDataQueryConditionDTO",
    "ParamDataDetail",
    "ParamDataItem",
    "SatelliteTelemetryResponse",
    "BParamData",
    "HealthStatusAnalysis",
    "CounterErrorAnalysis",
    "TimeParamAnalysis",
]
