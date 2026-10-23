package paramjudge

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm"
	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm/change"
	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm/count"
	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm/multiparam"
	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm/stat"
	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm/status"
	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm/threshold"
	"sat-telemetry-eval/backend/internal/modules/paramjudge/algorithm/trend"
)

// SeriesPoint 带时间戳的工程值点（Time 为零表示无时间信息）
type SeriesPoint struct {
	Time  time.Time
	Value float64
}

// TelemetryFactsProvider 遥测工程值提供者（每日报告判读时注入实时/历史工程值）
type TelemetryFactsProvider interface {
	// HasTelemetry 是否已接入遥测数据源
	HasTelemetry() bool
	// GetEngValue 按参数代号取工程值（不存在返回 false）
	GetEngValue(paraCode string) (float64, bool)
	// GetSeries 按参数代号取时间窗内全部工程值（升序；无数据返回 nil）
	GetSeries(paraCode string) []float64
}

// TimedSeriesProvider 可选：提供带时间戳的序列（用于落库异常发生时刻）
type TimedSeriesProvider interface {
	GetSeriesPoints(paraCode string) []SeriesPoint
}

// NopTelemetryFactsProvider 未接入遥测时的空实现
type NopTelemetryFactsProvider struct{}

func (NopTelemetryFactsProvider) HasTelemetry() bool { return false }

func (NopTelemetryFactsProvider) GetEngValue(_ string) (float64, bool) { return 0, false }

func (NopTelemetryFactsProvider) GetSeries(_ string) []float64 { return nil }

// pointWiseLegacyFuns 逐点检查的 legacy 算法（区间/状态：周期内任一点失败则整条失败）
var pointWiseLegacyFuns = map[string]bool{
	"LNSRangeCheck":      true,
	"LNSStateCheck":      true,
	"LNSMultiStateCheck": true,
}

// legacyLNSFunToCode B_ALGORITHM.ALGORITHM_FUN 函数名 → 内置 Go 算法代码
var legacyLNSFunToCode = map[string]algorithm.AlgorithmCode{
	"LNSChangeValueCheck":        algorithm.AlgorithmChangeDelta,
	"LNSRangeCheck":              algorithm.AlgorithmThresholdInRange,
	"LNSModeAddInterrupt":        algorithm.AlgorithmCountModAdd,
	"LNSSecondPulseCheck":        algorithm.AlgorithmCountSecondPulse,
	"LNSStateCheck":              algorithm.AlgorithmStatusInValues,
	"LNSLoopChangeCheck":         algorithm.AlgorithmChangeCyclic,
	"LNSRawChangeCheck":          algorithm.AlgorithmTrendIncreasing,
	"LNSIncrementInterrupt":      algorithm.AlgorithmCountAccumulatedInterrupt,
	"LNSPackageInterrupt":        algorithm.AlgorithmCountPacketInterrupt,
	"LNSPackageStopCheck":        algorithm.AlgorithmChangePacketStop,
	"LNSMultiStateCheck":         algorithm.AlgorithmMultiParamRangeCheck,
	"LNSFrameDataInterrupt":      algorithm.AlgorithmCountFrameInterrupt,
	"LNS2StatisticsCalRangeCheck": algorithm.AlgorithmStatParameterAggregation,
	"LNS2ParamCalRangeCheck":     algorithm.AlgorithmMultiParamArithmeticEval,
	"LNS2RawJumpCheck":           algorithm.AlgorithmChangeDigitalValue,
	"LNS2MultiConditionJudge":    algorithm.AlgorithmMultiParamConditionEval,
	"LNS2Compare":                algorithm.AlgorithmMultiParamCompareEval,
	"LNS2SlopeRangeCheck":        algorithm.AlgorithmStatSlopeChange,
}

// IsLegacyAlgorithmFun 判断是否为 legacy 算法函数名（非 JS 源码）
func IsLegacyAlgorithmFun(algorithmFun string) bool {
	fun := strings.TrimSpace(algorithmFun)
	if fun == "" {
		return false
	}
	if strings.HasPrefix(fun, "LNS") {
		return true
	}
	return !looksLikeJavaScript(fun)
}

