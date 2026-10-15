package interpretation

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

// =============================================================
// 错误码常量（与设计文档 4.10 节一致，扩展一个 CodeInvalidArgument 通用码）
// 所有错误码都通过 response.Fail 返回，HTTP 状态由 handler 映射。
// =============================================================

const (
	// CodeOK 业务成功。
	CodeOK = 0

	// CodeInvalidArgument 通用参数错误。
	CodeInvalidArgument = 40000

	// CodeInvalidRequest 请求体结构不正确。
	CodeInvalidRequest = 40010
	// CodeEmptyDataList dataList 为空。
	CodeEmptyDataList = 40011
	// CodeBatchSizeExceeded 批次条数超过限制。
	CodeBatchSizeExceeded = 40012
	// CodePayloadTooLarge 请求体超过限制。
	CodePayloadTooLarge = 40013
	// CodeInvalidTimestamp 时间格式错误或缺少时区。
	CodeInvalidTimestamp = 40014
	// CodeDuplicateTimestamp 同一目标子表内存在重复 insertTime。
	CodeDuplicateTimestamp = 40015
	// CodeInvalidHex 二进制数据不是合法 16 进制字符串。
	CodeInvalidHex = 40016
	// CodeFrameDataTooLong 帧数据解码后超过 1600 字节。
	CodeFrameDataTooLong = 40017
	// CodePackageDataTooLong 包数据解码后超过 500 字节。
	CodePackageDataTooLong = 40018
	// CodeInvalidType type 不是 0 或 1。
	CodeInvalidType = 40019
	// CodeInvalidParamValue 参数值不是合法有限数值。
	CodeInvalidParamValue = 40020
	// CodeInvalidProcId procId 不在白名单内或类型错误。
	CodeInvalidProcId = 40021

	// CodeConflict 资源冲突。
	CodeConflict = 40900
	// CodeIdempotencyConflict 相同请求 ID 对应不同请求体。
	CodeIdempotencyConflict = 40901

	// CodeSubtableCreateFailed TDengine 子表补建失败。
	CodeSubtableCreateFailed = 50010
	// CodeTDengineWriteFailed TDengine 数据写入失败。
	CodeTDengineWriteFailed = 50011
	// CodeDependencyUnavailable PostgreSQL 或 TDengine 暂时不可用。
	CodeDependencyUnavailable = 50300
	// CodeSatelliteNotIngested 卫星不存在（未接入）。
	CodeSatelliteNotIngested = 40022
)

// =============================================================
// 接入接口请求/响应 DTO
// =============================================================

// SyncSatelliteItem 单颗卫星请求项。
type SyncSatelliteItem struct {
	SatelliteName string             `json:"satelliteName" binding:"required,max=32"`
	SatelliteCode string             `json:"satelliteCode" binding:"required,max=32"`
	Source        int                `json:"source"        binding:"gte=0"` // 0-AIT 是合法值，不能用 required
	PackageList   []SyncPackageItem  `json:"packageList"   binding:"required"`
}

// SyncPackageItem 单个遥测包请求项。
type SyncPackageItem struct {
	PackageCode string           `json:"packageCode" binding:"required,max=32"`
	PackageName string           `json:"packageName" binding:"required,max=32"`
	ParamList   []SyncParamItem  `json:"paramList"   binding:"required"`
}

// SyncParamItem 单个参数请求项。
type SyncParamItem struct {
	ParamCode string `json:"paramCode" binding:"required,max=32"`
	ParamName string `json:"paramName" binding:"required,max=32"`
	ProcID    int    `json:"procId"`                       // 0 不是合法值，由 service 校验
	ProcDesc  string `json:"procDesc"  binding:"required,max=100"`
}

