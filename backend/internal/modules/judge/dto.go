// Package judge - dto.go: 判读中心 HTTP DTO。
package judge

import (
	"time"

	"sat-telemetry-eval/backend/internal/modules/judge/model"
	"sat-telemetry-eval/backend/internal/modules/judge/rule"
)

// =============================================================
// 错误码（与设计文档 §50/§52 对齐 + 业务错误码）
// =============================================================

const (
	// CodeInvalidArgument 通用参数错误（与 shared/errors 一致）。
	CodeInvalidArgument = 40000
	// CodeInvalidRequest 请求体结构不正确。
	CodeInvalidRequest = 40010
	// CodeRuleNotFound 规则不存在。
	CodeRuleNotFound = 40401
	// CodeRevisionNotFound 修订版本不存在。
	CodeRevisionNotFound = 40402
	// CodeRuleConflict ruleCode 冲突。
	CodeRuleConflict = 40901
	// CodeRuleInvalidStatus 当前状态不允许该操作。
	CodeRuleInvalidStatus = 40902

	// CodeInternal 内部错误。
	CodeInternal = 50000
	// CodeCompileFailed 条件树编译失败。
	CodeCompileFailed = 50010
	// CodeDependencyUnavailable Redis / PG 不可用。
	CodeDependencyUnavailable = 50300
)

// =============================================================
// 入参 DTO
// =============================================================

// CreateRuleReq 创建规则。
//
// 规则编码可选：传空时由 Service.CreateRule 按 RULE_<unix-nano> 自动生成。
//
// SatelliteCode：业务编码，由 service 层按 b_satellite.satellite_code 反查 satelliteId 后落库；
// 传空或查不到时 satellite_id 保持 NULL（向后兼容）。
type CreateRuleReq struct {
	RuleCode          string             `json:"ruleCode"          binding:"omitempty,max=128"`
	RuleName          string             `json:"ruleName"          binding:"required,max=256"`
	Priority          int                `json:"priority"`
	MissingDataPolicy string             `json:"missingDataPolicy"`
	RuleTree          *rule.RuleNode     `json:"ruleTree"          binding:"required"`
	Scope             []rule.ScopeItem   `json:"scope"`
	SatelliteCode     string             `json:"satelliteCode"     binding:"omitempty,max=32"`
}

// UpdateRuleReq 编辑规则（覆盖草稿）。
type UpdateRuleReq struct {
	RuleName          string             `json:"ruleName"          binding:"required,max=256"`
	Priority          int                `json:"priority"`
	MissingDataPolicy string             `json:"missingDataPolicy"`
	RuleTree          *rule.RuleNode     `json:"ruleTree"          binding:"required"`
	Scope             []rule.ScopeItem   `json:"scope"`
	SatelliteCode     string             `json:"satelliteCode"     binding:"omitempty,max=32"`
}

// PublishRuleReq 一站式发布请求：服务端校验通过后直接保存（新增或覆盖草稿）并发布。
//   - ruleId 为空：视为新增，后端自动生成 ruleCode 与草稿，再发布；
//   - ruleId 非空：视为编辑已有规则，覆盖其草稿后再发布（ruleCode 不变）。
type PublishRuleReq struct {
	RuleID            string           `json:"ruleId"`
	RuleCode          string           `json:"ruleCode"          binding:"omitempty,max=128"`
	RuleName          string           `json:"ruleName"          binding:"required,max=256"`
	Priority          int              `json:"priority"`
	MissingDataPolicy string           `json:"missingDataPolicy"`
	RuleTree          *rule.RuleNode   `json:"ruleTree"          binding:"required"`
	Scope             []rule.ScopeItem `json:"scope"`
	SatelliteCode     string           `json:"satelliteCode"     binding:"omitempty,max=32"`
}

