// Package snapshot 提供 JudgeEnv 构建（按槽位从 Redis 批量读）。
package snapshot

import (
	"context"
	"math"

	"sat-telemetry-eval/backend/internal/modules/judge/model"
	"sat-telemetry-eval/backend/internal/modules/judge/state"
)

// Builder 抽象。
type Builder interface {
	Build(ctx context.Context, tenantID, deviceID string, current, previous []model.SlotDefinition) (model.JudgeEnv, error)
}

// RedisBuilder Redis 实现。
type RedisBuilder struct {
	store state.Store
}

// NewRedisBuilder 构造。
func NewRedisBuilder(store state.Store) *RedisBuilder { return &RedisBuilder{store: store} }

// Build 一次 pipeline 拉全部参数。
func (b *RedisBuilder) Build(ctx context.Context, tenantID, deviceID string, current, previous []model.SlotDefinition) (model.JudgeEnv, error) {
	env := model.JudgeEnv{
		C: make([]model.JudgeValue, len(current)),
		P: make([]model.JudgeValue, len(previous)),
	}
	if b == nil || b.store == nil {
		return env, nil
	}
	// 收集 codes（去重）
	seen := make(map[string]struct{})
	codes := make([]string, 0, len(current)+len(previous))
	for _, s := range current {
		if _, ok := seen[s.ParameterCode]; ok {
			continue
		}
		seen[s.ParameterCode] = struct{}{}
		codes = append(codes, s.ParameterCode)
	}
	for _, s := range previous {
		if _, ok := seen[s.ParameterCode]; ok {
			continue
		}
		seen[s.ParameterCode] = struct{}{}
		codes = append(codes, s.ParameterCode)
	}
	states, err := b.store.BatchGet(ctx, tenantID, deviceID, codes)
	if err != nil {
		return env, err
	}

	for i, slot := range current {
		st, ok := states[slot.ParameterCode]
		env.C[i] = buildValue(slot.ParameterCode, st.CurrentValue, st.CurrentQuality, st.CurrentSequence, st.CurrentSample, st.CurrentEventID, ok)
	}
	for i, slot := range previous {
		st, ok := states[slot.ParameterCode]
		env.P[i] = buildValue(slot.ParameterCode, st.PreviousValue, st.PreviousQuality, st.PreviousSequence, st.PreviousSample, st.PreviousEventID, ok)
	}
	return env, nil
}

func buildValue(code string, v float64, q string, seq, sample int64, eventID string, exists bool) model.JudgeValue {
	jv := model.JudgeValue{
		ParameterCode: code,
		Value:         v,
		Exists:        exists,
		EventID:       eventID,
		Sequence:      seq,
		SampleTime:    sample,
	}
	// 质量码白名单：GOOD 视为有效，其余视为无效
	if exists {
		jv.QualityOK = q == "GOOD" || q == ""
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		jv.QualityOK = false
	}
	return jv
}
