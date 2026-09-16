// Package cache 提供判读中心 RuleCache / ProgramCache。
package cache

import (
	"sync"
	"time"

	"github.com/expr-lang/expr/vm"

	"sat-telemetry-eval/backend/internal/modules/judge/rule"
)

// RuleCache 进程内规则缓存（key = revisionID）。
type RuleCache struct {
	mu     sync.RWMutex
	items  map[int64]*rule.RevisionRecord
	expire map[int64]time.Time
	ttl    time.Duration
}

// NewRuleCache 构造。
func NewRuleCache(ttl time.Duration) *RuleCache {
	return &RuleCache{
		items:  make(map[int64]*rule.RevisionRecord),
		expire: make(map[int64]time.Time),
		ttl:    ttl,
	}
}

// Get 取规则。
func (c *RuleCache) Get(id int64) (*rule.RevisionRecord, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	r, ok := c.items[id]
	if !ok {
		return nil, false
	}
	if exp, ok2 := c.expire[id]; ok2 && time.Now().After(exp) {
		return nil, false
	}
	return r, true
}

// Set 写入。
func (c *RuleCache) Set(id int64, r *rule.RevisionRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[id] = r
	if c.ttl > 0 {
		c.expire[id] = time.Now().Add(c.ttl)
	}
}

// Invalidate 主动失效。
func (c *RuleCache) Invalidate(id int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, id)
	delete(c.expire, id)
}

// ProgramCache Program 缓存（key = checksum）。
type ProgramCache struct {
	mu      sync.RWMutex
	items   map[string]*vm.Program
	expire  map[string]time.Time
	ttl     time.Duration
	maxSize int
}

// NewProgramCache 构造。
func NewProgramCache(ttl time.Duration, maxSize int) *ProgramCache {
	if maxSize <= 0 {
		maxSize = 1024
	}
	return &ProgramCache{
		items:   make(map[string]*vm.Program),
		expire:  make(map[string]time.Time),
		ttl:     ttl,
		maxSize: maxSize,
	}
}

// Get 取得 Program。
func (c *ProgramCache) Get(checksum string) (*vm.Program, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	p, ok := c.items[checksum]
	if !ok {
		return nil, false
	}
	if exp, ok2 := c.expire[checksum]; ok2 && time.Now().After(exp) {
		return nil, false
	}
	return p, true
}

// Set 写入；超容量时按"最早到期"淘汰一格（简化版：直接清空旧）。
func (c *ProgramCache) Set(checksum string, p *vm.Program) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) >= c.maxSize {
		// 简化：清掉所有到期项
		now := time.Now()
		for k, exp := range c.expire {
			if now.After(exp) {
				delete(c.items, k)
				delete(c.expire, k)
			}
		}
		// 还超就直接清空一个最老的
		if len(c.items) >= c.maxSize {
			for k := range c.items {
				delete(c.items, k)
				delete(c.expire, k)
				break
			}
		}
	}
	c.items[checksum] = p
	if c.ttl > 0 {
		c.expire[checksum] = time.Now().Add(c.ttl)
	}
}
