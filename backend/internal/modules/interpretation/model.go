package interpretation

import (
	"database/sql"
	"time"
)

// =============================================================
// 基础数据实体（与数据库表一一对应，仅供 repository 层使用）
// DTO（接口传输结构体）见 dto.go
// =============================================================

// B_satellite b_satellite 表行。
type B_satellite struct {
	ID            int64     `db:"id"`
	SatelliteName string    `db:"satellite_name"`
	SatelliteCode string    `db:"satellite_code"`
	Source        int       `db:"source"`
	CreateAt      time.Time `db:"create_at"`
}

// B_package b_package 表行。
type B_package struct {
	ID          int64     `db:"id"`
	SatelliteID int64     `db:"satellite_id"`
	PackageName string    `db:"package_name"`
	PackageCode string    `db:"package_code"`
	Source      int       `db:"source"`
	CreateAt    time.Time `db:"create_at"`
	UpdateAt    time.Time `db:"update_at"`
}

// B_param b_param 表行。
type B_param struct {
	ID          int64     `db:"id"`
	SatelliteID int64     `db:"satellite_id"`
	PackageID   int64     `db:"package_id"`
	ParaName    string    `db:"para_name"`
	ParaCode    string    `db:"para_code"`
	ParaType    int       `db:"para_type"`
	ProcDesc    string    `db:"proc_desc"`
	ProcID      int       `db:"proc_id"`
	Source      int       `db:"source"`
	CreateAt    time.Time `db:"create_at"`
	UpdateAt    time.Time `db:"update_at"`
}

// B_instruction_group b_instruction_group 表行。
type B_instruction_group struct {
	ID           int64     `db:"id"`
	SatelliteID  int64     `db:"satellite_id"`
	InsGroupName string    `db:"ins_group_name"`
	InsGroupCode string    `db:"ins_group_code"`
	Source       int       `db:"source"`
	Tags         int       `db:"tags"`
	CreateAt     time.Time `db:"create_at"`
	UpdateAt     time.Time `db:"update_at"`
}

// B_instruction b_instruction 表行。
type B_instruction struct {
	ID          int64     `db:"id"`
	SatelliteID int64     `db:"satellite_id"`
	InsGroupID  int64     `db:"ins_group_id"`
	InsName     string    `db:"ins_name"`
	InsCode     string    `db:"ins_code"`
	CreateAt    time.Time `db:"create_at"`
	UpdateAt    time.Time `db:"update_at"`
}

// SyncLog 同步日志表行。
//
// request_payload 字段：原始请求体（数组）经 JSON.stringify 后存入 JSONB。
// result_summary 字段：每颗卫星的处理结果摘要（JSONB）。
// SyncType 同步类型：0 = 参数同步（遥测包 / 遥测参数），1 = 指令同步（指令组 / 指令）。
type SyncLog struct {
	ID              int64           `db:"id"`
	RequestID       sql.NullString  `db:"request_id"`
	SyncType        int             `db:"sync_type"`
	Status          string          `db:"status"`
	TotalSatellites int             `db:"total_satellites"`
	SyncSatellites  int             `db:"sync_satellites"`
	FailedSatellites int            `db:"failed_satellites"`
	TotalPackages   int             `db:"total_packages"`
	SyncPackages    int             `db:"sync_packages"`
	FailedPackages  int             `db:"failed_packages"`
	TotalParams     int             `db:"total_params"`
	SyncParams      int             `db:"sync_params"`
	FailedParams    int             `db:"failed_params"`
	RequestPayload  []byte          `db:"request_payload"`
	ResultSummary   []byte          `db:"result_summary"`
	ErrorMessage    sql.NullString  `db:"error_message"`
	StartAt         time.Time       `db:"start_at"`
	EndAt           sql.NullTime    `db:"end_at"`
	CreatedAt       time.Time       `db:"created_at"`
}

// IdempotencyRecord 幂等记录表行。
type IdempotencyRecord struct {
	RequestID    string         `db:"request_id"`
	APIType      string         `db:"api_type"`
	PayloadHash  string         `db:"payload_hash"`
	Status       string         `db:"status"`
	TotalCount   int            `db:"total_count"`
	SuccessCount int            `db:"success_count"`
	FailedCount  int            `db:"failed_count"`
	ResultJSON   []byte         `db:"result_json"`
	CreateAt     time.Time      `db:"create_at"`
	FinishAt     sql.NullTime   `db:"finish_at"`
}
