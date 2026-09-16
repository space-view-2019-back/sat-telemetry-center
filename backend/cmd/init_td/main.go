// Package main 初始化 TDengine 卫星遥测库（幂等）。
//
// 用法：
//   go run ./cmd/init_td
// 环境变量（覆盖 dev.yaml 默认值，便于跨环境）：
//   TD_HOST        默认 10.67.206.150
//   TD_REST_PORT   默认 6041（TDengine 3.x REST 端口）
//   TD_USER        默认 root
//   TD_PASSWORD    默认 SpaceView2019@TD
//   TD_DB          默认 space_fusion_satellite
//   TD_DRY_RUN=1   仅打印 SQL，不真正执行
//
// 行为：
//   1) 通过 REST `SHOW DATABASES` 检查目标库是否存在；
//   2) 不存在则执行 `CREATE DATABASE IF NOT EXISTS`（含合理默认参数）；
//   3) 创建 STABLE `telemetry_samples(ts TIMESTAMP, value DOUBLE) TAGS(satellite_id, param)`；
//   4) 幂等：所有 DDL 全部使用 IF NOT EXISTS。
//
// 注意：本工具不写入任何业务数据；示例子表不在此处创建，避免污染既有库
// （示例子表见 migrations/td_init.sql 的第 3 段，按需手动执行）。
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type tdClient struct {
	host   string
	port   int
	user   string
	pass   string
	db     string
	http   *http.Client
	auth   string
	dryRun bool
}

func newClient() *tdClient {
	getEnv := func(k, def string) string {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
		return def
	}
	c := &tdClient{
		host:   getEnv("TD_HOST", "10.67.206.150"),
		port:   6041,
		user:   getEnv("TD_USER", "root"),
		pass:   getEnv("TD_PASSWORD", "SpaceView2019@TD"),
		db:     getEnv("TD_DB", "space_fusion_satellite"),
		http:   &http.Client{Timeout: 60 * time.Second},
		dryRun: os.Getenv("TD_DRY_RUN") == "1",
	}
	if p := os.Getenv("TD_REST_PORT"); p != "" {
		var port int
		_, _ = fmt.Sscanf(p, "%d", &port)
		if port > 0 {
			c.port = port
		}
	}
	c.auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(c.user+":"+c.pass))
	return c
}

func (c *tdClient) baseURL() string {
	return fmt.Sprintf("http://%s:%d", c.host, c.port)
}

// exec 执行单条 SQL；返回 (rowsAffected, code, desc, error)。
func (c *tdClient) exec(ctx context.Context, db, sqlText string) (int64, int, string, error) {
	sqlText = strings.TrimSpace(sqlText)
	if !strings.HasSuffix(sqlText, ";") {
		sqlText += ";"
	}
	if c.dryRun {
		log.Printf("[DRY-RUN] %s%s", func() string {
			if db != "" {
				return db + "."
			}
			return ""
		}(), sqlText)
		return 0, 0, "", nil
	}
	endpoint := "/rest/sql"
	if db != "" {
		endpoint = "/rest/sql/" + url.PathEscape(db)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL()+endpoint, bytes.NewBufferString(sqlText))
	if err != nil {
		return 0, -1, "", err
	}
	req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	req.Header.Set("Authorization", c.auth)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, -1, "", fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return 0, resp.StatusCode, string(body), fmt.Errorf("http %d: %s", resp.StatusCode, body)
	}
	var out struct {
		Code int    `json:"code"`
		Desc string `json:"desc"`
		Data [][]any `json:"data"`
		Rows int    `json:"rows"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return 0, -1, "", fmt.Errorf("decode: %w (raw=%s)", err, string(body))
	}
	if out.Code != 0 {
		return 0, out.Code, out.Desc, fmt.Errorf("tdengine code=%d desc=%s", out.Code, out.Desc)
	}
	// 对于写操作，data 通常是 [[affected_rows]]；读操作是行数据。我们不强依赖。
	return int64(out.Rows), out.Code, out.Desc, nil
}

func main() {
	c := newClient()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	log.Printf("target = http://%s:%d  user=%s db=%s  dryRun=%v", c.host, c.port, c.user, c.db, c.dryRun)

	// 1) SHOW DATABASES：连通性 + 现状查看
	rows, code, desc, err := c.exec(ctx, "", "SHOW DATABASES")
	if err != nil {
		log.Fatalf("connect failed (code=%d): %v", code, err)
	}
	log.Printf("connect ok, SHOW DATABASES rows=%d", rows)
	_ = desc

	// 2) CREATE DATABASE（幂等）
	createDB := fmt.Sprintf(`CREATE DATABASE IF NOT EXISTS %s
		VGROUPS 4
		PRECISION 'ms'
		REPLICA 1
		BUFFER 64
		CACHEMODEL 'last_value'
		CACHESIZE 16
		DURATION 10
		KEEP 30
		WAL_LEVEL 1
		WAL_FSYNC_PERIOD 3000
		SINGLE_STABLE 0`, c.db)
	if _, code, desc, err := c.exec(ctx, "", createDB); err != nil {
		log.Fatalf("create database failed (code=%d desc=%s): %v", code, desc, err)
	} else {
		log.Printf("ensure database '%s' ok", c.db)
	}

	// 3) CREATE STABLE（幂等；列结构与后端 repo.go 保持一致）
	// 注意：value 是 TDengine 保留字（聚合函数），列名改用 sample_value。
	// BINARY 在 3.x 中支持，但跨版本兼容性不如 VARCHAR 稳定。
	// 服务端偶发 979（leader restoring）时，进行有限重试。
	createStable := fmt.Sprintf(`CREATE STABLE IF NOT EXISTS %s.telemetry_samples (
		ts           TIMESTAMP,
		sample_value DOUBLE
	) TAGS (
		satellite_id VARCHAR(64),
		param        VARCHAR(64)
	)`, c.db)
	var lastErr error
	var lastCode int
	var lastDesc string
	for attempt := 1; attempt <= 3; attempt++ {
		_, code, desc, err := c.exec(ctx, "", createStable)
		if err == nil {
			log.Printf("ensure stable '%s.telemetry_samples' ok (attempt %d)", c.db, attempt)
			lastErr = nil
			break
		}
		lastErr, lastCode, lastDesc = err, code, desc
		log.Printf("create stable attempt %d failed (code=%d desc=%s): %v", attempt, code, desc, err)
		if attempt < 3 {
			time.Sleep(5 * time.Second)
		}
	}
	if lastErr != nil {
		log.Fatalf("create stable failed after retries (code=%d desc=%s): %v", lastCode, lastDesc, lastErr)
	}

	// 4) 验证：SHOW STABLES
	rows, code, desc, err = c.exec(ctx, c.db, "SHOW STABLES")
	if err != nil {
		log.Fatalf("verify SHOW STABLES failed (code=%d): %v", code, err)
	}
	log.Printf("SHOW STABLES rows=%d desc=%s", rows, desc)
	log.Printf("TDengine init finished.")
}
