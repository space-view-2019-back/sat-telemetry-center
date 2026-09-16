// Package judge - engine.go: 判读中心事件处理入口（文档 §41 / §42）。
package judge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
	"golang.org/x/sync/singleflight"

	"sat-telemetry-eval/backend/internal/modules/judge/cache"
	"sat-telemetry-eval/backend/internal/modules/judge/exprhost"
	"sat-telemetry-eval/backend/internal/modules/judge/index"
	"sat-telemetry-eval/backend/internal/modules/judge/model"
	"sat-telemetry-eval/backend/internal/modules/judge/rule"
	"sat-telemetry-eval/backend/internal/modules/judge/snapshot"
	"sat-telemetry-eval/backend/internal/modules/judge/state"
)

// Engine 判读中心引擎。
type Engine struct {
	repo    *Repository
	store   state.Store
	index   index.RuleIndex
	snap    snapshot.Builder
	rcache  *cache.RuleCache
	pcache  *cache.ProgramCache
	flight  singleflight.Group
}

// NewEngine 构造。
func NewEngine(repo *Repository, store state.Store, idx index.RuleIndex, snap snapshot.Builder, rc *cache.RuleCache, pc *cache.ProgramCache) *Engine {
	return &Engine{
		repo:   repo,
		store:  store,
		index:  idx,
		snap:   snap,
		rcache: rc,
		pcache: pc,
	}
}

// HandleDataEvent 单条数据事件 → 多条 EvaluationResult。
//
// 流程（文档 §41）：
//   1. 标准化为 float64（NaN/Inf → ERROR）
//   2. Redis Lua 原子更新 current/previous（DUPLICATE/STALE 直接返回）
//   3. 查询倒排索引获取 revisionID 列表
//   4. 按 priority DESC 排序，依次加载规则 + Program
//   5. 构建 JudgeEnv
//   6. 执行（ON_ACCESS 直接；REQUIRE_ALL 预检）
//   7. 写 judge_evaluation_result
func (e *Engine) HandleDataEvent(ctx context.Context, ev model.DataEvent) error {
	// 1. 标准化
	if math.IsNaN(float64(ev.Value)) || math.IsInf(float64(ev.Value), 0) {
		// 不写 Redis 也不判读，但返回错误让上游能感知
		return fmt.Errorf("non-finite value for event %s", ev.EventID)
	}
	if ev.Quality == "" {
		ev.Quality = model.QualityGood
	}
	if !ev.Quality.Valid() {
		return fmt.Errorf("invalid quality: %s", ev.Quality)
	}
	// 2. Redis Lua 更新
	outcome, err := e.store.Update(ctx, ev.TenantID, ev.DeviceID, ev.ParameterCode, state.UpdateInput{
		EventID:    ev.EventID,
		Value:      float64(ev.Value),
		Quality:    string(ev.Quality),
		Sequence:   ev.Sequence,
		SampleTime: time.UnixMilli(ev.SampleTime),
	})
	if err != nil {
		return fmt.Errorf("state update: %w", err)
	}
	if outcome == state.OutcomeDuplicate || outcome == state.OutcomeStale {
		return nil
	}

	// 3. 索引查询
	revs, err := e.index.FindRules(ctx, ev.TenantID, ev.DeviceID, ev.ParameterCode)
	if err != nil {
		return err
	}
	if len(revs) == 0 {
		return nil
	}
	// 4. 加载规则 + Program
	loaded, err := e.loadMany(ctx, revs)
	if err != nil {
		return err
	}
	if len(loaded) == 0 {
		return nil
	}
	// 5. 构建快照
	for _, lr := range loaded {
		// 取依赖
		deps, _ := e.repo.ListDependenciesByRevision(ctx, lr.rev.ID)
		current, previous := depsToSlots(deps)
		env, err := e.snap.Build(ctx, ev.TenantID, ev.DeviceID, current, previous)
		if err != nil {
			e.recordError(ctx, ev, lr, "SNAPSHOT_BUILD_ERROR", err.Error(), 0, nil)
			continue
		}
		// 6. 执行
		var result model.EvaluationResult
		start := time.Now()
		if lr.rev.MissingDataPolicy == string(model.MissingRequireAll) {
			if err := validateAllSlots(env); err != nil {
				result = model.EvaluationResult{
					Status:     model.StatusUnknown,
					ReasonCode: err.Error(),
				}
			} else {
				result = evaluate(lr.program, env)
			}
		} else {
			result = evaluate(lr.program, env)
		}
		if result.Duration == 0 {
			result.Duration = time.Since(start)
		}
		// 7. 写结果
		_ = e.persistResult(ctx, ev, lr, env, result)
	}
	return nil
}

