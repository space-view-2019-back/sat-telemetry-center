package datacenter

import (
	"time"

	"sat-telemetry-eval/backend/internal/modules/interpretation"
)

// beijingTime 业务侧「北京时间」序列化的辅助类型。
//
// TDengine 时序数据里 insert_time / satellite_time 字面就是北京时间
// （UTC+8），不带时区后缀入库。为避免 Go 默认 RFC3339Nano 把 time.Time 序列化为
// UTC 字符串（如 "2026-08-04T07:30:45.123Z"），导致前端拿到后还得二次转换，
// 这里定义 beijingTime 类型：
//   - MarshalJSON 输出 "2026-08-04T15:30:45.123+08:00"，与 TDengine 字面语义一致；
//   - UnmarshalJSON 兼容 "+08:00" / "Z" / 无时区 三种入参格式；
//   - 数据库层写入仍走 sql.NullTime，序列化由本类型承担，对调用方零侵入。
type beijingTime struct {
	time.Time
}

// MarshalJSON 把 time.Time 按北京时间字面序列化。
func (t beijingTime) MarshalJSON() ([]byte, error) {
	return []byte(`"` + t.Time.In(interpretation.BeijingLoc).Format("2006-01-02T15:04:05.000000+08:00") + `"`), nil
}

// UnmarshalJSON 解析 ISO 8601 字符串，兼容带 / 不带时区后缀。
func (t *beijingTime) UnmarshalJSON(data []byte) error {
	s := string(data)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	if s == "" || s == "null" {
		t.Time = time.Time{}
		return nil
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000000+08:00",
		"2006-01-02T15:04:05.000+08:00",
		"2006-01-02T15:04:05+08:00",
		"2006-01-02 15:04:05.000",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if v, err := time.Parse(layout, s); err == nil {
			t.Time = v
			return nil
		}
	}
	// 最后兜底：让库自己尝试
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return err
	}
	t.Time = v
	return nil
}

// beijingNullableTime 可空版本，与 sql.NullTime 配套（用于 satellite_time 等允许 NULL 的字段）。
type beijingNullableTime struct {
	Valid bool
	Time  time.Time
}

// MarshalJSON：Valid=false 时输出 null，否则按北京时间序列化。
func (n beijingNullableTime) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}
	return beijingTime{Time: n.Time}.MarshalJSON()
}

// UnmarshalJSON 兼容 null / 空字符串 / ISO 字符串。
func (n *beijingNullableTime) UnmarshalJSON(data []byte) error {
	s := string(data)
	if s == "" || s == "null" {
		n.Valid = false
		n.Time = time.Time{}
		return nil
	}
	var bt beijingTime
	if err := bt.UnmarshalJSON(data); err != nil {
		return err
	}
	n.Valid = true
	n.Time = bt.Time
	return nil
}

// =============================================================
// 遥测指令发送日志录入
//
// 严格对齐 md/发送指令日志录入.md：单条记录接口，后端按
// starCode → satellite_id、satellite_id + insCode → b_instruction
// 匹配后写入 ins_sengd_logs（PostgreSQL 业务事务数据）。
// 流程与字段命名见文档 §3 / §5 / §6 / §8。
// =============================================================

// InstructionSendReq 指令发送记录录入请求（对应文档 §3.1 请求 JSON）。
//
// 字段命名与文档一致，并新增 insGroupCode 用于前端三级联动选（卫星→指令组→指令）。
//   - refWaterId 参考业务流水号
//   - starCode   卫星编码（用于查询 satellite_id）
//   - insGroupCode 指令组编码（用于校验 ins_code 隶属的指令组）
//   - userName   实际发送指令的用户名
//   - insCode    指令代号（匹配 b_instruction）
//   - sendTime   指令实际发送时间，格式必须为 yyyy-MM-dd HH:mm:ss
type InstructionSendReq struct {
	RefWaterID  string `json:"refWaterId" binding:"required"`
	StarCode    string `json:"starCode" binding:"required"`
	InsGroupCode string `json:"insGroupCode" binding:"required"`
	UserName    string `json:"userName" binding:"required"`
	InsCode     string `json:"insCode" binding:"required"`
	SendTime    string `json:"sendTime" binding:"required"`
}

// InstructionSendResp 指令发送记录录入成功响应（对应文档 §9）。
type InstructionSendResp struct {
	RefWaterID string `json:"refWaterId"`
}

// =============================================================
// 帧数据查询
// =============================================================

