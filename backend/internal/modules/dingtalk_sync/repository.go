package dingtalk_sync

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// Repository 部门与同步日志数据访问层。
type Repository struct {
	db *sqlx.DB
}

// NewRepository 构造 Repository。
func NewRepository(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

// =============================================================
// 同步互斥（advisory lock）
// =============================================================

// TryLock 尝试获取跨进程互斥锁，返回 true 表示成功。
func (r *Repository) TryLock(ctx context.Context) (bool, error) {
	var ok bool
	if err := r.db.GetContext(ctx, &ok, `SELECT pg_try_advisory_lock($1)`, SyncLockKey); err != nil {
		return false, err
	}
	return ok, nil
}

// Unlock 释放跨进程互斥锁。
func (r *Repository) Unlock(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, SyncLockKey)
	return err
}

// =============================================================
// 部门
// =============================================================

// ListAllDepartments 拉取全部部门（包含已停用），按 ding_dept_id 升序。
func (r *Repository) ListAllDepartments(ctx context.Context) ([]Department, error) {
	rows := []Department{}
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, ding_dept_id, name, parent_ding_dept_id, parent_id, level, order_num,
		        status, created_at, updated_at, deleted_at
		   FROM departments
		  WHERE deleted_at IS NULL
		  ORDER BY ding_dept_id ASC`); err != nil {
		return nil, err
	}
	return rows, nil
}

// ListActiveDepartments 仅返回 status=1 的部门。
func (r *Repository) ListActiveDepartments(ctx context.Context) ([]Department, error) {
	rows := []Department{}
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, ding_dept_id, name, parent_ding_dept_id, parent_id, level, order_num,
		        status, created_at, updated_at, deleted_at
		   FROM departments
		  WHERE deleted_at IS NULL AND status = 1
		  ORDER BY ding_dept_id ASC`); err != nil {
		return nil, err
	}
	return rows, nil
}

