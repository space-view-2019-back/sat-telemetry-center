package user

import "time"

// CreateUserReq 创建用户请求。
type CreateUserReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Phone    string `json:"phone"`
	Email    string `json:"email,omitempty"`
	RealName string `json:"real_name,omitempty"`
	Role     string `json:"role,omitempty"` // 默认为 user
}

// UpdateUserReq 更新用户基础信息。
//
// 仅非空字段生效；不允许通过此接口修改 username / password。
type UpdateUserReq struct {
	Email    *string `json:"email,omitempty"`
	Phone    *string `json:"phone,omitempty"`
	RealName *string `json:"real_name,omitempty"`
	Avatar   *string `json:"avatar,omitempty"`
}

// ChangeStatusReq 切换状态。
type ChangeStatusReq struct {
	Status int `json:"status"`
}

// ResetPasswordReq 重置密码。
type ResetPasswordReq struct {
	NewPassword string `json:"new_password"`
}

// ChangePhoneReq 修改手机号。
type ChangePhoneReq struct {
	Phone string `json:"phone"`
}

// ListUsersReq 列表请求。
//
// DeptID 接收字符串形式的雪花 ID，避免查询参数 int64 在大数时被 JS / 浏览器
// 截断导致精度丢失。repository 内 ParseInt 解析。
type ListUsersReq struct {
	Keyword  string  `form:"keyword"`
	Status   *int    `form:"status"`
	Role     string  `form:"role"`
	DeptID   *string `form:"dept_id"` // 字符串形式雪花 ID
	Page     int     `form:"page"`
	PageSize int     `form:"page_size"`
}

// UserResp 用户详情返回。
type UserResp struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	Email        string     `json:"email,omitempty"`
	Phone        string     `json:"phone,omitempty"`
	RealName     string     `json:"real_name,omitempty"`
	Avatar       string     `json:"avatar,omitempty"`
	DingID       string     `json:"ding_id,omitempty"`
	Role         string     `json:"role"`
	Status       int        `json:"status"`
	TokenVersion int64      `json:"-"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
	LastLoginIP  string     `json:"last_login_ip,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// UserListItemResp 列表精简项。
type UserListItemResp struct {
	ID          string          `json:"id"`
	Username    string          `json:"username"`
	Email       string          `json:"email,omitempty"`
	Phone       string          `json:"phone,omitempty"`
	RealName    string          `json:"real_name,omitempty"`
	Avatar      string          `json:"avatar,omitempty"`
	DingID      string          `json:"ding_id,omitempty"`
	Role        string          `json:"role"`
	Status      int             `json:"status"`
	CreatedAt   time.Time       `json:"created_at"`
	// 所属部门精简信息（id/name/ding_dept_id）；一个人可能属于多个部门。
	Departments []DepartmentRef `json:"departments"`
}

// DepartmentRef 部门精简引用（用于嵌套在用户列表中）。
type DepartmentRef struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	DingDeptID string `json:"ding_dept_id"`
}

// PageResp 通用分页响应。
type PageResp struct {
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
	List     interface{} `json:"list"`
}

// SyncDingResp 同步钉钉返回。
type SyncDingResp struct {
	DingID string `json:"ding_id,omitempty"`
	Avatar string `json:"avatar,omitempty"`
	Bound  bool   `json:"bound"` // true=找到并绑定；false=未找到并清空
}

// SyncOrgResp 组织架构同步报告。
type SyncOrgResp struct {
	Updated  int      `json:"updated"`
	Created  int      `json:"created"`
	Skipped  int      `json:"skipped"`
	Failures []string `json:"failures,omitempty"`
}