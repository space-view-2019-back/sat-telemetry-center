package user

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// Repository 用户管理数据访问层。
type Repository struct {
	db *sqlx.DB
}

// NewRepository 构造 Repository。
func NewRepository(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

// Create 插入用户。
func (r *Repository) Create(ctx context.Context, u *User) (int64, error) {
	var id int64
	err := r.db.QueryRowxContext(ctx,
		`INSERT INTO users (username, password_hash, email, phone, real_name, avatar, ding_id, role, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), NOW())
		 RETURNING id`,
		u.Username, u.PasswordHash,
		u.Email, u.Phone, u.RealName, u.Avatar, u.DingID,
		u.Role, u.Status,
	).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, apperrors.New(apperrors.CodeConflict, "用户名或手机号已存在")
		}
		return 0, err
	}
	return id, nil
}

// Get 取详情。
func (r *Repository) Get(ctx context.Context, id int64) (*User, error) {
	var u User
	err := r.db.GetContext(ctx, &u,
		`SELECT id, username, password_hash, email, phone, real_name, avatar,
		        ding_id, role, status, token_version, last_login_at, last_login_ip,
		        created_at, updated_at, deleted_at
		   FROM users WHERE id = $1 AND deleted_at IS NULL LIMIT 1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.New(apperrors.CodeNotFound, "用户不存在")
	}
	return &u, err
}

// List 分页列表。
func (r *Repository) List(ctx context.Context, q ListUsersReq) ([]UserSummary, int64, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 10
	}
	offset := (page - 1) * pageSize

	where := []string{"deleted_at IS NULL"}
	args := []any{}
	idx := 1
	if strings.TrimSpace(q.Keyword) != "" {
		where = append(where, "(username ILIKE $"+itoa(idx)+" OR real_name ILIKE $"+itoa(idx)+" OR phone ILIKE $"+itoa(idx)+")")
		args = append(args, "%"+q.Keyword+"%")
		idx++
	}
	if q.Status != nil {
		where = append(where, "status = $"+itoa(idx))
		args = append(args, *q.Status)
		idx++
	}
	if q.Role != "" {
		where = append(where, "role = $"+itoa(idx))
		args = append(args, q.Role)
		idx++
	}
	clause := strings.Join(where, " AND ")

	// 总数
	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM users WHERE "+clause, args...); err != nil {
		return nil, 0, err
	}

	// 数据
	listSQL := `SELECT id, username,
	                   COALESCE(email,'')    AS email,
	                   COALESCE(phone,'')    AS phone,
	                   COALESCE(real_name,'') AS real_name,
	                   COALESCE(avatar,'')   AS avatar,
	                   COALESCE(ding_id,'')  AS ding_id,
	                   role, status, created_at
	              FROM users
	             WHERE ` + clause + `
	          ORDER BY id DESC
	             LIMIT $` + itoa(idx) + ` OFFSET $` + itoa(idx+1)
	args = append(args, pageSize, offset)

	rows := []UserSummary{}
	if err := r.db.SelectContext(ctx, &rows, listSQL, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// UpdateBasic 仅更新非空字段。
func (r *Repository) UpdateBasic(ctx context.Context, id int64, req UpdateUserReq) error {
	sets := []string{"updated_at = NOW()"}
	args := []any{id}
	idx := 2
	if req.Email != nil {
		sets = append(sets, "email = $"+itoa(idx))
		args = append(args, nullIfEmpty(*req.Email))
		idx++
	}
	if req.Phone != nil {
		sets = append(sets, "phone = $"+itoa(idx))
		args = append(args, nullIfEmpty(*req.Phone))
		idx++
	}
	if req.RealName != nil {
		sets = append(sets, "real_name = $"+itoa(idx))
		args = append(args, nullIfEmpty(*req.RealName))
		idx++
	}
	if req.Avatar != nil {
		sets = append(sets, "avatar = $"+itoa(idx))
		args = append(args, nullIfEmpty(*req.Avatar))
		idx++
	}
	if len(sets) == 1 {
		return nil
	}
	q := "UPDATE users SET " + strings.Join(sets, ", ") + " WHERE id = $1 AND deleted_at IS NULL"
	res, err := r.db.ExecContext(ctx, q, args...)
	if err != nil {
		if isUniqueViolation(err) {
			return apperrors.New(apperrors.CodeConflict, "手机号已被使用")
		}
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return apperrors.New(apperrors.CodeNotFound, "用户不存在")
	}
	return nil
}

// UpdateStatus 切换状态。
func (r *Repository) UpdateStatus(ctx context.Context, id int64, status int) (oldStatus int, err error) {
	err = r.db.QueryRowxContext(ctx,
		`UPDATE users SET status = $2, updated_at = NOW()
		   WHERE id = $1 AND deleted_at IS NULL
		 RETURNING (SELECT status FROM users WHERE id = $1) - 0`, id, status).Scan(&oldStatus)
	if errors.Is(err, sql.ErrNoRows) {
		// 用户不存在：返回值区分；改为单独查
		var u User
		if err2 := r.db.GetContext(ctx, &u, `SELECT id, status FROM users WHERE id=$1 AND deleted_at IS NULL`, id); err2 != nil {
			if errors.Is(err2, sql.ErrNoRows) {
				return 0, apperrors.New(apperrors.CodeNotFound, "用户不存在")
			}
			return 0, err2
		}
		return u.Status, nil
	}
	return oldStatus, err
}

// SoftDelete 软删。
func (r *Repository) SoftDelete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET deleted_at = NOW(), status = 0, updated_at = NOW()
		   WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return apperrors.New(apperrors.CodeNotFound, "用户不存在")
	}
	return nil
}

// ResetPassword 写入新密码并 token_version+1。
func (r *Repository) ResetPassword(ctx context.Context, id int64, hash string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET password_hash = $2, token_version = token_version + 1, updated_at = NOW()
		   WHERE id = $1 AND deleted_at IS NULL`, id, hash)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return apperrors.New(apperrors.CodeNotFound, "用户不存在")
	}
	return nil
}

