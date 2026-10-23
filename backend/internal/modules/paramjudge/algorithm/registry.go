package algorithm

import (
	"fmt"
	"sync"
)

// Registry 算法注册表
type Registry struct {
	mu        sync.RWMutex
	executors map[AlgorithmCode]AlgorithmExecutor
}

// NewRegistry 创建算法注册表
func NewRegistry() *Registry {
	return &Registry{
		executors: make(map[AlgorithmCode]AlgorithmExecutor),
	}
}

// Register 注册算法执行器
func (r *Registry) Register(executor AlgorithmExecutor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.executors[executor.Code()] = executor
}

// Get 获取算法执行器
func (r *Registry) Get(code AlgorithmCode) (AlgorithmExecutor, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	executor, ok := r.executors[code]
	if !ok {
		return nil, fmt.Errorf("algorithm executor not found: %s", code)
	}
	return executor, nil
}

// GetAll 获取所有已注册的算法执行器
func (r *Registry) GetAll() map[AlgorithmCode]AlgorithmExecutor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make(map[AlgorithmCode]AlgorithmExecutor, len(r.executors))
	for k, v := range r.executors {
		result[k] = v
	}
	return result
}

// GetAllDefinitions 获取所有算法定义
func (r *Registry) GetAllDefinitions() []AlgorithmDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	defs := make([]AlgorithmDefinition, 0, len(r.executors))
	for _, executor := range r.executors {
		defs = append(defs, executor.Definition())
	}
	return defs
}

// ValidateAll 验证所有24个标准算法是否已注册
func (r *Registry) ValidateAll() error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, code := range AllAlgorithmCodes {
		if _, ok := r.executors[code]; !ok {
			return fmt.Errorf("missing algorithm executor: %s", code)
		}
	}
	return nil
}
