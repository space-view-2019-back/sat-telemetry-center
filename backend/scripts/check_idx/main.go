// 最终验证：测试 ON CONFLICT upsert 在两个表上都能工作。
package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

func main() {
	dsn := "host=10.67.206.150 port=5432 user=postgres password=123456 dbname=sat_telemetry_center sslmode=disable"
	db, _ := sql.Open("postgres", dsn)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 测试 1: departments
	fmt.Println("=== 1. 测试 departments ON CONFLICT ===")
	_, err := db.ExecContext(ctx,
		`INSERT INTO departments (id, ding_dept_id, name, parent_ding_dept_id, parent_id, level, order_num, status, created_at, updated_at)
		 VALUES ($1, $2, 'test_dept', 0, NULL, 1, 0, 1, NOW(), NOW())
		 ON CONFLICT (ding_dept_id) DO UPDATE SET name = EXCLUDED.name
		 RETURNING id`,
		time.Now().UnixNano(), 99999999)
	if err != nil {
		fmt.Println("  err:", err)
	} else {
		fmt.Println("  OK")
	}

	// 测试 2: users
	fmt.Println("=== 2. 测试 users ON CONFLICT ===")
	_, err = db.ExecContext(ctx,
		`INSERT INTO users (id, username, role, ding_id, status, created_at, updated_at)
		 VALUES ($1, $2, 'user', $3, 1, NOW(), NOW())
		 ON CONFLICT (ding_id) DO UPDATE SET updated_at = NOW()
		 RETURNING id`,
		time.Now().UnixNano(), "test_user_ding_001", "test_union_001")
	if err != nil {
		fmt.Println("  err:", err)
	} else {
		fmt.Println("  OK")
	}

	// 清理
	fmt.Println()
	fmt.Println("=== 清理 ===")
	_, _ = db.ExecContext(ctx, `DELETE FROM departments WHERE ding_dept_id = 99999999`)
	_, _ = db.ExecContext(ctx, `DELETE FROM users WHERE username = 'test_user_ding_001'`)
	fmt.Println("OK")
}
