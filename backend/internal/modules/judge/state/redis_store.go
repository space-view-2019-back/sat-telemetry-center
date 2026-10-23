// Package state - redis_store.go: Redis 参数状态读写。
package state

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"sat-telemetry-eval/backend/internal/modules/judge/model"
)

// Store 是参数状态存储接口。
type Store interface {
	Update(ctx context.Context, tenantID, deviceID, code string, in UpdateInput) (UpdateOutcome, error)
	// BatchUpdate 批量原子更新：一次 pipeline 提交整批，返回与入参等长的结果。
	BatchUpdate(ctx context.Context, items []UpdateItem) ([]UpdateOutcome, error)
	// BatchGet 按 code 列表批量拉取 current / previous 快照。
	BatchGet(ctx context.Context, tenantID, deviceID string, codes []string) (map[string]model.ParameterState, error)
	// StateTTL 单条状态保留时长（用于 Lua 的 EXPIRE）
	StateTTL() time.Duration
}

// UpdateItem 批量更新的一条入参（定位三元组 + 更新内容）。
type UpdateItem struct {
	TenantID string
	DeviceID string
	Code     string
	In       UpdateInput
}

// RedisStore 默认 Redis 实现。
type RedisStore struct {
	rdb       *redis.Client
	updateSHA string
	stateTTL  time.Duration
}

// NewRedisStore 构造 RedisStore 并预加载 Lua 脚本。
func NewRedisStore(rdb *redis.Client, stateTTL time.Duration) (*RedisStore, error) {
	s := &RedisStore{
		rdb:      rdb,
		stateTTL: stateTTL,
	}
	if rdb != nil {
		sha, err := rdb.ScriptLoad(context.Background(), updateLua).Result()
		if err != nil {
			return nil, fmt.Errorf("script load: %w", err)
		}
		s.updateSHA = sha
	}
	return s, nil
}

// StateTTL 单条状态保留时长。
func (s *RedisStore) StateTTL() time.Duration { return s.stateTTL }

// Update 写入参数最新值（含 STALE 时序保护，不做幂等去重）。
func (s *RedisStore) Update(ctx context.Context, tenantID, deviceID, code string, in UpdateInput) (UpdateOutcome, error) {
	if s == nil || s.rdb == nil {
		return "", errors.New("redis store not initialized")
	}
	keys := []string{ParameterKey(tenantID, deviceID, code)}
	res, err := s.rdb.EvalSha(ctx, s.updateSHA, keys, buildUpdateArgs(in, s.stateTTL)...).Result()
	if err != nil {
		// NOSCRIPT 时自动重新加载并重试一次
		if isNoScript(err) {
			sha, lerr := s.rdb.ScriptLoad(context.Background(), updateLua).Result()
			if lerr != nil {
				return "", lerr
			}
			s.updateSHA = sha
			res, err = s.rdb.EvalSha(ctx, s.updateSHA, keys, buildUpdateArgs(in, s.stateTTL)...).Result()
		}
		if err != nil {
			return "", err
		}
	}
	return parseOutcome(res)
}

// buildUpdateArgs 把 UpdateInput 转成 Lua 的 ARGV 列表（文档 §23.4）。
func buildUpdateArgs(in UpdateInput, stateTTL time.Duration) []any {
	return []any{
		in.EventID,
		strconv.FormatFloat(in.Value, 'g', -1, 64),
		in.Quality,
		strconv.FormatInt(in.Sequence, 10),
		strconv.FormatInt(in.SampleTime.UnixMilli(), 10),
		strconv.FormatInt(time.Now().UnixMilli(), 10),
		int64(stateTTL.Seconds()),
	}
}

