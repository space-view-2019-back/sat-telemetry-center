-- 将所有使用 BIGSERIAL 的主键 ID 列改为 BIGINT，应用层用 snowflake 生成。
--
-- 使用：
--   psql -h <host> -U postgres -d sat_telemetry_center -f migrations/004_snowflake_ids.sql
-- 兼容前置迁移：001/002/003（即使库是旧版 SERIAL 也会安全升级）。
--
-- 说明：
--   - 通过将列改为 BIGINT DEFAULT remove_default、移除序列 OWNED BY，解除 SERIAL 约束；
--   - 已存在的行 ID 保留不变（仍是 1..N 的序列号，新业务 ID 是雪花，区间不冲突）；
--   - 重复执行是安全的（信息性 IF EXISTS 守卫 + idempotent ALTER）。

-- ============== users ==============
ALTER TABLE users ALTER COLUMN id DROP DEFAULT;
ALTER TABLE users ALTER COLUMN id TYPE BIGINT USING id::BIGINT;
DO $$
BEGIN
    -- 移除 user 序列（如果有）
    PERFORM 1 FROM pg_class WHERE relname = 'users_id_seq';
    IF FOUND THEN
        ALTER SEQUENCE users_id_seq OWNED BY NONE;
        DROP SEQUENCE IF EXISTS users_id_seq;
    END IF;
END$$;

-- ============== login_logs ==============
ALTER TABLE login_logs ALTER COLUMN id DROP DEFAULT;
ALTER TABLE login_logs ALTER COLUMN id TYPE BIGINT USING id::BIGINT;
DO $$
BEGIN
    PERFORM 1 FROM pg_class WHERE relname = 'login_logs_id_seq';
    IF FOUND THEN
        ALTER SEQUENCE login_logs_id_seq OWNED BY NONE;
        DROP SEQUENCE IF EXISTS login_logs_id_seq;
    END IF;
END$$;

-- ============== departments ==============
ALTER TABLE departments ALTER COLUMN id DROP DEFAULT;
ALTER TABLE departments ALTER COLUMN id TYPE BIGINT USING id::BIGINT;
DO $$
BEGIN
    PERFORM 1 FROM pg_class WHERE relname = 'departments_id_seq';
    IF FOUND THEN
        ALTER SEQUENCE departments_id_seq OWNED BY NONE;
        DROP SEQUENCE IF EXISTS departments_id_seq;
    END IF;
END$$;

-- ============== user_departments ==============
ALTER TABLE user_departments ALTER COLUMN id DROP DEFAULT;
ALTER TABLE user_departments ALTER COLUMN id TYPE BIGINT USING id::BIGINT;
DO $$
BEGIN
    PERFORM 1 FROM pg_class WHERE relname = 'user_departments_id_seq';
    IF FOUND THEN
        ALTER SEQUENCE user_departments_id_seq OWNED BY NONE;
        DROP SEQUENCE IF EXISTS user_departments_id_seq;
    END IF;
END$$;

-- ============== dingtalk_sync_logs ==============
ALTER TABLE dingtalk_sync_logs ALTER COLUMN id DROP DEFAULT;
ALTER TABLE dingtalk_sync_logs ALTER COLUMN id TYPE BIGINT USING id::BIGINT;
DO $$
BEGIN
    PERFORM 1 FROM pg_class WHERE relname = 'dingtalk_sync_logs_id_seq';
    IF FOUND THEN
        ALTER SEQUENCE dingtalk_sync_logs_id_seq OWNED BY NONE;
        DROP SEQUENCE IF EXISTS dingtalk_sync_logs_id_seq;
    END IF;
END$$;
