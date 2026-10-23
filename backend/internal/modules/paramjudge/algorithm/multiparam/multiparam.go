package multiparam

import (
	"fmt"
	"math"

	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm"
)

// ==================== MULTI_PARAM_RANGE_CHECK - 多参数范围检测 ====================

type rangeCheckExecutor struct {
	algorithm.BaseExecutor
}

func NewRangeCheckExecutor() algorithm.AlgorithmExecutor {
	return &rangeCheckExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmMultiParamRangeCheck,
			"多参数范围检测",
			"对多个参数进行范围检测。该算法实现方式不一样，不进行接口统一",
			"多参数计算类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"params": map[string]interface{}{
						"type":  "array",
						"items": map[string]string{"type": "object"},
						"description": "参数列表,每项含 input_key, min_value, max_value",
					},
					"logic": map[string]string{"type": "string", "description": "组合逻辑: and/or"},
				},
				"required": []string{"params"},
			},
			nil, // 实现方式不一样，不进行接口统一
			&algorithm.OutputFormat{
				Success: "[成功]多参数范围检测，{message}",
				Failure: "[失败]多参数范围检测，{message}",
			},
		),
	}
}

func (e *rangeCheckExecutor) Validate(def algorithm.RuleDefinition) error {
	params, ok := def.Parameters["params"].([]interface{})
	if !ok || len(params) == 0 {
		return fmt.Errorf("missing or empty parameter: params")
	}
	return nil
}

type rangeCheckParam struct {
	inputKey string
	minValue float64
	maxValue float64
}

type rangeCheckCompiled struct {
	params []rangeCheckParam
	logic  string
}

func (c *rangeCheckCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	allMatch := true
	anyMatch := false

	for _, p := range c.params {
		v, ok := algorithm.GetInputValue(facts, p.inputKey)
		if !ok {
			allMatch = false
			continue
		}
		val, ok := algorithm.ToFloat64(v)
		if !ok {
			allMatch = false
			continue
		}
		inRange := val >= p.minValue && val <= p.maxValue
		if inRange {
			anyMatch = true
		} else {
			allMatch = false
		}
	}

	matched := false
	if c.logic == "or" {
		matched = anyMatch
	} else {
		matched = allMatch
	}

	if matched {
		return algorithm.EvalResult{Matched: true, Code: "MULTI_PARAM_RANGE_CHECK_TRIGGERED", Message: "多参数范围检测触发"}
	}
	return algorithm.EvalResult{Matched: false, Code: "MULTI_PARAM_RANGE_CHECK_NORMAL", Message: "多参数范围检测正常"}
}

func (e *rangeCheckExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	paramsRaw, _ := def.Parameters["params"].([]interface{})
	params := make([]rangeCheckParam, 0, len(paramsRaw))
	for _, p := range paramsRaw {
		pm, ok := p.(map[string]interface{})
		if !ok {
			continue
		}
		ik, _ := pm["input_key"].(string)
		minV, _ := pm["min_value"].(float64)
		maxV, _ := pm["max_value"].(float64)
		params = append(params, rangeCheckParam{inputKey: ik, minValue: minV, maxValue: maxV})
	}
	logic := "and"
	if l, ok := def.Parameters["logic"].(string); ok {
		logic = l
	}
	return &rangeCheckCompiled{params: params, logic: logic}, nil
}

func (e *rangeCheckExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *rangeCheckExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	return `function evaluate(facts) { return { matched: false, code: "NOT_IMPLEMENTED", message: "多参数范围检测JS暂未实现" }; }`, nil
}

// ==================== MULTI_PARAM_ARITHMETIC_EVAL - 双参数算术计算 ====================

type arithmeticEvalExecutor struct {
	algorithm.BaseExecutor
}

