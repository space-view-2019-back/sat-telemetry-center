-- 判读中心：卫星基础数据 + 同步日志 + 幂等记录
-- 使用：
--   psql -h 10.67.206.150 -U postgres -d sat_telemetry_center -f migrations/007_interpretation_init.sql

-- =====================================================================
-- 1. 卫星表
-- =====================================================================
CREATE TABLE IF NOT EXISTS b_satellite (
    id              BIGINT       NOT NULL,
    satellite_name  VARCHAR(32)  NOT NULL,
    satellite_code  VARCHAR(32)  NOT NULL,
    source          INT          NOT NULL DEFAULT 0,
    create_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_source_satellite_code
    ON b_satellite (source, satellite_code);

CREATE INDEX IF NOT EXISTS idx_satellite_code
    ON b_satellite (satellite_code);

-- =====================================================================
-- 2. 遥测包表
-- =====================================================================
CREATE TABLE IF NOT EXISTS b_package (
    id            BIGINT       NOT NULL,
    satellite_id  BIGINT       NOT NULL,
    package_name  VARCHAR(32)  NOT NULL,
    package_code  VARCHAR(32)  NOT NULL,
    source        INT          NOT NULL DEFAULT 0,
    create_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    update_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_source_satellite_id_package_code
    ON b_package (source, satellite_id, package_code);

CREATE INDEX IF NOT EXISTS idx_package_satellite_id
    ON b_package (satellite_id);

-- =====================================================================
-- 3. 遥测参数表
-- =====================================================================
CREATE TABLE IF NOT EXISTS b_param (
    id           BIGINT        NOT NULL,
    satellite_id BIGINT        NOT NULL,
    package_id   BIGINT        NOT NULL,
    para_name    VARCHAR(32)   NOT NULL,
    para_code    VARCHAR(32)   NOT NULL,
    para_type    INT           NOT NULL DEFAULT 0,
    proc_desc    VARCHAR(100)  NOT NULL DEFAULT '',
    proc_id      INT           NOT NULL DEFAULT 0,
    source       INT           NOT NULL DEFAULT 0,
    create_at    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    update_at    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_source_package_id_para_code
    ON b_param (source, package_id, para_code);

CREATE INDEX IF NOT EXISTS idx_param_satellite_id
    ON b_param (satellite_id);

CREATE INDEX IF NOT EXISTS idx_param_package_id
    ON b_param (package_id);

-- =====================================================================
-- 4. 卫星基础数据同步日志（接入接口 /platform/data/sync 的执行记录）
-- =====================================================================
CREATE TABLE IF NOT EXISTS satellite_sync_logs (
    id                BIGINT        NOT NULL,
    request_id        VARCHAR(64),
    status            VARCHAR(16)   NOT NULL DEFAULT 'running', -- running/success/partial/failed
    total_satellites  INT           NOT NULL DEFAULT 0,
    sync_satellites   INT           NOT NULL DEFAULT 0,
    failed_satellites INT           NOT NULL DEFAULT 0,
    total_packages    INT           NOT NULL DEFAULT 0,
    sync_packages     INT           NOT NULL DEFAULT 0,
    failed_packages   INT           NOT NULL DEFAULT 0,
    total_params      INT           NOT NULL DEFAULT 0,
    sync_params       INT           NOT NULL DEFAULT 0,
    failed_params     INT           NOT NULL DEFAULT 0,
    request_payload   JSONB         NOT NULL DEFAULT '[]'::jsonb,
    result_summary    JSONB         NOT NULL DEFAULT '{}'::jsonb,
    error_message     TEXT,
    start_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    end_at            TIMESTAMPTZ,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS idx_satellite_sync_logs_status
    ON satellite_sync_logs (status);

CREATE INDEX IF NOT EXISTS idx_satellite_sync_logs_start_at
    ON satellite_sync_logs (start_at DESC);

CREATE INDEX IF NOT EXISTS idx_satellite_sync_logs_request_id
    ON satellite_sync_logs (request_id);

-- =====================================================================
-- 5. 遥测批量入库幂等记录（X-Request-Id → payload hash → 结果）
-- =====================================================================
CREATE TABLE IF NOT EXISTS telemetry_idempotency (
    request_id    VARCHAR(64)  NOT NULL,
    api_type      VARCHAR(16)  NOT NULL, -- frame/package/param
    payload_hash  VARCHAR(64)  NOT NULL,
    status        VARCHAR(16)  NOT NULL DEFAULT 'processing', -- processing/success/failed
    total_count   INT          NOT NULL DEFAULT 0,
    success_count INT          NOT NULL DEFAULT 0,
    failed_count  INT          NOT NULL DEFAULT 0,
    result_json   JSONB,
    create_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    finish_at     TIMESTAMPTZ,
    PRIMARY KEY (request_id, api_type)
);

CREATE INDEX IF NOT EXISTS idx_telemetry_idempotency_create_at
    ON telemetry_idempotency (create_at);
