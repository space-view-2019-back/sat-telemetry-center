// Package fault_disposal - service.go: 业务编排（校验 / 状态机 / 引用提取）。
package fault_disposal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// 渲染器契约版本：写入 fault_disposal_revision 的版本化字段。
//
// YAML / Markdown 渲染器**只存在于前端**（modules/fault-disposal/outputModel.ts），
// 后端不重复实现，避免双向实现漂移；后端负责存储渲染产物并计算校验和，
// 通过 flow_checksum / yaml_checksum 保证「模型 ↔ 产物」可验证一致。
const (
	// SchemaVersion YAML 契约版本（对应输出 yaml 的 schema_version）。
	SchemaVersion = "1.0"
	// ConfigType YAML 配置类型（对应输出 yaml 的 config_type）。
	ConfigType = "satellite_fault_disposal_flow"
	// RendererVersion 默认渲染器版本（前端可通过 rendererVersion 覆盖）。
	RendererVersion = "1.0.0"
)

// 业务 sentinel 错误（handler 用 errors.Is 语义匹配后转 HTTP 状态码）。
var (
	// ErrFlowNotFound 流程不存在。
	ErrFlowNotFound = fmt.Errorf("fault disposal flow not found")
	// ErrRevisionNotFound 修订版本不存在。
	ErrRevisionNotFound = fmt.Errorf("fault disposal revision not found")
	// ErrFaultNoConflict 故障编号冲突。
	ErrFaultNoConflict = fmt.Errorf("fault no conflict")
	// ErrValidateFailed 保存 / 发布前的校验未通过。
	ErrValidateFailed = fmt.Errorf("validate failed")
)

// SatelliteLookup 卫星反查（由 app 层注入 b_satellite 查询实现）。
//
// 为 nil 或不命中时 satellite_id 保持 NULL，不阻断流程（对齐 judge 的向后兼容策略）。
type SatelliteLookup interface {
	ResolveID(ctx context.Context, code string) (int64, bool, error)
}

// ParamLookup 遥测参数白名单（由 app 层注入 b_param 查询实现）。
type ParamLookup interface {
	ListEnabledCodes(ctx context.Context) (map[string]struct{}, error)
}

// Service 故障处置流程配置服务。
type Service struct {
	repo        *Repository
	satLookup   SatelliteLookup
	paramLookup ParamLookup
	now         func() time.Time
}

// NewService 构造 Service。
func NewService(repo *Repository, satLookup SatelliteLookup, paramLookup ParamLookup) *Service {
	return &Service{
		repo:        repo,
		satLookup:   satLookup,
		paramLookup: paramLookup,
		now:         time.Now,
	}
}

// =============================================================
// 查询
// =============================================================

// ListFlows 列表查询。
func (s *Service) ListFlows(ctx context.Context, tenantID string, req ListFlowReq) (*FlowListResp, error) {
	page := req.Page
	if page <= 0 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 10
	}
	if pageSize > 200 {
		pageSize = 200
	}

	list, total, stats, err := s.repo.ListFlows(ctx, ListFilter{
		TenantID:  tenantID,
		Keyword:   req.Keyword,
		Status:    strings.ToUpper(strings.TrimSpace(req.Status)),
		FaultType: strings.ToUpper(strings.TrimSpace(req.FaultType)),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		return nil, err
	}

	items := make([]FlowListItem, 0, len(list))
	for i := range list {
		items = append(items, toListItem(&list[i]))
	}
	return &FlowListResp{
		Total:    total,
		Page:     page,
		PageSize: pageSize,
		List:     items,
		Stats: FlowListStats{
			Total:     stats.Total,
			Published: stats.Published,
			Draft:     stats.Draft,
		},
	}, nil
}

// GetFlow 详情（含流程树与已物化的 YAML）。
func (s *Service) GetFlow(ctx context.Context, id int64) (*FlowDetailResp, error) {
	rec, err := s.repo.GetFlowByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.Status == StatusDeleted {
		return nil, ErrFlowNotFound
	}

	resp := &FlowDetailResp{FlowListItem: toListItem(rec)}

	if rec.CurrentRevisionID != nil {
		rev, err := s.repo.GetRevisionByID(ctx, *rec.CurrentRevisionID)
		if err != nil {
			return nil, err
		}
		if rev != nil {
			resp.Fault = rev.FaultInfoJSON
			resp.Nodes = rev.FlowTreeJSON
			resp.Checksum = rev.FlowChecksum
			if rev.YAMLText != nil {
				resp.YAMLText = *rev.YAMLText
			}
		}
	}
	return resp, nil
}

