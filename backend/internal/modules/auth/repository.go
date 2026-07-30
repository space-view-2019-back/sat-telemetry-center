package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// UserAuthRow users 表中与认证相关的精简字段。
type UserAuthRow struct {
	ID            int64     `db:"id"`
	Username      string    `db:"username"`
	PasswordHash  string    `db:"password_hash"`
	Email         string    `db:"email"`
	Phone         string    `db:"phone"`
	RealName      string    `db:"real_name"`
	Avatar        string    `db:"avatar"`
	DingID        string    `db:"ding_id"`
	Role          string    `db:"role"`
	Status        int       `db:"status"`
	TokenVersion  int64     `db:"token_version"`
	DeletedAt     *time.Time `db:"deleted_at"`
}

// Repository 认证模块的数据访问层。
type Repository struct {
	db *sqlx.DB
}

// NewRepository 创建 Repository。
func NewRepository(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

// =============================================================
// 用户查询
// =============================================================

// FindByUsername 按用户名查找活跃用户。
func (r *Repository) FindByUsername(ctx context.Context, username string) (*UserAuthRow, error) {
	var u UserAuthRow
	err := r.db.GetContext(ctx, &u,
		`SELECT id, username, password_hash, COALESCE(email,'') AS email,
		        COALESCE(phone,'') AS phone, COALESCE(real_name,'') AS real_name,
		        COALESCE(avatar,'') AS avatar, COALESCE(ding_id,'') AS ding_id,
		        role, status, token_version, deleted_at
		   FROM users
		  WHERE username = $1
		    AND deleted_at IS NULL
		  LIMIT 1`, username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.New(apperrors.CodeNotFound, "用户不存在")
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// FindByID 按主键查找。
func (r *Repository) FindByID(ctx context.Context, id int64) (*UserAuthRow, error) {
	var u UserAuthRow
	err := r.db.GetContext(ctx, &u,
		`SELECT id, username, password_hash, COALESCE(email,'') AS email,
		        COALESCE(phone,'') AS phone, COALESCE(real_name,'') AS real_name,
		        COALESCE(avatar,'') AS avatar, COALESCE(ding_id,'') AS ding_id,
		        role, status, token_version, deleted_at
		   FROM users WHERE id = $1 AND deleted_at IS NULL LIMIT 1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.New(apperrors.CodeNotFound, "用户不存在")
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// FindByDingID 按钉钉 userid/unionid 查找。
func (r *Repository) FindByDingID(ctx context.Context, dingID string) (*UserAuthRow, error) {
	var u UserAuthRow
	err := r.db.GetContext(ctx, &u,
		`SELECT id, username, password_hash, COALESCE(email,'') AS email,
		        COALESCE(phone,'') AS phone, COALESCE(real_name,'') AS real_name,
		        COALESCE(avatar,'') AS avatar, COALESCE(ding_id,'') AS ding_id,
		        role, status, token_version, deleted_at
		   FROM users
		  WHERE ding_id = $1 AND deleted_at IS NULL LIMIT 1`, dingID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // 未找到是正常情况
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// FindByPhone 按手机号查找（活跃用户）。
func (r *Repository) FindByPhone(ctx context.Context, phone string) (*UserAuthRow, error) {
	var u UserAuthRow
	err := r.db.GetContext(ctx, &u,
		`SELECT id, username, password_hash, COALESCE(email,'') AS email,
		        COALESCE(phone,'') AS phone, COALESCE(real_name,'') AS real_name,
		        COALESCE(avatar,'') AS avatar, COALESCE(ding_id,'') AS ding_id,
		        role, status, token_version, deleted_at
		   FROM users
		  WHERE phone = $1 AND deleted_at IS NULL LIMIT 1`, phone)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// =============================================================
// 写：登录日志、登录时间、首次创建（钉钉 upsert）
// =============================================================

// InsertLoginLog 写入登录日志。
func (r *Repository) InsertLoginLog(ctx context.Context, log *LoginLog) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO login_logs (user_id, username, login_type, status, fail_reason, ip, user_agent, login_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())`,
		log.UserID, log.Username, log.LoginType, log.Status, log.FailReason, log.IP, log.UserAgent)
	return err
}

// UpdateLastLogin 更新最近登录时间和 IP。
func (r *Repository) UpdateLastLogin(ctx context.Context, id int64, ip string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET last_login_at = NOW(), last_login_ip = $2, updated_at = NOW()
		   WHERE id = $1`, id, ip)
	return err
}

// UpsertByDingID 首次钉钉登录创建用户；存在则刷新钉钉信息。
func (r *Repository) UpsertByDingID(ctx context.Context, dingID, username, nickname, avatar string) (int64, int64, string, error) {
	var id, ver int64
	var role string
	err := r.db.QueryRowxContext(ctx,
		`INSERT INTO users (username, role, ding_id, avatar, status, created_at, updated_at)
		 VALUES ($1, 'user', $2, $3, 1, NOW(), NOW())
		 ON CONFLICT (ding_id) DO UPDATE
		    SET avatar = COALESCE(EXCLUDED.avatar, users.avatar),
		        updated_at = NOW()
		 RETURNING id, token_version, role`,
		username, dingID, avatar,
	).Scan(&id, &ver, &role)
	if err != nil {
		return 0, 0, "", err
	}
	return id, ver, role, nil
}

// =============================================================
// 游客池：PickGuestSlot
// =============================================================

// PickGuestSlot 事务中选取最小空闲 slot 并占用，返回 userID + 新签发租约 id。
//
// 优先复用已过期租约，否则取空闲 slot；未找到返回 ErrGuestPoolFull。
func (r *Repository) PickGuestSlot(ctx context.Context, poolSize int, leaseHours int, ip, ua string) (slot int, userID int64, leaseID string, err error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, 0, "", err
	}
	defer func() { _ = tx.Rollback() }()

	q := `
WITH cnd AS (
    SELECT gs.slot
      FROM guest_slots gs
      JOIN users u ON u.id = gs.user_id
     WHERE gs.slot <= $1
       AND u.status = 1
       AND u.deleted_at IS NULL
       AND (gs.occupied = FALSE OR gs.expires_at IS NOT NULL AND gs.expires_at <= NOW())
     ORDER BY gs.slot
     FOR UPDATE OF gs SKIP LOCKED
     LIMIT 1
)
UPDATE guest_slots gs
   SET occupied = TRUE,
       lease_id = gen_random_uuid(),
       leased_at = NOW(),
       expires_at = NOW() + ($2 || ' hours')::INTERVAL,
       last_ip = $3,
       last_ua = $4
  FROM cnd
 WHERE gs.slot = cnd.slot
RETURNING gs.slot, gs.user_id, gs.lease_id`

	row := tx.QueryRowxContext(ctx, q, poolSize, leaseHours, ip, ua)
	if err := row.Scan(&slot, &userID, &leaseID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, 0, "", ErrGuestPoolFull
		}
		return 0, 0, "", err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, "", err
	}
	return slot, userID, leaseID, nil
}

// GuestUserBySlot 通过 slot 拿用户。
func (r *Repository) GuestUserBySlot(ctx context.Context, slot int) (*UserAuthRow, error) {
	var u UserAuthRow
	err := r.db.GetContext(ctx, &u,
		`SELECT u.id, u.username, u.password_hash, COALESCE(u.email,'') AS email,
		        COALESCE(u.phone,'') AS phone, COALESCE(u.real_name,'') AS real_name,
		        COALESCE(u.avatar,'') AS avatar, COALESCE(u.ding_id,'') AS ding_id,
		        u.role, u.status, u.token_version, u.deleted_at
		   FROM guest_slots gs JOIN users u ON u.id = gs.user_id
		  WHERE gs.slot = $1`, slot)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// =============================================================
// 钉钉信息回写
// =============================================================

// UpdateDingInfoByPhone 按手机号回查钉钉后更新 ding_id/avatar/real_name。
func (r *Repository) UpdateDingInfo(ctx context.Context, userID int64, dingID, avatar, realName string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users
		    SET ding_id = NULLIF($2,''),
		        avatar = NULLIF($3,''),
		        real_name = COALESCE(NULLIF($4,''), real_name),
		        updated_at = NOW()
		  WHERE id = $1`, userID, dingID, avatar, realName)
	return err
}

// ClearDingInfo 清空钉钉绑定。
func (r *Repository) ClearDingInfo(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET ding_id = NULL, avatar = NULL, updated_at = NOW() WHERE id = $1`, userID)
	return err
}

// IsUsernameExists 唯一性校验（排除自身）。
func (r *Repository) IsUsernameExists(ctx context.Context, username string, excludeID int64) (bool, error) {
	var n int
	q := `SELECT COUNT(1) FROM users WHERE username = $1 AND deleted_at IS NULL AND id <> $2`
	if excludeID == 0 {
		q = `SELECT COUNT(1) FROM users WHERE username = $1 AND deleted_at IS NULL`
		if err := r.db.GetContext(ctx, &n, q, username); err != nil {
			return false, err
		}
		return n > 0, nil
	}
	if err := r.db.GetContext(ctx, &n, q, username, excludeID); err != nil {
		return false, err
	}
	return n > 0, nil
}

// IsPhoneExists 手机号唯一性校验。
func (r *Repository) IsPhoneExists(ctx context.Context, phone string, excludeID int64) (bool, error) {
	if phone == "" {
		return false, nil
	}
	var n int
	q := `SELECT COUNT(1) FROM users WHERE phone = $1 AND deleted_at IS NULL AND id <> $2`
	if excludeID == 0 {
		q = `SELECT COUNT(1) FROM users WHERE phone = $1 AND deleted_at IS NULL`
		if err := r.db.GetContext(ctx, &n, q, phone); err != nil {
			return false, err
		}
		return n > 0, nil
	}
	if err := r.db.GetContext(ctx, &n, q, phone, excludeID); err != nil {
		return false, err
	}
	return n > 0, nil
}