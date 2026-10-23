// Package judge - service.go: 业务编排。
package judge

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"

	"sat-telemetry-eval/backend/internal/modules/judge/exprhost"
	"sat-telemetry-eval/backend/internal/modules/judge/model"
	"sat-telemetry-eval/backend/internal/modules/judge/rule"
)

// ParameterLookup 让 service 层在发布前从 b_param 拉白名单。
type ParameterLookup interface {
	ListEnabledCodes(ctx context.Context) (map[string]struct{}, error)
}

// SatelliteLookup 让 service 层把 satelliteCode 反查为 satelliteId。
//
// 由 app 层注入 b_satellite 的查询实现；为空时 CreateRule/UpdateRule 会把 satelliteCode
// 当作不可解析（satellite_id 保持 NULL），不阻断流程，向后兼容。
type SatelliteLookup interface {
	// ResolveID 按 satellite_code 查 b_satellite.id；
	//   - 找到：返回 (id, true, nil)
	//   - 未找到：返回 (0, false, nil)
	//   - 真正的错误：返回 (0, false, err)
	ResolveID(ctx context.Context, code string) (int64, bool, error)
}

// Service 判读中心服务。
type Service struct {
	repo    *Repository
	lookup  ParameterLookup
	compiler *rule.Compiler
	// satLookup 可选；为 nil 时跳过 satelliteCode → id 反查。
	satLookup SatelliteLookup
	now     func() time.Time
}

// NewService 构造 Service。
func NewService(repo *Repository, lookup ParameterLookup, satLookup SatelliteLookup) *Service {
	return &Service{
		repo:      repo,
		lookup:    lookup,
		compiler:  rule.NewCompiler(),
		satLookup: satLookup,
		now:       time.Now,
	}
}

// resolveSatelliteID 把 def.SatelliteCode 反查为 satelliteId。
//
//   - code 为空 / satLookup 未注入 / 查无 → 返回 nil（保持 NULL）；
//   - 出错 → 把错误原样上抛，由 handler 返回 500。
func (s *Service) resolveSatelliteID(ctx context.Context, def *rule.RuleDefinition) error {
	code := strings.TrimSpace(def.SatelliteCode)
	if code == "" || s.satLookup == nil {
		def.SatelliteID = nil
		return nil
	}
	id, found, err := s.satLookup.ResolveID(ctx, code)
	if err != nil {
		return fmt.Errorf("查询 satelliteCode=%q 失败: %w", code, err)
	}
	if !found {
		// 与"未选择"语义一致：satellite_id 写 NULL，不报错。
		// （这条规则没绑卫星，与存量数据兼容；前端可继续选择有效卫星再保存。）
		def.SatelliteID = nil
		return nil
	}
	def.SatelliteID = &id
	return nil
}

// formatSatelliteIDPtr 把可空的卫星主键转为字符串指针。
//
// 为什么必须转字符串：b_satellite.id 是雪花 ID，普遍大于 JS 的安全整数上限（2^53）。
// 若按 JSON number 下发，前端 JSON.parse 会丢精度（...728 → ...730），
// 拼出的 /platform/satellites/{id}/tree 是错的 ID，表现为参数树重复请求 / 回显失败。
func formatSatelliteIDPtr(id *int64) *string {
	if id == nil {
		return nil
	}
	s := strconv.FormatInt(*id, 10)
	return &s
}

// ruleCompilerVersions 返回 expr_version / compiler_version / host_registry_version / normalization_policy_version。
func ruleCompilerVersions() (string, string, string, string) {
	return exprhost.ExprVersion, exprhost.CompilerVersion, exprhost.HostRegistryVersion, exprhost.NormalizationPolicyVersion
}

// =============================================================
// 草稿管理
// =============================================================

