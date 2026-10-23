package dailyreport

import "database/sql"

// NewWithDB 使用 PostgreSQL 连接创建完整的每日判读报告配置模块。
// judgeAdapter 与 Scheduler 在 app 装配阶段注入（SetJudgeAdapter/SetScheduler）。
func NewWithDB(db *sql.DB) (*Service, *Scheduler, *Handler, error) {
	repo := NewRepository(db)
	service := NewService(repo)
	scheduler := NewScheduler(service)
	service.SetScheduler(scheduler)
	handler := NewHandler(service, scheduler)
	return service, scheduler, handler, nil
}
