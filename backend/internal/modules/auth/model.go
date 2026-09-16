package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"
)

// LoginLog 登录日志。
type LoginLog struct {
	ID         int64     `db:"id"`
	UserID     *int64    `db:"user_id"`
	Username   string    `db:"username"`
	LoginType  string    `db:"login_type"` // password / dingtalk / guest
	Status     int       `db:"status"`     // 1 成功 0 失败
	FailReason string    `db:"fail_reason"`
	IP         string    `db:"ip"`
	UserAgent  string    `db:"user_agent"`
	LoginAt    time.Time `db:"login_at"`
}

// LoginType 枚举。
const (
	LoginTypePassword = "password"
	LoginTypeDingTalk = "dingtalk"
	LoginTypeGuest    = "guest"
)

// ErrGuestPoolFull 游客池已满。
var ErrGuestPoolFull = errors.New("guest pool full")

// ErrDingTalkNotConfigured 钉钉未配置。
var ErrDingTalkNotConfigured = errors.New("dingtalk not configured")

// ErrDingTalkUserNotFound 钉钉未找到对应用户。
var ErrDingTalkUserNotFound = errors.New("dingtalk user not found")

// ErrDingTalkDeptNotFound 钉钉未找到对应部门。
var ErrDingTalkDeptNotFound = errors.New("dingtalk department not found")

// ErrDingTalkRateLimited 钉钉接口限流。
var ErrDingTalkRateLimited = errors.New("dingtalk rate limited")

// randomHex 生成 n 字节的十六进制随机串。
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// min 自定义 min（兼容 1.21 之前版本）。
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}