// =============================================================
// 写入
// =============================================================

// CreateFlow 新建流程（存草稿或一键发布）。
func (s *Service) CreateFlow(
	ctx context.Context, tenantID string, req SaveFlowReq, operator string,
) (*SaveFlowResp, error) {
	in, err := s.buildSaveInput(ctx, req, operator, tenantID)
	if err != nil {
		return nil, err
	}
	// 新建前先查重，给出比数据库唯一约束更友好的错误。
	if dupID, err := s.repo.FindFlowByFaultNo(ctx, tenantID, in.FaultNo, 0); err != nil {
		return nil, err
	} else if dupID > 0 {
		return nil, fmt.Errorf("%w: 故障编号 %s 已存在", ErrFaultNoConflict, in.FaultNo)
	}

	id, revisionID, err := s.repo.CreateFlow(ctx, in)
	if err != nil {
		return nil, err
	}
	return s.saveResult(id, revisionID, 1, in), nil
}

// UpdateFlow 更新流程（覆盖草稿 / 保存并发布）。
func (s *Service) UpdateFlow(
	ctx context.Context, id int64, tenantID string, req SaveFlowReq, operator string,
) (*SaveFlowResp, error) {
	rec, err := s.repo.GetFlowByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.Status == StatusDeleted {
		return nil, ErrFlowNotFound
	}

	in, err := s.buildSaveInput(ctx, req, operator, tenantID)
	if err != nil {
		return nil, err
	}
	if dupID, err := s.repo.FindFlowByFaultNo(ctx, tenantID, in.FaultNo, id); err != nil {
		return nil, err
	} else if dupID > 0 {
		return nil, fmt.Errorf("%w: 故障编号 %s 已被其它流程使用", ErrFaultNoConflict, in.FaultNo)
	}

	var revisionID int64
	var revisionNo int
	if in.TargetStatus == StatusPublished {
		revisionID, revisionNo, err = s.repo.PublishFlow(ctx, id, in)
	} else {
		revisionID, revisionNo, err = s.repo.SaveDraft(ctx, id, in)
	}
	if err != nil {
		return nil, err
	}
	return s.saveResult(id, revisionID, revisionNo, in), nil
}

// PublishFlow 发布。
//
// 请求体与「保存并发布」一致：YAML 由前端渲染器生成后随体提交
// （渲染器唯一在前端，后端存库并记录校验和）。
func (s *Service) PublishFlow(
	ctx context.Context, id int64, tenantID string, req SaveFlowReq, operator string,
) (*SaveFlowResp, error) {
	// 发布语义固定，忽略请求体里的 status，避免调用方误传 DRAFT。
	req.Status = StatusPublished
	return s.UpdateFlow(ctx, id, tenantID, req, operator)
}

// DuplicateFlow 复制为草稿（自动分配同类型下最小空闲流水号）。
func (s *Service) DuplicateFlow(
	ctx context.Context, id int64, tenantID, operator string,
) (*SaveFlowResp, error) {
	rec, err := s.repo.GetFlowByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.Status == StatusDeleted {
		return nil, ErrFlowNotFound
	}
	if rec.CurrentRevisionID == nil {
		return nil, ErrRevisionNotFound
	}

	rev, err := s.repo.GetRevisionByID(ctx, *rec.CurrentRevisionID)
	if err != nil {
		return nil, err
	}
	if rev == nil {
		return nil, ErrRevisionNotFound
	}

	var fault FaultInfoDTO
	if err := json.Unmarshal(rev.FaultInfoJSON, &fault); err != nil {
		return nil, fmt.Errorf("%w: 源流程基础信息解析失败: %v", ErrValidateFailed, err)
	}

	newNo, err := s.nextFaultNo(ctx, tenantID, rec.FaultType)
	if err != nil {
		return nil, err
	}
	fault.FaultNo = newNo
	fault.FaultType = rec.FaultType
	fault.FaultSeq = strings.TrimLeft(strings.TrimPrefix(newNo, rec.FaultType), "0")
	fault.FaultName = copyName(orDefault(fault.FaultName, rec.FaultName))

	in, err := s.buildSaveInput(ctx, SaveFlowReq{
		Fault:           fault,
		Nodes:           rev.FlowTreeJSON,
		Status:          StatusDraft,
		SatelliteCode:   rec.SatelliteCode,
		RendererVersion: rev.RendererVersion,
	}, operator, tenantID)
	if err != nil {
		return nil, err
	}

	newID, newRevisionID, err := s.repo.CreateFlow(ctx, in)
	if err != nil {
		return nil, err
	}
	return s.saveResult(newID, newRevisionID, 1, in), nil
}

