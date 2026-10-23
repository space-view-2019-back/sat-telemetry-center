package change

import (
	"fmt"

	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm"
)

// ==================== CHANGE_DELTA - 变化量 ====================

type deltaExecutor struct {
	algorithm.BaseExecutor
}

func NewDeltaExecutor() algorithm.AlgorithmExecutor {
	return &deltaExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmChangeDelta,
			"变化量",
			"判断参数变化量是否位于配置范围内",
			"变化类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":       map[string]string{"type": "string", "description": "输入参数键名"},
					"threshold":       map[string]string{"type": "number", "description": "变化量阈值"},
					"direction":       map[string]string{"type": "string", "description": "方向: any/positive/negative"},
					"window_size":     map[string]string{"type": "integer", "description": "滑动窗口大小"},
				},
				"required": []string{"input_key", "threshold"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "变化量下限", Required: true},
				{ParamCode: "V02", Label: "变化量上限", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]变化量，{K01}:[{previousValue}->{currentValue}]∈[{V01},{V02}]",
				Failure: "[失败]变化量，{K01}:[{previousValue}->{currentValue}]∉[{V01},{V02}]",
			},
		),
	}
}

func (e *deltaExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type deltaCompiled struct {
	inputKey   string
	threshold  float64
	direction  string
	windowSize int
}

func (c *deltaCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < 2 {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "数据不足")
	}
	start := 0
	if c.windowSize > 0 && len(series) > c.windowSize {
		start = len(series) - c.windowSize
	}
	for i := start + 1; i < len(series); i++ {
		prev, ok1 := algorithm.ToFloat64(series[i-1])
		curr, ok2 := algorithm.ToFloat64(series[i])
		if !ok1 || !ok2 {
			continue
		}
		delta := curr - prev
		switch c.direction {
		case "positive":
			if delta > c.threshold {
				return algorithm.SimpleMatchResult("CHANGE_DELTA_TRIGGERED",
					fmt.Sprintf("正向变化量 %.2f > %.2f", delta, c.threshold))
			}
		case "negative":
			if -delta > c.threshold {
				return algorithm.SimpleMatchResult("CHANGE_DELTA_TRIGGERED",
					fmt.Sprintf("负向变化量 %.2f > %.2f", -delta, c.threshold))
			}
		default:
			absDelta := delta
			if absDelta < 0 {
				absDelta = -absDelta
			}
			if absDelta > c.threshold {
				return algorithm.SimpleMatchResult("CHANGE_DELTA_TRIGGERED",
					fmt.Sprintf("变化量 %.2f > %.2f", absDelta, c.threshold))
			}
		}
	}
	return algorithm.NoMatchResult("CHANGE_DELTA_NORMAL", "变化量正常")
}

func (e *deltaExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	threshold, _ := algorithm.GetFloat64Param(def.Parameters, "threshold")
	direction, _ := algorithm.GetStringParam(def.Parameters, "direction")
	if direction == "" {
		direction = "any"
	}
	windowSize := 0
	if ws, ok := def.Parameters["window_size"]; ok {
		if f, ok := ws.(float64); ok {
			windowSize = int(f)
		}
	}
	return &deltaCompiled{inputKey: inputKey, threshold: threshold, direction: direction, windowSize: windowSize}, nil
}

