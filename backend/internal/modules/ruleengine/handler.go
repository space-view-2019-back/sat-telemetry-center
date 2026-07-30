// Package ruleengine 提供规则引擎核心 HTTP 接口。
package ruleengine

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"sat-telemetry-eval/backend/internal/modules/ruleengine/executor"
	"sat-telemetry-eval/backend/internal/modules/ruleengine/snapshot"
	"sat-telemetry-eval/backend/internal/modules/ruleengine/telemetry"
	"sat-telemetry-eval/backend/internal/shared/errors"
	"sat-telemetry-eval/backend/internal/shared/response"
)

// Handler 规则引擎 HTTP 处理层。
type Handler struct {
	Repo   *telemetry.Repo
	Exec   *executor.Executor
	Snap   *snapshot.Snapshot
}

// NewHandler 构造 Handler。
func NewHandler(repo *telemetry.Repo, exec *executor.Executor, snap *snapshot.Snapshot) *Handler {
	return &Handler{Repo: repo, Exec: exec, Snap: snap}
}

// Register 挂载到给定分组。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET("/ruleengine/telemetry/preview", h.Preview)
}

// Preview 请求参数。
type previewQuery struct {
	RuleID string `form:"rule_id"`
	Table  string `form:"table"`
	Param  string `form:"param"`
	Start  string `form:"start"`
	End    string `form:"end"`
	Limit  int    `form:"limit"`
}

// PreviewResponse 响应。
type previewResponse struct {
	RuleID  string              `json:"rule_id"`
	Param   string              `json:"param"`
	Samples int                 `json:"samples"`
	Results []executor.Result   `json:"results"`
}

// Preview 演示：基于规则 ID 拉取 TD 时序样本并执行。
func (h *Handler) Preview(c *gin.Context) {
	var q previewQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Fail(c, http.StatusBadRequest, int(errors.CodeInvalidArgument), err.Error())
		return
	}
	if q.RuleID == "" {
		response.Fail(c, http.StatusBadRequest, int(errors.CodeInvalidArgument), "rule_id is required")
		return
	}
	rule, ok := h.Snap.Get(q.RuleID)
	if !ok {
		response.Fail(c, http.StatusNotFound, int(errors.CodeNotFound), "rule not found in snapshot")
		return
	}

	start, end, err := parseTimeRange(q.Start, q.End)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, int(errors.CodeInvalidArgument), err.Error())
		return
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	inputs, err := h.Repo.Fetch(ctx, telemetry.SampleQuery{
		Table: q.Table, Param: q.Param, Start: start, End: end, Limit: limit,
	})
	if err != nil {
		response.Fail(c, http.StatusBadGateway, int(errors.CodeInternal), err.Error())
		return
	}

	results := make([]executor.Result, 0, len(inputs))
	for _, in := range inputs {
		r, err := h.Exec.Run(ctx, rule, in)
		if err != nil {
			continue
		}
		results = append(results, r)
	}

	response.OK(c, previewResponse{
		RuleID: q.RuleID, Param: q.Param,
		Samples: len(inputs), Results: results,
	})
}

func parseTimeRange(startStr, endStr string) (time.Time, time.Time, error) {
	end := time.Now().UTC()
	start := end.Add(-1 * time.Hour)
	if endStr != "" {
		v, err := parseTime(endStr)
		if err != nil {
			return start, end, err
		}
		end = v
	}
	if startStr != "" {
		v, err := parseTime(startStr)
		if err != nil {
			return start, end, err
		}
		start = v
	}
	if !start.Before(end) {
		return start, end, errBadRange
	}
	return start, end, nil
}

var errBadRange = errStr("start must be earlier than end")

type errStr string

func (e errStr) Error() string { return string(e) }

func parseTime(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02 15:04:05", s); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		// 视作毫秒
		return time.Unix(0, v*int64(time.Millisecond)).UTC(), nil
	}
	return time.Time{}, errStr("invalid time format: " + s)
}
