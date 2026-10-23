package tdengine

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ????????taosd ?? / Grafana SQL??
//
//	? ht2_data???? s_paradata???? stm_stime???? stm_value
//	??? s_paradata_{sat}_{paraCode}_{n}?3 ? TAG

const (
	defaultStable  = "s_paradata"
	defaultTimeCol = "stm_stime"
	defaultValCol  = "stm_value"
	maxSeriesRows  = 200000
)

// MaxSeriesRows ??????????????????? min/max?
const MaxSeriesRows = maxSeriesRows

// Stats ??????????? min/max ????????
type Stats struct {
	Count int64
	Min   float64
	Max   float64
	Last  float64
}

// SeriesPoint ???????? + ????
type SeriesPoint struct {
	Time  time.Time
	Value float64
}

type schema struct {
	stable   string
	timeCol  string
	valueCol string
	paramTag string
	satTag   string
}

// History ????????? schema ???
type History struct {
	client *Client
	mu     sync.Mutex
	sch    *schema
}

// NewHistory ??????
func NewHistory(client *Client) *History {
	if client == nil {
		return nil
	}
	return &History{client: client}
}

// QueryStats ???????????????
func (h *History) QueryStats(ctx context.Context, paraCode, satID string, start, end time.Time) (Stats, error) {
	var zero Stats
	if h == nil || h.client == nil {
		return zero, fmt.Errorf("TDengine ???")
	}
	sch, err := h.ensureSchema(ctx)
	if err != nil {
		return zero, err
	}
	where, err := h.whereClause(sch, paraCode, satID, start, end)
	if err != nil {
		return zero, err
	}
	db := h.client.DB()
	sqlText := fmt.Sprintf("SELECT COUNT(%s), MIN(%s), MAX(%s), LAST(%s) FROM %s.%s WHERE %s",
		sch.valueCol, sch.valueCol, sch.valueCol, sch.valueCol, db, sch.stable, where)
	resp, err := h.client.Execute(ctx, sqlText)
	if err != nil {
		return zero, err
	}
	if len(resp.Data) == 0 || len(resp.Data[0]) < 4 {
		return zero, nil
	}
	row := resp.Data[0]
	return Stats{
		Count: histToInt64(row[0]),
		Min:   histToFloat(row[1]),
		Max:   histToFloat(row[2]),
		Last:  histToFloat(row[3]),
	}, nil
}

// QuerySeries ??????????????????????? maxSeriesRows?
func (h *History) QuerySeries(ctx context.Context, paraCode, satID string, start, end time.Time) ([]float64, error) {
	pts, err := h.QuerySeriesPoints(ctx, paraCode, satID, start, end)
	if err != nil {
		return nil, err
	}
	out := make([]float64, len(pts))
	for i, p := range pts {
		out[i] = p.Value
	}
	return out, nil
}

// QuerySeriesPoints ???????????????+??????????
func (h *History) QuerySeriesPoints(ctx context.Context, paraCode, satID string, start, end time.Time) ([]SeriesPoint, error) {
	if h == nil || h.client == nil {
		return nil, fmt.Errorf("TDengine ???")
	}
	sch, err := h.ensureSchema(ctx)
	if err != nil {
		return nil, err
	}
	where, err := h.whereClause(sch, paraCode, satID, start, end)
	if err != nil {
		return nil, err
	}
	db := h.client.DB()
	sqlText := fmt.Sprintf("SELECT %s, %s FROM %s.%s WHERE %s ORDER BY %s ASC LIMIT %d",
		sch.timeCol, sch.valueCol, db, sch.stable, where, sch.timeCol, maxSeriesRows)
	resp, err := h.client.Execute(ctx, sqlText)
	if err != nil {
		return nil, err
	}
	out := make([]SeriesPoint, 0, len(resp.Data))
	for _, row := range resp.Data {
		if len(row) < 2 {
			continue
		}
		ts, ok := histToTime(row[0])
		if !ok {
			continue
		}
		out = append(out, SeriesPoint{Time: ts, Value: histToFloat(row[1])})
	}
	return out, nil
}

