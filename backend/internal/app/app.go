// Package app 提供应用启动装配入口。
package app

import (
	"context"
	"fmt"
	"hash/fnv"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"sat-telemetry-eval/backend/internal/modules/auth"
	"sat-telemetry-eval/backend/internal/modules/datacenter"
	"sat-telemetry-eval/backend/internal/modules/dingtalk_sync"
	"sat-telemetry-eval/backend/internal/modules/fault_disposal"
	"sat-telemetry-eval/backend/internal/modules/interpretation"
	"sat-telemetry-eval/backend/internal/modules/judge"
	"sat-telemetry-eval/backend/internal/modules/judge/cache"
	judgemodel "sat-telemetry-eval/backend/internal/modules/judge/model"
	judgeindex "sat-telemetry-eval/backend/internal/modules/judge/index"
	"sat-telemetry-eval/backend/internal/modules/judge/outbox"
	judgesnap "sat-telemetry-eval/backend/internal/modules/judge/snapshot"
	"sat-telemetry-eval/backend/internal/modules/judge/state"
	"sat-telemetry-eval/backend/internal/modules/dailyreport"
	"sat-telemetry-eval/backend/internal/modules/ruleengine"
	"sat-telemetry-eval/backend/internal/modules/ruleengine/executor"
	rulesnap "sat-telemetry-eval/backend/internal/modules/ruleengine/snapshot"
	"sat-telemetry-eval/backend/internal/modules/ruleengine/telemetry"
	"sat-telemetry-eval/backend/internal/modules/user"
	"sat-telemetry-eval/backend/internal/platform/config"
	"sat-telemetry-eval/backend/internal/platform/db"
	"sat-telemetry-eval/backend/internal/platform/logger"
	"sat-telemetry-eval/backend/internal/platform/redisx"
	"sat-telemetry-eval/backend/internal/platform/snowflake"
	"sat-telemetry-eval/backend/internal/platform/tdengine"
	"sat-telemetry-eval/backend/internal/shared/response"
)