// GetDepartmentByDingID 按钉钉 ID 查找部门。
func (r *Repository) GetDepartmentByDingID(ctx context.Context, dingID int64) (*Department, error) {
	var d Department
	if err := r.db.GetContext(ctx, &d,
		`SELECT id, ding_dept_id, name, parent_ding_dept_id, parent_id, level, order_num,
		        status, created_at, updated_at, deleted_at
		   FROM departments WHERE ding_dept_id = $1 AND deleted_at IS NULL LIMIT 1`, dingID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &d, nil
}

// UpsertDepartment 按 ding_dept_id upsert，并维护 parent_id / level / order_num / status。
func (r *Repository) UpsertDepartment(ctx context.Context, dingID, parentDingID int64, name string, order int, parentID *int64, level int) (int64, error) {
	var id int64
	if parentID == nil {
		err := r.db.QueryRowxContext(ctx,
			`INSERT INTO departments (ding_dept_id, name, parent_ding_dept_id, parent_id, level, order_num, status, created_at, updated_at)
			 VALUES ($1, $2, $3, NULL, $4, $5, 1, NOW(), NOW())
			 ON CONFLICT (ding_dept_id) WHERE ding_dept_id IS NOT NULL DO UPDATE
			    SET name = EXCLUDED.name,
			        parent_ding_dept_id = EXCLUDED.parent_ding_dept_id,
			        parent_id = NULLIF(EXCLUDED.parent_ding_dept_id, 0) IS NULL OR (SELECT id FROM departments d2 WHERE d2.ding_dept_id = EXCLUDED.parent_ding_dept_id AND d2.deleted_at IS NULL) IS NULL
			            THEN NULL ELSE (SELECT id FROM departments d2 WHERE d2.ding_dept_id = EXCLUDED.parent_ding_dept_id AND d2.deleted_at IS NULL) END,
			        level = EXCLUDED.level,
			        order_num = EXCLUDED.order_num,
			        status = 1,
			        updated_at = NOW()
			 RETURNING id`,
			dingID, name, parentDingID, level, order,
		).Scan(&id)
		if err != nil {
			return 0, err
		}
		return id, nil
	}
	err := r.db.QueryRowxContext(ctx,
		`INSERT INTO departments (ding_dept_id, name, parent_ding_dept_id, parent_id, level, order_num, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, 1, NOW(), NOW())
		 ON CONFLICT (ding_dept_id) WHERE ding_dept_id IS NOT NULL DO UPDATE
		    SET name = EXCLUDED.name,
		        parent_ding_dept_id = EXCLUDED.parent_ding_dept_id,
		        parent_id = EXCLUDED.parent_id,
		        level = EXCLUDED.level,
		        order_num = EXCLUDED.order_num,
		        status = 1,
		        updated_at = NOW()
		 RETURNING id`,
		dingID, name, parentDingID, *parentID, level, order,
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// DeactivateMissingDepartments 软停用本轮未在 dingIDSet 中出现的部门。
func (r *Repository) DeactivateMissingDepartments(ctx context.Context, keepDingIDs []int64) (int64, error) {
	if len(keepDingIDs) == 0 {
		res, err := r.db.ExecContext(ctx,
			`UPDATE departments SET status = 0, updated_at = NOW()
			   WHERE deleted_at IS NULL AND status = 1`)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		return n, nil
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE departments SET status = 0, updated_at = NOW()
		   WHERE deleted_at IS NULL AND status = 1
		     AND NOT (ding_dept_id = ANY($1::bigint[]))`, keepDingIDs)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// ReactivateDepartments 把在 keepDingIDs 中但 status=0 的部门重新置为 1。
func (r *Repository) ReactivateDepartments(ctx context.Context, keepDingIDs []int64) error {
	if len(keepDingIDs) == 0 {
		return nil
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE departments SET status = 1, updated_at = NOW()
		   WHERE deleted_at IS NULL AND status = 0
		     AND ding_dept_id = ANY($1::bigint[])`, keepDingIDs)
	return err
}

// =============================================================
// 用户-部门
// =============================================================

// ListUserDepartments 查询某用户所有部门。
func (r *Repository) ListUserDepartments(ctx context.Context, userID int64) ([]Department, error) {
	rows := []Department{}
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT d.id, d.ding_dept_id, d.name, d.parent_ding_dept_id, d.parent_id, d.level,
		        d.order_num, d.status, d.created_at, d.updated_at, d.deleted_at
		   FROM user_departments ud
		   JOIN departments d ON d.id = ud.department_id
		  WHERE ud.user_id = $1 AND d.deleted_at IS NULL
		  ORDER BY d.ding_dept_id ASC`, userID); err != nil {
		return nil, err
	}
	return rows, nil
}

// ReplaceUserDepartments 事务内：先清后建。返回写入的部门数。
func (r *Repository) ReplaceUserDepartments(ctx context.Context, userID int64, departmentIDs []int64) error {
	if len(departmentIDs) == 0 {
		_, err := r.db.ExecContext(ctx, `DELETE FROM user_departments WHERE user_id = $1`, userID)
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_departments WHERE user_id = $1`, userID); err != nil {
		return err
	}
	for _, did := range departmentIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO user_departments (user_id, department_id, is_leader, created_at, updated_at)
			 VALUES ($1, $2, FALSE, NOW(), NOW())
			 ON CONFLICT (user_id, department_id) DO UPDATE SET updated_at = NOW()`,
			userID, did); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// =============================================================
// 用户（同步写）
// =============================================================

// UpsertUserByDingInfo 根据钉钉信息 upsert 用户：
//   - 手机号命中：更新 ding_id / avatar / real_name / last_sync_time；
//   - 未命中：创建（username=mobile，role='user'，随机密码哈希，last_sync_time=now）；
//   - 返回 (userID, created)。
func (r *Repository) UpsertUserByDingInfo(ctx context.Context, dingID, mobile, realName, avatar, passwordHash string) (int64, bool, error) {
	if mobile == "" {
		return 0, false, errors.New("mobile required")
	}
	// 优先按手机号
	var id int64
	var created bool
	err := r.db.QueryRowxContext(ctx,
		`WITH existing AS (
		    SELECT id FROM users WHERE phone = $1 AND deleted_at IS NULL LIMIT 1
		 )
		 INSERT INTO users (username, password_hash, phone, real_name, avatar, ding_id, role, status, last_sync_time, created_at, updated_at)
		 SELECT $1, NULLIF($2,''), $1, NULLIF($3,''), NULLIF($4,''), NULLIF($5,''), 'user', 1, NOW(), NOW(), NOW()
		  WHERE NOT EXISTS (SELECT 1 FROM existing)
		 RETURNING id`,
		mobile, passwordHash, realName, avatar, dingID,
	).Scan(&id)
	if err == nil {
		created = true
	} else if errors.Is(err, sql.ErrNoRows) {
		// 命中已存在用户，更新钉钉信息
		if err := r.db.GetContext(ctx, &id,
			`SELECT id FROM users WHERE phone = $1 AND deleted_at IS NULL LIMIT 1`, mobile); err != nil {
			return 0, false, err
		}
		created = false
		if _, err := r.db.ExecContext(ctx,
			`UPDATE users
			    SET ding_id = NULLIF($2,''),
			        avatar = NULLIF($3,''),
			        real_name = COALESCE(NULLIF($4,''), real_name),
			        last_sync_time = NOW(),
			        updated_at = NOW()
			  WHERE id = $1 AND deleted_at IS NULL`,
			id, dingID, avatar, realName); err != nil {
			return 0, false, err
		}
	} else {
		if isUniqueViolation(err) {
			return 0, false, apperrors.New(apperrors.CodeConflict, "用户名或手机号已存在")
		}
		return 0, false, err
	}
	return id, created, nil
}

// DeactivateUsersNotIn 软停用本批次未出现的活跃用户（跳过 guest 角色），并吊销 token_version。
//   跳过 admin 与 guest；返回被停用的用户数。
func (r *Repository) DeactivateUsersNotIn(ctx context.Context, keepUserIDs []int64) (int64, error) {
	now := time.Now()
	if len(keepUserIDs) == 0 {
		res, err := r.db.ExecContext(ctx,
			`UPDATE users SET status = 0, updated_at = $1
			   WHERE deleted_at IS NULL AND status = 1
			     AND role NOT IN ('admin','guest')`, now)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		return n, nil
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET status = 0, updated_at = $1
		   WHERE deleted_at IS NULL AND status = 1
		     AND role NOT IN ('admin','guest')
		     AND NOT (id = ANY($2::bigint[]))`, now, keepUserIDs)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// =============================================================
// 同步日志
// =============================================================

// CreateRunningLog 创建一条 running 日志并返回 ID。
func (r *Repository) CreateRunningLog(ctx context.Context, syncType string) (int64, error) {
	var id int64
	err := r.db.QueryRowxContext(ctx,
		`INSERT INTO dingtalk_sync_logs (sync_type, status, start_at, created_at)
		 VALUES ($1, 'running', NOW(), NOW())
		 RETURNING id`, syncType,
	).Scan(&id)
	return id, err
}

// IncrementLog 累加统计字段（线程不安全，由 service 层加锁保证顺序）。
func (r *Repository) IncrementLog(ctx context.Context, logID int64, fn func(*SyncLogStats)) error {
	stats := &SyncLogStats{}
	fn(stats)
	sets := []string{}
	args := []any{logID}
	idx := 2
	if stats.TotalDepartments != nil {
		sets = append(sets, "total_departments = total_departments + $"+itoa(idx))
		args = append(args, *stats.TotalDepartments)
		idx++
	}
	if stats.SyncedDepartments != nil {
		sets = append(sets, "synced_departments = synced_departments + $"+itoa(idx))
		args = append(args, *stats.SyncedDepartments)
		idx++
	}
	if stats.FailedDepartments != nil {
		sets = append(sets, "failed_departments = failed_departments + $"+itoa(idx))
		args = append(args, *stats.FailedDepartments)
		idx++
	}
	if stats.TotalUsers != nil {
		sets = append(sets, "total_users = total_users + $"+itoa(idx))
		args = append(args, *stats.TotalUsers)
		idx++
	}
	if stats.SyncedUsers != nil {
		sets = append(sets, "synced_users = synced_users + $"+itoa(idx))
		args = append(args, *stats.SyncedUsers)
		idx++
	}
	if stats.FailedUsers != nil {
		sets = append(sets, "failed_users = failed_users + $"+itoa(idx))
		args = append(args, *stats.FailedUsers)
		idx++
	}
	if stats.DeactivatedUsers != nil {
		sets = append(sets, "deactivated_users = deactivated_users + $"+itoa(idx))
		args = append(args, *stats.DeactivatedUsers)
		idx++
	}
	if len(sets) == 0 {
		return nil
	}
	q := "UPDATE dingtalk_sync_logs SET " + strings.Join(sets, ", ") + " WHERE id = $1"
	_, err := r.db.ExecContext(ctx, q, args...)
	return err
}

// FinishLog 收尾：写 end_at、status、error_message。
func (r *Repository) FinishLog(ctx context.Context, logID int64, status, errMsg string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE dingtalk_sync_logs
		    SET status = $2,
		        end_at = NOW(),
		        error_message = NULLIF($3,'')
		  WHERE id = $1`, logID, status, errMsg)
	return err
}

// SyncLogStats 累加结构。
type SyncLogStats struct {
	TotalDepartments  *int
	SyncedDepartments *int
	FailedDepartments *int
	TotalUsers        *int
	SyncedUsers       *int
	FailedUsers       *int
	DeactivatedUsers  *int
}

// ListLogs 分页查询。
func (r *Repository) ListLogs(ctx context.Context, q ListLogsReq) ([]SyncLog, int64, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	where := []string{"1=1"}
	args := []any{}
	idx := 1
	if q.SyncType != "" {
		where = append(where, "sync_type = $"+itoa(idx))
		args = append(args, q.SyncType)
		idx++
	}
	if q.Status != "" {
		where = append(where, "status = $"+itoa(idx))
		args = append(args, q.Status)
		idx++
	}
	clause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM dingtalk_sync_logs WHERE "+clause, args...); err != nil {
		return nil, 0, err
	}
	listSQL := `SELECT id, sync_type, status, start_at, end_at,
	                   total_departments, synced_departments, failed_departments,
	                   total_users, synced_users, failed_users, deactivated_users,
	                   error_message, details, created_at
	              FROM dingtalk_sync_logs WHERE ` + clause + `
	          ORDER BY id DESC
	             LIMIT $` + itoa(idx) + ` OFFSET $` + itoa(idx+1)
	args = append(args, pageSize, offset)
	rows := []SyncLog{}
	if err := r.db.SelectContext(ctx, &rows, listSQL, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// LastSuccessLog 取最近一条 success 日志。
func (r *Repository) LastSuccessLog(ctx context.Context) (*SyncLog, error) {
	var row SyncLog
	if err := r.db.GetContext(ctx, &row,
		`SELECT id, sync_type, status, start_at, end_at,
		        total_departments, synced_departments, failed_departments,
		        total_users, synced_users, failed_users, deactivated_users,
		        error_message, details, created_at
		   FROM dingtalk_sync_logs
		  WHERE status = 'success'
		  ORDER BY id DESC LIMIT 1`); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// IsAnyRunning 是否有 running 中的日志。
func (r *Repository) IsAnyRunning(ctx context.Context) (bool, error) {
	var n int
	if err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(1) FROM dingtalk_sync_logs WHERE status = 'running'`); err != nil {
		return false, err
	}
	return n > 0, nil
}

// MarkOrphanRunningFailed 把超时仍为 running 的日志标记为 failed。
func (r *Repository) MarkOrphanRunningFailed(ctx context.Context, threshold time.Duration) error {
	cutoff := time.Now().Add(-threshold)
	_, err := r.db.ExecContext(ctx,
		`UPDATE dingtalk_sync_logs
		    SET status = 'failed',
		        end_at = NOW(),
		        error_message = COALESCE(error_message, 'orphan running task, marked as failed')
		  WHERE status = 'running' AND start_at <= $1`, cutoff)
	return err
}

// SetLogEndAt 直接设置 end_at（用于测试）。
func (r *Repository) SetLogEndAt(ctx context.Context, logID int64, t time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE dingtalk_sync_logs SET end_at = $2 WHERE id = $1`, logID, t)
	return err
}

// itoa 局部实现，避免与 user 包冲突。
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	if i < 0 {
		return "-" + itoa(-i)
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(strings.ToLower(msg), "unique")
}
