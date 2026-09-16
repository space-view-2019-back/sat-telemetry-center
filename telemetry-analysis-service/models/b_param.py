"""
遥测参数模型
定义参数的数据结构（纯 Pydantic 模型，不依赖数据库）
"""

from typing import Optional
from datetime import datetime
from pydantic import BaseModel, Field
from enum import Enum


class ProcIdEnum(int, Enum):
    """
    处理方法枚举
    - value: 数据库中存储的ID
    - display_name: 用于显示和业务逻辑的中文名称
    """
    display_name: str

    def __new__(cls, value: int, display_name: str):
        obj = int.__new__(cls, value)
        obj._value_ = value
        obj.display_name = display_name
        return obj

    COMPLEMENT = (67, "补码")
    DOUBLE_PRECISION = (68, "双精度")
    CURVE = (69, "曲线")
    FLOAT = (70, "浮点")
    DESCRIPTION = (77, "描述")
    DIRECT_READ = (82, "直读")
    TEMPERATURE = (84, "温度")
    EXTERNAL_PROCESS = (87, "外挂处理")
    COMPLEMENT_CURVE = (88, "补码曲线")


class BParam(BaseModel):
    """
    遥测参数模型
    """
    id: Optional[int] = Field(default=None)
    para_code: Optional[str] = Field(default=None, description="参数代号")
    para_name: Optional[str] = Field(default=None, description="参数名称")
    para_len: Optional[int] = Field(default=None, description="字节长度")
    para_offset: Optional[int] = Field(default=None, description="字节偏移量")
    para_mask: Optional[str] = Field(default=None, description="参数掩码")
    proc_id: Optional[int] = Field(default=None, description="处理过程ID")
    proc_desc: Optional[str] = Field(default=None, description="处理过程描述")
    update_time: Optional[datetime] = Field(default=None, description="更新时间")
    para_unit: Optional[str] = Field(default=None, description="工程单位")
    satellite_id: Optional[int] = Field(default=None, description="卫星ID")
    pkg_id: Optional[int] = Field(default=None, description="所属包ID")
    sys_code: Optional[str] = Field(default=None, description="系统代号")


class BParamResponse(BaseModel):
    """参数查询响应模型"""

    id: int
    para_code: Optional[str] = None
    para_name: Optional[str] = None
    para_len: Optional[int] = None
    para_offset: Optional[int] = None
    para_mask: Optional[str] = None
    proc_id: Optional[int] = None
    proc_desc: Optional[str] = None
    update_time: Optional[int] = None
    para_unit: Optional[str] = None
    satellite_id: Optional[int] = None
    pkg_id: Optional[int] = None
    sys_code: Optional[str] = None


class BParamQuery(BaseModel):
    """参数查询条件模型"""

    para_code: Optional[str] = None
    para_name: Optional[str] = None
    satellite_id: Optional[int] = None
    pkg_id: Optional[int] = None
    sys_code: Optional[str] = None
    limit: int = Field(default=100, le=1000, description="查询限制数量")
    offset: int = Field(default=0, ge=0, description="查询偏移量")
