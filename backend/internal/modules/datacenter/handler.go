package datacenter

import (
	"net/http"
	"time"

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

// Register 挂载到 /api/v1/platform/datacenter 路由组（已过 JWT 鉴权）。
//
// 路由列表：
//   - GET  /platform/datacenter/frame-data        卫星帧数据按时间范围查询
//   - GET  /platform/datacenter/package-data      遥测包数据按时间范围查询
//   - GET  /platform/datacenter/param-data        遥测参数数据按时间范围查询
//   - POST /platform/datacenter/instruction-send  遥测指令发送日志录入（落 PG）
//   - GET  /platform/datacenter/instruction-send  已落库指令发送日志分页查询
func (h *Handler) Register(g *gin.RouterGroup) {
	group := g.Group("/platform/datacenter")
	{
		group.GET("/frame-data", h.ListFrameData)
		group.GET("/package-data", h.ListPackageData)
		group.GET("/param-data", h.ListParamData)
		group.POST("/instruction-send", h.SendInstructionLog)
		group.GET("/instruction-send", h.ListInstructionSendLogs)
	}
}

// =============================================================
// 帧数据
// =============================================================

// ListFrameData GET /platform/datacenter/frame-data
func (h *Handler) ListFrameData(c *gin.Context) {
	var q FrameDataListReq
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), "请求参数解析失败: "+err.Error())
		return
	}
	resp, err := h.svc.ListFrameData(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// =============================================================
// 遥测包数据
// =============================================================

// ListPackageData GET /platform/datacenter/package-data
func (h *Handler) ListPackageData(c *gin.Context) {
	var q PackageDataListReq
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), "请求参数解析失败: "+err.Error())
		return
	}
	resp, err := h.svc.ListPackageData(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// =============================================================
// 遥测参数数据
// =============================================================

// ListParamData GET /platform/datacenter/param-data
func (h *Handler) ListParamData(c *gin.Context) {
	var q ParamDataListReq
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), "请求参数解析失败: "+err.Error())
		return
	}
	resp, err := h.svc.ListParamData(c.Request.Context(), q)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, resp)
}

// =============================================================
// 遥测指令发送日志录入（落 PostgreSQL）
// =============================================================

// SendInstructionLog POST /platform/datacenter/instruction-send
//
// 接收单条指令发送记录（对齐文档 §3.1 JSON），按 §5 流程解析后写入
// ins_sengd_logs。响应体严格对应文档 §9 / §10。
func (h *Handler) SendInstructionLog(c *gin.Context) {
	var req InstructionSendReq
	if err := c.ShouldBindJSON(&req); err != nil {
		// 文档 §10.1：必填字段缺失时返回 400「请求参数错误」。
		response.Fail(c, http.StatusBadRequest, 400, "请求参数错误")
		return
	}
	resp, err := h.svc.SendInstructionLog(c.Request.Context(), req)
	if err != nil {
		writeInstructionSendError(c, err)
		return
	}
	// 文档 §9 成功响应：HTTP 200，data 为 {refWaterId}。
	response.OK(c, resp)
}

// writeInstructionSendError 把 service 错误映射为文档 §10 规定的
// (HTTP status, code, message) 三元组，保持 message 字面与文档一致。
func writeInstructionSendError(c *gin.Context, err error) {
	if ae, ok := err.(*apperrors.AppError); ok && ae != nil {
		switch ae.Code {
		case apperrors.CodeInvalidArgument:
			// §10.2：sendTime 格式错误。
			if ae.Message == "sendTime格式错误，正确格式为yyyy-MM-dd HH:mm:ss" {
				response.Fail(c, http.StatusBadRequest, 400, ae.Message)
				return
			}
			response.Fail(c, http.StatusBadRequest, 400, ae.Message)
			return
		case apperrors.CodeNotFound:
			// §10.3 / §10.4：卫星或指令不存在。
			response.Fail(c, http.StatusNotFound, 404, ae.Message)
			return
		case apperrors.CodeInternal:
			// §10.5：数据保存失败。
			response.Fail(c, http.StatusInternalServerError, 500, ae.Message)
			return
		}
	}
	// 其他未分类错误：兜底 500「指令发送记录保存失败」。
	response.Fail(c, http.StatusInternalServerError, 500, "指令发送记录保存失败")
}

// InstructionSendLogListReq GET /platform/datacenter/instruction-send 查询参数。
type InstructionSendLogListReq struct {
	SatelliteCode string `form:"satelliteCode"`
	Start         string `form:"start"` // 起止时间范围（必填其一，遵循无边界查询限制）
	End           string `form:"end"`
	Page          int    `form:"page,default=1"`
	PageSize      int    `form:"pageSize,default=10"`
}

// ListInstructionSendLogs GET /platform/datacenter/instruction-send
//
// 分页查询已落库的指令发送日志；至少携带 satelliteCode 或时间范围。
func (h *Handler) ListInstructionSendLogs(c *gin.Context) {
	var q InstructionSendLogListReq
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), "请求参数解析失败: "+err.Error())
		return
	}
	if q.SatelliteCode == "" && (q.Start == "" || q.End == "") {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument),
			"请至少提供 satelliteCode 或起止时间范围(start/end)")
		return
	}
	var start, end time.Time
	if q.Start != "" && q.End != "" {
		var err error
		start, err = time.Parse(time.RFC3339, q.Start)
		if err != nil {
			response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), "start 时间格式应为 RFC3339")
			return
		}
		end, err = time.Parse(time.RFC3339, q.End)
		if err != nil {
			response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), "end 时间格式应为 RFC3339")
			return
		}
	}
	page, pageSize := q.Page, q.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}
	rows, total, err := h.svc.ListInstructionSendLogs(c.Request.Context(), q.SatelliteCode, start, end, page, pageSize)
	if err != nil {
		writeError(c, err)
		return
	}
	resp := map[string]any{
		"list":     rows,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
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
		case apperrors.CodeConflict:
			httpStatus = http.StatusConflict
		case CodeTDengineQueryFailed:
			httpStatus = http.StatusBadGateway
		case apperrors.CodeInternal:
			httpStatus = http.StatusInternalServerError
		}
		response.Fail(c, httpStatus, int(ae.Code), ae.Message)
		return
	}
	response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
}
