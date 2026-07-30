// Package telemetry 负责从 TDengine 拉取卫星遥测样本并交给规则执行器。
package telemetry

import (
	"context"
	"fmt"
	"strings"
	"time"

	"sat-telemetry-eval/backend/internal/modules/ruleengine/algorithm"
	"sat-telemetry-eval/backend/internal/platform/tdengine"
)

// Repo 通过 TDengine 客户端访问时序库。
type Repo struct {
	td *tdengine.Client
}

// NewRepo 构造 Repo。
func NewRepo(td *tdengine.Client) *Repo { return &Repo{td: td} }

// SampleQuery 描述一次时序查询条件。
type SampleQuery struct {
	// Table 子表名（如卫星子表），允许为空。
	Table string
	// Param 字段名。
	Param string
	// Start/End 时间范围。
	Start time.Time
	End   time.Time
	// Limit 最大返回点数。
	Limit int
}

// Fetch 返回时序样本，按时间升序。
func (r *Repo) Fetch(ctx context.Context, q SampleQuery) ([]algorithm.Input, error) {
	if q.Param == "" {
		return nil, fmt.Errorf("param is required")
	}
	if q.Limit <= 0 {
		q.Limit = 1000
	}

	table := strings.TrimSpace(q.Table)
	if table == "" {
		table = "telemetry"
	}
	param := safeIdent(q.Param)
	if param == "" {
		return nil, fmt.Errorf("invalid param name")
	}
	tbl := safeIdent(table)
	if tbl == "" {
		return nil, fmt.Errorf("invalid table name")
	}

	// TDengine REST 接口当前不支持参数化绑定，这里在安全白名单基础上做转义后直接拼接。
	// 后续如切换到 WebSocket / Native 驱动再改为 prepared statement。
	sqlText := fmt.Sprintf(
		"SELECT ts, %s FROM %s WHERE ts >= '%s' AND ts <= '%s' ORDER BY ts ASC LIMIT %d;",
		param, tbl,
		q.Start.UTC().Format(time.RFC3339Nano), q.End.UTC().Format(time.RFC3339Nano), q.Limit,
	)

	result, err := r.td.Execute(ctx, sqlText)
	if err != nil {
		return nil, err
	}

	out := make([]algorithm.Input, 0, len(result.Data))
	for i, row := range result.Data {
		if len(row) < 2 {
			continue
		}
		ts, ok := toInt64(row[0])
		if !ok {
			continue
		}
		val, ok := toFloat64(row[1])
		if !ok {
			continue
		}
		out = append(out, algorithm.Input{Param: q.Param, Value: val, Time: ts, Extra: map[string]any{"row": i}})
	}
	return out, nil
}

// safeIdent 防止表/列名被注入（仅允许字母数字下划线）。
func safeIdent(s string) string {
	if s == "" {
		return ""
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return ""
	}
	return s
}

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case int64:
		return x, true
	case int:
		return int64(x), true
	case string:
		// TDengine ts 为 RFC3339 字符串时尝试解析
		t, err := time.Parse(time.RFC3339Nano, x)
		if err != nil {
			return 0, false
		}
		return t.UnixNano() / int64(time.Millisecond), true
	}
	return 0, false
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	}
	return 0, false
}
