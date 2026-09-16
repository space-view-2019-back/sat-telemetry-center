package datacenter

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// =============================================================
// 遥测指令发送日志（PostgreSQL 业务事务数据）
//
// 对应前端「卫星数据接收 / 遥测指令发送数据」菜单的入库需求。
// 表结构严格对齐 md/发送指令日志录入.md §11：ins_sengd_logs（仅 8 列）。
// =============================================================

// InstructionSendLogModel 指令发送日志数据库实体（与 dto 严格分离，见架构规则 5）。
//
// 字段与迁移 014_instruction_send_log.sql / 文档 §11 一一对应，不含任何额外字段。
// JSON 标签对齐前端 camelCase 类型，保证列表渲染（无 json 标签时 Go 默认按 PascalCase 输出，
// 例如 SatelliteID → "SatelliteID"，导致前端拿不到 satelliteId / starCode）。
type InstructionSendLogModel struct {
	ID          int64     `db:"id"               json:"id"`
	SatelliteID int64     `db:"satellite_id"     json:"satelliteId"`
	InsID       int64     `db:"ins_id"           json:"insId"`
	InsCode     string    `db:"ins_code"         json:"insCode"`
	InsName     string    `db:"ins_name"         json:"insName"`
	RefWaterID  string    `db:"ref_water_id"     json:"refWaterId"`
	SendUser    string    `db:"send_user"        json:"sendUser"`
	SendTime    time.Time `db:"send_time"        json:"sendTime"`
	CreateAt    time.Time `db:"create_at"        json:"createAt"`
}

// Repository 指令发送日志数据访问层（PostgreSQL）。
type Repository struct {
	db *sqlx.DB
}

// NewRepository 构造 Repository。
func NewRepository(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

// resolveSatelliteID 由 satelliteCode 反查 b_satellite.id。
func (r *Repository) resolveSatelliteID(ctx context.Context, satelliteCode string) (int64, error) {
	var id int64
	err := r.db.GetContext(ctx, &id,
		`SELECT id FROM b_satellite WHERE satellite_code = $1 LIMIT 1`, satelliteCode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, apperrors.New(apperrors.CodeInvalidArgument,
				fmt.Sprintf("卫星编码 %s 在 b_satellite 中不存在", satelliteCode))
		}
		return 0, apperrors.Wrap(apperrors.CodeInternal, "查询卫星失败", err)
	}
	return id, nil
}

// resolveInstruction 按 satellite_id + insCode 匹配 b_instruction，
// 返回 id / ins_code / ins_name（对应文档 §5.3：必须同时用两个条件）。
//
// insGroupID > 0 时同时校验 ins_group_id（前端三级联动卫星→指令组→指令必传）。
func (r *Repository) resolveInstruction(ctx context.Context, satelliteID, insGroupID int64, insCode string) (int64, string, string, error) {
	var (
		id   int64
		code string
		name string
		err  error
	)
	if insGroupID > 0 {
		err = r.db.QueryRowxContext(ctx,
			`SELECT id, ins_code, ins_name FROM b_instruction WHERE satellite_id = $1 AND ins_group_id = $2 AND ins_code = $3 LIMIT 1`,
			satelliteID, insGroupID, insCode).
			Scan(&id, &code, &name)
	} else {
		err = r.db.QueryRowxContext(ctx,
			`SELECT id, ins_code, ins_name FROM b_instruction WHERE satellite_id = $1 AND ins_code = $2 LIMIT 1`,
			satelliteID, insCode).
			Scan(&id, &code, &name)
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "", "", apperrors.New(apperrors.CodeInvalidArgument,
				fmt.Sprintf("卫星 %d 不存在对应指令 %s", satelliteID, insCode))
		}
		return 0, "", "", apperrors.Wrap(apperrors.CodeInternal, "查询指令失败", err)
	}
	return id, code, name, nil
}

// resolveInstructionGroup 校验（satellite_id, ins_group_code）存在，
// 返回指令组 id；若不存在则报"当前卫星不存在对应指令组"。
func (r *Repository) resolveInstructionGroup(ctx context.Context, satelliteID int64, insGroupCode string) (int64, error) {
	var id int64
	err := r.db.GetContext(ctx, &id,
		`SELECT id FROM b_instruction_group WHERE satellite_id = $1 AND ins_group_code = $2 LIMIT 1`,
		satelliteID, insGroupCode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, apperrors.New(apperrors.CodeInvalidArgument,
				fmt.Sprintf("卫星 %d 不存在对应指令组 %s", satelliteID, insGroupCode))
		}
		return 0, apperrors.Wrap(apperrors.CodeInternal, "查询指令组失败", err)
	}
	return id, nil
}

