// Package fault_disposal - dto.go: HTTP DTO 与业务错误码。
package fault_disposal

import (
	"encoding/json"
	"time"
)

// =============================================================
// 业务错误码（4xxyy / 5xxyy，前两位对齐 HTTP 语义）
// =============================================================

const (
	// CodeInvalidArgument 通用参数错误（与 shared/errors 一致）。
	CodeInvalidArgument = 40000
	// CodeInvalidRequest 请求体结构不正确。
	CodeInvalidRequest = 40010
	// CodeValidateFailed 发布前校验未通过（参数白名单 / 结构非法等）。
	CodeValidateFailed = 40020
	// CodeFlowNotFound 故障处置流程不存在。
	CodeFlowNotFound = 40401
	// CodeRevisionNotFound 修订版本不存在。
	CodeRevisionNotFound = 40402
	// CodeFlowConflict 故障编号冲突。
	CodeFlowConflict = 40901
	// CodeFlowInvalidStatus 当前状态不允许该操作。
	CodeFlowInvalidStatus = 40902
	// CodeInternal 内部错误。
	CodeInternal = 50000
)

// =============================================================
// 入参 DTO
// =============================================================

// FaultInfoDTO 故障基础信息（对应前端 FaultInfo，整个对象原样存入 fault_info_json）。
type FaultInfoDTO struct {
	FaultType            string `json:"faultType"            binding:"omitempty,max=2"`
	FaultSeq             string `json:"faultSeq"`
	FaultNo              string `json:"faultNo"              binding:"required,max=16"`
	SatelliteCode        string `json:"satelliteCode"        binding:"omitempty,max=32"`
	FaultName            string `json:"faultName"            binding:"required,max=256"`
	FaultLevel           string `json:"faultLevel"           binding:"omitempty,max=32"`
	SubSystem            string `json:"subSystem"            binding:"omitempty,max=128"`
	RelatedSubSystem     string `json:"relatedSubSystem"`
	HandlingMethod       string `json:"handlingMethod"`
	UsedBefore           string `json:"usedBefore"`
	OccurPhase           string `json:"occurPhase"`
	HandlingProcedure    string `json:"handlingProcedure"`
	HandlingRequirements string `json:"handlingRequirements"`
	RiskAnalysis         string `json:"riskAnalysis"`
}

// SaveFlowReq 新建 / 更新故障处置流程。
//
// Nodes 用 json.RawMessage 承载：流程树是异构节点数组（fault / judge / command），
// 后端需要保真存储（原样进 flow_tree_json），同时另解析一份用于提取参数引用。
type SaveFlowReq struct {
	Fault         FaultInfoDTO    `json:"fault"     binding:"required"`
	Nodes         json.RawMessage `json:"nodes"`
	// Status 目标状态：DRAFT（存草稿，默认）/ PUBLISHED（保存并发布）。
	Status        string `json:"status"`
	SatelliteCode string `json:"satelliteCode" binding:"omitempty,max=32"`
	// YAMLText 由前端渲染（渲染器唯一在前端，避免双向实现漂移）；发布时必填。
	YAMLText        string `json:"yamlText"`
	MarkdownText    string `json:"markdownText"`
	RendererVersion string `json:"rendererVersion" binding:"omitempty,max=64"`
}

// ListFlowReq 列表查询。
type ListFlowReq struct {
	Keyword   string `form:"keyword"`
	Status    string `form:"status"`
	FaultType string `form:"faultType"`
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

// =============================================================
// 出参 DTO
// =============================================================

// FlowListItem 列表项（与前端 FaultDisposalListItem 一一对应）。
type FlowListItem struct {
	ID            string    `json:"id"`
	FaultNo       string    `json:"faultNo"`
	FaultName     string    `json:"faultName"`
	FaultType     string    `json:"faultType"`
	FaultLevel    string    `json:"faultLevel"`
	SubSystem     string    `json:"subSystem"`
	SatelliteCode string    `json:"satelliteCode"`
	Status        string    `json:"status"`
	RevisionNo    int       `json:"revisionNo"`
	JudgeCount    int       `json:"judgeCount"`
	CommandCount  int       `json:"commandCount"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// FlowListStats 列表统计。
type FlowListStats struct {
	Total     int64 `json:"total"`
	Published int64 `json:"published"`
	Draft     int64 `json:"draft"`
}

// FlowListResp 列表响应。
type FlowListResp struct {
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
	List     []FlowListItem `json:"list"`
	Stats    FlowListStats  `json:"stats"`
}

// FlowDetailResp 详情响应（列表项字段平铺 + 流程明细）。
type FlowDetailResp struct {
	FlowListItem
	// Fault / Nodes 原样透传库中的 JSONB，保证前端回显保真（含未知扩展字段）。
	Fault    json.RawMessage `json:"fault"`
	Nodes    json.RawMessage `json:"nodes"`
	YAMLText string          `json:"yamlText"`
	Checksum string          `json:"checksum"`
}

// SaveFlowResp 保存 / 发布 / 复制响应。
type SaveFlowResp struct {
	ID         string `json:"id"`
	RevisionID string `json:"revisionId"`
	RevisionNo int    `json:"revisionNo"`
	Status     string `json:"status"`
	FaultNo    string `json:"faultNo"`
	FaultName  string `json:"faultName"`
}

// DeleteFlowResp 删除响应。
type DeleteFlowResp struct {
	OK bool `json:"ok"`
}
