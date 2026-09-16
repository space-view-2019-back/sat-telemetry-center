// Package rule - dependency.go: 依赖提取（文档 §18）。
package rule

import "sort"

// CollectRequirement 递归提取 current 依赖（不排序，去重由调用方负责）。
//
// 新结构（2026-08 重构）：UI 已固定"当前值"，删除 previous 槽位；
// Dependency 仅含 CurrentCodes。
func CollectRequirement(node RuleNode, result *Dependency) {
	switch node.Type {
	case NodeTypeGroup:
		if node.Group == nil {
			return
		}
		for i := range node.Group.Children {
			CollectRequirement(node.Group.Children[i], result)
		}
	case NodeTypeCondition:
		if node.Condition == nil {
			return
		}
		c := node.Condition
		addDep(result, c.Left.ParameterCode)
	}
}

func addDep(d *Dependency, code string) {
	if code == "" {
		return
	}
	for _, x := range d.CurrentCodes {
		if x == code {
			return
		}
	}
	d.CurrentCodes = append(d.CurrentCodes, code)
}

// SortAndDedupe 对依赖数组去重并按字典序排序。
func SortAndDedupe(d *Dependency) {
	d.CurrentCodes = dedupSort(d.CurrentCodes)
}

func dedupSort(in []string) []string {
	if len(in) == 0 {
		return in
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