// CreateRule 创建规则。
//
// 规则编码规则：
//   - 前端传非空 ruleCode 时直接使用；
//   - 前端留空时由服务端按「RULE_<unix-nano>」格式自动生成，保证唯一。
func (s *Service) CreateRule(ctx context.Context, def rule.RuleDefinition, createdBy string) (int64, int64, error) {
	if strings.TrimSpace(def.RuleCode) == "" {
		def.RuleCode = fmt.Sprintf("RULE_%d", time.Now().UnixNano())
	}
	if err := s.resolveSatelliteID(ctx, &def); err != nil {
		return 0, 0, err
	}
	known, err := s.knownCodes(ctx)
	if err != nil {
		return 0, 0, err
	}
	artifact, _, err := s.compiler.ValidateAndCompile(def, rule.NewValidator(known))
	if err != nil {
		return 0, 0, fmt.Errorf("%w: %v", ErrCompile, err)
	}
	return s.repo.CreateRule(ctx, def, artifact, createdBy)
}

// UpdateRule 覆盖草稿（生成新 revision_no）。
func (s *Service) UpdateRule(ctx context.Context, ruleID int64, def rule.RuleDefinition, updatedBy string) (int64, error) {
	if err := s.resolveSatelliteID(ctx, &def); err != nil {
		return 0, err
	}
	known, err := s.knownCodes(ctx)
	if err != nil {
		return 0, err
	}
	artifact, _, err := s.compiler.ValidateAndCompile(def, rule.NewValidator(known))
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrCompile, err)
	}
	return s.repo.UpdateRule(ctx, ruleID, def, artifact, updatedBy)
}

// Validate 仅校验 + 编译，不写库。
func (s *Service) Validate(ctx context.Context, def rule.RuleDefinition) (*ValidateResp, error) {
	known, err := s.knownCodes(ctx)
	if err != nil {
		return nil, err
	}
	artifact, _, cerr := s.compiler.ValidateAndCompile(def, rule.NewValidator(known))
	if cerr != nil {
		var ve *rule.ValidateErrors
		if errorsAs(cerr, &ve) {
			return &ValidateResp{Valid: false, Errors: ve.Errors}, nil
		}
		return nil, fmt.Errorf("%w: %v", ErrCompile, cerr)
	}
	return &ValidateResp{
		Valid:              true,
		ReadableExpression: artifact.ReadableExpression,
		SlotExpression:     artifact.SlotExpression,
		Dependency:         &artifact.Dependency,
		SlotMapping:        &artifact.SlotMapping,
		Checksum:           artifact.Checksum,
	}, nil
}

// ValidateAndPublish 一站式发布：先业务校验，校验通过则保存（新增或覆盖草稿）并发布。
//   - existingRuleID == 0：新增规则；否则覆盖 existingRuleID 对应的已有草稿。
//   - 校验不通过时不写库，直接返回 Valid=false 与 Errors。
func (s *Service) ValidateAndPublish(
	ctx context.Context,
	def rule.RuleDefinition,
	existingRuleID int64,
	operator string,
) (*PublishRuleResult, error) {
	vr, err := s.Validate(ctx, def)
	if err != nil {
		return nil, err
	}
	if !vr.Valid {
		return &PublishRuleResult{Valid: false, Errors: vr.Errors}, nil
	}

	var ruleID int64
	if existingRuleID == 0 {
		id, _, err := s.CreateRule(ctx, def, operator)
		if err != nil {
			return nil, err
		}
		ruleID = id
	} else {
		if _, err := s.UpdateRule(ctx, existingRuleID, def, operator); err != nil {
			return nil, err
		}
		ruleID = existingRuleID
	}

	newRev, oldRev, err := s.Publish(ctx, ruleID, operator)
	if err != nil {
		return nil, err
	}
	res := &PublishRuleResult{Valid: true, RuleID: ruleID, RevisionID: newRev}
	if oldRev != nil {
		res.RetiredRevisionID = oldRev
	}
	return res, nil
}

// =============================================================
// 发布
// =============================================================

