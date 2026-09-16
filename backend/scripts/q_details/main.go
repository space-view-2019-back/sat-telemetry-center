package main

import (
	"database/sql"
	"fmt"

	_ "github.com/lib/pq"
)

func main() {
	dsn := "host=10.67.206.150 port=5432 user=postgres password=123456 dbname=sat_telemetry_center sslmode=disable"
	db, _ := sql.Open("postgres", dsn)

	rows, _ := db.Query(`SELECT COUNT(*) FROM departments`)
	for rows.Next() {
		var n int
		rows.Scan(&n)
		fmt.Println("count =", n)
	}
	rows.Close()

	rows2, _ := db.Query(`SELECT COUNT(*) FROM departments WHERE deleted_at IS NULL`)
	for rows2.Next() {
		var n int
		rows2.Scan(&n)
		fmt.Println("alive =", n)
	}
	rows2.Close()

	rows3, _ := db.Query(`SELECT COUNT(*) FROM departments WHERE status = 1 AND deleted_at IS NULL`)
	for rows3.Next() {
		var n int
		rows3.Scan(&n)
		fmt.Println("active =", n)
	}
	rows3.Close()

	rows4, _ := db.Query(`SELECT COUNT(DISTINCT ding_dept_id) FROM departments WHERE deleted_at IS NULL`)
	for rows4.Next() {
		var n int
		rows4.Scan(&n)
		fmt.Println("distinct ding_dept_id alive =", n)
	}
	rows4.Close()

	// 看所有 deleted_at 不为 NULL 的（软删的）
	rows5, _ := db.Query(`SELECT COUNT(*) FROM departments WHERE deleted_at IS NOT NULL`)
	for rows5.Next() {
		var n int
		rows5.Scan(&n)
		fmt.Println("soft-deleted =", n)
	}
	rows5.Close()

	// 看 status=0 的（停用的）
	rows6, _ := db.Query(`SELECT COUNT(*) FROM departments WHERE status = 0 AND deleted_at IS NULL`)
	for rows6.Next() {
		var n int
		rows6.Scan(&n)
		fmt.Println("inactive alive =", n)
	}
	rows6.Close()

	// 看全部 ding_dept_id
	fmt.Println("\n=== ALL ding_dept_ids ===")
	rows7, _ := db.Query(`SELECT ding_dept_id, status, deleted_at FROM departments ORDER BY id`)
	cnt := 0
	for rows7.Next() {
		var dingID int64
		var status int
		var deletedAt sql.NullTime
		rows7.Scan(&dingID, &status, &deletedAt)
		cnt++
		fmt.Printf("  ding=%d status=%d deleted=%v\n", dingID, status, deletedAt.Valid)
	}
	rows7.Close()
	fmt.Printf("total listed = %d\n", cnt)
}
