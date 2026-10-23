package stat

import (
	"fmt"
	"math"

	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm"
)

// ==================== STAT_SLOPE_CHANGE - 斜率变化 ====================

type slopeChangeExecutor struct {
	algorithm.BaseExecutor
}

func NewSlopeChangeExecutor() algorithm.AlgorithmExecutor {
	return &slopeChangeExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmStatSlopeChange,
			"斜率变化",
			"根据两个参数或序列计算斜率，并判断斜率是否在设定范围内",
			"统计类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":      map[string]string{"type": "string", "description": "输入参数键名"},
					"window_size":    map[string]string{"type": "integer", "description": "窗口大小"},
					"slope_threshold": map[string]string{"type": "number", "description": "斜率变化阈值"},
				},
				"required": []string{"input_key", "window_size", "slope_threshold"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号1", Required: true},
				{ParamCode: "K02", Label: "参数代号2", Required: true},
				{ParamCode: "V01", Label: "统计数量", Required: true},
				{ParamCode: "V02", Label: "斜率下限", Required: true},
				{ParamCode: "V03", Label: "斜率上限", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]斜率变化，{K01}：[{slope}]∈[{V02},{V03}]",
				Failure: "[失败]斜率变化，{K01}：[{slope}]∉[{V02},{V03}]",
			},
		),
	}
}

func (e *slopeChangeExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type slopeChangeCompiled struct {
	inputKey       string
	windowSize     int
	slopeThreshold float64
}

func calcSlope(series []algorithm.Value, start, end int) float64 {
	if end-start < 2 {
		return 0
	}
	sumX, sumY, sumXY, sumX2 := 0.0, 0.0, 0.0, 0.0
	n := 0.0
	for i := start; i < end; i++ {
		y, ok := algorithm.ToFloat64(series[i])
		if !ok {
			continue
		}
		x := float64(i - start)
		sumX += x
		sumY += y
		sumXY += x * y
		sumX2 += x * x
		n++
	}
	if n < 2 {
		return 0
	}
	denom := n*sumX2 - sumX*sumX
	if denom == 0 {
		return 0
	}
	return (n*sumXY - sumX*sumY) / denom
}

func (c *slopeChangeCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < c.windowSize*2 {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "数据不足")
	}
	n := len(series)
	slope1 := calcSlope(series, n-c.windowSize*2, n-c.windowSize)
	slope2 := calcSlope(series, n-c.windowSize, n)
	slopeDiff := math.Abs(slope2 - slope1)
	if slopeDiff > c.slopeThreshold {
		return algorithm.SimpleMatchResult("SLOPE_CHANGE_DETECTED",
			fmt.Sprintf("斜率变化 %.4f > %.4f (前: %.4f, 后: %.4f)", slopeDiff, c.slopeThreshold, slope1, slope2))
	}
	return algorithm.NoMatchResult("SLOPE_STABLE", "斜率稳定")
}

func (e *slopeChangeExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	windowSize, _ := algorithm.GetInt64Param(def.Parameters, "window_size")
	slopeThreshold, _ := algorithm.GetFloat64Param(def.Parameters, "slope_threshold")
	return &slopeChangeCompiled{inputKey: inputKey, windowSize: int(windowSize), slopeThreshold: slopeThreshold}, nil
}

