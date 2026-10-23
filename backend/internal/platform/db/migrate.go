package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sat-telemetry-eval/backend/internal/platform/config"
	"strings"
	"time"
)

// PG 迁移文件名白名单（按依赖顺序）。
//
// 这些脚本全部使用 CREATE TABLE IF NOT EXISTS / ADD COLUMN IF NOT EXISTS /
// ON CONFLICT DO NOTHING，可以安全重复执行。
// 004_snowflake_ids.sql 是幂等的 ALTER，用于把已有 SERIAL 列改为 BIGINT。
// 005_fix_ding_id_unique_index.sql 修复钉钉登录 UpsertByDingID 的 ON CONFLICT 报错
// （PG 不支持把部分唯一索引作为 ON CONFLICT 的 conflict target）。
// 006_fix_departments_ding_dept_id_unique_index.sql 同 005，但针对 departments.ding_dept_id。
var pgMigrationFiles = []string{
	"001_init.sql",
	"002_users_login.sql",
	"003_create_departments_and_sync_tables.sql",
	"004_snowflake_ids.sql",
	"005_fix_ding_id_unique_index.sql",
	"006_fix_departments_ding_dept_id_unique_index.sql",
	"007_interpretation_init.sql",
	// 008_interpretation_tdengine.sql 是 TDengine 脚本（含 CREATE STABLE），
	// 不能在 PostgreSQL 自动迁移里跑；通过 `taos -f ...` 手动执行。
	"009_judge_engine_init.sql",
	// 010_param_detail_sort_index.sql：b_param(package_id, para_code) 排序索引，按需单独执行。
	"010_param_detail_sort_index.sql",
	// 011_judge_rule_satellite.sql：judge_rule 增加 satellite_id 外键列 + 索引。
	"011_judge_rule_satellite.sql",
	// 012_: 预留
	// 013_instruction_and_sync_type.sql：指令组/指令表 + 同步日志 sync_type 字段。
	"013_instruction_and_sync_type.sql",
	"014_instruction_send_log.sql",
	// 015_fault_disposal_init.sql：故障处置流程配置（身份 + 不可变修订版本 + 参数引用，共 3 张表）。
	"015_fault_disposal_init.sql",
	// 016_fault_disposal_satellite.sql：fault_disposal 增加目标卫星外键列 + 部分索引。
	"016_fault_disposal_satellite.sql",
	// 017_fault_disposal_flow_count.sql：fault_disposal 增加判读 / 指令数冗余计数列。
	"017_fault_disposal_flow_count.sql",
	// 018_fault_disposal_unique_active.sql：故障编号唯一约束改为部分唯一索引（仅约束未删除行）。
	"018_fault_disposal_unique_active.sql",
	// 019_daily_report.sql：每日判读报告配置（本地功能，编号避让故障处置 015–018）。
	"019_daily_report.sql",
}

// MigrationDir 返回 PG 迁移目录。
//
// 解析优先级：
//  1. 环境变量 MIGRATION_DIR
//  2. 当前工作目录下的 migrations/
//
// 找不到时返回 error，由上层决定是否阻断启动。
func MigrationDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("MIGRATION_DIR")); v != "" {
		if _, err := os.Stat(v); err == nil {
			return v, nil
		} else {
			return "", fmt.Errorf("MIGRATION_DIR not found: %s: %w", v, err)
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(cwd, "migrations")
	if info, err := os.Stat(candidate); err == nil && info.IsDir() {
		return candidate, nil
	}
	// 从 cwd 向上逐级查找 migrations/ 目录，
	// 兼容从 backend/cmd 等子目录启动的情况。
	dir := cwd
	for {
		cand := filepath.Join(dir, "migrations")
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("migrations dir not found (cwd=%s, MIGRATION_DIR unset)", cwd)
}

// EnsurePostgresDatabase 确认目标数据库存在；不存在则自动创建。
//
// 依赖：postgres superuser 账号（与 datasource.primary 同账号）。
// 流程：
//   - 用同名账号连到 postgres 默认管理库
//   - SELECT 1 FROM pg_database WHERE datname = target
//   - 若不存在则 CREATE DATABASE target
//
// 注意：PostgreSQL 不支持在事务中 CREATE DATABASE，所以这里每条 SQL 都单独提交。
func EnsurePostgresDatabase(cfg config.PostgresConfig) error {
	if cfg.Host == "" || cfg.Name == "" {
		return errors.New("primary datasource config missing (host/name)")
	}
	adminDSN := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=postgres sslmode=%s",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.SSLMode,
	)
	admin, err := sql.Open("postgres", adminDSN)
	if err != nil {
		return fmt.Errorf("open admin: %w", err)
	}
	defer admin.Close()

	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := admin.PingContext(pingCtx); err != nil {
		return fmt.Errorf("ping admin: %w", err)
	}

	var exists bool
	if err := admin.QueryRowContext(pingCtx,
		`SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)`, cfg.Name,
	).Scan(&exists); err != nil {
		return fmt.Errorf("check database: %w", err)
	}
	if exists {
		return nil
	}

	if _, err := admin.ExecContext(pingCtx,
		fmt.Sprintf(`CREATE DATABASE "%s"`, cfg.Name),
	); err != nil {
		return fmt.Errorf("create database: %w", err)
	}
	return nil
}

// RunPGMigrations 按顺序执行 migrations/*.sql。
//
// 每条 SQL 单独执行（PostgreSQL DDL 不能在事务中混跑）；
// 任何一条失败立即返回错误，由上层决定阻断启动。
// 已应用的迁移因为 IF NOT EXISTS / ON CONFLICT DO NOTHING 是幂等的。
func RunPGMigrations(ctx context.Context, pool *sql.DB, dir string) error {
	if pool == nil {
		return errors.New("nil pool")
	}
	for _, name := range pgMigrationFiles {
		full := filepath.Join(dir, name)
		raw, err := os.ReadFile(full)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if _, err := pool.ExecContext(ctx, string(raw)); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
	}
	return nil
}
