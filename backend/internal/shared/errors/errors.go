// Package errors 提供统一错误码。
package errors

// Code 是应用层错误码。
type Code int

const (
	// CodeOK 成功。
	CodeOK Code = 0
	// CodeInvalidArgument 参数错误。
	CodeInvalidArgument Code = 40000
	// CodeUnauthorized 未授权。
	CodeUnauthorized Code = 40100
	// CodeForbidden 无权限。
	CodeForbidden Code = 40300
	// CodeNotFound 资源不存在。
	CodeNotFound Code = 40400
	// CodeConflict 资源冲突。
	CodeConflict Code = 40900
	// CodeInternal 内部错误。
	CodeInternal Code = 50000
)

// AppError 携带错误码的可错误。
type AppError struct {
	Code    Code
	Message string
	Cause   error
}

func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause != nil {
		return e.Message + ": " + e.Cause.Error()
	}
	return e.Message
}

// New 创建一个 AppError。
func New(code Code, msg string) *AppError {
	return &AppError{Code: code, Message: msg}
}

// Wrap 包装一个错误。
func Wrap(code Code, msg string, cause error) *AppError {
	return &AppError{Code: code, Message: msg, Cause: cause}
}