// Publish 发布当前草稿（状态切换：DRAFT → PUBLISHED）。
// 基于当前草稿内容重新编译后，由 repository 写入一条新的 PUBLISHED 版本。
func (s *Service) Publish(ctx context.Context, ruleID int64, operator string) (int64, *int64, error) {
	rec, err := s.repo.GetRuleByID(ctx, ruleID)
	if err != nil {
		return 0, nil, err
	}
	if rec == nil {
		return 0, nil, ErrRuleNotFound
	}
	if rec.CurrentRevisionID == nil {
		return 0, nil, fmt.Errorf("规则没有可发布的草稿")
	}
	revisionID := *rec.CurrentRevisionID

	rev, err := s.repo.GetRevisionByID(ctx, revisionID)
	if err != nil || rev == nil {
		return 0, nil, fmt.Errorf("修订版本不存在")
	}
	// 以当前草稿条件树重新编译，保证发布版本的编译产物与草稿一致
	if len(rev.RuleTreeJSON) == 0 {
		return 0, nil, fmt.Errorf("草稿条件树为空，无法发布")
	}
	var tree rule.RuleNode
	if err := json.Unmarshal(rev.RuleTreeJSON, &tree); err != nil {
		return 0, nil, err
	}
	known, err := s.knownCodes(ctx)
	if err != nil {
		return 0, nil, err
	}
	def := rule.RuleDefinition{
		RuleTree:           &tree,
		MissingDataPolicy:  rev.MissingDataPolicy,
		Priority:           rec.Priority,
		RuleName:           rec.RuleName,
		SatelliteID:        rec.SatelliteID,
	}
	artifact, _, err := s.compiler.ValidateAndCompile(def, rule.NewValidator(known))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", ErrCompile, err)
	}

	// Outbox payload
	dep, _ := s.repo.ListDependenciesByRevision(ctx, revisionID)
	scopes, _ := s.repo.ListScopesByRevision(ctx, revisionID)
	payload := map[string]any{
		"ruleId":      ruleID,
		"revisionId":  revisionID,
		"ruleCode":    rec.RuleCode,
		"tenantId":    rec.TenantID,
		"checksum":    artifact.Checksum,
		"current":     depToSlotMap(dep, "CURRENT"),
		"previous":    depToSlotMap(dep, "PREVIOUS"),
		"scopes":      scopeToMap(scopes),
	}
	// 带上上一个已发布版本：倒排索引是 SADD 语义，dispatcher 需要据此把旧
	// revision 摘除，否则旧版本会继续参与判读（同一 rule_id 产出多行结果）。
	if prevRev, _ := s.repo.GetPublishedRevisionID(ctx, ruleID); prevRev != nil && *prevRev != revisionID {
		payload["previousRevisionId"] = *prevRev
	}
	// 计算下一个 event_version
	nextVer, _ := s.repo.GetNextOutboxVersion(ctx, ruleID)

	outbox := &OutboxEvent{
		TenantID:     rec.TenantID,
		AggregateID:  ruleID,
		EventType:    "RULE_PUBLISHED",
		EventVersion: nextVer,
		Payload:      payload,
	}
	return s.repo.Publish(ctx, ruleID, revisionID, artifact, operator, outbox)
}

// depToSlotMap 把 dependency 列表转 { code: slotIndex }。
func depToSlotMap(deps []rule.DependencyRecord, access string) map[string]int {
	out := map[string]int{}
	for _, d := range deps {
		if d.AccessType == access {
			out[d.ParameterCode] = d.SlotIndex
		}
	}
	return out
}

func scopeToMap(scopes []rule.ScopeRecord) []map[string]string {
	out := make([]map[string]string, 0, len(scopes))
	for _, s := range scopes {
		out = append(out, map[string]string{
			"scopeType":  s.ScopeType,
			"scopeValue": s.ScopeValue,
		})
	}
	return out
}

// ruleIndexPayload 构造索引维护所需的 outbox payload。
//
// dispatcher 依赖 current / previous / scopes 才知道要操作哪些索引 key：
// 缺了这些字段，RULE_PUBLISHED 加不进索引、RULE_DISABLED 也删不掉索引。
func (s *Service) ruleIndexPayload(ctx context.Context, ruleID, revisionID int64, ruleCode, tenantID string) map[string]any {
	dep, _ := s.repo.ListDependenciesByRevision(ctx, revisionID)
	scopes, _ := s.repo.ListScopesByRevision(ctx, revisionID)
	return map[string]any{
		"ruleId":     ruleID,
		"revisionId": revisionID,
		"ruleCode":   ruleCode,
		"tenantId":   tenantID,
		"current":    depToSlotMap(dep, "CURRENT"),
		"previous":   depToSlotMap(dep, "PREVIOUS"),
		"scopes":     scopeToMap(scopes),
	}
}

