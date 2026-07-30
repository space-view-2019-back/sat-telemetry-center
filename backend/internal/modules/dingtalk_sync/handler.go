package dingtalk_sync

import (
	"net/http"
	"strconv"
	"sync"

	"github.com/gin-gonic/gin"

	"sat-telemetry-eval/backend/internal/modules/auth"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
	"sat-telemetry-eval/backend/internal/shared/response"
)

// Handler HTTP 处理层。
type Handler struct {
	svc *Service
}

// NewHandler 构造 Handler。
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register 挂载到 /api/v1/dingtalk-sync 路由组（路由组必须已经过 JWT + RequireRole("admin")）。
func (h *Handler) Register(g *gin.RouterGroup) {
	group := g.Group("/dingtalk-sync")
	{
		group.GET("/departments", h.ListDepartments)
		group.GET("/users/:id/departments", h.ListUserDepartments)
		group.GET("/logs", h.ListLogs)
		group.GET("/status", h.Status)
		group.POST("/trigger", h.Trigger)
		group.POST("/deactivate-inactive", h.DeactivateInactive)
	}
}

// =============================================================
// 接口
// =============================================================

// ListDepartments GET /dingtalk-sync/departments
func (h *Handler) ListDepartments(c *gin.Context) {
	includeInactive := c.Query("include_inactive") == "true"
	list, err := h.svc.ListDepartments(c.Request.Context(), includeInactive)
	if err != nil {
		writeError(c, err)
		return
	}
	if list == nil {
		list = []DepartmentResp{}
	}
	response.OK(c, &DepartmentsResp{List: list})
}

// ListUserDepartments GET /dingtalk-sync/users/:id/departments
func (h *Handler) ListUserDepartments(c *gin.Context) {
	id, err := parseUserID(c)
	if err != nil {
		writeError(c, err)
		return
	}
	list, err := h.svc.ListUserDepartments(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	if list == nil {
		list = []DepartmentResp{}
	}
	response.OK(c, &UserDepartmentsResp{List: list})
}

// ListLogs GET /dingtalk-sync/logs
func (h *Handler) ListLogs(c *gin.Context) {
	var q ListLogsReq
	// gin 解析失败不返回错误（form 缺字段正常），改为手动读 query 兜底
	_ = c.ShouldBindQuery(&q)
	if q.PageSize == 0 {
		if v := c.Query("page_size"); v != "" {
			// ignore parse error here
			_, _ = parseInt(v, &q.PageSize)
		}
	}
	if q.Page == 0 {
		if v := c.Query("page"); v != "" {
			_, _ = parseInt(v, &q.Page)
		}
	}
	if q.SyncType == "" {
		q.SyncType = c.Query("sync_type")
	}
	if q.Status == "" {
		q.Status = c.Query("status")
	}
	resp, err := h.svc.ListLogs(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// Status GET /dingtalk-sync/status
func (h *Handler) Status(c *gin.Context) {
	st, err := h.svc.Status(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, st)
}

// triggerMu 防表单/恶意重复触发；调度器不会进入此 handler。
var triggerMu sync.Mutex

// Trigger POST /dingtalk-sync/trigger
func (h *Handler) Trigger(c *gin.Context) {
	triggerMu.Lock()
	defer triggerMu.Unlock()
	if err := h.svc.Trigger(c.Request.Context()); err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, gin.H{"message": "同步任务已提交"})
}

// DeactivateInactive POST /dingtalk-sync/deactivate-inactive
func (h *Handler) DeactivateInactive(c *gin.Context) {
	triggerMu.Lock()
	defer triggerMu.Unlock()
	n, err := h.svc.DeactivateInactive(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, &DeactivateResp{Deactivated: n})
}

// =============================================================
// 工具
// =============================================================

func parseUserID(c *gin.Context) (int64, error) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperrors.New(apperrors.CodeInvalidArgument, "用户 ID 不合法")
	}
	return id, nil
}

func writeError(c *gin.Context, err error) {
	if ae, ok := err.(*apperrors.AppError); ok && ae != nil {
		httpStatus := http.StatusBadRequest
		switch ae.Code {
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
		response.Fail(c, httpStatus, int(ae.Code), ae.Message)
		return
	}
	response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
}

// 引用 auth 包避免未使用告警
var _ = auth.CtxUserID

func parseInt(s string, out *int) (int, error) {
	n := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch < '0' || ch > '9' {
			return 0, apperrors.New(apperrors.CodeInvalidArgument, "参数格式错误")
		}
		n = n*10 + int(ch-'0')
	}
	*out = n
	return n, nil
}