func looksLikeJavaScript(source string) bool {
	s := strings.TrimSpace(source)
	if strings.Contains(s, "function") || strings.Contains(s, "var ") || strings.Contains(s, "return ") {
		return true
	}
	if strings.Contains(s, ";\n") || strings.Contains(s, ";\r") {
		return true
	}
	if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "(") {
		return true
	}
	return false
}

// LegacyLNSParamAlgorithmExecutor legacy B_ALGORITHM 函数名执行器（路由至 Go 算法）
type LegacyLNSParamAlgorithmExecutor struct {
	registry      *algorithm.Registry
	factsProvider TelemetryFactsProvider
	lastFailAt    time.Time // 最近一次 Execute 捕获的首个异常点时间
}

// NewLegacyLNSParamAlgorithmExecutor 创建 legacy 算法执行器
func NewLegacyLNSParamAlgorithmExecutor(factsProvider TelemetryFactsProvider) *LegacyLNSParamAlgorithmExecutor {
	if factsProvider == nil {
		factsProvider = NopTelemetryFactsProvider{}
	}
	return &LegacyLNSParamAlgorithmExecutor{
		registry:      newLegacyAlgorithmRegistry(),
		factsProvider: factsProvider,
	}
}

// LastFailAt 最近一次 Execute 中首个异常点时间（无则零值）
func (e *LegacyLNSParamAlgorithmExecutor) LastFailAt() time.Time {
	if e == nil {
		return time.Time{}
	}
	return e.lastFailAt
}

func newLegacyAlgorithmRegistry() *algorithm.Registry {
	reg := algorithm.NewRegistry()
	reg.Register(count.NewModAddExecutor())
	reg.Register(count.NewFrameInterruptExecutor())
	reg.Register(count.NewPacketInterruptExecutor())
	reg.Register(count.NewAccumulatedInterruptExecutor())
	reg.Register(count.NewSecondPulseExecutor())
	reg.Register(change.NewDeltaExecutor())
	reg.Register(change.NewDigitalValueExecutor())
	reg.Register(change.NewCyclicExecutor())
	reg.Register(change.NewPacketStopExecutor())
	reg.Register(trend.NewIncreasingExecutor())
	reg.Register(trend.NewDecreasingExecutor())
	reg.Register(trend.NewUnchangedExecutor())
	reg.Register(status.NewInValuesExecutor())
	reg.Register(status.NewNotInValuesExecutor())
	reg.Register(threshold.NewGTEExecutor())
	reg.Register(threshold.NewLTEExecutor())
	reg.Register(threshold.NewInRangeExecutor())
	reg.Register(threshold.NewOutOfRangeExecutor())
	reg.Register(stat.NewSlopeChangeExecutor())
	reg.Register(stat.NewParameterAggregationExecutor())
	reg.Register(multiparam.NewRangeCheckExecutor())
	reg.Register(multiparam.NewArithmeticEvalExecutor())
	reg.Register(multiparam.NewConditionEvalExecutor())
	reg.Register(multiparam.NewCompareEvalExecutor())
	return reg
}

// Execute 将 judge VALUE 映射为算法参数并执行
func (e *LegacyLNSParamAlgorithmExecutor) Execute(values map[string]string, algorithmFun string) (bool, error) {
	e.lastFailAt = time.Time{}
	fun := strings.TrimSpace(algorithmFun)
	code, ok := legacyLNSFunToCode[fun]
	if !ok {
		return false, fmt.Errorf("未知 legacy 算法: %s", fun)
	}

	exec, err := e.registry.Get(code)
	if err != nil {
		return false, err
	}

	params, err := buildLegacyLNSParams(fun, values, exec)
	if err != nil {
		return false, err
	}

	def := algorithm.RuleDefinition{
		Code:          fun,
		AlgorithmCode: code,
		Parameters:    params,
	}
	if err := exec.Validate(def); err != nil {
		return false, fmt.Errorf("参数校验失败: %w", err)
	}

	if !e.factsProvider.HasTelemetry() {
		// 遥测未接入：配置校验通过即视为判读通过
		return true, nil
	}

	seriesByCode := loadSeriesFromProvider(e.factsProvider, collectParaCodes(params))
	primary := stringParam(params, "input_key", "")
	if primary == "" {
		primary = stringParam(params, "K01", values["VALUE01"])
	}
	if primary != "" && len(seriesByCode[primary]) == 0 {
		return false, fmt.Errorf("周期内无遥测数据: %s", primary)
	}

	facts := buildFactsFromSeries(seriesByCode)
	compiled, err := exec.Compile(def, &algorithm.SlotTable{Slots: make(map[string]interface{})})
	if err != nil {
		return false, fmt.Errorf("编译算法失败: %w", err)
	}

	if pointWiseLegacyFuns[fun] && primary != "" {
		points := loadSeriesPoints(e.factsProvider, primary, seriesByCode[primary])
		passed, failAt := evalAllPoints(exec, compiled, facts, primary, points)
		e.lastFailAt = failAt
		return passed, nil
	}
	result := exec.Evaluate(compiled, facts)
	if !result.Matched {
		e.lastFailAt = lastPointTime(e.factsProvider, primary, seriesByCode[primary])
	}
	return result.Matched, nil
}

