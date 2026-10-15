package interpretation

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// BeijingLoc 项目约定的「北京时间」时区（UTC+8，固定偏移，无夏令时）。
//
// 业务约定（数据中心时序数据）：
//  - 入库：TDengine 子表里存的 insert_time / satellite_time 字面值就是「北京时间」，
//    例如 2026-08-04 15:30:45.123（不带时区后缀），与业务用户的视角一致；
//  - 查询：起止时间字面值同样按 +08:00 解释，比对的就是「北京时间」窗口；
//  - 序列化输出：返回前端的 InsertTime / SatelliteTime 也按 +08:00 字面序列化。
//
// 这里用 time.FixedZone 而不是 time.LoadLocation("Asia/Shanghai")，避免依赖服务器
// tzdata（生产环境很多精简镜像没有 /usr/share/zoneinfo）；固定 +08:00 偏移已经
// 覆盖中国大陆业务需求。
var BeijingLoc = time.FixedZone("CST", 8*3600)

// TDengineRepo TDengine 客户端封装。
//
// 职责：
//  1. 补建三类子表（幂等 CREATE TABLE IF NOT EXISTS）。
//  2. 按 satelliteId / packageId+type / paramId+type 分组批量写入。
//  3. 16 进制解码 + 长度校验。
//  4. 时间格式校验。
//
// 写入流程遵循设计文档 4.8 / 4.9：合法数据继续写入、非法数据单条失败的部分成功模式。
type TDengineRepo struct {
	client TDengineClient
}

// TDengineClient 抽象 TDengine 客户端（便于测试）。
//
// Execute 接收 (ctx, db, sql)；db 为空时使用默认数据库，db 非空时切换到指定库。
type TDengineClient interface {
	Execute(ctx context.Context, db, sql string) error
}

// NewTDengineRepo 构造 TDengineRepo。
func NewTDengineRepo(c TDengineClient) *TDengineRepo {
	return &TDengineRepo{client: c}
}

// =============================================================
// 子表补建
// =============================================================

// EnsureFrameSubtable 补建卫星帧数据子表。
func (r *TDengineRepo) EnsureFrameSubtable(ctx context.Context, db string, satelliteID int64) error {
	if satelliteID <= 0 {
		return apperrors.New(apperrors.CodeInvalidArgument, "satelliteId 不合法")
	}
	sql := fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS %s.%s%d USING %s TAGS (%d);",
		db, PrefixFrameTable, satelliteID, PrefixFrameTable[:len(PrefixFrameTable)-1],
		satelliteID)
	return r.client.Execute(ctx, "", sql)
}

// EnsurePackageSubtables 补建遥测包两张子表（type=0/1）。
func (r *TDengineRepo) EnsurePackageSubtables(ctx context.Context, db string, packageID int64) error {
	if packageID <= 0 {
		return apperrors.New(apperrors.CodeInvalidArgument, "packageId 不合法")
	}
	base := PrefixPackageTable[:len(PrefixPackageTable)-1] // 去掉末尾 _
	stmts := []string{
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s.%s%d_%d USING %s TAGS (%d, %d);",
			db, PrefixPackageTable, packageID, TypeDelay, base, packageID, TypeDelay),
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s.%s%d_%d USING %s TAGS (%d, %d);",
			db, PrefixPackageTable, packageID, TypeRealtime, base, packageID, TypeRealtime),
	}
	for _, s := range stmts {
		if err := r.client.Execute(ctx, "", s); err != nil {
			return fmt.Errorf("create package subtable: %w", err)
		}
	}
	return nil
}

// EnsureParamSubtables 补建参数两张子表。
func (r *TDengineRepo) EnsureParamSubtables(ctx context.Context, db string, paramID int64) error {
	if paramID <= 0 {
		return apperrors.New(apperrors.CodeInvalidArgument, "paramId 不合法")
	}
	base := PrefixParamTable[:len(PrefixParamTable)-1]
	stmts := []string{
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s.%s%d_%d USING %s TAGS (%d, %d);",
			db, PrefixParamTable, paramID, TypeDelay, base, paramID, TypeDelay),
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s.%s%d_%d USING %s TAGS (%d, %d);",
			db, PrefixParamTable, paramID, TypeRealtime, base, paramID, TypeRealtime),
	}
	for _, s := range stmts {
		if err := r.client.Execute(ctx, "", s); err != nil {
			return fmt.Errorf("create param subtable: %w", err)
		}
	}
	return nil
}

