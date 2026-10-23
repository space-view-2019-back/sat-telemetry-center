package dailyreport

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Repository 每日判读报告配置数据访问层（PostgreSQL）
type Repository struct {
	db *sql.DB
}

// NewRepository 创建数据访问层
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// configRow 配置查询行（含勾选项计数与任务摘要，LEFT JOIN 可空）
type configRow struct {
	ID            int64
	Name          string
	StyleCode     string
	ParentGUID    string
	SatelliteName string
	Remark        string
	PeriodDays    int
	Owner         string
	ItemCount     int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	TaskID        sql.NullInt64
	CronExpr      sql.NullString
	TaskEnabled   sql.NullBool
	LastStatus    sql.NullString
	LastRunAt     sql.NullTime
}

const configSelectSQL = `
SELECT c.id, c.name, c.style_code, c.parent_guid, c.satellite_name, c.remark,
       c.period_days, c.owner,
       (SELECT COUNT(*) FROM daily_report_config_item i WHERE i.config_id = c.id) AS item_count,
       c.created_at, c.updated_at,
       t.id, t.cron_expr, t.enabled, t.last_status, t.last_run_at
FROM daily_report_config c
LEFT JOIN daily_report_task t ON t.config_id = c.id`

func scanConfigRow(row interface{ Scan(dest ...any) error }) (*configRow, error) {
	var r configRow
	if err := row.Scan(&r.ID, &r.Name, &r.StyleCode, &r.ParentGUID, &r.SatelliteName, &r.Remark,
		&r.PeriodDays, &r.Owner, &r.ItemCount, &r.CreatedAt, &r.UpdatedAt,
		&r.TaskID, &r.CronExpr, &r.TaskEnabled, &r.LastStatus, &r.LastRunAt); err != nil {
		return nil, err
	}
	return &r, nil
}

// ListConfigs 列出配置（可按卫星过滤），含勾选项计数与任务摘要
func (r *Repository) ListConfigs(ctx context.Context, styleCode, parentGUID string) ([]*configRow, error) {
	query := configSelectSQL +
		` WHERE ($1 = '' OR c.style_code = $1) AND ($2 = '' OR c.parent_guid = $2) ORDER BY c.updated_at DESC`
	rows, err := r.db.QueryContext(ctx, query, styleCode, parentGUID)
	if err != nil {
		return nil, fmt.Errorf("查询配置列表失败: %w", err)
	}
	defer rows.Close()

	var list []*configRow
	for rows.Next() {
		row, err := scanConfigRow(rows)
		if err != nil {
			return nil, fmt.Errorf("扫描配置行失败: %w", err)
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

// GetConfig 按 ID 查询配置（含勾选项计数与任务摘要）
func (r *Repository) GetConfig(ctx context.Context, id int64) (*configRow, error) {
	row := r.db.QueryRowContext(ctx, configSelectSQL+` WHERE c.id = $1`, id)
	cfg, err := scanConfigRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询配置失败: %w", err)
	}
	return cfg, nil
}

// CreateConfig 创建配置，返回新 ID
func (r *Repository) CreateConfig(ctx context.Context, name, styleCode, parentGUID, satelliteName, remark string, periodDays int, owner string) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
INSERT INTO daily_report_config (name, style_code, parent_guid, satellite_name, remark, period_days, owner)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		name, styleCode, parentGUID, satelliteName, remark, periodDays, owner).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("创建配置失败: %w", err)
	}
	return id, nil
}

