"""
智能异常检测 API
"""
from typing import List, Dict
from collections import defaultdict
import numpy as np
from fastapi import APIRouter, Body
from schemas.b_param_data import BParamData
from schemas.anomaly_detection import SmartAnomalyDetectionResult
from algorithms.selector import SmartAlgorithmSelector

router = APIRouter(
    prefix="/anomaly",
    tags=["异常检测器"],
)

# 初始化智能算法选择器
smart_selector = SmartAlgorithmSelector()


@router.post(
    "/analyze",
    response_model=Dict[int, SmartAnomalyDetectionResult],
    summary="对遥测参数数据进行智能异常检测分析",
    description="接收一个包含多个参数的遥测数据列表，为每个参数推荐最适合的异常检测算法并计算正常值范围。",
)
def run_anomaly_analyzer(
        data_list: List[BParamData] = Body(..., description="待分析的遥测参数数据列表")
) -> Dict[int, SmartAnomalyDetectionResult]:
    """
    对遥测参数数据进行分组、排序和智能分析。

    - **data_list**: 包含BParamData对象的列表，可能混合了多个参数的数据。

    返回一个字典，其中：
    - key 是参数的ID (`param_id`)。
    - value 是一个`SmartAnomalyDetectionResult`对象，包含算法推荐和正常值范围。
    """
    # 1. 按 param_id 对数据进行分组
    grouped_data: Dict[int, List[BParamData]] = defaultdict(list)
    for data_point in data_list:
        if data_point.param_id is not None:
            grouped_data[data_point.param_id].append(data_point)

    analysis_results: Dict[int, SmartAnomalyDetectionResult] = {}

    # 2. 对每个参数的数据进行分析
    for param_id, param_data_list in grouped_data.items():
        # 2.1 按星上时间排序
        param_data_list.sort(key=lambda dp: dp.satellite_time or "1970-01-01")

        # 2.2 提取数值数据
        values = [dp.param_value for dp in param_data_list if dp.param_value is not None]

        if not values:
            continue

        values_array = np.array(values, dtype=float)

        # 2.3 执行智能分析
        distribution_analysis = smart_selector.analyze_distribution(values_array)
        recommendation = smart_selector._determine_recommendation(
            distribution_analysis.normality_test_p_value,
            distribution_analysis.skewness,
            len(values_array)
        )
        normal_range = smart_selector.get_normal_range(values_array, recommendation.algorithm)

        # 2.4 组装结果
        analysis_results[param_id] = SmartAnomalyDetectionResult(
            recommendation=recommendation,
            normal_range=normal_range
        )

    return analysis_results
