"""
智能异常检测测试
演示异常检测功能（不依赖数据库和外部API）
"""

import sys
import os
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

import logging

import numpy as np

from algorithms.anomaly_detectors import AnomalyDetectionAlgorithmEnum
from algorithms.selector import SmartAlgorithmSelector, DistributionAnalysis, AnalysisDetails


def create_sample_data(data_type: str = "normal", n_points: int = 100) -> np.ndarray:
    """创建不同类型的示例数据"""
    if data_type == "normal":
        return np.random.normal(0, 1, n_points)
    elif data_type == "skewed":
        return np.random.exponential(1, n_points)
    elif data_type == "outlier":
        data = np.random.normal(0, 1, n_points)
        data[:5] = [10, -10, 8, -8, 12]
        return data
    else:
        return np.random.normal(0, 1, n_points)


def main():
    """主测试函数"""
    print("=== 智能异常检测测试 ===\n")

    logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(name)s - %(levelname)s - %(message)s')

    selector = SmartAlgorithmSelector()

    test_cases = [
        ("正态分布数据", create_sample_data("normal", 200)),
        ("偏斜分布数据", create_sample_data("skewed", 200)),
        ("含异常值数据", create_sample_data("outlier", 200)),
        ("少量数据", create_sample_data("normal", 20)),
    ]

    for name, values in test_cases:
        print(f"\n--- 测试: {name} (n={len(values)}) ---")

        try:
            dist_analysis = selector.analyze_distribution(values)
            recommendation = selector._determine_recommendation(
                dist_analysis.normality_test_p_value,
                dist_analysis.skewness,
                len(values)
            )
            normal_range = selector.get_normal_range(values, recommendation.algorithm)

            print(f"  偏度: {dist_analysis.skewness:.4f}")
            print(f"  峰度: {dist_analysis.kurtosis:.4f}")
            print(f"  正态性 p-value: {dist_analysis.normality_test_p_value:.4f}")
            print(f"  是否正态: {dist_analysis.is_normal}")
            print(f"  推荐算法: {recommendation.algorithm.value}")
            if normal_range:
                print(f"  正常区间: [{normal_range.lower_bound:.4f}, {normal_range.upper_bound:.4f}]")
            print(f"  选择理由: {recommendation.reason}")

        except Exception as e:
            print(f"  错误: {e}")

    print("\n[OK] 智能异常检测测试完成!")


if __name__ == "__main__":
    main()
