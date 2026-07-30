// Package auth 提供用户认证能力：账号密码、钉钉 OAuth、游客。
package auth

// Mode 认证模式。
type Mode string

const (
	ModePassword Mode = "password"
	ModeDingTalk Mode = "dingtalk"
	ModeGuest    Mode = "guest"
)
