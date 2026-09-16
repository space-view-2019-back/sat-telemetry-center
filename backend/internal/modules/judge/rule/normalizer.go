// Package rule - normalizer.go: 条件树规范化（文档 §17）。
//
// 原则：
//   - 移除无关字段（保留 ID / Type / Negated / group / condition / Operator / Params）
//   - 校验并统一枚举大写
//   - 不重新排序 children（短路顺序属于表达式语义）
package rule

import (
	"strings"
)

// Normalize 规范化入口。返回新树（不修改输入）。
// 已假设通过 Validator 校验。
func Normalize(in *RuleNode) *NormalizedRuleTree {
	if in == nil {
		return nil
	}
	out := in.Clone()
	normalizeNode(out)
	return out
}

func normalizeNode(n *RuleNode) {
	switch n.Type {
	case NodeTypeGroup:
		if n.Group == nil {
			return
		}
		n.Group.Connector = GroupConnector(strings.ToUpper(string(n.Group.Connector)))
		// 递归子节点
		newChildren := make([]RuleNode, 0, len(n.Group.Children))
		for i := range n.Group.Children {
			child := n.Group.Children[i].Clone()
			normalizeNode(child)
			// 折叠：如果唯一子节点是 GROUP 且不取反，可直接拍平（保留短路顺序）
			if len(n.Group.Children) == 1 && !n.Negated && !child.Negated &&
				child.Type == NodeTypeGroup {
				newChildren = append(newChildren, child.Group.Children...)
			} else {
				newChildren = append(newChildren, *child)
			}
		}
		n.Group.Children = newChildren
	case NodeTypeCondition:
		if n.Condition == nil {
			return
		}
		c := n.Condition
		// 算子统一小写（与 exprhost 注册名对齐）。
		c.Operator = CompareOperator(strings.ToLower(string(c.Operator)))
		// Params 在 Normalize 阶段保留原值；具体数值校验在 Validator 完成。
	}
}
