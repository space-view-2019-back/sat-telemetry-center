// Package rule - expression.go: 表达式生成（文档 §19）。
//
// 输出两套表达式：
//   - readable_expression：自然语言风格，便于审计；
//   - slot_expression：Expr 编译输入，使用 C[i] 槽位（已删除 P[i]）。
//
// 生成器只接受已通过校验与规范化的树。
package rule

import (
	"fmt"
	"strconv"
	"strings"
)

// BuildReadableExpression 生成可读表达式。
func BuildReadableExpression(root *RuleNode) (string, error) {
	var sb strings.Builder
	if err := buildReadableNode(&sb, root, false); err != nil {
		return "", err
	}
	return sb.String(), nil
}

func buildReadableNode(sb *strings.Builder, n *RuleNode, parentNegated bool) error {
	negated := n.Negated != parentNegated
	switch n.Type {
	case NodeTypeGroup:
		if n.Group == nil {
			return fmt.Errorf("group node missing group")
		}
		if len(n.Group.Children) == 0 {
			return fmt.Errorf("group has no children")
		}
		if negated {
			sb.WriteString("!(")
		}
		joiner := " AND "
		if n.Group.Connector == ConnectorAny {
			joiner = " OR "
		}
		if n.Group.Connector != ConnectorAll && n.Group.Connector != ConnectorAny {
			return fmt.Errorf("invalid connector: %s", n.Group.Connector)
		}
		for i := range n.Group.Children {
			if i > 0 {
				sb.WriteString(joiner)
			}
			if err := buildReadableNode(sb, &n.Group.Children[i], negated); err != nil {
				return err
			}
		}
		if negated {
			sb.WriteString(")")
		}
	case NodeTypeCondition:
		if n.Condition == nil {
			return fmt.Errorf("condition node missing condition")
		}
		c := n.Condition
		left := fmt.Sprintf("current(%s)", c.Left.ParameterCode)
		expr, err := renderReadable(string(c.Operator), left, c.Params)
		if err != nil {
			return err
		}
		if negated {
			sb.WriteString("!")
		}
		sb.WriteString(expr)
	default:
		return fmt.Errorf("invalid node type: %s", n.Type)
	}
	return nil
}

// renderReadable 把单个条件渲染成可读表达式，如 mod_add(current(X), step=2, lo=0, hi=10)。
func renderReadable(fn, left string, params map[string]string) (string, error) {
	switch CompareOperator(fn) {
	case OperatorModAdd:
		return fmt.Sprintf("mod_add(%s, step=%s, lo=%s, hi=%s)",
			left, params["v01"], params["v02"], params["v03"]), nil
	case OperatorInRange:
		return fmt.Sprintf("in_range(%s, lo=%s, hi=%s)",
			left, params["v01"], params["v02"]), nil
	case OperatorOutOfRange:
		return fmt.Sprintf("out_of_range(%s, lo=%s, hi=%s)",
			left, params["v01"], params["v02"]), nil
	case OperatorGte:
		return fmt.Sprintf("gte(%s, %s)", left, params["v01"]), nil
	case OperatorLte:
		return fmt.Sprintf("lte(%s, %s)", left, params["v01"]), nil
	case OperatorInValues:
		return fmt.Sprintf("in_values(%s, [%s])", left, params["v01"]), nil
	case OperatorNotInValues:
		return fmt.Sprintf("not_in_values(%s, [%s])", left, params["v01"]), nil
	case OperatorIncreasing:
		return fmt.Sprintf("increasing(%s)", left), nil
	case OperatorDecreasing:
		return fmt.Sprintf("decreasing(%s)", left), nil
	case OperatorUpdate:
		return fmt.Sprintf("update(%s)", left), nil
	case OperatorSkipUpdate:
		return fmt.Sprintf("skip_update(%s)", left), nil
	default:
		return "", fmt.Errorf("unsupported operator: %s", fn)
	}
}