// PublishRuleResult 一站式发布返回。
type PublishRuleResult struct {
	Valid             bool   `json:"valid"`                       // 校验是否通过
	Errors            []string `json:"errors,omitempty"`          // 校验未通过时的错误信息
	RuleID            int64  `json:"ruleId"`                      // 规则 id（新增时由后端返回）
	RevisionID        int64  `json:"revisionId"`                 // 本次发布的 revision 号
	RetiredRevisionID *int64 `json:"retiredRevisionId,omitempty"` // 被退役的旧发布 revision 号
}

// ListRuleReq 规则列表查询。
type ListRuleReq struct {
	Keyword     string `form:"keyword"`
	Status      string `form:"status"`
	ParamCode   string `form:"paramCode"`
	SatelliteID *int64 `form:"satelliteId"` // 可选；按 judge_rule.satellite_id 精确过滤
	Page        int    `form:"page"`
	PageSize    int    `form:"page_size"`
}

// SimulateReq 模拟运行。
type SimulateReq struct {
	RuleCode  string             `json:"ruleCode"  binding:"required"`
	Scope     []rule.ScopeItem   `json:"scope"`
	MissingDataPolicy string      `json:"missingDataPolicy"`
	RuleTree  *rule.RuleNode     `json:"ruleTree"  binding:"required"`
	// 当前值（用于执行；key = parameterCode）
	Current map[string]float64 `json:"current"`
	// 上一值
	Previous map[string]float64 `json:"previous"`
}

// =============================================================
// 响应 DTO
// =============================================================

