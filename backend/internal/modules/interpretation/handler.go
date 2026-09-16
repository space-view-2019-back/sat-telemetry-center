package interpretation

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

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

// Register 挂载到 /api/v1/platform 路由组（已过 JWT 鉴权）。
//
// 路由列表：
//   - POST /platform/data/sync                       卫星基础数据统一接入
//   - POST /platform/telemetry/frame/batch           卫星帧数据批量入库
//   - POST /platform/telemetry/package/batch         遥测包数据批量入库
//   - POST /platform/telemetry/param/batch           遥测参数数据批量入库
//   - GET  /platform/satellites                      卫星列表（只读）
//   - GET  /platform/packages                        遥测包列表（只读）
//   - GET  /platform/params                          遥测参数列表（只读）
//   - GET  /platform/instruction-groups              指令组列表（只读）
//   - GET  /platform/instructions                    指令列表（只读）
//   - POST /platform/satellite/instructions/sync     卫星指令同步（全量）
//   - GET  /platform/sync-logs                       同步日志列表（支持 sync_type 过滤）
//   - GET  /platform/sync-logs/:id                   同步日志详情
//   - POST /platform/satellites/:id/classify-params  AI 参数分类（拉数据 → 调 AI 服务 → 返回建议）
//   - POST /platform/params/apply-classification     应用分类结果（批量更新 b_param.para_type）
func (h *Handler) Register(g *gin.RouterGroup) {
	group := g.Group("/platform")
	{
		// 接入 / 批量入库
		group.POST("/data/sync", h.SyncBaseData)
		group.POST("/telemetry/frame/batch", h.IngestFrames)
		group.POST("/telemetry/package/batch", h.IngestPackages)
		group.POST("/telemetry/param/batch", h.IngestParams)

		// 只读管理
		group.GET("/satellites", h.ListSatellites)
		group.GET("/satellites/:id/tree", h.GetSatelliteTree)
		group.GET("/packages", h.ListPackages)
		group.GET("/params", h.ListParams)
		group.GET("/instruction-groups", h.ListInstructionGroups)
		group.GET("/instructions", h.ListInstructions)

		// 卫星指令同步（全量）
		group.POST("/satellite/instructions/sync", h.SyncInstructions)

		// 同步日志
		group.GET("/sync-logs", h.ListSyncLogs)
		group.GET("/sync-logs/:id", h.GetSyncLogDetail)

		// AI 参数分类（代理 telemetry-analysis-service）
		group.POST("/satellites/:id/classify-params", h.ClassifySatelliteParams)
		group.POST("/params/apply-classification", h.ApplyParamClassification)
	}
}

// =============================================================
// 接入 / 批量入库
// =============================================================