// UpdateConfig 更新配置名称/说明/周期/负责人（卫星字段只读，不提供修改）
func (r *Repository) UpdateConfig(ctx context.Context, id int64, name, remark *string, periodDays *int, owner *string) error {
	var sets []string
	var args []any
	if name != nil {
		args = append(args, *name)
		sets = append(sets, fmt.Sprintf("name = $%d", len(args)))
	}
	if remark != nil {
		args = append(args, *remark)
		sets = append(sets, fmt.Sprintf("remark = $%d", len(args)))
	}
	if periodDays != nil {
		args = append(args, *periodDays)
		sets = append(sets, fmt.Sprintf("period_days = $%d", len(args)))
	}
	if owner != nil {
		args = append(args, *owner)
		sets = append(sets, fmt.Sprintf("owner = $%d", len(args)))
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, id)
	query := fmt.Sprintf("UPDATE daily_report_config SET %s, updated_at = NOW() WHERE id = $%d",
		strings.Join(sets, ", "), len(args))
	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("更新配置失败: %w", err)
	}
	return nil
}

// DeleteConfig 删除配置（items/task/runs 级联删除）
func (r *Repository) DeleteConfig(ctx context.Context, id int64) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM daily_report_config WHERE id = $1", id); err != nil {
		return fmt.Errorf("删除配置失败: %w", err)
	}
	return nil
}