func NewArithmeticEvalExecutor() algorithm.AlgorithmExecutor {
	return &arithmeticEvalExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmMultiParamArithmeticEval,
			"双参数算术计算",
			"读取两个参数值，执行指定算术运算，并判断运算结果是否在配置范围内",
			"多参数计算类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"param_a":   map[string]string{"type": "string", "description": "参数A键名"},
					"param_b":   map[string]string{"type": "string", "description": "参数B键名"},
					"operator":  map[string]string{"type": "string", "description": "运算符: add/sub/mul/div"},
					"threshold": map[string]string{"type": "number", "description": "阈值"},
					"compare":   map[string]string{"type": "string", "description": "比较: gte/lte/gt/lt/eq"},
				},
				"required": []string{"param_a", "param_b", "operator", "threshold", "compare"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号1", Required: true},
				{ParamCode: "K02", Label: "参数代号2", Required: true},
				{ParamCode: "V01", Label: "算术运算符号，支持加、减、乘、除等", Required: true},
				{ParamCode: "V02", Label: "运算结果上限", Required: true},
				{ParamCode: "V03", Label: "运算结果下限", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]双参数算术计算判读，{K01}{operator}{K02}={result}∈[{V03},{V02}]",
				Failure: "[失败]双参数算术计算判读，{K01}{operator}{K02}={result}∉[{V03},{V02}]",
			},
		),
	}
}

func (e *arithmeticEvalExecutor) Validate(def algorithm.RuleDefinition) error {
	// 支持 K/V 参数 (K01, K02) 或旧风格 (param_a, param_b)
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "param_a"); err != nil {
		return err
	}
	return nil
}

type arithmeticEvalCompiled struct {
	paramA    string
	paramB    string
	operator  string
	threshold float64
	compare   string
}

func (c *arithmeticEvalCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	va, okA := algorithm.GetInputValue(facts, c.paramA)
	vb, okB := algorithm.GetInputValue(facts, c.paramB)
	if !okA || !okB {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", "参数不存在")
	}
	a, ok1 := algorithm.ToFloat64(va)
	b, ok2 := algorithm.ToFloat64(vb)
	if !ok1 || !ok2 {
		return algorithm.NoMatchResult("INVALID_TYPE", "参数类型无效")
	}

	var result float64
	switch c.operator {
	case "add":
		result = a + b
	case "sub":
		result = a - b
	case "mul":
		result = a * b
	case "div":
		if b == 0 {
			return algorithm.NoMatchResult("DIVISION_BY_ZERO", "除零错误")
		}
		result = a / b
	default:
		return algorithm.NoMatchResult("INVALID_OPERATOR", "无效运算符")
	}

	matched := false
	switch c.compare {
	case "gte":
		matched = result >= c.threshold
	case "lte":
		matched = result <= c.threshold
	case "gt":
		matched = result > c.threshold
	case "lt":
		matched = result < c.threshold
	case "eq":
		matched = math.Abs(result-c.threshold) < 1e-10
	}

	if matched {
		return algorithm.EvalResult{Matched: true, Code: "ARITHMETIC_EVAL_TRIGGERED",
			Message: fmt.Sprintf("%.4f %s %.4f = %.4f %s %.4f", a, c.operator, b, result, c.compare, c.threshold)}
	}
	return algorithm.EvalResult{Matched: false, Code: "ARITHMETIC_EVAL_NORMAL", Message: "算术计算正常"}
}

func (e *arithmeticEvalExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	paramA, _ := algorithm.GetStringParam(def.Parameters, "param_a")
	paramB, _ := algorithm.GetStringParam(def.Parameters, "param_b")
	operator, _ := algorithm.GetStringParam(def.Parameters, "operator")
	threshold, _ := algorithm.GetFloat64Param(def.Parameters, "threshold")
	compare, _ := algorithm.GetStringParam(def.Parameters, "compare")
	return &arithmeticEvalCompiled{paramA: paramA, paramB: paramB, operator: operator, threshold: threshold, compare: compare}, nil
}

