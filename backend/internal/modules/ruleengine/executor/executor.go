// Package executor 提供单条规则与多规则编排的执行能力。
package executor

import (
	"context"
	"fmt"

	"sat-telemetry-eval/backend/internal/modules/ruleengine/algorithm"
	"sat-telemetry-eval/backend/internal/modules/ruleengine/compiler"
)

// Result 规则执行结果。
type Result struct {
	RuleID  string             `json:"rule_id"`
	Output  algorithm.Output   `json:"output"`
	Latency int64              `json:"latency_ms"`
}

// Executor 执行已编译规则。
type Executor struct{}

// New 创建执行器。
func New() *Executor { return &Executor{} }

// Run 执行单条规则。
func (e *Executor) Run(ctx context.Context, c *compiler.Compiled, in algorithm.Input) (Result, error) {
	if c == nil {
		return Result{}, fmt.Errorf("compiled rule is nil")
	}
	out, err := c.Algo.Run(ctx, in)
	if err != nil {
		return Result{}, err
	}
	return Result{RuleID: c.ID, Output: out}, nil
}
