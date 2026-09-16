// Package auth 提供用户认证能力：账号密码、钉钉 OAuth、游客。
package auth

import (
	"errors"

	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// ErrPasswordMismatch 修改密码时旧密码错误。
var ErrPasswordMismatch = errors.New("旧密码错误")

// Mode 认证模式。
type Mode string

const (
	ModePassword Mode = "password"
	ModeDingTalk Mode = "dingtalk"
	ModeGuest    Mode = "guest"
)

// ChangePasswordError 把内部密码错误映射成 AppError。
func ChangePasswordError(err error) *apperrors.AppError {
	if errors.Is(err, ErrPasswordMismatch) {
		return apperrors.New(apperrors.CodeUnauthorized, "旧密码错误")
	}
	return apperrors.Wrap(apperrors.CodeInternal, "修改密码失败", err)
}
