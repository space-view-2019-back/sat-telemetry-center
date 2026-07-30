package dingtalk_sync

import "time"

// DepartmentResp 部门响应。
type DepartmentResp struct {
	ID               int64     `json:"id"`
	DingDeptID       int64     `json:"ding_dept_id"`
	Name             string    `json:"name"`
	ParentDingDeptID int64     `json:"parent_ding_dept_id"`
	ParentID         *int64    `json:"parent_id"`
	Level            int       `json:"level"`
	OrderNum         int       `json:"order_num"`
	Status           int       `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// SyncLogResp 同步日志响应。
type SyncLogResp struct {
	ID                int64      `json:"id"`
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