// =============================================================
// 16 进制 / 时间 / 数值 校验
// =============================================================

// DecodeHexBytes 校验并解码 16 进制字符串。maxBytes 为解码后字节上限。
func DecodeHexBytes(s string, maxBytes int) ([]byte, *apperrors.AppError) {
	if s == "" {
		return nil, apperrors.New(CodeInvalidHex, "data 不能为空")
	}
	raw, err := hex.DecodeString(s)
	if err != nil {
		return nil, apperrors.New(CodeInvalidHex, "data 不是合法 16 进制字符串: "+err.Error())
	}
	if len(raw) > maxBytes {
		return nil, apperrors.New(CodeFrameDataTooLong,
			fmt.Sprintf("data 解码后 %d 字节，超过上限 %d", len(raw), maxBytes))
	}
	return raw, nil
}

// ParseISO8601 解析 ISO 8601 时间字符串。
//
// 接受：
//   - "2026-07-30T12:30:45.123+08:00"
//   - "2026-07-30T04:30:45.123Z"
//
// 返回 TDengine 可接受的 "2006-01-02 15:04:05.000" 格式。
func ParseISO8601(s string) (time.Time, *apperrors.AppError) {
	if s == "" {
		return time.Time{}, apperrors.New(CodeInvalidTimestamp, "时间不能为空")
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000Z07:00",
		"2006-01-02T15:04:05Z",
	}
	var t time.Time
	var err error
	for _, layout := range layouts {
		if t, err = time.Parse(layout, s); err == nil {
			break
		}
	}
	if err != nil {
		return time.Time{}, apperrors.New(CodeInvalidTimestamp,
			"时间格式错误，需 ISO 8601 并带时区: "+err.Error())
	}
	return t, nil
}

// ValidateParamValue 校验遥测参数值（不可为 NaN / Inf）。
func ValidateParamValue(v float64) *apperrors.AppError {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return apperrors.New(CodeInvalidParamValue, "data 必须是有限数值，不能是 NaN/Inf")
	}
	return nil
}

// =============================================================
// 批量写入
// =============================================================

// decodedFrameItem 解码后的帧数据条目。
//
// SatelliteID 由 service 层在调用 DecodeAndValidateFrame 之前按
// (source, satelliteCode) 在 PG 中查到并注入；如未注入则为 0，
// DecodeAndValidateFrame 会把这条标记为失败。
type decodedFrameItem struct {
	Index         int
	SatelliteID   int64          // service 注入
	SatelliteCode string         // 入参原值
	Source        int            // 入参原值
	InsertTime    time.Time
	SatelliteTime sql.NullTime
	Seq           int
	Data          []byte
	Raw           FrameDataItem
}

// decodedPackageItem 解码后的包数据条目。
type decodedPackageItem struct {
	Index         int
	PackageID     int64  // service 注入
	SatelliteID   int64  // service 注入（通过 satelliteCode 查到）
	SatelliteCode string // 入参原值
	PackageCode   string // 入参原值
	Source        int
	Type          int
	InsertTime    time.Time
	SatelliteTime sql.NullTime
	Data          []byte
	Raw           PackageDataItem
}

// decodedParamItem 解码后的参数数据条目。
type decodedParamItem struct {
	Index         int
	ParamID       int64  // service 注入
	SatelliteID   int64  // service 注入
	SatelliteCode string // 入参原值
	ParaCode      string // 入参原值
	Source        int
	Type          int
	InsertTime    time.Time
	SatelliteTime sql.NullTime
	Data          float64
	Raw           ParamDataItem
}

