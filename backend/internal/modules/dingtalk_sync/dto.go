package dingtalk_sync

import "time"

// DepartmentResp 部门响应。
//
// 所有 ID 字段直接以 string 形式返回，从数据库 int64 转 string 一律通过 strconv.FormatInt，
// 完全绕开 JSON 序列化层（无论是 int64 数字还是 int64+",string"）的任何潜在精度问题。
type DepartmentResp struct {
	ID               string    `json:"id"`
	DingDeptID       string    `json:"ding_dept_id"`
	Name             string    `json:"name"`
	ParentDingDeptID string    `json:"parent_ding_dept_id"`
	ParentID         *string   `json:"parent_id,omitempty"`
	Level            int       `json:"level"`
	OrderNum         int       `json:"order_num"`
	Status           int       `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// SyncLogResp 同步日志响应。
type SyncLogResp struct {
	ID                string     `json:"id"`
	SyncType          string     `json:"sync_type"`
	Status            string     `json:"status"`
	StartAt           time.Time  `json:"start_at"`
	EndAt             *time.Time `json:"end_at,omitempty"`
	DurationSeconds   *int64     `json:"duration_seconds,omitempty"`
	TotalDepartments  int        `json:"total_departments"`
	SyncedDepartments int        `json:"synced_departments"`
	FailedDepartments int        `json:"failed_departments"`
	TotalUsers        int        `json:"total_users"`
	SyncedUsers       int        `json:"synced_users"`
	FailedUsers       int        `json:"failed_users"`
	DeactivatedUsers  int        `json:"deactivated_users"`
	ErrorMessage      string     `json:"error_message,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

// ListLogsReq 列表请求。
type ListLogsReq struct {
	SyncType string `form:"sync_type"`
	Status   string `form:"status"`
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
}

// ListLogsResp 列表响应。
type ListLogsResp struct {
	Total    int64        `json:"total"`
	Page     int          `json:"page"`
	PageSize int          `json:"page_size"`
	List     []SyncLogResp `json:"list"`
}

// SyncStatusResp 状态响应。
type SyncStatusResp struct {
	IsRunning     bool        `json:"is_running"`
	LastSyncAt    *time.Time  `json:"last_sync_at,omitempty"`
	LastSyncType  string      `json:"last_sync_type,omitempty"`
	LastSyncStatus string     `json:"last_sync_status,omitempty"`
}

// DepartmentsResp 部门列表响应。
type DepartmentsResp struct {
	List []DepartmentResp `json:"list"`
}

// UserDepartmentsResp 用户部门列表响应。
type UserDepartmentsResp struct {
	List []DepartmentResp `json:"list"`
}

// DeactivateResp 手动离职处理响应。
type DeactivateResp struct {
	Deactivated int `json:"deactivated"`
}