// DeleteFlow 软删除。
func (s *Service) DeleteFlow(ctx context.Context, id int64, operator string) (*DeleteFlowResp, error) {
	rec, err := s.repo.GetFlowByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, ErrFlowNotFound
	}
	if rec.Status == StatusDeleted {
		return &DeleteFlowResp{OK: true}, nil
	}
	ok, err := s.repo.SoftDeleteFlow(ctx, id, operator)
	if err != nil {
		return nil, err
	}
	return &DeleteFlowResp{OK: ok}, nil
}

// =============================================================
// 内部：请求 → 落库输入
// =============================================================

// buildSaveInput 校验请求并组装落库数据。
func (s *Service) buildSaveInput(
	ctx context.Context, req SaveFlowReq, operator, tenantID string,
) (SaveInput, error) {
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status == "" {
		status = StatusDraft
	}
	if status != StatusDraft && status != StatusPublished {
		return SaveInput{}, fmt.Errorf("%w: status 只能为 DRAFT 或 PUBLISHED", ErrValidateFailed)
	}

	faultNo := strings.ToUpper(strings.TrimSpace(req.Fault.FaultNo))
	if !faultNoPattern.MatchString(faultNo) {
		return SaveInput{}, fmt.Errorf(
			"%w: 故障编号 %q 格式非法（应为 E 或 G + 1~3 位数字，如 E001）",
			ErrValidateFailed, req.Fault.FaultNo)
	}
	// 故障类型以编号首字母为准，避免请求体里两者不一致。
	faultType := faultNo[:1]
	req.Fault.FaultNo = faultNo
	req.Fault.FaultType = faultType

	satelliteCode := strings.TrimSpace(req.SatelliteCode)
	if satelliteCode == "" {
		satelliteCode = strings.TrimSpace(req.Fault.SatelliteCode)
	}
	req.Fault.SatelliteCode = satelliteCode

	judgeCount, commandCount, refs, err := extractFlowMeta(req.Nodes)
	if err != nil {
		return SaveInput{}, err
	}

	if status == StatusPublished {
		if strings.TrimSpace(req.YAMLText) == "" {
			return SaveInput{}, fmt.Errorf("%w: 发布必须提交由前端渲染的 yamlText", ErrValidateFailed)
		}
		// 参数白名单校验与 judge 保持一致（para_type = 11 的无用类不参与判读）。
		if err := s.validateParams(ctx, refs); err != nil {
			return SaveInput{}, err
		}
	}

	faultInfoJSON, err := json.Marshal(req.Fault)
	if err != nil {
		return SaveInput{}, fmt.Errorf("%w: 基础信息序列化失败: %v", ErrValidateFailed, err)
	}

	nodes := req.Nodes
	if len(nodes) == 0 {
		nodes = json.RawMessage("[]")
	}

	in := SaveInput{
		TenantID:      tenantID,
		FaultNo:       faultNo,
		FaultType:     faultType,
		FaultName:     strings.TrimSpace(req.Fault.FaultName),
		FaultLevel:    req.Fault.FaultLevel,
		SubSystem:     req.Fault.SubSystem,
		SatelliteCode: satelliteCode,
		SatelliteID:   s.resolveSatelliteID(ctx, satelliteCode),

		TargetStatus: status,

		FaultInfoJSON: faultInfoJSON,
		FlowTreeJSON:  nodes,
		FlowChecksum:  checksumOf(nodes),

		JudgeCount:      judgeCount,
		CommandCount:    commandCount,
		ParamRefs:       refs,
		Operator:        operator,
		RendererVersion: strings.TrimSpace(req.RendererVersion),
	}

	if status == StatusPublished {
		in.YAMLText = req.YAMLText
		in.YAMLChecksum = sha256Hex([]byte(req.YAMLText))
		in.MarkdownText = req.MarkdownText
	}
	return in, nil
}

