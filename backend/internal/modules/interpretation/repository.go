package interpretation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"sat-telemetry-eval/backend/internal/platform/snowflake"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// Repository PG 数据访问层。
type Repository struct {
	db *sqlx.DB
}

// NewRepository 构造 Repository。
func NewRepository(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

// BeginTx 启动事务（与 sqlx 同名方法一致语义）。
//
// 本模块在 service.processOneSatellite 中通过 s.db.BeginTxx 创建事务，
// 但 Repository 内部所有方法仍走 r.db（sqlx 不自动关联 ctx 事务）。
// 因此这里暴露的 tx 仅用于 service 层的事务占位（防止资源未释放）。
// 真实一致性靠"单颗卫星失败时回滚该卫星所有 PG 写入 + TDengine 子表保留策略"
// + 同步日志状态机实现（详见 service.SyncBaseData 注释）。
func (r *Repository) BeginTx(ctx context.Context) (*sqlx.Tx, error) {
	return r.db.BeginTxx(ctx, nil)
}

// =============================================================
// 卫星
// =============================================================

// GetSatelliteByID 按 ID 查询卫星。
func (r *Repository) GetSatelliteByID(ctx context.Context, id int64) (*B_satellite, error) {
	var row B_satellite
	err := r.db.GetContext(ctx, &row,
		`SELECT id, satellite_name, satellite_code, source, create_at
		   FROM b_satellite
		  WHERE id = $1
		  LIMIT 1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.CodeNotFound, "卫星不存在")
		}
		return nil, err
	}
	return &row, nil
}

// GetSatelliteByCode 按 source + satellite_code 查询卫星。
func (r *Repository) GetSatelliteByCode(ctx context.Context, source int, code string) (*B_satellite, error) {
	var row B_satellite
	err := r.db.GetContext(ctx, &row,
		`SELECT id, satellite_name, satellite_code, source, create_at
		   FROM b_satellite
		  WHERE source = $1 AND satellite_code = $2
		  LIMIT 1`, source, code)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// InsertSatellite 插入卫星，返回写入的 ID。
func (r *Repository) InsertSatellite(ctx context.Context, name, code string, source int) (int64, error) {
	id := snowflake.Next()
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO b_satellite (id, satellite_name, satellite_code, source, create_at)
		 VALUES ($1, $2, $3, $4, NOW())`,
		id, name, code, source)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, apperrors.New(apperrors.CodeConflict,
				fmt.Sprintf("卫星编码 %s 已存在", code))
		}
		return 0, err
	}
	return id, nil
}

