// Package rule 提供判读中心条件树领域模型。
//
// 与设计文档 §5.2 对齐：节点类型 GROUP / CONDITION；所有 NUMBER 数据，
// 因此常量使用 float64 而非 Any；JSON 字段名严格按文档。
package rule

import "encoding/json"

// NodeType 节点类型。
type NodeType string

const (
	NodeTypeGroup     NodeType = "GROUP"
	NodeTypeCondition NodeType = "CONDITION"
)

// GroupConnector GROUP 节点连接词。
type GroupConnector string

const (
	ConnectorAll GroupConnector = "ALL"
	ConnectorAny GroupConnector = "ANY"
)

// CompareOperator 比较算子（11 种，按父类分组）。
//
// 设计要点：
//   - UI 已固定"当前值"语义，删除 AccessType / 上一值概念；
//   - 每个算子的入参通过 ConditionNode.Params 命名空间（v01/v02/v03）承载；
//   - 算子语义由 exprhost 宿主函数实现（一一对应）。
type CompareOperator string

const (
	// === 计数类 ===
	// OperatorModAdd 模加：v01=步长；v02=下限；v03=上限。
	// 语义：(v - v02) % v01 == 0 且 v ∈ [v02, v03]。
	OperatorModAdd CompareOperator = "mod_add"

	// === 阈值类 ===
	// OperatorInRange  范围内（闭区间）：v01=下限；v02=上限。
	OperatorInRange CompareOperator = "in_range"
	// OperatorOutOfRange 范围外（开区间补集）：v01=下限；v02=上限。
	OperatorOutOfRange CompareOperator = "out_of_range"
	// OperatorGte 大于等于：v01=设定值。
	OperatorGte CompareOperator = "gte"
	// OperatorLte 小于等于：v01=设定值。
	OperatorLte CompareOperator = "lte"

	// === 状态类 ===
	// OperatorInValues    给定值命中：v01=设定值（多个用英文逗号 "," 分隔）。
	OperatorInValues CompareOperator = "in_values"
	// OperatorNotInValues 给定值未命中：v01=设定值（多个用英文逗号 "," 分隔）。
	OperatorNotInValues CompareOperator = "not_in_values"

	// === 趋势类（本期占位实现，详见 exprhost/functions.go TODO） ===
	// OperatorIncreasing 递增：无入参。TODO: 接入历史窗口。
	OperatorIncreasing CompareOperator = "increasing"
	// OperatorDecreasing 递减：无入参。TODO: 接入历史窗口。
	OperatorDecreasing CompareOperator = "decreasing"

	// === 更新类 ===
	// OperatorUpdate    更新（永远 true）：无入参。
	OperatorUpdate CompareOperator = "update"
	// OperatorSkipUpdate 不更新（永远 false）：无入参。
	OperatorSkipUpdate CompareOperator = "skip_update"
)

// ParameterOperand 引用一个参数的「当前」值（已删除 AccessType：UI 固定为当前值）。
type ParameterOperand struct {
	ParameterCode string `json:"parameterCode"`
}

// ConditionNode 单条数值判读条件。
//
// 新结构（2026-08 重构）：
//   - 算子由 CompareOperator 标识（11 种）；
//   - 入参通过 Params 命名空间承载（v01/v02/v03 字符串，按算子不同含义不同）；
//   - 不再有 Right/Lower/Upper/RightMode 等冗余字段；
//   - 左值仅含 parameterCode（已删除 AccessType）。
type ConditionNode struct {
	Left     ParameterOperand `json:"left"`
	Operator CompareOperator  `json:"operator"`
	// Params 算子入参；键仅出现该算子实际需要的 v0x 命名。
	// 序列化时只含真实出现的键（如 mod_add 含 v01/v02/v03，gte 仅含 v01，increasing 不含任何键）。
	Params map[string]string `json:"params,omitempty"`
}

// GroupNode GROUP 节点的连接词与子节点。
type GroupNode struct {
	Connector GroupConnector `json:"connector"`
	Children  []RuleNode     `json:"children"`
}

// RuleNode 条件树统一节点。
type RuleNode struct {
	ID   string    `json:"id"`
	Type NodeType  `json:"type"`
	// Negated true 时整节点取反（GROUP 整组 / CONDITION 单条件），与文档 §5.1 一致。
	Negated   bool          `json:"negated,omitempty"`
	Group     *GroupNode    `json:"group,omitempty"`
	Condition *ConditionNode `json:"condition,omitempty"`
}