// validateParams 校验流程引用的遥测参数是否都在 b_param 白名单内。
func (s *Service) validateParams(ctx context.Context, refs []ParamRefRecord) error {
	if s.paramLookup == nil || len(refs) == 0 {
		return nil
	}
	known, err := s.paramLookup.ListEnabledCodes(ctx)
	if err != nil {
		return err
	}
	if len(known) == 0 {
		// 白名单为空通常意味着 interpretation 尚未同步参数；不阻断保存，
		// 交由下游执行时暴露（与 judge 的「查不到即跳过」策略一致）。
		return nil
	}

	missing := make([]string, 0)
	seen := make(map[string]struct{})
	for _, ref := range refs {
		if _, ok := known[ref.ParameterCode]; ok {
			continue
		}
		if _, dup := seen[ref.ParameterCode]; dup {
			continue
		}
		seen[ref.ParameterCode] = struct{}{}
		missing = append(missing, ref.ParameterCode)
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: 参数 %s 不在 b_param 白名单内",
			ErrValidateFailed, strings.Join(missing, "、"))
	}
	return nil
}

// resolveSatelliteID 把 satelliteCode 反查为 b_satellite.id；查不到返回 nil（不阻断）。
func (s *Service) resolveSatelliteID(ctx context.Context, code string) *int64 {
	if s.satLookup == nil || strings.TrimSpace(code) == "" {
		return nil
	}
	id, ok, err := s.satLookup.ResolveID(ctx, code)
	if err != nil || !ok {
		return nil
	}
	return &id
}

// nextFaultNo 在同类型已用编号中寻找最小空闲的三位流水号。
func (s *Service) nextFaultNo(ctx context.Context, tenantID, faultType string) (string, error) {
	used, err := s.repo.ListFaultNos(ctx, tenantID, faultType)
	if err != nil {
		return "", err
	}
	taken := make(map[int]struct{}, len(used))
	for _, no := range used {
		seq, convErr := strconv.Atoi(strings.TrimLeft(strings.TrimPrefix(no, faultType), "0"))
		if convErr == nil && seq > 0 {
			taken[seq] = struct{}{}
		}
	}
	for seq := 1; seq <= 999; seq++ {
		if _, ok := taken[seq]; !ok {
			return fmt.Sprintf("%s%03d", faultType, seq), nil
		}
	}
	return "", fmt.Errorf("%w: %s 类型的三位流水号已全部占用", ErrValidateFailed, faultType)
}

func (s *Service) saveResult(id, revisionID int64, revisionNo int, in SaveInput) *SaveFlowResp {
	return &SaveFlowResp{
		ID:         strconv.FormatInt(id, 10),
		RevisionID: strconv.FormatInt(revisionID, 10),
		RevisionNo: revisionNo,
		Status:     in.TargetStatus,
		FaultNo:    in.FaultNo,
		FaultName:  in.FaultName,
	}
}

// =============================================================
// 内部：流程树解析
// =============================================================

// faultNoPattern 故障编号：E / G + 1~3 位数字。
var faultNoPattern = regexp.MustCompile(`^[EG][0-9]{1,3}$`)

// flowNodeDTO 前端 FlowNode 的通用形态（异构节点共用一个结构，缺失字段为 nil）。
type flowNodeDTO struct {
	ID                     string              `json:"id"`
	Type                   string              `json:"type"`
	ConditionConfig        *conditionConfigDTO `json:"conditionConfig"`
	MonitorConditionConfig *conditionConfigDTO `json:"monitorConditionConfig"`
}

// conditionConfigDTO 条件树配置（只取落库需要的 tree，前端交互态字段忽略）。
type conditionConfigDTO struct {
	Tree *conditionNodeDTO `json:"tree"`
}