// UpdateSatelliteName 更新卫星名称。
func (r *Repository) UpdateSatelliteName(ctx context.Context, id int64, name string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE b_satellite SET satellite_name = $2 WHERE id = $1`, id, name)
	return err
}

// ListPackagesBySatellite 拉取某卫星下全部遥测包。
func (r *Repository) ListPackagesBySatellite(ctx context.Context, source int, satelliteID int64) ([]B_package, error) {
	rows := []B_package{}
	err := r.db.SelectContext(ctx, &rows,
		`SELECT id, satellite_id, package_name, package_code, source, create_at, update_at
		   FROM b_package
		  WHERE source = $1 AND satellite_id = $2
		  ORDER BY id ASC`, source, satelliteID)
	return rows, err
}

// ListParamsByPackage 拉取某遥测包下全部参数。
func (r *Repository) ListParamsByPackage(ctx context.Context, source int, packageID int64) ([]B_param, error) {
	rows := []B_param{}
	err := r.db.SelectContext(ctx, &rows,
		`SELECT id, satellite_id, package_id, para_name, para_code, para_type,
		        proc_desc, proc_id, source, create_at, update_at
		   FROM b_param
		  WHERE source = $1 AND package_id = $2
		  ORDER BY id ASC`, source, packageID)
	return rows, err
}

// TreePackageRow repository 内部扁平化行。
//
// 仅 GetSatelliteTreeData 使用：一次 LEFT JOIN 把 b_package 与 b_param
// 拼成扁平结果，每一行要么代表「一个 package + 它的某个 param」，
// 要么代表「一个 package + 一个 NULL param」（包下没有任何参数的情况）。
// 字段全部用 db tag 别名前缀（pkg_ / pm_），避免两表同名列冲突。
//
// 配套方法：GetSatelliteTreeData、service.GetSatelliteTree。
// 配套索引：migrations/010_param_detail_sort_index.sql。
type TreePackageRow struct {
	PkgID          int64     `db:"pkg_id"`
	PkgSatelliteID int64     `db:"pkg_satellite_id"`
	PkgPackageName string    `db:"pkg_package_name"`
	PkgPackageCode string    `db:"pkg_package_code"`
	PkgSource      int64     `db:"pkg_source"`
	PkgCreateAt    time.Time `db:"pkg_create_at"`
	PkgUpdateAt    time.Time `db:"pkg_update_at"`

	// pm_* 字段全部用 sql.NullXxx：LEFT JOIN 时若包下无 param 则为 NULL，
	// 直接用裸类型会让 sqlx 在 NULL 列报错。Service 层用 PmID.Valid 判空。
	PmID          sql.NullInt64  `db:"pm_id"`
	PmSatelliteID sql.NullInt64  `db:"pm_satellite_id"`
	PmPackageID   sql.NullInt64  `db:"pm_package_id"`
	PmParaName    sql.NullString `db:"pm_para_name"`
	PmParaCode    sql.NullString `db:"pm_para_code"`
	PmParaType    sql.NullInt64  `db:"pm_para_type"`
	PmProcDesc    sql.NullString `db:"pm_proc_desc"`
	PmProcID      sql.NullInt64  `db:"pm_proc_id"`
	PmSource      sql.NullInt64  `db:"pm_source"`
	PmCreateAt    sql.NullTime   `db:"pm_create_at"`
	PmUpdateAt    sql.NullTime   `db:"pm_update_at"`
}

// GetSatelliteTreeData 单条 LEFT JOIN 同时拉出某卫星下全部 packages 与 params，
// 按 package_code ASC、para_code ASC 排序，组装成扁平行交给 service 端去重。
//
// 与 service.GetSatelliteTree 配合使用：
//   - 替代原 1+N 次查询模式（1 次查 packages + N 次查 params），单次往返；
//   - LEFT JOIN 保留无 param 的空包（仍出现在结果里，pm_* 字段全为 NULL）；
//   - 排序稳定：相同 package_code 的行连续在一起，方便 service 在 Go 端
//     用一次遍历就完成「按 package 分组 + 累加 ParamCount」。
//
// 返回空切片（不报错）表示该卫星下没有任何 package。
//
// 配套索引：migrations/010_param_detail_sort_index.sql。
func (r *Repository) GetSatelliteTreeData(ctx context.Context, satelliteID int64) ([]TreePackageRow, error) {
	rows := []TreePackageRow{}
	err := r.db.SelectContext(ctx, &rows,
		`SELECT
		    pkg.id            AS pkg_id,
		    pkg.satellite_id  AS pkg_satellite_id,
		    pkg.package_name  AS pkg_package_name,
		    pkg.package_code  AS pkg_package_code,
		    pkg.source        AS pkg_source,
		    pkg.create_at     AS pkg_create_at,
		    pkg.update_at     AS pkg_update_at,
		    pm.id             AS pm_id,
		    pm.satellite_id   AS pm_satellite_id,
		    pm.package_id     AS pm_package_id,
		    pm.para_name      AS pm_para_name,
		    pm.para_code      AS pm_para_code,
		    pm.para_type      AS pm_para_type,
		    pm.proc_desc      AS pm_proc_desc,
		    pm.proc_id        AS pm_proc_id,
		    pm.source         AS pm_source,
		    pm.create_at      AS pm_create_at,
		    pm.update_at      AS pm_update_at
		   FROM b_package pkg
		   LEFT JOIN b_param pm ON pm.package_id = pkg.id
		  WHERE pkg.satellite_id = $1
		  ORDER BY pkg.package_code ASC, pm.para_code ASC`,
		satelliteID)
	return rows, err
}

// InsertPackage 插入遥测包，返回写入的 ID。
func (r *Repository) InsertPackage(ctx context.Context, satelliteID int64, name, code string, source int) (int64, error) {
	id := snowflake.Next()
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO b_package (id, satellite_id, package_name, package_code, source, create_at, update_at)
		 VALUES ($1, $2, $3, $4, $5, NOW(), NOW())`,
		id, satelliteID, name, code, source)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, apperrors.New(apperrors.CodeConflict,
				fmt.Sprintf("遥测包编码 %s 已存在", code))
		}
		return 0, err
	}
	return id, nil
}

// UpdatePackage 更新遥测包名称。
func (r *Repository) UpdatePackage(ctx context.Context, id int64, name string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE b_package SET package_name = $2, update_at = NOW() WHERE id = $1`, id, name)
	return err
}

// DeletePackageByID 物理删除遥测包。
func (r *Repository) DeletePackageByID(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM b_package WHERE id = $1`, id)
	return err
}

