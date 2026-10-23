package dailyreport

import (
	"errors"
	"net/http"
	"strconv"

	"sat-telemetry-eval/backend/internal/shared/response"

	"github.com/gin-gonic/gin"
)

// Handler 每日判读报告配置 HTTP 处理器
type Handler struct {
	service   *Service
	scheduler *Scheduler
}

// NewHandler 创建处理器（scheduler 供手动触发与运行状态查询）
func NewHandler(service *Service, scheduler *Scheduler) *Handler {
	return &Handler{service: service, scheduler: scheduler}
}

// parseIDParam 解析路径参数 :id（配置 ID）
func parseIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, 400, "解析失败")
		return 0, false
	}
	return id, true
}

// respondErr 统一错误映射：ValidationError → 400，其余 → 500
func respondErr(c *gin.Context, err error) {
	var ve *ValidationError
	if errors.As(err, &ve) {
		response.Fail(c, http.StatusBadRequest, 400, ve.Message)
		return
	}
	response.Fail(c, http.StatusInternalServerError, 500, err.Error())
}

// ListConfigs 列出配置
// GET /api/daily-report/configs?styleCode=xxx&parentGUID=xxx
func (h *Handler) ListConfigs(c *gin.Context) {
	data, err := h.service.ListConfigs(c.Request.Context(), c.Query("styleCode"), c.Query("parentGUID"))
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": data})
}

// CreateConfig 创建配置
// POST /api/daily-report/configs
func (h *Handler) CreateConfig(c *gin.Context) {
	var req CreateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, 400, err.Error())
		return
	}
	data, err := h.service.CreateConfig(c.Request.Context(), req)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, data)
}

// UpdateConfig 更新配置名称/说明/周期/负责人
// PUT /api/daily-report/configs/:id
func (h *Handler) UpdateConfig(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req UpdateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, 400, err.Error())
		return
	}
	data, err := h.service.UpdateConfig(c.Request.Context(), id, req)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, data)
}

// DeleteConfig 删除配置（级联删除勾选项/任务/运行记录）
// DELETE /api/daily-report/configs/:id
func (h *Handler) DeleteConfig(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := h.service.DeleteConfig(c.Request.Context(), id); err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

// ListItems 查询配置已添加项（含规则详情回显）
// GET /api/daily-report/configs/:id/items
func (h *Handler) ListItems(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	items, err := h.service.ListItemsDetailed(c.Request.Context(), id)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

// SaveItems 全量覆盖保存勾选项
// PUT /api/daily-report/configs/:id/items/batch
func (h *Handler) SaveItems(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req BatchItemsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, 400, err.Error())
		return
	}
	saved, err := h.service.SaveItems(c.Request.Context(), id, req.Items)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"saved": saved})
}

// BulkAddItems 一键批量添加勾选项（服务端按条件查规则全集写入，立即生效）
// POST /api/daily-report/configs/:id/items/bulk-add
func (h *Handler) BulkAddItems(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req BulkAddRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, 400, err.Error())
		return
	}
	result, err := h.service.BulkAddItems(c.Request.Context(), id, req)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, result)
}

// GetTask 查询配置的定时任务
// GET /api/daily-report/configs/:id/task
func (h *Handler) GetTask(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	data, err := h.service.GetTask(c.Request.Context(), id)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, data)
}

// SaveTask 保存定时任务（cron 表达式服务端校验）
// PUT /api/daily-report/configs/:id/task
func (h *Handler) SaveTask(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req SaveTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, 400, err.Error())
		return
	}
	data, err := h.service.SaveTask(c.Request.Context(), id, req)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, data)
}

