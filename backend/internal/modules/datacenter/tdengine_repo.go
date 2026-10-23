package datacenter

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"sat-telemetry-eval/backend/internal/modules/interpretation"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
	"sat-telemetry-eval/backend/internal/platform/tdengine"
)

// TDengineRepo 时序数据查询仓库。
//
// 直接依赖 platform/tdengine.Client：Execute 返回 (*Result, error)，
// QueryRows 返回 ([]map[string]any, error)，两者均能直接用于查询场景。
type TDengineRepo struct {
	td *tdengine.Client
	db string
}

// NewTDengineRepo 构造 TDengineRepo。
func NewTDengineRepo(c *tdengine.Client, db string) *TDengineRepo {
	return &TDengineRepo{td: c, db: db}
}

// =============================================================
// 帧数据查询
// =============================================================

// ListFrameData 帧数据分页查询。
func (r *TDengineRepo) ListFrameData(
	ctx context.Context,
	satelliteID int64,
	start, end time.Time,
	page, pageSize int,
) ([]FrameDataItem, int64, error) {
	if satelliteID <= 0 {
		return nil, 0, apperrors.New(apperrors.CodeInvalidArgument, "satelliteId 不合法")
	}
	subtable := interpretation.FrameTableName(satelliteID)
	tableFull := fmt.Sprintf("%s.%s", r.db, subtable)

	total, err := r.countRows(ctx, tableFull, start, end)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []FrameDataItem{}, 0, nil
	}
	offset := (page - 1) * pageSize
	rows, err := r.queryDataRows(ctx, tableFull, "insert_time, data, seq, satellite_time",
		start, end, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	out := make([]FrameDataItem, 0, len(rows))
	for _, row := range rows {
		it := FrameDataItem{TargetTable: tableFull}
		if v, ok := toTime(row["insert_time"]); ok {
			it.InsertTime = beijingTime{Time: v}
		}
		if v, ok := toTime(row["satellite_time"]); ok {
			it.SatelliteTime = &beijingNullableTime{Valid: true, Time: v}
		}
		if v, ok := toInt(row["seq"]); ok {
			it.Seq = v
		}
		it.Data = decodeBinaryField(row["data"])
		out = append(out, it)
	}
	return out, total, nil
}

// =============================================================
// 遥测包数据查询
// =============================================================

// ListPackageData 遥测包数据分页查询。
//
// type 不为空时只查对应子表；为空时合并查询 type=0/1 两张子表。
func (r *TDengineRepo) ListPackageData(
	ctx context.Context,
	packageID int64,
	typ *int,
	start, end time.Time,
	page, pageSize int,
) ([]PackageDataItem, int64, error) {
	if packageID <= 0 {
		return nil, 0, apperrors.New(apperrors.CodeInvalidArgument, "packageId 不合法")
	}
	if typ == nil {
		return r.listPackageDataUnion(ctx, packageID, start, end, page, pageSize)
	}
	if !interpretation.ValidType(*typ) {
		return nil, 0, apperrors.New(apperrors.CodeInvalidArgument, "type 必须是 0 或 1")
	}
	return r.listPackageDataOne(ctx, packageID, *typ, start, end, page, pageSize)
}

func (r *TDengineRepo) listPackageDataOne(
	ctx context.Context,
	packageID int64, typ int,
	start, end time.Time,
	page, pageSize int,
) ([]PackageDataItem, int64, error) {
	subtable := interpretation.PackageTableName(packageID, typ)
	tableFull := fmt.Sprintf("%s.%s", r.db, subtable)

	total, err := r.countRows(ctx, tableFull, start, end)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []PackageDataItem{}, 0, nil
	}
	offset := (page - 1) * pageSize
	rows, err := r.queryDataRows(ctx, tableFull, "insert_time, data, satellite_time",
		start, end, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	out := make([]PackageDataItem, 0, len(rows))
	for _, row := range rows {
		it := PackageDataItem{Type: typ, TargetTable: tableFull}
		if v, ok := toTime(row["insert_time"]); ok {
			it.InsertTime = beijingTime{Time: v}
		}
		if v, ok := toTime(row["satellite_time"]); ok {
			it.SatelliteTime = &beijingNullableTime{Valid: true, Time: v}
		}
		it.Data = decodeBinaryField(row["data"])
		out = append(out, it)
	}
	return out, total, nil
}

