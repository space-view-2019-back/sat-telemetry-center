package dingtalk_sync

import (
	"testing"
	"time"
)

func TestParseCron(t *testing.T) {
	cases := []struct {
		expr string
		bad  bool
	}{
		{"0 3 * * *", false},
		{"*/15 * * * *", false},
		{"30 2 * * 1-5", false},
		{"0 0 1 * *", false},
		{"0 0 * * 0", false},
		{"23-3 * * * *", false}, // 跨零点
		{"bad", true},
		{"60 0 * * *", true},   // 分越界
		{"* * * *", true},      // 字段数不够
		{"a b c d e", true},    // 非数字
	}
	for _, c := range cases {
		_, err := parseCron(c.expr)
		if (err != nil) != c.bad {
			t.Errorf("parseCron(%q): err=%v, want bad=%v", c.expr, err, c.bad)
		}
	}
}

func TestNextAfter(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	if loc == nil {
		loc = time.Local
	}
	mustParse := func(s string) time.Time {
		tt, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return tt
	}
	cases := []struct {
		name     string
		expr     string
		from     string // 起点
		want     string // 期望的下一次执行
	}{
		{"每天3点-凌晨0:30起", "0 3 * * *", "2026-08-03 00:30", "2026-08-03 03:00"},
		{"每天3点-3:30起", "0 3 * * *", "2026-08-03 03:30", "2026-08-04 03:00"},
		{"每15分钟-10:07起", "*/15 * * * *", "2026-08-03 10:07", "2026-08-03 10:15"},
		{"每15分钟-10:14起（边界）", "*/15 * * * *", "2026-08-03 10:14", "2026-08-03 10:15"},
		{"每月1号-8月2日", "0 0 1 * *", "2026-08-02 12:00", "2026-09-01 00:00"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, err := parseCron(c.expr)
			if err != nil {
				t.Fatal(err)
			}
			got := s.nextAfter(mustParse(c.from))
			want := mustParse(c.want)
			if !got.Equal(want) {
				t.Errorf("nextAfter: got=%s, want=%s", got.Format("2006-01-02 15:04"), want.Format("2006-01-02 15:04"))
			}
		})
	}
}
