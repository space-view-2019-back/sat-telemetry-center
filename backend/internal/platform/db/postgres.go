// Package db 提供 PostgreSQL 连接池。
package db

import (
	"fmt"

	_ "github.com/lib/pq"
	"github.com/jmoiron/sqlx"

	"sat-telemetry-eval/backend/internal/platform/config"
)

// Pool 是 sqlx.DB 的别名，便于在依赖注入时替换为 mock。
type Pool = sqlx.DB

// OpenPostgres 打开 PostgreSQL 连接。
func OpenPostgres(cfg config.PostgresConfig) (*Pool, error) {
	conn, err := sqlx.Connect("postgres", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	maxOpen := cfg.MaxOpenConns
	if maxOpen <= 0 {
		maxOpen = 20
	}
	maxIdle := cfg.MaxIdleConns
	if maxIdle <= 0 {
		maxIdle = 5
	}
	conn.SetMaxOpenConns(maxOpen)
	conn.SetMaxIdleConns(maxIdle)
	return conn, nil
}
