// Package judge - handler.go: 判读中心 HTTP API。
package judge

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"sat-telemetry-eval/backend/internal/modules/judge/rule"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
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
// 路由：
//   - GET    /judge/rules                         列表
//   - POST   /judge/rules                         创建
//   - GET    /judge/rule-params                    已发布规则涉及的 parameter_code（用于筛选下拉）
//   - GET    /judge/rules/:id                     详情
//   - PUT    /judge/rules/:id                     覆盖草稿
//   - DELETE /judge/rules/:id                     软删除
//   - POST   /judge/rules/:id/publish             发布（按 id，依据已保存草稿生成发布版本）
//   - POST   /judge/rules/:id/disable             禁用
//   - POST   /judge/rules/:id/enable              启用
//   - POST   /judge/rules/publish                 一站式发布：校验通过后直接保存并发布（不再需要前端额外调用 :id/publish）
//   - POST   /judge/rules/simulate                模拟运行（不写库）
//   - GET    /judge/rules/:id/revisions           历史
//   - GET    /judge/evaluations                  判读结果列表
func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/judge/rules", h.List)
	g.POST("/judge/rules", h.Create)
	g.GET("/judge/rule-params", h.ListParams)
	g.GET("/judge/rules/:id", h.Detail)
	g.PUT("/judge/rules/:id", h.Update)
	g.DELETE("/judge/rules/:id", h.Delete)
	g.POST("/judge/rules/:id/publish", h.Publish)
	g.POST("/judge/rules/:id/disable", h.Disable)
	g.POST("/judge/rules/:id/enable", h.Enable)
	g.POST("/judge/rules/publish", h.PublishDirect)
	g.POST("/judge/rules/simulate", h.Simulate)
	g.GET("/judge/rules/:id/revisions", h.Revisions)
	g.GET("/judge/evaluations", h.ListEvaluations)
}

// RegisterPublic 健康检查（无需登录）。
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	g.GET("/judge/health", h.Health)
}

// =============================================================
// 规则 CRUD
// =============================================================

// Create POST /judge/rules
func (h *Handler) Create(c *gin.Context) {
	var req CreateRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	tenantID := tenantIDFromCtx(c)
	def := rule.RuleDefinition{
		TenantID:          tenantID,
		RuleCode:          req.RuleCode,
		RuleName:          req.RuleName,
		Priority:          req.Priority,
		MissingDataPolicy: orDefault(req.MissingDataPolicy, "ON_ACCESS"),
		RuleTree:          req.RuleTree,
		Scope:             req.Scope,
		SatelliteCode:     req.SatelliteCode,
	}
	operator := userIDFromCtx(c)
	ruleID, revisionID, err := h.svc.CreateRule(c.Request.Context(), def, operator)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{
		"id":         strconv.FormatInt(ruleID, 10),
		"revisionId": strconv.FormatInt(revisionID, 10),
		"ruleCode":   def.RuleCode,
	})
}

// Update PUT /judge/rules/:id
func (h *Handler) Update(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	var req UpdateRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	tenantID := tenantIDFromCtx(c)
	def := rule.RuleDefinition{
		TenantID:          tenantID,
		RuleCode:          "", // 编码不变
		RuleName:          req.RuleName,
		Priority:          req.Priority,
		MissingDataPolicy: orDefault(req.MissingDataPolicy, "ON_ACCESS"),
		RuleTree:          req.RuleTree,
		Scope:             req.Scope,
		SatelliteCode:     req.SatelliteCode,
	}
	operator := userIDFromCtx(c)
	revisionID, err := h.svc.UpdateRule(c.Request.Context(), id, def, operator)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"revisionId": strconv.FormatInt(revisionID, 10)})
}

// Detail GET /judge/rules/:id
func (h *Handler) Detail(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	detail, err := h.svc.RuleDetail(c.Request.Context(), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, detail)
}

// List GET /judge/rules
func (h *Handler) List(c *gin.Context) {
	var q ListRuleReq
	_ = c.ShouldBindQuery(&q)
	resp, err := h.svc.ListRules(c.Request.Context(), q)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, resp)
}

// ListParams GET /judge/rule-params → 已发布规则涉及的 distinct parameter_code 列表。
//
// 用于前端规则列表的「参数编码」筛选下拉。
// 注意：路径故意放在 /judge/rules/:id 之外，避免被当成 :id="params" 解析。
func (h *Handler) ListParams(c *gin.Context) {
	codes, err := h.svc.ListPublishedParameterCodes(c.Request.Context())
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"list": codes})
}

// Delete DELETE /judge/rules/:id
func (h *Handler) Delete(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id, userIDFromCtx(c)); err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"id": strconv.FormatInt(id, 10)})
}

// Publish POST /judge/rules/:id/publish
func (h *Handler) Publish(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	_, old, err := h.svc.Publish(c.Request.Context(), id, userIDFromCtx(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	resp := gin.H{"id": strconv.FormatInt(id, 10)}
	if old != nil {
		resp["retiredRevisionId"] = strconv.FormatInt(*old, 10)
	}
	response.OK(c, resp)
}

// Disable POST /judge/rules/:id/disable
func (h *Handler) Disable(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	if err := h.svc.Disable(c.Request.Context(), id, userIDFromCtx(c)); err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"id": strconv.FormatInt(id, 10)})
}