// loadedRule 加载后的规则 + program。
type loadedRule struct {
	rev     *rule.RevisionRecord
	program *vm.Program
}

func (e *Engine) loadMany(ctx context.Context, revIDs []int64) ([]loadedRule, error) {
	out := make([]loadedRule, 0, len(revIDs))
	for _, id := range revIDs {
		lr, err := e.loadOne(ctx, id)
		if err != nil {
			continue
		}
		out = append(out, lr)
	}
	return out, nil
}

func (e *Engine) loadOne(ctx context.Context, id int64) (loadedRule, error) {
	// 1. RuleCache
	if r, ok := e.rcache.Get(id); ok {
		// 2. ProgramCache
		prog, ok2 := e.pcache.Get(r.ExpressionChecksum)
		if !ok2 {
			p, err, _ := e.flight.Do(r.ExpressionChecksum, func() (any, error) {
				return expr.Compile(r.SlotExpression, exprhost.JudgeExprOptions()...)
			})
			if err != nil {
				return loadedRule{}, err
			}
			prog = p.(*vm.Program)
			e.pcache.Set(r.ExpressionChecksum, prog)
		}
		return loadedRule{rev: r, program: prog}, nil
	}
	// 3. PG 回源
	rev, err := e.repo.GetRevisionByID(ctx, id)
	if err != nil || rev == nil {
		return loadedRule{}, fmt.Errorf("revision %d not found", id)
	}
	e.rcache.Set(id, rev)
	p, err, _ := e.flight.Do(rev.ExpressionChecksum, func() (any, error) {
		return expr.Compile(rev.SlotExpression, exprhost.JudgeExprOptions()...)
	})
	if err != nil {
		return loadedRule{}, err
	}
	prog := p.(*vm.Program)
	e.pcache.Set(rev.ExpressionChecksum, prog)
	return loadedRule{rev: rev, program: prog}, nil
}

func evaluate(p *vm.Program, env model.JudgeEnv) model.EvaluationResult {
	out, err := expr.Run(p, env)
	if err != nil {
		var ue *exprhost.UnknownError
		if errors.As(err, &ue) {
			return model.EvaluationResult{
				Status:     model.StatusUnknown,
				ReasonCode: ue.ReasonCode,
				Message:    ue.Message,
			}
		}
		return model.EvaluationResult{
			Status:     model.StatusError,
			ReasonCode: "EXPRESSION_EXECUTION_ERROR",
			Message:    err.Error(),
		}
	}
	matched, ok := out.(bool)
	if !ok {
		return model.EvaluationResult{
			Status:     model.StatusError,
			ReasonCode: "BOOLEAN_RESULT_REQUIRED",
			Message:    fmt.Sprintf("expected bool, got %T", out),
		}
	}
	if matched {
		t := true
		return model.EvaluationResult{Status: model.StatusPass, Matched: &t, ReasonCode: "EXPRESSION_MATCHED"}
	}
	f := false
	return model.EvaluationResult{Status: model.StatusFail, Matched: &f, ReasonCode: "EXPRESSION_NOT_MATCHED"}
}

func validateAllSlots(env model.JudgeEnv) error {
	for i, v := range env.C {
		if !v.Exists || !v.QualityOK {
			return fmt.Errorf("CURRENT_VALUE_MISSING:%s@C[%d]", v.ParameterCode, i)
		}
	}
	for i, v := range env.P {
		if !v.Exists || !v.QualityOK {
			return fmt.Errorf("PREVIOUS_VALUE_MISSING:%s@P[%d]", v.ParameterCode, i)
		}
	}
	return nil
}

