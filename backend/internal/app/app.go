// Package app 提供应用启动装配入口。
package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"sat-telemetry-eval/backend/internal/modules/auth"
	"sat-telemetry-eval/backend/internal/modules/dingtalk_sync"
	"sat-telemetry-eval/backend/internal/modules/ruleengine"
	"sat-telemetry-eval/backend/internal/modules/ruleengine/executor"
	"sat-telemetry-eval/backend/internal/modules/ruleengine/snapshot"
	"sat-telemetry-eval/backend/internal/modules/ruleengine/telemetry"
	"sat-telemetry-eval/backend/internal/modules/user"
	"sat-telemetry-eval/backend/internal/platform/config"
	"sat-telemetry-eval/backend/internal/platform/db"
	"sat-telemetry-eval/backend/internal/platform/logger"
	"sat-telemetry-eval/backend/internal/platform/redisx"
	"sat-telemetry-eval/backend/internal/shared/response"
)

// Run 启动 HTTP 服务并阻塞直到收到退出信号。
func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	loggr := logger.New(cfg.App.Env)

	ds, err := db.NewDataSourceManager(cfg.DataSources)
	if err != nil {
		return fmt.Errorf("init datasources: %w", err)
	}
	defer ds.Close()

	rdb, err := redisx.Open(cfg.Redis)
	if err != nil {
		return fmt.Errorf("connect redis: %w", err)
	}
	defer rdb.Close()

	// ============ 规则引擎 ============
	snap := snapshot.New()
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

	// ============ 钉钉同步：部门 / 日志 / 调度 ============
	syncRepo := dingtalk_sync.NewRepository(ds.PG())
	var syncSvc *dingtalk_sync.Service
	var syncHandler *dingtalk_sync.Handler
	var syncScheduler *dingtalk_sync.Scheduler
	if dingClient != nil {
		syncSvc = dingtalk_sync.NewService(syncRepo, dingClient, nil, loggr)
		syncHandler = dingtalk_sync.NewHandler(syncSvc)
		syncScheduler = dingtalk_sync.NewScheduler(syncSvc)
		syncScheduler.Start()
		// 把新同步服务注入到 user 模块的兼容入口
		userSvc.SetSyncOrgDelegator(user.NewSyncOrgAdapter(syncSvc))
	}

	// ============ HTTP ============
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), logger.GinMiddleware(loggr), corsMiddleware())

	registerRoutes(r, &Deps{
		Cfg: cfg, DS: ds, RDB: rdb, Log: loggr,
		RuleHandler:   ruleHandler,
		AuthHandler:   authHandler,
		UserHandler:   userHandler,
		SyncHandler:   syncHandler,
		Blocklist:     blocklist,
		SyncScheduler: syncScheduler,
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

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

// Deps 装配路由所需的依赖。
type Deps struct {
	Cfg           *config.Config
	DS            *db.DataSourceManager
	RDB           *redisx.Client
	Log           logger.Logger
	RuleHandler   *ruleengine.Handler
	AuthHandler   *auth.Handler
	UserHandler   *user.Handler
	SyncHandler   *dingtalk_sync.Handler
	Blocklist     *auth.Blocklist
	SyncScheduler *dingtalk_sync.Scheduler
}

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
	// 钉钉同步：部门 / 日志 / 调度（要求 admin）
	if d.SyncHandler != nil {
		admin := protected.Group("", auth.RequireRole("admin"))
		d.SyncHandler.Register(admin)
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