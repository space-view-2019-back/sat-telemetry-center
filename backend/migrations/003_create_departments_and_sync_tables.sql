-- 部门管理与钉钉同步日志：departments / user_departments / dingtalk_sync_logs + users.last_sync_time
-- 兼容前置迁移：001_init.sql、002_users_login.sql
--
-- 使用：
--   psql -h <host> -U postgres -d sat_telemetry_center -f migrations/003_create_departments_and_sync_tables.sql

-- ============== 1. users 表补字段 ==============
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS last_sync_time TIMESTAMPTZ;

-- ============== 2. departments 部门表 ==============
CREATE TABLE IF NOT EXISTS departments (
    id                   BIGINT PRIMARY KEY,      -- 雪花 ID（snowflake），由应用层生成
    ding_dept_id         BIGINT      NOT NULL,
    name                 VARCHAR(255) NOT NULL,
    parent_ding_dept_id  BIGINT      NOT NULL DEFAULT 0,
    parent_id            BIGINT,
    level                INT         NOT NULL DEFAULT 1,
    order_num            INT         NOT NULL DEFAULT 0,
    status               SMALLINT    NOT NULL DEFAULT 1,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at           TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS departments_ding_dept_id_uq
    ON departments (ding_dept_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS departments_parent_idx
    ON departments (parent_id);

CREATE INDEX IF NOT EXISTS departments_status_idx
    ON departments (status);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_departments_parent_id'
    ) THEN
        ALTER TABLE departments
            ADD CONSTRAINT fk_departments_parent_id
            FOREIGN KEY (parent_id) REFERENCES departments (id) ON DELETE SET NULL;
    END IF;
END$$;

-- ============== 3. user_departments 用户-部门关联 ==============
CREATE TABLE IF NOT EXISTS user_departments (
    id             BIGINT PRIMARY KEY,            -- 雪花 ID（snowflake），由应用层生成
    user_id        BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    department_id  BIGINT      NOT NULL REFERENCES departments (id) ON DELETE CASCADE,
    is_leader      BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT user_departments_unique UNIQUE (user_id, department_id)
);

CREATE INDEX IF NOT EXISTS user_departments_user_idx
    ON user_departments (user_id);

CREATE INDEX IF NOT EXISTS user_departments_dept_idx
    ON user_departments (department_id);

-- ============== 4. dingtalk_sync_logs 同步日志 ==============
CREATE TABLE IF NOT EXISTS dingtalk_sync_logs (
    id                  BIGINT PRIMARY KEY,        -- 雪花 ID（snowflake），由应用层生成
    sync_type           VARCHAR(16)  NOT NULL,
    status              VARCHAR(16)  NOT NULL,
    start_at            TIMESTAMPTZ  NOT NULL,
    end_at              TIMESTAMPTZ,
    total_departments   INT          NOT NULL DEFAULT 0,
    synced_departments  INT          NOT NULL DEFAULT 0,
    failed_departments  INT          NOT NULL DEFAULT 0,
    total_users         INT          NOT NULL DEFAULT 0,
    synced_users        INT          NOT NULL DEFAULT 0,
    failed_users        INT          NOT NULL DEFAULT 0,
    deactivated_users   INT          NOT NULL DEFAULT 0,
    error_message       TEXT,
    details             JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT dingtalk_sync_logs_type_chk
        CHECK (sync_type IN ('department','user','full')),
    CONSTRAINT dingtalk_sync_logs_status_chk
        CHECK (status IN ('running','success','failed'))
);

CREATE INDEX IF NOT EXISTS dingtalk_sync_logs_status_idx
    ON dingtalk_sync_logs (status, created_at DESC);

CREATE INDEX IF NOT EXISTS dingtalk_sync_logs_type_idx
    ON dingtalk_sync_logs (sync_type, created_at DESC);

CREATE INDEX IF NOT EXISTS dingtalk_sync_logs_created_idx
    ON dingtalk_sync_logs (created_at DESC);
