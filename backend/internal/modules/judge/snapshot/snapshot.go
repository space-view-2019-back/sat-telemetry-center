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
	Build(ctx context.Context, tenantID, deviceID string,
		current, previous []model.SlotDefinition, trigger *TriggerValue) (model.JudgeEnv, error)
}

// TriggerValue 本次遥测携带的值。
//
// 判读发生在写 Redis 之前：Redis 里存的是上一帧，本次值只存在于事件里。
// 数值判读一律以此为准，Redis 的 current 退为该参数的历史值。
type TriggerValue struct {
	ParameterCode string
	Value         float64
	Quality       string
	Sequence      int64
	SampleTime    int64
	EventID       string
}

// RedisBuilder Redis 实现。
type RedisBuilder struct {
	store state.Store
}

// NewRedisBuilder 构造。
func NewRedisBuilder(store state.Store) *RedisBuilder { return &RedisBuilder{store: store} }

// Build 一次 pipeline 拉全部参数。
//
// trigger 非空时，该参数的当前值用 trigger.Value，Redis 里的 current 变为历史值。
func (b *RedisBuilder) Build(ctx context.Context, tenantID, deviceID string,
	current, previous []model.SlotDefinition, trigger *TriggerValue) (model.JudgeEnv, error) {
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
		jv := buildValue(slot.ParameterCode, st.CurrentValue, st.CurrentQuality,
			st.CurrentSequence, st.CurrentSample, st.CurrentEventID, ok)
		if ok {
			// 历史值：该参数上一帧（Redis 的 previous）
			fillPrevious(&jv, st)
		}
		if isTrigger(trigger, slot.ParameterCode) {
			// 本次值作为当前值，Redis 的 current 退为历史值（上一帧）
			jv.PreviousValue = jv.Value
			jv.PreviousExists = jv.Exists
			jv.PreviousSampleTime = jv.SampleTime
			jv.PreviousSequence = jv.Sequence
			jv.PreviousEventID = jv.EventID
			jv.PreviousQuality = ""
			jv.Value = trigger.Value
			jv.Exists = true
			jv.QualityOK = trigger.Quality == "" || trigger.Quality == string(model.QualityGood)
			jv.EventID = trigger.EventID
			jv.Sequence = trigger.Sequence
			jv.SampleTime = trigger.SampleTime
		}
		env.C[i] = jv
	}
	for i, slot := range previous {
		st, ok := states[slot.ParameterCode]
		var jv model.JudgeValue
		if isTrigger(trigger, slot.ParameterCode) {
			// 触发参数的历史值 = Redis 的 current（本次尚未写入，即上一帧）
			jv = buildValue(slot.ParameterCode, st.CurrentValue, st.CurrentQuality,
				st.CurrentSequence, st.CurrentSample, st.CurrentEventID, ok)
			if ok {
				jv.PreviousValue = st.PreviousValue
				jv.PreviousQuality = st.PreviousQuality
				jv.PreviousSequence = st.PreviousSequence
				jv.PreviousSampleTime = st.PreviousSample
				jv.PreviousEventID = st.PreviousEventID
				jv.PreviousExists = st.PreviousEventID != ""
			}
		} else {
			// 其它参数的历史值 = Redis 的 previous（上一帧）
			jv = buildValue(slot.ParameterCode, st.PreviousValue, st.PreviousQuality,
				st.PreviousSequence, st.PreviousSample, st.PreviousEventID, ok)
			if ok {
				jv.PreviousExists = false // 更早已无记录
			}
		}
		env.P[i] = jv
	}
	return env, nil
}

// isTrigger 判断该参数是否为本次遥测触发参数。
func isTrigger(t *TriggerValue, code string) bool {
	return t != nil && t.ParameterCode == code
}

// fillPrevious 把参数状态里的历史值填进槽位，供趋势类 / 更新类判据比对。
func fillPrevious(jv *model.JudgeValue, st model.ParameterState) {
	jv.PreviousValue = st.PreviousValue
	jv.PreviousQuality = st.PreviousQuality
	jv.PreviousSequence = st.PreviousSequence
	jv.PreviousSampleTime = st.PreviousSample
	jv.PreviousEventID = st.PreviousEventID
	// 幂等：previous 有 eventId 才认为历史值真实存在
	jv.PreviousExists = st.PreviousEventID != ""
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
