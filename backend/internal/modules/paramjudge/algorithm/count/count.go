package count

import (
	"fmt"

	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm"
)

// ==================== COUNT_MOD_ADD - 计数模加 ====================

type modAddExecutor struct {
	algorithm.BaseExecutor
}

func NewModAddExecutor() algorithm.AlgorithmExecutor {
	return &modAddExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmCountModAdd,
			"计数模加",
			"判断参数值是否按指定步长在指定范围内循环累加",
			"计数类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":  map[string]string{"type": "string", "description": "输入参数键名"},
					"modulus":    map[string]string{"type": "number", "description": "模数"},
					"threshold":  map[string]string{"type": "number", "description": "触发阈值"},
				},
				"required": []string{"input_key", "modulus", "threshold"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "步长", Required: true},
				{ParamCode: "V02", Label: "范围下限值", Required: true},
				{ParamCode: "V03", Label: "范围上限值", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]模加，{K01}:[{previousValue}->{currentValue}]",
				Failure: "[失败]模加，{K01}:[{previousValue}->{currentValue}]",
			},
		),
	}
}

func (e *modAddExecutor) Validate(def algorithm.RuleDefinition) error {
	// 支持 K/V 参数 (K01) 或旧风格 (input_key)
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	// 支持 V01 或旧风格 modulus
	if _, err := algorithm.RequireAnyParam(def.Parameters, "V01", "modulus"); err != nil {
		return err
	}
	return nil
}

type modAddCompiled struct {
	inputKey  string
	modulus   float64
	threshold float64
}

func (c *modAddCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	v, ok := algorithm.GetInputValue(facts, c.inputKey)
	if !ok {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", fmt.Sprintf("输入参数 %s 不存在", c.inputKey))
	}
	val, ok := algorithm.ToFloat64(v)
	if !ok {
		return algorithm.NoMatchResult("INVALID_TYPE", "输入值类型无效")
	}
	modResult := val - float64(int64(val/c.modulus))*c.modulus
	if modResult >= c.threshold {
		return algorithm.SimpleMatchResult("COUNT_MOD_ADD_TRIGGERED",
			fmt.Sprintf("模加结果 %.2f >= 阈值 %.2f", modResult, c.threshold))
	}
	return algorithm.NoMatchResult("COUNT_MOD_ADD_NORMAL", "模加结果未达到阈值")
}

func (e *modAddExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	modulus, _ := algorithm.GetFloat64Param(def.Parameters, "modulus")
	threshold, _ := algorithm.GetFloat64Param(def.Parameters, "threshold")
	return &modAddCompiled{inputKey: inputKey, modulus: modulus, threshold: threshold}, nil
}

