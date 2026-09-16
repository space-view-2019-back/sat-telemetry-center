package dingtalk_sync

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// cronSchedule 5 字段 cron 解析结果（分 时 日 月 周）。
//
// 支持：
//   - "0 3 * * *"    每天 03:00
//   - "*/15 * * * *" 每 15 分钟
//   - "30 2 * * 1-5" 周一到周五 02:30
//   - "0 0 1 * *"    每月 1 号 00:00
//
// 不支持：秒级、@yearly / @hourly 简写、年份范围。
// 字段值：星号 * 等价于"全匹配"；逗号分隔多值；连字符 - 表示范围；/ 表示步长。
type cronSchedule struct {
	minute map[int]bool
	hour   map[int]bool
	day    map[int]bool // 1..31
	month  map[int]bool // 1..12
	week   map[int]bool // 0..6 (周日=0)
}

// parseCron 解析 5 字段 cron 表达式。
func parseCron(expr string) (*cronSchedule, error) {
	expr = strings.TrimSpace(expr)
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have 5 fields (got %d): %q", len(fields), expr)
	}
	s := &cronSchedule{}
	var err error
	if s.minute, err = parseCronField(fields[0], 0, 59, "minute"); err != nil {
		return nil, fmt.Errorf("minute: %w", err)
	}
	if s.hour, err = parseCronField(fields[1], 0, 23, "hour"); err != nil {
		return nil, fmt.Errorf("hour: %w", err)
	}
	if s.day, err = parseCronField(fields[2], 1, 31, "day"); err != nil {
		return nil, fmt.Errorf("day: %w", err)
	}
	if s.month, err = parseCronField(fields[3], 1, 12, "month"); err != nil {
		return nil, fmt.Errorf("month: %w", err)
	}
	if s.week, err = parseCronField(fields[4], 0, 6, "week"); err != nil {
		return nil, fmt.Errorf("week: %w", err)
	}
	return s, nil
}

// parseCronField 解析单个字段。lo..hi 是合法值范围（含两端）。
func parseCronField(field string, lo, hi int, name string) (map[int]bool, error) {
	out := map[int]bool{}
	for _, part := range strings.Split(field, ",") {
		step := 1
		if i := strings.Index(part, "/"); i >= 0 {
			s, err := strconv.Atoi(part[i+1:])
			if err != nil || s <= 0 {
				return nil, fmt.Errorf("%s: invalid step %q in %q", name, part[i+1:], part)
			}
			step = s
			part = part[:i]
			if part == "" {
				part = "*"
			}
		}
		var from, to int
		if part == "*" {
			from, to = lo, hi
		} else if i := strings.Index(part, "-"); i >= 0 {
			a, errA := strconv.Atoi(part[:i])
			b, errB := strconv.Atoi(part[i+1:])
			if errA != nil || errB != nil {
				return nil, fmt.Errorf("%s: invalid range %q", name, part)
			}
			from, to = a, b
		} else {
			v, err := strconv.Atoi(part)
			if err != nil {
				return nil, fmt.Errorf("%s: invalid value %q", name, part)
			}
			from, to = v, v
		}
		if from < lo || from > hi || to < lo || to > hi {
			return nil, fmt.Errorf("%s: out of range [%d,%d]: %q", name, lo, hi, part)
		}
		if from > to {
			// 兼容 "23-3" 这种"过零点"的写法：用 wrap-around 展开。
			for v := from; v <= hi; v += step {
				out[v] = true
			}
			for v := lo; v <= to; v += step {
				out[v] = true
			}
		} else {
			for v := from; v <= to; v += step {
				out[v] = true
			}
		}
	}
	return out, nil
}

// match 检查 t 是否落在调度上。
func (s *cronSchedule) match(t time.Time) bool {
	if !s.minute[t.Minute()] {
		return false
	}
	if !s.hour[t.Hour()] {
		return false
	}
	if !s.month[int(t.Month())] {
		return false
	}
	// 经典 cron 语义：日 / 周是两个独立 OR 关系——任意一个匹配即可。
	// 但同时限制了 * 时的"两个 * 都满足"，否则星号场景会过匹配。
	// 简化处理：取两者交集（更严格），避免每个月初误触。
	dayMatch := s.day[t.Day()]
	weekMatch := s.week[int(t.Weekday())]
	if dayMatch && weekMatch {
		return true
	}
	// 如果其中一边是 "*"（全匹配），就只看另一边。
	if isFullSet(s.day, 1, 31) && weekMatch {
		return true
	}
	if isFullSet(s.week, 0, 6) && dayMatch {
		return true
	}
	return false
}

// isFullSet 判断 m 是否包含 [lo..hi] 的所有整数。
func isFullSet(m map[int]bool, lo, hi int) bool {
	for v := lo; v <= hi; v++ {
		if !m[v] {
			return false
		}
	}
	return true
}

// nextAfter 返回 t 之后（含下一秒）的下一个匹配时刻。
func (s *cronSchedule) nextAfter(t time.Time) time.Time {
	// 从 t+1s 开始扫描，每分钟步进一次。
	// 一年最多 366*24*60 = 528K 次，安全。
	cursor := t.Add(time.Minute).Truncate(time.Minute)
	for i := 0; i < 366*24*60+1; i++ {
		if s.match(cursor) {
			return cursor
		}
		cursor = cursor.Add(time.Minute)
	}
	// 兜底：理论上 cron 配置错时才会到这里。返回 t + 1h 让调度器不卡死。
	return t.Add(time.Hour)
}
