package trend

import (
	"fmt"

	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm"
)

// ==================== TREND_INCREASING - 递增趋势 ====================

type increasingExecutor struct {
	algorithm.BaseExecutor
}

func NewIncreasingExecutor() algorithm.AlgorithmExecutor {
	return &increasingExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmTrendIncreasing,
			"递增趋势",
			"判断指定参数是否保持递增趋势",
			"趋势类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":   map[string]string{"type": "string", "description": "输入参数键名"},
					"window_size": map[string]string{"type": "integer", "description": "检测窗口大小"},
					"min_slope":   map[string]string{"type": "number", "description": "最小斜率"},
				},
				"required": []string{"input_key", "window_size"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "",
				Failure: "[失败]递增，{K01}:[{previousValue}->{currentValue}]",
			},
		),
	}
}

func (e *increasingExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type increasingCompiled struct {
	inputKey   string
	windowSize int
	minSlope   float64
}

func (c *increasingCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < c.windowSize {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "数据不足")
	}
	start := len(series) - c.windowSize
	for i := start + 1; i < len(series); i++ {
		prev, ok1 := algorithm.ToFloat64(series[i-1])
		curr, ok2 := algorithm.ToFloat64(series[i])
		if !ok1 || !ok2 || curr <= prev {
			return algorithm.NoMatchResult("TREND_NOT_INCREASING", "不满足递增趋势")
		}
	}
	// 计算斜率
	first, _ := algorithm.ToFloat64(series[start])
	last, _ := algorithm.ToFloat64(series[len(series)-1])
	slope := (last - first) / float64(c.windowSize-1)
	if c.minSlope > 0 && slope < c.minSlope {
		return algorithm.NoMatchResult("SLOPE_TOO_LOW", fmt.Sprintf("斜率 %.4f < %.4f", slope, c.minSlope))
	}
	return algorithm.SimpleMatchResult("TREND_INCREASING_DETECTED",
		fmt.Sprintf("检测到递增趋势，斜率: %.4f", slope))
}

func (e *increasingExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	windowSize, _ := algorithm.GetInt64Param(def.Parameters, "window_size")
	if windowSize == 0 {
		windowSize = 2
	}
	minSlope := 0.0
	if s, ok := def.Parameters["min_slope"]; ok {
		if f, ok := s.(float64); ok {
			minSlope = f
		}
	}
	return &increasingCompiled{inputKey: inputKey, windowSize: int(windowSize), minSlope: minSlope}, nil
}

func (e *increasingExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *increasingExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*increasingCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < %d) return { matched: false, code: "INSUFFICIENT_DATA" };
	var start = series.length - %d;
	for (var i = start + 1; i < series.length; i++) {
		if (series[i] <= series[i-1]) return { matched: false, code: "TREND_NOT_INCREASING" };
	}
	var slope = (series[series.length-1] - series[start]) / %d;
	return { matched: true, code: "TREND_INCREASING_DETECTED", message: "递增趋势", details: { slope: slope } };
}`, c.inputKey, c.windowSize, c.windowSize, c.windowSize-1), nil
}

// ==================== TREND_DECREASING - 递减趋势 ====================

type decreasingExecutor struct {
	algorithm.BaseExecutor
}

func NewDecreasingExecutor() algorithm.AlgorithmExecutor {
	return &decreasingExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmTrendDecreasing,
			"递减趋势",
			"判断指定参数是否保持递减趋势",
			"趋势类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":   map[string]string{"type": "string", "description": "输入参数键名"},
					"window_size": map[string]string{"type": "integer", "description": "检测窗口大小"},
					"min_slope":   map[string]string{"type": "number", "description": "最小下降斜率(绝对值)"},
				},
				"required": []string{"input_key", "window_size"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "",
				Failure: "[失败]递减，{K01}:[{previousValue}->{currentValue}]",
			},
		),
	}
}

func (e *decreasingExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type decreasingCompiled struct {
	inputKey   string
	windowSize int
	minSlope   float64
}

func (c *decreasingCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < c.windowSize {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "数据不足")
	}
	start := len(series) - c.windowSize
	for i := start + 1; i < len(series); i++ {
		prev, ok1 := algorithm.ToFloat64(series[i-1])
		curr, ok2 := algorithm.ToFloat64(series[i])
		if !ok1 || !ok2 || curr >= prev {
			return algorithm.NoMatchResult("TREND_NOT_DECREASING", "不满足递减趋势")
		}
	}
	first, _ := algorithm.ToFloat64(series[start])
	last, _ := algorithm.ToFloat64(series[len(series)-1])
	slope := (last - first) / float64(c.windowSize-1)
	if c.minSlope > 0 && -slope < c.minSlope {
		return algorithm.NoMatchResult("SLOPE_TOO_LOW", "下降斜率不足")
	}
	return algorithm.SimpleMatchResult("TREND_DECREASING_DETECTED",
		fmt.Sprintf("检测到递减趋势，斜率: %.4f", slope))
}

func (e *decreasingExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	windowSize, _ := algorithm.GetInt64Param(def.Parameters, "window_size")
	if windowSize == 0 {
		windowSize = 2
	}
	minSlope := 0.0
	if s, ok := def.Parameters["min_slope"]; ok {
		if f, ok := s.(float64); ok {
			minSlope = f
		}
	}
	return &decreasingCompiled{inputKey: inputKey, windowSize: int(windowSize), minSlope: minSlope}, nil
}

func (e *decreasingExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *decreasingExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*decreasingCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < %d) return { matched: false, code: "INSUFFICIENT_DATA" };
	var start = series.length - %d;
	for (var i = start + 1; i < series.length; i++) {
		if (series[i] >= series[i-1]) return { matched: false, code: "TREND_NOT_DECREASING" };
	}
	return { matched: true, code: "TREND_DECREASING_DETECTED", message: "递减趋势" };
}`, c.inputKey, c.windowSize, c.windowSize), nil
}

