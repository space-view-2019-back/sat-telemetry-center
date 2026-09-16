// Package datacenter 提供「数据中心」遥测时序数据查询能力。
//
// 与 interpretation 模块的关系：
//   - interpretation 负责基础数据接入（卫星/包/参数元数据 + TDengine 子表补建）
//     与三类遥测数据的批量入库；
//   - datacenter 仅承担「按时间范围查询 TDengine 三类超级表」的能力。
//
// 复用约定：
//   - 帧/包/参数的子表命名规则与 interpretation 一致，复用
//     interpretation.FrameTableName / PackageTableName / ParamTableName。
//   - 时间解析复用 interpretation.ParseISO8601。
//   - 不直接调用 interpretation 的 Repository / Service（规则 11：禁止跨模块
//     直接调用其他模块的 repository、内部存储、私有组件），仅复用命名工具。
//
// 数据源边界：
//   - 本模块不读写 PostgreSQL；
//   - 只读 TDengine 三类遥测时序超级表（t_frame_data / t_package_data / t_param_data）；
//   - 所有查询强制携带起止时间范围（规则 7：禁止无边界全量查询遥测明细）。
//
// 路由：
//   - GET /api/v1/platform/datacenter/frame-data
//   - GET /api/v1/platform/datacenter/package-data
//   - GET /api/v1/platform/datacenter/param-data
package datacenter

// =============================================================
// 错误码（与 interpretation 风格保持一致；统一使用 shared/errors.Code*）
// =============================================================

const (
	// CodeInvalidTimeRange 起止时间缺失或 endTime <= startTime。
	CodeInvalidTimeRange = 40030
	// CodeTimeRangeTooWide 时间范围超过允许的最大跨度（默认 31 天）。
	CodeTimeRangeTooWide = 40031
	// CodeTDengineQueryFailed TDengine 查询失败。
	CodeTDengineQueryFailed = 50020
)

// =============================================================
// 限制项
// =============================================================

const (
	// MaxPageSize 单次查询最大条数。对齐用户管理（user.Repository.pageSize）的
	// 上限，避免不同模块分页边界不一致导致前端翻页行为差异。
	MaxPageSize = 200
	// DefaultPageSize 单次查询默认条数。对齐用户管理（默认 10）。
	DefaultPageSize = 10
	// MaxRangeSeconds 时间范围上限（秒）：31 天。
	// 超过此跨度时拒绝全量明细查询，要求调用方缩小范围或转后台任务
	// （对齐规则：超大时间范围拒绝全量明细查询）。
	MaxRangeSeconds int64 = 31 * 24 * 3600
)
