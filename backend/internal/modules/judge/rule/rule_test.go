package rule_test

import (
	"strings"
	"testing"

	"sat-telemetry-eval/backend/internal/modules/judge/exprhost"
	"sat-telemetry-eval/backend/internal/modules/judge/rule"
)

func mkGroup(connector rule.GroupConnector, children ...*rule.RuleNode) *rule.RuleNode {
	cs := make([]rule.RuleNode, 0, len(children))
	for _, c := range children {
		cs = append(cs, *c)
	}
	return &rule.RuleNode{
		ID:   "root",
		Type: rule.NodeTypeGroup,
		Group: &rule.GroupNode{Connector: connector, Children: cs},
	}
}

// mkCondition 通用算子测试条件构造器。
func mkCondition(code string, op rule.CompareOperator, params map[string]string) *rule.RuleNode {
	return &rule.RuleNode{
		ID:   "c-" + code,
		Type: rule.NodeTypeCondition,
		Condition: &rule.ConditionNode{
			Left:     rule.ParameterOperand{ParameterCode: code},
			Operator: op,
			Params:   params,
		},
	}
}

func TestValidator_RejectsBadNode(t *testing.T) {
	v := rule.NewValidator(map[string]struct{}{"TEMP001": {}})
	err := v.Validate(&rule.RuleNode{ID: "x", Type: "BAD"})
	if err == nil {
		t.Fatal("expected error for bad node type")
	}
}

