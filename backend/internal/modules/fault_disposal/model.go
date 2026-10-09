// Package fault_disposal - model.go: 数据库记录结构与内部输入结构。
package fault_disposal

import (
	"encoding/json"
	"time"
)

// =============================================================
// 状态常量（与 015 迁移里的 CHECK 约束一一对应）
// =============================================================

const (
	// StatusDraft 流程当前版本为草稿。
	StatusDraft = "DRAFT"
	// StatusPublished 流程当前版本已发布。
	StatusPublished = "PUBLISHED"
	// StatusDisabled 流程已停用。
	StatusDisabled = "DISABLED"
	// StatusDeleted 流程已软删除。
	StatusDeleted = "DELETED"
)

// 修订版本状态（fault_disposal_revision.status）。
const (
	RevisionDraft     = "DRAFT"
	RevisionPublished = "PUBLISHED"
	RevisionRetired   = "RETIRED"
)

// 参数引用用途（fault_disposal_param_ref.usage_type）。
const (
	UsageJudge   = "JUDGE"
	UsageMonitor = "MONITOR"
)

// =============================================================
// 数据库记录
// =============================================================

// DisposalRecord fault_disposal 行。
//
// 注意：fault_level / sub_system / satellite_code 在库中可空，
// 查询语句统一用 COALESCE(..., '') 兜底，因此这里用 string 而非 *string。
type DisposalRecord struct {
	ID                int64      `db:"id"`
	TenantID          string     `db:"tenant_id"`
	FaultNo           string     `db:"fault_no"`
	FaultType         string     `db:"fault_type"`
	FaultName         string     `db:"fault_name"`
	FaultLevel        string     `db:"fault_level"`
	SubSystem         string     `db:"sub_system"`
	SatelliteCode     string     `db:"satellite_code"`
	SatelliteID       *int64     `db:"satellite_id"`
	Status            string     `db:"status"`
	CurrentRevisionID *int64     `db:"current_revision_id"`
	JudgeCount        int        `db:"judge_count"`
	CommandCount      int        `db:"command_count"`
	CreatedBy         string     `db:"created_by"`
	CreatedAt         time.Time  `db:"created_at"`
	UpdatedBy         string     `db:"updated_by"`
	UpdatedAt         time.Time  `db:"updated_at"`
	RowVersion        int64      `db:"row_version"`

	// RevisionNo 由列表 / 详情查询 LEFT JOIN revision 带出；无版本时为 0。
	RevisionNo int `db:"revision_no"`
}

// RevisionRecord fault_disposal_revision 行。
type RevisionRecord struct {
	ID              int64           `db:"id"`
	DisposalID      int64           `db:"disposal_id"`
	RevisionNo      int             `db:"revision_no"`
	Status          string          `db:"status"`
	SchemaVersion   string          `db:"schema_version"`
	ConfigType      string          `db:"config_type"`
	RendererVersion string          `db:"renderer_version"`
	FaultInfoJSON   json.RawMessage `db:"fault_info_json"`
	FlowTreeJSON    json.RawMessage `db:"flow_tree_json"`
	FlowChecksum    string          `db:"flow_checksum"`
	YAMLText        *string         `db:"yaml_text"`
	YAMLChecksum    *string         `db:"yaml_checksum"`
	MarkdownText    *string         `db:"markdown_text"`
	CreatedBy       string          `db:"created_by"`
	CreatedAt       time.Time       `db:"created_at"`
	PublishedBy     *string         `db:"published_by"`
	PublishedAt     *time.Time      `db:"published_at"`
}

// ParamRefRecord fault_disposal_param_ref 的一行（写入用）。
type ParamRefRecord struct {
	RevisionID    int64
	UsageType     string // JUDGE / MONITOR
	NodeKey       string // 前端节点 id（judge_1 / cmd_1）
	ParameterCode string // b_param.para_code
	SignalPath    string // 展示路径快照
	Operator      string
}

// =============================================================
// 内部输入结构
// =============================================================

// SaveInput 一次「保存草稿 / 保存并发布」所需的全部落库数据。
//
// 由 Service 层组装（校验、checksum、计数、参数引用提取），Repository 只负责写入。
type SaveInput struct {
	TenantID      string
	FaultNo       string
	FaultType     string
	FaultName     string
	FaultLevel    string
	SubSystem     string
	SatelliteCode string
	SatelliteID   *int64

	// TargetStatus disposal 与 revision 的目标状态：DRAFT / PUBLISHED。
	TargetStatus string

	FaultInfoJSON json.RawMessage
	FlowTreeJSON  json.RawMessage
	FlowChecksum  string

	// YAMLText / MarkdownText 仅发布时物化；草稿为空串。
	YAMLText     string
	YAMLChecksum string
	MarkdownText string

	JudgeCount   int
	CommandCount int

	ParamRefs []ParamRefRecord

	// RendererVersion 前端 YAML / Markdown 渲染器版本；空则落库用默认值。
	RendererVersion string

	Operator string
}

// ListFilter 列表查询条件。
type ListFilter struct {
	TenantID  string
	Keyword   string
	Status    string
	FaultType string
	Page      int
	PageSize  int
}

// Stats 列表页顶部统计（不受筛选影响，与 judge 的 stats 语义一致）。
type Stats struct {
	Total     int64 `db:"total"`
	Published int64 `db:"published"`
	Draft     int64 `db:"draft"`
}