func loadSeriesFromProvider(provider TelemetryFactsProvider, paraCodes []string) map[string][]float64 {
	out := make(map[string][]float64, len(paraCodes))
	for _, code := range paraCodes {
		if code == "" {
			continue
		}
		s := provider.GetSeries(code)
		if len(s) == 0 {
			if v, ok := provider.GetEngValue(code); ok {
				s = []float64{v}
			}
		}
		out[code] = s
	}
	return out
}

func loadSeriesPoints(provider TelemetryFactsProvider, paraCode string, fallback []float64) []SeriesPoint {
	if tp, ok := provider.(TimedSeriesProvider); ok {
		if pts := tp.GetSeriesPoints(paraCode); len(pts) > 0 {
			return pts
		}
	}
	out := make([]SeriesPoint, len(fallback))
	for i, v := range fallback {
		out[i] = SeriesPoint{Value: v}
	}
	return out
}

func lastPointTime(provider TelemetryFactsProvider, paraCode string, fallback []float64) time.Time {
	pts := loadSeriesPoints(provider, paraCode, fallback)
	for i := len(pts) - 1; i >= 0; i-- {
		if !pts[i].Time.IsZero() {
			return pts[i].Time
		}
	}
	return time.Time{}
}

func evalAllPoints(exec algorithm.AlgorithmExecutor, compiled algorithm.CompiledAlgorithm, facts *algorithm.Facts, inputKey string, points []SeriesPoint) (bool, time.Time) {
	for _, pt := range points {
		val := algorithm.Value{Type: "float", Value: pt.Value}
		facts.Inputs[inputKey] = val
		result := exec.Evaluate(compiled, facts)
		if !result.Matched {
			return false, pt.Time
		}
	}
	return len(points) > 0, time.Time{}
}

func collectParaCodes(params map[string]interface{}) []string {
	keys := make([]string, 0, 4)
	for _, k := range []string{"K01", "K02", "K03", "K04", "input_key", "param_a", "param_b"} {
		if v, ok := params[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				keys = append(keys, s)
			}
		}
	}
	return keys
}

func buildFactsFromSeries(seriesByCode map[string][]float64) *algorithm.Facts {
	facts := &algorithm.Facts{
		Inputs:        make(map[string]algorithm.Value),
		Series:        make(map[string][]algorithm.Value),
		Variables:     make(map[string]algorithm.Value),
		DynamicValues: make(map[string]algorithm.Value),
	}
	for code, nums := range seriesByCode {
		if len(nums) == 0 {
			continue
		}
		arr := make([]algorithm.Value, len(nums))
		for i, n := range nums {
			arr[i] = algorithm.Value{Type: "float", Value: n}
		}
		facts.Inputs[code] = arr[len(arr)-1]
		facts.Series[code] = arr
	}
	return facts
}

func buildFactsFromProvider(provider TelemetryFactsProvider, paraCodes []string) *algorithm.Facts {
	return buildFactsFromSeries(loadSeriesFromProvider(provider, paraCodes))
}

