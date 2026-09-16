// Package user 提供用户管理能力。
package user

import (
	"database/sql"
	"encoding/json"
	"time"
)

// Role 用户角色。
type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
	RoleGuest Role = "guest"
)

// User 用户 DB 行（DTO 与 Model 严格分离：本结构体仅作为数据库实体）。
type User struct {
	ID            int64        `db:"id"`
	Username      string       `db:"username"`
	PasswordHash  string       `db:"password_hash"`
	Email         sql.NullString `db:"email"`
	Phone         sql.NullString `db:"phone"`
	RealName      sql.NullString `db:"real_name"`
	Avatar        sql.NullString `db:"avatar"`
	DingID        sql.NullString `db:"ding_id"`
	Role          Role         `db:"role"`
	Status        int          `db:"status"`
	TokenVersion  int64        `db:"token_version"`
	LastLoginAt   sql.NullTime   `db:"last_login_at"`
	LastLoginIP   sql.NullString `db:"last_login_ip"`
	CreatedAt     time.Time    `db:"created_at"`
	UpdatedAt     time.Time    `db:"updated_at"`
	DeletedAt     sql.NullTime   `db:"deleted_at"`
}

// UserSummary 列表精简字段。
type UserSummary struct {
	ID          int64           `db:"id"`
	Username    string          `db:"username"`
	Email       string          `db:"email"`
	Phone       string          `db:"phone"`
	RealName    string          `db:"real_name"`
	Avatar      string          `db:"avatar"`
	DingID      string          `db:"ding_id"`
	Role        Role            `db:"role"`
	Status      int             `db:"status"`
	CreatedAt   time.Time       `db:"created_at"`
	// 所属部门列表（json_agg 输出，由 service 解析为 DepartmentRef 切片后暴露给前端）。
	Departments json.RawMessage `db:"departments"`
}