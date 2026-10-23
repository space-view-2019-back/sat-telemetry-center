// Package model 定义判读中心的事件、数值、结果、状态数据结构。
package model

import "time"

// Quality 数值质量码（与 TDengine 业务约定一致；不区分大小写）。
type Quality string

const (
	QualityGood     Quality = "GOOD"
	QualityBad      Quality = "BAD"
	QualityUncertain Quality = "UNCERTAIN"
	QualityMissing  Quality = "MISSING"
)

// Valid 判断质量码是否在白名单内。
func (q Quality) Valid() bool {
	switch q {
	case QualityGood, QualityBad, QualityUncertain, QualityMissing:
		return true
	}
	return false
}

// NormalizedValue 是入口已规范化的有限 float64 数值。
//
// 判读中心禁止任何非 float64 的数值类型进入执行层；上游负责标准化。
type NormalizedValue float64

// DataEvent 单条入站数据事件（数据中心 push，源自 telemetry/param/batch 链路）。
//
// 字段对齐设计文档 §22，参数类型已统一为 NUMBER，因此无需 dataType 字段。
type DataEvent struct {
	// EventID 事件唯一 ID（用于 Redis 幂等）。
	EventID string `json:"eventId"`
	// TenantID 租户 ID。
	TenantID string `json:"tenantId"`
	// DeviceID 设备 ID（与 satelliteId 同义，文档 §22 字段命名）。
	DeviceID string `json:"deviceId"`
	// ParameterCode 参数编码。
	ParameterCode string `json:"parameterCode"`
	// Value 原始 NUMBER 数值（进入本结构前必须已 Normalize）。
	Value NormalizedValue `json:"value"`
	// Quality 质量码。
	Quality Quality `json:"quality"`
	// Sequence 业务序列号（用于 STALE 判定，0 表示未提供）。
	Sequence int64 `json:"sequence"`
	// SampleTime 采样时间（业务时间，UTC）。
	SampleTime int64 `json:"sampleTime"`
	// ReceiveTime 接收时间（UTC 毫秒，可选）。
	ReceiveTime int64 `json:"receiveTime"`
	// TraceID 全链路 trace。
	TraceID string `json:"traceId,omitempty"`
}

// JudgeValue 判读期使用的不可变数值快照。
//
// Value 固定为 float64；Exists/QualityOK 由快照构建层填入。
// Previous* 是该参数上一帧的值，供趋势类（递增/递减）与更新类（更新/不更新）
// 判据与 Value 比对使用；PreviousExists=false 表示尚无历史值（首次出现）。
type JudgeValue struct {
	ParameterCode string
	Value         float64

	Exists    bool
	QualityOK bool

	EventID    string
	Sequence   int64
	SampleTime int64

	// Previous* 历史值（上一帧快照）。
	PreviousValue      float64
	PreviousExists     bool
	PreviousQuality    string
	PreviousSequence   int64
	PreviousSampleTime int64
	PreviousEventID    string

	ReasonCode string
}

// JudgeEnv 一次判读的内存环境（执行层只读 C/P 两个槽位数组）。
type JudgeEnv struct {
	C []JudgeValue
	P []JudgeValue
}

// SlotDefinition 槽位定义（编译期固化）。
type SlotDefinition struct {
	SlotIndex     int    `json:"slotIndex"`
	ParameterCode string `json:"parameterCode"`
}

// EvaluationStatus 判读结果状态。
type EvaluationStatus string

const (
	StatusPass    EvaluationStatus = "PASS"
	StatusFail    EvaluationStatus = "FAIL"
	StatusUnknown EvaluationStatus = "UNKNOWN"
	StatusError   EvaluationStatus = "ERROR"
)

// EvaluationResult 单次判读执行结果。
type EvaluationResult struct {
	Status     EvaluationStatus
	Matched    *bool
	ReasonCode string
	Message    string
	Duration   time.Duration
}

// MissingDataPolicy 缺失数据策略。
type MissingDataPolicy string

const (
	// MissingOnAccess 仅在表达式实际访问到缺失数据时返回 UNKNOWN（短路友好）。
	MissingOnAccess MissingDataPolicy = "ON_ACCESS"
	// MissingRequireAll 执行前预检所有槽位，缺一即 UNKNOWN。
	MissingRequireAll MissingDataPolicy = "REQUIRE_ALL"
)

// Valid 判断是否在白名单内。
func (m MissingDataPolicy) Valid() bool {
	return m == MissingOnAccess || m == MissingRequireAll
}

// ParameterState Redis 中一个参数编码对应的 current/previous 全量快照。
type ParameterState struct {
	Exists bool
	// Current 上一时刻的「当前」值（已转 previous）。
	CurrentValue    float64
	CurrentQuality  string
	CurrentSequence int64
	CurrentSample   int64
	CurrentEventID  string

	// Previous 上一时刻的「上一」值。
	PreviousValue    float64
	PreviousQuality  string
	PreviousSequence int64
	PreviousSample   int64
	PreviousEventID  string
}