// InsertParam 插入参数。
func (r *Repository) InsertParam(ctx context.Context, satelliteID, packageID int64, name, code, procDesc string, procID, paraType, source int) (int64, error) {
	id := snowflake.Next()
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO b_param (id, satellite_id, package_id, para_name, para_code, para_type,
		                      proc_desc, proc_id, source, create_at, update_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), NOW())`,
		id, satelliteID, packageID, name, code, paraType, procDesc, procID, source)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, apperrors.New(apperrors.CodeConflict,
				fmt.Sprintf("参数编码 %s 已存在", code))
		}
		return 0, err
	}
	return id, nil
}

// UpdateParam 更新参数。
func (r *Repository) UpdateParam(ctx context.Context, id int64, name, procDesc string, procID, paraType int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE b_param
		    SET para_name = $2, proc_desc = $3, proc_id = $4, para_type = $5, update_at = NOW()
		  WHERE id = $1`, id, name, procDesc, procID, paraType)
	return err
}

// GetPackageByCodes 按 source + satelliteCode + packageCode 查询遥测包。
//
// 流程：先在 b_satellite 中按 (source, satellite_code) 查到 satellite_id，
// 再按 (source, satellite_id, package_code) 在 b_package 中查 id。
// 查不到返回 nil + nil（不报错），调用方自行按"未匹配"处理。
func (r *Repository) GetPackageByCodes(ctx context.Context, source int, satelliteCode, packageCode string) (*B_package, int64, error) {
	sat, err := r.GetSatelliteByCode(ctx, source, satelliteCode)
	if err != nil {
		return nil, 0, err
	}
	if sat == nil {
		return nil, 0, nil
	}
	var row B_package
	err = r.db.GetContext(ctx, &row,
		`SELECT id, satellite_id, package_name, package_code, source, create_at, update_at
		   FROM b_package
		  WHERE source = $1 AND satellite_id = $2 AND package_code = $3
		  LIMIT 1`, source, sat.ID, packageCode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sat.ID, nil
		}
		return nil, sat.ID, err
	}
	return &row, sat.ID, nil
}

// GetParamByCodes 按 source + satelliteCode + paraCode 查询参数。
//
// 注意：b_param 的唯一键是 (source, package_id, para_code)，同名参数跨包只允许一条；
// 这里先按 satelliteCode 查到 satellite，再在该卫星范围内查找同名参数 —— 跨包
// 同名会被合并到首条记录的 package_id 下，业务上视为「该参数从属于最早建包的包」。
func (r *Repository) GetParamByCodes(ctx context.Context, source int, satelliteCode, paraCode string) (*B_param, int64, error) {
	sat, err := r.GetSatelliteByCode(ctx, source, satelliteCode)
	if err != nil {
		return nil, 0, err
	}
	if sat == nil {
		return nil, 0, nil
	}
	var row B_param
	err = r.db.GetContext(ctx, &row,
		`SELECT id, satellite_id, package_id, para_name, para_code, para_type,
		        proc_desc, proc_id, source, create_at, update_at
		   FROM b_param
		  WHERE source = $1 AND satellite_id = $2 AND para_code = $3
		  LIMIT 1`, source, sat.ID, paraCode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sat.ID, nil
		}
		return nil, sat.ID, err
	}
	return &row, sat.ID, nil
}

// UpdateParamParaType 只更新 b_param.para_type 字段。
//
// 用于「应用分类」流程：用户已确认 AI 建议的分类结果，要把分类值写回数据库。
// 只动 para_type 与 update_at，不动其他字段，避免覆盖 proc_id / proc_desc 等
// 由统一接入接口维护的业务字段。
func (r *Repository) UpdateParamParaType(ctx context.Context, id int64, paraType int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE b_param
		    SET para_type = $2, update_at = NOW()
		  WHERE id = $1`, id, paraType)
	return err
}

// BatchUpdateParamParaType 按 ID 集合批量更新 para_type，返回实际命中的行数。
//
// 用于「应用分类」流程的批量场景。
// 实现说明：
//  1. 先用单 SQL 把传入 ID 集合的 para_type 全部更新到一个临时值（不影响外部）；
//     由于每个 ID 需要的目标 para_type 不同，无法一条 SQL 完成「按 ID 区分赋值」，
//     这里采用 pg 的 UPDATE ... FROM (VALUES ...) 模式：每条 ID 自带目标 type。
//
// 注意：底层用 pg 数组字面量展开 + UNNEST，单次往返完成 N 行写入。
func (r *Repository) BatchUpdateParamParaType(ctx context.Context, items map[int64]int) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	ids := make([]int64, 0, len(items))
	types := make([]int, 0, len(items))
	for id, t := range items {
		ids = append(ids, id)
		types = append(types, t)
	}
	const sqlText = `
		UPDATE b_param AS bp
		   SET para_type = v.type, update_at = NOW()
		  FROM UNNEST($1::bigint[], $2::int[]) AS v(id, type)
		 WHERE bp.id = v.id
	`
	res, err := r.db.ExecContext(ctx, sqlText, pq.Array(ids), pq.Array(types))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// DeleteParamByID 物理删除参数。
func (r *Repository) DeleteParamByID(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM b_param WHERE id = $1`, id)
	return err
}

