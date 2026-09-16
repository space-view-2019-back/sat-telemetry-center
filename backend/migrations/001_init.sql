-- 基础业务库（PostgreSQL）初始表结构
-- 使用：
--   psql -h 10.67.206.150 -U postgres -d sat_telemetry_center -f migrations/001_init.sql

CREATE TABLE IF NOT EXISTS users (
    id            BIGINT PRIMARY KEY,           -- 雪花 ID（snowflake），由应用层生成
    username      VARCHAR(64)  NOT NULL,
    password_hash VARCHAR(255) NOT NULL DEFAULT '',
    role          VARCHAR(16)  NOT NULL DEFAULT 'user',
    email         VARCHAR(128),
    ding_union_id VARCHAR(64),
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS users_username_uq ON users (username);
CREATE UNIQUE INDEX IF NOT EXISTS users_ding_union_id_uq ON users (ding_union_id) WHERE ding_union_id IS NOT NULL;
