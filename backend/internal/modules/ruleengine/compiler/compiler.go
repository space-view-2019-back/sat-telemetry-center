// Package compiler 负责将规则定义编译为可执行结构。
package compiler

import (
	"fmt"
	"time"

	"sat-telemetry-eval/backend/internal/modules/ruleengine/algorithm"
)

// Rule 单条规则的定义。
type Rule struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Algorithm string         `json:"algorithm"`
	Params    map[string]any `json:"params"`
	Threshold OutputBound    `json:"threshold"`
	Enabled   bool           `json:"enabled"`
}

// OutputBound 判定阈值上下界。
type OutputBound struct {
	Warn float64 `json:"warn"`
	Fail float64 `json:"fail"`
}

// Compiled 已编译的规则，附带算法引用。
type Compiled struct {
	Rule
	Algo algorithm.Algorithm
	// CompiledAt 编译时间，用于热更新对比。
	CompiledAt time.Time
}

// Compiler 编译入口。
type Compiler struct {
	reg *algorithm.Registry
}

// New 构造编译器。
func New(reg *algorithm.Registry) *Compiler {
	return &Compiler{reg: reg}
}

// Compile 校验并编译一条规则。
func (c *Compiler) Compile(r Rule) (*Compiled, error) {
	if r.Algorithm == "" {
		return nil, fmt.Errorf("algorithm is required")
	}
	a, ok := c.reg.Get(r.Algorithm)
	if !ok {
		return nil, fmt.Errorf("unknown algorithm: %s", r.Algorithm)
	}
	return &Compiled{Rule: r, Algo: a, CompiledAt: time.Now()}, nil
}