func (e *modAddExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *modAddExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*modAddCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var val = facts.inputs["%s"];
	if (val === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	var modResult = val %% %g;
	return modResult >= %g
		? { matched: true, code: "COUNT_MOD_ADD_TRIGGERED", message: "模加触发" }
		: { matched: false, code: "COUNT_MOD_ADD_NORMAL", message: "模加正常" };
}`, c.inputKey, c.modulus, c.threshold), nil
}

// ==================== COUNT_FRAME_INTERRUPT - 帧中断 ====================

type frameInterruptExecutor struct {
	algorithm.BaseExecutor
}

func NewFrameInterruptExecutor() algorithm.AlgorithmExecutor {
	return &frameInterruptExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmCountFrameInterrupt,
			"帧中断",
			"根据帧计数判断是否发生帧计数中断",
			"计数类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":       map[string]string{"type": "string", "description": "帧计数输入键名"},
					"max_gap":         map[string]string{"type": "number", "description": "最大允许间隔"},
					"interrupt_count": map[string]string{"type": "integer", "description": "中断计数阈值"},
				},
				"required": []string{"input_key", "max_gap"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "V01", Label: "固定为 DRAW_31", Required: true},
				{ParamCode: "V02", Label: "范围下限值", Required: true},
				{ParamCode: "V03", Label: "范围上限值", Required: true},
				{ParamCode: "V04", Label: "帧位置偏移", Required: true},
				{ParamCode: "V05", Label: "帧计数占字节长度", Required: true},
				{ParamCode: "V06", Label: "高低字节交换，0 表示不交换", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "",
				Failure: "[失败]帧计数中断，帧计数:[{previousFrameNo}->{currentFrameNo}]",
			},
		),
	}
}

func (e *frameInterruptExecutor) Validate(def algorithm.RuleDefinition) error {
	// 帧中断使用 V01-V06 固定配置，无 K 参数
	if _, err := algorithm.RequireAnyParam(def.Parameters, "V01", "input_key"); err != nil {
		return err
	}
	return nil
}

type frameInterruptCompiled struct {
	inputKey       string
	maxGap         float64
	interruptCount int64
}

func (c *frameInterruptCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < 2 {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "帧数据不足")
	}
	interrupts := 0
	for i := 1; i < len(series); i++ {
		prev, ok1 := algorithm.ToFloat64(series[i-1])
		curr, ok2 := algorithm.ToFloat64(series[i])
		if ok1 && ok2 && curr-prev > c.maxGap {
			interrupts++
		}
	}
	if interrupts >= int(c.interruptCount) {
		return algorithm.SimpleMatchResult("FRAME_INTERRUPT_DETECTED",
			fmt.Sprintf("检测到 %d 次帧中断", interrupts))
	}
	return algorithm.NoMatchResult("FRAME_NORMAL", "帧计数正常")
}

func (e *frameInterruptExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	maxGap, _ := algorithm.GetFloat64Param(def.Parameters, "max_gap")
	interruptCount, _ := algorithm.GetInt64Param(def.Parameters, "interrupt_count")
	if interruptCount == 0 {
		interruptCount = 1
	}
	return &frameInterruptCompiled{inputKey: inputKey, maxGap: maxGap, interruptCount: interruptCount}, nil
}

func (e *frameInterruptExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *frameInterruptExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*frameInterruptCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < 2) return { matched: false, code: "INSUFFICIENT_DATA" };
	var interrupts = 0;
	for (var i = 1; i < series.length; i++) {
		if (series[i] - series[i-1] > %g) interrupts++;
	}
	return interrupts >= %d
		? { matched: true, code: "FRAME_INTERRUPT_DETECTED", message: "帧中断检测" }
		: { matched: false, code: "FRAME_NORMAL", message: "帧正常" };
}`, c.inputKey, c.maxGap, c.interruptCount), nil
}

// ==================== COUNT_PACKET_INTERRUPT - 包中断 ====================

type packetInterruptExecutor struct {
	algorithm.BaseExecutor
}

func NewPacketInterruptExecutor() algorithm.AlgorithmExecutor {
	return &packetInterruptExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmCountPacketInterrupt,
			"包中断",
			"根据包识别ID对应的包计数或包序号判断是否发生包中断",
			"计数类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":   map[string]string{"type": "string", "description": "包序号输入键名"},
					"max_gap":     map[string]string{"type": "number", "description": "最大允许间隔"},
					"window_size": map[string]string{"type": "integer", "description": "检测窗口大小"},
				},
				"required": []string{"input_key", "max_gap"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "V01", Label: "包识别ID，十六进制", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "",
				Failure: "[失败]帧计数中断，{V01}:[{previousPacketNo}->{currentPacketNo}]",
			},
		),
	}
}

func (e *packetInterruptExecutor) Validate(def algorithm.RuleDefinition) error {
	// 包中断使用 V01 包识别ID
	if _, err := algorithm.RequireAnyParam(def.Parameters, "V01", "input_key"); err != nil {
		return err
	}
	return nil
}

type packetInterruptCompiled struct {
	inputKey   string
	maxGap     float64
	windowSize int64
}

func (c *packetInterruptCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < 2 {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "包序号数据不足")
	}
	windowStart := 0
	if c.windowSize > 0 && int64(len(series)) > c.windowSize {
		windowStart = len(series) - int(c.windowSize)
	}
	interrupts := 0
	for i := windowStart + 1; i < len(series); i++ {
		prev, ok1 := algorithm.ToFloat64(series[i-1])
		curr, ok2 := algorithm.ToFloat64(series[i])
		if ok1 && ok2 && (curr-prev > c.maxGap || curr < prev) {
			interrupts++
		}
	}
	if interrupts > 0 {
		return algorithm.SimpleMatchResult("PACKET_INTERRUPT_DETECTED",
			fmt.Sprintf("检测到 %d 次包中断", interrupts))
	}
	return algorithm.NoMatchResult("PACKET_NORMAL", "包序号正常")
}

