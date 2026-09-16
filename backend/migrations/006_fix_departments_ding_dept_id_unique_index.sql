-- 006_fix_departments_ding_dept_id_unique_index.sql
-- 修复钉钉部门同步 UpsertDepartment 的 ON CONFLICT 报错：
--   pq: 没有匹配ON CONFLICT说明的唯一或者排除约束
--
-- 原因：departments_ding_dept_id_uq 是「部分唯一索引」
-- （带 WHERE deleted_at IS NULL 或 WHERE ding_dept_id IS NOT NULL），PostgreSQL
-- 严格要求 ON CONFLICT 的 conflict target 必须有「无 WHERE」的唯一索引或主键。
-- 任何带 WHERE 子句的部分索引都不能用作 ON CONFLICT 的推断 target。
--
-- 修复：建一个**完整**唯一索引（无 WHERE 谓词）。
--   - departments.ding_dept_id 是 BIGINT NOT NULL，列里不可能出现 NULL，
--     所以"无 WHERE" 的 UNIQUE 等价于"只对非空行唯一"（实际就是全部行）。
--   - 软删部门 + 新部门使用同一 ding_dept_id 时会冲突；这是预期行为。
--   - 如需让软删部门能「复活」，在应用层 UpsertDepartment 加 deleted_at IS NULL
--     条件做软删复活逻辑，而不是放宽唯一索引。
--
-- 执行：
--   psql -h <host> -U postgres -d sat_telemetry_center -f migrations/006_fix_departments_ding_dept_id_unique_index.sql
-- 兼容前置迁移：001/002/003/004/005；幂等可重复执行。

DROP INDEX IF EXISTS departments_ding_dept_id_uq;

-- 完整唯一索引（无 WHERE 谓词），PG 才能用作 ON CONFLICT 的 conflict target。
-- departments.ding_dept_id 是 NOT NULL，所以不会因 NULL 重复产生歧义。
CREATE UNIQUE INDEX IF NOT EXISTS departments_ding_dept_id_uq
    ON departments (ding_dept_id);