// SyncSatelliteResult 单颗卫星处理结果。
type SyncSatelliteResult struct {
	Index           int    `json:"index"`
	SatelliteCode   string `json:"satelliteCode"`
	Success         bool   `json:"success"`
	SatelliteID     string `json:"satelliteId,omitempty"`
	ErrorCode       int    `json:"errorCode,omitempty"`
	ErrorMessage    string `json:"errorMessage,omitempty"`
	CreatedPackages int    `json:"createdPackages"`
	UpdatedPackages int    `json:"updatedPackages"`
	DeletedPackages int    `json:"deletedPackages"`
	CreatedParams   int    `json:"createdParams"`
	UpdatedParams   int    `json:"updatedParams"`
	DeletedParams   int    `json:"deletedParams"`
}

// SyncResponse 接入接口响应。
type SyncResponse struct {
	Code         int                   `json:"code"`
	Message      string                `json:"message"`
	RequestID    string                `json:"requestId,omitempty"`
	TotalCount   int                   `json:"totalCount"`
	SuccessCount int                   `json:"successCount"`
	FailedCount  int                   `json:"failedCount"`
	Status       string                `json:"status"` // SUCCESS / PARTIAL_SUCCESS / FAILED
	LogID        string                `json:"logId"`
	Results      []SyncSatelliteResult `json:"results"`
}

// =============================================================
// 批量入库 DTO
// =============================================================

// FrameDataItem 帧数据条目。
//
// 入库链路：
//   1. 调用方传 satelliteCode + source（不再传 satelliteId）；
//   2. service.IngestFrames 按 (source, satelliteCode) 在 PG 中查到 satelliteId；
//   3. 查到的 satelliteId 进入 decodecFrameItem，用于路由到 t_frame_data_{id} 子表。
//
// 为什么改：去掉调用方对雪花 ID 的耦合，雪花 ID 在前端 JS number 上精度会丢失，
// 业务上「按 code 定位卫星」更稳定（code 由业务系统给定，与 source 一起构成唯一键）。
type FrameDataItem struct {
	SatelliteCode string  `json:"satelliteCode" binding:"required,max=32"`
	Source        int     `json:"source"        binding:"gte=0"` // 0-AIT 合法，不能 required
	InsertTime    string  `json:"insertTime"    binding:"required"` // ISO 8601
	SatelliteTime *string `json:"satelliteTime"`
	Seq           int     `json:"seq"           binding:"gte=1"`     // 业务上 >=1
	Data          string  `json:"data"          binding:"required"` // Hex（十六进制字符串）

	// 内部字段：service.IngestFrames 按 (source, satelliteCode) 在 PG 中查到后写入；
	// 不参与 JSON 序列化与 gin binding。
	SatelliteID int64 `json:"-"`
}

// PackageDataItem 遥测包数据条目。
//
// 入库链路：调用方传 satelliteCode + packageCode + source，service.IngestPackages
// 先按 satelliteCode+source 查到 satelliteId，再按 (source, satelliteId, packageCode)
// 查到 packageId，最终用 packageId+type 路由到 t_package_data_{id}_{type} 子表。
type PackageDataItem struct {
	SatelliteCode string  `json:"satelliteCode" binding:"required,max=32"`
	PackageCode   string  `json:"packageCode"   binding:"required,max=32"`
	Source        int     `json:"source"        binding:"gte=0"`
	Type          int     `json:"type"          binding:"gte=0,lte=1"` // 0 延时 / 1 实时
	InsertTime    string  `json:"insertTime"    binding:"required"`
	SatelliteTime *string `json:"satelliteTime"`
	Data          string  `json:"data"          binding:"required"` // Hex（十六进制字符串）

	// 内部字段：service.IngestPackages 注入（先查 satelliteId，再查 packageId）。
	SatelliteID int64 `json:"-"`
	PackageID   int64 `json:"-"`
}

// ParamDataItem 遥测参数数据条目。
//
// 入库链路：调用方传 satelliteCode + paraCode + source，service.IngestParams
// 先按 satelliteCode+source 查到 satelliteId，再在 b_param 中按
// (source, satellite_id, para_code) 查到 paramId（注意：b_param 唯一键是
// (source, package_id, para_code)，跨包同名参数会被合并到首条，因此这里同时
// 校验 satelliteId 是否唯一命中）。
type ParamDataItem struct {
	SatelliteCode string  `json:"satelliteCode" binding:"required,max=32"`
	ParaCode      string  `json:"paraCode"      binding:"required,max=32"`
	Source        int     `json:"source"        binding:"gte=0"`
	Type          int     `json:"type"          binding:"gte=0,lte=1"`
	InsertTime    string  `json:"insertTime"    binding:"required"`
	SatelliteTime *string `json:"satelliteTime"`
	Data          float64 `json:"data"          binding:"required"`

	// 内部字段：service.IngestParams 注入。
	SatelliteID int64 `json:"-"`
	ParamID     int64 `json:"-"`
}