// DeleteParamsByPackage 物理删除某包下全部参数。
func (r *Repository) DeleteParamsByPackage(ctx context.Context, packageID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM b_param WHERE package_id = $1`, packageID)
	return err
}

// =============================================================
// 基础数据存在性批量查询（用于批量入库时的合法性校验）
// =============================================================

// ExistingSatelliteIDs 返回传入 ID 集合中实际存在的卫星 ID 集合。
func (r *Repository) ExistingSatelliteIDs(ctx context.Context, ids []int64) (map[int64]struct{}, error) {
	if len(ids) == 0 {
		return map[int64]struct{}{}, nil
	}
	rows := []int64{}
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id FROM b_satellite WHERE id = ANY($1::bigint[])`, pq.Array(ids)); err != nil {
		return nil, err
	}
	out := make(map[int64]struct{}, len(rows))
	for _, id := range rows {
		out[id] = struct{}{}
	}
	return out, nil
}

// ExistingPackageIDs 返回传入 ID 集合中实际存在的遥测包 ID 集合。
func (r *Repository) ExistingPackageIDs(ctx context.Context, ids []int64) (map[int64]struct{}, error) {
	if len(ids) == 0 {
		return map[int64]struct{}{}, nil
	}
	rows := []int64{}
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id FROM b_package WHERE id = ANY($1::bigint[])`, pq.Array(ids)); err != nil {
		return nil, err
	}
	out := make(map[int64]struct{}, len(rows))
	for _, id := range rows {
		out[id] = struct{}{}
	}
	return out, nil
}

// ExistingParamIDs 返回传入 ID 集合中实际存在的参数 ID 集合。
func (r *Repository) ExistingParamIDs(ctx context.Context, ids []int64) (map[int64]struct{}, error) {
	if len(ids) == 0 {
		return map[int64]struct{}{}, nil
	}
	rows := []int64{}
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id FROM b_param WHERE id = ANY($1::bigint[])`, pq.Array(ids)); err != nil {
		return nil, err
	}
	out := make(map[int64]struct{}, len(rows))
	for _, id := range rows {
		out[id] = struct{}{}
	}
	return out, nil
}

// =============================================================
// 只读查询
// =============================================================

// ListSatellites 卫星分页列表。
//
// 同时计算每个卫星下的遥测包/参数总数（子查询），便于前端展示。
func (r *Repository) ListSatellites(ctx context.Context, q SatelliteListReq) ([]B_satellite, int64, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	where := []string{"1=1"}
	args := []any{}
	idx := 1
	if q.Keyword != "" {
		where = append(where,
			"(satellite_name ILIKE $"+itoa(idx)+
				" OR satellite_code ILIKE $"+itoa(idx)+")")
		args = append(args, "%"+q.Keyword+"%")
		idx++
	}
	if q.Source != nil {
		where = append(where, "source = $"+itoa(idx))
		args = append(args, *q.Source)
		idx++
	}
	clause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM b_satellite WHERE "+clause, args...); err != nil {
		return nil, 0, err
	}

	listSQL := `SELECT id, satellite_name, satellite_code, source, create_at
	              FROM b_satellite WHERE ` + clause + `
	          ORDER BY id DESC
	             LIMIT $` + itoa(idx) + ` OFFSET $` + itoa(idx+1)
	args = append(args, pageSize, offset)

	rows := []B_satellite{}
	if err := r.db.SelectContext(ctx, &rows, listSQL, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// CountPackagesBySatellite 统计某卫星下遥测包数。
func (r *Repository) CountPackagesBySatellite(ctx context.Context, satelliteID int64) (int, error) {
	var n int
	err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(1) FROM b_package WHERE satellite_id = $1`, satelliteID)
	return n, err
}

// CountParamsBySatellite 统计某卫星下参数数。
func (r *Repository) CountParamsBySatellite(ctx context.Context, satelliteID int64) (int, error) {
	var n int
	err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(1) FROM b_param WHERE satellite_id = $1`, satelliteID)
	return n, err
}

