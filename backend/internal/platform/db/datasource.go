// Package db 提供多数据源管理能力。
//
// 通过 DataSourceManager 可以同时持有 PG（基础库）和 TDengine（时序库）
// 两类不同驱动，调用方通过 Name() 获取对应的句柄，避免在业务代码里硬编码驱动类型。
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "github.com/lib/pq"
	"github.com/jmoiron/sqlx"

	"sat-telemetry-eval/backend/internal/platform/config"
	"sat-telemetry-eval/backend/internal/platform/tdengine"
)

// 常量定义多数据源的逻辑名称。
const (
	// NamePrimary 基础业务库（PostgreSQL）。
	NamePrimary = "primary"
	// NameTelemetry 时序库（TDengine）。
	NameTelemetry = "telemetry"
	// NameJudge 判读配置库（SQL Server）。
	NameJudge = "judge"
)

// SQLExecutor 任何能执行 SQL 的句柄统一接口。
type SQLExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryxContext(ctx context.Context, query string, args ...any) (*sqlx.Rows, error)
}

// DataSourceManager 维护多数据源。
type DataSourceManager struct {
	pg     *sqlx.DB
	td     *tdengine.Client
	judge  *sql.DB
	dsn    map[string]string
}

// NewDataSourceManager 根据配置打开所有数据源。
func NewDataSourceManager(cfg config.DataSourceGroup) (*DataSourceManager, error) {
	mgr := &DataSourceManager{dsn: map[string]string{}}
	if cfg.Primary.Host != "" {
		pg, err := OpenPostgres(cfg.Primary)
		if err != nil {
			return nil, fmt.Errorf("open primary: %w", err)
		}
		mgr.pg = pg
		mgr.dsn[NamePrimary] = "postgres"
	}
	if cfg.Telemetry.Host != "" || cfg.Telemetry.URL != "" {
		td := tdengine.NewClient(cfg.Telemetry.RESTBase())
		td.SetAuth(cfg.Telemetry.User, cfg.Telemetry.Password, cfg.Telemetry.DB)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := td.Ping(ctx); err != nil {
			return nil, fmt.Errorf("open telemetry: %w", err)
		}
		mgr.td = td
		mgr.dsn[NameTelemetry] = "tdengine"
	}
	if cfg.Judge.Enabled && cfg.Judge.Host != "" {
		judgeDB, err := OpenJudgeSQLServer(cfg.Judge)
		if err != nil {
			// 判读库为可选依赖：连接失败不阻断主服务启动，日报相关接口返回空/明确错误
			fmt.Printf("[datasource] open judge sqlserver failed: %v (daily-report metadata disabled)\n", err)
		} else {
			mgr.judge = judgeDB
			mgr.dsn[NameJudge] = "sqlserver"
		}
	}
	return mgr, nil
}

// PG 返回 PostgreSQL 句柄。
func (m *DataSourceManager) PG() *sqlx.DB { return m.pg }

// TD 返回 TDengine 客户端。
func (m *DataSourceManager) TD() *tdengine.Client { return m.td }

// Judge 返回判读库 SQL Server 句柄（未启用时为 nil）。
func (m *DataSourceManager) Judge() *sql.DB { return m.judge }

// Has 判断某个数据源是否已注册。
func (m *DataSourceManager) Has(name string) bool {
	_, ok := m.dsn[name]
	return ok
}

// Driver 返回数据源对应的驱动名（postgres / tdengine / sqlserver / 未注册返回空）。
func (m *DataSourceManager) Driver(name string) string {
	return m.dsn[name]
}

// Names 返回已注册的数据源名称。
func (m *DataSourceManager) Names() []string {
	out := make([]string, 0, len(m.dsn))
	for k := range m.dsn {
		out = append(out, k)
	}
	return out
}

// Close 关闭所有数据源。
func (m *DataSourceManager) Close() {
	if m.pg != nil {
		_ = m.pg.Close()
	}
	if m.td != nil {
		_ = m.td.Close()
	}
	if m.judge != nil {
		_ = m.judge.Close()
	}
}

// ErrUnknownDataSource 在请求了未配置的数据源时返回。
var ErrUnknownDataSource = errors.New("unknown data source")