// DecodeAndValidateFrame 校验并解码一批帧数据，返回每条数据的错误明细。
//
// 注意：SatelliteID 由 service.IngestFrames 在调用本函数前注入（从 satelliteCode + source
// 查到），所以本函数不再校验 satelliteId ≤0，而是校验 satelliteCode/source 非空。
func DecodeAndValidateFrame(items []FrameDataItem) (success []decodedFrameItem, results []BatchItemResult) {
	results = make([]BatchItemResult, len(items))
	seen := make(map[string]struct{}) // key: satelliteId + "_" + insertTime
	for i, it := range items {
		if it.SatelliteCode == "" {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: CodeInvalidArgument, ErrorMessage: "satelliteCode 不能为空"}
			continue
		}
		if it.SatelliteID <= 0 {
			// service 层未成功 resolve 出 satelliteId（code 在 PG 中查不到）
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: int(apperrors.CodeNotFound),
				ErrorMessage: fmt.Sprintf("satelliteCode %s (source=%d) 未匹配到卫星", it.SatelliteCode, it.Source)}
			continue
		}
		insT, e := ParseISO8601(it.InsertTime)
		if e != nil {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: int(e.Code), ErrorMessage: e.Message}
			continue
		}
		var satT sql.NullTime
		if it.SatelliteTime != nil && *it.SatelliteTime != "" {
			if t, e2 := ParseISO8601(*it.SatelliteTime); e2 == nil {
				satT = sql.NullTime{Time: t, Valid: true}
			}
		}
		rawBytes, e := DecodeHexBytes(it.Data, MaxFrameBytes)
		if e != nil {
			code := CodeFrameDataTooLong
			if e.Code == CodeInvalidHex {
				code = CodeInvalidHex
			}
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: code, ErrorMessage: e.Message}
			continue
		}
		dupKey := it.InsertTime
		if _, ok := seen[dupKey]; ok {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: CodeDuplicateTimestamp, ErrorMessage: "同一目标子表内 insertTime 重复: " + it.InsertTime}
			continue
		}
		seen[dupKey] = struct{}{}
		success = append(success, decodedFrameItem{
			Index: i, SatelliteID: it.SatelliteID, SatelliteCode: it.SatelliteCode, Source: it.Source,
			InsertTime: insT, SatelliteTime: satT,
			Seq: it.Seq, Data: rawBytes, Raw: it,
		})
		results[i] = BatchItemResult{Index: i, Success: true} // 暂标记成功，DB 写失败会覆盖
	}
	return success, results
}

// DecodeAndValidatePackage 校验并解码一批包数据。
func DecodeAndValidatePackage(items []PackageDataItem) (success []decodedPackageItem, results []BatchItemResult) {
	results = make([]BatchItemResult, len(items))
	seen := make(map[string]struct{})
	for i, it := range items {
		if it.SatelliteCode == "" || it.PackageCode == "" {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: CodeInvalidArgument, ErrorMessage: "satelliteCode/packageCode 不能为空"}
			continue
		}
		if it.PackageID <= 0 {
			// service 未成功 resolve 出 packageId
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: int(apperrors.CodeNotFound),
				ErrorMessage: fmt.Sprintf("satelliteCode=%s/packageCode=%s (source=%d) 未匹配到遥测包", it.SatelliteCode, it.PackageCode, it.Source)}
			continue
		}
		if !ValidType(it.Type) {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: CodeInvalidType, ErrorMessage: "type 必须是 0 或 1"}
			continue
		}
		insT, e := ParseISO8601(it.InsertTime)
		if e != nil {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: int(e.Code), ErrorMessage: e.Message}
			continue
		}
		var satT sql.NullTime
		if it.SatelliteTime != nil && *it.SatelliteTime != "" {
			if t, e2 := ParseISO8601(*it.SatelliteTime); e2 == nil {
				satT = sql.NullTime{Time: t, Valid: true}
			}
		}
		rawBytes, e := DecodeHexBytes(it.Data, MaxPackageBytes)
		if e != nil {
			code := CodePackageDataTooLong
			if e.Code == CodeInvalidHex {
				code = CodeInvalidHex
			}
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: code, ErrorMessage: e.Message}
			continue
		}
		dupKey := strconv.FormatInt(it.PackageID, 10) + "_" + strconv.Itoa(it.Type) + "_" + it.InsertTime
		if _, ok := seen[dupKey]; ok {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: CodeDuplicateTimestamp, ErrorMessage: "同一目标子表内 insertTime 重复: " + it.InsertTime}
			continue
		}
		seen[dupKey] = struct{}{}
		success = append(success, decodedPackageItem{
			Index: i, PackageID: it.PackageID, SatelliteID: it.SatelliteID,
			SatelliteCode: it.SatelliteCode, PackageCode: it.PackageCode, Source: it.Source,
			Type: it.Type, InsertTime: insT, SatelliteTime: satT,
			Data: rawBytes, Raw: it,
		})
		results[i] = BatchItemResult{Index: i, Success: true}
	}
	return success, results
}