// unmarshalInt64 解析 json.RawMessage 为 int64，兼容 number 与 string 两种形态。
// 仍被 ApplyClassificationItem.UnmarshalJSON 使用。
func unmarshalInt64(raw json.RawMessage) (int64, error) {
	// 先按 number 解析
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, nil
	}
	// 再按 string 解析
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return 0, fmt.Errorf("不是合法 int64（既不是 number 也不是 string）: %s", string(raw))
	}
	return strconv.ParseInt(s, 10, 64)
}

// FrameBatchReq 帧批量入库请求。
type FrameBatchReq struct {
	DataList []FrameDataItem `json:"dataList" binding:"required"`
}

// PackageBatchReq 包批量入库请求。
type PackageBatchReq struct {
	DataList []PackageDataItem `json:"dataList" binding:"required"`
}

// ParamBatchReq 参数批量入库请求。
type ParamBatchReq struct {
	DataList []ParamDataItem `json:"dataList" binding:"required"`
}

// BatchItemResult 单条结果。
type BatchItemResult struct {
	Index        int    `json:"index"`
	Success      bool   `json:"success"`
	TargetTable  string `json:"targetTable,omitempty"`
	ErrorCode    int    `json:"errorCode,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}

// BatchResponse 批量入库响应（与设计文档 4.7 节一致）。
type BatchResponse struct {
	Code         int              `json:"code"`
	Message      string           `json:"message"`
	RequestID    string           `json:"requestId"`
	TotalCount   int              `json:"totalCount"`
	SuccessCount int              `json:"successCount"`
	FailedCount  int              `json:"failedCount"`
	Status       string           `json:"status"`
	Results      []BatchItemResult `json:"results"`
}

// =============================================================
// 只读管理 DTO
// =============================================================

// SatelliteListItem 卫星列表项。
type SatelliteListItem struct {
	ID            string    `json:"id"`
	SatelliteName string    `json:"satelliteName"`
	SatelliteCode string    `json:"satelliteCode"`
	Source        int       `json:"source"`
	PackageCount  int       `json:"packageCount"`
	ParamCount    int       `json:"paramCount"`
	CreateAt      time.Time `json:"createAt"`
}

// SatelliteListResp 卫星列表响应。
type SatelliteListResp struct {
	Total    int64               `json:"total"`
	Page     int                 `json:"page"`
	PageSize int                 `json:"pageSize"`
	List     []SatelliteListItem `json:"list"`
}

// PackageListItem 遥测包列表项。
type PackageListItem struct {
	ID           string    `json:"id"`
	SatelliteID  string    `json:"satelliteId"`
	SatelliteCode string   `json:"satelliteCode"`
	PackageName  string    `json:"packageName"`
	PackageCode  string    `json:"packageCode"`
	Source       int       `json:"source"`
	ParamCount   int       `json:"paramCount"`
	CreateAt     time.Time `json:"createAt"`
	UpdateAt     time.Time `json:"updateAt"`
}

// PackageListResp 遥测包列表响应。
type PackageListResp struct {
	Total    int64              `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"pageSize"`
	List     []PackageListItem  `json:"list"`
}

// ParamListItem 遥测参数列表项。
type ParamListItem struct {
	ID           string    `json:"id"`
	SatelliteID  string    `json:"satelliteId"`
	PackageID    string    `json:"packageId"`
	ParaName     string    `json:"paraName"`
	ParaCode     string    `json:"paraCode"`
	ParaType     int       `json:"paraType"`
	ProcID       int       `json:"procId"`
	ProcDesc     string    `json:"procDesc"`
	Source       int       `json:"source"`
	CreateAt     time.Time `json:"createAt"`
	UpdateAt     time.Time `json:"updateAt"`
}

// ParamListResp 遥测参数列表响应。
type ParamListResp struct {
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"pageSize"`
	List     []ParamListItem `json:"list"`
}

