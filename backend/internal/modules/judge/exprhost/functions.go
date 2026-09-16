// Package exprhost 提供 Expr 运行时的 Go 宿主函数注册。
//
// 与文档 §13/§14 对齐：所有宿主函数只接受 NUMBER 槽位和有限 float64 常量，
// 不访问 Redis / PostgreSQL / 网络 / 文件，保证执行时间由节点数决定。
//
// 新结构（2026-08 重构）：按 11 个新算子重写宿主函数。
package exprhost

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"sat-telemetry-eval/backend/internal/modules/judge/model"
)

// UnknownError 用于把"数据缺失/质量无效"映射为 UNKNOWN（区别于真错误 ERROR）。
type UnknownError struct {
	ReasonCode    string
	ParameterCode string
	Message       string
}

func (e *UnknownError) Error() string { return e.Message }

// NewUnknownError 构造一个 UnknownError。
func NewUnknownError(reason, paramCode, msg string) *UnknownError {
	return &UnknownError{
		ReasonCode:    reason,
		ParameterCode: paramCode,
		Message:       msg,
	}
}

// resolveNumber 把右操作数规范为有限 float64。
//
// 支持：
//   - float64 自身
//   - model.JudgeValue 走 requireJudgeValue
//
// 其它类型视为 ERROR：槽位下标越界、字符串数字、nil 等。
func resolveNumber(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, fmt.Errorf("number must be finite")
		}
		return x, nil
	case model.JudgeValue:
		return requireJudgeValue(x)
	default:
		return 0, fmt.Errorf("unsupported number operand: %T", v)
	}
}

// requireJudgeValue 把 JudgeValue 解析为 float64，缺失/质量无效返回 UnknownError。
func requireJudgeValue(v model.JudgeValue) (float64, error) {
	if !v.Exists {
		return 0, &UnknownError{
			ReasonCode:    "VALUE_MISSING",
			ParameterCode: v.ParameterCode,
			Message:       "required value is missing",
		}
	}
	if !v.QualityOK {
		return 0, &UnknownError{
			ReasonCode:    "INVALID_QUALITY",
			ParameterCode: v.ParameterCode,
			Message:       "required value quality is invalid",
		}
	}
	if math.IsNaN(v.Value) || math.IsInf(v.Value, 0) {
		return 0, fmt.Errorf("parameter %s is not finite", v.ParameterCode)
	}
	return v.Value, nil
}

// ==============================
// 计数类
// ==============================

// hostModAdd mod_add(value, step, lo, hi) → bool
//
// 语义：(value - lo) % step == 0 且 value ∈ [lo, hi]。
//
// step=0 由 validator 拒掉；这里兜底防御（step<=0 直接 false）。
func hostModAdd(params ...any) (any, error) {
	value, err := resolveNumber(params[0])
	if err != nil {
		return nil, err
	}
	step, err := resolveNumber(params[1])
	if err != nil {
		return nil, err
	}
	lo, err := resolveNumber(params[2])
	if err != nil {
		return nil, err
	}
	hi, err := resolveNumber(params[3])
	if err != nil {
		return nil, err
	}
	if step <= 0 {
		return false, nil
	}
	if value < lo || value > hi {
		return false, nil
	}
	return math.Mod(value-lo, step) == 0, nil
}

// ==============================
// 阈值类
// ==============================

// hostInRange in_range(value, lo, hi) → bool（闭区间）
func hostInRange(params ...any) (any, error) {
	value, err := resolveNumber(params[0])
	if err != nil {
		return nil, err
	}
	lo, err := resolveNumber(params[1])
	if err != nil {
		return nil, err
	}
	hi, err := resolveNumber(params[2])
	if err != nil {
		return nil, err
	}
	return value >= lo && value <= hi, nil
}

// hostOutOfRange out_of_range(value, lo, hi) → bool
func hostOutOfRange(params ...any) (any, error) {
	value, err := resolveNumber(params[0])
	if err != nil {
		return nil, err
	}
	lo, err := resolveNumber(params[1])
	if err != nil {
		return nil, err
	}
	hi, err := resolveNumber(params[2])
	if err != nil {
		return nil, err
	}
	return value < lo || value > hi, nil
}

// hostGte gte(value, threshold) → bool
func hostGte(params ...any) (any, error) {
	value, err := resolveNumber(params[0])
	if err != nil {
		return nil, err
	}
	threshold, err := resolveNumber(params[1])
	if err != nil {
		return nil, err
	}
	return value >= threshold, nil
}

// hostLte lte(value, threshold) → bool
func hostLte(params ...any) (any, error) {
	value, err := resolveNumber(params[0])
	if err != nil {
		return nil, err
	}
	threshold, err := resolveNumber(params[1])
	if err != nil {
		return nil, err
	}
	return value <= threshold, nil
}

// ==============================
// 状态类
// ==============================

// parseValueList 解析 "v1,v2,..." 形式的入参；返回 []float64。
// 非法 / 空条目忽略；全部非法返回 error。
func parseValueList(raw string) ([]float64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty value list")
	}
	parts := strings.Split(raw, ",")
	out := make([]float64, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		f, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid number %q", t)
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("non-finite number %q", t)
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty value list")
	}
	return out, nil
}

// hostInValues in_values(value, rawList) → bool
func hostInValues(params ...any) (any, error) {
	value, err := resolveNumber(params[0])
	if err != nil {
		return nil, err
	}
	raw, ok := params[1].(string)
	if !ok {
		return nil, fmt.Errorf("in_values: second arg must be string, got %T", params[1])
	}
	list, err := parseValueList(raw)
	if err != nil {
		return nil, err
	}
	for _, v := range list {
		if v == value {
			return true, nil
		}
	}
	return false, nil
}

// hostNotInValues not_in_values(value, rawList) → bool
func hostNotInValues(params ...any) (any, error) {
	r, err := hostInValues(params...)
	if err != nil {
		return nil, err
	}
	return !r.(bool), nil
}

// ==============================
// 趋势类（TODO：本期占位实现）
// ==============================

// hostIncreasing increasing(value) → bool
//
// TODO：接入历史窗口。判读模型目前没有窗口概念，按"永远 true"实现，
// 即「只要当前值可读，趋势视为递增」（语义弱；待后续接历史采样）。
func hostIncreasing(params ...any) (any, error) {
	if _, err := resolveNumber(params[0]); err != nil {
		return nil, err
	}
	return true, nil
}

// hostDecreasing decreasing(value) → bool
//
// TODO：接入历史窗口。占位实现：永远 true（理由同 hostIncreasing）。
func hostDecreasing(params ...any) (any, error) {
	if _, err := resolveNumber(params[0]); err != nil {
		return nil, err
	}
	return true, nil
}

// ==============================
// 更新类
// ==============================

// hostUpdate update(value) → true（无条件）
func hostUpdate(params ...any) (any, error) {
	if _, err := resolveNumber(params[0]); err != nil {
		return nil, err
	}
	return true, nil
}

// hostSkipUpdate skip_update(value) → false（无条件）
func hostSkipUpdate(params ...any) (any, error) {
	if _, err := resolveNumber(params[0]); err != nil {
		return nil, err
	}
	return false, nil
}