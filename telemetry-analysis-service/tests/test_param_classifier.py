"""
参数分类器测试
演示参数分类功能（不依赖数据库和外部API）
"""

import sys
import os
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

import logging
from typing import List

from models.b_param import BParam
from algorithms.classifier import classify_and_print_params, export_classification_to_html


def create_sample_params() -> List[BParam]:
    """创建示例参数数据用于测试"""
    return [
        BParam(id=1, para_code="N001", para_name="温度传感器1", proc_id=82, proc_desc=""),
        BParam(id=2, para_code="N002", para_name="电压值", proc_id=82, proc_desc=""),
        BParam(id=3, para_code="S001", para_name="设备状态", proc_id=77, proc_desc="正常|故障|待机"),
        BParam(id=4, para_code="S002", para_name="系统健康状态", proc_id=77, proc_desc="健康|不健康"),
        BParam(id=5, para_code="T001", para_name="星上时间秒值", proc_id=82, proc_desc=""),
        BParam(id=6, para_code="C001", para_name="错误计数", proc_id=82, proc_desc=""),
        BParam(id=7, para_code="M001", para_name="内存使用率", proc_id=82, proc_desc=""),
        BParam(id=8, para_code="R001", para_name="预留参数1", proc_id=82, proc_desc=""),
        BParam(id=9, para_code="V001", para_name="软件版本号", proc_id=82, proc_desc=""),
        BParam(id=10, para_code="C002", para_name="通信异常次数", proc_id=82, proc_desc=""),
        BParam(id=11, para_code="S003", para_name="电源状态", proc_id=77, proc_desc="开启|关闭"),
        BParam(id=12, para_code="N003", para_name="电流值", proc_id=70, proc_desc=""),
        BParam(id=13, para_code="T002", para_name="任务计时", proc_id=82, proc_desc=""),
    ]


def main():
    """测试参数分类功能"""
    print("=== 参数分类器测试 ===\n")

    logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(name)s - %(levelname)s - %(message)s')

    # 创建示例参数
    params = create_sample_params()
    print(f"创建了 {len(params)} 个示例参数\n")

    # 执行参数分类并显示结果
    classification_results = classify_and_print_params(params)

    # 导出为HTML
    export_classification_to_html(params, classification_results)
    print("\n[OK] 参数分类测试完成!")


if __name__ == "__main__":
    main()
