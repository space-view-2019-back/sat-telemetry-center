-- 用户体系扩展：users 表补齐字段、新增 login_logs 与 guest_slots 表
-- 使用：
--   psql -h <host> -U postgres -d sat_telemetry_center -f migrations/002_users_login.sql
-- 兼容前置迁移：001_init.sql

-- ============== 1. users 表补字段 ==============
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS phone          VARCHAR(20),
    ADD COLUMN IF NOT EXISTS real_name      VARCHAR(64),
    ADD COLUMN IF NOT EXISTS avatar         VARCHAR(255),
    ADD COLUMN IF NOT EXISTS ding_id        VARCHAR(64),
    ADD COLUMN IF NOT EXISTS status         SMALLINT    NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS last_login_at  TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_login_ip  VARCHAR(45),
    ADD COLUMN IF NOT EXISTS token_version  BIGINT      NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS deleted_at     TIMESTAMPTZ;

-- 把历史数据 ding_union_id 同步到 ding_id
UPDATE users
   SET ding_id = ding_union_id
 WHERE ding_id IS NULL
   AND ding_union_id IS NOT NULL;

-- 旧唯一索引替换为按 ding_id 的新索引（兼容软删）
DROP INDEX IF EXISTS users_ding_union_id_uq;
CREATE UNIQUE INDEX IF NOT EXISTS users_ding_id_uq
    ON users (ding_id)
    WHERE ding_id IS NOT NULL AND deleted_at IS NULL;

-- 软删后仍然唯一
CREATE UNIQUE INDEX IF NOT EXISTS users_username_active_uq
    ON users (username)
    WHERE deleted_at IS NULL;

-- 手机号唯一（活跃用户）
CREATE UNIQUE INDEX IF NOT EXISTS users_phone_active_uq
    ON users (phone)
    WHERE phone IS NOT NULL AND deleted_at IS NULL;

-- 关键字搜索（username / real_name / phone 模糊匹配）
CREATE INDEX IF NOT EXISTS users_keyword_trgm_idx
    ON users (username)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS users_phone_idx
    ON users (phone)
    WHERE deleted_at IS NULL;

-- 角色 + 状态查询（用户管理列表）
CREATE INDEX IF NOT EXISTS users_role_status_idx
    ON users (role, status)
    WHERE deleted_at IS NULL;

-- ============== 2. login_logs 表 ==============
CREATE TABLE IF NOT EXISTS login_logs (
    id          BIGINT PRIMARY KEY,            -- 雪花 ID（snowflake），由应用层生成
    user_id     BIGINT REFERENCES users (id) ON DELETE SET NULL,
    username    VARCHAR(64),
    login_type  VARCHAR(16)  NOT NULL,             -- password / dingtalk / guest
    status      SMALLINT     NOT NULL DEFAULT 1,   -- 1 成功 0 失败
    fail_reason VARCHAR(128),
    ip          VARCHAR(45),
    user_agent  VARCHAR(512),
    login_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS login_logs_user_idx    ON login_logs (user_id, login_at DESC);
CREATE INDEX IF NOT EXISTS login_logs_ip_idx      ON login_logs (ip, login_at DESC);
CREATE INDEX IF NOT EXISTS login_logs_status_idx  ON login_logs (status, login_at DESC);
CREATE INDEX IF NOT EXISTS login_logs_type_idx    ON login_logs (login_type, login_at DESC);

-- ============== 3. guest_slots 租约表 ==============
-- 预创建 guest_1..guest_10000 共 10000 个账号，由本迁移一并插入。
CREATE TABLE IF NOT EXISTS guest_slots (
    slot         INT       PRIMARY KEY CHECK (slot BETWEEN 1 AND 10000),
    user_id      BIGINT    NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    occupied     BOOLEAN   NOT NULL DEFAULT FALSE,
    lease_id     UUID,
    leased_at    TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ,
    last_ip      VARCHAR(45),
    last_ua      VARCHAR(512)
);

CREATE INDEX IF NOT EXISTS guest_slots_free_idx
    ON guest_slots (slot)
    WHERE occupied = FALSE;

-- 3.1 预创建 10000 个游客账号（已存在的会跳过）
-- 注意：id 列已改为雪花 ID，必须显式生成；这里使用区间 [100000, 110000) 的固定 ID。
-- snowflake epoch（1700000000000 = 2023-11-14 毫秒）<< 22 ≈ 7.13e15，远大于此区间，
-- 保证预创建 ID 与业务 snowflake 输出永不冲突。
INSERT INTO users (id, username, role, status, password_hash, created_at, updated_at)
SELECT
    100000::BIGINT + n AS id,
    'guest_' || n, 'guest', 1, '', NOW(), NOW()
  FROM generate_series(1, 10000) AS n
ON CONFLICT (username) DO NOTHING;

-- 3.2 为每个 guest_<n> 账号分配 slot
INSERT INTO guest_slots (slot, user_id)
SELECT
    substring(u.username FROM '^guest_([0-9]+)$')::INT AS slot,
    u.id
  FROM users u
 WHERE u.role = 'guest'
   AND u.deleted_at IS NULL
   AND u.username ~ '^guest_[0-9]+$'
ON CONFLICT (slot) DO NOTHING;