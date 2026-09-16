"""
参数分类 API
提供对遥测参数进行智能分类的接口
"""
from typing import List, Dict

from fastapi import APIRouter, Body

from models.b_param import BParam
from algorithms.classifier import ParamClassifier, ParamTypeEnum

# 创建一个专门用于参数分类的路由器
router = APIRouter(
    prefix="/params",
    tags=["参数分类"],
)


@router.post(
    "/classify",
    response_model=Dict[int, ParamTypeEnum],
    summary="对参数列表进行智能分类",
    description="接收一个参数对象列表，返回每个参数ID及其对应的分类类型枚举。",
)
def classify_parameters(
        params: List[BParam] = Body(..., description="待分类的参数列表")
) -> Dict[int, ParamTypeEnum]:
    """
    接收一个参数对象列表，并使用 ParamClassifier 对其进行分类。

    - **params**: 包含 BParam 对象的列表。

    返回一个字典，其中键是参数的 ID，值是 ParamTypeEnum 枚举成员。
    """
    # 调用核心业务逻辑进行参数分类
    classification_results = ParamClassifier.classify_params(params)
    return classification_results