// listPackageDataUnion type 不传时合并查询 type=0/1 两张子表。
//
// 与 listParamDataUnion 思路一致：在 SQL 层用 UNION ALL 子查询合并，
// 再 ORDER BY insert_time DESC + LIMIT/OFFSET 做精确分页。
// 计数走两表 COUNT 之和（与原逻辑一致）。
func (r *TDengineRepo) listPackageDataUnion(
	ctx context.Context,
	packageID int64,
	start, end time.Time,
	page, pageSize int,
) ([]PackageDataItem, int64, error) {
	sub0 := interpretation.PackageTableName(packageID, 0)
	sub1 := interpretation.PackageTableName(packageID, 1)
	table0Full := fmt.Sprintf("%s.%s", r.db, sub0)
	table1Full := fmt.Sprintf("%s.%s", r.db, sub1)

	// 计数 = 两子表各自行数相加（保持原"分别 COUNT 后求和"的语义）。
	total0, err0 := r.countRows(ctx, table0Full, start, end)
	if err0 != nil {
		return nil, 0, err0
	}
	total1, err1 := r.countRows(ctx, table1Full, start, end)
	if err1 != nil {
		return nil, 0, err1
	}
	total := total0 + total1
	if total == 0 {
		return []PackageDataItem{}, 0, nil
	}

	startStr := start.In(interpretation.BeijingLoc).Format("2006-01-02 15:04:05.000+08:00")
	endStr := end.In(interpretation.BeijingLoc).Format("2006-01-02 15:04:05.000+08:00")
	offset := (page - 1) * pageSize

	// UNION ALL 子查询：每个子查询额外选常量 typ 作为 type 列，
	// 外层 ORDER BY + LIMIT/OFFSET 完成跨子表合并分页。
	sqlText := fmt.Sprintf(
		"SELECT * FROM ("+
			"SELECT insert_time, data, satellite_time, 0 AS type FROM %s "+
			"WHERE insert_time >= '%s' AND insert_time <= '%s' "+
			"UNION ALL "+
			"SELECT insert_time, data, satellite_time, 1 AS type FROM %s "+
			"WHERE insert_time >= '%s' AND insert_time <= '%s' "+
			") AS sub_qry "+
			"ORDER BY insert_time DESC LIMIT %d OFFSET %d;",
		table0Full, startStr, endStr,
		table1Full, startStr, endStr,
		pageSize, offset,
	)
	rows, err := r.td.QueryRows(ctx, "", sqlText)
	if err != nil {
		return nil, 0, apperrors.Wrap(CodeTDengineQueryFailed, "时序数据查询失败", err)
	}

	out := make([]PackageDataItem, 0, len(rows))
	for _, row := range rows {
		it := PackageDataItem{}
		// type 列由我们注入，TDengine 返回可能是 int64 或 string
		if v, ok := toInt(row["type"]); ok {
			it.Type = v
		}
		// TargetTable 用合并标记，便于前端知晓这是跨子表合并结果
		it.TargetTable = fmt.Sprintf("%s UNION %s", table0Full, table1Full)
		if v, ok := toTime(row["insert_time"]); ok {
			it.InsertTime = beijingTime{Time: v}
		}
		if v, ok := toTime(row["satellite_time"]); ok {
			it.SatelliteTime = &beijingNullableTime{Valid: true, Time: v}
		}
		it.Data = decodeBinaryField(row["data"])
		out = append(out, it)
	}
	return out, total, nil
}

// =============================================================
// 遥测参数数据查询
// =============================================================

// ListParamData 遥测参数数据分页查询。
func (r *TDengineRepo) ListParamData(
	ctx context.Context,
	paramID int64,
	typ *int,
	start, end time.Time,
	page, pageSize int,
) ([]ParamDataItem, int64, error) {
	if paramID <= 0 {
		return nil, 0, apperrors.New(apperrors.CodeInvalidArgument, "paramId 不合法")
	}
	if typ == nil {
		return r.listParamDataUnion(ctx, paramID, start, end, page, pageSize)
	}
	if !interpretation.ValidType(*typ) {
		return nil, 0, apperrors.New(apperrors.CodeInvalidArgument, "type 必须是 0 或 1")
	}
	return r.listParamDataOne(ctx, paramID, *typ, start, end, page, pageSize)
}