// =============================================================
// 状态切换
// =============================================================

// Disable 禁用规则（保留发布版本但脱离索引）。
func (s *Service) Disable(ctx context.Context, ruleID int64, operator string) error {
	rec, err := s.repo.GetRuleByID(ctx, ruleID)
	if err != nil {
		return err
	}
	if rec == nil {
		return ErrRuleNotFound
	}
	if err := s.repo.SetRuleStatus(ctx, ruleID, "DISABLED", operator); err != nil {
		return err
	}
	// 写 Outbox 让 dispatcher 移除索引
	if pubRev, _ := s.repo.GetPublishedRevisionID(ctx, ruleID); pubRev != nil {
		payload := s.ruleIndexPayload(ctx, ruleID, *pubRev, rec.RuleCode, rec.TenantID)
		ver, _ := s.repo.GetNextOutboxVersion(ctx, ruleID)
		_ = s.repo.AppendOutbox(ctx, &OutboxEvent{
			TenantID:     rec.TenantID,
			AggregateID:  ruleID,
			EventType:    "RULE_DISABLED",
			EventVersion: ver,
			Payload:      payload,
		})
	}
	return nil
}

// Enable 重新启用。
func (s *Service) Enable(ctx context.Context, ruleID int64, operator string) error {
	rec, err := s.repo.GetRuleByID(ctx, ruleID)
	if err != nil {
		return err
	}
	if rec == nil {
		return ErrRuleNotFound
	}
	pubRev, _ := s.repo.GetPublishedRevisionID(ctx, ruleID)
	if pubRev == nil {
		return fmt.Errorf("规则没有发布版本，无法启用")
	}
	if err := s.repo.SetRuleStatus(ctx, ruleID, "PUBLISHED", operator); err != nil {
		return err
	}
	ver, _ := s.repo.GetNextOutboxVersion(ctx, ruleID)
	_ = s.repo.AppendOutbox(ctx, &OutboxEvent{
		TenantID:     rec.TenantID,
		AggregateID:  ruleID,
		EventType:    "RULE_PUBLISHED",
		EventVersion: ver,
		Payload:      s.ruleIndexPayload(ctx, ruleID, *pubRev, rec.RuleCode, rec.TenantID),
	})
	return nil
}

// Delete 真删除一条规则。
//
// 流程：先取 ruleCode/tenant → 写 Outbox（让 dispatcher 移除 Redis 索引）
//       → HardDelete（级联清空 revision / dependency / scope / outbox 自身）→ 事务提交。
//
// judge_evaluation_result 不级联删除（审计保留）。
func (s *Service) Delete(ctx context.Context, ruleID int64, _ string) error {
	rec, err := s.repo.GetRuleByID(ctx, ruleID)
	if err != nil {
		return err
	}
	if rec == nil {
		return ErrRuleNotFound
	}
	// 1) 写 Outbox 通知 dispatcher 移除 Redis 倒排索引（在 HardDelete 之前）。
	//    outbox 写入与 HardDelete 不在同一事务——若 HardDelete 失败，Outbox 不会派发
	//    虚假事件；下次重试会再写一次（idempotent，dispatcher 收到找不到的 ruleId
	//    会安全忽略，因为 SREM 本身是幂等的）。
	ver, _ := s.repo.GetNextOutboxVersion(ctx, ruleID)
	if err := s.repo.AppendOutbox(ctx, &OutboxEvent{
		TenantID:    rec.TenantID,
		AggregateID: ruleID,
		EventType:   "RULE_DELETED",
		EventVersion: ver,
		Payload: map[string]any{
			"ruleId":   ruleID,
			"ruleCode": rec.RuleCode,
		},
	}); err != nil {
		return err
	}
	// 2) 硬删除主表 + revision + dependency + scope + 已存在的 outbox。
	if _, err := s.repo.HardDelete(ctx, ruleID); err != nil {
		return err
	}
	return nil
}

// =============================================================
// 列表 / 详情
// =============================================================

