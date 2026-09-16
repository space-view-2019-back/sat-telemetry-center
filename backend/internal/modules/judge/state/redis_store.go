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
	BatchGet(ctx context.Context, tenantID, deviceID string, codes []string) (map[string]model.ParameterState, error)
	// StateTTL 单条状态保留时长（用于 Lua 的 EXPIRE）
	StateTTL() time.Duration
	// DedupTTL 幂等 Key 保留时长
	DedupTTL() time.Duration
}

// RedisStore 默认 Redis 实现。
type RedisStore struct {
	rdb       *redis.Client
	updateSHA string
	stateTTL  time.Duration
	dedupTTL  time.Duration
}

// NewRedisStore 构造 RedisStore 并预加载 Lua 脚本。
func NewRedisStore(rdb *redis.Client, stateTTL, dedupTTL time.Duration) (*RedisStore, error) {
	s := &RedisStore{
		rdb:      rdb,
		stateTTL: stateTTL,
		dedupTTL: dedupTTL,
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

// DedupTTL 幂等 Key 保留时长。
func (s *RedisStore) DedupTTL() time.Duration { return s.dedupTTL }

// Update 执行原子更新（idempotent + STALE detection）。
func (s *RedisStore) Update(ctx context.Context, tenantID, deviceID, code string, in UpdateInput) (UpdateOutcome, error) {
	if s == nil || s.rdb == nil {
		return "", errors.New("redis store not initialized")
	}
	keys := []string{ParameterKey(tenantID, deviceID, code), DedupKey(tenantID, in.EventID)}
	args := []any{
		in.EventID,
		strconv.FormatFloat(in.Value, 'g', -1, 64),
		in.Quality,
		strconv.FormatInt(in.Sequence, 10),
		strconv.FormatInt(in.SampleTime.UnixMilli(), 10),
		strconv.FormatInt(time.Now().UnixMilli(), 10),
		int64(s.dedupTTL.Seconds()),
		int64(s.stateTTL.Seconds()),
	}
	res, err := s.rdb.EvalSha(ctx, s.updateSHA, keys, args...).Result()
	if err != nil {
		// NOSCRIPT 时自动重新加载并重试一次
		if isNoScript(err) {
			sha, lerr := s.rdb.ScriptLoad(ctx, updateLua).Result()
			if lerr != nil {
				return "", lerr
			}
			s.updateSHA = sha
			res, err = s.rdb.EvalSha(ctx, s.updateSHA, keys, args...).Result()
		}
		if err != nil {
			return "", err
		}
	}
	return parseOutcome(res)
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
		if v, err := strconv.ParseInt(m["current_sample"], 10, 64); err == nil {
			st.CurrentSample = v
		}
		if v, err := strconv.ParseFloat(m["previous_value"], 64); err == nil {
			st.PreviousValue = v
		}
		if v, err := strconv.ParseInt(m["previous_sequence"], 10, 64); err == nil {
			st.PreviousSequence = v
		}
		if v, err := strconv.ParseInt(m["previous_sample"], 10, 64); err == nil {
			st.PreviousSample = v
		}
		st.Exists = true
		out[code] = st
	}
	return out, nil
}
