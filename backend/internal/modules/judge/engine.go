// Package judge - engine.go: 判读中心事件处理入口（文档 §41 / §42）。
package judge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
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

// Logger 引擎日志接口（与 platform/logger.Logger 同形，可传 nil 关闭日志）。
type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// Engine 判读中心引擎。
type Engine struct {
	repo   *Repository
	store  state.Store
	index  index.RuleIndex
	snap   snapshot.Builder
	rcache *cache.RuleCache
	pcache *cache.ProgramCache
	flight singleflight.Group
	log    Logger
}

// NewEngine 构造。log 可为 nil。
func NewEngine(repo *Repository, store state.Store, idx index.RuleIndex, snap snapshot.Builder, rc *cache.RuleCache, pc *cache.ProgramCache, log Logger) *Engine {
	return &Engine{
		repo:   repo,
		store:  store,
		index:  idx,
		snap:   snap,
		rcache: rc,
		pcache: pc,
		log:    log,
	}
}

// HandleDataEvent 兼容入口：写 Redis 最新值 → 命中规则缓存则判读。
func (e *Engine) HandleDataEvent(ctx context.Context, ev model.DataEvent) error {
	updated, err := e.SyncParamState(ctx, ev)
	if err != nil {
		return err
	}
	if !updated {
		return nil
	}
	return e.JudgeEvent(ctx, ev)
}

// SyncParamState 把单条参数的最新值原子写入 Redis（current / previous）。
//
// 返回 updated=true 表示本次写入生效；STALE（时序回退）返回 false。
// 无幂等去重：每条实时遥测都会写入最新值并触发判读。
func (e *Engine) SyncParamState(ctx context.Context, ev model.DataEvent) (bool, error) {
	if err := normalizeEvent(&ev); err != nil {
		return false, err
	}
	outcome, err := e.store.Update(ctx, ev.TenantID, ev.DeviceID, ev.ParameterCode, state.UpdateInput{
		EventID:    ev.EventID,
		Value:      float64(ev.Value),
		Quality:    string(ev.Quality),
		Sequence:   ev.Sequence,
		SampleTime: time.UnixMilli(ev.SampleTime),
	})
	if err != nil {
		return false, fmt.Errorf("state update: %w", err)
	}
	return outcome == state.OutcomeUpdated, nil
}

// SyncParamStates 批量把参数最新值写入 Redis（一次 pipeline）。
//
// 返回的切片与入参等长；updated[i]=true 表示第 i 条写入生效，可以进入判读。
func (e *Engine) SyncParamStates(ctx context.Context, evs []model.DataEvent) ([]bool, error) {
	updated := make([]bool, len(evs))
	if len(evs) == 0 {
		return updated, nil
	}
	items := make([]state.UpdateItem, 0, len(evs))
	// pos[k] 记录第 k 个 update item 对应原始 evs 的下标（校验失败的条目会被跳过）。
	pos := make([]int, 0, len(evs))
	for i, ev := range evs {
		if err := normalizeEvent(&ev); err != nil {
			continue
		}
		items = append(items, state.UpdateItem{
			TenantID: ev.TenantID,
			DeviceID: ev.DeviceID,
			Code:     ev.ParameterCode,
			In: state.UpdateInput{
				EventID:    ev.EventID,
				Value:      float64(ev.Value),
				Quality:    string(ev.Quality),
				Sequence:   ev.Sequence,
				SampleTime: time.UnixMilli(ev.SampleTime),
			},
		})
		pos = append(pos, i)
	}
	outcomes, err := e.store.BatchUpdate(ctx, items)
	if err != nil {
		return updated, fmt.Errorf("batch state update: %w", err)
	}
	for k, o := range outcomes {
		if k < len(pos) {
			updated[pos[k]] = o == state.OutcomeUpdated
		}
	}
	return updated, nil
}

