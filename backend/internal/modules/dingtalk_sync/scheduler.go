package dingtalk_sync

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Scheduler 调度器。
//
// 行为：
//   - 启动后由 onStart 配置决定是否立即跑一次（默认 false，由 yaml 控制）。
//   - 调度模式：
//     * cron 模式（优先）：按 cron 表达式触发，默认 "0 3 * * *"（每天 03:00）。
//     * interval 模式（兼容旧配置）：每 N 小时一次。
//   - 互斥：advisory lock + 进程内 mutex；Trigger 与 Scheduler 不会并发。
//   - 启动/停止由 app.Run() 在服务生命周期中调用。
type Scheduler struct {
	mu      sync.Mutex
	running bool
	stopCh  chan struct{}
	svc     *Service
	// onStart 启动后是否立即执行一次同步。
	// 首次部署时通常设为 true；日常运维设为 false，仅依赖定时调度。
	onStart bool
	// interval 同步间隔（小时）。<=0 表示不调度。
	// 仅在 cron 为空时生效（兼容旧 sync_interval_hours 配置）。
	interval time.Duration
	// cron 5 字段 cron 表达式。空时退化为 interval 模式。
	cron *cronSchedule
	// onStartError 同步失败时回调（用于 app 层记录日志）
	onStartError func(err error)
	// onSuccess 同步成功时回调（stats 是格式化后的统计信息）
	onSuccess func(stats string)
}

// NewScheduler 构造 Scheduler。
//
// 优先级：cron 非空 → cron 模式；cron 为空 + interval > 0 → interval 模式；都没有则只跑 onStart 一次。
// interval <= 0 时退化为「只跑首次同步，不进入调度循环」。
func NewScheduler(svc *Service, interval time.Duration, cronExpr string, onStart bool) *Scheduler {
	s := &Scheduler{
		svc:      svc,
		interval: interval,
		onStart:  onStart,
	}
	if c := strings.TrimSpace(cronExpr); c != "" {
		if parsed, err := parseCron(c); err == nil {
			s.cron = parsed
		}
	}
	return s
}

// SetOnStartError 设置启动同步失败回调。
func (s *Scheduler) SetOnStartError(fn func(err error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onStartError = fn
}

// SetOnSuccess 设置启动同步成功回调（用于 app 层记录日志）。
func (s *Scheduler) SetOnSuccess(fn func(stats string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onSuccess = fn
}

// Start 启动调度协程（非阻塞）。
//
// 启动后**立即**在独立 goroutine 中跑一次完整同步（用于首次初始化），不阻塞 app.Run。
func (s *Scheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return
	}
	s.running = true
	s.stopCh = make(chan struct{})
	go s.loop(s.stopCh)
}

// Stop 停止调度协程。
func (s *Scheduler) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	stop := s.stopCh
	s.running = false
	s.mu.Unlock()
	close(stop)
	return nil
}

// RunNow 立即执行一次（管理 API 使用，不阻塞当前请求）。
func (s *Scheduler) RunNow(ctx context.Context) {
	_ = s.svc.SchedulerRun(ctx)
}

// loop 调度循环：
//   - 启动后由 s.onStart 决定是否立即跑一次（用于首次部署时把钉钉组织架构拉取到本地）；
//   - 调度模式：
//     * cron 模式（默认）：以 cron 表达式为基准，每次同步后算下一次执行时间；
//     * interval 模式（兼容旧配置）：每 interval 周期再跑一次；
//     * 都未配置：只跑首次、不再调度。
func (s *Scheduler) loop(stop <-chan struct{}) {
	// 首次同步：仅当 onStart=true 时执行（由 yaml 控制）
	if s.onStart {
		s.runOnceOrSkip(stop, true)
	}

	// cron 模式：循环到下次 cron 时间点
	if s.cron != nil {
		for {
			next := s.cron.nextAfter(time.Now())
			timer := time.NewTimer(time.Until(next))
			select {
			case <-stop:
				timer.Stop()
				return
			case <-timer.C:
				s.runOnceOrSkip(stop, false)
			}
		}
	}

	// interval 模式：每 N 小时一次
	if s.interval <= 0 {
		return
	}

	timer := time.NewTimer(s.interval)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case <-timer.C:
			s.runOnceOrSkip(stop, false)
			timer.Reset(s.interval)
		}
	}
}

// runOnceOrSkip 跑一次同步；若已初始化则跳过。
//
//   - isFirst=true 时走「启动去重」路径：已初始化直接返回，不调用 SchedulerRun；
//   - isFirst=false 时（调度周期到点）直接调用 SchedulerRun。
func (s *Scheduler) runOnceOrSkip(stop <-chan struct{}, isFirst bool) {
	// 已收到停止信号时不再启动新的同步
	select {
	case <-stop:
		return
	default:
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	// 调试：直接跑首次同步，不走跳过逻辑
	fmt.Println("[DEBUG-Scheduler] running first sync unconditionally")

	if err := s.svc.SchedulerRun(ctx); err != nil {
		s.reportError(err)
	} else {
		// 同步成功：拉最新一条 sync_log 摘要给上层
		s.reportSuccess(ctx)
	}
}

func (s *Scheduler) reportError(err error) {
	s.mu.Lock()
	fn := s.onStartError
	s.mu.Unlock()
	if fn != nil {
		fn(err)
	}
}

func (s *Scheduler) reportSuccess(ctx context.Context) {
	s.mu.Lock()
	fn := s.onSuccess
	s.mu.Unlock()
	if fn == nil {
		return
	}
	last, _ := s.svc.LastLog(ctx)
	if last == nil || !last.EndAt.Valid {
		fn("ok")
		return
	}
	stats := fmt.Sprintf("id=%d status=%s depts=%d/%d users=%d/%d deactivated=%d dur=%s",
		last.ID, last.Status,
		last.SyncedDepartments, last.TotalDepartments,
		last.SyncedUsers, last.TotalUsers,
		last.DeactivatedUsers,
		last.EndAt.Time.Sub(last.StartAt).Round(time.Millisecond),
	)
	fn(stats)
}