func (e *packetInterruptExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	maxGap, _ := algorithm.GetFloat64Param(def.Parameters, "max_gap")
	windowSize, _ := algorithm.GetInt64Param(def.Parameters, "window_size")
	return &packetInterruptCompiled{inputKey: inputKey, maxGap: maxGap, windowSize: windowSize}, nil
}

func (e *packetInterruptExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *packetInterruptExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*packetInterruptCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < 2) return { matched: false, code: "INSUFFICIENT_DATA" };
	var interrupts = 0;
	for (var i = 1; i < series.length; i++) {
		if (series[i] - series[i-1] > %g || series[i] < series[i-1]) interrupts++;
	}
	return interrupts > 0
		? { matched: true, code: "PACKET_INTERRUPT_DETECTED", message: "包中断检测" }
		: { matched: false, code: "PACKET_NORMAL", message: "包正常" };
}`, c.inputKey, c.maxGap), nil
}

// ==================== COUNT_ACCUMULATED_INTERRUPT - 累加值中断 ====================

type accumulatedInterruptExecutor struct {
	algorithm.BaseExecutor
}

func NewAccumulatedInterruptExecutor() algorithm.AlgorithmExecutor {
	return &accumulatedInterruptExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmCountAccumulatedInterrupt,
			"累加值中断",
			"判断累加值是否按指定步长变化，若不符合则认为累加值中断",
			"计数类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":     map[string]string{"type": "string", "description": "累加值输入键名"},
					"max_increment": map[string]string{"type": "number", "description": "单次最大增量"},
					"reset_value":   map[string]string{"type": "number", "description": "重置值（可选）"},
				},
				"required": []string{"input_key", "max_increment"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "步长", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "",
				Failure: "[失败]累加值中断，{K01}:[{previousValue}->{currentValue}]",
			},
		),
	}
}

func (e *accumulatedInterruptExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type accumulatedInterruptCompiled struct {
	inputKey     string
	maxIncrement float64
	resetValue   float64
	hasReset     bool
}

func (c *accumulatedInterruptCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	series, ok := facts.Series[c.inputKey]
	if !ok || len(series) < 2 {
		return algorithm.NoMatchResult("INSUFFICIENT_DATA", "累加值数据不足")
	}
	for i := 1; i < len(series); i++ {
		prev, ok1 := algorithm.ToFloat64(series[i-1])
		curr, ok2 := algorithm.ToFloat64(series[i])
		if !ok1 || !ok2 {
			continue
		}
		increment := curr - prev
		// 如果有重置值且当前值接近重置值，跳过
		if c.hasReset && curr == c.resetValue {
			continue
		}
		if increment > c.maxIncrement {
			return algorithm.SimpleMatchResult("ACCUMULATED_INTERRUPT_DETECTED",
				fmt.Sprintf("累加值异常跳变 %.2f > %.2f", increment, c.maxIncrement))
		}
	}
	return algorithm.NoMatchResult("ACCUMULATED_NORMAL", "累加值正常")
}

func (e *accumulatedInterruptExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	maxIncrement, _ := algorithm.GetFloat64Param(def.Parameters, "max_increment")
	resetValue, _ := algorithm.GetFloat64Param(def.Parameters, "reset_value")
	_, hasReset := def.Parameters["reset_value"]
	return &accumulatedInterruptCompiled{inputKey: inputKey, maxIncrement: maxIncrement, resetValue: resetValue, hasReset: hasReset}, nil
}

func (e *accumulatedInterruptExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *accumulatedInterruptExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*accumulatedInterruptCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var series = facts.series["%s"];
	if (!series || series.length < 2) return { matched: false, code: "INSUFFICIENT_DATA" };
	for (var i = 1; i < series.length; i++) {
		var increment = series[i] - series[i-1];
		if (increment > %g) return { matched: true, code: "ACCUMULATED_INTERRUPT_DETECTED", message: "累加中断" };
	}
	return { matched: false, code: "ACCUMULATED_NORMAL", message: "累加正常" };
}`, c.inputKey, c.maxIncrement), nil
}