func (r *TDengineRepo) listParamDataOne(
	ctx context.Context,
	paramID int64, typ int,
	start, end time.Time,
	page, pageSize int,
) ([]ParamDataItem, int64, error) {
	subtable := interpretation.ParamTableName(paramID, typ)
	tableFull := fmt.Sprintf("%s.%s", r.db, subtable)

	total, err := r.countRows(ctx, tableFull, start, end)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []ParamDataItem{}, 0, nil
	}
	offset := (page - 1) * pageSize
	rows, err := r.queryDataRows(ctx, tableFull, "insert_time, data, satellite_time",
		start, end, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	out := make([]ParamDataItem, 0, len(rows))
	for _, row := range rows {
		it := ParamDataItem{Type: typ, TargetTable: tableFull}
		if v, ok := toTime(row["insert_time"]); ok {
			it.InsertTime = beijingTime{Time: v}
		}
		if v, ok := toTime(row["satellite_time"]); ok {
			it.SatelliteTime = &beijingNullableTime{Valid: true, Time: v}
		}
		if v, ok := toFloat64(row["data"]); ok {
			it.Data = v
		}
		out = append(out, it)
	}
	return out, total, nil
}

func (r *TDengineRepo) listParamDataUnion(
	ctx context.Context,
	paramID int64,
	start, end time.Time,
	page, pageSize int,
) ([]ParamDataItem, int64, error) {
	sub0 := interpretation.ParamTableName(paramID, 0)
	sub1 := interpretation.ParamTableName(paramID, 1)
	table0Full := fmt.Sprintf("%s.%s", r.db, sub0)
	table1Full := fmt.Sprintf("%s.%s", r.db, sub1)

	total0, err0 := r.countRows(ctx, table0Full, start, end)
	if err0 != nil {
		return nil, 0, err0
	}
	total1, err1 := r.countRows(ctx, table1Full, start, end)
	if err1 != nil {
		return nil, 0, err1
	}
	total := total0 + total1
	if total == 0 {
		return []ParamDataItem{}, 0, nil
	}

	startStr := start.In(interpretation.BeijingLoc).Format("2006-01-02 15:04:05.000+08:00")
	endStr := end.In(interpretation.BeijingLoc).Format("2006-01-02 15:04:05.000+08:00")
	offset := (page - 1) * pageSize

	sqlText := fmt.Sprintf(
		"SELECT * FROM ("+
			"SELECT insert_time, data, satellite_time, 0 AS type FROM %s "+
			"WHERE insert_time >= '%s' AND insert_time <= '%s' "+
			"UNION ALL "+
			"SELECT insert_time, data, satellite_time, 1 AS type FROM %s "+
			"WHERE insert_time >= '%s' AND insert_time <= '%s' "+
			") AS sub_qry "+
			"ORDER BY insert_time DESC LIMIT %d OFFSET %d;",
		table0Full, startStr, endStr,
		table1Full, startStr, endStr,
		pageSize, offset,
	)
	rows, err := r.td.QueryRows(ctx, "", sqlText)
	if err != nil {
		return nil, 0, apperrors.Wrap(CodeTDengineQueryFailed, "时序数据查询失败", err)
	}

	out := make([]ParamDataItem, 0, len(rows))
	for _, row := range rows {
		it := ParamDataItem{}
		if v, ok := toInt(row["type"]); ok {
			it.Type = v
		}
		it.TargetTable = fmt.Sprintf("%s UNION %s", table0Full, table1Full)
		if v, ok := toTime(row["insert_time"]); ok {
			it.InsertTime = beijingTime{Time: v}
		}
		if v, ok := toTime(row["satellite_time"]); ok {
			it.SatelliteTime = &beijingNullableTime{Valid: true, Time: v}
		}
		if v, ok := toFloat64(row["data"]); ok {
			it.Data = v
		}
		out = append(out, it)
	}
	return out, total, nil
}

// =============================================================
// 通用 SQL 工具
// =============================================================

