// Package judge - repository.go: PG 数据访问。
package judge

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"sat-telemetry-eval/backend/internal/modules/judge/rule"
	"sat-telemetry-eval/backend/internal/platform/snowflake"
)

// Repository 判读中心 PG 仓储。
type Repository struct {
	db *sqlx.DB
}

// NewRepository 构造 Repository。
func NewRepository(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

// =============================================================
// 规则主表
// =============================================================

// CreateRule 插入一条规则（带 DRAFT revision）。
//
// 单事务：先 rule，再 revision、dependency、scope，最后 outbox（RULE_DRAFT_CREATED）。
// 这里不写 outbox（草稿无外部副作用）；发布时才走 outbox。
func (r *Repository) CreateRule(ctx context.Context, def rule.RuleDefinition, artifact *rule.CompileArtifact, createdBy string) (int64, int64, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback() //nolint:errcheck

	ruleID := snowflake.Next()
	revisionID := snowflake.Next()
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO judge_rule
		    (id, tenant_id, rule_code, rule_name, status, priority, missing_data_policy,
		     current_revision_id, satellite_id,
		     created_by, created_at, updated_by, updated_at, row_version)
		VALUES
		    ($1, $2, $3, $4, 'DRAFT', $5, $6, $7, $8, $9, $10, $9, $10, 0)
	`, ruleID, def.TenantID, def.RuleCode, def.RuleName, def.Priority, def.MissingDataPolicy,
		revisionID, def.SatelliteID, createdBy, now)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, 0, fmt.Errorf("ruleCode 已存在: %w", err)
		}
		return 0, 0, err
	}

	exprV, compV, hostV, normV := ruleCompilerVersions()
	if err := insertRevisionTx(ctx, tx, revisionID, ruleID, 1, def, artifact, exprV, compV, hostV, normV, createdBy, "DRAFT", nil, nil); err != nil {
		return 0, 0, err
	}
	if err := replaceDependenciesTx(ctx, tx, revisionID, artifact.Dependency); err != nil {
		return 0, 0, err
	}
	if err := replaceScopesTx(ctx, tx, revisionID, def.TenantID, def.Scope); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return ruleID, revisionID, nil
}

// UpdateRule 覆盖草稿（创建新 revision_no）。
//
// 仅切换 current_revision_id 指向新草稿；旧草稿保留（便于审计）。
// 规则最后的版本状态由本表 status 与所指向 revision 的 status 共同表达。
func (r *Repository) UpdateRule(ctx context.Context, ruleID int64, def rule.RuleDefinition, artifact *rule.CompileArtifact, updatedBy string) (int64, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck

	var cur struct {
		Status     string         `db:"status"`
		CurrentRev sql.NullInt64  `db:"current_revision_id"`
		TenantID   string         `db:"tenant_id"`
		RowVersion int64          `db:"row_version"`
	}
	err = tx.GetContext(ctx, &cur, `
		SELECT status, current_revision_id, tenant_id, row_version
		  FROM judge_rule WHERE id = $1 FOR UPDATE`, ruleID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("rule 不存在")
		}
		return 0, err
	}
	if cur.Status == "DELETED" {
		return 0, fmt.Errorf("规则已删除")
	}

	exprV, compV, hostV, normV := ruleCompilerVersions()
	now := time.Now().UTC()

	// 草稿态：直接复用当前版本（current_revision_id 指向），原地更新其内容，
	// 不额外写入版本记录；规则状态置为 DRAFT。
	if cur.Status == "DRAFT" && cur.CurrentRev.Valid {
		revisionID := cur.CurrentRev.Int64
		if err := updateRevisionInPlaceTx(ctx, tx, revisionID, ruleID, def, artifact, exprV, compV, hostV, normV); err != nil {
			return 0, err
		}
		if err := replaceDependenciesTx(ctx, tx, revisionID, artifact.Dependency); err != nil {
			return 0, err
		}
		if err := replaceScopesTx(ctx, tx, revisionID, def.TenantID, def.Scope); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE judge_rule
			   SET status = 'DRAFT',
			       rule_name = $1, priority = $2, missing_data_policy = $3, satellite_id = $4,
			       updated_by = $5, updated_at = $6, row_version = row_version + 1
			 WHERE id = $7 AND row_version = $8`,
			def.RuleName, def.Priority, def.MissingDataPolicy, def.SatelliteID, updatedBy, now, ruleID, cur.RowVersion); err != nil {
			return 0, err
		}
		if err := tx.Commit(); err != nil {
			return 0, err
		}
		return revisionID, nil
	}

	// 非草稿态（如已发布/已停用）保存为草稿：状态切换 → 写入新版本的草稿记录，
	// current_revision_id 指向新草稿，规则状态置为 DRAFT。
	var maxNo sql.NullInt64
	if err := tx.GetContext(ctx, &maxNo,
		`SELECT MAX(revision_no) FROM judge_rule_revision WHERE rule_id = $1`, ruleID); err != nil {
		return 0, err
	}
	nextNo := 1
	if maxNo.Valid {
		nextNo = int(maxNo.Int64) + 1
	}
	revisionID := snowflake.Next()
	if err := insertRevisionTx(ctx, tx, revisionID, ruleID, nextNo, def, artifact, exprV, compV, hostV, normV, updatedBy, "DRAFT", nil, nil); err != nil {
		return 0, err
	}
	if err := replaceDependenciesTx(ctx, tx, revisionID, artifact.Dependency); err != nil {
		return 0, err
	}
	if err := replaceScopesTx(ctx, tx, revisionID, def.TenantID, def.Scope); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE judge_rule
		   SET status = 'DRAFT',
		       current_revision_id = $1,
		       rule_name = $2, priority = $3, missing_data_policy = $4, satellite_id = $5,
		       updated_by = $6, updated_at = $7, row_version = row_version + 1
		 WHERE id = $8 AND row_version = $9`,
		revisionID, def.RuleName, def.Priority, def.MissingDataPolicy, def.SatelliteID, updatedBy, now, ruleID, cur.RowVersion); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return revisionID, nil
}

// GetRuleByID 按 ID 取规则（含草稿 / 发布指针）。
func (r *Repository) GetRuleByID(ctx context.Context, id int64) (*rule.RuleRecord, error) {
	var rec rule.RuleRecord
	err := r.db.GetContext(ctx, &rec, `
		SELECT j.id, j.tenant_id, j.rule_code, j.rule_name, j.status, j.priority, j.missing_data_policy,
		       j.current_revision_id, j.satellite_id,
		       j.created_by, j.created_at, j.updated_by, j.updated_at, j.row_version,
		       COALESCE(s.satellite_code, '') AS satellite_code
		  FROM judge_rule j
		  LEFT JOIN b_satellite s ON s.id = j.satellite_id
		 WHERE j.id = $1 LIMIT 1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

