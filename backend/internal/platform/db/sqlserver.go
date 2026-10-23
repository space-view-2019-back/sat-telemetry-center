package db

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/microsoft/go-mssqldb"

	"sat-telemetry-eval/backend/internal/platform/config"
)

// OpenJudgeSQLServer 打开判读库 SQL Server 连接（B_JUDGE_* / B_ALGORITHM 等）。
func OpenJudgeSQLServer(cfg config.JudgeSQLServerConfig) (*sql.DB, error) {
	if !cfg.Enabled {
		return nil, fmt.Errorf("judge sqlserver disabled")
	}
	if cfg.Host == "" || cfg.Database == "" {
		return nil, fmt.Errorf("judge sqlserver host/database required")
	}
	port := cfg.Port
	if port <= 0 {
		port = 1433
	}
	dsn := fmt.Sprintf("sqlserver://%s:%s@%s:%d?database=%s&encrypt=disable",
		cfg.User, cfg.Password, cfg.Host, port, cfg.Database)
	db, err := sql.Open("sqlserver", dsn)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	maxOpen := cfg.MaxOpenConns
	if maxOpen <= 0 {
		maxOpen = 20
	}
	maxIdle := cfg.MaxIdleConns
	if maxIdle <= 0 {
		maxIdle = 5
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(time.Hour)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return db, nil
}