// FrameDataListReq 帧数据查询请求。
//
// satelliteId 必传：每颗卫星对应一个子表 t_frame_data_{satelliteId}，
// 不传 satelliteId 无法确定目标表。
//
// 字段说明：
//   - StartTime / EndTime 必传（规则 7：所有 TDengine 遥测查询必须带起止时间）；
//   - SatelliteID 字符串形式保存雪花 ID（精度安全），由 service 层调用 parseInt64
//     安全转换；前端 axios 把 string 通过 query string 传输，后端 gin 走 c.Query 时
//     一律是 string。
//   - Page / PageSize：与用户管理模块一致走 snake_case 命名（query string 用
//     `page`、`page_size`）。
type FrameDataListReq struct {
	StartTime   string `form:"startTime"   binding:"required"`
	EndTime     string `form:"endTime"     binding:"required"`
	SatelliteID string `form:"satelliteId" binding:"required"`
	Page        int    `form:"page"`
	PageSize    int    `form:"page_size"`
}

// FrameDataItem 单条帧数据项。
type FrameDataItem struct {
	InsertTime    beijingTime         `json:"insertTime"`
	SatelliteTime *beijingNullableTime `json:"satelliteTime,omitempty"`
	Seq           int                 `json:"seq"`
	Data          string              `json:"data"` // base64.StdEncoding
	TargetTable   string              `json:"targetTable"`
}

// FrameDataListResp 帧数据查询响应。
type FrameDataListResp struct {
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
	List     []FrameDataItem  `json:"list"`
	// Diagnose 诊断信息：仅当 total=0 时填充，便于定位"查不出数据"的原因
	// （子表不存在 / 子表为空但时间窗口外 / 子表无数据 等）。非空时返回。
	Diagnose *DiagnoseInfo    `json:"diagnose,omitempty"`
}

// =============================================================
// 遥测包数据查询
// =============================================================

// PackageDataListReq 遥测包查询请求。
//
// packageId 必传；type 不传时同时合并查询 type=0/1 两张子表。
type PackageDataListReq struct {
	StartTime string `form:"startTime" binding:"required"`
	EndTime   string `form:"endTime"   binding:"required"`
	PackageID string `form:"packageId" binding:"required"`
	Type      *int   `form:"type"` // 0=延时 / 1=实时；不传则合并查询
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

// PackageDataItem 单条遥测包数据项。
type PackageDataItem struct {
	InsertTime    beijingTime          `json:"insertTime"`
	SatelliteTime *beijingNullableTime `json:"satelliteTime,omitempty"`
	Data          string               `json:"data"` // base64
	TargetTable   string               `json:"targetTable"`
	Type          int                  `json:"type"`
}

// PackageDataListResp 遥测包查询响应。
type PackageDataListResp struct {
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
	List     []PackageDataItem `json:"list"`
	Diagnose *DiagnoseInfo     `json:"diagnose,omitempty"`
}

// =============================================================
// 遥测参数数据查询
// =============================================================

// ParamDataListReq 遥测参数查询请求。
//
// paramId 必传；type 不传时同时合并查询 type=0/1 两张子表。
type ParamDataListReq struct {
	StartTime string `form:"startTime" binding:"required"`
	EndTime   string `form:"endTime"   binding:"required"`
	ParamID   string `form:"paramId"   binding:"required"`
	Type      *int   `form:"type"` // 0=延时 / 1=实时；不传则合并查询
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

// ParamDataItem 单条遥测参数数据项。
type ParamDataItem struct {
	InsertTime    beijingTime          `json:"insertTime"`
	SatelliteTime *beijingNullableTime `json:"satelliteTime,omitempty"`
	Data          float64              `json:"data"`
	TargetTable   string               `json:"targetTable"`
	Type          int                  `json:"type"`
}

// ParamDataListResp 遥测参数查询响应。
type ParamDataListResp struct {
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
	List     []ParamDataItem `json:"list"`
	Diagnose *DiagnoseInfo   `json:"diagnose,omitempty"`
}

// DiagnoseInfo 诊断信息：用于在 total=0 时定位"查不出数据"原因。
type DiagnoseInfo struct {
	TargetTable   string `json:"targetTable"`             // 查询的子表全名
	TableExists   bool   `json:"tableExists"`            // 子表是否存在
	TotalInTable  int64  `json:"totalInTable,omitempty"` // 子表在数据库的总行数（不限时间）
	TimeRangeUTC  string `json:"timeRangeUtc"`           // 实际查询的 UTC 时间范围
	Hint          string `json:"hint"`                   // 人类可读提示
}