// BatchUpdate 用一条 pipeline 批量执行 Lua 更新。
//
// 语义与 Update 完全一致，只是把 N 次 RTT 压成 1 次；返回的切片与入参等长：
//   - UPDATED：本次写入生效；
//   - STALE：时序回退，未写入（sequence 早于 Redis 中已存的值）；
//   - 空串：该条执行出错（保守视为未写入）。
//
// 不做幂等去重：每条实时遥测都要写入最新值并触发判读。
func (s *RedisStore) BatchUpdate(ctx context.Context, items []UpdateItem) ([]UpdateOutcome, error) {
	out := make([]UpdateOutcome, len(items))
	if s == nil || s.rdb == nil || len(items) == 0 {
		return out, nil
	}
	// 最多两轮：第一轮若遇到 NOSCRIPT，重新加载脚本后整体重试一次。
	for attempt := 0; attempt < 2; attempt++ {
		pipe := s.rdb.Pipeline()
		cmds := make([]*redis.Cmd, len(items))
		for i, it := range items {
			cmds[i] = pipe.EvalSha(ctx, s.updateSHA,
				[]string{ParameterKey(it.TenantID, it.DeviceID, it.Code)},
				buildUpdateArgs(it.In, s.stateTTL)...)
		}
		// Exec 的返回值只反映第一条错误，逐条结果从 cmds 里取。
		_, _ = pipe.Exec(ctx)

		needReload := false
		for i, c := range cmds {
			res, err := c.Result()
			if err != nil {
				if isNoScript(err) {
					needReload = true
				}
				out[i] = ""
				continue
			}
			o, perr := parseOutcome(res)
			if perr != nil {
				out[i] = ""
				continue
			}
			out[i] = o
		}
		if !needReload {
			return out, nil
		}
		sha, lerr := s.rdb.ScriptLoad(ctx, updateLua).Result()
		if lerr != nil {
			return out, lerr
		}
		s.updateSHA = sha
	}
	return out, nil
}

func parseOutcome(v any) (UpdateOutcome, error) {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return "", fmt.Errorf("unexpected lua result: %v", v)
	}
	s, _ := arr[0].(string)
	return UpdateOutcome(s), nil
}

func isNoScript(err error) bool {
	return err != nil && (err.Error() == "NOSCRIPT" || err.Error() == "NOSCRIPT No matching script. Please use EVAL.")
}

// BatchGet 按 code 列表批量拉取 current/previous 快照。
func (s *RedisStore) BatchGet(ctx context.Context, tenantID, deviceID string, codes []string) (map[string]model.ParameterState, error) {
	out := make(map[string]model.ParameterState, len(codes))
	if s == nil || s.rdb == nil || len(codes) == 0 {
		return out, nil
	}
	pipe := s.rdb.Pipeline()
	cmds := make(map[string]*redis.MapStringStringCmd, len(codes))
	for _, code := range codes {
		cmds[code] = pipe.HGetAll(ctx, ParameterKey(tenantID, deviceID, code))
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	for code, cmd := range cmds {
		m, err := cmd.Result()
		if err != nil {
			if errors.Is(err, redis.Nil) {
				continue
			}
			return nil, err
		}
		if len(m) == 0 {
			continue
		}
		st := model.ParameterState{
			CurrentEventID:  m["current_event_id"],
			CurrentQuality:  m["current_quality"],
			PreviousEventID: m["previous_event_id"],
			PreviousQuality: m["previous_quality"],
		}
		if v, err := strconv.ParseFloat(m["current_value"], 64); err == nil {
			st.CurrentValue = v
		}
		if v, err := strconv.ParseInt(m["current_sequence"], 10, 64); err == nil {
			st.CurrentSequence = v
		}
		// 字段名须与 updateLua 写入的一致（current_sample_time / previous_sample_time）
		if v, err := strconv.ParseInt(m["current_sample_time"], 10, 64); err == nil {
			st.CurrentSample = v
		}
		if v, err := strconv.ParseFloat(m["previous_value"], 64); err == nil {
			st.PreviousValue = v
		}
		if v, err := strconv.ParseInt(m["previous_sequence"], 10, 64); err == nil {
			st.PreviousSequence = v
		}
		if v, err := strconv.ParseInt(m["previous_sample_time"], 10, 64); err == nil {
			st.PreviousSample = v
		}
		st.Exists = true
		out[code] = st
	}
	return out, nil
}
