// Package fault_disposal - repository.go: PostgreSQL 数据访问层。
//
// 事务边界在本层：CreateFlow / SaveDraft / PublishFlow 各自内部完成
// 「身份表 + 修订版本 + 参数引用」的多表写入，Service 不感知事务。
package fault_disposal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"sat-telemetry-eval/backend/internal/platform/snowflake"
)

// Repository PG 数据访问。
type Repository struct {
	db *sqlx.DB
}

// NewRepository 构造 Repository。
func NewRepository(db *sqlx.DB) *Repository { return &Repository{db: db} }

// txLike 抽象 *sqlx.DB / *sqlx.Tx 的公共方法，让事务 helper 可复用。
type txLike interface {
	GetContext(ctx context.Context, dest interface{}, query string, args ...interface{}) error
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
}

// disposalSelectColumns 流程主查询列（列表与详情共用）。
//
// fault_level / sub_system / satellite_code 在库中可空，统一 COALESCE 成空串，
// 避免 Go 侧到处用 sql.NullString。
const disposalSelectColumns = `
	SELECT d.id, d.tenant_id, d.fault_no, d.fault_type, d.fault_name,
	       COALESCE(d.fault_level, '')    AS fault_level,
	       COALESCE(d.sub_system, '')     AS sub_system,
	       COALESCE(d.satellite_code, '') AS satellite_code,
	       d.satellite_id, d.status, d.current_revision_id,
	       d.judge_count, d.command_count,
	       d.created_by, d.created_at, d.updated_by, d.updated_at, d.row_version,
	       COALESCE(rv.revision_no, 0)    AS revision_no
	  FROM fault_disposal d
	  LEFT JOIN fault_disposal_revision rv ON rv.id = d.current_revision_id`

// revisionSelectColumns 修订版本查询列。
const revisionSelectColumns = `
	SELECT id, disposal_id, revision_no, status, schema_version, config_type, renderer_version,
	       fault_info_json, flow_tree_json, flow_checksum,
	       yaml_text, yaml_checksum, markdown_text,
	       created_by, created_at, published_by, published_at
	  FROM fault_disposal_revision`

// =============================================================
// 读取
// =============================================================

// ListFlows 分页查询流程列表 + 全量统计。
//
// 统计口径与 judge 的列表一致：stats 为**全量**（不受筛选条件影响），
// 便于前端顶部统计卡展示总体分布。
func (r *Repository) ListFlows(ctx context.Context, f ListFilter) ([]DisposalRecord, int64, Stats, error) {
	conds := []string{"d.tenant_id = $1", "d.status <> 'DELETED'"}
	args := []interface{}{f.TenantID}
	nextIdx := func() int { return len(args) + 1 }

	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		idx := nextIdx()
		conds = append(conds, fmt.Sprintf(
			"(d.fault_no ILIKE $%d OR d.fault_name ILIKE $%d OR d.sub_system ILIKE $%d)",
			idx, idx, idx))
		args = append(args, "%"+kw+"%")
	}
	if s := strings.TrimSpace(f.Status); s != "" {
		conds = append(conds, fmt.Sprintf("d.status = $%d", nextIdx()))
		args = append(args, s)
	}
	if t := strings.TrimSpace(f.FaultType); t != "" {
		conds = append(conds, fmt.Sprintf("d.fault_type = $%d", nextIdx()))
		args = append(args, t)
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(*) FROM fault_disposal d WHERE "+where, args...); err != nil {
		return nil, 0, Stats{}, err
	}

	limitIdx := nextIdx()
	offsetIdx := limitIdx + 1
	listSQL := fmt.Sprintf("%s WHERE %s ORDER BY d.updated_at DESC LIMIT $%d OFFSET $%d",
		disposalSelectColumns, where, limitIdx, offsetIdx)
	listArgs := append(append([]interface{}{}, args...), f.PageSize, (f.Page-1)*f.PageSize)

	var list []DisposalRecord
	if err := r.db.SelectContext(ctx, &list, listSQL, listArgs...); err != nil {
		return nil, 0, Stats{}, err
	}

	var stats Stats
	if err := r.db.GetContext(ctx, &stats, `
		SELECT COUNT(*)                                    AS total,
		       COUNT(*) FILTER (WHERE status = 'PUBLISHED') AS published,
		       COUNT(*) FILTER (WHERE status = 'DRAFT')     AS draft
		  FROM fault_disposal
		 WHERE tenant_id = $1 AND status <> 'DELETED'`, f.TenantID); err != nil {
		return nil, 0, Stats{}, err
	}

	return list, total, stats, nil
}

