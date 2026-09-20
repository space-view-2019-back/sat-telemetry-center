// Package fault_disposal - handler.go: 故障处置流程配置 HTTP API。
package fault_disposal

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"sat-telemetry-eval/backend/internal/modules/auth"
	"sat-telemetry-eval/backend/internal/shared/response"
)

// Handler HTTP 处理层。
type Handler struct {
	svc *Service
}

// NewHandler 构造 Handler。
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterProtected 挂载到已过 JWT 鉴权的路由组。
//
// 路由（业务前缀 /fault-disposal）：
//   - GET    /fault-disposal/flows                 列表（筛选 + 分页 + 全量统计）
//   - POST   /fault-disposal/flows                 新建（存草稿 / 保存并发布）
//   - GET    /fault-disposal/flows/:id             详情（含流程树与已物化 YAML）
//   - PUT    /fault-disposal/flows/:id             更新（覆盖草稿 / 保存并发布）
//   - DELETE /fault-disposal/flows/:id             软删除
//   - POST   /fault-disposal/flows/:id/publish     发布（请求体同「保存并发布」）
//   - POST   /fault-disposal/flows/:id/duplicate   复制为草稿（自动分配新编号）
func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/fault-disposal/flows", h.List)
	g.POST("/fault-disposal/flows", h.Create)
	g.GET("/fault-disposal/flows/:id", h.Detail)
	g.PUT("/fault-disposal/flows/:id", h.Update)
	g.DELETE("/fault-disposal/flows/:id", h.Delete)
	g.POST("/fault-disposal/flows/:id/publish", h.Publish)
	g.POST("/fault-disposal/flows/:id/duplicate", h.Duplicate)
}

// =============================================================
// 接口实现
// =============================================================

// List GET /fault-disposal/flows
func (h *Handler) List(c *gin.Context) {
	var req ListFlowReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "查询参数解析失败: "+err.Error())
		return
	}
	resp, err := h.svc.ListFlows(c.Request.Context(), tenantIDFromCtx(c), req)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, resp)
}

// Create POST /fault-disposal/flows
func (h *Handler) Create(c *gin.Context) {
	var req SaveFlowReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	resp, err := h.svc.CreateFlow(c.Request.Context(), tenantIDFromCtx(c), req, userIDFromCtx(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, resp)
}

// Detail GET /fault-disposal/flows/:id
func (h *Handler) Detail(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	resp, err := h.svc.GetFlow(c.Request.Context(), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, resp)
}

// Update PUT /fault-disposal/flows/:id
func (h *Handler) Update(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	var req SaveFlowReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	resp, err := h.svc.UpdateFlow(
		c.Request.Context(), id, tenantIDFromCtx(c), req, userIDFromCtx(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, resp)
}

// Delete DELETE /fault-disposal/flows/:id
func (h *Handler) Delete(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	resp, err := h.svc.DeleteFlow(c.Request.Context(), id, userIDFromCtx(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, resp)
}

// Publish POST /fault-disposal/flows/:id/publish
func (h *Handler) Publish(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	var req SaveFlowReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	resp, err := h.svc.PublishFlow(
		c.Request.Context(), id, tenantIDFromCtx(c), req, userIDFromCtx(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, resp)
}

// Duplicate POST /fault-disposal/flows/:id/duplicate
func (h *Handler) Duplicate(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	resp, err := h.svc.DuplicateFlow(
		c.Request.Context(), id, tenantIDFromCtx(c), userIDFromCtx(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, resp)
}

// =============================================================
// helpers
// =============================================================

func parseSnowflake(c *gin.Context, field string) (int64, error) {
	raw := c.Param(field)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, CodeInvalidArgument, field+" 不合法")
		return 0, err
	}
	return id, nil
}

// tenantIDFromCtx 取租户标识。
//
// 当前为单租户 MVP：JWT 未携带租户 claim，统一 default（与 judge 模块一致）。
// 未来接入多租户时，只需在鉴权中间件 c.Set("tenantId", ...) 即可自动生效。
func tenantIDFromCtx(c *gin.Context) string {
	if v, ok := c.Get("tenantId"); ok {
		if s, ok2 := v.(string); ok2 && s != "" {
			return s
		}
	}
	return "default"
}

// userIDFromCtx 取当前登录用户 ID（写入 created_by / updated_by）。
//
// 使用 auth.CtxUserID（鉴权中间件实际写入的 key），
// 而非自行猜测的 "userId" / "username" — 那些 key 从未被赋值。
func userIDFromCtx(c *gin.Context) string {
	if v, ok := c.Get(auth.CtxUserID); ok {
		if s, ok2 := v.(string); ok2 && s != "" {
			return s
		}
	}
	return "anonymous"
}

func writeServiceError(c *gin.Context, err error) {
	switch {
	case err == nil:
		return
	case errErrorIs(err, ErrFlowNotFound):
		response.Fail(c, http.StatusNotFound, CodeFlowNotFound, "故障处置流程不存在")
	case errErrorIs(err, ErrRevisionNotFound):
		response.Fail(c, http.StatusNotFound, CodeRevisionNotFound, "修订版本不存在")
	case errErrorIs(err, ErrFaultNoConflict):
		response.Fail(c, http.StatusConflict, CodeFlowConflict, err.Error())
	case errErrorIs(err, ErrValidateFailed):
		response.Fail(c, http.StatusBadRequest, CodeValidateFailed, err.Error())
	default:
		response.Fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
	}
}

// errErrorIs 逐层 Unwrap 比对 sentinel 错误（等价 errors.Is，避免额外 import）。
func errErrorIs(err, target error) bool {
	for err != nil {
		if err == target {
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}
