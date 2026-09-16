package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/lib/pq"
)

func main() {
	dsn := "host=10.67.206.150 port=5432 user=postgres password=123456 dbname=sat_telemetry_center sslmode=disable"
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		fmt.Println("open err:", err)
		os.Exit(1)
	}

	fmt.Println("=== departments with parent ===")
	rows, _ := db.Query(`SELECT id, ding_dept_id, name, parent_ding_dept_id, parent_id, level FROM departments WHERE deleted_at IS NULL ORDER BY level, ding_dept_id`)
	if rows != nil {
		for rows.Next() {
			var id, dingID, parentDingID, parentID sql.NullInt64
			var name string
			var level int
			rows.Scan(&id, &dingID, &name, &parentDingID, &parentID, &level)
			fmt.Printf("  level=%d id=%v ding=%v parent_ding=%v parent_id=%v name=%s\n",
				level, id.Int64, dingID.Int64, parentDingID.Int64, parentID.Int64, name)
		}
		rows.Close()
	}
}