// GetFlowByID 按主键取流程；不存在返回 (nil, nil)。
func (r *Repository) GetFlowByID(ctx context.Context, id int64) (*DisposalRecord, error) {
	var rec DisposalRecord
	err := r.db.GetContext(ctx, &rec, disposalSelectColumns+" WHERE d.id = $1", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// GetRevisionByID 按主键取修订版本；不存在返回 (nil, nil)。
func (r *Repository) GetRevisionByID(ctx context.Context, id int64) (*RevisionRecord, error) {
	var rec RevisionRecord
	err := r.db.GetContext(ctx, &rec, revisionSelectColumns+" WHERE id = $1", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// FindFlowByFaultNo 按故障编号查已存在的流程 id（冲突检测用）；
// excludeID 用于更新场景排除自身，无匹配时返回 0。
func (r *Repository) FindFlowByFaultNo(
	ctx context.Context, tenantID, faultNo string, excludeID int64,
) (int64, error) {
	var id int64
	err := r.db.GetContext(ctx, &id, `
		SELECT id FROM fault_disposal
		 WHERE tenant_id = $1 AND fault_no = $2 AND id <> $3 AND status <> 'DELETED'
		 LIMIT 1`, tenantID, faultNo, excludeID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

// ListFaultNos 列出某故障类型下已使用的编号（复制流程时分配新编号用）。
func (r *Repository) ListFaultNos(
	ctx context.Context, tenantID, faultType string,
) ([]string, error) {
	var nos []string
	if err := r.db.SelectContext(ctx, &nos, `
		SELECT fault_no FROM fault_disposal
		 WHERE tenant_id = $1 AND fault_type = $2 AND status <> 'DELETED'`,
		tenantID, faultType); err != nil {
		return nil, err
	}
	return nos, nil
}

// =============================================================
// 写入（每个方法自成一个事务）
// =============================================================

// CreateFlow 新建流程：fault_disposal + 首个修订版本 + 参数引用。
//
// current_revision_id 在 INSERT 时直接写入新版本 id —— 该外键是
// DEFERRABLE INITIALLY DEFERRED，约束在 COMMIT 时校验，同事务内先引用后插入合法。
func (r *Repository) CreateFlow(ctx context.Context, in SaveInput) (int64, int64, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback() //nolint:errcheck

	disposalID := snowflake.Next()
	revisionID := snowflake.Next()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO fault_disposal
		    (id, tenant_id, fault_no, fault_type, fault_name, fault_level, sub_system,
		     satellite_code, satellite_id, status, current_revision_id,
		     judge_count, command_count, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14)`,
		disposalID, in.TenantID, in.FaultNo, in.FaultType, in.FaultName, in.FaultLevel,
		in.SubSystem, in.SatelliteCode, in.SatelliteID, in.TargetStatus, revisionID,
		in.JudgeCount, in.CommandCount, in.Operator,
	); err != nil {
		if isUniqueViolation(err) {
			return 0, 0, fmt.Errorf("%w: 故障编号 %s 已存在", ErrFaultNoConflict, in.FaultNo)
		}
		return 0, 0, err
	}

	if err := insertRevisionTx(ctx, tx, revisionID, disposalID, 1, in); err != nil {
		return 0, 0, err
	}
	if err := replaceParamRefsTx(ctx, tx, revisionID, in.ParamRefs); err != nil {
		return 0, 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return disposalID, revisionID, nil
}

// SaveDraft 保存草稿。
//
//   - 已存在草稿版本 → 原地更新（同版本多次编辑不新增 revision_no）；
//   - 无草稿版本 → 新建 revision_no = max + 1。
func (r *Repository) SaveDraft(ctx context.Context, disposalID int64, in SaveInput) (int64, int, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback() //nolint:errcheck

	draftID, draftNo, err := findDraftTx(ctx, tx, disposalID)
	if err != nil {
		return 0, 0, err
	}

	if draftID > 0 {
		if err := updateRevisionTx(ctx, tx, draftID, RevisionDraft, in); err != nil {
			return 0, 0, err
		}
	} else {
		draftNo, err = nextRevisionNoTx(ctx, tx, disposalID)
		if err != nil {
			return 0, 0, err
		}
		draftID = snowflake.Next()
		if err := insertRevisionTx(ctx, tx, draftID, disposalID, draftNo, in); err != nil {
			return 0, 0, err
		}
	}

	if err := replaceParamRefsTx(ctx, tx, draftID, in.ParamRefs); err != nil {
		return 0, 0, err
	}
	if err := updateDisposalTx(ctx, tx, disposalID, draftID, in); err != nil {
		return 0, 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return draftID, draftNo, nil
}

// PublishFlow 发布。
//
//   - 已有草稿版本 → 提升为 PUBLISHED（stamp published_at / yaml）；
//   - 无草稿版本 → 新建 revision_no = max + 1 的 PUBLISHED 版本；
//   - 其它 PUBLISHED 版本置 RETIRED（保留历史，供回溯）。
func (r *Repository) PublishFlow(ctx context.Context, disposalID int64, in SaveInput) (int64, int, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback() //nolint:errcheck

	draftID, draftNo, err := findDraftTx(ctx, tx, disposalID)
	if err != nil {
		return 0, 0, err
	}

	targetID := draftID
	if targetID > 0 {
		if err := updateRevisionTx(ctx, tx, targetID, RevisionPublished, in); err != nil {
			return 0, 0, err
		}
	} else {
		draftNo, err = nextRevisionNoTx(ctx, tx, disposalID)
		if err != nil {
			return 0, 0, err
		}
		targetID = snowflake.Next()
		if err := insertRevisionTx(ctx, tx, targetID, disposalID, draftNo, in); err != nil {
			return 0, 0, err
		}
	}

	// 旧发布版本退役（排除本次发布的版本）。
	if _, err := tx.ExecContext(ctx, `
		UPDATE fault_disposal_revision
		   SET status = $3
		 WHERE disposal_id = $1 AND status = $2 AND id <> $4`,
		disposalID, RevisionPublished, RevisionRetired, targetID,
	); err != nil {
		return 0, 0, err
	}

	if err := replaceParamRefsTx(ctx, tx, targetID, in.ParamRefs); err != nil {
		return 0, 0, err
	}
	if err := updateDisposalTx(ctx, tx, disposalID, targetID, in); err != nil {
		return 0, 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return targetID, draftNo, nil
}

// SoftDeleteFlow 软删除（status = DELETED）；返回是否命中了记录。
func (r *Repository) SoftDeleteFlow(ctx context.Context, disposalID int64, operator string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE fault_disposal
		   SET status = $3, updated_by = $2, updated_at = CURRENT_TIMESTAMP,
		       row_version = row_version + 1
		 WHERE id = $1 AND status <> $3`, disposalID, operator, StatusDeleted)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// =============================================================
// 事务 helper
// =============================================================

// insertRevisionTx 插入修订版本。
func insertRevisionTx(
	ctx context.Context, tx txLike, revisionID, disposalID int64, revisionNo int, in SaveInput,
) error {
	var yamlText, yamlChecksum *string
	publishedAt := sql.NullTime{}
	publishedBy := sql.NullString{}
	if in.TargetStatus == StatusPublished {
		text := in.YAMLText
		sum := in.YAMLChecksum
		yamlText, yamlChecksum = &text, &sum
		publishedAt = sql.NullTime{Time: currentTimestamp(), Valid: true}
		publishedBy = sql.NullString{String: in.Operator, Valid: true}
	}

	_, err := tx.ExecContext(ctx, `
		INSERT INTO fault_disposal_revision
		    (id, disposal_id, revision_no, status, schema_version, config_type, renderer_version,
		     fault_info_json, flow_tree_json, flow_checksum,
		     yaml_text, yaml_checksum, markdown_text,
		     created_by, published_by, published_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		revisionID, disposalID, revisionNo, in.TargetStatus, SchemaVersion, ConfigType,
		orDefault(in.RendererVersion, RendererVersion),
		in.FaultInfoJSON, in.FlowTreeJSON, in.FlowChecksum,
		yamlText, yamlChecksum, nullableText(in.MarkdownText),
		in.Operator, publishedBy, publishedAt,
	)
	return err
}

// updateRevisionTx 原地更新修订版本（草稿覆盖 / 草稿提升为发布）。
func updateRevisionTx(
	ctx context.Context, tx txLike, revisionID int64, status string, in SaveInput,
) error {
	var yamlText, yamlChecksum *string
	publishedAt := sql.NullTime{}
	publishedBy := sql.NullString{}
	if status == RevisionPublished {
		text := in.YAMLText
		sum := in.YAMLChecksum
		yamlText, yamlChecksum = &text, &sum
		publishedAt = sql.NullTime{Time: currentTimestamp(), Valid: true}
		publishedBy = sql.NullString{String: in.Operator, Valid: true}
	}

	_, err := tx.ExecContext(ctx, `
		UPDATE fault_disposal_revision
		   SET status = $2,
		       renderer_version = $3,
		       fault_info_json = $4, flow_tree_json = $5, flow_checksum = $6,
		       yaml_text = $7, yaml_checksum = $8, markdown_text = $9,
		       published_by = $10, published_at = $11
		 WHERE id = $1`,
		revisionID, status,
		orDefault(in.RendererVersion, RendererVersion),
		in.FaultInfoJSON, in.FlowTreeJSON, in.FlowChecksum,
		yamlText, yamlChecksum, nullableText(in.MarkdownText),
		publishedBy, publishedAt,
	)
	return err
}

// replaceParamRefsTx 重建修订版本的参数引用（先删后插，保证与流程树一致）。
func replaceParamRefsTx(
	ctx context.Context, tx txLike, revisionID int64, refs []ParamRefRecord,
) error {
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM fault_disposal_param_ref WHERE revision_id = $1`, revisionID); err != nil {
		return err
	}
	if len(refs) == 0 {
		return nil
	}
	for _, ref := range refs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO fault_disposal_param_ref
			    (revision_id, usage_type, node_key, parameter_code, signal_path, operator)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT DO NOTHING`,
			revisionID, ref.UsageType, ref.NodeKey, ref.ParameterCode, ref.SignalPath, ref.Operator,
		); err != nil {
			return err
		}
	}
	return nil
}

// updateDisposalTx 同步流程身份表（基本信息 + 当前版本指针 + 规模计数 + 乐观锁）。
func updateDisposalTx(
	ctx context.Context, tx txLike, disposalID, revisionID int64, in SaveInput,
) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE fault_disposal
		   SET fault_no = $2, fault_type = $3, fault_name = $4, fault_level = $5,
		       sub_system = $6, satellite_code = $7, satellite_id = $8,
		       status = $9, current_revision_id = $10,
		       judge_count = $11, command_count = $12,
		       updated_by = $13, updated_at = CURRENT_TIMESTAMP,
		       row_version = row_version + 1
		 WHERE id = $1`,
		disposalID, in.FaultNo, in.FaultType, in.FaultName, in.FaultLevel,
		in.SubSystem, in.SatelliteCode, in.SatelliteID,
		in.TargetStatus, revisionID,
		in.JudgeCount, in.CommandCount,
		in.Operator,
	)
	if err != nil && isUniqueViolation(err) {
		return fmt.Errorf("%w: 故障编号 %s 已存在", ErrFaultNoConflict, in.FaultNo)
	}
	return err
}

// findDraftTx 查当前草稿版本；无草稿时返回 (0, 0, nil)。
func findDraftTx(ctx context.Context, tx txLike, disposalID int64) (int64, int, error) {
	var row struct {
		ID         int64 `db:"id"`
		RevisionNo int   `db:"revision_no"`
	}
	err := tx.GetContext(ctx, &row, `
		SELECT id, revision_no FROM fault_disposal_revision
		 WHERE disposal_id = $1 AND status = $2
		 ORDER BY revision_no DESC LIMIT 1`, disposalID, RevisionDraft)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	return row.ID, row.RevisionNo, nil
}

// nextRevisionNoTx 取下一个版本号（当前最大 + 1）。
func nextRevisionNoTx(ctx context.Context, tx txLike, disposalID int64) (int, error) {
	var maxNo int
	if err := tx.GetContext(ctx, &maxNo, `
		SELECT COALESCE(MAX(revision_no), 0) FROM fault_disposal_revision
		 WHERE disposal_id = $1`, disposalID); err != nil {
		return 0, err
	}
	return maxNo + 1, nil
}

// =============================================================
// 工具
// =============================================================

// isUniqueViolation 唯一约束冲突检测。
//
// 优先用 SQLSTATE 23505 判断，而不是匹配错误文本：错误文本受数据库
// lc_messages 影响 —— 在中文 locale 下 PG 返回「重复键违反唯一约束」，
// unique / duplicate 这类英文关键字全都匹配不到，冲突识别会静默失效，
// 最终把原始 pq 错误抛给前端。
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return string(pqErr.Code) == "23505"
	}
	// 兜底：非 *pq.Error（已被其它层包装等）退化为字符串匹配。
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") ||
		strings.Contains(msg, "duplicate") ||
		strings.Contains(msg, "23505")
}

// nullableText 空串转 NULL（markdown_text 等可空文本列）。
func nullableText(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}