// CountParamsByPackage 统计某包下参数数。
func (r *Repository) CountParamsByPackage(ctx context.Context, packageID int64) (int, error) {
	var n int
	err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(1) FROM b_param WHERE package_id = $1`, packageID)
	return n, err
}

// ListPackages 遥测包分页列表。
func (r *Repository) ListPackages(ctx context.Context, q PackageListReq) ([]PackageListRow, int64, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	where := []string{"1=1"}
	args := []any{}
	idx := 1
	if q.SatelliteID != "" {
		if v, err := parseInt64(q.SatelliteID); err == nil {
			where = append(where, "p.satellite_id = $"+itoa(idx))
			args = append(args, v)
			idx++
		}
	}
	if q.Keyword != "" {
		where = append(where,
			"(p.package_name ILIKE $"+itoa(idx)+
				" OR p.package_code ILIKE $"+itoa(idx)+")")
		args = append(args, "%"+q.Keyword+"%")
		idx++
	}
	clause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM b_package p WHERE "+clause, args...); err != nil {
		return nil, 0, err
	}

	listSQL := `SELECT p.id, p.satellite_id, p.package_name, p.package_code, p.source,
	                   p.create_at, p.update_at,
	                   s.satellite_code
	              FROM b_package p
	              LEFT JOIN b_satellite s ON s.id = p.satellite_id
	             WHERE ` + clause + `
	          ORDER BY p.id DESC
	             LIMIT $` + itoa(idx) + ` OFFSET $` + itoa(idx+1)
	args = append(args, pageSize, offset)

	rows := []PackageListRow{}
	if err := r.db.SelectContext(ctx, &rows, listSQL, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// PackageListRow 遥测包列表行（含卫星编码）。
type PackageListRow struct {
	ID            int64     `db:"id"`
	SatelliteID   int64     `db:"satellite_id"`
	SatelliteCode string    `db:"satellite_code"`
	PackageName   string    `db:"package_name"`
	PackageCode   string    `db:"package_code"`
	Source        int       `db:"source"`
	CreateAt      time.Time `db:"create_at"`
	UpdateAt      time.Time `db:"update_at"`
}

// ListParams 参数分页列表。
func (r *Repository) ListParams(ctx context.Context, q ParamListReq) ([]B_param, int64, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	where := []string{"1=1"}
	args := []any{}
	idx := 1
	if q.PackageID != "" {
		if v, err := parseInt64(q.PackageID); err == nil {
			where = append(where, "package_id = $"+itoa(idx))
			args = append(args, v)
			idx++
		}
	}
	if q.SatelliteID != "" {
		if v, err := parseInt64(q.SatelliteID); err == nil {
			where = append(where, "satellite_id = $"+itoa(idx))
			args = append(args, v)
			idx++
		}
	}
	if q.Keyword != "" {
		where = append(where,
			"(para_name ILIKE $"+itoa(idx)+
				" OR para_code ILIKE $"+itoa(idx)+")")
		args = append(args, "%"+q.Keyword+"%")
		idx++
	}
	if q.ParaType != nil {
		where = append(where, "para_type = $"+itoa(idx))
		args = append(args, *q.ParaType)
		idx++
	}
	if q.ProcID != nil {
		where = append(where, "proc_id = $"+itoa(idx))
		args = append(args, *q.ProcID)
		idx++
	}
	clause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM b_param WHERE "+clause, args...); err != nil {
		return nil, 0, err
	}

	listSQL := `SELECT id, satellite_id, package_id, para_name, para_code, para_type,
	                   proc_desc, proc_id, source, create_at, update_at
	              FROM b_param WHERE ` + clause + `
	          ORDER BY id DESC
	             LIMIT $` + itoa(idx) + ` OFFSET $` + itoa(idx+1)
	args = append(args, pageSize, offset)

	rows := []B_param{}
	if err := r.db.SelectContext(ctx, &rows, listSQL, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// =============================================================
// 指令组 / 指令 只读查询
// =============================================================

// InstructionGroupListRow 指令组列表行（含卫星编码与指令数）。
type InstructionGroupListRow struct {
	ID               int64     `db:"id"`
	SatelliteID      int64     `db:"satellite_id"`
	SatelliteCode    string    `db:"satellite_code"`
	InsGroupName     string    `db:"ins_group_name"`
	InsGroupCode     string    `db:"ins_group_code"`
	Source           int       `db:"source"`
	Tags             int       `db:"tags"`
	InstructionCount int       `db:"instruction_count"`
	CreateAt         time.Time `db:"create_at"`
	UpdateAt         time.Time `db:"update_at"`
}

// ListInstructionGroups 指令组分页列表。
func (r *Repository) ListInstructionGroups(ctx context.Context, q InstructionGroupListReq) ([]InstructionGroupListRow, int64, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	where := []string{"1=1"}
	args := []any{}
	idx := 1
	if q.SatelliteID != "" {
		if v, err := parseInt64(q.SatelliteID); err == nil {
			where = append(where, "g.satellite_id = $"+itoa(idx))
			args = append(args, v)
			idx++
		}
	}
	if q.Keyword != "" {
		where = append(where,
			"(g.ins_group_name ILIKE $"+itoa(idx)+
				" OR g.ins_group_code ILIKE $"+itoa(idx)+")")
		args = append(args, "%"+q.Keyword+"%")
		idx++
	}
	clause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM b_instruction_group g WHERE "+clause, args...); err != nil {
		return nil, 0, err
	}

	listSQL := `SELECT g.id, g.satellite_id, s.satellite_code, g.ins_group_name, g.ins_group_code,
	                   g.source, g.tags,
	                   (SELECT COUNT(1) FROM b_instruction i WHERE i.ins_group_id = g.id) AS instruction_count,
	                   g.create_at, g.update_at
	              FROM b_instruction_group g
	              LEFT JOIN b_satellite s ON s.id = g.satellite_id
	             WHERE ` + clause + `
	          ORDER BY g.id DESC
	             LIMIT $` + itoa(idx) + ` OFFSET $` + itoa(idx+1)
	args = append(args, pageSize, offset)

	rows := []InstructionGroupListRow{}
	if err := r.db.SelectContext(ctx, &rows, listSQL, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// InstructionListRow 指令列表行（含指令组信息）。
type InstructionListRow struct {
	ID            int64     `db:"id"`
	SatelliteID   int64     `db:"satellite_id"`
	SatelliteCode string    `db:"satellite_code"`
	InsGroupID    int64     `db:"ins_group_id"`
	InsGroupName  string    `db:"ins_group_name"`
	InsGroupCode  string    `db:"ins_group_code"`
	InsName       string    `db:"ins_name"`
	InsCode       string    `db:"ins_code"`
	CreateAt      time.Time `db:"create_at"`
	UpdateAt      time.Time `db:"update_at"`
}

// ListInstructions 指令分页列表。
func (r *Repository) ListInstructions(ctx context.Context, q InstructionListReq) ([]InstructionListRow, int64, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	where := []string{"1=1"}
	args := []any{}
	idx := 1
	if q.InsGroupID != "" {
		if v, err := parseInt64(q.InsGroupID); err == nil {
			where = append(where, "i.ins_group_id = $"+itoa(idx))
			args = append(args, v)
			idx++
		}
	}
	if q.SatelliteID != "" {
		if v, err := parseInt64(q.SatelliteID); err == nil {
			where = append(where, "i.satellite_id = $"+itoa(idx))
			args = append(args, v)
			idx++
		}
	}
	if q.Keyword != "" {
		where = append(where,
			"(i.ins_name ILIKE $"+itoa(idx)+
				" OR i.ins_code ILIKE $"+itoa(idx)+")")
		args = append(args, "%"+q.Keyword+"%")
		idx++
	}
	clause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM b_instruction i WHERE "+clause, args...); err != nil {
		return nil, 0, err
	}

	listSQL := `SELECT i.id, i.satellite_id, s.satellite_code, i.ins_group_id, g.ins_group_name, g.ins_group_code,
	                   i.ins_name, i.ins_code, i.create_at, i.update_at
	              FROM b_instruction i
	              LEFT JOIN b_instruction_group g ON g.id = i.ins_group_id
	              LEFT JOIN b_satellite s ON s.id = i.satellite_id
	             WHERE ` + clause + `
	          ORDER BY i.id DESC
	             LIMIT $` + itoa(idx) + ` OFFSET $` + itoa(idx+1)
	args = append(args, pageSize, offset)

	rows := []InstructionListRow{}
	if err := r.db.SelectContext(ctx, &rows, listSQL, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// =============================================================
// 指令组 / 指令 写入（指令同步全量写入使用）
// =============================================================

// UpsertInstructionGroup 指令组 upsert（按 satellite_id + ins_group_code 唯一键），返回 ID。
func (r *Repository) UpsertInstructionGroup(ctx context.Context, satelliteID int64, name, code string, source, tags int) (int64, error) {
	var id int64
	err := r.db.QueryRowxContext(ctx,
		`INSERT INTO b_instruction_group (id, satellite_id, ins_group_name, ins_group_code, source, tags, create_at, update_at)
		 VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		 ON CONFLICT (satellite_id, ins_group_code)
		 DO UPDATE SET ins_group_name = EXCLUDED.ins_group_name,
		               tags = EXCLUDED.tags,
		               update_at = NOW()
		 RETURNING id`,
		snowflake.Next(), satelliteID, name, code, source, tags).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// UpsertInstruction 指令 upsert（按 satellite_id + ins_group_id + ins_code 唯一键），返回 ID。
func (r *Repository) UpsertInstruction(ctx context.Context, satelliteID, groupID int64, name, code string) (int64, error) {
	var id int64
	err := r.db.QueryRowxContext(ctx,
		`INSERT INTO b_instruction (id, satellite_id, ins_group_id, ins_name, ins_code, create_at, update_at)
		 VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
		 ON CONFLICT (satellite_id, ins_group_id, ins_code)
		 DO UPDATE SET ins_name = EXCLUDED.ins_name,
		               update_at = NOW()
		 RETURNING id`,
		snowflake.Next(), satelliteID, groupID, name, code).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// CountInstructionGroupsBySatellite 统计某卫星下指令组数（用于删除时少删多删判定）。
func (r *Repository) CountInstructionGroupsBySatellite(ctx context.Context, satelliteID int64) (int, error) {
	var n int
	err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(1) FROM b_instruction_group WHERE satellite_id = $1`, satelliteID)
	return n, err
}

