package threshold

import (
	"fmt"

	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm"
)

// ==================== THRESHOLD_GTE - 大于等于阈值 ====================

type gteExecutor struct {
	algorithm.BaseExecutor
}

func NewGTEExecutor() algorithm.AlgorithmExecutor {
	return &gteExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmThresholdGTE,
			"大于等于阈值",
			"检测参数是否大于等于阈值",
			"阈值类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key": map[string]string{"type": "string", "description": "输入参数键名"},
					"threshold": map[string]string{"type": "number", "description": "阈值"},
				},
				"required": []string{"input_key", "threshold"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "设定值", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]大于等于,{K01}：[{currentValue}]≥ [{V01}]",
				Failure: "[失败]大于等于,{K01}：[{currentValue}]＜ [{V01}]]",
			},
		),
	}
}

func (e *gteExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type gteCompiled struct {
	inputKey string
	threshold float64
}

func (c *gteCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	v, ok := algorithm.GetInputValue(facts, c.inputKey)
	if !ok {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", "输入参数不存在")
	}
	val, ok := algorithm.ToFloat64(v)
	if !ok {
		return algorithm.NoMatchResult("INVALID_TYPE", "值类型无效")
	}
	if val >= c.threshold {
		return algorithm.SimpleMatchResult("THRESHOLD_GTE_TRIGGERED",
			fmt.Sprintf("%.4f >= %.4f", val, c.threshold))
	}
	return algorithm.NoMatchResult("THRESHOLD_GTE_NORMAL", "未达到阈值")
}

func (e *gteExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	threshold, _ := algorithm.GetFloat64Param(def.Parameters, "threshold")
	return &gteCompiled{inputKey: inputKey, threshold: threshold}, nil
}

func (e *gteExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *gteExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*gteCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var val = facts.inputs["%s"];
	if (val === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	return val >= %g
		? { matched: true, code: "THRESHOLD_GTE_TRIGGERED", message: "大于等于阈值" }
		: { matched: false, code: "THRESHOLD_GTE_NORMAL", message: "未达阈值" };
}`, c.inputKey, c.threshold), nil
}

// ==================== THRESHOLD_LTE - 小于等于阈值 ====================

type lteExecutor struct {
	algorithm.BaseExecutor
}

func NewLTEExecutor() algorithm.AlgorithmExecutor {
	return &lteExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmThresholdLTE,
			"小于等于阈值",
			"检测参数是否小于等于阈值",
			"阈值类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key": map[string]string{"type": "string", "description": "输入参数键名"},
					"threshold": map[string]string{"type": "number", "description": "阈值"},
				},
				"required": []string{"input_key", "threshold"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "设定值", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]小于等于,{K01}：[{currentValue}]≤ [{V01}]",
				Failure: "[失败]小于等于,{K01}：[{currentValue}]＞ [{V01}]]",
			},
		),
	}
}

func (e *lteExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type lteCompiled struct {
	inputKey string
	threshold float64
}

func (c *lteCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	v, ok := algorithm.GetInputValue(facts, c.inputKey)
	if !ok {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", "输入参数不存在")
	}
	val, ok := algorithm.ToFloat64(v)
	if !ok {
		return algorithm.NoMatchResult("INVALID_TYPE", "值类型无效")
	}
	if val <= c.threshold {
		return algorithm.SimpleMatchResult("THRESHOLD_LTE_TRIGGERED",
			fmt.Sprintf("%.4f <= %.4f", val, c.threshold))
	}
	return algorithm.NoMatchResult("THRESHOLD_LTE_NORMAL", "未达到阈值")
}

func (e *lteExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	threshold, _ := algorithm.GetFloat64Param(def.Parameters, "threshold")
	return &lteCompiled{inputKey: inputKey, threshold: threshold}, nil
}

func (e *lteExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *lteExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*lteCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var val = facts.inputs["%s"];
	if (val === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	return val <= %g
		? { matched: true, code: "THRESHOLD_LTE_TRIGGERED", message: "小于等于阈值" }
		: { matched: false, code: "THRESHOLD_LTE_NORMAL", message: "未达阈值" };
}`, c.inputKey, c.threshold), nil
}

// ==================== THRESHOLD_IN_RANGE - 范围内阈值 ====================

type inRangeExecutor struct {
	algorithm.BaseExecutor
}

func NewInRangeExecutor() algorithm.AlgorithmExecutor {
	return &inRangeExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmThresholdInRange,
			"范围内阈值",
			"检测参数是否在指定范围内",
			"阈值类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key": map[string]string{"type": "string", "description": "输入参数键名"},
					"min_value": map[string]string{"type": "number", "description": "最小值"},
					"max_value": map[string]string{"type": "number", "description": "最大值"},
					"inclusive":  map[string]string{"type": "boolean", "description": "是否包含边界"},
				},
				"required": []string{"input_key", "min_value", "max_value"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "范围下限值", Required: true},
				{ParamCode: "V02", Label: "范围上限值", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]区间范围内，{K01}：[{currentValue}]∈[{V01}, {V02}]",
				Failure: "[失败]区间范围内，{K01}：[{currentValue}]∉[{V01}, {V02}]",
			},
		),
	}
}

