// Package tdengine 提供 TDengine 的轻量 HTTP/REST 客户端。
//
// TDengine 提供三类接入方式：原生协议（taosd）、REST（/rest/sql）、WebSocket。
// 本服务使用 REST 接口，零依赖、跨平台、易于容器化部署。
// 适合规则引擎按需查询、离线分析等场景；高频写入建议改用原生或 WebSocket。
package tdengine

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client 是 TDengine REST 客户端。
type Client struct {
	base    string
	user    string
	pass    string
	db      string
	http    *http.Client
	authHdr string
}

// NewClient 构造一个客户端（不会立刻发起连接）。
func NewClient(baseURL string) *Client {
	return &Client{
		base: strings.TrimRight(baseURL, "/"),
		http: &http.Client{Timeout: 30 * time.Second},
	}
}

// SetAuth 设置登录用户、密码与默认数据库。
func (c *Client) SetAuth(user, pass, db string) {
	c.user = user
	c.pass = pass
	c.db = db
	c.authHdr = "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
}

// WithDB 设置默认数据库并返回 client（链式）。
func (c *Client) WithDB(db string) *Client { c.db = db; return c }

// DB 返回默认数据库。
func (c *Client) DB() string { return c.db }

// Ping 调用 `SHOW DATABASES` 验证连通性。
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Execute(ctx, "SHOW DATABASES")
	return err
}

// Close 关闭底层 HTTP 客户端。
func (c *Client) Close() error {
	c.http.CloseIdleConnections()
	return nil
}

// Column 是 TDengine 返回的列描述。
type Column struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Len  int    `json:"length"`
}

// Result 是 TDengine SQL 响应。
type Result struct {
	Status     string          `json:"status"`
	Head       []string        `json:"head"`
	ColumnMeta []Column        `json:"column_meta"`
	Data       [][]any         `json:"data"`
	Rows       int             `json:"rows"`
	Code       int             `json:"code"`
	Message    string          `json:"desc"`
	Raw        json.RawMessage `json:"-"`
}

// Execute 执行 SQL 并返回结果。默认绑定到 client.db。
func (c *Client) Execute(ctx context.Context, sql string) (*Result, error) {
	return c.ExecuteIn(ctx, c.db, sql)
}

// ExecuteIn 在指定数据库上执行 SQL。
func (c *Client) ExecuteIn(ctx context.Context, db, sql string) (*Result, error) {
	if !strings.HasSuffix(strings.TrimSpace(sql), ";") {
		sql = strings.TrimSpace(sql) + ";"
	}
	endpoint := "/rest/sql"
	if db != "" {
		endpoint = "/rest/sql/" + url.PathEscape(db)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+endpoint, bytes.NewBufferString(sql))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	req.Header.Set("Authorization", c.authHdr)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tdengine request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("tdengine http %d: %s", resp.StatusCode, string(body))
	}
	var out Result
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode tdengine response: %w (raw=%s)", err, string(body))
	}
	if out.Status == "error" || out.Code != 0 {
		return &out, fmt.Errorf("tdengine sql error: %s", out.Message)
	}
	return &out, nil
}

// QueryRows 直接以 map 切片返回所有行，便于业务侧灵活处理。
func (c *Client) QueryRows(ctx context.Context, db, sql string) ([]map[string]any, error) {
	r, err := c.ExecuteIn(ctx, db, sql)
	if err != nil {
		return nil, err
	}
	cols := make([]string, len(r.ColumnMeta))
	for i, c := range r.ColumnMeta {
		cols[i] = c.Name
	}
	out := make([]map[string]any, 0, len(r.Data))
	for _, row := range r.Data {
		m := make(map[string]any, len(cols))
		for i, v := range row {
			if i < len(cols) {
				m[cols[i]] = v
			}
		}
		out = append(out, m)
	}
	return out, nil
}
