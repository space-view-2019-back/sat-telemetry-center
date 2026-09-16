// Package rule - compiler.go: 把 RuleDefinition 一站式编译成 CompileArtifact + 可编译 Program。
package rule

import (
	"encoding/json"
	"fmt"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"

	"sat-telemetry-eval/backend/internal/modules/judge/exprhost"
)

// Compiler 把定义编译为可执行 Program。
type Compiler struct {
	exprVersion               string
	compilerVersion           string
	hostRegistryVersion       string
	normalizationPolicyVersion string
}

// NewCompiler 构造编译器（版本号从 exprhost 拉取，避免字符串漂移）。
func NewCompiler() *Compiler {
	return &Compiler{
		exprVersion:               exprhost.ExprVersion,
		compilerVersion:           exprhost.CompilerVersion,
		hostRegistryVersion:       exprhost.HostRegistryVersion,
		normalizationPolicyVersion: exprhost.NormalizationPolicyVersion,
	}
}

// Versions 返回各版本号（用于落库）。
func (c *Compiler) Versions() (string, string, string, string) {
	return c.exprVersion, c.compilerVersion, c.hostRegistryVersion, c.normalizationPolicyVersion
}

// ValidateAndCompile 校验 + 规范化 + 编译。
//
// validator 为 nil 时跳过参数白名单校验（草稿场景）。
func (c *Compiler) ValidateAndCompile(def RuleDefinition, validator *Validator) (*CompileArtifact, *vm.Program, error) {
	if def.RuleTree == nil {
		return nil, nil, fmt.Errorf("ruleTree is required")
	}
	if validator != nil {
		if err := validator.Validate(def.RuleTree); err != nil {
			return nil, nil, err
		}
	}
	// 缺失数据策略
	if def.MissingDataPolicy == "" {
		def.MissingDataPolicy = "ON_ACCESS"
	}
	if def.MissingDataPolicy != "ON_ACCESS" && def.MissingDataPolicy != "REQUIRE_ALL" {
		return nil, nil, fmt.Errorf("missingDataPolicy must be ON_ACCESS or REQUIRE_ALL")
	}

	normalized := Normalize(def.RuleTree)
	rawTreeJSON, _ := json.Marshal(def.RuleTree)
	normTreeJSON, _ := json.Marshal(normalized)

	dep := Dependency{}
	CollectRequirement(*normalized, &dep)
	SortAndDedupe(&dep)
	_ = dep // 序列化在下面</mm:think>

	slots := AssignSlots(dep)
	slotsJSON, _ := json.Marshal(slots)

	readable, err := BuildReadableExpression(normalized)
	if err != nil {
		return nil, nil, fmt.Errorf("build readable: %w", err)
	}
	lookup := func(code string) (int, bool) {
		for _, d := range slots.CurrentSlots {
			if d.ParameterCode == code {
				return d.SlotIndex, true
			}
		}
		return 0, false
	}
	slotExpr, err := BuildSlotExpression(normalized, lookup)
	if err != nil {
		return nil, nil, fmt.Errorf("build slot: %w", err)
	}

	checksum := ComputeChecksum(ChecksumInput{
		NormalizedTreeJSON:         string(normTreeJSON),
		SlotExpression:             slotExpr,
		SlotMappingJSON:            string(slotsJSON),
		MissingDataPolicy:          def.MissingDataPolicy,
		EngineType:                 "EXPR",
		ExprVersion:                c.exprVersion,
		CompilerVersion:            c.compilerVersion,
		HostRegistryVersion:        c.hostRegistryVersion,
		NormalizationPolicyVersion: c.normalizationPolicyVersion,
	})

	program, err := expr.Compile(slotExpr, exprhost.JudgeExprOptions()...)
	if err != nil {
		return nil, nil, fmt.Errorf("compile expr: %w", err)
	}

	artifact := &CompileArtifact{
		NormalizedTree:     normalized,
		ReadableExpression: readable,
		SlotExpression:     slotExpr,
		Dependency:         dep,
		SlotMapping:        slots,
		Checksum:           checksum,
		ValidationWarnings: nil,
	}
	// tree json 仅供日志/审计
	_ = rawTreeJSON
	return artifact, program, nil
}