// ListRules 列表 + 统计。
func (s *Service) ListRules(ctx context.Context, q ListRuleReq) (*RuleListResp, error) {
	rows, total, err := s.repo.ListRules(ctx, q)
	if err != nil {
		return nil, err
	}
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	list := make([]RuleListItem, 0, len(rows))
	for _, r := range rows {
		paramCount := 0
		if r.CurrentRevisionID != nil {
			deps, _ := s.repo.ListDependenciesByRevision(ctx, *r.CurrentRevisionID)
			paramCount = len(deps)
		}
		list = append(list, RuleListItem{
			ID:                 strconv.FormatInt(r.ID, 10),
			RuleCode:           r.RuleCode,
			RuleName:           r.RuleName,
			Status:             r.Status,
			Priority:           r.Priority,
			MissingDataPolicy:  r.MissingDataPolicy,
			CurrentRevision:    r.CurrentRevisionID,
			ParamCount:         paramCount,
			// Status / ReadableExpression 由 repository.ListRules 一次性 LEFT JOIN 带回：
			//   - 状态取最后一个参数规则版本（current_revision_id 指向）的状态；
			//   - 可读表达式取当前版本；
			//   - 二者皆空（极少见，例如草稿刚创建未编译）时为空串，前端降级为「-」。
			ReadableExpression: r.ReadableExpression,
			// SatelliteCode 由 ListRules 主 SELECT 的 LEFT JOIN b_satellite 带出；
			// 规则未绑定卫星时为空字符串。
			SatelliteCode:      r.SatelliteCode,
			SatelliteID:        formatSatelliteIDPtr(r.SatelliteID),
			CreatedAt:          parseTime(r.CreatedAt),
			UpdatedAt:          parseTime(r.UpdatedAt),
		})
	}
	totalAll, pubAll, draftAll, disabledAll, _ := s.repo.Stats(ctx)
	codeCount, _ := s.repo.CountDistinctPublishedParameterCodes(ctx)
	return &RuleListResp{
		Total:    total,
		Page:     page,
		PageSize: pageSize,
		List:     list,
		Stats: RuleStats{
			Total:          totalAll,
			Published:      pubAll,
			Draft:          draftAll,
			Disabled:       disabledAll,
			ParameterCodes: codeCount,
		},
	}, nil
}

// ListPublishedParameterCodes 列出所有发布规则涉及的 distinct parameter_code。
func (s *Service) ListPublishedParameterCodes(ctx context.Context) ([]string, error) {
	return s.repo.ListPublishedParameterCodes(ctx)
}