// JudgeEvent 规则缓存命中判定 + 判读 + 结果入库。
//
// 前置条件：事件的最新值已通过 SyncParamState / SyncParamStates 写入 Redis；
// 若未写入就判读，快照会读到上一拍的旧值。
//
// 流程（文档 §41）：
//   1. 命中判定：倒排索引取 revisionID → RuleCache 加载（miss 时回源 PG）
//   2. 未命中：直接结束，不查依赖、不建快照、不落库
//   3. 命中：取规则判读条件涉及的全部参数在 Redis 的最新值 → 构建 JudgeEnv
//   4. 执行（REQUIRE_ALL 预检；ON_ACCESS 直接执行）
//   5. 写 judge_evaluation_result
func (e *Engine) JudgeEvent(ctx context.Context, ev model.DataEvent) error {
	if err := normalizeEvent(&ev); err != nil {
		return err
	}
	// 1. 命中判定
	loaded, err := e.matchRuleCache(ctx, ev)
	if err != nil {
		return err
	}
	// 2. 未命中：该卫星该参数没有任何已发布规则，短路返回
	if len(loaded) == 0 {
		if e.log != nil {
			e.log.Debug("judge rule cache miss",
				"tenant", ev.TenantID, "satellite", ev.DeviceID,
				"param", ev.ParameterCode, "traceId", ev.TraceID)
		}
		return nil
	}
	// 3~5. 逐条规则判读并入库
	for _, lr := range loaded {
		e.evaluateOne(ctx, ev, lr)
	}
	return nil
}

// matchRuleCache 判定「目标卫星 + 当前遥测参数」是否命中规则缓存。
//
// 命中条件：Redis 倒排索引中存在引用该参数的已发布 revisionID；
// RuleCache miss 时必须回源 PostgreSQL 并把 revision 回填进 RuleCache（文档 §35.1），
// 保证进程重启后的冷启动期同样能产出判读结果。
func (e *Engine) matchRuleCache(ctx context.Context, ev model.DataEvent) ([]loadedRule, error) {
	revs, err := e.index.FindRules(ctx, ev.TenantID, ev.DeviceID, ev.ParameterCode)
	if err != nil {
		return nil, fmt.Errorf("rule index lookup: %w", err)
	}
	if len(revs) == 0 {
		return nil, nil
	}
	out := make([]loadedRule, 0, len(revs))
	for _, id := range revs {
		// RuleCache 命中直接复用；miss 时 loadOne 会回源 PG 并回填。
		_, cached := e.rcache.Get(id)
		lr, err := e.loadOne(ctx, id)
		if err != nil {
			if e.log != nil {
				e.log.Warn("judge rule load failed", "revisionId", id, "err", err, "traceId", ev.TraceID)
			}
			continue
		}
		if !cached && e.log != nil {
			e.log.Debug("judge rule cache miss, loaded from pg",
				"revisionId", id, "satellite", ev.DeviceID, "param", ev.ParameterCode)
		}
		out = append(out, lr)
	}
	return dedupByRule(out), nil
}

// dedupByRule 同一规则只保留最新的 revision。
//
// 倒排索引是 SADD 语义：规则每发布一次就往集合里加一个 revisionID，旧版本
// 不会摘除。若不加收敛，同一 rule_id 的 N 个历史 revision 会各判读一次，
// 表现为一条遥测在同一规则下产出 N 行 judge_evaluation_result。
// revisionID 是雪花 ID（单调递增），取最大值即为最新版本。
func dedupByRule(loaded []loadedRule) []loadedRule {
	if len(loaded) <= 1 {
		return loaded
	}
	best := make(map[int64]loadedRule, len(loaded))
	for _, lr := range loaded {
		if cur, ok := best[lr.rev.RuleID]; !ok || lr.rev.ID > cur.rev.ID {
			best[lr.rev.RuleID] = lr
		}
	}
	out := make([]loadedRule, 0, len(best))
	for _, lr := range best {
		out = append(out, lr)
	}
	// 按 revisionID 升序输出，保证多次判读的结果顺序稳定
	sort.Slice(out, func(i, j int) bool { return out[i].rev.ID < out[j].rev.ID })
	return out
}

