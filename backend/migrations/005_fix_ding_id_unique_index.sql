-- 005_fix_ding_id_unique_index.sql
-- 修复钉钉登录 UpsertByDingID 的 ON CONFLICT 报错：
--   pq: 没有匹配ON CONFLICT说明的唯一或者排除约束
--
-- 原因：原 users_ding_id_uq 是「部分唯一索引」（带 WHERE ding_id IS NOT NULL
-- AND deleted_at IS NULL），PostgreSQL 严格要求 ON CONFLICT 的 conflict target
-- 必须有「无 WHERE」的唯一索引或主键。任何带 WHERE 子句的部分索引都不能用作
-- ON CONFLICT 的推断 target。
--
-- 修复：建一个**完整**唯一索引（无 WHERE 谓词）。
--   - users.ding_id 是 VARCHAR(64)（可空），但 NULL 在 PG UNIQUE 比较里是 distinct，
--     所以"无 WHERE" 的 UNIQUE 等价于"对所有非空行唯一"。
--   - 软删用户 + 新用户使用同一 unionid 时会冲突；这是预期行为，避免历史账户
--     被新 unionid 静默覆盖（更安全）。
--   - 如需让软删用户能「复活」，在应用层 UpsertByDingID 加 deleted_at IS NULL
--     条件做软删复活逻辑，而不是放宽唯一索引。
--
-- 执行：
--   psql -h <host> -U postgres -d sat_telemetry_center -f migrations/005_fix_ding_id_unique_index.sql
-- 兼容前置迁移：001/002/003/004；幂等可重复执行。

DROP INDEX IF EXISTS users_ding_id_uq;

-- 完整唯一索引（无 WHERE 谓词），PG 才能用作 ON CONFLICT 的 conflict target。
-- NULL 在 PG UNIQUE 比较里是 distinct，所以多个 NULL 共存不冲突。
CREATE UNIQUE INDEX IF NOT EXISTS users_ding_id_uq
    ON users (ding_id);
