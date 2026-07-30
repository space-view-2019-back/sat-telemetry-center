// 建库脚本：在 PostgreSQL 中创建应用数据库（若不存在）。
// 使用：go run scripts/create_db.go
package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/lib/pq"
)

func main() {
	dsn := getenv("DB_ADMIN_DSN", "host=127.0.0.1 port=5432 user=postgres password=postgres dbname=postgres sslmode=disable")
	dbName := getenv("DB_NAME", "sat_telemetry")

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("open: %v", err)
	}
	defer db.Close()

	var exists bool
	if err := db.QueryRow("SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", dbName).Scan(&exists); err != nil {
		log.Fatalf("check: %v", err)
	}
	if exists {
		fmt.Printf("database %q already exists\n", dbName)
		return
	}
	if _, err := db.Exec(fmt.Sprintf("CREATE DATABASE %q", dbName)); err != nil {
		log.Fatalf("create: %v", err)
	}
	fmt.Printf("database %q created\n", dbName)
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