// countRows 统计目标表在时间范围内的行数。
//
// 与入库 SQL 保持一致的字面格式（带 +08:00 后缀），避免 TDengine 服务端时区配置
// 漂移影响比对结果。
func (r *TDengineRepo) countRows(
	ctx context.Context, tableFull string,
	start, end time.Time,
) (int64, error) {
	sqlText := fmt.Sprintf(
		"SELECT COUNT(1) FROM %s WHERE insert_time >= '%s' AND insert_time <= '%s';",
		tableFull,
		start.In(interpretation.BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"),
		end.In(interpretation.BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"),
	)
	rows, err := r.td.QueryRows(ctx, "", sqlText)
	if err != nil {
		return 0, apperrors.Wrap(CodeTDengineQueryFailed, "时序数据统计失败", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	if v, ok := toInt64(rows[0]["count"]); ok {
		return v, nil
	}
	// 兼容：有些 TDengine 版本返回列名 "COUNT(1)" 而不是 "count"
	for _, v := range rows[0] {
		if n, ok2 := toInt64(v); ok2 {
			return n, nil
		}
	}
	return 0, nil
}

// queryDataRows 拉取目标表指定字段的时间范围分页结果。
//
// 入库 SQL 带 +08:00 后缀写入（见 interpretation/tdengine_repo），TDengine 按
// +08:00 解析为物理毫秒；查询 SQL 也带 +08:00 后缀比对，字面与入库完全一致，
// 物理毫秒不会因服务端时区配置漂移。
func (r *TDengineRepo) queryDataRows(
	ctx context.Context, tableFull, columns string,
	start, end time.Time,
	limit, offset int,
) ([]map[string]any, error) {
	sqlText := fmt.Sprintf(
		"SELECT %s FROM %s WHERE insert_time >= '%s' AND insert_time <= '%s' ORDER BY insert_time DESC LIMIT %d OFFSET %d;",
		columns, tableFull,
		start.In(interpretation.BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"),
		end.In(interpretation.BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"),
		limit, offset,
	)
	rows, err := r.td.QueryRows(ctx, "", sqlText)
	if err != nil {
		return nil, apperrors.Wrap(CodeTDengineQueryFailed, "时序数据查询失败", err)
	}
	return rows, nil
}

// =============================================================
// 诊断（仅 total=0 时调用，避免正常查询路径的额外开销）
// =============================================================

// diagnoseEmptyResult 在 total=0 时为前端返回诊断信息。
//
// 分两步：
//  1. 用 `SHOW TABLES LIKE 'prefix%'` 判断目标子表是否存在；
//  2. 如果存在，再用无时间范围的 COUNT 统计子表总行数 → 判断数据是否在时间窗口外。
//
// 失败时把错误吞掉，不影响主流程（诊断失败也不应让列表查询报错）。
func (r *TDengineRepo) diagnoseEmptyResult(
	ctx context.Context, tableFull string,
	start, end time.Time,
) *DiagnoseInfo {
	info := &DiagnoseInfo{
		TargetTable:  tableFull,
		// 实际查询的起止时间字面（与 SQL WHERE 子句拼出来的字面值一致），
		// 按「北京时间」展示，便于前端直接对照用户选择的查询窗口。
		TimeRangeUTC: fmt.Sprintf("[%s, %s]",
			start.In(interpretation.BeijingLoc).Format(time.RFC3339Nano),
			end.In(interpretation.BeijingLoc).Format(time.RFC3339Nano)),
	}
	// 拆分 db / 子表名
	parts := strings.SplitN(tableFull, ".", 2)
	if len(parts) != 2 {
		info.Hint = "子表名格式异常：" + tableFull
		return info
	}
	db, subtable := parts[0], parts[1]
	prefix := subtable
	// 去掉尾部 _数字 / _数字_数字 等区分部分，得到前缀用于 LIKE
	if idx := strings.LastIndex(subtable, "_"); idx > 0 {
		// 简单启发式：保留到最后一个 _ 之前作为前缀（与 FrameTableName 等命名规则一致）
		// 但 FrameTableName 形如 t_frame_data_{id}，包/参数形如 t_package_data_{id}_{type}
		// 统一取到形如 t_frame_data_ / t_package_data_ / t_param_data_ 前缀做匹配
		_ = prefix
	}
	// 用更稳妥的 SHOW TABLES 模式：直接用表名完整匹配，再通过异常判定
	showSQL := fmt.Sprintf("SHOW TABLES IN %s LIKE '%s';", db, subtable)
	rows, err := r.td.QueryRows(ctx, "", showSQL)
	if err != nil || len(rows) == 0 {
		info.TableExists = false
		info.Hint = fmt.Sprintf("目标子表 %s 不存在。请确认该 ID 已在 PG 基础表中存在，并执行过一次模拟录入（模拟录入会自动补建 TDengine 子表）", tableFull)
		return info
	}
	info.TableExists = true
	// 子表存在，统计全表行数
	countSQL := fmt.Sprintf("SELECT COUNT(1) FROM %s;", tableFull)
	rows2, err2 := r.td.QueryRows(ctx, "", countSQL)
	if err2 == nil && len(rows2) > 0 {
		if v, ok := toInt64(rows2[0]["count"]); ok {
			info.TotalInTable = v
		}
	}
	if info.TotalInTable > 0 {
		info.Hint = fmt.Sprintf("子表 %s 存在且共有 %d 条数据，但当前查询时间范围内无数据。请扩大时间范围或确认插入时间",
			tableFull, info.TotalInTable)
	} else {
		info.Hint = fmt.Sprintf("子表 %s 存在但为空。请执行模拟数据录入写入数据", tableFull)
	}
	return info
}

// =============================================================
// 类型转换工具
// =============================================================

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case int64:
		return x, true
	case int:
		return int64(x), true
	case string:
		if n, err := strconv.ParseInt(x, 10, 64); err == nil {
			return n, true
		}
	}
	return 0, false
}

func toInt(v any) (int, bool) {
	n, ok := toInt64(v)
	return int(n), ok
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
	case string:
		if f, err := strconv.ParseFloat(x, 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

// toTime 把 TDengine 返回的时间字段转成 time.Time。
//
// TDengine 3.x REST 接口对 TIMESTAMP 字段的 JSON 序列化策略：
//  - 默认时区为 UTC，返回 RFC3339Nano / RFC3339 字符串；
//  - 部分版本会返回 "2006-01-02 15:04:05.000" 形式。
//
// 业务约定：TDengine 子表里的 insert_time / satellite_time 字面是「北京时间」。
// 入库 SQL 已按 BeijingLoc 字面写入，物理毫秒对应「按 +08:00 字面解释」的时间；
// TDengine REST 返回时会按客户端时区（通常 UTC）输出，所以这里解析后统一按
// BeijingLoc 字面解释 —— 后续 beijingTime.MarshalJSON 输出与入库字面完全一致。
func toTime(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok || s == "" {
		return time.Time{}, false
	}
	layouts := []string{time.RFC3339Nano, time.RFC3339,
		"2006-01-02 15:04:05.000", "2006-01-02 15:04:05"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func toTimeNullable(v any) (time.Time, bool) {
	return toTime(v)
}

// decodeBinaryField 把 TDengine BINARY 字段统一规范为 16 进制字符串。
//
// 与入库侧「接收 16 进制字符串」的契约保持一致：查询返回同样统一为 hex，
// 便于前端直接展示与回传。兼容两种返回形态：
//  1. REST 接口以 \x.. 十六进制转义字符串返回；
//  2. REST 接口直接以 base64 字符串返回（BINARY 列经 REST 读回时默认 base64 包装）。
//
// 写入侧（interpretation/base64DataLiteral）把原始字节 base64 编码为纯文本存入
// BINARY 列，因此这里在解开 TDengine 的 base64 包装（得到我们写入的 base64 文本）
// 后，还需再解一层 base64 还原为原始字节，最终转 hex。若解开包装后并非合法 base64
// （即列里原本就是原始二进制、由其它客户端写入），则直接当作原始字节转 hex，保持兼容。
func decodeBinaryField(v any) string {
	raw, ok := v.(string)
	if !ok || raw == "" {
		return raw
	}
	var storedText []byte // 列中实际存储的字节（我们写入的是 base64 文本）
	if strings.HasPrefix(raw, "\\x") {
		if decoded, derr := decodeHexEscape(raw[2:]); derr == nil {
			storedText = decoded
		}
	} else if decoded, derr := base64.StdEncoding.DecodeString(raw); derr == nil {
		storedText = decoded
	}
	if storedText == nil {
		return raw
	}
	// storedText 是我们写入的 base64 文本，再解一层得到原始字节并转 hex。
	if rawBytes, derr := base64.StdEncoding.DecodeString(string(storedText)); derr == nil {
		return hex.EncodeToString(rawBytes)
	}
	return hex.EncodeToString(storedText)
}

// decodeHexEscape 把 "\x" 开头的十六进制字符串解码为 []byte。
//
// 这是 TDengine REST 读取 BINARY 列时可能返回的 \x 形态（与写入侧使用的 base64
// 文本存储无关，仅用于兼容 TDengine 的返回形态）。兼容两种写法：
//   - 单个 \x 后跟连续 hex（如 "\x010203"）；
//   - 逐字节 \xHH（如 "\x01\x02\x03"）。
// 统一先剥离所有 "\x" 再整体 hex 解码。
func decodeHexEscape(s string) ([]byte, error) {
	s = strings.ReplaceAll(s, "\\x", "")
	if len(s)%2 != 0 {
		return nil, fmt.Errorf("hex length not even")
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(s); i += 2 {
		hi, ok1 := unhex(s[i])
		lo, ok2 := unhex(s[i+1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("invalid hex at %d", i)
		}
		out[i/2] = hi<<4 | lo
	}
	return out, nil
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