func (e *deltaExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *deltaExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*deltaCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < 2) return { matched: false, code: "INSUFFICIENT_DATA" };
	for (var i = 1; i < series.length; i++) {
		var delta = series[i] - series[i-1];
		var absDelta = Math.abs(delta);
		if (absDelta > %g) return { matched: true, code: "CHANGE_DELTA_TRIGGERED", message: "变化量触发" };
	}
	return { matched: false, code: "CHANGE_DELTA_NORMAL", message: "变化量正常" };
}`, c.inputKey, c.threshold), nil
}

// ==================== CHANGE_DIGITAL_VALUE - 数字量变化 ====================

type digitalValueExecutor struct {
	algorithm.BaseExecutor
}

func NewDigitalValueExecutor() algorithm.AlgorithmExecutor {
	return &digitalValueExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmChangeDigitalValue,
			"数字量变化",
			"判断数字量参数是否发生变化",
			"变化类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":    map[string]string{"type": "string", "description": "输入参数键名"},
					"target_value": map[string]interface{}{"description": "目标变化值（可选）"},
				},
				"required": []string{"input_key"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "",
				Failure: "[失败]数字量变化，{K01}:[{previousValue}->{currentValue}]",
			},
		),
	}
}

func (e *digitalValueExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type digitalValueCompiled struct {
	inputKey    string
	hasTarget   bool
	targetValue interface{}
}

func (c *digitalValueCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < 2 {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "数据不足")
	}
	last := series[len(series)-1]
	prev := series[len(series)-2]
	if last.Value == prev.Value {
		return algorithm.NoMatchResult("DIGITAL_VALUE_UNCHANGED", "数字量未变化")
	}
	if c.hasTarget && last.Value != c.targetValue {
		return algorithm.NoMatchResult("DIGITAL_VALUE_NOT_TARGET", "数字量变化但非目标值")
	}
	return algorithm.SimpleMatchResult("DIGITAL_VALUE_CHANGED",
		fmt.Sprintf("数字量发生变化: %v -> %v", prev.Value, last.Value))
}

func (e *digitalValueExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	targetValue, hasTarget := def.Parameters["target_value"]
	return &digitalValueCompiled{inputKey: inputKey, hasTarget: hasTarget, targetValue: targetValue}, nil
}

func (e *digitalValueExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *digitalValueExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*digitalValueCompiled)
	targetJS := "undefined"
	if c.hasTarget {
		targetJS = fmt.Sprintf("%v", c.targetValue)
	}
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < 2) return { matched: false, code: "INSUFFICIENT_DATA" };
	var last = series[series.length - 1];
	var prev = series[series.length - 2];
	if (last === prev) return { matched: false, code: "DIGITAL_VALUE_UNCHANGED" };
	%s
	return { matched: true, code: "DIGITAL_VALUE_CHANGED", message: "数字量变化" };
}`, c.inputKey, func() string {
		if c.hasTarget {
			return fmt.Sprintf(`if (last !== %s) return { matched: false, code: "DIGITAL_VALUE_NOT_TARGET" };`, targetJS)
		}
		return ""
	}()), nil
}

// ==================== CHANGE_CYCLIC - 循环变化 ====================

type cyclicExecutor struct {
	algorithm.BaseExecutor
}

func NewCyclicExecutor() algorithm.AlgorithmExecutor {
	return &cyclicExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmChangeCyclic,
			"循环变化",
			"判断参数值是否按配置的状态区间发生循环变化",
			"变化类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":   map[string]string{"type": "string", "description": "输入参数键名"},
					"cycle_length": map[string]string{"type": "integer", "description": "循环周期长度"},
					"tolerance":   map[string]string{"type": "number", "description": "容差"},
				},
				"required": []string{"input_key", "cycle_length"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01~V19", Label: "状态配置，每个代表一种状态，格式为 最小值,最大值/状态名称；最多支持 19 个状态", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]循环变化，{K01}:[{previousValue}->{currentValue}]",
				Failure: "[失败]循环变化，{K01}:[{previousValue}->{currentValue}]",
			},
		),
	}
}

func (e *cyclicExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type cyclicCompiled struct {
	inputKey   string
	cycleLength int
	tolerance  float64
}

func (c *cyclicCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < c.cycleLength*2 {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "数据不足以检测循环")
	}
	// 比较相邻两个周期的数据
	n := len(series)
	for i := 0; i < c.cycleLength; i++ {
		v1, ok1 := algorithm.ToFloat64(series[n-c.cycleLength*2+i])
		v2, ok2 := algorithm.ToFloat64(series[n-c.cycleLength+i])
		if !ok1 || !ok2 {
			continue
		}
		diff := v1 - v2
		if diff < 0 {
			diff = -diff
		}
		if diff > c.tolerance {
			return algorithm.NoMatchResult("CYCLIC_PATTERN_BROKEN", "循环模式被打破")
		}
	}
	return algorithm.SimpleMatchResult("CYCLIC_PATTERN_DETECTED", "检测到循环模式")
}

