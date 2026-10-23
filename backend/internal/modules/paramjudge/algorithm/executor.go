package algorithm

import (
	"fmt"
)

// AlgorithmCode 算法代码
type AlgorithmCode string

const (
	// 计数类算法
	AlgorithmCountModAdd               AlgorithmCode = "COUNT_MOD_ADD"
	AlgorithmCountFrameInterrupt       AlgorithmCode = "COUNT_FRAME_INTERRUPT"
	AlgorithmCountPacketInterrupt      AlgorithmCode = "COUNT_PACKET_INTERRUPT"
	AlgorithmCountAccumulatedInterrupt AlgorithmCode = "COUNT_ACCUMULATED_INTERRUPT"
	AlgorithmCountSecondPulse          AlgorithmCode = "COUNT_SECOND_PULSE"

	// 变化类算法
	AlgorithmChangeDelta        AlgorithmCode = "CHANGE_DELTA"
	AlgorithmChangeDigitalValue AlgorithmCode = "CHANGE_DIGITAL_VALUE"
	AlgorithmChangeCyclic       AlgorithmCode = "CHANGE_CYCLIC"
	AlgorithmChangePacketStop   AlgorithmCode = "CHANGE_PACKET_STOP"

	// 趋势类算法
	AlgorithmTrendIncreasing AlgorithmCode = "TREND_INCREASING"
	AlgorithmTrendDecreasing AlgorithmCode = "TREND_DECREASING"
	AlgorithmTrendUnchanged  AlgorithmCode = "TREND_UNCHANGED"

	// 状态类算法
	AlgorithmStatusInValues    AlgorithmCode = "STATUS_IN_VALUES"
	AlgorithmStatusNotInValues AlgorithmCode = "STATUS_NOT_IN_VALUES"

	// 阈值类算法
	AlgorithmThresholdGTE        AlgorithmCode = "THRESHOLD_GTE"
	AlgorithmThresholdLTE        AlgorithmCode = "THRESHOLD_LTE"
	AlgorithmThresholdInRange    AlgorithmCode = "THRESHOLD_IN_RANGE"
	AlgorithmThresholdOutOfRange AlgorithmCode = "THRESHOLD_OUT_OF_RANGE"

	// 统计类算法
	AlgorithmStatSlopeChange         AlgorithmCode = "STAT_SLOPE_CHANGE"
	AlgorithmStatParameterAggregation AlgorithmCode = "STAT_PARAMETER_AGGREGATION"

	// 多参数计算类算法
	AlgorithmMultiParamRangeCheck     AlgorithmCode = "MULTI_PARAM_RANGE_CHECK"
	AlgorithmMultiParamArithmeticEval AlgorithmCode = "MULTI_PARAM_ARITHMETIC_EVAL"
	AlgorithmMultiParamConditionEval  AlgorithmCode = "MULTI_PARAM_CONDITION_EVAL"
	AlgorithmMultiParamCompareEval    AlgorithmCode = "MULTI_PARAM_COMPARE_EVAL"
)

// AllAlgorithmCodes 所有算法代码
var AllAlgorithmCodes = []AlgorithmCode{
	AlgorithmCountModAdd, AlgorithmCountFrameInterrupt, AlgorithmCountPacketInterrupt,
	AlgorithmCountAccumulatedInterrupt, AlgorithmCountSecondPulse,
	AlgorithmChangeDelta, AlgorithmChangeDigitalValue, AlgorithmChangeCyclic, AlgorithmChangePacketStop,
	AlgorithmTrendIncreasing, AlgorithmTrendDecreasing, AlgorithmTrendUnchanged,
	AlgorithmStatusInValues, AlgorithmStatusNotInValues,
	AlgorithmThresholdGTE, AlgorithmThresholdLTE, AlgorithmThresholdInRange, AlgorithmThresholdOutOfRange,
	AlgorithmStatSlopeChange, AlgorithmStatParameterAggregation,
	AlgorithmMultiParamRangeCheck, AlgorithmMultiParamArithmeticEval,
	AlgorithmMultiParamConditionEval, AlgorithmMultiParamCompareEval,
}

// Value 通用值类型
type Value struct {
	Type  string      `json:"type"`
	Value interface{} `json:"value"`
}

// Facts 运行时数据
type Facts struct {
	Inputs        map[string]Value   `json:"inputs"`
	Variables     map[string]Value   `json:"variables"`
	DynamicValues map[string]Value   `json:"dynamic_values"`
	Series        map[string][]Value `json:"series"`
	Timestamp     int64              `json:"timestamp"`
}

// EvalResult 评估结果
type EvalResult struct {
	Matched bool   `json:"matched"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// OutputFormat 输出信息格式模板
type OutputFormat struct {
	Success string `json:"success"` // 成功输出模板，空字符串表示无信息
	Failure string `json:"failure"` // 失败输出模板
}

// KVParamMapping K/V参数映射描述
type KVParamMapping struct {
	ParamCode string `json:"param_code"` // K01, V01 等
	Label     string `json:"label"`      // 参数含义说明
	Required  bool   `json:"required"`   // 是否必填
}

// AlgorithmDefinition 算法定义（含参数Schema）
type AlgorithmDefinition struct {
	Code          AlgorithmCode   `json:"code"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Category      string          `json:"category"`
	ParamSchema   interface{}     `json:"param_schema"`
	KVParams      []KVParamMapping `json:"kv_params,omitempty"`      // K/V参数映射信息
	OutputFormat  *OutputFormat   `json:"outputFormat,omitempty"`    // 必选输出信息格式
}

// CompiledAlgorithm 已编译算法接口
type CompiledAlgorithm interface {
	Execute(facts *Facts) EvalResult
}

// SlotTable 槽表，用于存储编译时的中间状态
type SlotTable struct {
	Slots map[string]interface{}
}

// AlgorithmExecutor 算法执行器接口
type AlgorithmExecutor interface {
	Code() AlgorithmCode
	Validate(def RuleDefinition) error
	Compile(def RuleDefinition, slots *SlotTable) (CompiledAlgorithm, error)
	Evaluate(compiled CompiledAlgorithm, facts *Facts) EvalResult
	EmitJavaScript(compiled CompiledAlgorithm) (string, error)
	Definition() AlgorithmDefinition
}

// RuleDefinition 规则定义
type RuleDefinition struct {
	Code          string                 `json:"code"`
	Name          string                 `json:"name"`
	AlgorithmCode AlgorithmCode          `json:"algorithm_code"`
	Parameters    map[string]interface{} `json:"parameters"`
}

// CompiledRule 已编译规则
type CompiledRule struct {
	Code          string             `json:"code"`
	AlgorithmCode AlgorithmCode      `json:"algorithm_code"`
	Version       int64              `json:"version"`
	Algorithm     CompiledAlgorithm  `json:"-"`
}

// EngineSnapshot 运行时快照
type EngineSnapshot struct {
	Version int64                    `json:"version"`
	Rules   map[string]*CompiledRule `json:"rules"`
}

// ValidateAllAlgorithmCodes 验证所有算法代码
func ValidateAllAlgorithmCodes() error {
	seen := make(map[AlgorithmCode]bool)
	for _, code := range AllAlgorithmCodes {
		if seen[code] {
			return fmt.Errorf("duplicate algorithm code: %s", code)
		}
		seen[code] = true
	}
	if len(AllAlgorithmCodes) != 24 {
		return fmt.Errorf("expected 24 algorithms, got %d", len(AllAlgorithmCodes))
	}
	return nil
}