// Run 启动 HTTP 服务并阻塞直到收到退出信号。
func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	loggr := logger.New(cfg.App.Env)

	// ============ 雪花 ID 生成器初始化 ============
	// 用 hostname 的稳定 hash 作为 nodeID（0..1023），保证单机内单调、跨机器尽量不同。
	nodeID := hostnameNodeID()
	if err := snowflake.InitOnce(nodeID); err != nil {
		return fmt.Errorf("init snowflake: %w", err)
	}
	loggr.Info("snowflake generator initialized", "node_id", nodeID)

	// ============ 数据库初始化：自动建库 + 跑 PG 迁移 ============
	// 1) 确认目标 PG 库存在；不存在则自动 CREATE DATABASE。
	// 2) 加载 ds.PG() 后，依次执行 migrations/001_init.sql → 002 → 003。
	// 所有迁移脚本使用 IF NOT EXISTS / ON CONFLICT DO NOTHING，可安全重复执行。
	// 失败会立即阻断启动并打印明确错误，便于首次部署或运维排障。
	if cfg.DataSources.Primary.Host != "" && cfg.DataSources.Primary.AutoMigrate {
		loggr.Info("auto migrate: ensure database exists",
			"host", cfg.DataSources.Primary.Host,
			"name", cfg.DataSources.Primary.Name,
		)
		if err := db.EnsurePostgresDatabase(cfg.DataSources.Primary); err != nil {
			return fmt.Errorf("ensure database: %w", err)
		}
	}

	ds, err := db.NewDataSourceManager(cfg.DataSources)
	if err != nil {
		return fmt.Errorf("init datasources: %w", err)
	}
	defer ds.Close()

	if ds.PG() != nil && cfg.DataSources.Primary.AutoMigrate {
		migDir, err := db.MigrationDir()
		if err != nil {
			return fmt.Errorf("locate migrations dir: %w (set MIGRATION_DIR or run from backend/)", err)
		}
		loggr.Info("auto migrate: applying pg migrations", "dir", migDir)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		err = db.RunPGMigrations(ctx, ds.PG().DB, migDir)
		cancel()
		if err != nil {
			return fmt.Errorf("run pg migrations: %w", err)
		}
		loggr.Info("auto migrate: pg migrations applied")
	}

	rdb, err := redisx.Open(cfg.Redis, cfg.Redis.Password)
	if err != nil {
		return fmt.Errorf("connect redis: %w", err)
	}
	defer rdb.Close()

	// ============ 规则引擎 ============
	snap := rulesnap.New()
	exec := executor.New()
	var repo *telemetry.Repo
	if ds.TD() != nil {
		repo = telemetry.NewRepo(ds.TD())
	}
	ruleHandler := ruleengine.NewHandler(repo, exec, snap)

	// ============ 认证：钉钉 + 验证码 + 游客池 ============
	var dingClient *auth.DingTalkClient
	if cfg.Auth.DingTalk.AppKey != "" && cfg.Auth.DingTalk.AppSecret != "" {
		dingClient = auth.NewDingTalkClient(
			cfg.Auth.DingTalk.AppKey,
			cfg.Auth.DingTalk.AppSecret,
			cfg.Auth.DingTalk.CorpID,
			cfg.Auth.DingTalk.Redirect,
		)
		dingClient.RootDeptID = cfg.Auth.DingTalk.RootDeptID
	}

	captchaStore := auth.NewCaptchaStore(rdb, auth.CaptchaStoreConfig{
		Enabled: cfg.Auth.Captcha.Enabled,
		TTL:     time.Duration(cfg.Auth.Captcha.TTLSeconds) * time.Second,
		Length:  cfg.Auth.Captcha.Length,
		Width:   cfg.Auth.Captcha.Width,
		Height:  cfg.Auth.Captcha.Height,
	})
	blockTTL := time.Duration(cfg.Auth.Login.BlocklistTTLDays) * 24 * time.Hour
	if blockTTL <= 0 {
		blockTTL = 24 * time.Hour
	}
	blocklist := auth.NewBlocklist(rdb, blockTTL)

	authRepo := auth.NewRepository(ds.PG())
	authSvc := auth.NewService(
		authRepo, ds.PG(), rdb, captchaStore, dingClient,
		blocklist, cfg.JWT, cfg.Auth.Guest,
	)
	authHandler := auth.NewHandler(authSvc)

	// ============ 用户管理 ============
	userRepo := user.NewRepository(ds.PG())
	userSvc := user.NewService(userRepo, authRepo, dingClient, blocklist, ds.PG())
	userHandler := user.NewHandler(userSvc)

	// ============ 判读中心：卫星基础数据接入 + TDengine 三类批量入库 + 只读管理 + AI 参数分类 ============
	var interpretationHandler *interpretation.Handler
	var interpSvc *interpretation.Service
	if ds.PG() != nil {
		interpRepo := interpretation.NewRepository(ds.PG())
		// TDengine 客户端注入：使用 ds.TD() 包装成解释器要求的接口
		var interpTdRepo *interpretation.TDengineRepo
		if ds.TD() != nil {
			interpTdRepo = interpretation.NewTDengineRepo(&tdClientAdapter{client: ds.TD(), db: cfg.DataSources.Telemetry.DB})
		}

		// AI 分析服务（Python FastAPI）的 HTTP 客户端与配置。
		// 超时从 yaml 读取；空值走 60s 默认。
		aiTimeout := cfg.AnalysisHub.TimeoutSeconds
		if aiTimeout <= 0 {
			aiTimeout = 60
		}
		aiHTTP := &http.Client{Timeout: time.Duration(aiTimeout) * time.Second}
		aiHub := interpretation.AnalysisHubConfig{
			BaseURL:        cfg.AnalysisHub.BaseURL,
			ClassifyPath:   cfg.AnalysisHub.ClassifyPath,
			AnomalyPath:    cfg.AnalysisHub.AnomalyPath,
			TimeoutSeconds: aiTimeout,
		}

		interpSvc = interpretation.NewService(interpRepo, interpTdRepo, ds.PG(), loggr, cfg.DataSources.Telemetry.DB, aiHTTP, aiHub)
		interpretationHandler = interpretation.NewHandler(interpSvc)
	}

	// ============ 数据中心：三类遥测时序数据按时间范围查询 + 指令发送日志落库 ============
	var datacenterHandler *datacenter.Handler
	// TDengine 与 PG 任一可用即初始化；PG 用于指令发送日志等事务数据。
	if ds.TD() != nil || ds.PG() != nil {
		dcRepo := datacenter.NewTDengineRepo(ds.TD(), cfg.DataSources.Telemetry.DB)
		var dcPGRepo *datacenter.Repository
		if ds.PG() != nil {
			dcPGRepo = datacenter.NewRepository(ds.PG())
		}
		dcSvc := datacenter.NewService(dcRepo, dcPGRepo, loggr)
		datacenterHandler = datacenter.NewHandler(dcSvc)
	}

	// ============ 判读中心（judge）：条件树 → Expr → 槽位执行 ============
	var judgeHandler *judge.Handler
	if ds.PG() != nil && rdb != nil {
		jRepo := judge.NewRepository(ds.PG())
		jParamRepo := judge.NewParamRepoPG(ds.PG())
		jSatRepo := judge.NewSatelliteRepoPG(ds.PG())
		jSvc := judge.NewService(jRepo, jParamRepo, jSatRepo)

		// Redis 状态 + 倒排索引
		jStore, storeErr := state.NewRedisStore(rdb, 24*time.Hour)
		if storeErr != nil {
			loggr.Warn("judge state store init failed", "err", storeErr)
		}
		jIndex := judgeindex.NewRedisRuleIndex(rdb, 1)
		jSnap := judgesnap.NewRedisBuilder(jStore)
		jRuleCache := cache.NewRuleCache(15 * time.Minute)
		jProgCache := cache.NewProgramCache(time.Hour, 1024)
		jEngine := judge.NewEngine(jRepo, jStore, jIndex, jSnap, jRuleCache, jProgCache, loggr)

		// 启动 Outbox dispatcher（异步）
		jDispatcher := outbox.NewDispatcher(jRepo, jIndex, 3*time.Second, 50)
		go func() {
			if err := jDispatcher.Run(context.Background()); err != nil {
				loggr.Warn("judge dispatcher exited", "err", err)
			}
		}()

		// 接入 interpretation：参数数据成功入库后分两步走判读
		//   1. 同步：最新遥测参数写入 Redis（judge:param:{tenant}:{satellite}:{code}）
		//   2. 异步：命中规则缓存才取依赖参数最新值判读并入库
		if interpSvc != nil && storeErr == nil {
			interpSvc.SetStateHook(func(ctx context.Context, evs []interpJudgeEvent) ([]bool, error) {
				des := make([]judgemodel.DataEvent, 0, len(evs))
				for _, ev := range evs {
					des = append(des, judgeDataEvent(ev))
				}
				return jEngine.SyncParamStates(ctx, des)
			})
			interpSvc.SetJudgeHook(func(ctx context.Context, ev interpJudgeEvent) error {
				return jEngine.JudgeEvent(ctx, judgeDataEvent(ev))
			})
		}

		judgeHandler = judge.NewHandler(jSvc)
		_ = jEngine // 避免未使用告警（已通过 hook 间接使用）
	}

	// ============ 每日判读报告配置（dailyreport）===========
	// 判读库：datasources.judge（SQL Server）；过程库：datasources.telemetry（TDengine）
	var dailyReportHandler *dailyreport.Handler
	if ds.PG() != nil {
		drService, drScheduler, drHandler, err := dailyreport.NewWithDB(ds.PG().DB)
		if err != nil {
			return fmt.Errorf("init dailyreport: %w", err)
		}
		judgeDB := ds.Judge()
		drService.SetJudgeAdapter(dailyreport.NewJudgeAdapter(judgeDB))
		if ds.TD() != nil {
			drService.SetTDengine(ds.TD())
		}
		drScheduler.Start()
		dailyReportHandler = drHandler
		dailyreport.SetAuxiliaryHandlers(dailyreport.NewAuxiliaryHandlers(judgeDB, ds.PG().DB))
	}

	// ============ 故障处置流程配置（fault_disposal）============
	// 参数白名单与卫星反查直接复用判读中心对 b_param / b_satellite 的只读实现：
	// 同一张表、同一套过滤规则（para_type <> 11），无需重复实现。
	var faultDisposalHandler *fault_disposal.Handler
	if ds.PG() != nil {
		fdRepo := fault_disposal.NewRepository(ds.PG())
		fdSvc := fault_disposal.NewService(fdRepo,
			judge.NewSatelliteRepoPG(ds.PG()),
			judge.NewParamRepoPG(ds.PG()))
		faultDisposalHandler = fault_disposal.NewHandler(fdSvc)
	}

	// ============ 钉钉同步：部门 / 日志 / 调度 ============
	syncRepo := dingtalk_sync.NewRepository(ds.PG())
	var syncSvc *dingtalk_sync.Service
	var syncHandler *dingtalk_sync.Handler
	var syncScheduler *dingtalk_sync.Scheduler
	if dingClient != nil {
		syncSvc = dingtalk_sync.NewService(syncRepo, dingClient, nil, loggr)
		syncHandler = dingtalk_sync.NewHandler(syncSvc)
		// 调度策略：cron 表达式优先；为空时退化为旧 interval 模式；
		// 都没有则只跑 onStart 一次。
		interval := time.Duration(cfg.Auth.DingTalk.SyncIntervalHours) * time.Hour
		syncScheduler = dingtalk_sync.NewScheduler(
			syncSvc, interval, cfg.Auth.DingTalk.SyncCron, cfg.Auth.DingTalk.AutoSyncOnStart,
		)
		// 启动同步失败不阻塞主流程；仅记录日志便于排障
		syncScheduler.SetOnStartError(func(err error) {
			loggr.Error("dingtalk auto sync failed", "err", err)
		})
		syncScheduler.Start()
		loggr.Info("dingtalk auto sync scheduled",
			"on_start", cfg.Auth.DingTalk.AutoSyncOnStart,
			"interval_hours", cfg.Auth.DingTalk.SyncIntervalHours,
			"cron", cfg.Auth.DingTalk.SyncCron,
		)
		// 把新同步服务注入到 user 模块的兼容入口
		userSvc.SetSyncOrgDelegator(user.NewSyncOrgAdapter(syncSvc))

		// 启动同步完成时记录 INFO 日志，便于运维观察首次同步结果
		syncScheduler.SetOnSuccess(func(stats string) {
			loggr.Info("dingtalk auto sync completed", "stats", stats)
		})
	}

	// ============ HTTP ============
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), logger.GinMiddleware(loggr), corsMiddleware())

	registerRoutes(r, &Deps{
		Cfg: cfg, DS: ds, RDB: rdb, Log: loggr,
		RuleHandler:         ruleHandler,
		AuthHandler:         authHandler,
		UserHandler:         userHandler,
		SyncHandler:         syncHandler,
		Blocklist:           blocklist,
		SyncScheduler:       syncScheduler,
		InterpretationHandler: interpretationHandler,
		DatacenterHandler:   datacenterHandler,
		JudgeHandler:        judgeHandler,
		DailyReportHandler:   dailyReportHandler,
		FaultDisposalHandler: faultDisposalHandler,
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.App.Port),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		loggr.Info("server listening", "addr", srv.Addr, "env", cfg.App.Env, "datasources", ds.Names())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			loggr.Error("listen error", "err", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	loggr.Info("shutting down server")

	if syncScheduler != nil {
		_ = syncScheduler.Stop(context.Background())
	}
	// 判读中心：取消后台 context 并等待异步建表 / 判读任务收尾。
	if interpSvc != nil {
		interpSvc.Shutdown()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

// Deps 装配路由所需的依赖。
type Deps struct {
	Cfg                  *config.Config
	DS                   *db.DataSourceManager
	RDB                  *redisx.Client
	Log                  logger.Logger
	RuleHandler          *ruleengine.Handler
	AuthHandler          *auth.Handler
	UserHandler          *user.Handler
	SyncHandler          *dingtalk_sync.Handler
	Blocklist            *auth.Blocklist
	SyncScheduler        *dingtalk_sync.Scheduler
	InterpretationHandler *interpretation.Handler
	DatacenterHandler    *datacenter.Handler
	JudgeHandler         *judge.Handler
	DailyReportHandler   *dailyreport.Handler
	FaultDisposalHandler *fault_disposal.Handler
}

// registerRoutes 注册全部 HTTP 路由。
//
// AI / 开发者注意（强制）：增删改此处或各模块 Register* 路由后，必须同步更新
// frontend/src/modules/dev/apiCatalog.ts（本地调试页 /dev/api-explorer）。
// 详见仓库根目录 AGENTS.md。
func registerRoutes(r *gin.Engine, d *Deps) {
	r.GET("/health", func(c *gin.Context) {
		response.OK(c, gin.H{
			"status":     "ok",
			"time":       time.Now().UTC().Format(time.RFC3339),
			"datasources": d.DS.Names(),
		})
	})

	v1 := r.Group("/api/v1")
	// 公开路由（无需登录）
	public := v1
	if d.AuthHandler != nil {
		d.AuthHandler.Register(public)
	}
	if d.RuleHandler != nil {
		d.RuleHandler.Register(public)
	}

	// 受保护路由（需要登录）
	protected := v1.Group("", auth.JWTAuth(d.Cfg.JWT.Secret, d.DS.PG(), d.Blocklist))
	// auth: me
	if d.AuthHandler != nil {
		d.AuthHandler.RegisterProtected(protected)
	}
	// 用户管理（默认要求 admin）
	if d.UserHandler != nil {
		d.UserHandler.Register(protected)
	}
	// admin 限定路由：用户登录日志、钉钉同步（部门 / 日志 / 调度）
	admin := protected.Group("", auth.RequireRole("admin"))
	if d.AuthHandler != nil {
		d.AuthHandler.RegisterAdmin(admin)
	}
	if d.SyncHandler != nil {
		d.SyncHandler.Register(admin)
	}

	// 判读中心：所有已登录用户均可访问
	if d.InterpretationHandler != nil {
		d.InterpretationHandler.Register(protected)
	}
	// 数据中心：所有已登录用户均可访问
	if d.DatacenterHandler != nil {
		d.DatacenterHandler.Register(protected)
	}
	// 判读中心（judge）：所有已登录用户均可访问
	if d.JudgeHandler != nil {
		d.JudgeHandler.RegisterPublic(v1)
		d.JudgeHandler.RegisterProtected(protected)
	}
	// 每日判读报告配置（daily-report）：所有已登录用户均可访问
	if d.DailyReportHandler != nil {
		dailyreport.RegisterRoutes(protected, d.DailyReportHandler)
		// judge 辅助接口（型号 / 数据版本 / 参数包 / 授权卫星）同样在 daily-report 下提供
		dailyreport.RegisterAuxRoutes(protected)
	}
	// 故障处置流程配置：所有已登录用户均可访问
	if d.FaultDisposalHandler != nil {
		d.FaultDisposalHandler.RegisterProtected(protected)
	}
}

func corsMiddleware() gin.HandlerFunc {
	return cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-Requested-With"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	})
}

// =============================================================
// 工具
// =============================================================

// tdClientAdapter 把 platform/tdengine Client 适配成 interpretation 期望的 TDengineClient 接口。
type tdClientAdapter struct {
	client *tdengine.Client
	db     string
}

func (a *tdClientAdapter) Execute(ctx context.Context, _ string, sqlStr string) error {
	// 始终用 adapter 绑定的 db（interpretation 内的 SQL 已是 db.tableName 全限定）
	_, err := a.client.ExecuteIn(ctx, a.db, sqlStr)
	return err
}

// hostnameNodeID 把 hostname 映射为 16-bit（0..65535）的 sonyflake machine id。
//
// 多副本部署时，确保 hostname 各不相同；生产环境推荐通过环境变量
// SAT_MACHINE_ID 显式指定（与 platform/snowflake 内置逻辑共享）。
func hostnameNodeID() int64 {
	if v := strings.TrimSpace(os.Getenv("SAT_MACHINE_ID")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 && n <= 65535 {
			return n
		}
	}
	host, err := os.Hostname()
	if err != nil || host == "" {
		return 1
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(host))
	return int64(h.Sum64() & 0xFFFF) // mask to 16 bits
}

// interpJudgeEvent 与 interpretation.judgeEvent 完全同形的本地别名。
//
// 目的与 judgeDataEvent 一致：让 app 在装配期完成跨模块接线，
// 而 interpretation 与 judge 两个业务模块互不直接依赖。
type interpJudgeEvent = struct {
	EventID       string
	TenantID      string
	DeviceID      string
	ParameterCode string
	Value         float64
	Quality       string
	Sequence      int64
	SampleTime    int64
	ReceiveTime   int64
	TraceID       string
}

// judgeDataEvent 把 interpretation 注入的简化事件转成 judge.model.DataEvent。
func judgeDataEvent(ev interpJudgeEvent) judgemodel.DataEvent {
	q := judgeModelQuality(ev.Quality)
	return judgemodel.DataEvent{
		EventID:        ev.EventID,
		TenantID:       ev.TenantID,
		DeviceID:       ev.DeviceID,
		ParameterCode:  ev.ParameterCode,
		Value:          judgemodel.NormalizedValue(ev.Value),
		Quality:        q,
		Sequence:       ev.Sequence,
		SampleTime:     ev.SampleTime,
		ReceiveTime:    ev.ReceiveTime,
		TraceID:        ev.TraceID,
	}
}

// judgeModelValue / judgeModelQuality 走 judge 包内部 model，避免 app 直接引入。
func judgeModelValue(v float64) judgemodel.NormalizedValue { return judgemodel.NormalizedValue(v) }
func judgeModelQuality(s string) judgemodel.Quality {
	switch s {
	case "GOOD":
		return judgemodel.QualityGood
	case "BAD":
		return judgemodel.QualityBad
	case "UNCERTAIN":
		return judgemodel.QualityUncertain
	case "MISSING":
		return judgemodel.QualityMissing
	}
	return judgemodel.QualityGood
}