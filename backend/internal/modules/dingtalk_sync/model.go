package dingtalk_sync

import (
	"database/sql"
	"time"
)

// Department 部门表 DB 行。
type Department struct {
	ID               int64        `db:"id"`
	DingDeptID       int64        `db:"ding_dept_id"`
	Name             string       `db:"name"`
	ParentDingDeptID int64        `db:"parent_ding_dept_id"`
	ParentID         sql.NullInt64 `db:"parent_id"`
	Level            int          `db:"level"`
	OrderNum         int          `db:"order_num"`
	Status           int          `db:"status"`
	CreatedAt        time.Time    `db:"created_at"`
	UpdatedAt        time.Time    `db:"updated_at"`
	DeletedAt        sql.NullTime `db:"deleted_at"`
}

// UserDepartment 用户-部门关联行。
type UserDepartment struct {
	ID           int64     `db:"id"`
	UserID       int64     `db:"user_id"`
	DepartmentID int64     `db:"department_id"`
	IsLeader     bool      `db:"is_leader"`
	CreatedAt    time.Time `db:"created_at"`
	UpdatedAt    time.Time `db:"updated_at"`
}

// SyncLog 同步日志 DB 行。
type SyncLog struct {
	ID                int64        `db:"id"`
	SyncType          string       `db:"sync_type"`
	Status            string       `db:"status"`
	StartAt           time.Time    `db:"start_at"`
	EndAt             sql.NullTime `db:"end_at"`
	TotalDepartments  int          `db:"total_departments"`
	SyncedDepartments int          `db:"synced_departments"`
	FailedDepartments int          `db:"failed_departments"`
	TotalUsers        int          `db:"total_users"`
	SyncedUsers       int          `db:"synced_users"`
	FailedUsers       int          `db:"failed_users"`
	DeactivatedUsers  int          `db:"deactivated_users"`
	ErrorMessage      sql.NullString `db:"error_message"`
	Details           []byte       `db:"details"`
	CreatedAt         time.Time    `db:"created_at"`
}
