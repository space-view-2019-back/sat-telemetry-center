package user

import (
	stderrors "errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"sat-telemetry-eval/backend/internal/modules/auth"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
	"sat-telemetry-eval/backend/internal/shared/response"
)

// Handler 用户管理 HTTP 处理层。
type Handler struct {
	svc *Service
}

// NewHandler 构造 Handler。
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register 挂载到路由组（路由组已挂在 /api/v1）。
func (h *Handler) Register(g *gin.RouterGroup) {
	users := g.Group("/users")
	{
		users.POST("", h.Create)
		users.GET("", h.List)
		users.POST("/sync-org", h.SyncOrg)

		users.GET("/:id", h.Get)
		users.PUT("/:id", h.Update)
		users.PATCH("/:id/status", h.ChangeStatus)
		users.DELETE("/:id", h.Delete)

		users.POST("/:id/reset-password", h.ResetPassword)
		users.POST("/:id/sync-dinginfo", h.SyncDing)
		users.PATCH("/:id/phone", h.ChangePhone)
	}
}

// =============================================================
// 接口
// =============================================================

// Create POST /users
func (h *Handler) Create(c *gin.Context) {
	var req CreateUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, resp)
}

// List GET /users
func (h *Handler) List(c *gin.Context) {
	var q ListUsersReq
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.List(c.Request.Context(), q)
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, resp)
}

// Get GET /users/:id
func (h *Handler) Get(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, resp)
}

// Update PUT /users/:id
func (h *Handler) Update(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	var req UpdateUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	if err := h.svc.UpdateBasic(c.Request.Context(), id, req); err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, gin.H{})
}

// ChangeStatus PATCH /users/:id/status
func (h *Handler) ChangeStatus(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	var req ChangeStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	if err := h.svc.ChangeStatus(c.Request.Context(), id, req.Status); err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, gin.H{})
}

// Delete DELETE /users/:id
func (h *Handler) Delete(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	if err := h.svc.SoftDelete(c.Request.Context(), id); err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, gin.H{})
}

// ResetPassword POST /users/:id/reset-password
func (h *Handler) ResetPassword(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	var req ResetPasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), id, req); err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, gin.H{})
}

// SyncDing POST /users/:id/sync-dinginfo
func (h *Handler) SyncDing(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.SyncDingByUser(c.Request.Context(), id)
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, resp)
}

// ChangePhone PATCH /users/:id/phone
func (h *Handler) ChangePhone(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	var req ChangePhoneReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.ChangePhone(c.Request.Context(), id, req)
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, resp)
}

// SyncOrg POST /users/sync-org
func (h *Handler) SyncOrg(c *gin.Context) {
	resp, err := h.svc.SyncOrg(c.Request.Context())
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, resp)
}

// =============================================================
// helpers
// =============================================================

func parseID(c *gin.Context) (int64, error) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperrors.New(apperrors.CodeInvalidArgument, "用户 ID 不合法")
	}
	return id, nil
}

func writeUserError(c *gin.Context, err error) {
	var appErr *apperrors.AppError
	if stderrors.As(err, &appErr) {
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

// 引用 auth 包避免未使用报错。
var _ = auth.CtxUserID