// RuleDetail 取规则详情。
//
// 数据完整性保证：草稿/发布版本的 revision 一定能查到（DB FK 约束）。
// 一旦查不到说明数据损坏 / 事务异常，应当报错而不是返回不完整的 resp
// （返回 DraftRuleTree=nil 会让前端 treeFromBackend 兜底成 "empty condition"，
// 表面上像回显成功实际是脏数据 —— 这正是「草稿保存后无法回显」的根因）。
func (s *Service) RuleDetail(ctx context.Context, ruleID int64) (*RuleDetailResp, error) {
	rec, err := s.repo.GetRuleByID(ctx, ruleID)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, ErrRuleNotFound
	}
	out := &RuleDetailResp{
		Rule: RuleListItem{
			ID:                 strconv.FormatInt(rec.ID, 10),
			RuleCode:           rec.RuleCode,
			RuleName:           rec.RuleName,
			Status:             rec.Status,
			Priority:           rec.Priority,
			MissingDataPolicy:  rec.MissingDataPolicy,
			CurrentRevision:    rec.CurrentRevisionID,
			SatelliteCode:      rec.SatelliteCode,
			SatelliteID:        formatSatelliteIDPtr(rec.SatelliteID),
			CreatedAt:          parseTime(rec.CreatedAt),
			UpdatedAt:          parseTime(rec.UpdatedAt),
		},
	}
	if rec.CurrentRevisionID != nil {
		rev, err := s.repo.GetRevisionByID(ctx, *rec.CurrentRevisionID)
		if err != nil {
			return nil, err
		}
		// 草稿存在指针但 revision 找不到 —— 真实存在的数据完整性问题，必须暴露给前端。
		if rev == nil {
			return nil, fmt.Errorf("规则 %d 的当前 revision %d 缺失：%w",
				ruleID, *rec.CurrentRevisionID, ErrRuleNotFound)
		}
		if len(rev.RuleTreeJSON) == 0 {
			return nil, fmt.Errorf("规则 %d 的当前 revision %d 条件树为空：%w",
				ruleID, *rec.CurrentRevisionID, ErrRuleNotFound)
		}
		var tree rule.RuleNode
		if err := json.Unmarshal(rev.RuleTreeJSON, &tree); err != nil {
			return nil, fmt.Errorf("规则 %d 的当前 revision %d 条件树反序列化失败：%w",
				ruleID, *rec.CurrentRevisionID, err)
		}
		out.DraftRuleTree = &tree
		out.DraftReadable = rev.ReadableExpression
	}
	// 当前发布版本：规则最后发布过的版本（revision 状态为 PUBLISHED），
	// 不再依赖已删除的 published_revision_id 指针。
	pubRevID, _ := s.repo.GetPublishedRevisionID(ctx, ruleID)
	if pubRevID != nil {
		rev, err := s.repo.GetRevisionByID(ctx, *pubRevID)
		if err != nil {
			return nil, err
		}
		if rev != nil {
			var tree rule.RuleNode
			if err := json.Unmarshal(rev.NormalizedRuleTreeJSON, &tree); err != nil {
				return nil, fmt.Errorf("规则 %d 的发布 revision %d 条件树反序列化失败：%w",
					ruleID, *pubRevID, err)
			}
			out.PublishedRuleTree = &tree
			out.PublishedReadable = rev.ReadableExpression
			out.PublishedSlot = rev.SlotExpression
			out.PublishedChecksum = rev.ExpressionChecksum
			var dep rule.Dependency
			_ = json.Unmarshal(rev.DependencyJSON, &dep)
			out.PublishedDep = &dep
			var sm rule.SlotMapping
			_ = json.Unmarshal(rev.SlotMappingJSON, &sm)
			out.PublishedSlots = &sm
		}
		// scope
		scopes, _ := s.repo.ListScopesByRevision(ctx, *pubRevID)
		out.Scope = make([]rule.ScopeItem, 0, len(scopes))
		for _, sc := range scopes {
			out.Scope = append(out.Scope, rule.ScopeItem{ScopeType: sc.ScopeType, ScopeValue: sc.ScopeValue})
		}
	}
	return out, nil
}