// evaluateOne 单条规则：取依赖参数最新值 → 执行 → 结果入库。
func (e *Engine) evaluateOne(ctx context.Context, ev model.DataEvent, lr loadedRule) {
	// 判读条件涉及的全部参数（文档 §41：CURRENT 进 C 槽，其余进 P 槽）
	deps, _ := e.repo.ListDependenciesByRevision(ctx, lr.rev.ID)
	current, previous := depsToSlots(deps)
	// 数值判读以本次遥测携带的值为准：Redis 在判读完成后才写入，
	// 此刻里面的 current 是上一帧，正好作为历史值供趋势 / 更新类判据比对。
	trigger := &snapshot.TriggerValue{
		ParameterCode: ev.ParameterCode,
		Value:         float64(ev.Value),
		Quality:       string(ev.Quality),
		Sequence:      ev.Sequence,
		SampleTime:    ev.SampleTime,
		EventID:       ev.EventID,
	}
	env, err := e.snap.Build(ctx, ev.TenantID, ev.DeviceID, current, previous, trigger)
	if err != nil {
		e.recordError(ctx, ev, lr, "SNAPSHOT_BUILD_ERROR", err.Error(), 0, nil)
		return
	}
	var result model.EvaluationResult
	start := time.Now()
	if lr.rev.MissingDataPolicy == string(model.MissingRequireAll) {
		if err := validateAllSlots(env); err != nil {
			result = model.EvaluationResult{
				Status:     model.StatusUnknown,
				ReasonCode: err.Error(),
				Message:    "REQUIRE_ALL 预检未通过: " + err.Error(),
			}
		} else {
			result = evaluate(lr.program, env)
		}
	} else {
		result = evaluate(lr.program, env)
	}
	// 未命中时逐条件归因，明确是哪一条条件不满足
	if result.Status == model.StatusFail {
		result.Message = describeFailure(lr, env)
	}
	if result.Duration == 0 {
		result.Duration = time.Since(start)
	}
	if err := e.persistResult(ctx, ev, lr, env, result); err != nil {
		if e.log != nil {
			e.log.Warn("judge result persist failed", "revisionId", lr.rev.ID,
				"eventId", ev.EventID, "err", err, "traceId", ev.TraceID)
		}
	}
}

// normalizeEvent 事件标准化：NaN/Inf → 错误；空质量码补 GOOD。
func normalizeEvent(ev *model.DataEvent) error {
	if math.IsNaN(float64(ev.Value)) || math.IsInf(float64(ev.Value), 0) {
		return fmt.Errorf("non-finite value for event %s", ev.EventID)
	}
	if ev.Quality == "" {
		ev.Quality = model.QualityGood
	}
	if !ev.Quality.Valid() {
		return fmt.Errorf("invalid quality: %s", ev.Quality)
	}
	return nil
}

// loadedRule 加载后的规则 + program。
type loadedRule struct {
	rev     *rule.RevisionRecord
	program *vm.Program
	// conds 逐条件探针：判读未命中时逐个求值，定位具体不满足的条件。
	conds []conditionProbe
}

// conditionProbe 单个叶子条件的独立可执行探针。
type conditionProbe struct {
	NodeID   string
	Readable string
	Program  *vm.Program
	Code     string
}