// RuleListItem 规则列表项。
//
// 设计要点：
//   - 列表接口不返回完整 ruleTree，避免拉取大量 JSON；
//   - 返回 `readableExpression`（已编译/已持久化的可读表达式）供前端表格
//     「判读条件」列直接展示，避免前端再做 walk-tree 求和；
//   - 表达式取自 current_revision_id 指向的当前版本（已发布规则即为发布版本）。
type RuleListItem struct {
	ID                 string    `json:"id"`
	RuleCode           string    `json:"ruleCode"`
	RuleName           string    `json:"ruleName"`
	Status             string    `json:"status"`
	Priority           int       `json:"priority"`
	MissingDataPolicy  string    `json:"missingDataPolicy"`
	CurrentRevision    *int64    `json:"currentRevisionId,omitempty"`
	ParamCount         int       `json:"paramCount"`
	ReadableExpression string    `json:"readableExpression,omitempty"`
	// SatelliteCode 透传自 LEFT JOIN b_satellite；规则未绑定卫星时为空字符串。
	SatelliteCode      string    `json:"satelliteCode,omitempty"`
	// SatelliteID 规则绑定的卫星主键（可空）；前端编辑时直接用它请求
	// /platform/satellites/{satelliteId}/tree，无需再拉全量卫星列表做 code→id 反查。
	//
	// 必须以**字符串**下发：雪花 ID 普遍超过 JS 的安全整数范围（2^53），
	// 按 JSON number 传输会被 JSON.parse 丢精度，前端拼出的 tree 接口 URL 是错的 ID。
	SatelliteID        *string   `json:"satelliteId,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// RuleListResp 列表响应。
type RuleListResp struct {
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
	List     []RuleListItem `json:"list"`
	Stats    RuleStats      `json:"stats"`
}

// RuleStats 顶部统计。
type RuleStats struct {
	Total          int `json:"total"`
	Published      int `json:"published"`
	Draft          int `json:"draft"`
	Disabled       int `json:"disabled"`
	ParameterCodes int `json:"parameterCodes"`
}

// RuleDetailResp 规则详情（含草稿树 / 发布版本）。
type RuleDetailResp struct {
	Rule              RuleListItem                 `json:"rule"`
	DraftRuleTree     *rule.RuleNode               `json:"draftRuleTree,omitempty"`
	DraftReadable     string                       `json:"draftReadableExpression,omitempty"`
	PublishedRuleTree *rule.RuleNode               `json:"publishedRuleTree,omitempty"`
	PublishedReadable string                       `json:"publishedReadableExpression,omitempty"`
	PublishedSlot     string                       `json:"publishedSlotExpression,omitempty"`
	PublishedChecksum string                       `json:"publishedChecksum,omitempty"`
	PublishedDep      *rule.Dependency             `json:"publishedDependency,omitempty"`
	PublishedSlots    *rule.SlotMapping            `json:"publishedSlotMapping,omitempty"`
	Scope             []rule.ScopeItem             `json:"scope"`
}

// RevisionHistoryItem 历史版本条目。
type RevisionHistoryItem struct {
	ID            int64     `json:"id"`
	RevisionNo    int       `json:"revisionNo"`
	Status        string    `json:"status"`
	Checksum      string    `json:"checksum"`
	CreatedBy     string    `json:"createdBy"`
	CreatedAt     time.Time `json:"createdAt"`
	PublishedBy   *string   `json:"publishedBy,omitempty"`
	PublishedAt   *time.Time `json:"publishedAt,omitempty"`
}

// ValidateResp 条件树校验响应（不写库）。
type ValidateResp struct {
	Valid             bool             `json:"valid"`
	Errors            []string         `json:"errors,omitempty"`
	Warnings          []string         `json:"warnings,omitempty"`
	ReadableExpression string          `json:"readableExpression,omitempty"`
	SlotExpression     string          `json:"slotExpression,omitempty"`
	Dependency         *rule.Dependency `json:"dependency,omitempty"`
	SlotMapping        *rule.SlotMapping `json:"slotMapping,omitempty"`
	Checksum           string          `json:"checksum,omitempty"`
}

// SimulateResp 模拟运行结果。
type SimulateResp struct {
	Status     string         `json:"status"`
	Matched    *bool          `json:"matched,omitempty"`
	ReasonCode string         `json:"reasonCode"`
	Message    string         `json:"message,omitempty"`
	SlotExpression string      `json:"slotExpression"`
	DurationUs int64          `json:"durationMicroseconds"`
}

// EvaluationListItem 判读结果列表项。
type EvaluationListItem struct {
	ID                     string    `json:"id"`
	DeviceID               string    `json:"deviceId"`
	RuleID                 string    `json:"ruleId"`
	RevisionID             string    `json:"revisionId"`
	RuleCode               string    `json:"ruleCode"`
	TriggerEventID         string    `json:"triggerEventId"`
	TriggerParameterCode   string    `json:"triggerParameterCode"`
	TriggerSampleTime      time.Time `json:"triggerSampleTime"`
	EvaluationStatus       string    `json:"evaluationStatus"`
	Matched                *bool     `json:"matched,omitempty"`
	ReasonCode             string    `json:"reasonCode"`
	Message                string    `json:"message,omitempty"`
	DurationMicroseconds   int64     `json:"durationMicroseconds"`
	CreatedAt              time.Time `json:"createdAt"`
}

// EvaluationListReq 判读结果查询。
type EvaluationListReq struct {
	RuleID     string `form:"ruleId"`
	DeviceID   string `form:"deviceId"`
	Status     string `form:"status"`
	StartTime  string `form:"startTime"`
	EndTime    string `form:"endTime"`
	Page       int    `form:"page"`
	PageSize   int    `form:"page_size"`
}

// EvaluationListResp 判读结果列表响应。
type EvaluationListResp struct {
	Total    int64               `json:"total"`
	Page     int                 `json:"page"`
	PageSize int                 `json:"pageSize"`
	List     []EvaluationListItem `json:"list"`
}

// HealthResp 健康检查。
type HealthResp struct {
	Status  string `json:"status"`
	Version int    `json:"activeIndexVersion"`
}

// 用于 internal 包之间共享的模型别名。
type (
	JudgeEvent  = model.DataEvent
	JudgeResult = model.EvaluationResult
	JudgeStatus = model.EvaluationStatus
)
