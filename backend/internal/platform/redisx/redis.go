// Package redisx 提供 Redis 客户端封装。
package redisx

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Client 是 redis.Client 的别名。
type Client = redis.Client

// PasswordSupplier 可选密码源；nil 表示无密码。
type PasswordSupplier interface {
	Password() string
}

// Open 创建 Redis 客户端并执行 PING 校验。
func Open(cfg interface{ Addr() string }, pwd ...string) (*Client, error) {
	password := ""
	if len(pwd) > 0 {
		password = pwd[0]
	} else if ps, ok := cfg.(PasswordSupplier); ok {
		password = ps.Password()
	}
	c := redis.NewClient(&redis.Options{
		Addr:        cfg.Addr(),
		Password:    password,
		DialTimeout: 5 * time.Second,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Ping(ctx).Err(); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return c, nil
}