// =============================================================
// 指令组 / 指令 只读管理 DTO
// =============================================================

// InstructionGroupListItem 指令组列表项。
type InstructionGroupListItem struct {
	ID           string    `json:"id"`
	SatelliteID  string    `json:"satelliteId"`
	SatelliteCode string   `json:"satelliteCode"`
	InsGroupName string    `json:"insGroupName"`
	InsGroupCode string    `json:"insGroupCode"`
	Source       int       `json:"source"`
	Tags         int       `json:"tags"`
	InstructionCount int   `json:"instructionCount"`
	CreateAt     time.Time `json:"createAt"`
	UpdateAt     time.Time `json:"updateAt"`
}

// InstructionGroupListResp 指令组列表响应。
type InstructionGroupListResp struct {
	Total    int64                     `json:"total"`
	Page     int                       `json:"page"`
	PageSize int                       `json:"pageSize"`
	List     []InstructionGroupListItem `json:"list"`
}

// InstructionListItem 指令列表项。
type InstructionListItem struct {
	ID            string    `json:"id"`
	SatelliteID   string    `json:"satelliteId"`
	SatelliteCode string    `json:"satelliteCode"`
	InsGroupID    string    `json:"insGroupId"`
	InsGroupName  string    `json:"insGroupName"`
	InsGroupCode  string    `json:"insGroupCode"`
	InsName       string    `json:"insName"`
	InsCode       string    `json:"insCode"`
	CreateAt      time.Time `json:"createAt"`
	UpdateAt      time.Time `json:"updateAt"`
}

// InstructionListResp 指令列表响应。
type InstructionListResp struct {
	Total    int64                `json:"total"`
	Page     int                  `json:"page"`
	PageSize int                  `json:"pageSize"`
	List     []InstructionListItem `json:"list"`
}

// InstructionGroupListReq 指令组列表查询请求。
type InstructionGroupListReq struct {
	SatelliteID string `form:"satellite_id"`
	Keyword     string `form:"keyword"`
	Page        int    `form:"page"`
	PageSize    int    `form:"page_size"`
}

// InstructionListReq 指令列表查询请求。
type InstructionListReq struct {
	InsGroupID  string `form:"ins_group_id"`
	SatelliteID string `form:"satellite_id"`
	Keyword     string `form:"keyword"`
	Page        int    `form:"page"`
	PageSize    int    `form:"page_size"`
}

// =============================================================
// 卫星指令同步（全量）请求 / 响应 DTO
// 与设计文档《卫星指令数据同步 API 开发文档》保持一致
// =============================================================

// SyncInstructionItem 单条指令请求项。
type SyncInstructionItem struct {
	InsName string `json:"insName" binding:"required,max=32"`
	InsCode string `json:"insCode" binding:"required,max=32"`
}

// SyncInsGroupItem 单个指令组请求项。
type SyncInsGroupItem struct {
	InsGroupName string                `json:"insGroupName" binding:"required,max=32"`
	InsGroupCode string                `json:"insGroupCode" binding:"required,max=32"`
	Tags         int                   `json:"tags"`
	Instructions []SyncInstructionItem `json:"instructions" binding:"required"`
}

// SyncInstructionsReq 卫星指令同步请求。
type SyncInstructionsReq struct {
	SatelliteName string              `json:"satelliteName" binding:"required,max=32"`
	SatelliteCode string              `json:"satelliteCode" binding:"required,max=32"`
	Source        int                 `json:"source"        binding:"gte=0"`
	InsGroups     []SyncInsGroupItem  `json:"insGroups"     binding:"required"`
}

// SyncInstructionsCount 统计数（组 / 指令 增删改）。
type SyncInstructionsCount struct {
	InsertCount int `json:"insertCount"`
	UpdateCount int `json:"updateCount"`
	DeleteCount int `json:"deleteCount"`
}