func (e *arithmeticEvalExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *arithmeticEvalExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*arithmeticEvalCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var a = facts.inputs["%s"], b = facts.inputs["%s"];
	if (a === undefined || b === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	var result;
	switch ("%s") {
		case "add": result = a + b; break;
		case "sub": result = a - b; break;
		case "mul": result = a * b; break;
		case "div": if (b===0) return {matched:false,code:"DIVISION_BY_ZERO"}; result = a/b; break;
	}
	var matched = false;
	switch ("%s") {
		case "gte": matched = result >= %g; break;
		case "lte": matched = result <= %g; break;
		case "gt": matched = result > %g; break;
		case "lt": matched = result < %g; break;
	}
	return matched
		? { matched: true, code: "ARITHMETIC_EVAL_TRIGGERED", message: "算术计算触发" }
		: { matched: false, code: "ARITHMETIC_EVAL_NORMAL", message: "算术计算正常" };
}`, c.paramA, c.paramB, c.operator, c.compare, c.threshold, c.threshold, c.threshold, c.threshold), nil
}

// ==================== MULTI_PARAM_CONDITION_EVAL - 多参数条件 ====================

type conditionEvalExecutor struct {
	algorithm.BaseExecutor
}

func NewConditionEvalExecutor() algorithm.AlgorithmExecutor {
	return &conditionEvalExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmMultiParamConditionEval,
			"多参数条件",
			"根据多个参数组成的业务条件进行检测。该算法实现方式不一样，不进行接口统一",
			"多参数计算类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"conditions": map[string]interface{}{
						"type":  "array",
						"items": map[string]string{"type": "object"},
						"description": "条件列表,每项含 input_key, operator, value",
					},
					"logic": map[string]string{"type": "string", "description": "组合逻辑: and/or"},
				},
				"required": []string{"conditions"},
			},
			nil, // 实现方式不一样，不进行接口统一
			&algorithm.OutputFormat{
				Success: "[成功]条件判读，{message}",
				Failure: "[失败]条件判读，{message}",
			},
		),
	}
}

func (e *conditionEvalExecutor) Validate(def algorithm.RuleDefinition) error {
	conditions, ok := def.Parameters["conditions"].([]interface{})
	if !ok || len(conditions) == 0 {
		return fmt.Errorf("missing or empty parameter: conditions")
	}
	return nil
}

type condition struct {
	inputKey string
	operator string
	value    float64
}

type conditionEvalCompiled struct {
	conditions []condition
	logic      string
}

func (c *conditionEvalCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	results := make([]bool, len(c.conditions))

	for i, cond := range c.conditions {
		v, ok := algorithm.GetInputValue(facts, cond.inputKey)
		if !ok {
			results[i] = false
			continue
		}
		val, ok := algorithm.ToFloat64(v)
		if !ok {
			results[i] = false
			continue
		}
		switch cond.operator {
		case "gte":
			results[i] = val >= cond.value
		case "lte":
			results[i] = val <= cond.value
		case "gt":
			results[i] = val > cond.value
		case "lt":
			results[i] = val < cond.value
		case "eq":
			results[i] = math.Abs(val-cond.value) < 1e-10
		default:
			results[i] = false
		}
	}

	matched := false
	if c.logic == "or" {
		for _, r := range results {
			if r {
				matched = true
				break
			}
		}
	} else {
		matched = true
		for _, r := range results {
			if !r {
				matched = false
				break
			}
		}
	}

	if matched {
		return algorithm.EvalResult{Matched: true, Code: "CONDITION_EVAL_TRIGGERED", Message: "多参数条件触发"}
	}
	return algorithm.EvalResult{Matched: false, Code: "CONDITION_EVAL_NORMAL", Message: "条件正常"}
}

func (e *conditionEvalExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	conditionsRaw, _ := def.Parameters["conditions"].([]interface{})
	conditions := make([]condition, 0, len(conditionsRaw))
	for _, c := range conditionsRaw {
		cm, ok := c.(map[string]interface{})
		if !ok {
			continue
		}
		ik, _ := cm["input_key"].(string)
		op, _ := cm["operator"].(string)
		val, _ := cm["value"].(float64)
		conditions = append(conditions, condition{inputKey: ik, operator: op, value: val})
	}
	logic := "and"
	if l, ok := def.Parameters["logic"].(string); ok {
		logic = l
	}
	return &conditionEvalCompiled{conditions: conditions, logic: logic}, nil
}

func (e *conditionEvalExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *conditionEvalExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	return `function evaluate(facts) { return { matched: false, code: "NOT_IMPLEMENTED", message: "多参数条件JS暂未实现" }; }`, nil
}

// ==================== MULTI_PARAM_COMPARE_EVAL - 双参数比较 ====================

type compareEvalExecutor struct {
	algorithm.BaseExecutor
}

func NewCompareEvalExecutor() algorithm.AlgorithmExecutor {
	return &compareEvalExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmMultiParamCompareEval,
			"双参数比较",
			"读取两个参数值，并按指定比较符号进行比较",
			"多参数计算类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"param_a":  map[string]string{"type": "string", "description": "参数A键名"},
					"param_b":  map[string]string{"type": "string", "description": "参数B键名"},
					"operator": map[string]string{"type": "string", "description": "比较运算符: gte/lte/gt/lt/eq/ne"},
					"offset":   map[string]string{"type": "number", "description": "偏移量(可选)"},
				},
				"required": []string{"param_a", "param_b", "operator"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数1代号", Required: true},
				{ParamCode: "K02", Label: "参数2代号", Required: true},
				{ParamCode: "V01", Label: "比较符号，支持大于、小于、等于、大于等于、小于等于", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]双参数比较判读，{K01}[{leftValue}]{operator}{K02}[{rightValue}]",
				Failure: "[失败]双参数比较判读，{K01}[{leftValue}]{operator}{K02}[{rightValue}]",
			},
		),
	}
}

func (e *compareEvalExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "param_a"); err != nil {
		return err
	}
	return nil
}

type compareEvalCompiled struct {
	paramA   string
	paramB   string
	operator string
	offset   float64
}

func (c *compareEvalCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	va, okA := algorithm.GetInputValue(facts, c.paramA)
	vb, okB := algorithm.GetInputValue(facts, c.paramB)
	if !okA || !okB {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", "参数不存在")
	}
	a, ok1 := algorithm.ToFloat64(va)
	b, ok2 := algorithm.ToFloat64(vb)
	if !ok1 || !ok2 {
		return algorithm.NoMatchResult("INVALID_TYPE", "参数类型无效")
	}

	adjusted := b + c.offset
	matched := false
	switch c.operator {
	case "gte":
		matched = a >= adjusted
	case "lte":
		matched = a <= adjusted
	case "gt":
		matched = a > adjusted
	case "lt":
		matched = a < adjusted
	case "eq":
		matched = math.Abs(a-adjusted) < 1e-10
	case "ne":
		matched = math.Abs(a-adjusted) >= 1e-10
	}

	if matched {
		return algorithm.EvalResult{Matched: true, Code: "COMPARE_EVAL_TRIGGERED",
			Message: fmt.Sprintf("%.4f %s %.4f(+%.4f)", a, c.operator, b, c.offset)}
	}
	return algorithm.EvalResult{Matched: false, Code: "COMPARE_EVAL_NORMAL", Message: "比较正常"}
}

func (e *compareEvalExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	paramA, _ := algorithm.GetStringParam(def.Parameters, "param_a")
	paramB, _ := algorithm.GetStringParam(def.Parameters, "param_b")
	operator, _ := algorithm.GetStringParam(def.Parameters, "operator")
	offset := 0.0
	if o, ok := def.Parameters["offset"]; ok {
		if f, ok := o.(float64); ok {
			offset = f
		}
	}
	return &compareEvalCompiled{paramA: paramA, paramB: paramB, operator: operator, offset: offset}, nil
}

func (e *compareEvalExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *compareEvalExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*compareEvalCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var a = facts.inputs["%s"], b = facts.inputs["%s"];
	if (a === undefined || b === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	var adjusted = b + %g;
	var matched = false;
	switch ("%s") {
		case "gte": matched = a >= adjusted; break;
		case "lte": matched = a <= adjusted; break;
		case "gt": matched = a > adjusted; break;
		case "lt": matched = a < adjusted; break;
		case "eq": matched = Math.abs(a - adjusted) < 1e-10; break;
		case "ne": matched = Math.abs(a - adjusted) >= 1e-10; break;
	}
	return matched
		? { matched: true, code: "COMPARE_EVAL_TRIGGERED", message: "比较触发" }
		: { matched: false, code: "COMPARE_EVAL_NORMAL", message: "比较正常" };
}`, c.paramA, c.paramB, c.offset, c.operator), nil
}
