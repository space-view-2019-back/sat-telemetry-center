"""
基于Prophet的卫星遥测参数异常检测处理器
用于对特定参数的时序数据进行异常检测和正常区间计算
"""

import logging
from datetime import datetime
from typing import List, Optional

import numpy as np
import pandas as pd
from prophet import Prophet

from models.b_param import BParam
from schemas.b_param_data import BParamData
from schemas.prophet_prediction import ProphetPrediction, SuperInterval


class ParamProphetProcessor:
    """
    单个参数的Prophet异常检测处理器
    
    这个类专门处理一个特定的遥测参数，使用Prophet模型来：
    1. 学习参数的历史行为模式
    2. 预测每个时间点的正常值区间
    3. 识别异常值
    4. 计算覆盖所有时间点的"超级区间"
    """

    def __init__(self, param: BParam, confidence_level: float = 0.95):
        """
        初始化Prophet处理器
        
        Args:
            param: BParam对象，定义了要处理的参数信息
            confidence_level: 置信度级别，默认0.95表示95%的置信度
                            这个值越大，正常区间越宽，越不容易判定为异常
                            这个值越小，正常区间越窄，越容易判定为异常
        """
        self.param = param
        self.confidence_level = confidence_level

        # 存储所有的参数数据点，这是我们的"数据仓库"
        self.data_points: List[BParamData] = []

        # Prophet模型实例，用于时序预测
        self.prophet_model: Optional[Prophet] = None

        # 模型是否已经训练过的标志
        self.is_model_trained = False

        # 存储最新计算的超级区间
        self.current_super_interval: Optional[SuperInterval] = None

        # 设置日志记录器，用于调试和监控
        self.logger = logging.getLogger(f"ProphetProcessor_{param.para_code}")

        # Prophet模型配置参数
        self.prophet_config = {
            'interval_width': confidence_level,
            'uncertainty_samples': 1000,  # 增加采样数量提高预测准确性
            'mcmc_samples': 0,  # MCMC采样数量，用于更好的不确定性估计
            'changepoint_prior_scale': 0.001,  # 降低变点敏感度，使模型更稳定
            'seasonality_prior_scale': 0.01,   # 降低季节性敏感度
            'holidays_prior_scale': 0.01,      # 降低节假日影响
            'daily_seasonality': False,        # 关闭日季节性
            'weekly_seasonality': False,       # 关闭周季节性
            'yearly_seasonality': False,       # 关闭年季节性
        }

    def add_data_point(self, data_point: BParamData) -> None:
        """
        向处理器添加新的数据点
        
        这个函数不仅仅是简单地添加数据，它还会：
        1. 验证数据的有效性
        2. 触发模型重训练（如果有足够的数据）
        3. 为新数据点计算Prophet预测结果
        
        Args:
            data_point: 要添加的BParamData实例
        """
        # 数据验证：确保关键字段不为空
        if not self._validate_data_point(data_point):
            self.logger.warning(f"Invalid data point for parameter {self.param.para_code}")
            return

        # 将数据点添加到我们的数据仓库
        self.data_points.append(data_point)

        # 如果数据量足够，重新训练模型
        if len(self.data_points) >= self._get_minimum_data_points():
            self._retrain_model()

            # 为所有数据点重新计算Prophet预测（包括新添加的）
            self._update_all_predictions()

            # 重新计算超级区间
            self._calculate_super_interval()

        self.logger.info(f"Added data point for parameter {self.param.para_code}, "
                         f"total points: {len(self.data_points)}")

    def batch_add_data_points(self, data_points: List[BParamData]) -> None:
        """
        批量添加数据点（效率更高的方式）
        
        当需要一次性添加大量历史数据时，使用这个方法比逐个调用add_data_point更高效
        
        Args:
            data_points: 要批量添加的BParamData列表
        """
        valid_points = [dp for dp in data_points if self._validate_data_point(dp)]

        if not valid_points:
            self.logger.warning(f"No valid data points to add for parameter {self.param.para_code}")
            return

        # 批量添加到数据仓库
        self.data_points.extend(valid_points)

        # 一次性训练模型和计算预测
        if len(self.data_points) >= self._get_minimum_data_points():
            self._retrain_model()
            self._update_all_predictions()
            self._calculate_super_interval()

        self.logger.info(f"Batch added {len(valid_points)} data points for parameter "
                         f"{self.param.para_code}, total points: {len(self.data_points)}")

    def get_super_interval(self) -> Optional[SuperInterval]:
        """
        获取当前的超级区间
        
        超级区间是一个特殊的概念：它代表在整个观测时间段内，
        模型认为"正常"的数值所能达到的最低点和最高点。
        这相当于为整个参数定义了一个"绝对安全区域"。
        
        Returns:
            当前计算的SuperInterval对象，如果还没有足够数据则返回None
        """
        return self.current_super_interval

    def get_data_points_in_range(self, start_time: datetime, end_time: datetime) -> List[BParamData]:
        """
        获取指定时间范围内的数据点
        
        这个功能很有用，比如你想分析某个特定时段的异常情况
        
        Args:
            start_time: 开始时间
            end_time: 结束时间
            
        Returns:
            在指定时间范围内的BParamData列表
        """
        return [dp for dp in self.data_points
                if dp.satellite_time and start_time <= dp.satellite_time <= end_time]

    def get_anomaly_statistics(self) -> dict:
        """
        获取异常检测的统计信息
        
        这个方法提供了一个数据洞察的窗口，帮助理解参数的整体健康状况
        
        Returns:
            包含各种统计信息的字典
        """
        total_points = len(self.data_points)
        if total_points == 0:
            return {"error": "No data points available"}

        # 统计有Prophet预测结果的数据点
        predicted_points = [dp for dp in self.data_points if dp.prophet_prediction]

        if not predicted_points:
            return {"error": "No predictions available"}

        # 统计异常数据点
        anomaly_points = [dp for dp in predicted_points
                          if dp.prophet_prediction and dp.prophet_prediction.is_anomaly]

        # 计算异常分数的分布
        anomaly_scores = [dp.prophet_prediction.anomaly_score
                          for dp in predicted_points
                          if dp.prophet_prediction and dp.prophet_prediction.anomaly_score is not None]

        return {
            "parameter_code": self.param.para_code,
            "parameter_name": self.param.para_name,
            "total_data_points": total_points,
            "predicted_points": len(predicted_points),
            "anomaly_points": len(anomaly_points),
            "anomaly_rate": len(anomaly_points) / len(predicted_points) if predicted_points else 0,
            "confidence_level": self.confidence_level,
            "avg_anomaly_score": np.mean(anomaly_scores) if anomaly_scores else 0,
            "max_anomaly_score": np.max(anomaly_scores) if anomaly_scores else 0,
            "super_interval": {
                "lower_bound": self.current_super_interval.super_lower_bound if self.current_super_interval else None,
                "upper_bound": self.current_super_interval.super_upper_bound if self.current_super_interval else None
            }
        }

    def _validate_data_point(self, data_point: BParamData) -> bool:
        """
        验证数据点的有效性
        
        一个有效的数据点需要满足：
        1. 有实际的参数值
        2. 有时间戳
        3. 参数值是有效的数字
        """
        if data_point.param_value is None:
            return False

        if data_point.satellite_time is None:
            return False

        # 检查数值是否合理（不是NaN或无穷大）
        if not np.isfinite(data_point.param_value):
            return False

        return True

    def _get_minimum_data_points(self) -> int:
        """
        获取训练Prophet模型所需的最少数据点数量
        
        Prophet需要足够的历史数据来学习模式，通常建议至少有30个数据点
        """
        return 30

    def _prepare_prophet_dataframe(self) -> pd.DataFrame:
        """
        将BParamData列表转换为Prophet所需的DataFrame格式
        
        Prophet要求数据有特定的格式：
        - 'ds' 列：时间戳
        - 'y' 列：要预测的值
        """
        # 筛选出有效的数据点
        valid_points = [dp for dp in self.data_points if self._validate_data_point(dp)]

        if not valid_points:
            raise ValueError("No valid data points available for Prophet training")

        # 创建DataFrame
        df = pd.DataFrame({
            'ds': [dp.satellite_time for dp in valid_points],
            'y': [dp.param_value for dp in valid_points]
        })

        # 按时间排序，这对时序模型很重要
        df = df.sort_values('ds').reset_index(drop=True)

        # 去除重复时间戳（保留最后一个值）
        df = df.drop_duplicates(subset=['ds'], keep='last')

        return df

    def _retrain_model(self) -> None:
        """
        重新训练Prophet模型
        
        这个过程包括：
        1. 准备训练数据
        2. 配置Prophet模型
        3. 训练模型
        4. 标记模型已训练
        """
        try:
            # 准备训练数据
            df = self._prepare_prophet_dataframe()

            # 创建并配置Prophet模型
            self.prophet_model = Prophet(
                interval_width=self.prophet_config['interval_width'],
                uncertainty_samples=self.prophet_config['uncertainty_samples'],
                mcmc_samples=self.prophet_config['mcmc_samples'],
                changepoint_prior_scale=self.prophet_config['changepoint_prior_scale'],
                seasonality_prior_scale=self.prophet_config['seasonality_prior_scale'],
                holidays_prior_scale=self.prophet_config['holidays_prior_scale'],
                daily_seasonality=self.prophet_config['daily_seasonality'],
                weekly_seasonality=self.prophet_config['weekly_seasonality'],
                yearly_seasonality=self.prophet_config['yearly_seasonality']
            )

            # 训练模型
            self.prophet_model.fit(df)
            self.is_model_trained = True

            self.logger.info(f"Prophet model retrained for parameter {self.param.para_code} "
                             f"with {len(df)} data points")

        except Exception as e:
            self.logger.error(f"Failed to retrain Prophet model for parameter "
                              f"{self.param.para_code}: {str(e)}")
            self.is_model_trained = False

    def _update_all_predictions(self) -> None:
        """
        为所有数据点更新Prophet预测结果
        
        这个方法会：
        1. 使用训练好的模型对所有时间点进行预测
        2. 计算每个数据点是否异常
        3. 更新每个BParamData的prophet_prediction字段
        """
        if not self.is_model_trained or not self.prophet_model:
            self.logger.warning(f"Model not trained for parameter {self.param.para_code}")
            return

        try:
            # 准备预测用的时间序列
            valid_points = [dp for dp in self.data_points if self._validate_data_point(dp)]

            if not valid_points:
                return

            # 创建预测DataFrame
            predict_df = pd.DataFrame({
                'ds': [dp.satellite_time for dp in valid_points]
            })

            # 执行预测
            forecast = self.prophet_model.predict(predict_df)

            # 为每个数据点更新预测结果
            for i, data_point in enumerate(valid_points):
                forecast_row = forecast.iloc[i]

                # 创建Prophet预测对象
                prediction = ProphetPrediction(
                    yhat=float(forecast_row['yhat']),
                    yhat_lower=float(forecast_row['yhat_lower']),
                    yhat_upper=float(forecast_row['yhat_upper']),
                    confidence_level=self.confidence_level,
                    prediction_time=datetime.now()
                )

                # 判断是否异常
                actual_value = data_point.param_value
                # 确保所有值都不为None才进行比较
                if (actual_value is not None and 
                    prediction.yhat_lower is not None and 
                    prediction.yhat_upper is not None):
                    is_anomaly = (actual_value < prediction.yhat_lower or
                                  actual_value > prediction.yhat_upper)
                else:
                    is_anomaly = False

                prediction.is_anomaly = is_anomaly

                # 计算异常程度分数
                if is_anomaly and actual_value is not None:
                    if (prediction.yhat_lower is not None and 
                        actual_value < prediction.yhat_lower):
                        # 低于下界的异常
                        prediction.anomaly_score = (prediction.yhat_lower - actual_value) / abs(prediction.yhat_lower)
                    elif (prediction.yhat_upper is not None and 
                          actual_value > prediction.yhat_upper):
                        # 高于上界的异常
                        prediction.anomaly_score = (actual_value - prediction.yhat_upper) / abs(prediction.yhat_upper)
                    else:
                        prediction.anomaly_score = 0.0
                else:
                    prediction.anomaly_score = 0.0

                # 更新数据点的预测结果
                data_point.prophet_prediction = prediction

            self.logger.info(f"Updated predictions for {len(valid_points)} data points "
                             f"of parameter {self.param.para_code}")

        except Exception as e:
            self.logger.error(f"Failed to update predictions for parameter "
                              f"{self.param.para_code}: {str(e)}")

    def _calculate_super_interval(self) -> None:
        """
        计算超级区间
        
        超级区间的计算逻辑：
        1. 收集所有数据点的yhat_lower和yhat_upper值
        2. 找到所有yhat_lower中的最小值（最宽松的下界）
        3. 找到所有yhat_upper中的最大值（最宽松的上界）
        4. 这个区间代表了在整个时间段内模型认为"绝对正常"的范围
        """
        # 筛选出有Prophet预测结果的数据点
        predicted_points = [dp for dp in self.data_points
                            if dp.prophet_prediction and
                            dp.prophet_prediction.yhat_lower is not None and
                            dp.prophet_prediction.yhat_upper is not None]

        if not predicted_points:
            self.current_super_interval = None
            return

        # 提取所有的下界和上界值，过滤掉None值
        lower_bounds = [dp.prophet_prediction.yhat_lower for dp in predicted_points 
                       if dp.prophet_prediction and dp.prophet_prediction.yhat_lower is not None]
        upper_bounds = [dp.prophet_prediction.yhat_upper for dp in predicted_points 
                       if dp.prophet_prediction and dp.prophet_prediction.yhat_upper is not None]

        if not lower_bounds or not upper_bounds:
            self.current_super_interval = None
            return

        # 计算超级区间
        super_lower = min(lower_bounds)
        super_upper = max(upper_bounds)

        # 获取时间范围，过滤掉None值
        timestamps = [dp.satellite_time for dp in predicted_points if dp.satellite_time is not None]
        if not timestamps:
            self.current_super_interval = None
            return
        start_time = min(timestamps)
        end_time = max(timestamps)

        # 创建超级区间对象
        self.current_super_interval = SuperInterval(
            super_lower_bound=super_lower,
            super_upper_bound=super_upper,
            interval_start_time=start_time,
            interval_end_time=end_time,
            data_points_count=len(predicted_points),
            calculation_time=datetime.now(),
            confidence_level=self.confidence_level
        )

        self.logger.info(f"Calculated super interval for parameter {self.param.para_code}: "
                         f"[{super_lower:.4f}, {super_upper:.4f}]")
