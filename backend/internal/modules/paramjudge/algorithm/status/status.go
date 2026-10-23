package status

import (
	"fmt"
	"strconv"
	"strings"

	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm"
)

// ==================== STATUS_IN_VALUES - 给定值命中 ====================

type inValuesExecutor struct {
	algorithm.BaseExecutor
}

func NewInValuesExecutor() algorithm.AlgorithmExecutor {
	return &inValuesExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmStatusInValues,
			"给定值命中",
			"判断指定参数当前值是否在设定值集合中",
			"状态类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key": map[string]string{"type": "string", "description": "输入参数键名"},
					"values":    map[string]interface{}{"type": "array", "description": "目标值列表"},
				},
				"required": []string{"input_key", "values"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "设定值", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]状态在给定值中，{K01}:[{currentValue}]",
				Failure: "[失败]状态在给定值中，{K01}:[{currentValue}]≠[{V01}]",
			},
		),
	}
}

func (e *inValuesExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type inValuesCompiled struct {
	inputKey string
	values   []interface{}
}

func (c *inValuesCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	v, ok := algorithm.GetInputValue(facts, c.inputKey)
	if !ok {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", "输入参数不存在")
	}
	for _, target := range c.values {
		if valuesEqualLoose(v.Value, target) {
			return algorithm.SimpleMatchResult("STATUS_IN_VALUES_MATCHED",
				fmt.Sprintf("值 %v 命中目标列表", v.Value))
		}
	}
	return algorithm.NoMatchResult("STATUS_IN_VALUES_NOT_MATCHED", "值未命中目标列表")
}

// valuesEqualLoose 状态比较：精确相等，或双方均可解析为同一浮点值（1 vs 1.0 vs "1"）
func valuesEqualLoose(a, b interface{}) bool {
	if a == b {
		return true
	}
	fa, oka := toComparableFloat(a)
	fb, okb := toComparableFloat(b)
	if oka && okb {
		return fa == fb
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func toComparableFloat(v interface{}) (float64, bool) {
	if f, ok := algorithm.ToFloat64(algorithm.Value{Value: v}); ok {
		return f, true
	}
	switch x := v.(type) {
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	case float32:
		return float64(x), true
	case int32:
		return float64(x), true
	default:
		return 0, false
	}
}

func (e *inValuesExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	valuesRaw, _ := def.Parameters["values"].([]interface{})
	return &inValuesCompiled{inputKey: inputKey, values: valuesRaw}, nil
}

func (e *inValuesExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *inValuesExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*inValuesCompiled)
	valuesJSON := "["
	for i, v := range c.values {
		if i > 0 {
			valuesJSON += ","
		}
		switch val := v.(type) {
		case string:
			valuesJSON += fmt.Sprintf(`"%s"`, val)
		default:
			valuesJSON += fmt.Sprintf("%v", val)
		}
	}
	valuesJSON += "]"
	return fmt.Sprintf(`function evaluate(facts) {
	var val = facts.inputs["%s"];
	if (val === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	var values = %s;
	for (var i = 0; i < values.length; i++) {
		if (val === values[i]) return { matched: true, code: "STATUS_IN_VALUES_MATCHED", message: "命中" };
	}
	return { matched: false, code: "STATUS_IN_VALUES_NOT_MATCHED", message: "未命中" };
}`, c.inputKey, valuesJSON), nil
}

// ==================== STATUS_NOT_IN_VALUES - 给定值未命中 ====================

type notInValuesExecutor struct {
	algorithm.BaseExecutor
}

func NewNotInValuesExecutor() algorithm.AlgorithmExecutor {
	return &notInValuesExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmStatusNotInValues,
			"给定值未命中",
			"判断指定参数当前值是否不在设定值集合中",
			"状态类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key": map[string]string{"type": "string", "description": "输入参数键名"},
					"values":    map[string]interface{}{"type": "array", "description": "排除值列表"},
				},
				"required": []string{"input_key", "values"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "设定值", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]不状态在给定值中，{K01}:[{currentValue}]≠[{V01}]",
				Failure: "[失败]不状态在给定值中，{K01}:[{currentValue}]",
			},
		),
	}
}

func (e *notInValuesExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type notInValuesCompiled struct {
	inputKey string
	values   []interface{}
}

func (c *notInValuesCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	v, ok := algorithm.GetInputValue(facts, c.inputKey)
	if !ok {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", "输入参数不存在")
	}
	for _, target := range c.values {
		if v.Value == target {
			return algorithm.NoMatchResult("STATUS_NOT_IN_VALUES_HIT", "值命中排除列表")
		}
	}
	return algorithm.SimpleMatchResult("STATUS_NOT_IN_VALUES_MATCHED",
		fmt.Sprintf("值 %v 未命中排除列表", v.Value))
}

func (e *notInValuesExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	valuesRaw, _ := def.Parameters["values"].([]interface{})
	return &notInValuesCompiled{inputKey: inputKey, values: valuesRaw}, nil
}

func (e *notInValuesExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *notInValuesExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*notInValuesCompiled)
	valuesJSON := "["
	for i, v := range c.values {
		if i > 0 {
			valuesJSON += ","
		}
		switch val := v.(type) {
		case string:
			valuesJSON += fmt.Sprintf(`"%s"`, val)
		default:
			valuesJSON += fmt.Sprintf("%v", val)
		}
	}
	valuesJSON += "]"
	return fmt.Sprintf(`function evaluate(facts) {
	var val = facts.inputs["%s"];
	if (val === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	var values = %s;
	for (var i = 0; i < values.length; i++) {
		if (val === values[i]) return { matched: false, code: "STATUS_NOT_IN_VALUES_HIT" };
	}
	return { matched: true, code: "STATUS_NOT_IN_VALUES_MATCHED", message: "未命中" };
}`, c.inputKey, valuesJSON), nil
}
