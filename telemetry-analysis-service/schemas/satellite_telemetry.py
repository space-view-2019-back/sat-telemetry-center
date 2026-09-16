"""
卫星遥测数据传输对象
定义遥测参数查询条件和响应结果的数据结构
"""
from enum import IntEnum
from typing import Optional, List, Dict, Any
from dataclasses import dataclass


class TelemetryTypeEnum(IntEnum):
    """遥测类型枚举"""
    REALTIME = 1
    DELAYED = 2
    CAN_REALTIME = 3
    CAN_DELAYED = 4
    MIXED = 5
    CAN_MIXED = 6
    DATA_TRANSMISSION = 7


class TimeTypeEnum(IntEnum):
    """时间类型枚举"""
    SATELLITE_TIME = 1  # 星上时间
    INSERT_TIME = 2  # 插入时间


@dataclass
class ParamDataQueryConditionDTO:
    """遥测参数查询条件类"""

    # 卫星ID
    satellite_id: Optional[int] = None

    # 参数ID数组
    param_ids: Optional[List[str]] = None

    # 参数类型数组 - 使用枚举
    param_types: Optional[List[TelemetryTypeEnum]] = None

    # 查询时间类型 - 使用枚举
    time_type: Optional[TimeTypeEnum] = None

    # 查询时间范围（字符串格式：yyyy-MM-dd HH:mm:ss）
    search_time_range: Optional[List[str]] = None

    # 是否关联指令查询（queryForTable接口用）
    show_instruction_info: bool = False

    # 是否显示精确的星上时间（星时根据毫秒值聚合）
    accurate_satellite_time: bool = False

    # 是否显示星时错误数据
    show_error_satellite_time_data: bool = False

    def to_java_dict(self) -> Dict[str, Any]:
        """转换为Java API所需的格式"""
        return {
            "satelliteId": self.satellite_id,
            "paramIds": self.param_ids,
            "paramTypes": [param_type.value for param_type in self.param_types] if self.param_types else None,
            "timeType": self.time_type.value if self.time_type else None,
            "searchTimeRange": self.search_time_range,
            "showInstructionInfo": self.show_instruction_info,
            "accurateSatelliteTime": self.accurate_satellite_time,
            "showErrorSatelliteTimeData": self.show_error_satellite_time_data
        }


@dataclass
class ParamDataDetail:
    """参数数据详情"""
    raw_value: str = ""  # 源码值
    param_value_detail: str = ""  # 解析工程值
    insert_time: str = ""  # 插入时间


@dataclass
class ParamDataItem:
    """单条参数数据项"""
    param_id: str = ""  # 参数ID
    param_data: Optional[ParamDataDetail] = None  # 参数数据详情
    satellite_time: str = ""  # 星上时间
    
    def __post_init__(self):
        """初始化后处理"""
        if self.param_data is None:
            self.param_data = ParamDataDetail()


@dataclass
class SatelliteTelemetryResponse:
    """卫星遥测数据查询响应结果"""

    # 响应状态
    status: bool = False

    # 解析后的参数数据列表
    param_data_list: Optional[List[ParamDataItem]] = None

    # 原始响应数据（用于调试）
    raw_data: Optional[Dict[str, Any]] = None

    # 响应状态信息
    success: bool = True
    message: Optional[str] = None
    
    def __post_init__(self):
        """初始化后处理"""
        if self.param_data_list is None:
            self.param_data_list = []

    @classmethod
    def from_api_response(cls, api_response: Dict[str, Any]) -> "SatelliteTelemetryResponse":
        """
        从API响应解析为标准格式
        
        API响应格式:
        {
            "status": true,
            "info": [
                {
                    "1632985253265821805": {
                        "rawValue": "30",
                        "paramValueDetail": "0.1575",
                        "insertTime": "2025-07-08 18:57:59.813"
                    },
                    "satelliteTime": "2025-07-08 18:57:56"
                }
            ]
        }
        """
        param_data_list = []

        if api_response.get("status") and "info" in api_response:
            for item in api_response["info"]:
                satellite_time = item.get("satelliteTime", "")

                # 遍历除了 satelliteTime 之外的所有键（参数ID）
                for key, value in item.items():
                    if key != "satelliteTime" and isinstance(value, dict):
                        param_id = key
                        param_detail = ParamDataDetail(
                            raw_value=value.get("rawValue", ""),
                            param_value_detail=value.get("paramValueDetail", ""),
                            insert_time=value.get("insertTime", "")
                        )

                        param_data_item = ParamDataItem(
                            param_id=param_id,
                            param_data=param_detail,
                            satellite_time=satellite_time
                        )
                        param_data_list.append(param_data_item)

        return cls(
            status=api_response.get("status", False),
            param_data_list=param_data_list,
            raw_data=api_response,
            success=api_response.get("status", False),
            message="查询成功" if api_response.get("status", False) else "查询失败"
        )
