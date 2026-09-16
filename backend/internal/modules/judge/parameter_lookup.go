// Package judge - parameter_lookup.go: 从 interpretation.B_param 拉启用参数白名单。
//
// 通过 b_param 列出 (source, para_code) 全部 enabled（para_type != 11 无用类）。
//
// 这里只暴露 ListEnabledCodes 满足 rule.Validator，避免判读中心直接依赖
// interpretation 模块（规则 11 禁止跨模块访问 repository）。
package judge

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

// ParamRepository 抽象（其它模块适配此接口）。
type ParamRepository interface {
	ListEnabledCodes(ctx context.Context) (map[string]struct{}, error)
}

// ParamRepoPG 默认 PG 实现。
type ParamRepoPG struct {
	db *sqlx.DB
}

// NewParamRepoPG 构造。
func NewParamRepoPG(db *sqlx.DB) *ParamRepoPG { return &ParamRepoPG{db: db} }

// ListEnabledCodes 列出 b_param 中 para_type != 11 的全部 (source, para_code) 编码集合。
func (p *ParamRepoPG) ListEnabledCodes(ctx context.Context) (map[string]struct{}, error) {
	if p.db == nil {
		return map[string]struct{}{}, nil
	}
	rows, err := p.db.QueryxContext(ctx, `
		SELECT para_code FROM b_param WHERE para_type <> 11 GROUP BY para_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]struct{})
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out[c] = struct{}{}
	}
	return out, nil
}

// =============================================================
// 卫星：把 satellite_code 反查为 id（写入 judge_rule.satellite_id）
// =============================================================

// SatelliteRepo 抽象（其它模块适配此接口）。
type SatelliteRepo interface {
	ResolveID(ctx context.Context, code string) (int64, bool, error)
}

// SatelliteRepoPG 默认 PG 实现（直接查 b_satellite.satellite_code）。
//
// 不引入 interpretation 模块以保持模块边界（规则 11：禁止跨模块访问 repository）；
// 实际查询是同一张 b_satellite 表，PG 读路径不感知模块归属。
type SatelliteRepoPG struct {
	db *sqlx.DB
}

// NewSatelliteRepoPG 构造。
func NewSatelliteRepoPG(db *sqlx.DB) *SatelliteRepoPG { return &SatelliteRepoPG{db: db} }

// ResolveID 按 satellite_code 查 b_satellite.id。
//
//   - 找到：返回 (id, true, nil)
//   - 未找到：返回 (0, false, nil)
//   - 真正的错误：返回 (0, false, err)
func (s *SatelliteRepoPG) ResolveID(ctx context.Context, code string) (int64, bool, error) {
	if s.db == nil {
		return 0, false, nil
	}
	var id int64
	err := s.db.GetContext(ctx, &id,
		`SELECT id FROM b_satellite WHERE satellite_code = $1 LIMIT 1`, code)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return id, true, nil
}
