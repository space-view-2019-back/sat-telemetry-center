// Package rule - validator.go: 条件树结构与数值校验（文档 §15）。
package rule

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Validator 校验器。
type Validator struct {
	MaxDepth        int
	MaxNodes        int
	MaxGroupKids    int
	MaxCodeLen      int
	// 已知参数编码集合（来自 b_param + 仅用于发布校验，避免循环依赖）
	KnownCodes      map[string]struct{}
}

// NewValidator 构造带默认上限的校验器。
func NewValidator(knownCodes map[string]struct{}) *Validator {
	return &Validator{
		MaxDepth:     MaxTreeDepth,
		MaxNodes:     MaxTreeNodes,
		MaxGroupKids: MaxGroupChildren,
		MaxCodeLen:   MaxParameterCodeLen,
		KnownCodes:   knownCodes,
	}
}

// ValidateErrors 错误聚合（每条独立，便于前端按行定位）。
type ValidateErrors struct {
	Errors []string
}

// Error 满足 error 接口。
func (v *ValidateErrors) Error() string {
	if v == nil || len(v.Errors) == 0 {
		return ""
	}
	return strings.Join(v.Errors, "; ")
}

// HasErrors 是否包含错误。
func (v *ValidateErrors) HasErrors() bool { return v != nil && len(v.Errors) > 0 }

// add 追加错误。
func (v *ValidateErrors) add(format string, args ...any) {
	v.Errors = append(v.Errors, fmt.Sprintf(format, args...))
}

// Validate 走完整树校验；返回 nil 表示通过。
func (v *Validator) Validate(root *RuleNode) error {
	if root == nil {
		return &ValidateErrors{Errors: []string{"规则树为空"}}
	}
	ve := &ValidateErrors{}
	v.validateNode(root, ve, 0)
	if ve.HasErrors() {
		return ve
	}
	return nil
}

func (v *Validator) validateNode(n *RuleNode, ve *ValidateErrors, depth int) {
	if n == nil {
		ve.add("存在空节点")
		return
	}
	if depth > v.MaxDepth {
		ve.add("规则树深度超过 %d", v.MaxDepth)
		return
	}
	if n.ID == "" {
		ve.add("节点缺少 id")
	}
	// 防御性：大小写不敏感；正常情况由 Normalize 统一大写。
	upper := NodeType(strings.ToUpper(string(n.Type)))
	switch upper {
	case NodeTypeGroup:
		n.Type = upper // 顺手把 tree 上写的小写改回大写
		v.validateGroup(n, ve, depth)
	case NodeTypeCondition:
		n.Type = upper
		v.validateCondition(n, ve)
	default:
		ve.add("节点 id=%s 类型不合法: %s", n.ID, n.Type)
	}
}

func (v *Validator) validateGroup(n *RuleNode, ve *ValidateErrors, depth int) {
	if n.Group == nil {
		ve.add("GROUP 节点 id=%s 缺少 group", n.ID)
		return
	}
	switch n.Group.Connector {
	case ConnectorAll, ConnectorAny:
	default:
		ve.add("GROUP id=%s 连接词不合法: %s", n.ID, n.Group.Connector)
	}
	if len(n.Group.Children) == 0 {
		ve.add("GROUP id=%s 子节点不能为空", n.ID)
	}
	if len(n.Group.Children) > v.MaxGroupKids {
		ve.add("GROUP id=%s 子节点数 %d 超过上限 %d", n.ID, len(n.Group.Children), v.MaxGroupKids)
	}
	if n.NodeCount() > v.MaxNodes {
		ve.add("规则树总节点数超过 %d", v.MaxNodes)
	}
	for i := range n.Group.Children {
		v.validateNode(&n.Group.Children[i], ve, depth+1)
	}
}

