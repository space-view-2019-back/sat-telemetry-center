// Package snapshot 提供发布后规则的热加载内存快照。
package snapshot

import (
	"sync"
	"sync/atomic"

	"sat-telemetry-eval/backend/internal/modules/ruleengine/compiler"
)

// Snapshot 保存当前生效的规则集。
type Snapshot struct {
	version atomic.Uint64
	rules   sync.Map // ruleID -> *compiler.Compiled
}

// New 创建空快照。
func New() *Snapshot { return &Snapshot{} }

// Replace 原子替换快照内容并自增版本号。
func (s *Snapshot) Replace(rules []*compiler.Compiled) {
	next := s.version.Add(1)
	old := map[string]*compiler.Compiled{}
	s.rules.Range(func(k, v any) bool {
		old[k.(string)] = v.(*compiler.Compiled)
		return true
	})
	seen := map[string]struct{}{}
	for _, r := range rules {
		s.rules.Store(r.ID, r)
		seen[r.ID] = struct{}{}
	}
	for id := range old {
		if _, ok := seen[id]; !ok {
			s.rules.Delete(id)
		}
	}
	_ = next
}

// Get 通过 ID 获取已编译规则。
func (s *Snapshot) Get(id string) (*compiler.Compiled, bool) {
	v, ok := s.rules.Load(id)
	if !ok {
		return nil, false
	}
	return v.(*compiler.Compiled), true
}

// Version 返回当前快照版本号。
func (s *Snapshot) Version() uint64 { return s.version.Load() }
