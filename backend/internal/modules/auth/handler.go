package auth

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
	"sat-telemetry-eval/backend/internal/shared/response"
)

// Handler 认证 HTTP 处理。
type Handler struct {
	svc *Service
}

// NewHandler 构造 Handler。
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register 挂载路由。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET("/auth/captcha", h.Captcha)
	g.POST("/auth/login", h.LoginByPassword)
	g.POST("/auth/guest", h.LoginAsGuest)
	g.GET("/auth/dingtalk/url", h.DingTalkURL)
	g.POST("/auth/dingtalk/callback", h.DingTalkCallback)
}

// Captcha 生成图形验证码。
func (h *Handler) Captcha(c *gin.Context) {
	resp, err := h.svc.IssueCaptcha(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
		return
	}
	response.OK(c, resp)
}

// LoginByPassword 账号密码登录。
func (h *Handler) LoginByPassword(c *gin.Context) {
	var req PasswordLoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.LoginByPassword(c.Request.Context(), req, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, resp)
}

// LoginAsGuest 游客登录。
func (h *Handler) LoginAsGuest(c *gin.Context) {
	resp, err := h.svc.LoginAsGuest(c.Request.Context(), c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, resp)
}

// DingTalkURL 返回授权地址。
func (h *Handler) DingTalkURL(c *gin.Context) {
	resp, err := h.svc.DingTalkURL()
	if err != nil {
		if err == ErrDingTalkNotConfigured {
			response.Fail(c, http.StatusServiceUnavailable, int(apperrors.CodeInternal), "钉钉服务未配置")
			return
		}
		response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
		return
	}
	response.OK(c, resp)
}

// DingTalkCallback 钉钉 OAuth 回调。
func (h *Handler) DingTalkCallback(c *gin.Context) {
	var req DingTalkCallbackReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.LoginByDingTalk(c.Request.Context(), req, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, resp)
}

// Me 返回当前登录用户。
func (h *Handler) Me(c *gin.Context) {
	uidStr, _ := c.Get(CtxUserID)
	uid, err := strconv.ParseInt(toString(uidStr), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusUnauthorized, int(apperrors.CodeUnauthorized), "invalid uid")
		return
	}
	me, err := h.svc.Me(c.Request.Context(), uid)
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, me)
}

// RegisterProtected 挂载需要登录的路由（由调用方注册中间件）。
func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/auth/me", h.Me)
}

// writeAuthError 将 AppError 映射为 HTTP 状态码。
func writeAuthError(c *gin.Context, err error) {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		httpStatus := http.StatusBadRequest
		switch appErr.Code {
		case apperrors.CodeUnauthorized:
			httpStatus = http.StatusUnauthorized
		case apperrors.CodeForbidden:
			httpStatus = http.StatusForbidden
		case apperrors.CodeNotFound:
			httpStatus = http.StatusNotFound
		case apperrors.CodeConflict:
			httpStatus = http.StatusConflict
		case apperrors.CodeInvalidArgument:
			httpStatus = http.StatusBadRequest
		case apperrors.CodeInternal:
			httpStatus = http.StatusInternalServerError
		}
		response.Fail(c, httpStatus, int(appErr.Code), appErr.Message)
		return
	}
	response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
}

func toString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}