package dailyreport

// ===== 配置 =====

// ConfigTaskSummary 配置列表中附带的任务摘要
type ConfigTaskSummary struct {
	CronExpr   string `json:"cronExpr"`
	Enabled    bool   `json:"enabled"`
	LastStatus string `json:"lastStatus"` // success | failed | running | ""
	LastRunAt  string `json:"lastRunAt"`  // RFC3339，未运行为空串
}

// ConfigDTO 配置响应对象
type ConfigDTO struct {
	ID            int64              `json:"id,string"`
	Name          string             `json:"name"`
	StyleCode     string             `json:"styleCode"`
	ParentGUID    string             `json:"parentGUID"`
	SatelliteName string             `json:"satelliteName"`
	Remark        string             `json:"remark"`
	PeriodDays    int                `json:"periodDays"` // 报告周期天数（预设 1/3/5/7/30/90 或自定义 1~365）
	Owner         string             `json:"owner"`      // 负责人/编制人
	ItemCount     int64              `json:"itemCount,string"`
	CreatedAt     string             `json:"createdAt"`
	UpdatedAt     string             `json:"updatedAt"`
	Task          *ConfigTaskSummary `json:"task"`
}

// CreateConfigRequest 新建配置请求（配置从空开始，参数规则由用户逐个添加）
type CreateConfigRequest struct {
	Name          string `json:"name" binding:"required"`
	StyleCode     string `json:"styleCode" binding:"required"`
	ParentGUID    string `json:"parentGUID" binding:"required"`
	SatelliteName string `json:"satelliteName"`
	Remark        string `json:"remark"`
	PeriodDays    int    `json:"periodDays"` // 报告周期天数，1~365
	Owner         string `json:"owner"`      // 负责人/编制人
}

// UpdateConfigRequest 更新配置请求（卫星字段只读，禁改）
type UpdateConfigRequest struct {
	Name       *string `json:"name"`
	Remark     *string `json:"remark"`
	PeriodDays *int    `json:"periodDays"`
	Owner      *string `json:"owner"`
}

// ===== 勾选项 =====

// ConfigItemDTO 勾选项（存在即参与校验，保存用）
type ConfigItemDTO struct {
	ItemGUID string `json:"itemGUID"`
	Remark   string `json:"remark"`
}

// ConfigItemDetailDTO 已添加项 + 规则详情回显（字段对齐 judge.ParamRuleItem，附加 remark/exists）
type ConfigItemDetailDTO struct {
	ItemGUID      string            `json:"itemGUID"`
	Remark        string            `json:"remark"`
	Exists        bool              `json:"exists"` // 规则是否仍存在于测控配置库
	ParaCode      string            `json:"paraCode"`
	ParaName      string            `json:"paraName"`
	ParaUnit      string            `json:"paraUnit"`
	ParaClassGUID int64             `json:"paraClassGUID,string"` // 参数包归属（judge 回显，0=无归属/已失效）
	AlgorithmGUID int64             `json:"algorithmGUID,string"`
	AlgorithmName string            `json:"algorithmName"`
	JudgeGUID     int64             `json:"judgeGUID,string"`
	JudgeCode     string            `json:"judgeCode"`
	CmdCode       string            `json:"cmdCode"`
	CmdName       string            `json:"cmdName"`
	Timeout       string            `json:"timeout"`
	IsEftSeq      int64             `json:"isEftSeq,string"`
	PrenexFlag    int64             `json:"prenexFlag,string"`
	Values        map[string]string `json:"values"`
	ItemDesc      string            `json:"itemDesc"`
	OrderBy       int64             `json:"orderBy,string"`
}

// BatchItemsRequest 勾选项全量覆盖保存请求
type BatchItemsRequest struct {
	Items []ConfigItemDTO `json:"items"`
}

// BulkAddRequest 批量添加请求（服务端按条件查规则 GUID 全集后写入；字段全可选，都不传=添加全集）
type BulkAddRequest struct {
	Keyword       string `json:"keyword"`              // 与 param-rules 相同的关键词匹配
	ParaClassGUID int64  `json:"paraClassGUID,string"` // 参数包 GUID；0=不过滤
}

// BulkAddResultDTO 批量添加结果（计数值，非 GUID，直接用数字）
type BulkAddResultDTO struct {
	Added   int `json:"added"`   // 本次实际新增条数
	Skipped int `json:"skipped"` // 已存在跳过条数
	Total   int `json:"total"`   // 条件匹配到的规则总数
}

// ===== 定时任务 =====

// SaveTaskRequest 保存任务请求
type SaveTaskRequest struct {
	CronExpr string `json:"cronExpr" binding:"required"`
	Enabled  bool   `json:"enabled"`
}

