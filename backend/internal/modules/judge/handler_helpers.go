// Package judge - handler_helpers.go: handler 中需要但未直接 import 的辅助。
package judge

import "time"

// timeParse 是 time.Parse 的本地别名（避免在 handler.go 顶部再 import 造成循环）。
func timeParse(layout, value string) (time.Time, error) {
	return time.Parse(layout, value)
}