// TriggerTask 手动触发任务（异步执行；任务缺失 → 400，运行中 → 409，判读库不可用 → 400；不要求已启用）
// POST /api/daily-report/configs/:id/task/trigger
func (h *Handler) TriggerTask(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if !h.service.JudgeBackendAvailable() {
		// 与 BulkAddItems / ExecuteReport 同源：判读库不可用时直接 400，
		// 避免触发看似入队、再异步报错的「假成功」体验。
		response.Fail(c, http.StatusBadRequest, 400, "judge 模块不可用（SQL Server 未启用）")
		return
	}
	task, err := h.service.GetTask(c.Request.Context(), id)
	if err != nil {
		respondErr(c, err)
		return
	}
	if !task.Exists {
		response.Fail(c, http.StatusBadRequest, 400, "解析失败")
		return
	}
	if h.scheduler.IsRunning(id) {
		response.Fail(c, http.StatusConflict, 409, "任务运行中")
		return
	}
	h.scheduler.TriggerRun(id, "manual")
	response.OK(c, gin.H{"triggered": true})
}

// ListRuns 列出报告运行记录
// GET /api/daily-report/runs?configId=xxx&limit=100
func (h *Handler) ListRuns(c *gin.Context) {
	var configID int64
	if v := c.Query("configId"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			response.Fail(c, http.StatusBadRequest, 400, "解析失败")
			return
		}
		configID = id
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	data, err := h.service.ListRuns(c.Request.Context(), configID, limit)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": data})
}

// GetRun 查询单条运行记录
// GET /api/daily-report/runs/:runId
func (h *Handler) GetRun(c *gin.Context) {
	runID, err := strconv.ParseInt(c.Param("runId"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, 400, "解析失败")
		return
	}
	data, err := h.service.GetRun(c.Request.Context(), runID)
	if err != nil {
		respondErr(c, err)
		return
	}
	if data == nil {
		response.Fail(c, http.StatusNotFound, 404, "未找到")
		return
	}
	response.OK(c, data)
}

// DeleteRun 删除报告运行记录（进行中 → 400）
// DELETE /api/daily-report/runs/:runId
func (h *Handler) DeleteRun(c *gin.Context) {
	runID, err := strconv.ParseInt(c.Param("runId"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, 400, "解析失败")
		return
	}
	if err := h.service.DeleteRun(c.Request.Context(), runID); err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

// SaveRun 保存报告结论与明细备注
// PUT /api/daily-report/runs/:runId/save
func (h *Handler) SaveRun(c *gin.Context) {
	runID, err := strconv.ParseInt(c.Param("runId"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, 400, "解析失败")
		return
	}
	var req SaveRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, 400, err.Error())
		return
	}
	run, updated, err := h.service.SaveRun(c.Request.Context(), runID, req)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{
		"run":            run,
		"updatedRemarks": updated,
	})
}

// ListVersionItems 查询配置的星上软件版本统计项
// GET /api/daily-report/configs/:id/version-items
func (h *Handler) ListVersionItems(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	items, err := h.service.ListVersionItems(c.Request.Context(), id)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

// SaveVersionItems 全量覆盖保存星上软件版本统计项
// PUT /api/daily-report/configs/:id/version-items/batch
func (h *Handler) SaveVersionItems(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req BatchVersionItemsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, 400, err.Error())
		return
	}
	saved, err := h.service.SaveVersionItems(c.Request.Context(), id, req.Items)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"saved": saved})
}

// ListRunItems 查询运行判读明细
// GET /api/daily-report/runs/:runId/items
func (h *Handler) ListRunItems(c *gin.Context) {
	runID, err := strconv.ParseInt(c.Param("runId"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, 400, "解析失败")
		return
	}
	run, err := h.service.GetRun(c.Request.Context(), runID)
	if err != nil {
		respondErr(c, err)
		return
	}
	if run == nil {
		response.Fail(c, http.StatusNotFound, 404, "未找到")
		return
	}
	items, err := h.service.ListRunItems(c.Request.Context(), runID)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

// ListRunVersionItems 查询运行星上软件版本统计快照
// GET /api/daily-report/runs/:runId/version-items
func (h *Handler) ListRunVersionItems(c *gin.Context) {
	runID, err := strconv.ParseInt(c.Param("runId"), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, 400, "解析失败")
		return
	}
	run, err := h.service.GetRun(c.Request.Context(), runID)
	if err != nil {
		respondErr(c, err)
		return
	}
	if run == nil {
		response.Fail(c, http.StatusNotFound, 404, "未找到")
		return
	}
	items, err := h.service.ListRunVersionItems(c.Request.Context(), runID)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": items})
}
