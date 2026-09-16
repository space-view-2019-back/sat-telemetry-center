// Package outbox 提供判读中心 Outbox dispatcher。
package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"time"

	"sat-telemetry-eval/backend/internal/modules/judge"
	"sat-telemetry-eval/backend/internal/modules/judge/index"
)

// Dispatcher 轮询拉取 PENDING/FAILED 事件，幂等消费。
type Dispatcher struct {
	repo       *judge.Repository
	index      index.RuleIndex
	poll       time.Duration
	batch      int
	maxRetries int
}

// NewDispatcher 构造。
func NewDispatcher(repo *judge.Repository, idx index.RuleIndex, poll time.Duration, batch int) *Dispatcher {
	if poll <= 0 {
		poll = 2 * time.Second
	}
	if batch <= 0 {
		batch = 50
	}
	return &Dispatcher{
		repo:       repo,
		index:      idx,
		poll:       poll,
		batch:      batch,
		maxRetries: 5,
	}
}

// Run 启动循环（同步阻塞）；ctx 取消时退出。
func (d *Dispatcher) Run(ctx context.Context) error {
	t := time.NewTicker(d.poll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			_ = d.Tick(ctx)
		}
	}
}

// Tick 单次拉取与处理。
func (d *Dispatcher) Tick(ctx context.Context) error {
	rows, err := d.repo.FetchPendingOutbox(ctx, d.batch)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := d.handle(ctx, r); err != nil {
			next := time.Now().Add(backoff(r.RetryCount))
			_ = d.repo.MarkOutboxFailed(ctx, r.ID, next)
			continue
		}
		_ = d.repo.MarkOutboxPublished(ctx, r.ID)
	}
	return nil
}

// handle 单条事件：解析 payload → 改 Redis 索引。
func (d *Dispatcher) handle(ctx context.Context, r judge.OutboxRow) error {
	var payload struct {
		RuleID     int64                  `json:"ruleId"`
		RevisionID int64                  `json:"revisionId"`
		RuleCode   string                 `json:"ruleCode"`
		TenantID   string                 `json:"tenantId"`
		Current    map[string]int         `json:"current"`
		Previous   map[string]int         `json:"previous"`
		Scopes     []map[string]string    `json:"scopes"`
	}
	if err := json.Unmarshal(r.PayloadJSON, &payload); err != nil {
		return fmt.Errorf("payload: %w", err)
	}
	if payload.TenantID == "" {
		return fmt.Errorf("missing tenantId")
	}
	switch r.EventType {
	case "RULE_PUBLISHED":
		return d.applyPublished(ctx, payload)
	case "RULE_DISABLED", "RULE_DELETED":
		return d.removeIndex(ctx, payload)
	default:
		return fmt.Errorf("unknown event: %s", r.EventType)
	}
}

func (d *Dispatcher) applyPublished(ctx context.Context, p struct {
	RuleID     int64               `json:"ruleId"`
	RevisionID int64               `json:"revisionId"`
	RuleCode   string              `json:"ruleCode"`
	TenantID   string              `json:"tenantId"`
	Current    map[string]int      `json:"current"`
	Previous   map[string]int      `json:"previous"`
	Scopes     []map[string]string `json:"scopes"`
}) error {
	for code := range p.Current {
		if err := d.index.Add(ctx, p.TenantID, index.WildcardDevice, code, p.RevisionID); err != nil {
			return err
		}
	}
	for code := range p.Previous {
		if err := d.index.Add(ctx, p.TenantID, index.WildcardDevice, code, p.RevisionID); err != nil {
			return err
		}
	}
	for _, sc := range p.Scopes {
		st := sc["scopeType"]
		sv := sc["scopeValue"]
		if st == "" || sv == "" {
			continue
		}
		if st == "ALL_DEVICES" {
			sv = index.WildcardDevice
		}
		for code := range p.Current {
			if err := d.index.Add(ctx, p.TenantID, sv, code, p.RevisionID); err != nil {
				return err
			}
		}
		for code := range p.Previous {
			if err := d.index.Add(ctx, p.TenantID, sv, code, p.RevisionID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *Dispatcher) removeIndex(ctx context.Context, p struct {
	RuleID     int64               `json:"ruleId"`
	RevisionID int64               `json:"revisionId"`
	RuleCode   string              `json:"ruleCode"`
	TenantID   string              `json:"tenantId"`
	Current    map[string]int      `json:"current"`
	Previous   map[string]int      `json:"previous"`
	Scopes     []map[string]string `json:"scopes"`
}) error {
	for code := range p.Current {
		_ = d.index.Remove(ctx, p.TenantID, index.WildcardDevice, code, p.RevisionID)
		for _, sc := range p.Scopes {
			sv := sc["scopeValue"]
			if sc["scopeType"] == "ALL_DEVICES" {
				sv = index.WildcardDevice
			}
			_ = d.index.Remove(ctx, p.TenantID, sv, code, p.RevisionID)
		}
	}
	for code := range p.Previous {
		_ = d.index.Remove(ctx, p.TenantID, index.WildcardDevice, code, p.RevisionID)
		for _, sc := range p.Scopes {
			sv := sc["scopeValue"]
			if sc["scopeType"] == "ALL_DEVICES" {
				sv = index.WildcardDevice
			}
			_ = d.index.Remove(ctx, p.TenantID, sv, code, p.RevisionID)
		}
	}
	return nil
}

// backoff 指数退避（截断在 60s），加 0~1s 抖动避免雪崩。
func backoff(retry int) time.Duration {
	if retry < 0 {
		retry = 0
	}
	d := time.Duration(math.Pow(2, float64(retry))) * time.Second
	if d > 60*time.Second {
		d = 60 * time.Second
	}
	return d + time.Duration(rand.Intn(1000))*time.Millisecond
}
