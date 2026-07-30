package dingtalk_sync

import (
	"context"
	"sync"
	"time"
)

// Scheduler 调度器。
//
// 每 2 小时执行一次完整同步；通过 service 内的 advisory lock + 进程内 mutex 互斥。
// 调度器启动/停止方法由 app.Run() 在服务生命周期中调用。
type Scheduler struct {
	mu     sync.Mutex
	running bool
	stopCh chan struct{}
	svc    *Service
}

// NewScheduler 构造 Scheduler。
func NewScheduler(svc *Service) *Scheduler {
	return &Scheduler{svc: svc}
}

// Start 启动调度协程（非阻塞）。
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

// loop 调度循环：每 2 小时一次；首次启动 10 秒后跑一次便于测试。
func (s *Scheduler) loop(stop <-chan struct{}) {
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case <-timer.C:
			_ = s.svc.SchedulerRun(context.Background())
			timer.Reset(2 * time.Hour)
		}
	}
}