func (e *inRangeExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type inRangeCompiled struct {
	inputKey string
	minValue float64
	maxValue float64
	inclusive bool
}

func (c *inRangeCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	v, ok := algorithm.GetInputValue(facts, c.inputKey)
	if !ok {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", "输入参数不存在")
	}
	val, ok := algorithm.ToFloat64(v)
	if !ok {
		return algorithm.NoMatchResult("INVALID_TYPE", "值类型无效")
	}
	inRange := false
	if c.inclusive {
		inRange = val >= c.minValue && val <= c.maxValue
	} else {
		inRange = val > c.minValue && val < c.maxValue
	}
	if inRange {
		return algorithm.SimpleMatchResult("THRESHOLD_IN_RANGE_TRIGGERED",
			fmt.Sprintf("%.4f 在范围 [%.4f, %.4f] 内", val, c.minValue, c.maxValue))
	}
	return algorithm.NoMatchResult("THRESHOLD_IN_RANGE_NORMAL", "不在范围内")
}

func (e *inRangeExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	minValue, _ := algorithm.GetFloat64Param(def.Parameters, "min_value")
	maxValue, _ := algorithm.GetFloat64Param(def.Parameters, "max_value")
	inclusive := true
	if inc, ok := def.Parameters["inclusive"]; ok {
		if b, ok := inc.(bool); ok {
			inclusive = b
		}
	}
	return &inRangeCompiled{inputKey: inputKey, minValue: minValue, maxValue: maxValue, inclusive: inclusive}, nil
}

func (e *inRangeExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *inRangeExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*inRangeCompiled)
	op1, op2 := ">", "<"
	if c.inclusive {
		op1, op2 = ">=", "<="
	}
	return fmt.Sprintf(`function evaluate(facts) {
	var val = facts.inputs["%s"];
	if (val === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	var inRange = val %s %g && val %s %g;
	return inRange
		? { matched: true, code: "THRESHOLD_IN_RANGE_TRIGGERED", message: "在范围内" }
		: { matched: false, code: "THRESHOLD_IN_RANGE_NORMAL", message: "不在范围内" };
}`, c.inputKey, op1, c.minValue, op2, c.maxValue), nil
}

// ==================== THRESHOLD_OUT_OF_RANGE - 范围外阈值 ====================

type outOfRangeExecutor struct {
	algorithm.BaseExecutor
}

func NewOutOfRangeExecutor() algorithm.AlgorithmExecutor {
	return &outOfRangeExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmThresholdOutOfRange,
			"范围外阈值",
			"检测参数是否在指定范围外",
			"阈值类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key": map[string]string{"type": "string", "description": "输入参数键名"},
					"min_value": map[string]string{"type": "number", "description": "最小值"},
					"max_value": map[string]string{"type": "number", "description": "最大值"},
					"inclusive":  map[string]string{"type": "boolean", "description": "是否包含边界"},
				},
				"required": []string{"input_key", "min_value", "max_value"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "范围下限值", Required: true},
				{ParamCode: "V02", Label: "范围上限值", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]区间范围外，{K01}：[{currentValue}]∉[{V01}, {V02}]",
				Failure: "[失败]区间范围外，{K01}：[{currentValue}]∈[{V01}, {V02}]",
			},
		),
	}
}

func (e *outOfRangeExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type outOfRangeCompiled struct {
	inputKey string
	minValue float64
	maxValue float64
	inclusive bool
}

func (c *outOfRangeCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	v, ok := algorithm.GetInputValue(facts, c.inputKey)
	if !ok {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", "输入参数不存在")
	}
	val, ok := algorithm.ToFloat64(v)
	if !ok {
		return algorithm.NoMatchResult("INVALID_TYPE", "值类型无效")
	}
	outOfRange := false
	if c.inclusive {
		outOfRange = val <= c.minValue || val >= c.maxValue
	} else {
		outOfRange = val < c.minValue || val > c.maxValue
	}
	if outOfRange {
		return algorithm.SimpleMatchResult("THRESHOLD_OUT_OF_RANGE_TRIGGERED",
			fmt.Sprintf("%.4f 在范围 [%.4f, %.4f] 外", val, c.minValue, c.maxValue))
	}
	return algorithm.NoMatchResult("THRESHOLD_OUT_OF_RANGE_NORMAL", "在范围内")
}

func (e *outOfRangeExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	minValue, _ := algorithm.GetFloat64Param(def.Parameters, "min_value")
	maxValue, _ := algorithm.GetFloat64Param(def.Parameters, "max_value")
	inclusive := true
	if inc, ok := def.Parameters["inclusive"]; ok {
		if b, ok := inc.(bool); ok {
			inclusive = b
		}
	}
	return &outOfRangeCompiled{inputKey: inputKey, minValue: minValue, maxValue: maxValue, inclusive: inclusive}, nil
}

func (e *outOfRangeExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *outOfRangeExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*outOfRangeCompiled)
	op1, op2 := "<", ">"
	if c.inclusive {
		op1, op2 = "<=", ">="
	}
	return fmt.Sprintf(`function evaluate(facts) {
	var val = facts.inputs["%s"];
	if (val === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	var outOfRange = val %s %g || val %s %g;
	return outOfRange
		? { matched: true, code: "THRESHOLD_OUT_OF_RANGE_TRIGGERED", message: "在范围外" }
		: { matched: false, code: "THRESHOLD_OUT_OF_RANGE_NORMAL", message: "在范围内" };
}`, c.inputKey, op1, c.minValue, op2, c.maxValue), nil
}
