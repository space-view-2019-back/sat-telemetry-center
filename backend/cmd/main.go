// Package main 启动 HTTP 服务。
package main

import (
	"log"

	"sat-telemetry-eval/backend/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatalf("server exited with error: %v", err)
	}
}