// Enable POST /judge/rules/:id/enable
func (h *Handler) Enable(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	if err := h.svc.Enable(c.Request.Context(), id, userIDFromCtx(c)); err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"id": strconv.FormatInt(id, 10)})
}

// PublishDirect POST /judge/rules/publish
// 一站式发布：先服务端校验，校验通过则直接保存（新增或覆盖草稿）并发布。
// 校验不通过时不写库，返回 valid=false 与 errors（HTTP 200）。
func (h *Handler) PublishDirect(c *gin.Context) {
	var req PublishRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	tenantID := tenantIDFromCtx(c)
	def := rule.RuleDefinition{
		TenantID:          tenantID,
		RuleCode:          req.RuleCode,
		RuleName:          req.RuleName,
		Priority:          req.Priority,
		MissingDataPolicy: orDefault(req.MissingDataPolicy, "ON_ACCESS"),
		RuleTree:          req.RuleTree,
		Scope:             req.Scope,
		SatelliteCode:     req.SatelliteCode,
	}
	if req.RuleID != "" {
		ruleID, perr := strconv.ParseInt(req.RuleID, 10, 64)
		if perr != nil {
			response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "ruleId 非法: "+perr.Error())
			return
		}
		def.RuleCode = "" // 编辑已有规则时不改变其编码
		out, err := h.svc.ValidateAndPublish(c.Request.Context(), def, ruleID, userIDFromCtx(c))
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, out)
		return
	}
	out, err := h.svc.ValidateAndPublish(c.Request.Context(), def, 0, userIDFromCtx(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, out)
}

// Simulate POST /judge/rules/simulate
func (h *Handler) Simulate(c *gin.Context) {
	var req SimulateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	out, err := h.svc.Simulate(c.Request.Context(), req)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, out)
}

// Revisions GET /judge/rules/:id/revisions
func (h *Handler) Revisions(c *gin.Context) {
	id, err := parseSnowflake(c, "id")
	if err != nil {
		return
	}
	rows, err := h.svc.ListRevisions(c.Request.Context(), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, gin.H{"list": rows})
}

// ListEvaluations GET /judge/evaluations
func (h *Handler) ListEvaluations(c *gin.Context) {
	var q EvaluationListReq
	_ = c.ShouldBindQuery(&q)
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	rows, total, err := h.svc.repo.ListEvaluationResults(c.Request.Context(), q)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	list := make([]EvaluationListItem, 0, len(rows))
	for _, r := range rows {
		it := EvaluationListItem{
			ID:                   strconv.FormatInt(r.ID, 10),
			DeviceID:             r.DeviceID,
			RuleID:               strconv.FormatInt(r.RuleID, 10),
			RevisionID:           strconv.FormatInt(r.RevisionID, 10),
			RuleCode:             r.RuleCode,
			TriggerEventID:       r.TriggerEventID,
			TriggerParameterCode: r.TriggerParameterCode,
			ReasonCode:           r.ReasonCode,
			EvaluationStatus:     r.EvaluationStatus,
			Matched:              r.Matched,
			DurationMicroseconds: r.DurationMicroseconds,
		}
		if r.Message != nil {
			it.Message = *r.Message
		}
		// 时间字段
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05.000", "2006-01-02 15:04:05"} {
			if t, err := timeParse(layout, r.TriggerSampleTime); err == nil {
				it.TriggerSampleTime = t
				break
			}
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05.000", "2006-01-02 15:04:05"} {
			if t, err := timeParse(layout, r.CreatedAt); err == nil {
				it.CreatedAt = t
				break
			}
		}
		list = append(list, it)
	}
	response.OK(c, EvaluationListResp{Total: total, Page: page, PageSize: pageSize, List: list})
}

// Health GET /judge/health
func (h *Handler) Health(c *gin.Context) {
	response.OK(c, HealthResp{Status: "ok"})
}

// =============================================================
// helpers
// =============================================================

func parseSnowflake(c *gin.Context, field string) (int64, error) {
	s := c.Param(field)
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), field+" 不合法")
		return 0, err
	}
	return id, nil
}

func tenantIDFromCtx(c *gin.Context) string {
	if v, ok := c.Get("tenantId"); ok {
		if s, ok2 := v.(string); ok2 {
			return s
		}
	}
	// 单租户 MVP：统一 default。
	return "default"
}

func userIDFromCtx(c *gin.Context) string {
	if v, ok := c.Get("userId"); ok {
		if s, ok2 := v.(string); ok2 {
			return s
		}
	}
	if v, ok := c.Get("username"); ok {
		if s, ok2 := v.(string); ok2 {
			return s
		}
	}
	return "anonymous"
}

func writeServiceError(c *gin.Context, err error) {
	switch {
	case err == nil:
		return
	case errErrorIs(err, ErrRuleNotFound):
		response.Fail(c, http.StatusNotFound, CodeRuleNotFound, "规则不存在")
	case errErrorIs(err, ErrCompile):
		response.Fail(c, http.StatusBadRequest, CodeCompileFailed, err.Error())
	default:
		response.Fail(c, http.StatusInternalServerError, CodeInternal, err.Error())
	}
}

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