// GetRuleByCode 按 tenant+code 取规则。
func (r *Repository) GetRuleByCode(ctx context.Context, tenantID, code string) (*rule.RuleRecord, error) {
	var rec rule.RuleRecord
	err := r.db.GetContext(ctx, &rec, `
		SELECT j.id, j.tenant_id, j.rule_code, j.rule_name, j.status, j.priority, j.missing_data_policy,
		       j.current_revision_id, j.satellite_id,
		       j.created_by, j.created_at, j.updated_by, j.updated_at, j.row_version,
		       COALESCE(s.satellite_code, '') AS satellite_code
		  FROM judge_rule j
		  LEFT JOIN b_satellite s ON s.id = j.satellite_id
		 WHERE j.tenant_id = $1 AND j.rule_code = $2 LIMIT 1`,
		tenantID, code)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

// ListRules 列表查询（可选关键字 / 状态 / 参数 code / 卫星 id 过滤）。
func (r *Repository) ListRules(ctx context.Context, q ListRuleReq) ([]rule.RuleRecord, int64, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 100000 {
		pageSize = 20
	}

	// status_filter 派生状态：规则级「已停用(DISABLED)」优先展示；
	// 否则取当前版本（current_revision_id 指向的 judge_rule_revision）状态，
	// 即「最后一个参数规则版本的状态」。
	const statusExpr = "CASE WHEN j.status = 'DISABLED' THEN 'DISABLED' ELSE COALESCE(rv.status, j.status) END"

	where := []string{"j.status <> 'DELETED'"}
	args := []any{}
	idx := 1
	if q.Status != "" {
		where = append(where, fmt.Sprintf("%s = $%d", statusExpr, idx))
		args = append(args, q.Status)
		idx++
	}
	if strings.TrimSpace(q.Keyword) != "" {
		where = append(where, fmt.Sprintf("(j.rule_code ILIKE $%d OR j.rule_name ILIKE $%d)", idx, idx))
		args = append(args, "%"+q.Keyword+"%")
		idx++
	}
	if strings.TrimSpace(q.ParamCode) != "" {
		where = append(where, fmt.Sprintf(
			"EXISTS (SELECT 1 FROM judge_rule_dependency d WHERE d.revision_id = j.current_revision_id AND rv.status = 'PUBLISHED' AND d.parameter_code = $%d)",
			idx))
		args = append(args, q.ParamCode)
		idx++
	}
	if q.SatelliteID != nil {
		where = append(where, fmt.Sprintf("j.satellite_id = $%d", idx))
		args = append(args, *q.SatelliteID)
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM judge_rule j LEFT JOIN judge_rule_revision rv ON rv.id = j.current_revision_id WHERE "+whereSQL, args...); err != nil {
		return nil, 0, err
	}
	args = append(args, pageSize, (page-1)*pageSize)
	// 一次性 LEFT JOIN 当前版本（current_revision_id 指向）：
	//   - status 取最后一个版本的状态（见 statusExpr）；
	//   - readable_expression 取当前版本的可读表达式；
	// 这样前端列表「判读条件」列无需再做 walk-tree。
	sqlText := fmt.Sprintf(`
		SELECT j.id, j.tenant_id, j.rule_code, j.rule_name, %s AS status, j.priority, j.missing_data_policy,
		       j.current_revision_id, j.satellite_id,
		       j.created_by, j.created_at, j.updated_by, j.updated_at, j.row_version,
		       COALESCE(rv.readable_expression, '') AS readable_expression,
		       COALESCE(s.satellite_code, '') AS satellite_code
		  FROM judge_rule j
		  LEFT JOIN judge_rule_revision rv ON rv.id = j.current_revision_id
		  LEFT JOIN b_satellite s ON s.id = j.satellite_id
		 WHERE %s
		 ORDER BY j.priority DESC, j.updated_at DESC
		 LIMIT $%d OFFSET $%d`, statusExpr, whereSQL, idx, idx+1)
	var list []rule.RuleRecord
	if err := r.db.SelectContext(ctx, &list, sqlText, args...); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// Stats 顶部统计。
//
// 状态口径与 ListRules 一致：取最后一个参数规则版本的状态
// （规则级「已停用 DISABLED」优先展示，否则取 current_revision_id 指向 revision 的状态）。
func (r *Repository) Stats(ctx context.Context) (total, published, draft, disabled int, err error) {
	rows, qerr := r.db.QueryxContext(ctx, `
		SELECT CASE WHEN j.status = 'DISABLED' THEN 'DISABLED' ELSE COALESCE(rv.status, j.status) END AS status,
		       COUNT(1)
		  FROM judge_rule j
		  LEFT JOIN judge_rule_revision rv ON rv.id = j.current_revision_id
		 WHERE j.status <> 'DELETED'
		 GROUP BY 1`)
	if qerr != nil {
		return 0, 0, 0, 0, qerr
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			return 0, 0, 0, 0, err
		}
		total += n
		switch s {
		case "PUBLISHED":
			published = n
		case "DRAFT":
			draft = n
		case "DISABLED":
			disabled = n
		}
	}
	return
}

// CountDistinctPublishedParameterCodes 统计所有发布规则涉及的参数编码数。
func (r *Repository) CountDistinctPublishedParameterCodes(ctx context.Context) (int, error) {
	var n int
	err := r.db.GetContext(ctx, &n, `
		SELECT COUNT(DISTINCT d.parameter_code)
		  FROM judge_rule_dependency d
		  JOIN judge_rule_revision r ON r.id = d.revision_id
		  JOIN judge_rule j ON j.id = r.rule_id
		 WHERE j.status = 'PUBLISHED' AND r.status = 'PUBLISHED'`)
	if err != nil {
		return 0, err
	}
	return n, nil
}

// ListPublishedParameterCodes 列出所有发布规则涉及过的 parameter_code（distinct）。
//
// 用于前端「参数编码」筛选下拉。
func (r *Repository) ListPublishedParameterCodes(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryxContext(ctx, `
		SELECT DISTINCT d.parameter_code
		  FROM judge_rule_dependency d
		  JOIN judge_rule_revision r ON r.id = d.revision_id
		  JOIN judge_rule j ON j.id = r.rule_id
		 WHERE j.status = 'PUBLISHED' AND r.status = 'PUBLISHED'
		 ORDER BY d.parameter_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0, 32)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		out = append(out, code)
	}
	return out, nil
}

// SetRuleStatus 修改状态（DRAFT/PUBLISHED/DISABLED/DELETED），原子更新。
func (r *Repository) SetRuleStatus(ctx context.Context, ruleID int64, status, operator string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE judge_rule
		   SET status = $1, updated_by = $2, updated_at = NOW(), row_version = row_version + 1
		 WHERE id = $3 AND status <> 'DELETED'`, status, operator, ruleID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("rule 不存在或已删除")
	}
	return nil
}

// HardDelete 真删除一条规则（级联清空 revision / dependency / scope / outbox）。
//
// 保留 judge_evaluation_result 行（审计需要；如需清空请另起专用清理接口）。
// FK 关系：judge_rule → judge_rule_revision ON DELETE CASCADE（应用层先删 revision,
// 这里也通过硬删 revision 来触发级联清理 dep/scope）。
//
// 返回 rule 的 tenant_id（供调用方在 Outbox 中使用）。
func (r *Repository) HardDelete(ctx context.Context, ruleID int64) (string, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback() //nolint:errcheck

	var tenantID string
	err = tx.GetContext(ctx, &tenantID,
		`SELECT tenant_id FROM judge_rule WHERE id = $1 FOR UPDATE`, ruleID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("rule 不存在")
		}
		return "", err
	}

	// 顺序：outbox → revision(级联 dep/scope) → rule
	// 1) outbox：先删 outbox，event_version 是 UNIQUE(tenant, aggregate, version)，
	//    重复发布会冲突；先删除可避免未来重创建同名 rule 时 event_version 冲突。
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM judge_rule_outbox WHERE aggregate_id = $1`, ruleID); err != nil {
		return "", err
	}
	// 2) revision：CASCADE 自动清掉 judge_rule_dependency / judge_rule_scope
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM judge_rule_revision WHERE rule_id = $1`, ruleID); err != nil {
		return "", err
	}
	// 3) 主表
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM judge_rule WHERE id = $1`, ruleID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return tenantID, nil
}

// Publish 原子发布（状态切换：DRAFT → PUBLISHED）。
//
// 按需求「只有发生规则状态的切换时，才需要写入版本」：发布时基于当前草稿内容
// 新写入一条 PUBLISHED 版本记录（而非就地提升草稿版本）；旧发布版本 → RETIRED；
// current_revision_id 指向新发布的版本，judge_rule.status 置为 PUBLISHED。
//
// artifact 为当前草稿（revisionID 指向）重新编译后的产物。
func (r *Repository) Publish(ctx context.Context, ruleID, revisionID int64, artifact *rule.CompileArtifact, operator string, outbox *OutboxEvent) (int64, *int64, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	var rec struct {
		Status     string        `db:"status"`
		Current    sql.NullInt64 `db:"current_revision_id"`
		TenantID   string        `db:"tenant_id"`
		RowVersion int64         `db:"row_version"`
	}
	err = tx.GetContext(ctx, &rec, `
		SELECT status, current_revision_id, tenant_id, row_version
		  FROM judge_rule WHERE id = $1 FOR UPDATE`, ruleID)
	if err != nil {
		return 0, nil, err
	}
	if rec.Status == "DELETED" {
		return 0, nil, fmt.Errorf("规则已删除")
	}
	if !rec.Current.Valid || rec.Current.Int64 != revisionID {
		return 0, nil, fmt.Errorf("只能发布当前版本")
	}

	// 校验当前草稿 revision 状态
	var revStatus string
	if err := tx.GetContext(ctx, &revStatus,
		`SELECT status FROM judge_rule_revision WHERE id = $1 AND rule_id = $2`,
		revisionID, ruleID); err != nil {
		return 0, nil, err
	}
	if revStatus == "PUBLISHED" {
		return 0, nil, fmt.Errorf("该修订版本已发布")
	}

	// 查找当前已发布的版本（用于 RETIRED 旧版本），避免同一规则存在多个 PUBLISHED 版本
	var oldPublishedID sql.NullInt64
	if err := tx.GetContext(ctx, &oldPublishedID, `
		SELECT id FROM judge_rule_revision
		 WHERE rule_id = $1 AND status = 'PUBLISHED' AND id <> $2 LIMIT 1`,
		ruleID, revisionID); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, nil, err
		}
	}
	var old *int64
	if oldPublishedID.Valid {
		v := oldPublishedID.Int64
		old = &v
		// 旧发布版本 → RETIRED
		if _, err := tx.ExecContext(ctx,
			`UPDATE judge_rule_revision SET status = 'RETIRED' WHERE id = $1`,
			oldPublishedID.Int64); err != nil {
			return 0, nil, err
		}
	}

	// 状态切换 → 新写入一条 PUBLISHED 版本（基于当前草稿内容）
	var maxNo sql.NullInt64
	if err := tx.GetContext(ctx, &maxNo,
		`SELECT MAX(revision_no) FROM judge_rule_revision WHERE rule_id = $1`, ruleID); err != nil {
		return 0, nil, err
	}
	nextNo := 1
	if maxNo.Valid {
		nextNo = int(maxNo.Int64) + 1
	}
	newRevisionID := snowflake.Next()
	exprV, compV, hostV, normV := ruleCompilerVersions()
	// 取草稿内容（missing_data_policy / rule_tree_json）写入 PUBLISHED 版本
	var mdp string
	if err := tx.GetContext(ctx, &mdp,
		`SELECT missing_data_policy FROM judge_rule_revision WHERE id = $1`, revisionID); err != nil {
		return 0, nil, err
	}
	var rawTree []byte
	if err := tx.GetContext(ctx, &rawTree,
		`SELECT rule_tree_json FROM judge_rule_revision WHERE id = $1`, revisionID); err != nil {
		return 0, nil, err
	}
	var tree rule.RuleNode
	if err := json.Unmarshal(rawTree, &tree); err != nil {
		return 0, nil, err
	}
	draftDef := rule.RuleDefinition{
		RuleTree:          &tree,
		MissingDataPolicy: mdp,
	}
	publishedBy := operator
	now := time.Now().UTC()
	if err := insertRevisionTx(ctx, tx, newRevisionID, ruleID, nextNo, draftDef, artifact, exprV, compV, hostV, normV, operator, "PUBLISHED", &publishedBy, &now); err != nil {
		return 0, nil, err
	}
	if err := replaceDependenciesTx(ctx, tx, newRevisionID, artifact.Dependency); err != nil {
		return 0, nil, err
	}
	// 复用草稿版本的作用域写入 PUBLISHED 版本
	scopes, _ := r.ListScopesByRevision(ctx, revisionID)
	if err := replaceScopesTx(ctx, tx, newRevisionID, rec.TenantID, scopeRecordsToItems(scopes)); err != nil {
		return 0, nil, err
	}

	// rule 状态切换：current_revision_id 指向新发布的版本
	if _, err := tx.ExecContext(ctx, `
		UPDATE judge_rule
		   SET status = 'PUBLISHED',
		       current_revision_id = $1,
		       updated_by = $2, updated_at = NOW(), row_version = row_version + 1
		 WHERE id = $3`, newRevisionID, operator, ruleID); err != nil {
		return 0, nil, err
	}
	// Outbox
	if outbox != nil {
		if err := insertOutboxTx(ctx, tx, outbox); err != nil {
			return 0, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return newRevisionID, old, nil
}

// GetRevisionByID 取一个修订版本。
func (r *Repository) GetRevisionByID(ctx context.Context, id int64) (*rule.RevisionRecord, error) {
	var rec rule.RevisionRecord
	err := r.db.GetContext(ctx, &rec, `
		SELECT id, rule_id, revision_no, status, engine_type, expr_version, compiler_version,
		       host_registry_version, normalization_policy_version, missing_data_policy,
		       rule_tree_json, normalized_rule_tree_json, readable_expression, slot_expression,
		       dependency_json, slot_mapping_json, expression_checksum, validation_result_json,
		       created_by, created_at, published_by, published_at
		  FROM judge_rule_revision WHERE id = $1 LIMIT 1`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

// ListRevisions 修订版本历史。
func (r *Repository) ListRevisions(ctx context.Context, ruleID int64) ([]rule.RevisionRecord, error) {
	var list []rule.RevisionRecord
	err := r.db.SelectContext(ctx, &list, `
		SELECT id, rule_id, revision_no, status, engine_type, expr_version, compiler_version,
		       host_registry_version, normalization_policy_version, missing_data_policy,
		       rule_tree_json, normalized_rule_tree_json, readable_expression, slot_expression,
		       dependency_json, slot_mapping_json, expression_checksum, validation_result_json,
		       created_by, created_at, published_by, published_at
		  FROM judge_rule_revision WHERE rule_id = $1 ORDER BY revision_no DESC`, ruleID)
	if err != nil {
		return nil, err
	}
	return list, nil
}

// ListDependenciesByRevision 取修订版本的所有依赖。
func (r *Repository) ListDependenciesByRevision(ctx context.Context, revisionID int64) ([]rule.DependencyRecord, error) {
	var list []rule.DependencyRecord
	err := r.db.SelectContext(ctx, &list, `
		SELECT revision_id, access_type, parameter_code, slot_index
		  FROM judge_rule_dependency WHERE revision_id = $1
		 ORDER BY access_type, slot_index`, revisionID)
	return list, err
}

// ListScopesByRevision 取修订版本的作用域。
func (r *Repository) ListScopesByRevision(ctx context.Context, revisionID int64) ([]rule.ScopeRecord, error) {
	var list []rule.ScopeRecord
	err := r.db.SelectContext(ctx, &list, `
		SELECT id, revision_id, tenant_id, scope_type, scope_value, created_at
		  FROM judge_rule_scope WHERE revision_id = $1`, revisionID)
	return list, err
}

// GetPublishedRevisionID 返回规则当前处于 PUBLISHED 状态的修订版本 id（若有）。
// 移除 published_revision_id 列后，规则的「最后发布版本」改由 current_revision_id
// 指向的 revision 状态（PUBLISHED）来表达。
func (r *Repository) GetPublishedRevisionID(ctx context.Context, ruleID int64) (*int64, error) {
	var id sql.NullInt64
	err := r.db.GetContext(ctx, &id, `
		SELECT id FROM judge_rule_revision
		 WHERE rule_id = $1 AND status = 'PUBLISHED' ORDER BY revision_no DESC LIMIT 1`, ruleID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if !id.Valid {
		return nil, nil
	}
	v := id.Int64
	return &v, nil
}

// =============================================================
// 判读结果
// =============================================================

// InsertEvaluationResult 写判读结果。
func (r *Repository) InsertEvaluationResult(ctx context.Context, rec rule.EvaluationResultRecord) (int64, error) {
	id := snowflake.Next()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO judge_evaluation_result
		    (id, tenant_id, device_id, rule_id, revision_id, rule_code, expression_checksum,
		     trigger_event_id, trigger_parameter_code, trigger_sample_time,
		     evaluation_status, matched, reason_code, message, snapshot_json,
		     duration_microseconds, engine_type, expr_version, host_registry_version, trace_id, created_at)
		VALUES
		    ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, 'EXPR', $17, $18, $19, NOW())
	`,
		id, rec.TenantID, rec.DeviceID, rec.RuleID, rec.RevisionID, rec.RuleCode, rec.ExpressionChecksum,
		rec.TriggerEventID, rec.TriggerParameterCode, rec.TriggerSampleTime,
		rec.EvaluationStatus, rec.Matched, rec.ReasonCode, rec.Message, rec.SnapshotJSON,
		rec.DurationMicroseconds, rec.ExprVersion, rec.HostRegistryVersion, rec.TraceID,
	)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// ListEvaluationResults 判读结果列表查询（带分页）。