func (e *cyclicExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	cycleLength, _ := algorithm.GetInt64Param(def.Parameters, "cycle_length")
	tolerance := 0.0
	if t, ok := def.Parameters["tolerance"]; ok {
		if f, ok := t.(float64); ok {
			tolerance = f
		}
	}
	return &cyclicCompiled{inputKey: inputKey, cycleLength: int(cycleLength), tolerance: tolerance}, nil
}

func (e *cyclicExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *cyclicExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*cyclicCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < %d) return { matched: false, code: "INSUFFICIENT_DATA" };
	var n = series.length;
	for (var i = 0; i < %d; i++) {
		if (Math.abs(series[n - %d + i] - series[n - %d + i]) > %g) {
			return { matched: false, code: "CYCLIC_PATTERN_BROKEN" };
		}
	}
	return { matched: true, code: "CYCLIC_PATTERN_DETECTED", message: "循环模式" };
}`, c.inputKey, c.cycleLength*2, c.cycleLength, c.cycleLength*2, c.cycleLength, c.tolerance), nil
}

// ==================== CHANGE_PACKET_STOP - 包停止 ====================

type packetStopExecutor struct {
	algorithm.BaseExecutor
}

func NewPacketStopExecutor() algorithm.AlgorithmExecutor {
	return &packetStopExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmChangePacketStop,
			"包停止",
			"判断指定包识别ID对应的数据包是否超过配置时间未更新",
			"变化类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"timestamp_key": map[string]string{"type": "string", "description": "时间戳键名"},
					"max_idle_ms":   map[string]string{"type": "number", "description": "最大空闲时间(毫秒)"},
				},
				"required": []string{"timestamp_key", "max_idle_ms"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "V01", Label: "包识别ID，十六进制", Required: true},
				{ParamCode: "V02", Label: "超时时间", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "",
				Failure: "[失败]包停止，{V01}包超[{V02}]未更新",
			},
		),
	}
}

func (e *packetStopExecutor) Validate(def algorithm.RuleDefinition) error {
	// 包停止使用 V01 包识别ID, V02 超时时间
	if _, err := algorithm.RequireAnyParam(def.Parameters, "V01", "timestamp_key"); err != nil {
		return err
	}
	return nil
}

type packetStopCompiled struct {
	timestampKey string
	maxIdleMs    float64
}

func (c *packetStopCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.timestampKey]
	if !ok || len(series) < 2 {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "时间戳数据不足")
	}
	last := series[len(series)-1]
	lastTime, ok := algorithm.ToFloat64(last)
	if !ok {
		return algorithm.NoMatchResult("INVALID_TYPE", "时间戳类型无效")
	}
	currentTime := float64(facts.Timestamp)
	if currentTime == 0 {
		currentTime = float64(len(series)) // fallback
	}
	idle := currentTime - lastTime
	if idle > c.maxIdleMs {
		return algorithm.SimpleMatchResult("PACKET_STOP_DETECTED",
			fmt.Sprintf("包已停止更新 %.0fms", idle))
	}
	return algorithm.NoMatchResult("PACKET_ACTIVE", "包仍在更新")
}

func (e *packetStopExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	timestampKey, _ := algorithm.GetStringParam(def.Parameters, "timestamp_key")
	maxIdleMs, _ := algorithm.GetFloat64Param(def.Parameters, "max_idle_ms")
	return &packetStopCompiled{timestampKey: timestampKey, maxIdleMs: maxIdleMs}, nil
}

func (e *packetStopExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *packetStopExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*packetStopCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < 2) return { matched: false, code: "INSUFFICIENT_DATA" };
	var lastTime = series[series.length - 1];
	var idle = facts.timestamp - lastTime;
	return idle > %g
		? { matched: true, code: "PACKET_STOP_DETECTED", message: "包停止" }
		: { matched: false, code: "PACKET_ACTIVE", message: "包活跃" };
}`, c.timestampKey, c.maxIdleMs), nil
}