// ListItems 查询配置的全部勾选项
func (r *Repository) ListItems(ctx context.Context, configID int64) ([]ConfigItemDTO, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT item_guid, remark FROM daily_report_config_item WHERE config_id = $1 ORDER BY id", configID)
	if err != nil {
		return nil, fmt.Errorf("查询勾选项失败: %w", err)
	}
	defer rows.Close()

	items := make([]ConfigItemDTO, 0)
	for rows.Next() {
		var item ConfigItemDTO
		if err := rows.Scan(&item.ItemGUID, &item.Remark); err != nil {
			return nil, fmt.Errorf("扫描勾选项失败: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// ReplaceItems 全量覆盖勾选项（单事务 DELETE → 批量 INSERT）
func (r *Repository) ReplaceItems(ctx context.Context, configID int64, items []ConfigItemDTO) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, "DELETE FROM daily_report_config_item WHERE config_id = $1", configID); err != nil {
		return fmt.Errorf("清空勾选项失败: %w", err)
	}

	// 分批插入（每批 ≤1000 行 × 3 占位符，远低于 PG 占位符上限）
	const batch = 1000
	for start := 0; start < len(items); start += batch {
		end := start + batch
		if end > len(items) {
			end = len(items)
		}
		chunk := items[start:end]

		var sb strings.Builder
		sb.WriteString("INSERT INTO daily_report_config_item (config_id, item_guid, remark) VALUES ")
		args := make([]any, 0, len(chunk)*3)
		for i, item := range chunk {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(fmt.Sprintf("($%d, $%d, $%d)", i*3+1, i*3+2, i*3+3))
			args = append(args, configID, item.ItemGUID, item.Remark)
		}
		sb.WriteString(" ON CONFLICT (config_id, item_guid) DO NOTHING")
		if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
			return fmt.Errorf("批量插入勾选项失败: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交事务失败: %w", err)
	}
	return nil
}

// AddItems 批量新增勾选项（幂等：ON CONFLICT DO NOTHING 跳过已存在项）。
// 供"一键批量添加"使用；与 ReplaceItems 不同，不清空既有项。返回实际新增条数。
func (r *Repository) AddItems(ctx context.Context, configID int64, itemGUIDs []string) (int, error) {
	if len(itemGUIDs) == 0 {
		return 0, nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("开启事务失败: %w", err)
	}
	defer tx.Rollback()

	var added int
	// 分批插入（每批 ≤1000 行 × 3 占位符，与 ReplaceItems 同约束）
	const batch = 1000
	for start := 0; start < len(itemGUIDs); start += batch {
		end := start + batch
		if end > len(itemGUIDs) {
			end = len(itemGUIDs)
		}
		chunk := itemGUIDs[start:end]

		var sb strings.Builder
		sb.WriteString("INSERT INTO daily_report_config_item (config_id, item_guid, remark) VALUES ")
		args := make([]any, 0, len(chunk)*3)
		for i, guid := range chunk {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(fmt.Sprintf("($%d, $%d, $%d)", i*3+1, i*3+2, i*3+3))
			args = append(args, configID, guid, "")
		}
		sb.WriteString(" ON CONFLICT (config_id, item_guid) DO NOTHING")
		res, err := tx.ExecContext(ctx, sb.String(), args...)
		if err != nil {
			return 0, fmt.Errorf("批量插入勾选项失败: %w", err)
		}
		if n, err := res.RowsAffected(); err == nil {
			added += int(n)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("提交事务失败: %w", err)
	}
	return added, nil
}

// taskRow 任务查询行
type taskRow struct {
	ID          int64
	ConfigID    int64
	CronExpr    string
	Enabled     bool
	LastRunAt   sql.NullTime
	LastStatus  sql.NullString
	LastMessage sql.NullString
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

const taskSelectSQL = `SELECT id, config_id, cron_expr, enabled, last_run_at, last_status, last_message, created_at, updated_at
FROM daily_report_task`

func scanTaskRow(row interface{ Scan(dest ...any) error }) (*taskRow, error) {
	var t taskRow
	if err := row.Scan(&t.ID, &t.ConfigID, &t.CronExpr, &t.Enabled, &t.LastRunAt, &t.LastStatus,
		&t.LastMessage, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	return &t, nil
}

// GetTaskByConfig 查询配置的任务（不存在返回 nil, nil）
func (r *Repository) GetTaskByConfig(ctx context.Context, configID int64) (*taskRow, error) {
	row := r.db.QueryRowContext(ctx, taskSelectSQL+` WHERE config_id = $1`, configID)
	t, err := scanTaskRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询任务失败: %w", err)
	}
	return t, nil
}

// UpsertTask 创建或更新任务
func (r *Repository) UpsertTask(ctx context.Context, configID int64, cronExpr string, enabled bool) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO daily_report_task (config_id, cron_expr, enabled)
VALUES ($1, $2, $3)
ON CONFLICT (config_id) DO UPDATE SET cron_expr = EXCLUDED.cron_expr, enabled = EXCLUDED.enabled, updated_at = NOW()`,
		configID, cronExpr, enabled)
	if err != nil {
		return fmt.Errorf("保存任务失败: %w", err)
	}
	return nil
}

// UpdateTaskRunInfo 回写任务最近运行状态
func (r *Repository) UpdateTaskRunInfo(ctx context.Context, configID int64, status, message string) error {
	_, err := r.db.ExecContext(ctx, `
UPDATE daily_report_task SET last_run_at = NOW(), last_status = $2, last_message = $3, updated_at = NOW()
WHERE config_id = $1`, configID, status, message)
	if err != nil {
		return fmt.Errorf("更新任务运行状态失败: %w", err)
	}
	return nil
}

// EnabledTask 调度器加载的启用任务（含所属配置的卫星定位）
type EnabledTask struct {
	TaskID     int64
	ConfigID   int64
	CronExpr   string
	StyleCode  string
	ParentGUID string
}

// ListEnabledTasks 查询全部启用任务（供调度器重建条目）
func (r *Repository) ListEnabledTasks(ctx context.Context) ([]*EnabledTask, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT t.id, t.config_id, t.cron_expr, c.style_code, c.parent_guid
FROM daily_report_task t
JOIN daily_report_config c ON c.id = t.config_id
WHERE t.enabled = TRUE`)
	if err != nil {
		return nil, fmt.Errorf("查询启用任务失败: %w", err)
	}
	defer rows.Close()

	var list []*EnabledTask
	for rows.Next() {
		var t EnabledTask
		if err := rows.Scan(&t.TaskID, &t.ConfigID, &t.CronExpr, &t.StyleCode, &t.ParentGUID); err != nil {
			return nil, fmt.Errorf("扫描启用任务失败: %w", err)
		}
		list = append(list, &t)
	}
	return list, rows.Err()
}

// InsertRun 写入运行记录（开始），返回 runID
func (r *Repository) InsertRun(ctx context.Context, taskID, configID int64, triggerType string) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
INSERT INTO daily_report_run (task_id, config_id, trigger_type, status) VALUES ($1, $2, $3, 'running') RETURNING id`,
		taskID, configID, triggerType).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("写入运行记录失败: %w", err)
	}
	return id, nil
}

// FinishRun 结束运行记录
func (r *Repository) FinishRun(ctx context.Context, runID int64, status string, totalRules, enabledRules int, message string) error {
	_, err := r.db.ExecContext(ctx, `
UPDATE daily_report_run SET finished_at = NOW(), status = $2, total_rules = $3, enabled_rules = $4, message = $5
WHERE id = $1`, runID, status, totalRules, enabledRules, message)
	if err != nil {
		return fmt.Errorf("结束运行记录失败: %w", err)
	}
	return nil
}

// runRow 运行记录查询行（JOIN 配置表）
type runRow struct {
	ID            int64
	TaskID        int64
	ConfigID      int64
	ConfigName    string
	SatelliteName string
	StyleCode     string
	ParentGUID    string
	TriggerType   string
	StartedAt     time.Time
	FinishedAt    sql.NullTime
	Status        string
	TotalRules    int
	EnabledRules  int
	Message       sql.NullString
	Conclusion    string
}

const runSelectSQL = `
SELECT r.id, r.task_id, r.config_id,
       c.name, c.satellite_name, c.style_code, c.parent_guid,
       r.trigger_type, r.started_at, r.finished_at,
       r.status, r.total_rules, r.enabled_rules, r.message, r.conclusion
FROM daily_report_run r
JOIN daily_report_config c ON c.id = r.config_id`

func scanRunRow(row interface{ Scan(dest ...any) error }) (*runRow, error) {
	var r runRow
	if err := row.Scan(&r.ID, &r.TaskID, &r.ConfigID,
		&r.ConfigName, &r.SatelliteName, &r.StyleCode, &r.ParentGUID,
		&r.TriggerType, &r.StartedAt, &r.FinishedAt,
		&r.Status, &r.TotalRules, &r.EnabledRules, &r.Message, &r.Conclusion); err != nil {
		return nil, err
	}
	return &r, nil
}

// ListRuns 列出运行记录（按开始时间倒序）
func (r *Repository) ListRuns(ctx context.Context, configID int64, limit int) ([]*runRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := runSelectSQL + ` WHERE ($1 = 0 OR r.config_id = $1) ORDER BY r.started_at DESC LIMIT $2`
	rows, err := r.db.QueryContext(ctx, query, configID, limit)
	if err != nil {
		return nil, fmt.Errorf("查询运行记录失败: %w", err)
	}
	defer rows.Close()

	var list []*runRow
	for rows.Next() {
		row, err := scanRunRow(rows)
		if err != nil {
			return nil, fmt.Errorf("扫描运行记录失败: %w", err)
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

// GetRun 按 ID 查询单条运行记录
func (r *Repository) GetRun(ctx context.Context, runID int64) (*runRow, error) {
	row := r.db.QueryRowContext(ctx, runSelectSQL+` WHERE r.id = $1`, runID)
	run, err := scanRunRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询运行记录失败: %w", err)
	}
	return run, nil
}

// DeleteRun 删除运行记录（run_item 级联删除）
func (r *Repository) DeleteRun(ctx context.Context, runID int64) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM daily_report_run WHERE id = $1", runID)
	if err != nil {
		return fmt.Errorf("删除运行记录失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// UpdateRunConclusion 更新运行记录结论
func (r *Repository) UpdateRunConclusion(ctx context.Context, runID int64, conclusion string) error {
	res, err := r.db.ExecContext(ctx, `
UPDATE daily_report_run SET conclusion = $2 WHERE id = $1`, runID, conclusion)
	if err != nil {
		return fmt.Errorf("更新报告结论失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// UpdateRunItemRemarks 批量更新运行明细备注（仅更新本 run 已存在的 item_guid）
func (r *Repository) UpdateRunItemRemarks(ctx context.Context, runID int64, remarks []SaveRunItemRemarkDTO) (int, error) {
	if len(remarks) == 0 {
		return 0, nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("开启事务失败: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
UPDATE daily_report_run_item SET remark = $3
WHERE run_id = $1 AND item_guid = $2`)
	if err != nil {
		return 0, fmt.Errorf("准备更新明细备注失败: %w", err)
	}
	defer stmt.Close()

	updated := 0
	for _, it := range remarks {
		res, err := stmt.ExecContext(ctx, runID, it.ItemGUID, it.Remark)
		if err != nil {
			return 0, fmt.Errorf("更新明细备注失败: %w", err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			updated++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("提交事务失败: %w", err)
	}
	return updated, nil
}

// InsertRunItems 批量写入运行明细
func (r *Repository) InsertRunItems(ctx context.Context, runID int64, items []RuleJudgeResult) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO daily_report_run_item
(run_id, item_guid, para_code, para_name, para_unit, cmd_code, cmd_name, algorithm_name, values_json, remark, actual_value, passed, message, event_time)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`)
	if err != nil {
		return fmt.Errorf("准备插入运行明细失败: %w", err)
	}
	defer stmt.Close()

	for _, it := range items {
		valuesJSON, err := json.Marshal(it.Values)
		if err != nil {
			return fmt.Errorf("序列化 values 失败: %w", err)
		}
		_, err = stmt.ExecContext(ctx, runID, fmt.Sprintf("%d", it.ItemGUID),
			it.ParaCode, it.ParaName, it.ParaUnit, it.CmdCode, it.CmdName, it.AlgorithmName,
			valuesJSON, it.Remark, it.ActualValue, it.Passed, it.Message, it.EventTime)
		if err != nil {
			return fmt.Errorf("插入运行明细失败: %w", err)
		}
	}
	return tx.Commit()
}

// runItemRow 运行明细查询行
type runItemRow struct {
	ItemGUID      int64
	ParaCode      string
	ParaName      string
	ParaUnit      string
	CmdCode       string
	CmdName       string
	AlgorithmName string
	ValuesJSON    []byte
	Remark        string
	ActualValue   string
	Passed        bool
	Message       string
	EventTime     string
}

// ListRunItems 查询某次运行的判读明细
func (r *Repository) ListRunItems(ctx context.Context, runID int64) ([]runItemRow, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT item_guid, para_code, para_name, para_unit, cmd_code, cmd_name, algorithm_name,
       values_json, remark, actual_value, passed, message, event_time
FROM daily_report_run_item
WHERE run_id = $1
ORDER BY id`, runID)
	if err != nil {
		return nil, fmt.Errorf("查询运行明细失败: %w", err)
	}
	defer rows.Close()

	var list []runItemRow
	for rows.Next() {
		var row runItemRow
		var itemGUIDStr string
		if err := rows.Scan(&itemGUIDStr, &row.ParaCode, &row.ParaName, &row.ParaUnit,
			&row.CmdCode, &row.CmdName, &row.AlgorithmName, &row.ValuesJSON,
			&row.Remark, &row.ActualValue, &row.Passed, &row.Message, &row.EventTime); err != nil {
			return nil, fmt.Errorf("扫描运行明细失败: %w", err)
		}
		if g, err := parseInt64(itemGUIDStr); err == nil {
			row.ItemGUID = g
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

func parseInt64(s string) (int64, error) {
	var v int64
	_, err := fmt.Sscan(s, &v)
	return v, err
}

// ===== 星上软件版本统计勾选项 =====

// ListVersionItems 查询配置的版本统计项（按 sort_order、id）
func (r *Repository) ListVersionItems(ctx context.Context, configID int64) ([]VersionItemDTO, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT para_code, para_name, software_name, software_category, remark, sort_order
FROM daily_report_config_version_item
WHERE config_id = $1
ORDER BY sort_order, id`, configID)
	if err != nil {
		return nil, fmt.Errorf("查询版本统计项失败: %w", err)
	}
	defer rows.Close()

	items := make([]VersionItemDTO, 0)
	for rows.Next() {
		var it VersionItemDTO
		if err := rows.Scan(&it.ParaCode, &it.ParaName, &it.SoftwareName, &it.SoftwareCategory, &it.Remark, &it.SortOrder); err != nil {
			return nil, fmt.Errorf("扫描版本统计项失败: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ReplaceVersionItems 全量覆盖版本统计项（单事务 DELETE → 批量 INSERT）
func (r *Repository) ReplaceVersionItems(ctx context.Context, configID int64, items []VersionItemDTO) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, "DELETE FROM daily_report_config_version_item WHERE config_id = $1", configID); err != nil {
		return fmt.Errorf("清空版本统计项失败: %w", err)
	}

	const batch = 500
	for start := 0; start < len(items); start += batch {
		end := start + batch
		if end > len(items) {
			end = len(items)
		}
		chunk := items[start:end]

		var sb strings.Builder
		sb.WriteString(`INSERT INTO daily_report_config_version_item
(config_id, para_code, para_name, software_name, software_category, remark, sort_order) VALUES `)
		args := make([]any, 0, len(chunk)*7)
		for i, item := range chunk {
			if i > 0 {
				sb.WriteString(", ")
			}
			base := i*7 + 1
			sb.WriteString(fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base, base+1, base+2, base+3, base+4, base+5, base+6))
			args = append(args, configID, item.ParaCode, item.ParaName, item.SoftwareName,
				item.SoftwareCategory, item.Remark, item.SortOrder)
		}
		if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
			return fmt.Errorf("批量插入版本统计项失败: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交事务失败: %w", err)
	}
	return nil
}

// ===== 运行快照：星上软件版本统计 =====

// InsertRunVersionItems 批量写入运行版本快照
func (r *Repository) InsertRunVersionItems(ctx context.Context, runID int64, items []RunVersionItemDTO) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO daily_report_run_version_item
(run_id, para_code, para_name, software_name, software_category, remark, actual_value, event_time, sort_order)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`)
	if err != nil {
		return fmt.Errorf("准备插入版本快照失败: %w", err)
	}
	defer stmt.Close()

	for _, it := range items {
		if _, err := stmt.ExecContext(ctx, runID, it.ParaCode, it.ParaName, it.SoftwareName,
			it.SoftwareCategory, it.Remark, it.ActualValue, it.EventTime, it.SortOrder); err != nil {
			return fmt.Errorf("插入版本快照失败: %w", err)
		}
	}
	return tx.Commit()
}

// ListRunVersionItems 查询某次运行的版本统计快照
func (r *Repository) ListRunVersionItems(ctx context.Context, runID int64) ([]RunVersionItemDTO, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT para_code, para_name, software_name, software_category, remark, actual_value, event_time, sort_order
FROM daily_report_run_version_item
WHERE run_id = $1
ORDER BY sort_order, event_time, id`, runID)
	if err != nil {
		return nil, fmt.Errorf("查询版本快照失败: %w", err)
	}
	defer rows.Close()

	items := make([]RunVersionItemDTO, 0)
	for rows.Next() {
		var it RunVersionItemDTO
		if err := rows.Scan(&it.ParaCode, &it.ParaName, &it.SoftwareName, &it.SoftwareCategory,
			&it.Remark, &it.ActualValue, &it.EventTime, &it.SortOrder); err != nil {
			return nil, fmt.Errorf("扫描版本快照失败: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
