package dailyreport

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/robfig/cron/v3"
)

// cronParser 秒位可选解析器：兼容存量 5 段（分 时 日 月 周）与含秒 6 段（秒 分 时 日 月 周）。
// v3.0.1 parser.go:19/163-202：SecondOptional 接受 5/6 段，5 段自动补秒位 "0"；
// 不可用 WithSeconds（option.go:19-23）——Second 必选位要求恰好 6 段，存量 5 段将被拒绝。
// SaveTask 校验与调度器注册共用此解析器（cron.go:125/141-154：两者不同源会「校验过、挂载挂」）。
var cronParser = cron.NewParser(
	cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor,
)

// Scheduler 每日判读报告定时调度器。
// 模式对齐 dingtalk_sync/scheduler.go：cron.New（默认 time.Local）+ 手动触发 + 运行互斥。
// 差异点：任务动态增删（cron v3 AddFunc 返回 EntryID、Cron.Remove(EntryID) 动态移除，
// 已核对 v3.0.1 源码 cron.go:204），Reload 全量重建条目；解析器经 WithParser 注入 cronParser（秒位可选）。
type Scheduler struct {
	cron    *cron.Cron
	service *Service

	mu      sync.Mutex
	entries map[int64]cron.EntryID // taskID → cron 条目
	running map[int64]bool         // configID → 是否运行中
}

// NewScheduler 创建调度器（未启动）
func NewScheduler(service *Service) *Scheduler {
	return &Scheduler{
		cron:    cron.New(cron.WithParser(cronParser)),
		service: service,
		entries: make(map[int64]cron.EntryID),
		running: make(map[int64]bool),
	}
}

// Start 加载全部启用任务并启动调度
func (s *Scheduler) Start() {
	slog.Info("启动定时任务调度器", "component", "DailyReportScheduler")
	if err := s.Reload(); err != nil {
		slog.Error("加载定时任务失败", "component", "DailyReportScheduler", "err", err)
	}
	s.cron.Start()
}

// Stop 停止调度
func (s *Scheduler) Stop() {
	slog.Info("停止定时任务调度器", "component", "DailyReportScheduler")
	s.cron.Stop()
}

// Reload 全量重建调度条目（启动时、任务保存/启停、配置删除后调用）
func (s *Scheduler) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for taskID, entryID := range s.entries {
		s.cron.Remove(entryID)
		delete(s.entries, taskID)
	}

	tasks, err := s.service.ListEnabledTasks(context.Background())
	if err != nil {
		return fmt.Errorf("加载启用任务失败: %w", err)
	}

	for _, t := range tasks {
		configID, taskID, cronExpr := t.ConfigID, t.TaskID, t.CronExpr
		entryID, err := s.cron.AddFunc(cronExpr, func() {
			s.runTask(configID, "cron")
		})
		if err != nil {
			// 表达式已在保存时经 cronParser 校验（5/6 段），此处失败仅记录不阻断
			slog.Error("挂载任务失败", "component", "DailyReportScheduler", "configID", configID, "cron", cronExpr, "err", err)
			continue
		}
		s.entries[taskID] = entryID
	}
	slog.Info("调度条目已重建", "component", "DailyReportScheduler", "count", len(s.entries))
	return nil
}

// IsRunning 指定配置的任务是否正在运行
func (s *Scheduler) IsRunning(configID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[configID]
}

// TriggerRun 手动触发（异步执行；已在运行则忽略）
func (s *Scheduler) TriggerRun(configID int64, triggerType string) {
	go s.runTask(configID, triggerType)
}

// runTask 执行任务（按 configID 互斥，定时与手动共用）
func (s *Scheduler) runTask(configID int64, triggerType string) {
	s.mu.Lock()
	if s.running[configID] {
		s.mu.Unlock()
		slog.Warn("任务正在运行，跳过本次触发", "component", "DailyReportScheduler", "configID", configID)
		return
	}
	s.running[configID] = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.running, configID)
		s.mu.Unlock()
	}()

	ctx := context.Background()
	slog.Info("开始执行任务", "component", "DailyReportScheduler", "configID", configID, "trigger", triggerType)

	if err := s.service.MarkTaskRunning(ctx, configID); err != nil {
		slog.Error("标记任务运行中失败", "component", "DailyReportScheduler", "configID", configID, "err", err)
		return
	}
	if err := s.service.ExecuteReport(ctx, configID, triggerType); err != nil {
		slog.Error("任务执行失败", "component", "DailyReportScheduler", "configID", configID, "err", err)
	}
}