// Create 写入单条指令发送日志（ins_sengd_logs）。
//
// 入参 model 已由 service 完成 starCode / insCode → id 的反查与字段映射
// （见文档 §5.2 / §5.3 / §6）；落库失败直接上抛，由 handler 转 500。
func (r *Repository) Create(ctx context.Context, m InstructionSendLogModel) error {
	_, err := r.db.NamedExecContext(ctx, `
		INSERT INTO ins_sengd_logs
			(id, satellite_id, ins_id, ins_code, ins_name, ref_water_id, send_user, send_time, create_at)
		VALUES
			(:id, :satellite_id, :ins_id, :ins_code, :ins_name, :ref_water_id, :send_user, :send_time, :create_at)
	`, m)
	if err != nil {
		return apperrors.Wrap(apperrors.CodeInternal, "指令发送记录保存失败", err)
	}
	return nil
}

// ListInstructionSendLogs 按条件分页查询已落库的指令发送日志（LEFT JOIN 透出编码）。
//
// 仅支持带起止时间范围或卫星编码的查询（避免无边界全量扫描，见架构规则 7 精神）。
func (r *Repository) ListInstructionSendLogs(
	ctx context.Context,
	satelliteCode string,
	start, end time.Time,
	page, pageSize int,
) ([]InstructionSendLogListItem, int64, error) {
	where := " WHERE 1=1"
	args := map[string]any{}
	if satelliteCode != "" {
		where += " AND s.satellite_code = :satellite_code"
		args["satellite_code"] = satelliteCode
	}
	if !start.IsZero() && !end.IsZero() {
		where += " AND l.create_at >= :start AND l.create_at <= :end"
		args["start"] = start
		args["end"] = end
	}

	var total int64
	countSQL := `SELECT COUNT(1) FROM ins_sengd_logs l
		LEFT JOIN b_satellite s ON s.id = l.satellite_id` + where
	countSQL, cargs, err := sqlx.Named(countSQL, args)
	if err != nil {
		return nil, 0, apperrors.Wrap(apperrors.CodeInternal, "统计指令发送日志失败", err)
	}
	countSQL = r.db.Rebind(countSQL)
	if err := r.db.GetContext(ctx, &total, countSQL, cargs...); err != nil {
		return nil, 0, apperrors.Wrap(apperrors.CodeInternal, "统计指令发送日志失败", err)
	}
	if total == 0 {
		return []InstructionSendLogListItem{}, 0, nil
	}

	offset := (page - 1) * pageSize
	listSQL := `SELECT l.id, l.satellite_id, l.ins_id, l.ins_code, l.ins_name, l.ref_water_id,
			l.send_user, l.send_time, l.create_at,
			s.satellite_code AS satellite_code
		FROM ins_sengd_logs l
		LEFT JOIN b_satellite s ON s.id = l.satellite_id` + where +
		` ORDER BY l.create_at DESC LIMIT :limit OFFSET :offset`
	args["limit"] = pageSize
	args["offset"] = offset
	listSQL, largs, err := sqlx.Named(listSQL, args)
	if err != nil {
		return nil, 0, apperrors.Wrap(apperrors.CodeInternal, "查询指令发送日志失败", err)
	}
	listSQL = r.db.Rebind(listSQL)
	var rows []InstructionSendLogListItem
	if err := r.db.SelectContext(ctx, &rows, listSQL, largs...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return []InstructionSendLogListItem{}, 0, nil
		}
		return nil, 0, apperrors.Wrap(apperrors.CodeInternal, "查询指令发送日志失败", err)
	}
	return rows, total, nil
}

// InstructionSendLogListItem 列表查询返回的结构（含 LEFT JOIN 透出的 satellite_code）。
//
// JSON 键 starCode 与前端 `InstructionSendLogItem.starCode` 对齐。
type InstructionSendLogListItem struct {
	InstructionSendLogModel
	SatelliteCode string `db:"satellite_code" json:"starCode"`
}