// ParameterLookup 用于校验器查询参数是否存在。
//
// 文档 §16：发布时后端必须校验所有参数在 b_param 中存在且启用；
// 其它模块不依赖本接口，避免循环依赖。
type ParameterLookup interface {
	ParameterExists(tenantID, code string) (bool, error)
}

// ParameterMeta 仅保留校验需要的元数据（避免引入 b_param 模型）。
type ParameterMeta struct {
	Code    string
	Enabled bool
}

// Marshal / Unmarshal 委托标准库；RuleNode 通过结构体 tag 自动处理。

// NormalizedRuleTree 规范化后的条件树（顺序保留、枚举大写、float64 标准化）。
type NormalizedRuleTree = RuleNode

// SlotMapping 槽位分配（按 parameterCode 字典序）。
// 新结构（2026-08 重构）：只保留当前值槽位。
type SlotMapping struct {
	CurrentSlots []SlotDef `json:"currentSlots"`
}

// SlotDef 槽位定义。
type SlotDef struct {
	SlotIndex     int    `json:"slotIndex"`
	ParameterCode string `json:"parameterCode"`
}

// Dependency 依赖摘要。
// 新结构（2026-08 重构）：只保留当前值依赖。
type Dependency struct {
	CurrentCodes []string `json:"currentCodes"`
}

// CompileArtifact 服务端编译产物。
type CompileArtifact struct {
	NormalizedTree    *NormalizedRuleTree `json:"normalizedTree"`
	ReadableExpression string              `json:"readableExpression"`
	SlotExpression     string              `json:"slotExpression"`
	Dependency         Dependency          `json:"dependency"`
	SlotMapping        SlotMapping         `json:"slotMapping"`
	Checksum           string              `json:"checksum"`
	ValidationWarnings []string            `json:"validationWarnings,omitempty"`
}

// RuleDefinition 草稿/发布修订版本的业务入参（与文档 §6.3 字段一致）。
type RuleDefinition struct {
	// TenantID 在 service 层从 JWT 注入；校验器/编译器不感知。
	TenantID         string      `json:"-"`
	RuleCode         string      `json:"ruleCode"`
	RuleName         string      `json:"ruleName"`
	Priority         int         `json:"priority"`
	MissingDataPolicy string      `json:"missingDataPolicy"` // ON_ACCESS / REQUIRE_ALL
	RuleTree         *RuleNode   `json:"ruleTree"`
	Scope            []ScopeItem `json:"scope"`

	// SatelliteCode 目标卫星的业务编码（前端传入）。
	// service 层按 b_satellite.satellite_code 反查 satelliteId 并落库；
	// 空字符串或查不到时 satellite_id 保持 NULL，向后兼容存量规则。
	// 注意：编译/校验/判读执行均不感知此字段，规则本身只依赖 parameterCode。
	SatelliteCode    string      `json:"satelliteCode"`

	// SatelliteID service 层根据 SatelliteCode 反查后写入；Repository 直接读取。
	// 为 nil 时表示「未绑定卫星」（satellite_id 列写 NULL）。
	SatelliteID      *int64      `json:"-"`
}

// TenantIDFromScope 兼容 service 注入（返回 d.TenantID）。
func (d RuleDefinition) TenantIDFromScope() string { return d.TenantID }

// ScopeItem 作用域条目。
type ScopeItem struct {
	ScopeType  string `json:"scopeType"`  // DEVICE / ALL_DEVICES
	ScopeValue string `json:"scopeValue"` // DEVICE → deviceId；ALL_DEVICES → '*'
}

