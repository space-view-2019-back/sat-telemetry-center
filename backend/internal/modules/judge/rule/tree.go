// Package rule - tree.go: 条件树遍历 / 复制 / 折叠 / 顺序保留工具。
package rule

import (
	"fmt"
)

// Clone 深拷贝（用于规范化前的不变性）。
func (n *RuleNode) Clone() *RuleNode {
	if n == nil {
		return nil
	}
	out := &RuleNode{
		ID:       n.ID,
		Type:     n.Type,
		Negated:  n.Negated,
	}
	switch n.Type {
	case NodeTypeGroup:
		if n.Group != nil {
			children := make([]RuleNode, 0, len(n.Group.Children))
			for i := range n.Group.Children {
				children = append(children, *n.Group.Children[i].Clone())
			}
			out.Group = &GroupNode{
				Connector: n.Group.Connector,
				Children:  children,
			}
		}
	case NodeTypeCondition:
		if n.Condition != nil {
			c := *n.Condition
			if n.Condition.Params != nil {
				// 深拷贝 Params 命名空间。
				params := make(map[string]string, len(n.Condition.Params))
				for k, v := range n.Condition.Params {
					params[k] = v
				}
				c.Params = params
			}
			out.Condition = &c
		}
	}
	return out
}

// VisitFunc 返回 false 终止遍历。
type VisitFunc func(n *RuleNode) bool

// Walk 前序遍历；children 顺序保留（短路语义不能被打乱）。
func (n *RuleNode) Walk(fn VisitFunc) bool {
	if n == nil {
		return true
	}
	if !fn(n) {
		return false
	}
	if n.Type == NodeTypeGroup && n.Group != nil {
		for i := range n.Group.Children {
			if !n.Group.Children[i].Walk(fn) {
				return false
			}
		}
	}
	return true
}

// 限制项（与文档 §15.4 一致）
const (
	MaxTreeDepth        = 10
	MaxTreeNodes        = 200
	MaxGroupChildren    = 50
	MaxParameterCodeLen = 128
)

// CollectConditionNodes 按前序收集全部叶子条件节点。
//
// 用于判读失败时逐条件归因：把每个条件单独求一遍值，定位到底哪一条不满足。
// 返回的节点指针可直接交给 BuildSlotExpression / BuildReadableExpression。
func CollectConditionNodes(root *RuleNode) []*RuleNode {
	if root == nil {
		return nil
	}
	out := make([]*RuleNode, 0, root.NodeCount())
	root.Walk(func(n *RuleNode) bool {
		if n.Type == NodeTypeCondition && n.Condition != nil {
			out = append(out, n)
		}
		return true
	})
	return out
}

// CollectIDs 收集树中所有节点 ID（用于重复检测）。
func (n *RuleNode) CollectIDs() []string {
	var ids []string
	n.Walk(func(x *RuleNode) bool {
		ids = append(ids, x.ID)
		return true
	})
	return ids
}

// Depth 返回树深度（根 = 1）。
func (n *RuleNode) Depth() int {
	if n == nil {
		return 0
	}
	if n.Type != NodeTypeGroup || n.Group == nil {
		return 1
	}
	max := 0
	for i := range n.Group.Children {
		d := n.Group.Children[i].Depth()
		if d > max {
			max = d
		}
	}
	return 1 + max
}

// NodeCount 返回节点总数。
func (n *RuleNode) NodeCount() int {
	if n == nil {
		return 0
	}
	count := 1
	if n.Type == NodeTypeGroup && n.Group != nil {
		for i := range n.Group.Children {
			count += n.Group.Children[i].NodeCount()
		}
	}
	return count
}

// 字符串化错误工具（避免引入 fmt 仅为了 %w）。
type errStr string

func (e errStr) Error() string { return string(e) }

// 内部用。
func wrapErr(prefix string, inner error) error {
	if inner == nil {
		return errStr(prefix)
	}
	return fmt.Errorf("%s: %w", prefix, inner)
}
