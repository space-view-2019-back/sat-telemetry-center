// Package interpretation 提供判读中心能力。
//
// 包含：
//  1. 卫星基础数据统一接入接口 POST /api/v1/platform/data/sync
//     一次性接入卫星、遥测包、遥测参数三级数据，同步创建 TDengine 子表。
//  2. 三类遥测数据批量入库 API
//     - POST /api/v1/platform/telemetry/frame/batch   卫星帧数据 → t_frame_data
//     - POST /api/v1/platform/telemetry/package/batch 遥测包数据 → t_package_data
//     - POST /api/v1/platform/telemetry/param/batch   遥测参数数据 → t_param_data
//  3. 判读中心只读管理接口
//     - GET /api/v1/platform/satellites           卫星列表
//     - GET /api/v1/platform/satellites/:id/packages 卫星下遥测包列表
//     - GET /api/v1/platform/packages/:id/params  遥测包下参数列表
//     - GET /api/v1/platform/sync-logs           同步日志（每次接入的入参与执行结果）
//     - GET /api/v1/platform/sync-logs/:id       单条日志详情
//  4. AI 参数分类（代理 telemetry-analysis-service）
//     - POST /api/v1/platform/satellites/:id/classify-params 拉参数 → 调 AI 分类 → 返回建议
//     - POST /api/v1/platform/params/apply-classification    应用分类结果（批量更新 para_type）
//
// 分层：handler ─► service ─► repository（PG）+ tdengine_repo（TD）+ telemetry-analysis-service（HTTP）
//
// 数据源边界：
//   - PostgreSQL：事务型基础数据（b_satellite / b_package / b_param）+ 同步日志 + 幂等记录
//   - TDengine：时序遥测数据（t_frame_data / t_package_data / t_param_data）
//   - telemetry-analysis-service：AI 能力（参数分类 / 异常检测），由后端代理调用，
//     跨服务一致性靠「PG 写在前 + 写失败立即返回」保证，不引入分布式事务。
//
// 错误码见 dto.go Code* 常量；HTTP 状态映射见 handler.go writeError。
package interpretation

import "time"

// 同步日志状态。
const (
	SyncStatusRunning = "running"
	SyncStatusSuccess = "success"
	SyncStatusPartial = "partial"
	SyncStatusFailed  = "failed"
)

// 幂等记录状态。
const (
	IdemProcessing = "processing"
	IdemSuccess    = "success"
	IdemFailed     = "failed"
)

// 幂等 API 类型。
const (
	APIFrame   = "frame"
	APIPackage = "package"
	APIParam   = "param"
)

// TDengine 子表前缀（与设计文档 1.5 节命名规则保持一致）。
const (
	PrefixFrameTable   = "t_frame_data_"
	PrefixPackageTable = "t_package_data_"
	PrefixParamTable   = "t_param_data_"
)

// 遥测数据类型：1 实时，0 延时。
const (
	TypeRealtime = 1
	TypeDelay    = 0
)

// procId 白名单（处理方法）：
// 67 补码 / 68 双精度 / 69 曲线 / 70 浮点 / 77 描述 / 82 直读 / 84 温度 / 87 外挂处理 / 88 补码曲线
var validProcIDSet = map[int]struct{}{
	67: {}, 68: {}, 69: {}, 70: {}, 77: {}, 82: {}, 84: {}, 87: {}, 88: {},
}

// ValidProcID 判断 procId 是否在白名单内。
func ValidProcID(id int) bool {
	_, ok := validProcIDSet[id]
	return ok
}

// ValidType 判断 type 是否合法（0/1）。
func ValidType(t int) bool {
	return t == TypeRealtime || t == TypeDelay
}

// 限制项（与设计文档 4.2 节一致）。
const (
	MaxBatchSize      = 1000              // 单次请求最大条数
	MaxFrameBytes     = 1600              // 帧 BINARY 上限
	MaxPackageBytes   = 500               // 包 BINARY 上限
	MaxPayloadBytes   = 10 * 1024 * 1024  // 10 MB
	InternalChunkSize = 500               // 单 INSERT VALUES 子句条数
	MaxSQLBytes       = 256 * 1024        // 256 KB
	IdempotencyHours  = 24                // 幂等记录保留小时数
)

// 判读联动（文档 §41 修订）：数值判读用本次传入的值，判读完成后再写 Redis。
const (
	DefaultJudgeTenant  = "default" // 判读中心租户（单租户部署的固定值）
	DefaultJudgeQuality = "GOOD"    // 遥测参数入库时的默认质量码
	// JudgeTimeout 单条「判读 + 写 Redis」的超时
	JudgeTimeout        = 10 * time.Second
	MaxJudgeConcurrency = 32 // 异步判读并发上限（防止单批打满连接池）
)

// 分页参数约束（列表接口统一生效）：默认 20 条/页，最大 500 条/页。
const (
	DefaultPageSize = 20
	MaxPageSize     = 500
)

// normalizePage 归一化分页参数：page 从 1 开始；pageSize 非法时取默认值，
// 超过上限时夹断到上限（而不是回落默认值，否则调用方传 page_size=500 会被静默改成 20）。
func normalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = DefaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	return page, pageSize
}

// 子表名生成：与设计文档 1.5 节命名规则一致，由服务端根据已校验 ID 拼接，
// 绝不接受调用方传入。
func FrameTableName(satelliteID int64) string {
	return PrefixFrameTable + itoa64(satelliteID)
}

func PackageTableName(packageID int64, typ int) string {
	return PrefixPackageTable + itoa64(packageID) + "_" + itoa(typ)
}

func ParamTableName(paramID int64, typ int) string {
	return PrefixParamTable + itoa64(paramID) + "_" + itoa(typ)
}

func itoa64(i int64) string {
	if i == 0 {
		return "0"
	}
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	var buf [21]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