func (e *slopeChangeExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *slopeChangeExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*slopeChangeCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	function calcSlope(series, start, end) {
		var sumX = 0, sumY = 0, sumXY = 0, sumX2 = 0, n = 0;
		for (var i = start; i < end; i++) {
			var x = i - start, y = series[i];
			sumX += x; sumY += y; sumXY += x * y; sumX2 += x * x; n++;
		}
		var denom = n * sumX2 - sumX * sumX;
		return denom === 0 ? 0 : (n * sumXY - sumX * sumY) / denom;
	}
	var series = facts.series["%s"];
	if (!series || series.length < %d) return { matched: false, code: "INSUFFICIENT_DATA" };
	var n = series.length;
	var slope1 = calcSlope(series, n - %d, n - %d);
	var slope2 = calcSlope(series, n - %d, n);
	var diff = Math.abs(slope2 - slope1);
	return diff > %g
		? { matched: true, code: "SLOPE_CHANGE_DETECTED", message: "斜率变化" }
		: { matched: false, code: "SLOPE_STABLE", message: "斜率稳定" };
}`, c.inputKey, c.windowSize*2, c.windowSize*2, c.windowSize, c.windowSize, c.slopeThreshold), nil
}

// ==================== STAT_PARAMETER_AGGREGATION - 参数统计 ====================

type parameterAggregationExecutor struct {
	algorithm.BaseExecutor
}

func NewParameterAggregationExecutor() algorithm.AlgorithmExecutor {
	return &parameterAggregationExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmStatParameterAggregation,
			"参数统计",
			"对指定参数进行统计计算，并判断统计结果是否在设定范围内",
			"统计类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":   map[string]string{"type": "string", "description": "输入参数键名"},
					"aggregation": map[string]string{"type": "string", "description": "聚合方式: mean/median/max/min/stddev"},
					"threshold":   map[string]string{"type": "number", "description": "阈值"},
					"operator":    map[string]string{"type": "string", "description": "比较运算符: gte/lte/gt/lt/eq"},
					"window_size": map[string]string{"type": "integer", "description": "窗口大小"},
				},
				"required": []string{"input_key", "aggregation", "threshold", "operator"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "计算类型，支持平均值、标准差、方差", Required: true},
				{ParamCode: "V02", Label: "统计数量", Required: true},
				{ParamCode: "V03", Label: "计算结果下限", Required: true},
				{ParamCode: "V04", Label: "计算结果上限", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]参数统计，{K01}：[{statValue}]∈[{V03},{V04}]",
				Failure: "[失败]参数统计，{K01}：[{statValue}]∉[{V03},{V04}]",
			},
		),
	}
}

func (e *parameterAggregationExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type parameterAggregationCompiled struct {
	inputKey   string
	aggregation string
	threshold  float64
	operator   string
	windowSize int
}

func (c *parameterAggregationCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) == 0 {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "数据不足")
	}
	start := 0
	if c.windowSize > 0 && len(series) > c.windowSize {
		start = len(series) - c.windowSize
	}
	values := make([]float64, 0, len(series)-start)
	for _, v := range series[start:] {
		if f, ok := algorithm.ToFloat64(v); ok {
			values = append(values, f)
		}
	}
	if len(values) == 0 {
		return algorithm.NoMatchResult("NO_VALID_DATA", "无有效数据")
	}

	var aggValue float64
	switch c.aggregation {
	case "mean":
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		aggValue = sum / float64(len(values))
	case "max":
		aggValue = values[0]
		for _, v := range values[1:] {
			if v > aggValue {
				aggValue = v
			}
		}
	case "min":
		aggValue = values[0]
		for _, v := range values[1:] {
			if v < aggValue {
				aggValue = v
			}
		}
	case "stddev":
		mean := 0.0
		for _, v := range values {
			mean += v
		}
		mean /= float64(len(values))
		variance := 0.0
		for _, v := range values {
			d := v - mean
			variance += d * d
		}
		aggValue = math.Sqrt(variance / float64(len(values)))
	default:
		return algorithm.NoMatchResult("INVALID_AGGREGATION", "无效的聚合方式")
	}

	matched := false
	switch c.operator {
	case "gte":
		matched = aggValue >= c.threshold
	case "lte":
		matched = aggValue <= c.threshold
	case "gt":
		matched = aggValue > c.threshold
	case "lt":
		matched = aggValue < c.threshold
	case "eq":
		matched = math.Abs(aggValue-c.threshold) < 1e-10
	}

	if matched {
		return algorithm.SimpleMatchResult("PARAM_AGGREGATION_TRIGGERED",
			fmt.Sprintf("%s=%.4f %s %.4f", c.aggregation, aggValue, c.operator, c.threshold))
	}
	return algorithm.NoMatchResult("PARAM_AGGREGATION_NORMAL", "统计聚合正常")
}

func (e *parameterAggregationExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	aggregation, _ := algorithm.GetStringParam(def.Parameters, "aggregation")
	threshold, _ := algorithm.GetFloat64Param(def.Parameters, "threshold")
	operator, _ := algorithm.GetStringParam(def.Parameters, "operator")
	windowSize := 0
	if ws, ok := def.Parameters["window_size"]; ok {
		if f, ok := ws.(float64); ok {
			windowSize = int(f)
		}
	}
	return &parameterAggregationCompiled{
		inputKey: inputKey, aggregation: aggregation, threshold: threshold,
		operator: operator, windowSize: windowSize,
	}, nil
}

func (e *parameterAggregationExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *parameterAggregationExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*parameterAggregationCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length === 0) return { matched: false, code: "INSUFFICIENT_DATA" };
	var values = series.map(Number).filter(v => !isNaN(v));
	if (values.length === 0) return { matched: false, code: "NO_VALID_DATA" };
	var aggValue;
	switch ("%s") {
		case "mean": aggValue = values.reduce((a,b)=>a+b,0)/values.length; break;
		case "max": aggValue = Math.max(...values); break;
		case "min": aggValue = Math.min(...values); break;
		default: return { matched: false, code: "INVALID_AGGREGATION" };
	}
	var matched = false;
	switch ("%s") {
		case "gte": matched = aggValue >= %g; break;
		case "lte": matched = aggValue <= %g; break;
		case "gt": matched = aggValue > %g; break;
		case "lt": matched = aggValue < %g; break;
	}
	return matched
		? { matched: true, code: "PARAM_AGGREGATION_TRIGGERED", message: "统计聚合触发" }
		: { matched: false, code: "PARAM_AGGREGATION_NORMAL", message: "统计正常" };
}`, c.inputKey, c.aggregation, c.operator, c.threshold, c.threshold, c.threshold, c.threshold), nil
}