// ==================== TREND_UNCHANGED - 趋势不变 ====================

type unchangedExecutor struct {
	algorithm.BaseExecutor
}

func NewUnchangedExecutor() algorithm.AlgorithmExecutor {
	return &unchangedExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmTrendUnchanged,
			"趋势不变",
			"判断指定参数是否保持不变",
			"趋势类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":   map[string]string{"type": "string", "description": "输入参数键名"},
					"window_size": map[string]string{"type": "integer", "description": "检测窗口大小"},
					"tolerance":   map[string]string{"type": "number", "description": "容差"},
				},
				"required": []string{"input_key", "window_size"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "",
				Failure: "[失败]不变，{K01}:[{previousValue}->{currentValue}]",
			},
		),
	}
}

func (e *unchangedExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type unchangedCompiled struct {
	inputKey   string
	windowSize int
	tolerance  float64
}

func (c *unchangedCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < c.windowSize {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "数据不足")
	}
	start := len(series) - c.windowSize
	first, ok := algorithm.ToFloat64(series[start])
	if !ok {
		return algorithm.NoMatchResult("INVALID_TYPE", "数据类型无效")
	}
	for i := start + 1; i < len(series); i++ {
		curr, ok := algorithm.ToFloat64(series[i])
		if !ok {
			continue
		}
		diff := curr - first
		if diff < 0 {
			diff = -diff
		}
		if diff > c.tolerance {
			return algorithm.NoMatchResult("TREND_CHANGED", "趋势发生变化")
		}
	}
	return algorithm.SimpleMatchResult("TREND_UNCHANGED_DETECTED",
		fmt.Sprintf("参数在窗口内保持不变(容差 %.4f)", c.tolerance))
}

func (e *unchangedExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	windowSize, _ := algorithm.GetInt64Param(def.Parameters, "window_size")
	if windowSize == 0 {
		windowSize = 2
	}
	tolerance := 0.0
	if t, ok := def.Parameters["tolerance"]; ok {
		if f, ok := t.(float64); ok {
			tolerance = f
		}
	}
	return &unchangedCompiled{inputKey: inputKey, windowSize: int(windowSize), tolerance: tolerance}, nil
}

func (e *unchangedExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *unchangedExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*unchangedCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < %d) return { matched: false, code: "INSUFFICIENT_DATA" };
	var start = series.length - %d;
	var first = series[start];
	for (var i = start + 1; i < series.length; i++) {
		if (Math.abs(series[i] - first) > %g) return { matched: false, code: "TREND_CHANGED" };
	}
	return { matched: true, code: "TREND_UNCHANGED_DETECTED", message: "趋势不变" };
}`, c.inputKey, c.windowSize, c.windowSize, c.tolerance), nil
}
