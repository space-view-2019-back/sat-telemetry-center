package user

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"sat-telemetry-eval/backend/internal/platform/snowflake"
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
	id := snowflake.Next()
	var rid int64
	err := r.db.QueryRowxContext(ctx,
		`INSERT INTO users (id, username, password_hash, email, phone, real_name, avatar, ding_id, role, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW(), NOW())
		 RETURNING id`,
		id,
		u.Username, u.PasswordHash,
		u.Email, u.Phone, u.RealName, u.Avatar, u.DingID,
		u.Role, u.Status,
	).Scan(&rid)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, apperrors.New(apperrors.CodeConflict, "用户名或手机号已存在")
		}
		return 0, err
	}
	return rid, nil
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

	// 部门过滤：递归取该部门及其所有后代部门的 id 集合。
	// PG 要求 WITH 子句必须出现在顶层 SELECT 之前，所以 dept_tree 提到主查询外层。
	// 修复：之前用了一个未定义的 "_anchor" 占位 CTE，导致整条 SQL 报
	//   "pq: 语法错误 在 \"SELECT\" 或附近的"
	// 改为：始终生成 WITH 子句（即使没启用部门过滤也保留为占位，避免分叉逻辑）。
	// 但更简单：只在启用时生成 CTE，下方 SQL 引用它时配合 EXIST 守卫。
	//
	// 关键约束：参数下标（$1/$2/...）必须与 args 顺序一致。
	// 启用 dept：$1 = dept id (CTE 锚点 + EXISTS 关联)
	// 不启用 dept：$1/$2/$3... 直接对应 keyword/status/role/page/page_size
	args := []any{}
	hasDept := false
	var deptID int64
	if q.DeptID != nil && strings.TrimSpace(*q.DeptID) != "" {
		if v, err := strconv.ParseInt(strings.TrimSpace(*q.DeptID), 10, 64); err == nil {
			deptID = v
			hasDept = true
		}
		// 解析失败：静默忽略（视为无部门过滤），不阻塞列表查询。
	}

	// ===== 拼装 SQL =====
	var withClause, fromWhere string
	if hasDept {
		args = append(args, deptID)
		withClause = `WITH RECURSIVE dept_tree AS (
		    SELECT id FROM departments WHERE id = $1 AND deleted_at IS NULL
		    UNION ALL
		    SELECT d.id FROM departments d
		      JOIN dept_tree t ON d.parent_id = t.id
		     WHERE d.deleted_at IS NULL
		)`
		fromWhere = ` FROM users u
		 WHERE u.deleted_at IS NULL
		   AND EXISTS (
		       SELECT 1 FROM user_departments ud
		        WHERE ud.user_id = u.id
		          AND ud.department_id IN (SELECT id FROM dept_tree)
		   )`
	} else {
		withClause = ``
		fromWhere = ` FROM users u
		 WHERE u.deleted_at IS NULL`
	}

	// 剩余过滤条件（keyword/status/role）。参数从 $1（或 $2）开始按顺序绑定。
	// 关键：pageSize/offset 不在这里 append，而是放在 listSQL 拼好之后追加，
	// 这样 listBaseSQL（用于计数）的 args 不会多余参数。
	extraWhere := []string{}
	paramIdx := 1
	if hasDept {
		paramIdx = 2 // $1 已被 dept 占用
	}
	if strings.TrimSpace(q.Keyword) != "" {
		extraWhere = append(extraWhere,
			"(u.username ILIKE $"+itoa(paramIdx)+
				" OR u.real_name ILIKE $"+itoa(paramIdx)+
				" OR u.phone ILIKE $"+itoa(paramIdx)+")")
		args = append(args, "%"+q.Keyword+"%")
		paramIdx++
	}
	if q.Status != nil {
		extraWhere = append(extraWhere, "u.status = $"+itoa(paramIdx))
		args = append(args, *q.Status)
		paramIdx++
	}
	if q.Role != "" {
		extraWhere = append(extraWhere, "u.role = $"+itoa(paramIdx))
		args = append(args, q.Role)
		paramIdx++
	}
	limitIdx := paramIdx
	offsetIdx := paramIdx + 1
	// 注意：pageSize/offset 在 listSQL 拼好之后才追加（见下方）。

	// 列表 SQL：CTE + 主查询（含部门 json_agg）。
	listSQL := withClause + `
		SELECT u.id, u.username,
		       COALESCE(u.email,'')    AS email,
		       COALESCE(u.phone,'')    AS phone,
		       COALESCE(u.real_name,'') AS real_name,
		       COALESCE(u.avatar,'')   AS avatar,
		       COALESCE(u.ding_id,'')  AS ding_id,
		       u.role, u.status, u.created_at,
		       COALESCE(
		           (SELECT json_agg(json_build_object(
		                'id', d.id, 'name', d.name, 'ding_dept_id', d.ding_dept_id
		            ) ORDER BY d.order_num, d.name)
		              FROM user_departments ud
		              JOIN departments d ON d.id = ud.department_id
		             WHERE ud.user_id = u.id AND d.deleted_at IS NULL),
		           '[]'::json
		       ) AS departments` +
		fromWhere
	if len(extraWhere) > 0 {
		listSQL += " AND " + strings.Join(extraWhere, " AND ")
	}

	// 关键修复：listBaseSQL 不带 LIMIT/OFFSET/ORDER BY，用于全量计数。
	// 之前把 listSQL（含 LIMIT 10）直接当子查询套 COUNT(1)，导致 total 数的是当前页行数。
	listBaseSQL := listSQL

	// 列表 SQL 追加 ORDER BY + LIMIT + OFFSET。
	listSQL += " ORDER BY u.id DESC LIMIT $" + itoa(limitIdx) + " OFFSET $" + itoa(offsetIdx)

	// args 分两份：
	//   - countArgs：只含过滤参数（不含 pageSize/offset），用于 listBaseSQL 计数
	//   - listArgs：countArgs 追加 pageSize + offset，用于 listSQL 分页查询
	countArgs := append([]any{}, args...)
	listArgs := append(countArgs, pageSize, offset)

	// 计数走 listBaseSQL（不带分页），保证 total 是过滤后的全量行数。
	countSQL := `SELECT COUNT(1) FROM (` + listBaseSQL + `) AS sub`
	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
		return nil, 0, err
	}

	rows := []UserSummary{}
	if err := r.db.SelectContext(ctx, &rows, listSQL, listArgs...); err != nil {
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