// UpdatePhone 修改手机号 + 同步钉钉 ID + token_version+1。
func (r *Repository) UpdatePhone(ctx context.Context, id int64, phone, dingID, avatar string, clearDing bool) error {
	var err error
	if clearDing {
		_, err = r.db.ExecContext(ctx,
			`UPDATE users SET phone = $2, ding_id = NULL, avatar = NULL,
			        token_version = token_version + 1, updated_at = NOW()
			   WHERE id = $1 AND deleted_at IS NULL`, id, phone)
	} else {
		_, err = r.db.ExecContext(ctx,
			`UPDATE users SET phone = $2, ding_id = NULLIF($3,''), avatar = NULLIF($4,''),
			        token_version = token_version + 1, updated_at = NOW()
			   WHERE id = $1 AND deleted_at IS NULL`, id, phone, dingID, avatar)
	}
	if err != nil {
		if isUniqueViolation(err) {
			return apperrors.New(apperrors.CodeConflict, "手机号已被使用")
		}
		return err
	}
	return nil
}

// CountByRole 统计某角色用户数。
func (r *Repository) CountByRole(ctx context.Context, role Role) (int64, error) {
	var n int64
	err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(1) FROM users WHERE role=$1 AND deleted_at IS NULL`, role)
	return n, err
}

// =============================================================
// 工具
// =============================================================

func itoa(i int) string {
	return strings.TrimSpace(formatInt(i))
}

func formatInt(i int) string {
	// 避免引入 strconv 在此循环，简单实现
	if i == 0 {
		return "0"
	}
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// isUniqueViolation 检测 PG 唯一冲突。
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(strings.ToLower(msg), "unique")
}

var _ = time.Now