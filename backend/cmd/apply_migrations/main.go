package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/lib/pq"
)

func main() {
	dir := "migrations"
	if v := os.Getenv("MIGRATION_DIR"); v != "" {
		dir = v
	}
	dsn := "host=10.67.206.150 port=5432 user=postgres password=123456 dbname=sat_telemetry_center sslmode=disable"
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		fmt.Fprintln(os.Stderr, "ping:", err)
		os.Exit(1)
	}
	files := []string{"001_init.sql", "002_users_login.sql", "003_create_departments_and_sync_tables.sql"}
	for _, f := range files {
		path := dir + "/" + f
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read", f, err)
			os.Exit(1)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			fmt.Fprintln(os.Stderr, "exec", f, err)
			os.Exit(1)
		}
		fmt.Println("applied:", f)
	}
}