// CountInstructionsByGroup 统计某指令组下指令数。
func (r *Repository) CountInstructionsByGroup(ctx context.Context, groupID int64) (int, error) {
	var n int
	err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(1) FROM b_instruction WHERE ins_group_id = $1`, groupID)
	return n, err
}

// WithTx 在事务中执行 fn，出错回滚。
func (r *Repository) WithTx(ctx context.Context, fn func(tx *sqlx.Tx) error) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// upsertInstructionGroupTx 事务内指令组 upsert，返回 ID。
func (r *Repository) upsertInstructionGroupTx(ctx context.Context, tx *sqlx.Tx, satelliteID int64, name, code string, source, tags int) (int64, error) {
	var id int64
	err := tx.QueryRowxContext(ctx,
		`INSERT INTO b_instruction_group (id, satellite_id, ins_group_name, ins_group_code, source, tags, create_at, update_at)
		 VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		 ON CONFLICT (satellite_id, ins_group_code)
		 DO UPDATE SET ins_group_name = EXCLUDED.ins_group_name,
		               tags = EXCLUDED.tags,
		               update_at = NOW()
		 RETURNING id`,
		snowflake.Next(), satelliteID, name, code, source, tags).Scan(&id)
	return id, err
}

// upsertInstructionTx 事务内指令 upsert。
func (r *Repository) upsertInstructionTx(ctx context.Context, tx *sqlx.Tx, satelliteID, groupID int64, name, code string) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO b_instruction (id, satellite_id, ins_group_id, ins_name, ins_code, create_at, update_at)
		 VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
		 ON CONFLICT (satellite_id, ins_group_id, ins_code)
		 DO UPDATE SET ins_name = EXCLUDED.ins_name,
		               update_at = NOW()`,
		snowflake.Next(), satelliteID, groupID, name, code)
	return err
}