// DecodeAndValidateParam 校验并解码一批参数数据。
func DecodeAndValidateParam(items []ParamDataItem) (success []decodedParamItem, results []BatchItemResult) {
	results = make([]BatchItemResult, len(items))
	seen := make(map[string]struct{})
	for i, it := range items {
		if it.SatelliteCode == "" || it.ParaCode == "" {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: CodeInvalidArgument, ErrorMessage: "satelliteCode/paraCode 不能为空"}
			continue
		}
		if it.ParamID <= 0 {
			// service 未成功 resolve 出 paramId
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: int(apperrors.CodeNotFound),
				ErrorMessage: fmt.Sprintf("satelliteCode=%s/paraCode=%s (source=%d) 未匹配到参数", it.SatelliteCode, it.ParaCode, it.Source)}
			continue
		}
		if !ValidType(it.Type) {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: CodeInvalidType, ErrorMessage: "type 必须是 0 或 1"}
			continue
		}
		if e := ValidateParamValue(it.Data); e != nil {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: int(e.Code), ErrorMessage: e.Message}
			continue
		}
		insT, e := ParseISO8601(it.InsertTime)
		if e != nil {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: int(e.Code), ErrorMessage: e.Message}
			continue
		}
		var satT sql.NullTime
		if it.SatelliteTime != nil && *it.SatelliteTime != "" {
			if t, e2 := ParseISO8601(*it.SatelliteTime); e2 == nil {
				satT = sql.NullTime{Time: t, Valid: true}
			}
		}
		dupKey := strconv.FormatInt(it.ParamID, 10) + "_" + strconv.Itoa(it.Type) + "_" + it.InsertTime
		if _, ok := seen[dupKey]; ok {
			results[i] = BatchItemResult{Index: i, Success: false, ErrorCode: CodeDuplicateTimestamp, ErrorMessage: "同一目标子表内 insertTime 重复: " + it.InsertTime}
			continue
		}
		seen[dupKey] = struct{}{}
		success = append(success, decodedParamItem{
			Index: i, ParamID: it.ParamID, SatelliteID: it.SatelliteID,
			SatelliteCode: it.SatelliteCode, ParaCode: it.ParaCode, Source: it.Source,
			Type: it.Type, InsertTime: insT, SatelliteTime: satT,
			Data: it.Data, Raw: it,
		})
		results[i] = BatchItemResult{Index: i, Success: true}
	}
	return success, results
}

// =============================================================
// 分组 + 写入
// =============================================================

// WriteFrames 写入帧数据。按 satelliteId 分组，每组补建子表 + 分片执行 INSERT。
//
// existingIDs：仅对 existingIDs 中存在的 satelliteId 写入；不存在的 satelliteId 对应 results
// 元素会被标记失败（错误码 CodeSubtableNotFound）。
func (r *TDengineRepo) WriteFrames(ctx context.Context, db string, items []decodedFrameItem, existingIDs map[int64]struct{}, results []BatchItemResult) []BatchItemResult {
	// 1. 按 satelliteId 分组
	groups := make(map[int64][]decodedFrameItem)
	for _, it := range items {
		if _, ok := existingIDs[it.SatelliteID]; !ok {
			results[it.Index] = BatchItemResult{
				Index:        it.Index,
				Success:      false,
				ErrorCode:    int(apperrors.CodeNotFound),
				ErrorMessage: fmt.Sprintf("satelliteId %d 不存在", it.SatelliteID),
			}
			continue
		}
		groups[it.SatelliteID] = append(groups[it.SatelliteID], it)
	}

	// 2. 对每组：补建子表 + 分片 INSERT
	for satID, list := range groups {
		subtable := FrameTableName(satID)
		// 子表已存在时（绝大多数情况）Execute 也会成功，不会报错。失败由 INSERT 反映。
		_ = r.EnsureFrameSubtable(ctx, db, satID)

		// 按 insertTime 升序（保持稳定顺序）
		sortByInsertTime(list, func(a, b decodedFrameItem) time.Time { return a.InsertTime }, func(a, b decodedFrameItem) time.Time { return b.InsertTime })

		// 分片
		for start := 0; start < len(list); start += InternalChunkSize {
			end := start + InternalChunkSize
			if end > len(list) {
				end = len(list)
			}
			chunk := list[start:end]
			sql := buildFrameInsertSQL(db, subtable, chunk)
			if err := r.client.Execute(ctx, "", sql); err != nil {
				for _, it := range chunk {
					results[it.Index] = BatchItemResult{
						Index:        it.Index,
						Success:      false,
						ErrorCode:    CodeTDengineWriteFailed,
						ErrorMessage: err.Error(),
					}
				}
				continue
			}
			for _, it := range chunk {
				results[it.Index] = BatchItemResult{
					Index:       it.Index,
					Success:      true,
					TargetTable: db + "." + subtable,
				}
			}
		}
	}
	return results
}