func (v *Validator) validateCondition(n *RuleNode, ve *ValidateErrors) {
	c := n.Condition
	if c == nil {
		ve.add("CONDITION id=%s 缺少 condition", n.ID)
		return
	}
	// 左操作数：只校验 parameterCode（AccessType 已删除，UI 固定当前值）。
	if !v.validLeft(c.Left) {
		ve.add("CONDITION id=%s 左操作数不合法", n.ID)
	}
	if !v.validOperator(c.Operator) {
		ve.add("CONDITION id=%s 操作符不合法: %s", n.ID, c.Operator)
	}
	if v.KnownCodes != nil {
		if _, ok := v.KnownCodes[c.Left.ParameterCode]; !ok {
			ve.add("CONDITION id=%s 参数 %s 不在白名单内", n.ID, c.Left.ParameterCode)
		}
	}

	// 算子入参校验。
	switch c.Operator {
	case OperatorModAdd:
		step, ok := requireFinite(ve, n, c, "v01", "步长")
		if !ok {
			return
		}
		if step <= 0 {
			ve.add("CONDITION id=%s 步长必须 > 0", n.ID)
		}
		lo, okLo := requireFinite(ve, n, c, "v02", "下限")
		hi, okHi := requireFinite(ve, n, c, "v03", "上限")
		if !okLo || !okHi {
			return
		}
		if lo > hi {
			ve.add("CONDITION id=%s 范围下限不能大于上限", n.ID)
		}
	case OperatorInRange, OperatorOutOfRange:
		lo, okLo := requireFinite(ve, n, c, "v01", "下限")
		hi, okHi := requireFinite(ve, n, c, "v02", "上限")
		if !okLo || !okHi {
			return
		}
		if lo > hi {
			ve.add("CONDITION id=%s 范围下限不能大于上限", n.ID)
		}
	case OperatorGte, OperatorLte:
		if !hasKey(c, "v01") {
			ve.add("CONDITION id=%s %s 必须提供设定值 v01", n.ID, c.Operator)
		} else if !isFiniteStr(c.Params["v01"]) {
			ve.add("CONDITION id=%s v01 必须是有限数值", n.ID)
		}
	case OperatorInValues, OperatorNotInValues:
		raw := strings.TrimSpace(getOrEmpty(c, "v01"))
		if raw == "" {
			ve.add("CONDITION id=%s %s 必须提供设定值 v01", n.ID, c.Operator)
			return
		}
		parts := strings.Split(raw, ",")
		good := 0
		for _, p := range parts {
			t := strings.TrimSpace(p)
			if t == "" {
				continue
			}
			f, err := strconv.ParseFloat(t, 64)
			if err != nil || !isFinite(f) {
				ve.add("CONDITION id=%s v01 含非法数值: %q", n.ID, t)
				continue
			}
			good++
		}
		if good == 0 {
			ve.add("CONDITION id=%s v01 至少需要含一个合法数值", n.ID)
		}
	case OperatorIncreasing, OperatorDecreasing, OperatorUpdate, OperatorSkipUpdate:
		// 无入参；忽略 params。
	}
}

func (v *Validator) validLeft(o ParameterOperand) bool {
	if o.ParameterCode == "" {
		return false
	}
	if len(o.ParameterCode) > v.MaxCodeLen {
		return false
	}
	return true
}

func (v *Validator) validOperator(op CompareOperator) bool {
	switch op {
	case OperatorModAdd, OperatorInRange, OperatorOutOfRange,
		OperatorGte, OperatorLte,
		OperatorInValues, OperatorNotInValues,
		OperatorIncreasing, OperatorDecreasing,
		OperatorUpdate, OperatorSkipUpdate:
		return true
	}
	return false
}

func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

func isFiniteStr(s string) bool {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return false
	}
	return isFinite(f)
}

// requireFinite 读取 c.Params[key] 并按有限数值校验；缺失或非法时记一条错误并返回 (0, false)。
func requireFinite(ve *ValidateErrors, n *RuleNode, c *ConditionNode, key, label string) (float64, bool) {
	if !hasKey(c, key) {
		ve.add("CONDITION id=%s %s 必须提供 %s", n.ID, c.Operator, label)
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(c.Params[key]), 64)
	if err != nil || !isFinite(f) {
		ve.add("CONDITION id=%s %s %s 必须是有限数值", n.ID, c.Operator, label)
		return 0, false
	}
	return f, true
}

func hasKey(c *ConditionNode, key string) bool {
	if c.Params == nil {
		return false
	}
	v, ok := c.Params[key]
	if !ok {
		return false
	}
	return strings.TrimSpace(v) != ""
}

func getOrEmpty(c *ConditionNode, key string) string {
	if c.Params == nil {
		return ""
	}
	return c.Params[key]
}

// 内部便捷错误。
var errEmptyTree = errors.New("规则树为空")