// =============================================================
// 同步日志
// =============================================================

// CreateSyncLog 创建 running 日志。
// syncType: 0=参数同步，1=指令同步。
func (r *Repository) CreateSyncLog(ctx context.Context, requestID string, syncType int) (int64, error) {
	id := snowflake.Next()
	var rid int64
	var err error
	if requestID == "" {
		err = r.db.QueryRowxContext(ctx,
			`INSERT INTO satellite_sync_logs (id, sync_type, status, start_at, created_at)
			 VALUES ($1, $2, 'running', NOW(), NOW())
			 RETURNING id`, id, syncType).Scan(&rid)
	} else {
		err = r.db.QueryRowxContext(ctx,
			`INSERT INTO satellite_sync_logs (id, request_id, sync_type, status, start_at, created_at)
			 VALUES ($1, $2, $3, 'running', NOW(), NOW())
			 RETURNING id`, id, requestID, syncType).Scan(&rid)
	}
	return rid, err
}

// FinishSyncLog 收尾同步日志。
func (r *Repository) FinishSyncLog(ctx context.Context, id int64, status string, summary []byte, errMsg string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE satellite_sync_logs
		    SET status = $2,
		        result_summary = $3::jsonb,
		        error_message = NULLIF($4, ''),
		        end_at = NOW()
		  WHERE id = $1`, id, status, summary, errMsg)
	return err
}

// UpdateSyncLogStats 累加统计字段（参数同步：遥测包/参数）。
func (r *Repository) UpdateSyncLogStats(ctx context.Context, id int64, totalSat, syncSat, failedSat, totalPkg, syncPkg, failedPkg, totalParam, syncParam, failedParam int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE satellite_sync_logs
		    SET total_satellites = $2,
		        sync_satellites = $3,
		        failed_satellites = $4,
		        total_packages = $5,
		        sync_packages = $6,
		        failed_packages = $7,
		        total_params = $8,
		        sync_params = $9,
		        failed_params = $10
		  WHERE id = $1`,
		id, totalSat, syncSat, failedSat, totalPkg, syncPkg, failedPkg,
		totalParam, syncParam, failedParam)
	return err
}

