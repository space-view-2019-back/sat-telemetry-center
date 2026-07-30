// Package response 提供统一响应结构。
package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Body 为统一响应体。
type Body struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// OK 返回成功响应。
func OK(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Body{Code: 0, Message: "ok", Data: data})
}

// Fail 返回业务错误。
func Fail(c *gin.Context, httpStatus, code int, msg string) {
	c.JSON(httpStatus, Body{Code: code, Message: msg})
}

// InternalError 统一 500 输出。
func InternalError(c *gin.Context, err error) {
	Fail(c, http.StatusInternalServerError, 500, err.Error())
}