func (r *Repository) ListEvaluationResults(ctx context.Context, q EvaluationListReq) ([]rule.EvaluationResultRecord, int64, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 20
	}
	where := []string{"1=1"}
	args := []any{}
	idx := 1
	if q.RuleID != "" {
		where = append(where, fmt.Sprintf("rule_id = $%d", idx))
		args = append(args, q.RuleID)
		idx++
	}
	if q.DeviceID != "" {
		where = append(where, fmt.Sprintf("device_id = $%d", idx))
		args = append(args, q.DeviceID)
		idx++
	}
	if q.Status != "" {
		where = append(where, fmt.Sprintf("evaluation_status = $%d", idx))
		args = append(args, q.Status)
		idx++
	}
	if q.StartTime != "" {
		where = append(where, fmt.Sprintf("created_at >= $%d", idx))
		args = append(args, q.StartTime)
		idx++
	}
	if q.EndTime != "" {
		where = append(where, fmt.Sprintf("created_at <= $%d", idx))
		args = append(args, q.EndTime)
		idx++
	}
	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(1) FROM judge_evaluation_result WHERE "+whereSQL, args...); err != nil {
		return nil, 0, err
	}
	args = append(args, pageSize, (page-1)*pageSize)
	sqlText := fmt.Sprintf(`
		SELECT id, tenant_id, device_id, rule_id, revision_id, rule_code, expression_checksum,
		       trigger_event_id, trigger_parameter_code, trigger_sample_time,
		       evaluation_status, matched, reason_code, message, snapshot_json,
		       duration_microseconds, engine_type, expr_version, host_registry_version, trace_id, created_at
		  FROM judge_evaluation_result
		 WHERE %s
		 ORDER BY created_at DESC
		 LIMIT $%d OFFSET $%d`, whereSQL, idx, idx+1)
	var list []rule.EvaluationResultRecord
	if err := r.db.SelectContext(ctx, &list, sqlText, args...); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// =============================================================
