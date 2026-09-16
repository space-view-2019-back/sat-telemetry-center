// Package index - redis_rule_index.go: Redis 倒排索引实现。
package index

import (
	"context"
	"errors"

	"github.com/redis/go-redis/v9"
)

// RuleIndex 倒排索引接口。
//
// 实现约束：使用 SADD / SREM / SMEMBERS 维护「参数 → 发布版本」集合。
// 多个设备索引和 ALL_DEVICES 索引会合并（去重），见 §32.2 FindRules。
type RuleIndex interface {
	// FindRules 查询 (tenantID, deviceID, parameterCode) 命中的所有 published revisionID。
	FindRules(ctx context.Context, tenantID, deviceID, code string) ([]int64, error)
	// Add 在精确 / 全设备索引中加入一条 (revisionID)。
	Add(ctx context.Context, tenantID, deviceID, code string, revisionID int64) error
	// Remove 在精确 / 全设备索引中移除一条 (revisionID)。
	Remove(ctx context.Context, tenantID, deviceID, code string, revisionID int64) error
	// SetActiveVersion 切换活动版本号（用于索引重建，文档 §46）。
	SetActiveVersion(ctx context.Context, version int) error
	// GetActiveVersion 读取活动版本号；不存在时返回 0。
	GetActiveVersion(ctx context.Context) (int, error)
	// Version 当前使用的索引版本。
	Version() int
}

// RedisRuleIndex 默认 Redis 实现。
type RedisRuleIndex struct {
	rdb     *redis.Client
	version int
}

// NewRedisRuleIndex 构造 RedisRuleIndex。
func NewRedisRuleIndex(rdb *redis.Client, version int) *RedisRuleIndex {
	return &RedisRuleIndex{rdb: rdb, version: version}
}

// Version 当前使用的索引版本。
func (i *RedisRuleIndex) Version() int { return i.version }

// FindRules 合并精确索引和全设备索引。
func (i *RedisRuleIndex) FindRules(ctx context.Context, tenantID, deviceID, code string) ([]int64, error) {
	if i.rdb == nil {
		return nil, nil
	}
	exactKey := RuleIndexKey(i.version, tenantID, deviceID, code)
	wildKey := RuleIndexKey(i.version, tenantID, WildcardDevice, code)
	pipe := i.rdb.Pipeline()
	exCmd := pipe.SMembers(ctx, exactKey)
	wdCmd := pipe.SMembers(ctx, wildKey)
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	seen := make(map[int64]struct{})
	out := make([]int64, 0, 8)
	for _, raw := range append(exCmd.Val(), wdCmd.Val()...) {
		v, err := parseInt64(raw)
		if err != nil {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out, nil
}

// Add 加入索引。
func (i *RedisRuleIndex) Add(ctx context.Context, tenantID, deviceID, code string, revisionID int64) error {
	if i.rdb == nil {
		return nil
	}
	keys := make([]string, 0, 2)
	if deviceID == WildcardDevice {
		keys = append(keys, RuleIndexKey(i.version, tenantID, WildcardDevice, code))
	} else {
		keys = append(keys, RuleIndexKey(i.version, tenantID, deviceID, code))
		// ALL_DEVICES 时同时也加入通配 key
		keys = append(keys, RuleIndexKey(i.version, tenantID, WildcardDevice, code))
	}
	return i.rdb.SAdd(ctx, keys[0], revisionID).Err()
}

// Remove 从索引中移除。
func (i *RedisRuleIndex) Remove(ctx context.Context, tenantID, deviceID, code string, revisionID int64) error {
	if i.rdb == nil {
		return nil
	}
	keys := []string{
		RuleIndexKey(i.version, tenantID, deviceID, code),
		RuleIndexKey(i.version, tenantID, WildcardDevice, code),
	}
	pipe := i.rdb.Pipeline()
	pipe.SRem(ctx, keys[0], revisionID)
	pipe.SRem(ctx, keys[1], revisionID)
	_, err := pipe.Exec(ctx)
	return err
}

// SetActiveVersion 原子切换。
func (i *RedisRuleIndex) SetActiveVersion(ctx context.Context, version int) error {
	if i.rdb == nil {
		i.version = version
		return nil
	}
	if err := i.rdb.Set(ctx, ActiveVersionKey, version, 0).Err(); err != nil {
		return err
	}
	i.version = version
	return nil
}

// GetActiveVersion 读取活动版本。
func (i *RedisRuleIndex) GetActiveVersion(ctx context.Context) (int, error) {
	if i.rdb == nil {
		return 0, nil
	}
	s, err := i.rdb.Get(ctx, ActiveVersionKey).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return 0, nil
		}
		return 0, err
	}
	return parseInt(s)
}

func parseInt(s string) (int, error) {
	v, err := parseInt64(s)
	return int(v), err
}

func parseInt64(s string) (int64, error) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("not int")
		}
		n = n*10 + int64(c-'0')
	}
	return n, nil
}