// TaskDTO 任务响应对象（无任务时 Exists=false，其余字段零值）
type TaskDTO struct {
	Exists      bool   `json:"exists"`
	ID          int64  `json:"id,string"`
	ConfigID    int64  `json:"configId,string"`
	CronExpr    string `json:"cronExpr"`
	Enabled     bool   `json:"enabled"`
	LastRunAt   string `json:"lastRunAt"` // RFC3339，未运行为空串
	LastStatus  string `json:"lastStatus"`
	LastMessage string `json:"lastMessage"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// ===== 运行记录（每次定时/手动触发一条） =====

// RunDTO 报告运行记录（列表/详情）
type RunDTO struct {
	ID            int64  `json:"id,string"`
	TaskID        int64  `json:"taskId,string"`
	ConfigID      int64  `json:"configId,string"`
	ConfigName    string `json:"configName"`
	SatelliteName string `json:"satelliteName"`
	StyleCode     string `json:"styleCode"`
	ParentGUID    string `json:"parentGUID"`
	TriggerType   string `json:"triggerType"` // cron | manual
	StartedAt     string `json:"startedAt"`
	FinishedAt    string `json:"finishedAt"`
	Status        string `json:"status"` // running | success | failed
	TotalRules    int    `json:"totalRules"`
	EnabledRules  int    `json:"enabledRules"`
	Message       string `json:"message"`
	Conclusion    string `json:"conclusion"` // 报告结论（详情页可编辑保存）
}

// SaveRunItemRemarkDTO 保存报告时单条明细备注
type SaveRunItemRemarkDTO struct {
	ItemGUID string `json:"itemGUID"`
	Remark   string `json:"remark"`
}

// SaveRunRequest 保存报告结论与明细备注
type SaveRunRequest struct {
	Conclusion  string                 `json:"conclusion"`
	ItemRemarks []SaveRunItemRemarkDTO `json:"itemRemarks"`
}

// RunItemDTO 运行明细（单条规则判读结果）
type RunItemDTO struct {
	ItemGUID      int64             `json:"itemGUID,string"`
	ParaCode      string            `json:"paraCode"`
	ParaName      string            `json:"paraName"`
	ParaUnit      string            `json:"paraUnit"`
	CmdCode       string            `json:"cmdCode"`
	CmdName       string            `json:"cmdName"`
	AlgorithmName string            `json:"algorithmName"`
	Values        map[string]string `json:"values"`
	Remark        string            `json:"remark"`
	ActualValue   string            `json:"actualValue"`
	Passed        bool              `json:"passed"`
	Message       string            `json:"message"`
	// EventTime 首个异常点时间（RFC3339；正常或无时间信息时为空）
	EventTime string `json:"eventTime"`
}

// ===== 星上软件版本统计勾选项（与判读规则 config_item 分离） =====

// VersionItemDTO 版本统计配置项（按遥测参数代号）
type VersionItemDTO struct {
	ParaCode         string `json:"paraCode"`
	ParaName         string `json:"paraName"`
	SoftwareName     string `json:"softwareName"`
	SoftwareCategory string `json:"softwareCategory"` // CPU软件 | FPGA | 空
	Remark           string `json:"remark"`
	SortOrder        int    `json:"sortOrder"`
}

// BatchVersionItemsRequest 版本统计勾选项全量覆盖保存
type BatchVersionItemsRequest struct {
	Items []VersionItemDTO `json:"items"`
}

// RunVersionItemDTO 某次运行的星上软件版本统计快照
type RunVersionItemDTO struct {
	ParaCode         string `json:"paraCode"`
	ParaName         string `json:"paraName"`
	SoftwareName     string `json:"softwareName"`
	SoftwareCategory string `json:"softwareCategory"`
	Remark           string `json:"remark"`
	ActualValue      string `json:"actualValue"`
	EventTime        string `json:"eventTime"` // RFC3339；周期内该点出现时刻
	SortOrder        int    `json:"sortOrder"`
}

// ===== 业务约束常量 =====

const (
	// MaxConfigNameLen 配置名最大长度
	MaxConfigNameLen = 50
	// MaxRemarkLen 备注/说明最大长度
	MaxRemarkLen = 200
	// MaxConclusionLen 报告结论最大长度
	MaxConclusionLen = 2000
	// MaxOwnerLen 负责人最大长度
	MaxOwnerLen = 32
	// MinPeriodDays 报告周期下限（天）
	MinPeriodDays = 1
	// MaxPeriodDays 报告周期上限（天）
	MaxPeriodDays = 365
	// MaxBatchItems 单次批量保存勾选项上限（万级规则全集保存需求，5000→20000）
	MaxBatchItems = 20000
	// MaxVersionItems 单配置版本统计项上限
	MaxVersionItems = 200
	// MaxSoftwareNameLen 软件显示名最大长度
	MaxSoftwareNameLen = 128
)
