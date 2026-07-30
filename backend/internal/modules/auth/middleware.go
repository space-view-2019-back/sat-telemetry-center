package auth

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"sat-telemetry-eval/backend/internal/platform/redisx"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
	"sat-telemetry-eval/backend/internal/shared/response"
)

// Blocklist 基于 Redis 的 JWT 吊销名单。
//
// 两层失效机制：
//  1. jti 黑名单（精确吊销某个 token），用于登出/异常会话回收；
//  2. token_version 校验，配合 users.token_version 在禁用/重置密码时一次吊销用户所有会话。
type Blocklist struct {
	rdb *redisx.Client
	ttl time.Duration
}

// NewBlocklist 构造吊销服务。
func NewBlocklist(rdb *redisx.Client, ttl time.Duration) *Blocklist {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &Blocklist{rdb: rdb, ttl: ttl}
}

// RevokeJTI 写入单 token 黑名单，TTL = token 剩余有效期。
func (b *Blocklist) RevokeJTI(ctx context.Context, jti string, remain time.Duration) error {
	if jti == "" {
		return nil
	}
	if remain <= 0 {
		remain = b.ttl
	}
	return b.rdb.Set(ctx, jtiKey(jti), "1", remain).Err()
}

// IsJTIBlocked 检查 jti 是否被吊销。
func (b *Blocklist) IsJTIBlocked(ctx context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	v, err := b.rdb.Exists(ctx, jtiKey(jti)).Result()
	if err != nil {
		return false, err
	}
	return v > 0, nil
}

func jtiKey(jti string) string { return "jwt:blk:jti:" + jti }

// LoadTokenVersion 读取当前 DB 中用户的 token_version（中间件同步比对）。
func LoadTokenVersion(ctx context.Context, db *sqlx.DB, userID string) (int64, error) {
	var v int64
	err := db.GetContext(ctx, &v, `SELECT token_version FROM users WHERE id = $1`, userID)
	if err != nil {
		return 0, err
	}
	return v, nil
}

// =============================================================
// 鉴权中间件
// =============================================================

// ContextKey 用户 ID/角色写入 gin.Context 的键。
const (
	CtxUserID = "uid"
	CtxRole   = "role"
)

// JWTAuth JWT 鉴权中间件：
//
//  1. 解析 Authorization: Bearer <token>
//  2. 解析 Claims
//  3. 检查 jti 黑名单
//  4. 校验 token_version（与 DB 当前一致即有效）
func JWTAuth(secret string, db *sqlx.DB, blk *Blocklist) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr := extractBearer(c.GetHeader("Authorization"))
		if tokenStr == "" {
			response.Fail(c, 401, int(apperrors.CodeUnauthorized), "missing token")
			c.Abort()
			return
		}
		claims, err := ParseToken(secret, tokenStr)
		if err != nil {
			response.Fail(c, 401, int(apperrors.CodeUnauthorized), "invalid token")
			c.Abort()
			return
		}

		// 1. jti 黑名单
		if blk != nil {
			blocked, _ := blk.IsJTIBlocked(c.Request.Context(), claims.JTI)
			if blocked {
				response.Fail(c, 401, int(apperrors.CodeUnauthorized), "token revoked")
				c.Abort()
				return
			}
		}

		// 2. token_version 校验
		if db != nil && claims.UserID != "" {
			cur, err := LoadTokenVersion(c.Request.Context(), db, claims.UserID)
			if err != nil {
				response.Fail(c, 401, int(apperrors.CodeUnauthorized), "user not found")
				c.Abort()
				return
			}
			if cur != claims.Ver {
				response.Fail(c, 401, int(apperrors.CodeUnauthorized), "token version mismatch")
				c.Abort()
				return
			}
		}

		c.Set(CtxUserID, claims.UserID)
		c.Set(CtxRole, claims.Role)
		c.Next()
	}
}

// RequireRole 限定角色访问。
func RequireRole(roles ...string) gin.HandlerFunc {
	set := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		set[r] = struct{}{}
	}
	return func(c *gin.Context) {
		role, _ := c.Get(CtxRole)
		rs, _ := role.(string)
		if _, ok := set[rs]; !ok {
			response.Fail(c, 403, int(apperrors.CodeForbidden), "permission denied")
			c.Abort()
			return
		}
		c.Next()
	}
}

// extractBearer 提取 Bearer token。
func extractBearer(h string) string {
	if h == "" {
		return ""
	}
	const p = "Bearer "
	if len(h) > len(p) && strings.EqualFold(h[:len(p)], p) {
		return strings.TrimSpace(h[len(p):])
	}
	return ""
}

// =============================================================
// Blocklist 工具：根据用户 ID 计算新 token_version 并写入 DB
// =============================================================

// BumpTokenVersion 将 users.token_version +1，使该用户现存 token 全部失效。
// 返回新的版本号。
func BumpTokenVersion(ctx context.Context, db *sqlx.DB, userID string) (int64, error) {
	var v int64
	err := db.GetContext(ctx, &v,
		`UPDATE users SET token_version = token_version + 1, updated_at = NOW()
		   WHERE id = $1
		 RETURNING token_version`, userID)
	if err != nil {
		return 0, fmt.Errorf("bump token version: %w", err)
	}
	return v, nil
}

// ParseInt64 工具函数。
func ParseInt64(s string) (int64, error) {
	return strconv.ParseInt(s, 10, 64)
}