// buildProbes 为规则树的每个叶子条件预编译独立子表达式。
//
// 只在规则加载（RuleCache 回填）时做一次，判读路径上不再编译。
// 任一条件编译失败则跳过该探针，不影响主表达式执行。
func buildProbes(rev *rule.RevisionRecord) []conditionProbe {
	if rev == nil || len(rev.NormalizedRuleTreeJSON) == 0 {
		return nil
	}
	var tree rule.RuleNode
	if err := json.Unmarshal(rev.NormalizedRuleTreeJSON, &tree); err != nil {
		return nil
	}
	var sm rule.SlotMapping
	_ = json.Unmarshal(rev.SlotMappingJSON, &sm)
	lookup := func(code string) (int, bool) {
		for _, d := range sm.CurrentSlots {
			if d.ParameterCode == code {
				return d.SlotIndex, true
			}
		}
		return 0, false
	}
	nodes := rule.CollectConditionNodes(&tree)
	out := make([]conditionProbe, 0, len(nodes))
	for _, n := range nodes {
		slotExpr, err := rule.BuildSlotExpression(n, lookup)
		if err != nil {
			continue
		}
		readable, err := rule.BuildReadableExpression(n)
		if err != nil || readable == "" {
			readable = slotExpr
		}
		prog, err := expr.Compile(slotExpr, exprhost.JudgeExprOptions()...)
		if err != nil {
			continue
		}
		out = append(out, conditionProbe{
			NodeID:   n.ID,
			Readable: readable,
			Program:  prog,
			Code:     n.Condition.Left.ParameterCode,
		})
	}
	return out
}

// describeFailure 逐条件求值，给出未命中的具体原因。
//
// 整体表达式只有 true/false，无法说明「哪一条不满足」；这里把每个叶子条件
// 单独跑一遍，把返回 false 或执行异常的 conditions 连同实际值一起报出来。
func describeFailure(lr loadedRule, env model.JudgeEnv) string {
	if len(lr.conds) == 0 {
		return "规则整体条件未命中"
	}
	failed := make([]string, 0, len(lr.conds))
	for _, c := range lr.conds {
		res, err := expr.Run(c.Program, env)
		if err != nil {
			var ue *exprhost.UnknownError
			if errors.As(err, &ue) {
				failed = append(failed, fmt.Sprintf("%s（%s: %s）",
					c.Readable, ue.ReasonCode, ue.Message))
				continue
			}
			failed = append(failed, fmt.Sprintf("%s（执行异常: %v）", c.Readable, err))
			continue
		}
		if b, ok := res.(bool); ok && !b {
			failed = append(failed, fmt.Sprintf("%s（实测 %s）",
				c.Readable, actualValueOf(env, c.Code)))
		}
	}
	if len(failed) == 0 {
		return "规则整体条件未命中"
	}
	return "未满足的条件: " + strings.Join(failed, "; ")
}

// actualValueOf 取某参数在判读环境中的实际值（用于归因文案）。
func actualValueOf(env model.JudgeEnv, code string) string {
	for _, v := range env.C {
		if v.ParameterCode != code {
			continue
		}
		if !v.Exists {
			return "缺失"
		}
		if !v.QualityOK {
			return "质量码无效"
		}
		return strconv.FormatFloat(v.Value, 'f', -1, 64)
	}
	for _, v := range env.P {
		if v.ParameterCode == code && v.Exists {
			return strconv.FormatFloat(v.Value, 'f', -1, 64) + "（历史值）"
		}
	}
	return "未取到"
}

// loadOne 加载单个 revision：RuleCache → ProgramCache → PostgreSQL 回源。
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
		return loadedRule{rev: r, program: prog, conds: buildProbes(r)}, nil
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
	return loadedRule{rev: rev, program: prog, conds: buildProbes(rev)}, nil
}

func evaluate(p *vm.Program, env model.JudgeEnv) model.EvaluationResult {
	out, err := expr.Run(p, env)
	if err != nil {
		var ue *exprhost.UnknownError
		if errors.As(err, &ue) {
			return model.EvaluationResult{
				Status:     model.StatusUnknown,
				ReasonCode: ue.ReasonCode,
				Message:    fmt.Sprintf("参数 %s: %s", ue.ParameterCode, ue.Message),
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
			"slot":           i,
			"parameterCode":  v.ParameterCode,
			"value":          v.Value,
			"exists":         v.Exists,
			"qualityOk":      v.QualityOK,
			"previousValue":  v.PreviousValue,
			"previousExists": v.PreviousExists,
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