func TestValidator_AcceptsGte(t *testing.T) {
	v := rule.NewValidator(map[string]struct{}{"TEMP001": {}})
	err := v.Validate(mkGroup(rule.ConnectorAny,
		mkCondition("TEMP001", rule.OperatorGte, map[string]string{"v01": "80"}),
	))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidator_RejectsGteMissingV01(t *testing.T) {
	v := rule.NewValidator(map[string]struct{}{"TEMP001": {}})
	err := v.Validate(mkGroup(rule.ConnectorAny,
		mkCondition("TEMP001", rule.OperatorGte, nil),
	))
	if err == nil {
		t.Fatal("expected validation error for missing v01")
	}
}

func TestValidator_RejectsModAddBadStep(t *testing.T) {
	v := rule.NewValidator(map[string]struct{}{"TEMP001": {}})
	err := v.Validate(mkGroup(rule.ConnectorAny,
		mkCondition("TEMP001", rule.OperatorModAdd, map[string]string{
			"v01": "0", "v02": "0", "v03": "10",
		}),
	))
	if err == nil {
		t.Fatal("expected validation error for step=0")
	}
}

func TestNormalize_PreservesOrder(t *testing.T) {
	g := mkGroup(rule.ConnectorAll,
		mkCondition("TEMP001", rule.OperatorGte, map[string]string{"v01": "1"}),
		mkCondition("TEMP003", rule.OperatorGte, map[string]string{"v01": "3"}),
		mkCondition("TEMP002", rule.OperatorGte, map[string]string{"v01": "2"}),
	)
	norm := rule.Normalize(g)
	if norm.Group.Children[0].Condition.Left.ParameterCode != "TEMP001" ||
		norm.Group.Children[1].Condition.Left.ParameterCode != "TEMP003" ||
		norm.Group.Children[2].Condition.Left.ParameterCode != "TEMP002" {
		t.Fatal("normalize changed child order")
	}
}

func TestDependency_SortedByCode(t *testing.T) {
	g := mkGroup(rule.ConnectorAll,
		mkCondition("TEMP003", rule.OperatorGte, map[string]string{"v01": "3"}),
		mkCondition("TEMP001", rule.OperatorGte, map[string]string{"v01": "1"}),
		mkCondition("TEMP002", rule.OperatorGte, map[string]string{"v01": "2"}),
	)
	dep := rule.Dependency{}
	rule.CollectRequirement(*g, &dep)
	rule.SortAndDedupe(&dep)
	if got := dep.CurrentCodes; len(got) != 3 || got[0] != "TEMP001" || got[1] != "TEMP002" || got[2] != "TEMP003" {
		t.Fatalf("deps not sorted: %+v", got)
	}
}

func TestSlotMapping_StableOrder(t *testing.T) {
	dep := rule.Dependency{CurrentCodes: []string{"TEMP001", "TEMP002", "TEMP003"}}
	s := rule.AssignSlots(dep)
	if s.CurrentSlots[0].SlotIndex != 0 || s.CurrentSlots[0].ParameterCode != "TEMP001" {
		t.Fatalf("slot 0 wrong: %+v", s.CurrentSlots[0])
	}
	if s.CurrentSlots[2].SlotIndex != 2 || s.CurrentSlots[2].ParameterCode != "TEMP003" {
		t.Fatalf("slot 2 wrong: %+v", s.CurrentSlots[2])
	}
}

func TestChecksum_Deterministic(t *testing.T) {
	in := rule.ChecksumInput{
		NormalizedTreeJSON:         `{"id":"r","type":"GROUP","group":{"connector":"ALL","children":[]}}`,
		SlotExpression:             "true",
		SlotMappingJSON:            `{"currentSlots":[]}`,
		MissingDataPolicy:          "ON_ACCESS",
		EngineType:                 "EXPR",
		ExprVersion:                "v1",
		CompilerVersion:            "v2",
		HostRegistryVersion:        "v2",
		NormalizationPolicyVersion: "v2",
	}
	a := rule.ComputeChecksum(in)
	b := rule.ComputeChecksum(in)
	if a != b {
		t.Fatalf("checksum not deterministic: %s vs %s", a, b)
	}
}

func TestCompiler_GeneratesSlotExpr(t *testing.T) {
	g := mkGroup(rule.ConnectorAny,
		mkCondition("TEMP001", rule.OperatorGte, map[string]string{"v01": "10"}),
		mkGroup(rule.ConnectorAll,
			mkCondition("TEMP003", rule.OperatorGte, map[string]string{"v01": "1"}),
			mkCondition("TEMP002", rule.OperatorGte, map[string]string{"v01": "2"}),
		),
	)
	def := rule.RuleDefinition{
		RuleCode:          "R1",
		RuleName:          "R1",
		MissingDataPolicy: "ON_ACCESS",
		RuleTree:          g,
	}
	c := rule.NewCompiler()
	art, prog, err := c.ValidateAndCompile(def, rule.NewValidator(map[string]struct{}{
		"TEMP001": {}, "TEMP002": {}, "TEMP003": {},
	}))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !strings.Contains(art.SlotExpression, "C[0]") ||
		!strings.Contains(art.SlotExpression, "C[1]") ||
		!strings.Contains(art.SlotExpression, "C[2]") {
		t.Fatalf("expected fixed slots, got %s", art.SlotExpression)
	}
	if !strings.Contains(art.SlotExpression, "gte") {
		t.Fatalf("expected gte function, got %s", art.SlotExpression)
	}
	if prog == nil {
		t.Fatal("program nil")
	}
}

func TestCompiler_RejectsBadConstant(t *testing.T) {
	cond := &rule.RuleNode{
		ID:   "c1",
		Type: rule.NodeTypeCondition,
		Condition: &rule.ConditionNode{
			Left:     rule.ParameterOperand{ParameterCode: "TEMP001"},
			Operator: rule.OperatorGte,
			Params:   nil, // 缺 v01
		},
	}
	v := rule.NewValidator(map[string]struct{}{"TEMP001": {}})
	if err := v.Validate(cond); err == nil {
		t.Fatal("expected validation error for missing v01")
	}
}

func TestExprVersion_Stable(t *testing.T) {
	if exprhost.ExprVersion == "" ||
		exprhost.HostRegistryVersion == "" ||
		exprhost.CompilerVersion == "" {
		t.Fatal("exprhost versions should be non-empty")
	}
	// 2026-08 重构后三个版本均为 v2
	if exprhost.CompilerVersion != "v2" ||
		exprhost.HostRegistryVersion != "v2" ||
		exprhost.NormalizationPolicyVersion != "v2" {
		t.Fatalf("expected v2 versions, got CompilerVersion=%s HostRegistryVersion=%s NormalizationPolicyVersion=%s",
			exprhost.CompilerVersion,
			exprhost.HostRegistryVersion,
			exprhost.NormalizationPolicyVersion)
	}
}