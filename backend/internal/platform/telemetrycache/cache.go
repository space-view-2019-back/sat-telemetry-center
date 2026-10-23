package telemetrycache

import (
	"strconv"
	"strings"
	"sync"
)

// Cache 最新遥测工程值缓存（Redis TM_PARAM 写入，每日报告判读/展示读取）
type Cache struct {
	mu     sync.RWMutex
	values map[string]string // paramCode -> 工程值展示字符串
}

// Default 全局默认缓存
var Default = &Cache{values: make(map[string]string)}

// Set 写入参数最新工程值
func (c *Cache) Set(paramCode, value string) {
	paramCode = strings.TrimSpace(paramCode)
	value = strings.TrimSpace(value)
	if paramCode == "" || value == "" {
		return
	}
	c.mu.Lock()
	c.values[paramCode] = value
	c.mu.Unlock()
}

// Get 读取参数最新工程值
func (c *Cache) Get(paramCode string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.values[strings.TrimSpace(paramCode)]
	return v, ok
}

// GetFloat 读取参数最新工程值（浮点）
func (c *Cache) GetFloat(paramCode string) (float64, bool) {
	s, ok := c.Get(paramCode)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// HasData 是否已有缓存数据
func (c *Cache) HasData() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.values) > 0
}

// Provider 适配 ruleengine.TelemetryFactsProvider
type Provider struct {
	Cache *Cache
}

func (p *Provider) HasTelemetry() bool {
	if p == nil || p.Cache == nil {
		return false
	}
	return p.Cache.HasData()
}

func (p *Provider) GetEngValue(paraCode string) (float64, bool) {
	if p == nil || p.Cache == nil {
		return 0, false
	}
	return p.Cache.GetFloat(paraCode)
}

func (p *Provider) GetSeries(paraCode string) []float64 {
	if v, ok := p.GetEngValue(paraCode); ok {
		return []float64{v}
	}
	return nil
}
