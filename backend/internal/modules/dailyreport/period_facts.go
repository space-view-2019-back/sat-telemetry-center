package dailyreport

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"sat-telemetry-eval/backend/internal/modules/paramjudge"
	"sat-telemetry-eval/backend/internal/platform/tdengine"
	"sat-telemetry-eval/backend/internal/platform/telemetrycache"
)

// periodFactsProvider 日报执行用：从 TDengine 拉取周期内该参数全部工程值（含时间戳）。
type periodFactsProvider struct {
	hist  *tdengine.History
	cache *telemetrycache.Cache
	ctx   context.Context
	start time.Time
	end   time.Time
	satID string

	mu     sync.Mutex
	points map[string][]paramjudge.SeriesPoint
}

func newPeriodFactsProvider(hist *tdengine.History, cache *telemetrycache.Cache, satID string, start, end time.Time) *periodFactsProvider {
	return &periodFactsProvider{
		hist:   hist,
		cache:  cache,
		ctx:    context.Background(),
		start:  start,
		end:    end,
		satID:  satID,
		points: make(map[string][]paramjudge.SeriesPoint),
	}
}

func (p *periodFactsProvider) HasTelemetry() bool {
	if p == nil {
		return false
	}
	if p.hist != nil {
		return true
	}
	return p.cache != nil && p.cache.HasData()
}

func (p *periodFactsProvider) GetEngValue(paraCode string) (float64, bool) {
	pts := p.GetSeriesPoints(paraCode)
	if len(pts) == 0 {
		return 0, false
	}
	return pts[len(pts)-1].Value, true
}

func (p *periodFactsProvider) GetSeries(paraCode string) []float64 {
	pts := p.GetSeriesPoints(paraCode)
	if len(pts) == 0 {
		return nil
	}
	out := make([]float64, len(pts))
	for i, pt := range pts {
		out[i] = pt.Value
	}
	return out
}

func (p *periodFactsProvider) GetSeriesPoints(paraCode string) []paramjudge.SeriesPoint {
	if p == nil || paraCode == "" {
		return nil
	}
	p.mu.Lock()
	if v, ok := p.points[paraCode]; ok {
		p.mu.Unlock()
		return v
	}
	p.mu.Unlock()

	vals := p.load(paraCode)

	p.mu.Lock()
	p.points[paraCode] = vals
	p.mu.Unlock()
	return vals
}

func (p *periodFactsProvider) load(paraCode string) []paramjudge.SeriesPoint {
	if p.hist != nil {
		stats, err := p.hist.QueryStats(p.ctx, paraCode, p.satID, p.start, p.end)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[DailyReport] 过程库统计失败 para=%s: %v\n", paraCode, err)
		} else if stats.Count > 0 {
			if stats.Count > tdengine.MaxSeriesRows {
				fmt.Fprintf(os.Stderr, "[DailyReport] 过程库点数 %d 超过上限 %d，改用 min/max 等价检查 para=%s\n",
					stats.Count, tdengine.MaxSeriesRows, paraCode)
				if stats.Min == stats.Max {
					return []paramjudge.SeriesPoint{{Value: stats.Min}}
				}
				return []paramjudge.SeriesPoint{{Value: stats.Min}, {Value: stats.Max}}
			}
			raw, err := p.hist.QuerySeriesPoints(p.ctx, paraCode, p.satID, p.start, p.end)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[DailyReport] 过程库序列查询失败 para=%s: %v\n", paraCode, err)
				if stats.Min == stats.Max {
					return []paramjudge.SeriesPoint{{Value: stats.Min}}
				}
				return []paramjudge.SeriesPoint{{Value: stats.Min}, {Value: stats.Max}}
			}
			if len(raw) > 0 {
				out := make([]paramjudge.SeriesPoint, len(raw))
				for i, pt := range raw {
					out[i] = paramjudge.SeriesPoint{Time: pt.Time, Value: pt.Value}
				}
				return out
			}
		}
	}
	if p.cache != nil {
		if v, ok := p.cache.GetFloat(paraCode); ok {
			return []paramjudge.SeriesPoint{{Value: v}}
		}
	}
	return nil
}

func reportWindow(periodDays int, now time.Time) (time.Time, time.Time) {
	if periodDays < MinPeriodDays {
		periodDays = MinPeriodDays
	}
	if periodDays > MaxPeriodDays {
		periodDays = MaxPeriodDays
	}
	end := now
	start := end.Add(-time.Duration(periodDays) * 24 * time.Hour)
	return start, end
}
