package dailyreport

import "testing"

// TestCronParserAccepts 秒位可选解析器兼容矩阵：
// 存量 5 段（分 时 日 月 周）与新格式 6 段（秒 分 时 日 月 周）均须接受
// （v3.0.1 parser.go:19/163-202：SecondOptional 接受 5/6 段，5 段自动补秒位 "0"）
func TestCronParserAccepts(t *testing.T) {
	valid := []string{
		"0 8 * * *",      // 存量 5 段：每天 08:00
		"30 7 * * 1",     // 存量 5 段：每周一 07:30
		"0 18 */3 * *",   // 存量 5 段：每 3 天 18:00（日步进）
		"0 30 8 * * *",   // 6 段：每天 08:30:00
		"15 30 8 * * *",  // 6 段：每天 08:30:15
		"45 15 9 * * 1",  // 6 段：每周一 09:15:45
		"30 0 6 */2 * *", // 6 段：每 2 天 06:00:30（日步进）
		"0 0 12 1 1,4,7,10 *", // 6 段：季度档
	}
	for _, expr := range valid {
		if _, err := cronParser.Parse(expr); err != nil {
			t.Errorf("cronParser.Parse(%q) 意外报错: %v", expr, err)
		}
	}
}

// TestCronParserRejects 非法表达式须拒绝（秒越界 / 字段数错误 / 乱码）
func TestCronParserRejects(t *testing.T) {
	invalid := []string{
		"60 30 8 * * *",   // 秒越界（0-59）
		"30 8 * *",        // 4 段
		"1 2 3 4 5 6 7",   // 7 段
		"abc",             // 乱码
		"",                // 空串
		"0 0 25 * * *",    // 时越界（0-23）
	}
	for _, expr := range invalid {
		if _, err := cronParser.Parse(expr); err == nil {
			t.Errorf("cronParser.Parse(%q) 应报错, 实际通过", expr)
		}
	}
}