// SyncInstructionsResult 单颗卫星指令同步结果。
type SyncInstructionsResult struct {
	SatelliteName string                `json:"satelliteName"`
	SatelliteCode string                `json:"satelliteCode"`
	Group         SyncInstructionsCount `json:"group"`
	Instruction   SyncInstructionsCount `json:"instruction"`
}

// SyncInstructionsResp 指令同步响应。
type SyncInstructionsResp struct {
	Code      int                     `json:"code"`
	Message   string                  `json:"message"`
	RequestID string                  `json:"requestId,omitempty"`
	LogID     string                  `json:"logId"`
	Data      SyncInstructionsResult  `json:"data"`
}

// SyncLogListReq 同步日志查询请求。
type SyncLogListReq struct {
	Status   string `form:"status"`
	SyncType *int   `form:"sync_type"`
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
}

// SyncLogListItem 同步日志列表项。
//
// syncType 决定「一类 / 二类」列语义：
//   - 0 参数同步：一类=遥测包（总数/新增/更新/删除），二类=遥测参数（总数/同步数）
//   - 1 指令同步：一类=指令组（总数/新增/更新/删除），二类=指令（总数/同步数）
// 为兼容前端历史字段，旧命名（totalPackages 等）继续保留，前端按 syncType 切换展示文案。
type SyncLogListItem struct {
	ID              string     `json:"id"`
	RequestID       string     `json:"requestId,omitempty"`
	SyncType        int        `json:"syncType"`
	Status          string     `json:"status"`
	TotalSatellites int        `json:"totalSatellites"`
	SyncSatellites  int        `json:"syncSatellites"`
	FailedSatellites int       `json:"failedSatellites"`
	TotalPackages   int        `json:"totalPackages"`
	SyncPackages    int        `json:"syncPackages"`
	FailedPackages  int        `json:"failedPackages"`
	TotalParams     int        `json:"totalParams"`
	SyncParams      int        `json:"syncParams"`
	FailedParams    int        `json:"failedParams"`
	ErrorMessage    string     `json:"errorMessage,omitempty"`
	StartAt         time.Time  `json:"startAt"`
	EndAt           *time.Time `json:"endAt,omitempty"`
	DurationMs      int64      `json:"durationMs,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
}

// SyncLogListResp 同步日志列表响应。
type SyncLogListResp struct {
	Total    int64              `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"pageSize"`
	List     []SyncLogListItem  `json:"list"`
}

// SyncLogDetailResp 同步日志详情（包含入参与结果）。
type SyncLogDetailResp struct {
	SyncLogListItem
	RequestPayload string `json:"requestPayload"` // 原始 JSON 字符串
	ResultSummary  string `json:"resultSummary"`  // 原始 JSON 字符串
}

// =============================================================
// 通用查询 DTO
// =============================================================

// SatelliteListReq 卫星列表查询请求。
type SatelliteListReq struct {
	Keyword   string `form:"keyword"`
	Source    *int   `form:"source"`
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

// PackageListReq 遥测包列表查询请求。
type PackageListReq struct {
	SatelliteID string `form:"satellite_id"`
	Keyword     string `form:"keyword"`
	Page        int    `form:"page"`
	PageSize    int    `form:"page_size"`
}

// ParamListReq 遥测参数列表查询请求。
type ParamListReq struct {
	PackageID string `form:"package_id"`
	SatelliteID string `form:"satellite_id"`
	Keyword   string `form:"keyword"`
	ParaType  *int   `form:"para_type"`
	ProcID    *int   `form:"proc_id"`
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

// =============================================================
// 卫星 → 遥测包 → 遥测参数 树形结构
// =============================================================

// SatelliteTreeParamNode 树节点：遥测参数。
type SatelliteTreeParamNode struct {
	ID         int64     `json:"id"`
	ParaName   string    `json:"paraName"`
	ParaCode   string    `json:"paraCode"`
	ParaType   int       `json:"paraType"`
	ProcID     int       `json:"procId"`
	ProcDesc   string    `json:"procDesc"`
	Source     int       `json:"source"`
	CreateAt   time.Time `json:"createAt"`
	UpdateAt   time.Time `json:"updateAt"`
}

// SatelliteTreePackageNode 树节点：遥测包。
type SatelliteTreePackageNode struct {
	ID         int64                    `json:"id"`
	PackageName string                  `json:"packageName"`
	PackageCode string                  `json:"packageCode"`
	Source     int                      `json:"source"`
	ParamCount int                      `json:"paramCount"`
	CreateAt   time.Time                `json:"createAt"`
	UpdateAt   time.Time                `json:"updateAt"`
	Params     []SatelliteTreeParamNode `json:"params"`
}

// SatelliteTreeResp 单颗卫星下的完整树（卫星 → 遥测包 → 遥测参数）。
type SatelliteTreeResp struct {
	SatelliteID    string                     `json:"satelliteId"`
	SatelliteName  string                     `json:"satelliteName"`
	SatelliteCode  string                     `json:"satelliteCode"`
	Source         int                        `json:"source"`
	PackageCount   int                        `json:"packageCount"`
	ParamCount     int                        `json:"paramCount"`
	CreateAt       time.Time                  `json:"createAt"`
	Packages       []SatelliteTreePackageNode `json:"packages"`
}

// =============================================================
// AI 参数分类（代理 telemetry-analysis-service）
// =============================================================

// ClassifyParamItem 单个参数请求项（喂给 AI 服务的请求体）。
//
// 字段命名严格对齐 telemetry-analysis-service 的 BParam 模型：
//   - id: BParam.id（用于在响应里作为 key）
//   - 其它字段由前端组装时从 b_param / b_package 拉取填齐
//
// 注意：AI 服务的 proc_id / proc_desc 用作分类依据，是必填语义字段；
// 即使为空也要原样传过去（AI 服务内部按非空校验）。
type ClassifyParamItem struct {
	ID         int64  `json:"id"`
	ParaCode   string `json:"para_code,omitempty"`
	ParaName   string `json:"para_name,omitempty"`
	ParaLen    int    `json:"para_len,omitempty"`
	ParaOffset int    `json:"para_offset,omitempty"`
	ParaMask   string `json:"para_mask,omitempty"`
	ProcID     int    `json:"proc_id,omitempty"`
	ProcDesc   string `json:"proc_desc,omitempty"`
	UpdateTime string `json:"update_time,omitempty"`
	ParaUnit   string `json:"para_unit,omitempty"`
	SatelliteID int64  `json:"satellite_id,omitempty"`
	PkgID      int64  `json:"pkg_id,omitempty"`
	SysCode    string `json:"sys_code,omitempty"`
}

// ClassifyResultItem 单个参数的分类结果（响应项）。
//
// AI 服务返回的是 Dict[int, str]（key 是 param id，value 是分类中文名）。
// 这里把它规范化为数组形式，便于前端按列表展示。
//
// ParamID 在 JSON 中序列化为字符串（与 SatelliteTreeResp 等保持一致），
// 原因：b_param.id 是雪花 ID（19 位），JS number 会丢失 >2^53 的精度。
// 内部在 service 层用 int64 处理，写库/比对都按 int64 进行。
type ClassifyResultItem struct {
	// ParamID BParam.id，作为结果主键（JSON 中为字符串）。
	ParamID int64 `json:"-"`
	// ParaCode 参数编码（冗余字段，便于前端表格展示）。
	ParaCode string `json:"paraCode"`
	// ParaName 参数名称（冗余字段，便于前端表格展示）。
	ParaName string `json:"paraName"`
	// CurrentType 当前数据库中 para_type 的值。
	CurrentType int `json:"currentType"`
	// NewType 由 AI 服务建议的新分类（已映射为内部 int）。
	NewType int `json:"newType"`
	// NewTypeName 由 AI 服务返回的分类中文名（原始值）。
	NewTypeName string `json:"newTypeName"`
}

// MarshalJSON 把 ParamID 序列化为字符串，避免 JS number 精度丢失。
func (c ClassifyResultItem) MarshalJSON() ([]byte, error) {
	type alias ClassifyResultItem
	return json.Marshal(struct {
		ParamID string `json:"paramId"`
		alias
	}{
		ParamID: strconv.FormatInt(c.ParamID, 10),
		alias:   alias(c),
	})
}

// ClassifyParamsResp 单颗卫星的参数分类结果响应。
type ClassifyParamsResp struct {
	SatelliteID   string              `json:"satelliteId"`
	SatelliteName string              `json:"satelliteName"`
	TotalParams   int                 `json:"totalParams"`
	Results       []ClassifyResultItem `json:"results"`
}

// ApplyClassificationItem 应用分类的单条请求项。
//
// ParamID 兼容 JSON number 与 string 两种形态（雪花 ID 在 JS number 上
// 会丢失 >2^53 的精度，前端普遍以 string 传递）。这里实现自定义
// UnmarshalJSON，让 binding 不会因为类型不匹配而报 422。
type ApplyClassificationItem struct {
	ParamID int64 `json:"paramId" binding:"required"`
	NewType int   `json:"newType" binding:"gte=0"`
}

// UnmarshalJSON 自定义解析：paramId 接受 JSON number 或 string 两种形态。
func (a *ApplyClassificationItem) UnmarshalJSON(data []byte) error {
	type alias ApplyClassificationItem
	var x struct {
		*alias
		ParamID json.RawMessage `json:"paramId"`
	}
	x.alias = (*alias)(a)
	if err := json.Unmarshal(data, &x); err != nil {
		return err
	}
	if len(x.ParamID) > 0 {
		id, err := unmarshalInt64(x.ParamID)
		if err != nil {
			return fmt.Errorf("paramId: %w", err)
		}
		a.ParamID = id
	}
	return nil
}

// ApplyClassificationReq 应用分类请求体。
type ApplyClassificationReq struct {
	Items []ApplyClassificationItem `json:"items" binding:"required"`
}

// ApplyClassificationResp 应用分类响应。
type ApplyClassificationResp struct {
	TotalCount   int `json:"totalCount"`
	SuccessCount int `json:"successCount"`
	FailedCount  int `json:"failedCount"`
}

// =============================================================
// 参数分类映射（中文名 ↔ int）
// =============================================================
//
// 与 telemetry-analysis-service API 文档中的 ParamTypeEnum 对齐：
//   - 数值类                -> 1
//   - 状态类（二元状态）    -> 2
//   - 状态类（多元状态）    -> 3
//   - 状态类（健康状态）    -> 4
//   - 状态类（无描述状态）  -> 5
//   - 内存类                -> 6
//   - 时间类                -> 7
//   - 计数类（常规计数）    -> 8
//   - 计数类（错误计数）    -> 9
//   - 系统类                -> 10
//   - 无用类                -> 11
//   - 未分类                -> 0
//
// AI 服务返回的中文分类名可能带括号（例如 "状态类（二元状态）"），
// 这里对常见变体做了兼容（去空格、忽略括号）。
var paramTypeNameToInt = map[string]int{
	"数值类":                      1,
	"状态类（二元状态）":          2,
	"状态类（二态）":              2,
	"二元状态":                    2,
	"状态类（多元状态）":          3,
	"状态类（多态）":              3,
	"多元状态":                    3,
	"状态类（健康状态）":          4,
	"健康状态":                    4,
	"状态类（无描述状态）":        5,
	"无描述状态":                  5,
	"内存类":                      6,
	"时间类":                      7,
	"计数类（常规计数）":          8,
	"常规计数":                    8,
	"计数类（错误计数）":          9,
	"错误计数":                    9,
	"系统类":                      10,
	"无用类":                      11,
	"未分类":                      0,
}

// ParamTypeNameToInt 把 AI 服务返回的中文分类名映射为数据库内部 int。
// 找不到时返回 0（未分类），调用方应记录到日志便于排查。
func ParamTypeNameToInt(name string) int {
	if v, ok := paramTypeNameToInt[name]; ok {
		return v
	}
	return 0
}
