// Package index 提供判读中心 Redis 倒排索引（参数编码 → 发布版本）。
package index

import "strconv"

// RuleIndexKey 构造规则索引 Key。
//
// 文档 §32.1：
//   judge:rule-index:v{version}:{tenantId}:{deviceId}:{parameterCode}
//   judge:rule-index:v{version}:{tenantId}:*:{parameterCode}  ← ALL_DEVICES
func RuleIndexKey(version int, tenantID, deviceID, code string) string {
	return "judge:rule-index:v" + strconv.Itoa(version) + ":" + tenantID + ":" + deviceID + ":" + code
}

// ActiveVersionKey 当前活动索引版本号。
const ActiveVersionKey = "judge:rule-index:active-version"

// WildcardDevice 全设备作用域的 device 占位符。
const WildcardDevice = "*"
