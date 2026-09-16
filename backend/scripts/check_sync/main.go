// 临时：查询 dingtalk_sync_logs 与 departments / users 表状态
package main

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/lib/pq"
)

func main() {
	dsn := "host=10.67.206.150 port=5432 user=postgres password=123456 dbname=sat_telemetry_center sslmode=disable"
	if v := os.Getenv("DSN"); v != "" {
		dsn = v
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		fmt.Println("open err:", err)
		os.Exit(1)
	}
	defer db.Close()

	fmt.Println("=== dingtalk_sync_logs (latest 5) ===")
	rows, err := db.Query(`SELECT id, sync_type, status, start_at, end_at,
		total_departments, synced_departments, failed_departments,
		total_users, synced_users, failed_users, deactivated_users,
		COALESCE(error_message,''),
		COALESCE(details, '{}')
		FROM dingtalk_sync_logs ORDER BY id DESC LIMIT 5`)
	if err != nil {
		fmt.Println("logs query err:", err)
	} else {
		for rows.Next() {
			var id, syncType, status string
			var started, ended sql.NullTime
			var td, sd, fd, tu, su, fu, du int
			var msg, details string
			rows.Scan(&id, &syncType, &status, &started, &ended,
				&td, &sd, &fd, &tu, &su, &fu, &du, &msg, &details)
			fmt.Printf("  id=%s type=%s status=%s\n", id, syncType, status)
			fmt.Printf("    started=%v ended=%v\n", started.Time, ended.Time)
			fmt.Printf("    depts: total=%d synced=%d failed=%d\n", td, sd, fd)
			fmt.Printf("    users: total=%d synced=%d failed=%d deactivated=%d\n", tu, su, fu, du)
			if msg != "" {
				fmt.Printf("    err: %s\n", msg)
			}
			if details != "{}" {
				dn := len(details)
				if dn > 500 {
					dn = 500
				}
				fmt.Printf("    details[truncated]: %s\n", details[:dn])
			}
		}
		rows.Close()
	}

	// 检查 running 中的 sync（孤儿）
	var runningN int
	if err := db.QueryRow(`SELECT COUNT(*) FROM dingtalk_sync_logs WHERE status = 'running'`).Scan(&runningN); err == nil {
		fmt.Printf("=== running syncs: %d ===\n", runningN)
		rows2, _ := db.Query(`SELECT id, start_at FROM dingtalk_sync_logs WHERE status = 'running'`)
		if rows2 != nil {
			for rows2.Next() {
				var id string
				var started time.Time
				rows2.Scan(&id, &started)
				fmt.Printf("  orphan id=%s started=%v (now minus start=%v)\n", id, started, time.Since(started))
			}
			rows2.Close()
		}
	}

	fmt.Println("=== departments count ===")
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM departments`).Scan(&n); err == nil {
		fmt.Println("  total =", n)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM departments WHERE status=1 AND deleted_at IS NULL`).Scan(&n); err == nil {
		fmt.Println("  active =", n)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM departments WHERE status=0 AND deleted_at IS NULL`).Scan(&n); err == nil {
		fmt.Println("  inactive =", n)
	}
	fmt.Println("=== departments by status (含 deleted) ===")
	rowsDS, _ := db.Query(`SELECT status, deleted_at IS NULL AS is_alive, COUNT(*) FROM departments GROUP BY status, deleted_at IS NULL ORDER BY status`)
	if rowsDS != nil {
		for rowsDS.Next() {
			var s int
			var alive bool
			var cnt int
			rowsDS.Scan(&s, &alive, &cnt)
			fmt.Printf("  status=%d alive=%v count=%d\n", s, alive, cnt)
		}
		rowsDS.Close()
	}
	fmt.Println("=== departments indexes ===")
	rowsIdx, _ := db.Query(`SELECT indexname, indexdef FROM pg_indexes WHERE tablename='departments'`)
	if rowsIdx != nil {
		for rowsIdx.Next() {
			var name, def string
			rowsIdx.Scan(&name, &def)
			fmt.Printf("  %s: %s\n", name, def)
		}
		rowsIdx.Close()
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM departments`).Scan(&n); err == nil {
		fmt.Println("  rows total =", n)
	}
	fmt.Println("=== departments id range ===")
	var maxID int
	if err := db.QueryRow(`SELECT MIN(id), MAX(id) FROM departments`).Scan(&n, &maxID); err == nil {
		fmt.Printf("  id range: %d..%d\n", n, maxID)
	}
	fmt.Println("=== ALL departments detail (id, ding_dept_id, name) ===")
	rowsAll, _ := db.Query(`SELECT id, ding_dept_id, name FROM departments ORDER BY id`)
	if rowsAll != nil {
		for rowsAll.Next() {
			var id, dingID int64
			var name string
			rowsAll.Scan(&id, &dingID, &name)
			fmt.Printf("  db_id=%d ding_dept_id=%d name=%s\n", id, dingID, name)
		}
		rowsAll.Close()
	}
	fmt.Println("=== departments with distinct ding_dept_id ===")
	if err := db.QueryRow(`SELECT COUNT(DISTINCT ding_dept_id) FROM departments`).Scan(&n); err == nil {
		fmt.Println("  distinct ding ids =", n)
	}
	fmt.Println("=== sample departments ===")
	rowsSamp, _ := db.Query(`SELECT ding_dept_id, name, status FROM departments ORDER BY id LIMIT 5`)
	if rowsSamp != nil {
		for rowsSamp.Next() {
			var dingID int64
			var name string
			var status int
			rowsSamp.Scan(&dingID, &name, &status)
			fmt.Printf("  ding=%d name=%s status=%d\n", dingID, name, status)
		}
		rowsSamp.Close()
	}

	fmt.Println("=== users count ===")
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err == nil {
		fmt.Println("  total =", n)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE status=1 AND deleted_at IS NULL`).Scan(&n); err == nil {
		fmt.Println("  active =", n)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE last_sync_time IS NOT NULL`).Scan(&n); err == nil {
		fmt.Println("  synced from dingtalk =", n)
	}
}