// conditionNodeDTO 条件树节点（group / condition 两种）。
type conditionNodeDTO struct {
	Type       string             `json:"type"`
	Logic      string             `json:"logic"`
	Children   []conditionNodeDTO `json:"children"`
	SignalCode string             `json:"signalCode"`
	SignalPath string             `json:"signalPath"`
	Operator   string             `json:"operator"`
}

// extractFlowMeta 解析流程树，统计节点规模并提取参数引用。
//
// 说明：nodes 原始 JSON 会被**原样**存入 flow_tree_json（保真），
// 这里的解析只用于生成冗余计数与 fault_disposal_param_ref，
// 因此对未知扩展字段天然免疫。
func extractFlowMeta(nodes json.RawMessage) (int, int, []ParamRefRecord, error) {
	if len(nodes) == 0 {
		return 0, 0, nil, nil
	}
	var list []flowNodeDTO
	if err := json.Unmarshal(nodes, &list); err != nil {
		return 0, 0, nil, fmt.Errorf("%w: 流程节点解析失败: %v", ErrValidateFailed, err)
	}

	judgeCount, commandCount := 0, 0
	refs := make([]ParamRefRecord, 0)
	for i := range list {
		node := list[i]
		switch node.Type {
		case "judge":
			judgeCount++
			collectParamRefs(node.ConditionConfig, UsageJudge, node.ID, &refs)
		case "command":
			commandCount++
			collectParamRefs(node.MonitorConditionConfig, UsageMonitor, node.ID, &refs)
		}
	}
	return judgeCount, commandCount, refs, nil
}

// collectParamRefs 递归收集条件树中的参数引用（只收叶子条件节点）。
func collectParamRefs(
	cfg *conditionConfigDTO, usage, nodeKey string, out *[]ParamRefRecord,
) {
	if cfg == nil || cfg.Tree == nil {
		return
	}
	var walk func(n *conditionNodeDTO)
	walk = func(n *conditionNodeDTO) {
		if n == nil {
			return
		}
		if n.Type != "group" {
			code := strings.TrimSpace(n.SignalCode)
			if code != "" {
				*out = append(*out, ParamRefRecord{
					UsageType:     usage,
					NodeKey:       nodeKey,
					ParameterCode: code,
					SignalPath:    n.SignalPath,
					Operator:      n.Operator,
				})
			}
			return
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(cfg.Tree)
}

// =============================================================
// 内部：工具
// =============================================================

// toListItem 记录 → 列表项。
func toListItem(rec *DisposalRecord) FlowListItem {
	return FlowListItem{
		ID:            strconv.FormatInt(rec.ID, 10),
		FaultNo:       rec.FaultNo,
		FaultName:     rec.FaultName,
		FaultType:     rec.FaultType,
		FaultLevel:    rec.FaultLevel,
		SubSystem:     rec.SubSystem,
		SatelliteCode: rec.SatelliteCode,
		Status:        rec.Status,
		RevisionNo:    rec.RevisionNo,
		JudgeCount:    rec.JudgeCount,
		CommandCount:  rec.CommandCount,
		CreatedAt:     rec.CreatedAt,
		UpdatedAt:     rec.UpdatedAt,
	}
}

// checksumOf 计算流程树校验和（sha256）。
//
// 先反序列化为 interface{} 再重新序列化：Go 的 encoding/json 对 map 键排序，
// 因此「同一逻辑内容、不同键序」也能得到相同校验和，保证 checksum 可比较。
// 解析失败时退化为对原始字节求校验和（宁可记录，也不丢）。
func checksumOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return sha256Hex([]byte("null"))
	}
	var v interface{}
	if err := json.Unmarshal(raw, &v); err != nil {
		return sha256Hex(raw)
	}
	normalized, err := json.Marshal(v)
	if err != nil {
		return sha256Hex(raw)
	}
	return sha256Hex(normalized)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// copyName 生成副本名称（避免层层叠加后缀）。
func copyName(name string) string {
	base := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(name), "（副本）"))
	if base == "" {
		base = "未命名故障"
	}
	return base + "（副本）"
}

// orDefault 空串取默认值。
func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// currentTimestamp 当前 UTC 时间（可被测试覆盖的入口统一走 Service.now）。
func currentTimestamp() time.Time { return time.Now().UTC() }