// ==================== COUNT_SECOND_PULSE - 秒脉冲 ====================

type secondPulseExecutor struct {
	algorithm.BaseExecutor
}

func NewSecondPulseExecutor() algorithm.AlgorithmExecutor {
	return &secondPulseExecutor{
		BaseExecutor: algorithm.NewBaseExecutorWithKV(
			algorithm.AlgorithmCountSecondPulse,
			"秒脉冲",
			"判断指定参数是否按秒脉冲要求变化，并统计脉冲个数或错误索引",
			"计数类",
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"input_key":    map[string]string{"type": "string", "description": "秒脉冲输入键名"},
					"expected_bps": map[string]string{"type": "number", "description": "期望每秒脉冲数"},
					"tolerance":    map[string]string{"type": "number", "description": "容差百分比"},
				},
				"required": []string{"input_key", "expected_bps", "tolerance"},
			},
			[]algorithm.KVParamMapping{
				{ParamCode: "K01", Label: "参数代号", Required: true},
				{ParamCode: "V01", Label: "脉冲个数", Required: true},
			},
			&algorithm.OutputFormat{
				Success: "[成功]秒脉冲，{K01}[{previousValue}->{currentValue}][{count}](计数次数)",
				Failure: "[失败]秒脉冲，{K01}:[{previousValue}->{currentValue}][{errorIndex}](出错索引值)",
			},
		),
	}
}

func (e *secondPulseExecutor) Validate(def algorithm.RuleDefinition) error {
	if _, err := algorithm.RequireAnyParam(def.Parameters, "K01", "input_key"); err != nil {
		return err
	}
	return nil
}

type secondPulseCompiled struct {
	inputKey   string
	expectedBPS float64
	tolerance  float64
}

func (c *secondPulseCompiled) Execute(facts *algorithm.Facts) algorithm.EvalResult {
	v, ok := algorithm.GetInputValue(facts, c.inputKey)
	if !ok {
		return algorithm.NoMatchResult("INPUT_NOT_FOUND", "秒脉冲输入不存在")
	}
	val, ok := algorithm.ToFloat64(v)
	if !ok {
		return algorithm.NoMatchResult("INVALID_TYPE", "输入值类型无效")
	}
	diff := val - c.expectedBPS
	if diff < 0 {
		diff = -diff
	}
	allowed := c.expectedBPS * c.tolerance / 100
	if diff > allowed {
		return algorithm.SimpleMatchResult("SECOND_PULSE_ABNORMAL",
			fmt.Sprintf("秒脉冲 %.2f 偏离期望值 %.2f 超过容差 %.2f%%", val, c.expectedBPS, c.tolerance))
	}
	return algorithm.NoMatchResult("SECOND_PULSE_NORMAL", "秒脉冲正常")
}

func (e *secondPulseExecutor) Compile(def algorithm.RuleDefinition, slots *algorithm.SlotTable) (algorithm.CompiledAlgorithm, error) {
	inputKey := algorithm.ResolveInputKey(def.Parameters)
	expectedBPS, _ := algorithm.GetFloat64Param(def.Parameters, "expected_bps")
	tolerance, _ := algorithm.GetFloat64Param(def.Parameters, "tolerance")
	return &secondPulseCompiled{inputKey: inputKey, expectedBPS: expectedBPS, tolerance: tolerance}, nil
}

func (e *secondPulseExecutor) Evaluate(compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts) algorithm.EvalResult {
	return compiled.Execute(facts)
}

func (e *secondPulseExecutor) EmitJavaScript(compiled algorithm.CompiledAlgorithm) (string, error) {
	c := compiled.(*secondPulseCompiled)
	return fmt.Sprintf(`function evaluate(facts) {
	var val = facts.inputs["%s"];
	if (val === undefined) return { matched: false, code: "INPUT_NOT_FOUND" };
	var diff = Math.abs(val - %g);
	var allowed = %g * %g / 100;
	return diff > allowed
		? { matched: true, code: "SECOND_PULSE_ABNORMAL", message: "秒脉冲异常" }
		: { matched: false, code: "SECOND_PULSE_NORMAL", message: "秒脉冲正常" };
}`, c.inputKey, c.expectedBPS, c.expectedBPS, c.tolerance), nil
}