// WritePackages 写入包数据。按 packageId+type 分组。
func (r *TDengineRepo) WritePackages(ctx context.Context, db string, items []decodedPackageItem, existingIDs map[int64]struct{}, results []BatchItemResult) []BatchItemResult {
	groups := make(map[string][]decodedPackageItem) // key: packageId_type
	for _, it := range items {
		if _, ok := existingIDs[it.PackageID]; !ok {
			results[it.Index] = BatchItemResult{
				Index:        it.Index,
				Success:      false,
				ErrorCode:    int(apperrors.CodeNotFound),
				ErrorMessage: fmt.Sprintf("packageId %d 不存在", it.PackageID),
			}
			continue
		}
		key := strconv.FormatInt(it.PackageID, 10) + "_" + strconv.Itoa(it.Type)
		groups[key] = append(groups[key], it)
	}

	for _, list := range groups {
		if len(list) == 0 {
			continue
		}
		pkgID := list[0].PackageID
		typ := list[0].Type
		subtable := PackageTableName(pkgID, typ)
		_ = r.EnsurePackageSubtables(ctx, db, pkgID)

		sortByInsertTime(list, func(a, b decodedPackageItem) time.Time { return a.InsertTime }, func(a, b decodedPackageItem) time.Time { return b.InsertTime })

		for start := 0; start < len(list); start += InternalChunkSize {
			end := start + InternalChunkSize
			if end > len(list) {
				end = len(list)
			}
			chunk := list[start:end]
			sql := buildPackageInsertSQL(db, subtable, chunk)
			if err := r.client.Execute(ctx, "", sql); err != nil {
				for _, it := range chunk {
					results[it.Index] = BatchItemResult{
						Index:        it.Index,
						Success:      false,
						ErrorCode:    CodeTDengineWriteFailed,
						ErrorMessage: err.Error(),
					}
				}
				continue
			}
			for _, it := range chunk {
				results[it.Index] = BatchItemResult{
					Index:       it.Index,
					Success:      true,
					TargetTable: db + "." + subtable,
				}
			}
		}
	}
	return results
}

// WriteParams 写入参数数据。按 paramId+type 分组。
func (r *TDengineRepo) WriteParams(ctx context.Context, db string, items []decodedParamItem, existingIDs map[int64]struct{}, results []BatchItemResult) []BatchItemResult {
	groups := make(map[string][]decodedParamItem)
	for _, it := range items {
		if _, ok := existingIDs[it.ParamID]; !ok {
			results[it.Index] = BatchItemResult{
				Index:        it.Index,
				Success:      false,
				ErrorCode:    int(apperrors.CodeNotFound),
				ErrorMessage: fmt.Sprintf("paramId %d 不存在", it.ParamID),
			}
			continue
		}
		key := strconv.FormatInt(it.ParamID, 10) + "_" + strconv.Itoa(it.Type)
		groups[key] = append(groups[key], it)
	}

	for _, list := range groups {
		if len(list) == 0 {
			continue
		}
		paramID := list[0].ParamID
		typ := list[0].Type
		subtable := ParamTableName(paramID, typ)
		_ = r.EnsureParamSubtables(ctx, db, paramID)

		sortByInsertTime(list, func(a, b decodedParamItem) time.Time { return a.InsertTime }, func(a, b decodedParamItem) time.Time { return b.InsertTime })

		for start := 0; start < len(list); start += InternalChunkSize {
			end := start + InternalChunkSize
			if end > len(list) {
				end = len(list)
			}
			chunk := list[start:end]
			sql := buildParamInsertSQL(db, subtable, chunk)
			if err := r.client.Execute(ctx, "", sql); err != nil {
				for _, it := range chunk {
					results[it.Index] = BatchItemResult{
						Index:        it.Index,
						Success:      false,
						ErrorCode:    CodeTDengineWriteFailed,
						ErrorMessage: err.Error(),
					}
				}
				continue
			}
			for _, it := range chunk {
				results[it.Index] = BatchItemResult{
					Index:       it.Index,
					Success:      true,
					TargetTable: db + "." + subtable,
				}
			}
		}
	}
	return results
}