func (h *History) ensureSchema(ctx context.Context) (*schema, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sch != nil {
		return h.sch, nil
	}
	sch := &schema{
		stable:   defaultStable,
		timeCol:  defaultTimeCol,
		valueCol: defaultValCol,
	}
	sqlText := fmt.Sprintf("DESCRIBE %s.%s", h.client.DB(), defaultStable)
	resp, err := h.client.Execute(ctx, sqlText)
	if err != nil {
		return nil, fmt.Errorf("DESCRIBE %s ??: %w", defaultStable, err)
	}
	names := histColumnNames(resp.ColumnMeta)
	fieldIdx, typeIdx, noteIdx := histIndexOf(names, "field"), histIndexOf(names, "type"), histIndexOf(names, "note")
	if fieldIdx < 0 {
		fieldIdx = 0
	}
	if typeIdx < 0 {
		typeIdx = 1
	}
	if noteIdx < 0 {
		noteIdx = 3
	}
	valueLocked := false
	for _, row := range resp.Data {
		if fieldIdx >= len(row) {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(fmt.Sprint(row[fieldIdx])))
		colType := ""
		if typeIdx < len(row) {
			colType = strings.ToLower(fmt.Sprint(row[typeIdx]))
		}
		note := ""
		if noteIdx < len(row) {
			note = strings.ToUpper(fmt.Sprint(row[noteIdx]))
		}
		isTag := strings.Contains(note, "TAG")
		if !isTag {
			if strings.Contains(colType, "timestamp") {
				sch.timeCol = name
			}
			isNum := strings.Contains(colType, "double") || strings.Contains(colType, "float")
			switch {
			case name == defaultValCol || name == "stm_value":
				sch.valueCol = name
				valueLocked = true
			case !valueLocked && isNum && strings.Contains(name, "value") &&
				!strings.Contains(name, "desc") && !strings.Contains(name, "judge"):
				sch.valueCol = name
			case !valueLocked && isNum && name != sch.timeCol && sch.valueCol == defaultValCol:
				sch.valueCol = name
			}
			continue
		}
		if sch.paramTag == "" && (strings.Contains(name, "para") || strings.Contains(name, "param") || strings.Contains(name, "code")) &&
			!strings.Contains(name, "sat") && !strings.Contains(name, "star") {
			sch.paramTag = name
		}
		if sch.satTag == "" && (strings.Contains(name, "sat") || strings.Contains(name, "star") || strings.Contains(name, "devid") || strings.Contains(name, "sid")) {
			sch.satTag = name
		}
	}
	h.sch = sch
	return sch, nil
}

func (h *History) whereClause(sch *schema, paraCode, satID string, start, end time.Time) (string, error) {
	code := strings.TrimSpace(paraCode)
	if !histIsSafeIdent(code) {
		return "", fmt.Errorf("??????: %q", paraCode)
	}
	parts := []string{
		fmt.Sprintf("%s >= '%s' AND %s < '%s'",
			sch.timeCol, histFormatTDTime(start), sch.timeCol, histFormatTDTime(end)),
	}
	if sch.paramTag != "" {
		esc := histEscapeSQLString(code)
		parts = append(parts, fmt.Sprintf("(%s='%s' OR %s='%s')",
			sch.paramTag, esc, sch.paramTag, histEscapeSQLString(strings.ToLower(code))))
	} else {
		pat := histEscapeSQLString("%\\_" + strings.ToLower(code) + "\\_%")
		parts = append(parts, fmt.Sprintf("tbname LIKE '%s' ESCAPE '\\'", pat))
	}
	sat := strings.TrimSpace(satID)
	if sat != "" && sch.satTag != "" && histIsSafeIdent(sat) {
		parts = append(parts, fmt.Sprintf("%s='%s'", sch.satTag, histEscapeSQLString(sat)))
	}
	return strings.Join(parts, " AND "), nil
}

func histFormatTDTime(t time.Time) string {
	return t.In(time.Local).Format("2006-01-02 15:04:05.000")
}

func histIsSafeIdent(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return false
	}
	return true
}

func histColumnNames(meta []Column) []string {
	names := make([]string, 0, len(meta))
	for _, col := range meta {
		names = append(names, col.Name)
	}
	return names
}

func histIndexOf(ss []string, name string) int {
	want := strings.ToLower(name)
	for i, s := range ss {
		if strings.ToLower(s) == want {
			return i
		}
	}
	return -1
}

func histEscapeSQLString(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func histToFloat(v interface{}) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case nil:
		return 0
	default:
		f, _ := strconv.ParseFloat(fmt.Sprint(v), 64)
		return f
	}
}

func histToTime(v interface{}) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		return x, true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return time.Time{}, false
		}
		layouts := []string{
			"2006-01-02 15:04:05.000",
			"2006-01-02 15:04:05.000000",
			"2006-01-02 15:04:05",
			time.RFC3339Nano,
			time.RFC3339,
		}
		for _, layout := range layouts {
			if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
				return t, true
			}
		}
		return time.Time{}, false
	case float64:
		return histEpochToTime(int64(x)), true
	case int64:
		return histEpochToTime(x), true
	case int:
		return histEpochToTime(int64(x)), true
	default:
		return time.Time{}, false
	}
}

func histEpochToTime(n int64) time.Time {
	switch {
	case n >= 1e18:
		return time.Unix(0, n).Local()
	case n >= 1e15:
		return time.Unix(0, n*1000).Local()
	case n >= 1e12:
		return time.UnixMilli(n).Local()
	default:
		return time.Unix(n, 0).Local()
	}
}

func histToInt64(v interface{}) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	case nil:
		return 0
	default:
		n, _ := strconv.ParseInt(fmt.Sprint(v), 10, 64)
		return n
	}
}