// Outbox
// =============================================================

// OutboxEvent 构造 Outbox 行所需。
type OutboxEvent struct {
	TenantID     string
	AggregateID  int64
	EventType    string
	EventVersion int64
	Payload      any
}

// AppendOutbox 业务级事件写入（与 publish 中的事务 outbox 不同；用于 enable/disable/delete）。
func (r *Repository) AppendOutbox(ctx context.Context, e *OutboxEvent) error {
	payload, err := json.Marshal(e.Payload)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO judge_rule_outbox
		    (id, tenant_id, aggregate_id, event_type, event_version, payload_json, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'PENDING')`,
		snowflake.Next(), e.TenantID, e.AggregateID, e.EventType, e.EventVersion, payload)
	return err
}

// GetNextOutboxVersion 查当前 rule 的最大 event_version + 1。
func (r *Repository) GetNextOutboxVersion(ctx context.Context, aggregateID int64) (int64, error) {
	var v sql.NullInt64
	err := r.db.GetContext(ctx, &v, `
		SELECT MAX(event_version) FROM judge_rule_outbox
		 WHERE aggregate_id = $1`, aggregateID)
	if err != nil {
		return 1, err
	}
	if !v.Valid {
		return 1, nil
	}
	return v.Int64 + 1, nil
}

// FetchPendingOutbox 拉取待派发的 Outbox 事件，FOR UPDATE SKIP LOCKED。
func (r *Repository) FetchPendingOutbox(ctx context.Context, limit int) ([]OutboxRow, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.db.QueryxContext(ctx, `
		SELECT id, tenant_id, aggregate_id, event_type, event_version, payload_json, retry_count
		  FROM judge_rule_outbox
		 WHERE status IN ('PENDING','FAILED')
		   AND (next_retry_at IS NULL OR next_retry_at <= NOW())
		 ORDER BY created_at
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OutboxRow
	for rows.Next() {
		var o OutboxRow
		var payload []byte
		if err := rows.Scan(&o.ID, &o.TenantID, &o.AggregateID, &o.EventType, &o.EventVersion, &payload, &o.RetryCount); err != nil {
			return nil, err
		}
		o.PayloadJSON = payload
		out = append(out, o)
	}
	return out, nil
}