func (e *Engine) recordError(ctx context.Context, ev model.DataEvent, lr loadedRule, reason, msg string, dur time.Duration, _ any) {
	snap := map[string]any{
		"currentValues":  toSnapshotMap(envCurrent(lr, ev)),
		"previousValues": map[string]any{},
	}
	snapJSON, _ := json.Marshal(snap)
	rec := rule.EvaluationResultRecord{
		TenantID:             ev.TenantID,
		DeviceID:             ev.DeviceID,
		RuleID:               lr.rev.RuleID,
		RevisionID:           lr.rev.ID,
		RuleCode:             "",
		ExpressionChecksum:   lr.rev.ExpressionChecksum,
		TriggerEventID:       ev.EventID,
		TriggerParameterCode: ev.ParameterCode,
		TriggerSampleTime:    time.UnixMilli(ev.SampleTime).Format(time.RFC3339Nano),
		EvaluationStatus:     string(model.StatusError),
		ReasonCode:           reason,
		Message:              &msg,
		SnapshotJSON:         snapJSON,
		DurationMicroseconds: dur.Microseconds(),
		ExprVersion:          lr.rev.ExprVersion,
		HostRegistryVersion:  lr.rev.HostRegistryVersion,
	}
	if ev.TraceID != "" {
		t := ev.TraceID
		rec.TraceID = &t
	}
	_, _ = e.repo.InsertEvaluationResult(ctx, rec)
}

func (e *Engine) persistResult(ctx context.Context, ev model.DataEvent, lr loadedRule, env model.JudgeEnv, result model.EvaluationResult) error {
	snap := map[string]any{
		"current":  envToSnapshot(env.C),
		"previous": envToSnapshot(env.P),
	}
	snapJSON, _ := json.Marshal(snap)

	rec := rule.EvaluationResultRecord{
		TenantID:             ev.TenantID,
		DeviceID:             ev.DeviceID,
		RuleID:               lr.rev.RuleID,
		RevisionID:           lr.rev.ID,
		RuleCode:             "",
		ExpressionChecksum:   lr.rev.ExpressionChecksum,
		TriggerEventID:       ev.EventID,
		TriggerParameterCode: ev.ParameterCode,
		TriggerSampleTime:    time.UnixMilli(ev.SampleTime).Format(time.RFC3339Nano),
		EvaluationStatus:     string(result.Status),
		Matched:              result.Matched,
		ReasonCode:           result.ReasonCode,
		DurationMicroseconds: result.Duration.Microseconds(),
		SnapshotJSON:         snapJSON,
		ExprVersion:          lr.rev.ExprVersion,
		HostRegistryVersion:  lr.rev.HostRegistryVersion,
	}
	if result.Message != "" {
		m := result.Message
		rec.Message = &m
	}
	if ev.TraceID != "" {
		t := ev.TraceID
		rec.TraceID = &t
	}
	_, err := e.repo.InsertEvaluationResult(ctx, rec)
	return err
}

// envCurrent 这里只是 stub（实际 snapshot 已在调用前完成）。
func envCurrent(_ loadedRule, _ model.DataEvent) []model.JudgeValue { return nil }

func envToSnapshot(vs []model.JudgeValue) []map[string]any {
	out := make([]map[string]any, 0, len(vs))
	for i, v := range vs {
		out = append(out, map[string]any{
			"slot":          i,
			"parameterCode": v.ParameterCode,
			"value":         v.Value,
			"exists":        v.Exists,
			"qualityOk":     v.QualityOK,
		})
	}
	return out
}

func toSnapshotMap(_ []model.JudgeValue) map[string]any {
	return map[string]any{}
}

func depsToSlots(deps []rule.DependencyRecord) (cur, prev []model.SlotDefinition) {
	for _, d := range deps {
		if d.AccessType == "CURRENT" {
			cur = append(cur, model.SlotDefinition{SlotIndex: d.SlotIndex, ParameterCode: d.ParameterCode})
		} else {
			prev = append(prev, model.SlotDefinition{SlotIndex: d.SlotIndex, ParameterCode: d.ParameterCode})
		}
	}
	return
}