// BuildSlotExpression 生成 Expr 可编译的固定槽位表达式。
//
// 槽位下标通过 slotLookup 解析：parameterCode → index（仅 current 槽位）。
func BuildSlotExpression(root *RuleNode, slotLookup func(string) (int, bool)) (string, error) {
	var sb strings.Builder
	if err := buildSlotNode(&sb, root, false, slotLookup); err != nil {
		return "", err
	}
	return sb.String(), nil
}

func buildSlotNode(sb *strings.Builder, n *RuleNode, parentNegated bool, lookup func(string) (int, bool)) error {
	negated := n.Negated != parentNegated
	switch n.Type {
	case NodeTypeGroup:
		if n.Group == nil {
			return fmt.Errorf("group node missing group")
		}
		if len(n.Group.Children) == 0 {
			return fmt.Errorf("group has no children")
		}
		// 嵌套组必须加括号（与文档 §19.2）
		needParen := n.Group.Children[0].Type == NodeTypeGroup || negated
		if needParen {
			sb.WriteString("(")
		}
		if negated {
			sb.WriteString("!(")
		}
		joiner := " && "
		if n.Group.Connector == ConnectorAny {
			joiner = " || "
		}
		for i := range n.Group.Children {
			if i > 0 {
				sb.WriteString(joiner)
			}
			if err := buildSlotNode(sb, &n.Group.Children[i], negated, lookup); err != nil {
				return err
			}
		}
		if negated {
			sb.WriteString(")")
		}
		if needParen {
			sb.WriteString(")")
		}
	case NodeTypeCondition:
		if n.Condition == nil {
			return fmt.Errorf("condition node missing condition")
		}
		c := n.Condition
		idx, ok := lookup(c.Left.ParameterCode)
		if !ok {
			return fmt.Errorf("slot not found for %s", c.Left.ParameterCode)
		}
		left := fmt.Sprintf("C[%d]", idx)

		call, err := renderSlotCall(string(c.Operator), left, c.Params)
		if err != nil {
			return err
		}
		expr := call
		if negated {
			sb.WriteString("!(")
			sb.WriteString(expr)
			sb.WriteString(")")
		} else {
			sb.WriteString(expr)
		}
	default:
		return fmt.Errorf("invalid node type: %s", n.Type)
	}
	return nil
}

// renderSlotCall 把单个条件渲染成可编译的 Expr 函数调用。
//
// 参数顺序由 exprhost/functions.go 注册的签名决定，详见 options.go。
func renderSlotCall(fn, left string, params map[string]string) (string, error) {
	switch CompareOperator(fn) {
	case OperatorModAdd:
		// 签名：mod_add(value, step, lo, hi)
		return fmt.Sprintf("mod_add(%s, %s, %s, %s)",
			left, params["v01"], params["v02"], params["v03"]), nil
	case OperatorInRange:
		return fmt.Sprintf("in_range(%s, %s, %s)",
			left, params["v01"], params["v02"]), nil
	case OperatorOutOfRange:
		return fmt.Sprintf("out_of_range(%s, %s, %s)",
			left, params["v01"], params["v02"]), nil
	case OperatorGte:
		return fmt.Sprintf("gte(%s, %s)", left, params["v01"]), nil
	case OperatorLte:
		return fmt.Sprintf("lte(%s, %s)", left, params["v01"]), nil
	case OperatorInValues:
		return fmt.Sprintf("in_values(%s, %q)", left, params["v01"]), nil
	case OperatorNotInValues:
		return fmt.Sprintf("not_in_values(%s, %q)", left, params["v01"]), nil
	case OperatorIncreasing:
		return fmt.Sprintf("increasing(%s)", left), nil
	case OperatorDecreasing:
		return fmt.Sprintf("decreasing(%s)", left), nil
	case OperatorUpdate:
		return fmt.Sprintf("update(%s)", left), nil
	case OperatorSkipUpdate:
		return fmt.Sprintf("skip_update(%s)", left), nil
	default:
		return "", fmt.Errorf("unsupported operator: %s", fn)
	}
}

func floatOrZero(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// formatFloat 把 float64 序列化为 JSON number 字面量（无 'f' 后缀，避免 go 默认格式）。
func formatFloat(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}