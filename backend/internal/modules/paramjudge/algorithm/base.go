package algorithm

import (
	"fmt"
	"strings"
)

// BaseExecutor 基础执行器，提供通用辅助方法
type BaseExecutor struct {
	code         AlgorithmCode
	name         string
	description  string
	category     string
	paramSchema  interface{}
	kvParams     []KVParamMapping
	outputFormat *OutputFormat
}

// NewBaseExecutor 创建基础执行器
func NewBaseExecutor(code AlgorithmCode, name, description, category string, paramSchema interface{}) BaseExecutor {
	return BaseExecutor{
		code:        code,
		name:        name,
		description: description,
		category:    category,
		paramSchema: paramSchema,
	}
}

// NewBaseExecutorWithKV 创建带K/V参数和输出格式的基础执行器
func NewBaseExecutorWithKV(code AlgorithmCode, name, description, category string, paramSchema interface{}, kvParams []KVParamMapping, outputFormat *OutputFormat) BaseExecutor {
	return BaseExecutor{
		code:         code,
		name:         name,
		description:  description,
		category:     category,
		paramSchema:  paramSchema,
		kvParams:     kvParams,
		outputFormat: outputFormat,
	}
}

func (b *BaseExecutor) Code() AlgorithmCode { return b.code }

func (b *BaseExecutor) Definition() AlgorithmDefinition {
	return AlgorithmDefinition{
		Code:         b.code,
		Name:         b.name,
		Description:  b.description,
		Category:     b.category,
		ParamSchema:  b.paramSchema,
		KVParams:     b.kvParams,
		OutputFormat: b.outputFormat,
	}
}

// GetFloat64Param 从参数map获取float64值
func GetFloat64Param(params map[string]interface{}, key string) (float64, error) {
	v, ok := params[key]
	if !ok {
		return 0, fmt.Errorf("missing parameter: %s", key)
	}
	switch val := v.(type) {
	case float64:
		return val, nil
	case int:
		return float64(val), nil
	case int64:
		return float64(val), nil
	default:
		return 0, fmt.Errorf("invalid parameter type for %s: %T", key, v)
	}
}

// GetInt64Param 从参数map获取int64值
func GetInt64Param(params map[string]interface{}, key string) (int64, error) {
	v, ok := params[key]
	if !ok {
		return 0, fmt.Errorf("missing parameter: %s", key)
	}
	switch val := v.(type) {
	case float64:
		return int64(val), nil
	case int:
		return int64(val), nil
	case int64:
		return val, nil
	default:
		return 0, fmt.Errorf("invalid parameter type for %s: %T", key, v)
	}
}

// GetStringParam 从参数map获取string值
func GetStringParam(params map[string]interface{}, key string) (string, error) {
	v, ok := params[key]
	if !ok {
		return "", fmt.Errorf("missing parameter: %s", key)
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("invalid parameter type for %s: %T", key, v)
	}
	return s, nil
}

// BuildDynamicReplacements 从Facts中提取动态替换变量
func BuildDynamicReplacements(facts *Facts, params map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	inputKey := ResolveInputKey(params)
	if inputKey == "" {
		return result
	}

	// 从series中提取 previousValue 和 currentValue
	series, ok := facts.Series[inputKey]
	if ok && len(series) >= 2 {
		prev := series[len(series)-2]
		curr := series[len(series)-1]
		result["previousValue"] = prev.Value
		result["currentValue"] = curr.Value
	} else if ok && len(series) == 1 {
		result["currentValue"] = series[0].Value
	}

	// 从inputs中提取 currentValue
	if v, ok := facts.Inputs[inputKey]; ok {
		result["currentValue"] = v.Value
	}

	return result
}
func ResolveInputKey(params map[string]interface{}) string {
	if key, err := GetStringParam(params, "input_key"); err == nil && key != "" {
		return key
	}
	if key, err := GetStringParam(params, "K01"); err == nil && key != "" {
		return key
	}
	return ""
}

// RequireAnyParam 要求至少存在一个指定的参数（支持 K/V 和旧风格兼容）
func RequireAnyParam(params map[string]interface{}, keys ...string) (string, error) {
	for _, key := range keys {
		if _, ok := params[key]; ok {
			return key, nil
		}
	}
	return "", fmt.Errorf("missing parameter: expected one of %v", keys)
}

// GetStringSliceParam 从参数map获取[]string值
func GetStringSliceParam(params map[string]interface{}, key string) ([]string, error) {
	v, ok := params[key]
	if !ok {
		return nil, fmt.Errorf("missing parameter: %s", key)
	}
	arr, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid parameter type for %s: %T", key, v)
	}
	result := make([]string, 0, len(arr))
	for i, item := range arr {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("invalid item type at index %d for %s: %T", i, key, item)
		}
		result = append(result, s)
	}
	return result, nil
}

// GetFloat64SliceParam 从参数map获取[]float64值
func GetFloat64SliceParam(params map[string]interface{}, key string) ([]float64, error) {
	v, ok := params[key]
	if !ok {
		return nil, fmt.Errorf("missing parameter: %s", key)
	}
	arr, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid parameter type for %s: %T", key, v)
	}
	result := make([]float64, 0, len(arr))
	for i, item := range arr {
		switch val := item.(type) {
		case float64:
			result = append(result, val)
		case int:
			result = append(result, float64(val))
		default:
			return nil, fmt.Errorf("invalid item type at index %d for %s: %T", i, key, item)
		}
	}
	return result, nil
}

// GetBoolParam 从参数map获取bool值
func GetBoolParam(params map[string]interface{}, key string) (bool, error) {
	v, ok := params[key]
	if !ok {
		return false, fmt.Errorf("missing parameter: %s", key)
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("invalid parameter type for %s: %T", key, v)
	}
	return b, nil
}

// GetInputValue 从Facts获取输入值
func GetInputValue(facts *Facts, key string) (Value, bool) {
	v, ok := facts.Inputs[key]
	return v, ok
}

// ToFloat64 将Value转为float64
func ToFloat64(v Value) (float64, bool) {
	switch val := v.Value.(type) {
	case float64:
		return val, true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	default:
		return 0, false
	}
}

// SimpleMatchResult 创建简单匹配结果
func SimpleMatchResult(code string, message string) EvalResult {
	return EvalResult{
		Matched: true,
		Code:    code,
		Message: message,
	}
}

// NoMatchResult 创建未匹配结果
func NoMatchResult(code string, message string) EvalResult {
	return EvalResult{
		Matched: false,
		Code:    code,
		Message: message,
	}
}

// GetOutputFormat 获取输出格式
func (b *BaseExecutor) GetOutputFormat() *OutputFormat {
	return b.outputFormat
}

// BuildKVReplacements 从参数构建KV替换映射
func BuildKVReplacements(params map[string]interface{}) map[string]string {
	result := make(map[string]string)
	for k, v := range params {
		result[k] = fmt.Sprintf("%v", v)
	}
	return result
}

// FormatMessage 使用OutputFormat模板格式化消息
func FormatMessage(format *OutputFormat, matched bool, kvReplacements map[string]string, extraVars map[string]interface{}) string {
	if format == nil {
		return ""
	}
	var template string
	if matched {
		template = format.Success
	} else {
		template = format.Failure
	}
	if template == "" {
		return ""
	}
	for k, v := range kvReplacements {
		template = strings.ReplaceAll(template, "{"+k+"}", v)
	}
	for k, v := range extraVars {
		template = strings.ReplaceAll(template, "{"+k+"}", fmt.Sprintf("%v", v))
	}
	return template
}
