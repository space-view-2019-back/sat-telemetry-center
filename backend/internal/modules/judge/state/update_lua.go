// Package state 提供判读中心 Redis 参数状态维护。
package state

import "time"

// UpdateOutcome 一次 Redis Lua 更新的结果。
type UpdateOutcome string

const (
	OutcomeUpdated UpdateOutcome = "UPDATED"
	OutcomeStale   UpdateOutcome = "STALE"
)

// UpdateInput 单次更新入参（数据中心 push 的单条 NUMBER 数据）。
type UpdateInput struct {
	EventID    string
	Value      float64
	Quality    string
	Sequence   int64
	SampleTime time.Time
}

// ParameterKey 构造参数状态 Hash Key。
//
// 文档 §23.1：judge:param:{tenantId}:{deviceId}:{parameterCode}
func ParameterKey(tenantID, deviceID, code string) string {
	return "judge:param:" + tenantID + ":" + deviceID + ":" + code
}

// updateLua 原子更新脚本（文档 §23.4 Lua 伪代码完整 Go 化）。
//
// 不做幂等去重：每条实时遥测都必须写入最新值并触发判读，重复推送同一条
// 遥测（同参数、同采样时刻）也要再判一次，因此这里没有 eventId 去重环节。
//
// KEYS[1] = 参数状态 Hash
//
// ARGV[1] = eventId
// ARGV[2] = numberValue (string)
// ARGV[3] = quality
// ARGV[4] = sequence
// ARGV[5] = sampleTimeMs
// ARGV[6] = receiveTimeMs
// ARGV[7] = stateTTLSeconds
//
// 返回：{"UPDATED"} / {"STALE"}
const updateLua = `
local stateKey = KEYS[1]

local oldCurrent = redis.call(
    "HMGET",
    stateKey,
    "current_value",
    "current_quality",
    "current_sequence",
    "current_sample_time",
    "current_event_id"
)

local oldSequence = tonumber(oldCurrent[3])
local oldSampleTime = tonumber(oldCurrent[4])
local newSequence = tonumber(ARGV[4])
local newSampleTime = tonumber(ARGV[5])

if oldSequence and newSequence > 0 then
    if newSequence <= oldSequence then
        return {"STALE"}
    end
elseif oldSampleTime then
    if newSampleTime <= oldSampleTime then
        return {"STALE"}
    end
end

if oldCurrent[1] then
    redis.call(
        "HSET",
        stateKey,
        "previous_value", oldCurrent[1],
        "previous_quality", oldCurrent[2] or "",
        "previous_sequence", oldCurrent[3] or "0",
        "previous_sample_time", oldCurrent[4] or "0",
        "previous_event_id", oldCurrent[5] or ""
    )
end

redis.call(
    "HSET",
    stateKey,
    "current_value", ARGV[2],
    "current_quality", ARGV[3],
    "current_sequence", ARGV[4],
    "current_sample_time", ARGV[5],
    "current_event_id", ARGV[1],
    "updated_at", ARGV[6]
)

redis.call("EXPIRE", stateKey, tonumber(ARGV[7]))

return {"UPDATED"}
`

// UpdateScript 返回 Redis EVAL 用的脚本（与 go-redis 的 NewScript 兼容）。
func UpdateScript() string { return updateLua }
