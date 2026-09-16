// Package rule - slot.go: 固定槽位分配（文档 §8）。
//
// 槽位按 parameterCode 字典序排序；同一依赖集合的槽位映射稳定，
// 与条件树节点顺序 / 数据库自增 ID 无关。
//
// 新结构（2026-08 重构）：仅保留 current 槽位。
package rule

// AssignSlots 把 Dependency 映射为 SlotMapping（仅 current）。
func AssignSlots(dep Dependency) SlotMapping {
	m := SlotMapping{}
	for i, code := range dep.CurrentCodes {
		m.CurrentSlots = append(m.CurrentSlots, SlotDef{SlotIndex: i, ParameterCode: code})
	}
	return m
}

// SlotCodeMap 返回 code → slotIndex 的快速查找表。
func SlotCodeMap(s SlotMapping) map[string]int {
	out := make(map[string]int, len(s.CurrentSlots))
	for _, d := range s.CurrentSlots {
		out[d.ParameterCode] = d.SlotIndex
	}
	return out
}