// UpdateSyncLogStatsInstruction 累加统计字段（指令同步：指令组/指令）。
//
// 为兼容前端历史字段，指令组数据写入 total_packages / sync_packages / failed_packages，
// 指令数据写入 total_params / sync_params / failed_params；前端按 sync_type 切换展示文案。
func (r *Repository) UpdateSyncLogStatsInstruction(ctx context.Context, id int64, totalSat, syncSat, failedSat, totalGroup, syncGroup, failedGroup, totalIns, syncIns, failedIns int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE satellite_sync_logs
		    SET total_satellites = $2,
		        sync_satellites = $3,
		        failed_satellites = $4,
		        total_packages = $5,
		        sync_packages = $6,
		        failed_packages = $7,
		        total_params = $8,
		        sync_params = $9,
		        failed_params = $10
		  WHERE id = $1`,
		id, totalSat, syncSat, failedSat, totalGroup, syncGroup, failedGroup,
		totalIns, syncIns, failedIns)
	return err
}

// SetSyncLogRequestPayload 写入原始请求体（仅前 64KB，避免超大数据塞日志）。
func (r *Repository) SetSyncLogRequestPayload(ctx context.Context, id int64, payload []byte) error {
	const max = 64 * 1024
	if len(payload) > max {
		payload = payload[:max]
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE satellite_sync_logs SET request_payload = $2::jsonb WHERE id = $1`,
		id, string(payload))
	return err
}

// ListSyncLogs 同步日志分页查询。
func (r *Repository) ListSyncLogs(ctx context.Context, q SyncLogListReq) ([]SyncLog, int64, error) {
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
	if q.Status != "" {
		where = append(where, "status = $"+itoa(idx))
		args = append(args, q.Status)
		idx++
	}
	if q.SyncType != nil {
		where = append(where, "sync_type = $"+itoa(idx))
		args = append(args, *q.SyncType)
		idx++
	}
	clause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM satellite_sync_logs WHERE "+clause, args...); err != nil {
		return nil, 0, err
	}

	listSQL := `SELECT id, request_id, sync_type, status, total_satellites, sync_satellites, failed_satellites,
	                   total_packages, sync_packages, failed_packages,
	                   total_params, sync_params, failed_params,
	                   request_payload, result_summary, error_message,
	                   start_at, end_at, created_at
	              FROM satellite_sync_logs WHERE ` + clause + `
	          ORDER BY id DESC
	             LIMIT $` + itoa(idx) + ` OFFSET $` + itoa(idx+1)
	args = append(args, pageSize, offset)

	rows := []SyncLog{}
	if err := r.db.SelectContext(ctx, &rows, listSQL, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// GetSyncLog 获取单条日志。
func (r *Repository) GetSyncLog(ctx context.Context, id int64) (*SyncLog, error) {
	var row SyncLog
	err := r.db.GetContext(ctx, &row,
		`SELECT id, request_id, sync_type, status, total_satellites, sync_satellites, failed_satellites,
		        total_packages, sync_packages, failed_packages,
		        total_params, sync_params, failed_params,
		        request_payload, result_summary, error_message,
		        start_at, end_at, created_at
		   FROM satellite_sync_logs WHERE id = $1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.CodeNotFound, "同步日志不存在")
		}
		return nil, err
	}
	return &row, nil
}

// =============================================================
// 幂等记录
// =============================================================

// GetIdempotency 获取幂等记录。
func (r *Repository) GetIdempotency(ctx context.Context, requestID, apiType string) (*IdempotencyRecord, error) {
	var row IdempotencyRecord
	err := r.db.GetContext(ctx, &row,
		`SELECT request_id, api_type, payload_hash, status, total_count, success_count,
		        failed_count, result_json, create_at, finish_at
		   FROM telemetry_idempotency
		  WHERE request_id = $1 AND api_type = $2`, requestID, apiType)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// CreateIdempotency 创建 processing 幂等记录。
func (r *Repository) CreateIdempotency(ctx context.Context, requestID, apiType, payloadHash string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO telemetry_idempotency (request_id, api_type, payload_hash, status, create_at)
		 VALUES ($1, $2, $3, 'processing', NOW())
		 ON CONFLICT (request_id, api_type) DO NOTHING`,
		requestID, apiType, payloadHash)
	return err
}

// FinishIdempotency 收尾幂等记录。
func (r *Repository) FinishIdempotency(ctx context.Context, requestID, apiType, status string, total, success, failed int, result []byte) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE telemetry_idempotency
		    SET status = $3, total_count = $4, success_count = $5, failed_count = $6,
		        result_json = $7::jsonb, finish_at = NOW()
		  WHERE request_id = $1 AND api_type = $2`,
		requestID, apiType, status, total, success, failed, string(result))
	return err
}

// =============================================================
// 工具
// =============================================================

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(strings.ToLower(msg), "unique")
}

func parseInt64(s string) (int64, error) {
	if s == "" {
		return 0, errors.New("empty")
	}
	n := int64(0)
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch < '0' || ch > '9' {
			return 0, errors.New("invalid")
		}
		n = n*10 + int64(ch-'0')
	}
	return n, nil
}