// =============================================================
// INSERT SQL 拼装
// =============================================================

func buildFrameInsertSQL(db, subtable string, items []decodedFrameItem) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("INSERT INTO %s.%s VALUES ", db, subtable))
	for i, it := range items {
		if i > 0 {
			sb.WriteString(" ")
		}
		satT := "NULL"
		if it.SatelliteTime.Valid {
			satT = fmt.Sprintf("'%s'", it.SatelliteTime.Time.In(BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"))
		}
		// data：本系统 TDengine 的 REST 接口不解析 '\xHH' 也不接受裸字节，
		// 故以 base64 纯文本写入 BINARY 列（见 base64DataLiteral）。
		dataLiteral := base64DataLiteral(it.Data)
		sb.WriteString(fmt.Sprintf("('%s', %s, %d, %s)",
			it.InsertTime.In(BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"),
			dataLiteral,
			it.Seq,
			satT))
	}
	sb.WriteString(";")
	return sb.String()
}

func buildPackageInsertSQL(db, subtable string, items []decodedPackageItem) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("INSERT INTO %s.%s VALUES ", db, subtable))
	for i, it := range items {
		if i > 0 {
			sb.WriteString(" ")
		}
		satT := "NULL"
		if it.SatelliteTime.Valid {
			satT = fmt.Sprintf("'%s'", it.SatelliteTime.Time.In(BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"))
		}
		dataLiteral := base64DataLiteral(it.Data)
		sb.WriteString(fmt.Sprintf("('%s', %s, %s)",
			it.InsertTime.In(BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"),
			dataLiteral,
			satT))
	}
	sb.WriteString(";")
	return sb.String()
}

func buildParamInsertSQL(db, subtable string, items []decodedParamItem) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("INSERT INTO %s.%s VALUES ", db, subtable))
	for i, it := range items {
		if i > 0 {
			sb.WriteString(" ")
		}
		satT := "NULL"
		if it.SatelliteTime.Valid {
			satT = fmt.Sprintf("'%s'", it.SatelliteTime.Time.In(BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"))
		}
		sb.WriteString(fmt.Sprintf("('%s', %v, %s)",
			it.InsertTime.In(BeijingLoc).Format("2006-01-02 15:04:05.000+08:00"),
			it.Data,
			satT))
	}
	sb.WriteString(";")
	return sb.String()
}

// base64DataLiteral 把字节切片以 base64 文本形式写入 SQL 字符串字面量。
//
// 背景：本系统 TDengine 的 REST 接口（taosAdapter）既不解析 '\xHH' 十六进制转义
// （会被当成文本字符存储，长度翻数倍撑爆 BINARY 列报 Value too long），也不接受
// 在 SQL 字面量里内联原始字节（含 0x00 / 高字节会直接 syntax error）。因此改为把
// 原始字节 base64 编码为纯 ASCII 文本写入 BINARY 列（1024 字节 → 1368 字符，稳稳
// 落在 BINARY(1600) 内）。读侧 decodeBinaryField 会解开 TDengine 的 base64 包装后
// 再解一层我们的 base64，还原为原始字节并转回 hex。
func base64DataLiteral(b []byte) string {
	return "'" + base64.StdEncoding.EncodeToString(b) + "'"
}

// sortByInsertTime 简单插入排序（数据量小，内部 chunk 通常 < 500）。
func sortByInsertTime[T any](list []T, less func(a, b T) time.Time, _ func(a, b T) time.Time) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && less(list[j-1], list[j]).After(less(list[j], list[j-1])); j-- {
			list[j-1], list[j] = list[j], list[j-1]
		}
	}
}
