// Package dingtalk_sync 提供钉钉组织架构同步、部门管理与同步日志能力。
//
// 分层：
//   handler  ─►  service  ─►  repository
//       │             │
//       │             └─►  scheduler / 钉钉客户端
//       └─►  gin.RouterGroup
//
// 同步类型：department / user / full
// 状态：running / success / failed
// 互斥：PostgreSQL advisory lock(7411)
package dingtalk_sync

// DepartmentStatus 部门状态。
const (
	DepartmentActive   = 1
	DepartmentInactive = 0
)

// SyncType 同步类型。
const (
	SyncTypeDepartment = "department"
	SyncTypeUser       = "user"
	SyncTypeFull       = "full"
)

// SyncStatus 同步状态。
const (
	SyncStatusRunning = "running"
	SyncStatusSuccess = "success"
	SyncStatusFailed  = "failed"
)

// SyncLockKey 用于 pg_try_advisory_lock 的锁键。
const SyncLockKey int64 = 7411

// SyncOrphanTimeout 旧 running 日志判废阈值。
const SyncOrphanTimeout = 30 * 60 // seconds