// OutboxRow 单条 Outbox。
type OutboxRow struct {
	ID           int64
	TenantID     string
	AggregateID  int64
	EventType    string
	EventVersion int64
	PayloadJSON  []byte
	RetryCount   int
}

// MarkOutboxPublished 标记已成功派发。
func (r *Repository) MarkOutboxPublished(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE judge_rule_outbox SET status = 'PUBLISHED', published_at = NOW() WHERE id = $1`, id)
	return err
}

// MarkOutboxFailed 增加重试计数与 next_retry_at。
func (r *Repository) MarkOutboxFailed(ctx context.Context, id int64, nextRetry time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE judge_rule_outbox
		   SET status = 'FAILED', retry_count = retry_count + 1, next_retry_at = $1
		 WHERE id = $2`, nextRetry, id)
	return err
}

// =============================================================
// helpers
// =============================================================

func insertRevisionTx(ctx context.Context, tx *sqlx.Tx, revisionID, ruleID int64, revNo int, def rule.RuleDefinition, artifact *rule.CompileArtifact, exprV, compV, hostV, normV, createdBy, status string, publishedBy *string, publishedAt *time.Time) error {
	rawTree, _ := json.Marshal(def.RuleTree)
	normTree, _ := json.Marshal(artifact.NormalizedTree)
	depJSON, _ := json.Marshal(artifact.Dependency)
	slotJSON, _ := json.Marshal(artifact.SlotMapping)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO judge_rule_revision
		    (id, rule_id, revision_no, status, engine_type,
		     expr_version, compiler_version, host_registry_version, normalization_policy_version,
		     missing_data_policy,
		     rule_tree_json, normalized_rule_tree_json, readable_expression, slot_expression,
		     dependency_json, slot_mapping_json, expression_checksum, validation_result_json,
		     created_by, created_at, published_by, published_at)
		VALUES
		    ($1, $2, $3, $4, 'EXPR',
		     $5, $6, $7, $8,
		     $9,
		     $10, $11, $12, $13,
		     $14, $15, $16, NULL,
		     $17, NOW(), $18, $19)
	`,
		revisionID, ruleID, revNo, status,
		exprV, compV, hostV, normV,
		def.MissingDataPolicy,
		rawTree, normTree, artifact.ReadableExpression, artifact.SlotExpression,
		depJSON, slotJSON, artifact.Checksum,
		createdBy, publishedBy, publishedAt,
	)
	return err
}

// updateRevisionInPlaceTx 原地更新已有修订版本的内容（草稿态复用当前版本，不再新增版本记录）。
// 仅更新条件树与编译产物；revision_no / created_by / created_at 保持不变，体现「同一版本多次编辑」。
func updateRevisionInPlaceTx(ctx context.Context, tx *sqlx.Tx, revisionID, ruleID int64, def rule.RuleDefinition, artifact *rule.CompileArtifact, exprV, compV, hostV, normV string) error {
	rawTree, _ := json.Marshal(def.RuleTree)
	normTree, _ := json.Marshal(artifact.NormalizedTree)
	depJSON, _ := json.Marshal(artifact.Dependency)
	slotJSON, _ := json.Marshal(artifact.SlotMapping)
	_, err := tx.ExecContext(ctx, `
		UPDATE judge_rule_revision
		   SET engine_type = 'EXPR',
		       expr_version = $1, compiler_version = $2, host_registry_version = $3,
		       normalization_policy_version = $4,
		       missing_data_policy = $5,
		       rule_tree_json = $6, normalized_rule_tree_json = $7,
		       readable_expression = $8, slot_expression = $9,
		       dependency_json = $10, slot_mapping_json = $11, expression_checksum = $12,
		       validation_result_json = NULL
		 WHERE id = $13 AND rule_id = $14`,
		exprV, compV, hostV, normV,
		def.MissingDataPolicy,
		rawTree, normTree, artifact.ReadableExpression, artifact.SlotExpression,
		depJSON, slotJSON, artifact.Checksum,
		revisionID, ruleID,
	)
	return err
}

// scopeRecordsToItems ScopeRecord 列表转 ScopeItem 列表（发布新版本时复用草稿作用域）。
func scopeRecordsToItems(scopes []rule.ScopeRecord) []rule.ScopeItem {
	items := make([]rule.ScopeItem, 0, len(scopes))
	for _, s := range scopes {
		items = append(items, rule.ScopeItem{ScopeType: s.ScopeType, ScopeValue: s.ScopeValue})
	}
	return items
}

func replaceDependenciesTx(ctx context.Context, tx *sqlx.Tx, revisionID int64, dep rule.Dependency) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM judge_rule_dependency WHERE revision_id = $1`, revisionID); err != nil {
		return err
	}
	for i, code := range dep.CurrentCodes {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO judge_rule_dependency (revision_id, access_type, parameter_code, slot_index) VALUES ($1, 'CURRENT', $2, $3)`,
			revisionID, code, i); err != nil {
			return err
		}
	}
	// 2026-08 重构：UI 固定当前值，不再写入 PREVIOUS 槽位（CompatibilityNote）：
	// 历史已发布规则可能存在 PREVIOUS 记录，但本版本编译器不再引用，保留不影响判读。
	return nil
}

func replaceScopesTx(ctx context.Context, tx *sqlx.Tx, revisionID int64, tenantID string, scopes []rule.ScopeItem) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM judge_rule_scope WHERE revision_id = $1`, revisionID); err != nil {
		return err
	}
	for _, s := range scopes {
		if s.ScopeType == "" || s.ScopeValue == "" {
			continue
		}
		if s.ScopeType == "ALL_DEVICES" {
			s.ScopeValue = "*"
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO judge_rule_scope (id, revision_id, tenant_id, scope_type, scope_value)
			VALUES ($1, $2, $3, $4, $5)`,
			snowflake.Next(), revisionID, tenantID, s.ScopeType, s.ScopeValue); err != nil {
			return err
		}
	}
	return nil
}

func insertOutboxTx(ctx context.Context, tx *sqlx.Tx, e *OutboxEvent) error {
	payload, err := json.Marshal(e.Payload)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO judge_rule_outbox
		    (id, tenant_id, aggregate_id, event_type, event_version, payload_json, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'PENDING')`,
		snowflake.Next(), e.TenantID, e.AggregateID, e.EventType, e.EventVersion, payload)
	return err
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate")
}

// tool 注释（避免导入未使用）。
var _ = sql.NullInt64{} // already used in Publish