// SyncBaseData POST /platform/data/sync
func (h *Handler) SyncBaseData(c *gin.Context) {
	var reqs []SyncSatelliteItem
	if err := c.ShouldBindJSON(&reqs); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	requestID := c.GetHeader("X-Request-Id")
	resp, err := h.svc.SyncBaseData(c.Request.Context(), reqs, requestID)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// IngestFrames POST /platform/telemetry/frame/batch
func (h *Handler) IngestFrames(c *gin.Context) {
	var req FrameBatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	requestID := c.GetHeader("X-Request-Id")
	resp, err := h.svc.IngestFrames(c.Request.Context(), req.DataList, requestID)
	if err != nil {
		writeError(c, err)
		return
	}
	h.applyBatchHTTPStatus(c, resp)
}

// IngestPackages POST /platform/telemetry/package/batch
func (h *Handler) IngestPackages(c *gin.Context) {
	var req PackageBatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	requestID := c.GetHeader("X-Request-Id")
	resp, err := h.svc.IngestPackages(c.Request.Context(), req.DataList, requestID)
	if err != nil {
		writeError(c, err)
		return
	}
	h.applyBatchHTTPStatus(c, resp)
}

// IngestParams POST /platform/telemetry/param/batch
func (h *Handler) IngestParams(c *gin.Context) {
	var req ParamBatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	requestID := c.GetHeader("X-Request-Id")
	resp, err := h.svc.IngestParams(c.Request.Context(), req.DataList, requestID)
	if err != nil {
		writeError(c, err)
		return
	}
	h.applyBatchHTTPStatus(c, resp)
}

// applyBatchHTTPStatus 按文档 4.7 节映射 HTTP 状态：
//   200 = 全部成功或部分成功；400 = 批次超限/空列表；409 = 幂等冲突。
func (h *Handler) applyBatchHTTPStatus(c *gin.Context, resp *BatchResponse) {
	switch resp.Status {
	case "SUCCESS", "PARTIAL_SUCCESS", "":
		response.OK(c, resp)
	case "FAILED":
		// 全部失败时仍返回 200 + FAILED 状态（设计文档 4.7：全部成功或部分成功 → 200；
		// 全部失败也允许调用方从 results 拿到明细）
		response.OK(c, resp)
	default:
		response.OK(c, resp)
	}
}

// =============================================================
// 只读管理
// =============================================================

// ListSatellites GET /platform/satellites
func (h *Handler) ListSatellites(c *gin.Context) {
	var q SatelliteListReq
	_ = c.ShouldBindQuery(&q)
	resp, err := h.svc.ListSatellites(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// GetSatelliteTree GET /platform/satellites/:id/tree
func (h *Handler) GetSatelliteTree(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), "卫星 ID 不合法")
		return
	}
	resp, err := h.svc.GetSatelliteTree(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// ListPackages GET /platform/packages
func (h *Handler) ListPackages(c *gin.Context) {
	var q PackageListReq
	_ = c.ShouldBindQuery(&q)
	resp, err := h.svc.ListPackages(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// ListParams GET /platform/params
func (h *Handler) ListParams(c *gin.Context) {
	var q ParamListReq
	_ = c.ShouldBindQuery(&q)
	resp, err := h.svc.ListParams(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// ListInstructionGroups GET /platform/instruction-groups
func (h *Handler) ListInstructionGroups(c *gin.Context) {
	var q InstructionGroupListReq
	_ = c.ShouldBindQuery(&q)
	resp, err := h.svc.ListInstructionGroups(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// ListInstructions GET /platform/instructions
func (h *Handler) ListInstructions(c *gin.Context) {
	var q InstructionListReq
	_ = c.ShouldBindQuery(&q)
	resp, err := h.svc.ListInstructions(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// SyncInstructions POST /platform/satellite/instructions/sync
func (h *Handler) SyncInstructions(c *gin.Context) {
	var req SyncInstructionsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	requestID := c.GetHeader("X-Request-Id")
	resp, err := h.svc.SyncInstructions(c.Request.Context(), req, requestID)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// =============================================================
// 同步日志
// =============================================================

// ListSyncLogs GET /platform/sync-logs
func (h *Handler) ListSyncLogs(c *gin.Context) {
	var q SyncLogListReq
	_ = c.ShouldBindQuery(&q)
	resp, err := h.svc.ListSyncLogs(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// GetSyncLogDetail GET /platform/sync-logs/:id
func (h *Handler) GetSyncLogDetail(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), "日志 ID 不合法")
		return
	}
	resp, err := h.svc.GetSyncLogDetail(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// =============================================================
// AI 参数分类
// =============================================================

// ClassifySatelliteParams POST /platform/satellites/:id/classify-params
//
// 流程：拉卫星下全部参数 → 调 AI 服务分类 → 返回结果列表。
// 不写数据库，只返回建议；用户在前端确认后调用 ApplyParamClassification。
func (h *Handler) ClassifySatelliteParams(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), "卫星 ID 不合法")
		return
	}
	resp, err := h.svc.ClassifySatelliteParams(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// ApplyParamClassification POST /platform/params/apply-classification
//
// 批量更新 b_param.para_type。错误隔离：单条失败不影响其它条目。
func (h *Handler) ApplyParamClassification(c *gin.Context) {
	var req ApplyClassificationReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, CodeInvalidRequest, "请求体解析失败: "+err.Error())
		return
	}
	resp, err := h.svc.ApplyParamClassification(c.Request.Context(), req.Items)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// =============================================================
// 错误处理
// =============================================================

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
		case CodeIdempotencyConflict:
			httpStatus = http.StatusConflict
		case CodeDependencyUnavailable:
			httpStatus = http.StatusServiceUnavailable
		case CodeSubtableCreateFailed:
			httpStatus = http.StatusBadGateway
		case CodeTDengineWriteFailed:
			httpStatus = http.StatusBadGateway
		case apperrors.CodeConflict:
			httpStatus = http.StatusConflict
		case apperrors.CodeInvalidArgument, CodeInvalidRequest, CodeEmptyDataList, CodeBatchSizeExceeded,
			CodePayloadTooLarge, CodeInvalidTimestamp, CodeDuplicateTimestamp, CodeInvalidBase64,
			CodeFrameDataTooLong, CodePackageDataTooLong, CodeInvalidType, CodeInvalidParamValue,
			CodeInvalidProcId:
			httpStatus = http.StatusBadRequest
		case apperrors.CodeInternal:
			httpStatus = http.StatusInternalServerError
		}
		response.Fail(c, httpStatus, int(ae.Code), ae.Message)
		return
	}
	response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
}