// RuleRecord 数据库主表行。
type RuleRecord struct {
	ID                   int64  `db:"id"`
	TenantID             string `db:"tenant_id"`
	RuleCode             string `db:"rule_code"`
	RuleName             string `db:"rule_name"`
	Status               string `db:"status"`
	Priority             int    `db:"priority"`
	MissingDataPolicy    string `db:"missing_data_policy"`
	CurrentRevisionID    *int64 `db:"current_revision_id"`
	CreatedBy            string `db:"created_by"`
	CreatedAt            string `db:"created_at"`
	UpdatedBy            string `db:"updated_by"`
	UpdatedAt            string `db:"updated_at"`
	RowVersion           int64  `db:"row_version"`
	// ReadableExpression 由 repository.ListRules 一次性 LEFT JOIN 带回：
	//   - 规则当前版本（current_revision_id 指向的 revision）的可读表达式；
	//   - 状态为 PUBLISHED 时即为已发布表达式，否则为草稿表达式；
	// 该字段不入主键表，但前端列表「判读条件」列需要它，service.go 透传到 RuleListItem 即可。
	ReadableExpression   string `db:"readable_expression"`
	// SatelliteID 与 SatelliteCode 由 repository.GetRuleByID/列表查询带出。
	// SatelliteID 为可空外键；SatelliteCode 仅当 LEFT JOIN b_satellite 时填充。
	SatelliteID        *int64 `db:"satellite_id"`
	SatelliteCode      string `db:"satellite_code"`
}

// RevisionRecord 数据库修订版本表行。
type RevisionRecord struct {
	ID                            int64           `db:"id"`
	RuleID                        int64           `db:"rule_id"`
	RevisionNo                    int             `db:"revision_no"`
	Status                        string          `db:"status"`
	EngineType                    string          `db:"engine_type"`
	ExprVersion                   string          `db:"expr_version"`
	CompilerVersion               string          `db:"compiler_version"`
	HostRegistryVersion           string          `db:"host_registry_version"`
	NormalizationPolicyVersion     string          `db:"normalization_policy_version"`
	MissingDataPolicy             string          `db:"missing_data_policy"`
	RuleTreeJSON                  json.RawMessage `db:"rule_tree_json"`
	NormalizedRuleTreeJSON        json.RawMessage `db:"normalized_rule_tree_json"`
	ReadableExpression            string          `db:"readable_expression"`
	SlotExpression                string          `db:"slot_expression"`
	DependencyJSON                json.RawMessage `db:"dependency_json"`
	SlotMappingJSON               json.RawMessage `db:"slot_mapping_json"`
	ExpressionChecksum            string          `db:"expression_checksum"`
	ValidationResultJSON          *json.RawMessage `db:"validation_result_json"`
	CreatedBy                     string          `db:"created_by"`
	CreatedAt                     string          `db:"created_at"`
	PublishedBy                   *string         `db:"published_by"`
	PublishedAt                   *string         `db:"published_at"`
}

// DependencyRecord 数据库依赖表行。
type DependencyRecord struct {
	RevisionID    int64  `db:"revision_id"`
	AccessType    string `db:"access_type"`
	ParameterCode string `db:"parameter_code"`
	SlotIndex     int    `db:"slot_index"`
}

// ScopeRecord 数据库作用域表行。
type ScopeRecord struct {
	ID         int64  `db:"id"`
	RevisionID int64  `db:"revision_id"`
	TenantID   string `db:"tenant_id"`
	ScopeType  string `db:"scope_type"`
	ScopeValue string `db:"scope_value"`
	CreatedAt  string `db:"created_at"`
}

// EvaluationResultRecord 数据库判读结果表行。
type EvaluationResultRecord struct {
	ID                     int64           `db:"id"`
	TenantID               string          `db:"tenant_id"`
	DeviceID               string          `db:"device_id"`
	RuleID                 int64           `db:"rule_id"`
	RevisionID             int64           `db:"revision_id"`
	RuleCode               string          `db:"rule_code"`
	ExpressionChecksum     string          `db:"expression_checksum"`
	TriggerEventID         string          `db:"trigger_event_id"`
	TriggerParameterCode   string          `db:"trigger_parameter_code"`
	TriggerSampleTime      string          `db:"trigger_sample_time"`
	EvaluationStatus       string          `db:"evaluation_status"`
	Matched                *bool           `db:"matched"`
	ReasonCode             string          `db:"reason_code"`
	Message                *string         `db:"message"`
	SnapshotJSON           json.RawMessage `db:"snapshot_json"`
	DurationMicroseconds   int64           `db:"duration_microseconds"`
	EngineType             string          `db:"engine_type"`
	ExprVersion            string          `db:"expr_version"`
	HostRegistryVersion    string          `db:"host_registry_version"`
	TraceID                *string         `db:"trace_id"`
	CreatedAt              string          `db:"created_at"`
}