func buildLegacyLNSParams(fun string, values map[string]string, exec algorithm.AlgorithmExecutor) (map[string]interface{}, error) {
	kv := exec.Definition().KVParams
	params := make(map[string]interface{})

	if len(kv) > 0 {
		valueIdx := 1
		for _, item := range kv {
			vk := fmt.Sprintf("VALUE%02d", valueIdx)
			raw, ok := values[vk]
			if !ok || raw == "" {
				valueIdx++
				continue
			}
			if strings.HasPrefix(item.ParamCode, "K") {
				params[item.ParamCode] = raw
			} else {
				params[item.ParamCode] = parseLegacyNumber(raw)
			}
			valueIdx++
		}
	}

	switch fun {
	case "LNSRangeCheck":
		minV, _ := parseLegacyFloat(values["VALUE02"])
		maxV, _ := parseLegacyFloat(values["VALUE03"])
		params["min_value"] = minV
		params["max_value"] = maxV
		params["inclusive"] = true
	case "LNSStateCheck":
		if v, ok := values["VALUE02"]; ok {
			// 判据常写成「1-断开」：取数值前缀与遥测工程值比较
			params["values"] = []interface{}{parseStatusExpectedValue(v)}
		}
	case "LNS2Compare":
		params["param_a"] = stringParam(params, "K01", values["VALUE01"])
		params["param_b"] = stringParam(params, "K02", values["VALUE02"])
		params["operator"] = normalizeCompareOperator(stringParam(params, "V01", values["VALUE03"]))
	case "LNS2ParamCalRangeCheck":
		params["param_a"] = stringParam(params, "K01", values["VALUE01"])
		params["param_b"] = stringParam(params, "K02", values["VALUE02"])
		if op, ok := values["VALUE03"]; ok {
			params["operator"] = op
		}
	case "LNSChangeValueCheck":
		if t, ok := parseLegacyFloat(values["VALUE02"]); ok {
			params["threshold"] = t
		}
		params["direction"] = "any"
	case "LNSMultiStateCheck":
		// 多参数状态：VALUE02 形如 "27.5,29.5" 区间
		if v, ok := values["VALUE02"]; ok && strings.Contains(v, ",") {
			parts := strings.Split(v, ",")
			if len(parts) >= 2 {
				minV, _ := parseLegacyFloat(strings.TrimSpace(parts[0]))
				maxV, _ := parseLegacyFloat(strings.TrimSpace(parts[1]))
				params["params"] = []interface{}{
					map[string]interface{}{
						"input_key": stringParam(params, "K01", values["VALUE01"]),
						"min_value": minV,
						"max_value": maxV,
					},
				}
				params["logic"] = "and"
			}
		}
	}

	// 通用别名：K01 → input_key
	if k01, ok := params["K01"]; ok {
		if s, ok := k01.(string); ok && s != "" {
			params["input_key"] = s
		}
	}
	return params, nil
}

func stringParam(params map[string]interface{}, key, fallback string) string {
	if v, ok := params[key]; ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return fallback
}

func parseLegacyNumber(s string) interface{} {
	if f, ok := parseLegacyFloat(s); ok {
		return f
	}
	return s
}

// parseStatusExpectedValue 解析状态期望值。
// 兼容纯数字（"1"）与带释义的写法（"1-断开"、"0：接入"）。
func parseStatusExpectedValue(s string) interface{} {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if f, ok := parseLegacyFloat(s); ok {
		return f
	}
	for _, sep := range []string{"-", "–", "—", ":", "：", " "} {
		if i := strings.Index(s, sep); i > 0 {
			if f, ok := parseLegacyFloat(strings.TrimSpace(s[:i])); ok {
				return f
			}
		}
	}
	return s
}

func parseLegacyFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func normalizeCompareOperator(op string) string {
	op = strings.TrimSpace(op)
	switch op {
	case ">", "＞":
		return "gt"
	case "<", "＜":
		return "lt"
	case ">=", "≥", "＞=", "＞＝":
		return "gte"
	case "<=", "≤", "＜=", "＜＝":
		return "lte"
	case "=", "==", "＝":
		return "eq"
	case "!=", "≠", "！=":
		return "ne"
	default:
		return strings.ToLower(op)
	}
}