// ListRevisions 取历史。
func (s *Service) ListRevisions(ctx context.Context, ruleID int64) ([]RevisionHistoryItem, error) {
	rows, err := s.repo.ListRevisions(ctx, ruleID)
	if err != nil {
		return nil, err
	}
	out := make([]RevisionHistoryItem, 0, len(rows))
	for _, r := range rows {
		it := RevisionHistoryItem{
			ID:         r.ID,
			RevisionNo: r.RevisionNo,
			Status:     r.Status,
			Checksum:   r.ExpressionChecksum,
			CreatedBy:  r.CreatedBy,
			CreatedAt:  parseTime(r.CreatedAt),
		}
		if r.PublishedBy != nil {
			it.PublishedBy = r.PublishedBy
		}
		if r.PublishedAt != nil {
			t, _ := time.Parse(time.RFC3339Nano, *r.PublishedAt)
			if !t.IsZero() {
				it.PublishedAt = &t
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// =============================================================
// 模拟运行（不写库，不读 Redis）
// =============================================================

// Simulate 用入参当前/上一值在内存中执行一次。
func (s *Service) Simulate(ctx context.Context, req SimulateReq) (*SimulateResp, error) {
	known, err := s.knownCodes(ctx)
	if err != nil {
		return nil, err
	}
	def := rule.RuleDefinition{
		TenantID:          "",
		RuleCode:          req.RuleCode,
		RuleName:          "simulate",
		MissingDataPolicy: orDefault(req.MissingDataPolicy, "ON_ACCESS"),
		RuleTree:          req.RuleTree,
		Scope:             req.Scope,
	}
	artifact, program, err := s.compiler.ValidateAndCompile(def, rule.NewValidator(known))
	if err != nil {
		var ve *rule.ValidateErrors
		if errorsAs(err, &ve) {
			return &SimulateResp{Status: "INVALID", ReasonCode: "VALIDATION_FAILED", Message: strings.Join(ve.Errors, "; ")}, nil
		}
		return nil, fmt.Errorf("%w: %v", ErrCompile, err)
	}

	env := buildEnvFromMap(artifact.SlotMapping, req.Current, req.Previous)
	start := time.Now()
	out, runErr := expr.Run(program, env)
	us := time.Since(start).Microseconds()
	if runErr != nil {
		var ue *exprhost.UnknownError
		if errorsAs(runErr, &ue) {
			return &SimulateResp{
				Status: string(model.StatusUnknown), ReasonCode: ue.ReasonCode, Message: ue.Message,
				SlotExpression: artifact.SlotExpression, DurationUs: us,
			}, nil
		}
		return &SimulateResp{
			Status: string(model.StatusError), ReasonCode: "EXPRESSION_EXECUTION_ERROR", Message: runErr.Error(),
			SlotExpression: artifact.SlotExpression, DurationUs: us,
		}, nil
	}
	matched, ok := out.(bool)
	if !ok {
		return &SimulateResp{
			Status: string(model.StatusError), ReasonCode: "BOOLEAN_RESULT_REQUIRED",
			Message: fmt.Sprintf("expected bool, got %T", out),
			SlotExpression: artifact.SlotExpression, DurationUs: us,
		}, nil
	}
	if matched {
		t := true
		return &SimulateResp{Status: string(model.StatusPass), Matched: &t, ReasonCode: "EXPRESSION_MATCHED",
			SlotExpression: artifact.SlotExpression, DurationUs: us}, nil
	}
	f := false
	return &SimulateResp{Status: string(model.StatusFail), Matched: &f, ReasonCode: "EXPRESSION_NOT_MATCHED",
		SlotExpression: artifact.SlotExpression, DurationUs: us}, nil
}

func orDefault(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

func buildEnvFromMap(slots rule.SlotMapping, current, previous map[string]float64) model.JudgeEnv {
	env := model.JudgeEnv{
		C: make([]model.JudgeValue, len(slots.CurrentSlots)),
		// 2026-08 重构：UI 固定当前值，不再产生 P 槽位；保留 env.P 字段以兼容 engine 接口。
	}
	for i, s := range slots.CurrentSlots {
		v := current[s.ParameterCode]
		env.C[i] = model.JudgeValue{
			ParameterCode: s.ParameterCode,
			Value:         v,
			Exists:        true,
			QualityOK:     true,
		}
	}
	// 旧版本若 previous map 仍提供参数（不会发生，UI 已删除入口），保持 0 值兜底。
	for code, v := range previous {
		_ = code
		_ = v
	}
	return env
}

// =============================================================
// helpers
// =============================================================

func (s *Service) knownCodes(ctx context.Context) (map[string]struct{}, error) {
	if s.lookup == nil {
		return map[string]struct{}{}, nil
	}
	return s.lookup.ListEnabledCodes(ctx)
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05.000", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func errorsAs(err error, target any) bool {
	for err != nil {
		if v, ok := target.(*(*rule.ValidateErrors)); ok {
			if ve, ok2 := err.(*rule.ValidateErrors); ok2 {
				*v = ve
				return true
			}
		}
		if v, ok := target.(*(*exprhost.UnknownError)); ok {
			if ue, ok2 := err.(*exprhost.UnknownError); ok2 {
				*v = ue
				return true
			}
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// =============================================================
// 错误占位（与 shared/errors 风格不同：这里给业务级 sentinel）
// =============================================================

// ErrCompile 编译失败。
var ErrCompile = fmt.Errorf("compile failed")

// ErrRuleNotFound 规则不存在。
var ErrRuleNotFound = fmt.Errorf("rule not found")

// =============================================================
// 内部（避免 math 包未用告警）
// =============================================================

var _ = math.IsNaN
var _ = sql.ErrNoRows
var _ = vm.Program{}
