-- 015: 每日判读报告（daily-report）所有表 + 字段增量
-- 来源：sat-telemetry-eval 010~018 合并
-- 创建时间: 2026-09（16

-- 1. 配置主体：命名配置绑定单颗卫星（创建后卫星不可改）
CREATE TABLE IF NOT EXISTS daily_report_config (
    id             BIGSERIAL PRIMARY KEY,
    name           VARCHAR(128) NOT NULL,
    style_code     VARCHAR(64)  NOT NULL,
    parent_guid    VARCHAR(32)  NOT NULL,
    satellite_name VARCHAR(128) NOT NULL DEFAULT '',
    remark         TEXT         NOT NULL DEFAULT '',
    period_days    INT          NOT NULL DEFAULT 7,
    owner          VARCHAR(64)  NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_daily_report_config_sat ON daily_report_config(style_code, parent_guid);

-- 2. 配置勾选项：存在即"参与校验"（未勾选的参数不参与判读校验）
CREATE TABLE IF NOT EXISTS daily_report_config_item (
    id         BIGSERIAL PRIMARY KEY,
    config_id  BIGINT      NOT NULL REFERENCES daily_report_config(id) ON DELETE CASCADE,
    item_guid  VARCHAR(32) NOT NULL,
    remark     TEXT        NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (config_id, item_guid)
);

-- 3. 定时任务：挂配置（1:1），随配置级联删除
CREATE TABLE IF NOT EXISTS daily_report_task (
    id           BIGSERIAL PRIMARY KEY,
    config_id    BIGINT      NOT NULL UNIQUE REFERENCES daily_report_config(id) ON DELETE CASCADE,
    cron_expr    VARCHAR(64) NOT NULL,
    enabled      BOOLEAN     NOT NULL DEFAULT TRUE,
    last_run_at  TIMESTAMPTZ,
    last_status  VARCHAR(16),
    last_message TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. 运行记录：任务每次触发（定时/手动）一条
CREATE TABLE IF NOT EXISTS daily_report_run (
    id            BIGSERIAL PRIMARY KEY,
    task_id       BIGINT      NOT NULL REFERENCES daily_report_task(id) ON DELETE CASCADE,
    config_id     BIGINT      NOT NULL,
    trigger_type  VARCHAR(16) NOT NULL,
    started_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at   TIMESTAMPTZ,
    status        VARCHAR(16) NOT NULL,
    total_rules   INT         NOT NULL DEFAULT 0,
    enabled_rules INT         NOT NULL DEFAULT 0,
    message       TEXT,
    conclusion    TEXT        NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_daily_report_run_task ON daily_report_run(task_id);

-- 5. 运行明细（每条勾选规则一次判读结果）
CREATE TABLE IF NOT EXISTS daily_report_run_item (
    id              BIGSERIAL PRIMARY KEY,
    run_id          BIGINT       NOT NULL REFERENCES daily_report_run(id) ON DELETE CASCADE,
    item_guid       VARCHAR(32)  NOT NULL,
    para_code       VARCHAR(64)  NOT NULL DEFAULT '',
    para_name       VARCHAR(256) NOT NULL DEFAULT '',
    para_unit       VARCHAR(64)  NOT NULL DEFAULT '',
    cmd_code        VARCHAR(64)  NOT NULL DEFAULT '',
    cmd_name        VARCHAR(256) NOT NULL DEFAULT '',
    algorithm_name  VARCHAR(128) NOT NULL DEFAULT '',
    values_json     JSONB        NOT NULL DEFAULT '{}',
    remark          TEXT         NOT NULL DEFAULT '',
    actual_value    VARCHAR(128) NOT NULL DEFAULT '',
    passed          BOOLEAN      NOT NULL,
    message         TEXT         NOT NULL DEFAULT '',
    event_time      VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_daily_report_run_item_run ON daily_report_run_item(run_id);

-- 6. 星上软件版本统计勾选项（按遥测参数代号，与判读规则分离）
CREATE TABLE IF NOT EXISTS daily_report_config_version_item (
    id                BIGSERIAL PRIMARY KEY,
    config_id         BIGINT       NOT NULL REFERENCES daily_report_config(id) ON DELETE CASCADE,
    para_code         VARCHAR(64)  NOT NULL,
    para_name         VARCHAR(256) NOT NULL DEFAULT '',
    software_name     VARCHAR(128) NOT NULL DEFAULT '',
    software_category VARCHAR(32)  NOT NULL DEFAULT '',
    remark            TEXT         NOT NULL DEFAULT '',
    sort_order        INT          NOT NULL DEFAULT 0,
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (config_id, para_code)
);

CREATE INDEX IF NOT EXISTS idx_daily_report_config_version_item_config
    ON daily_report_config_version_item(config_id);

-- 7. 星上软件版本统计快照（执行瞬间按配置采集）
CREATE TABLE IF NOT EXISTS daily_report_run_version_item (
    id                BIGSERIAL PRIMARY KEY,
    run_id            BIGINT       NOT NULL REFERENCES daily_report_run(id) ON DELETE CASCADE,
    para_code         VARCHAR(64)  NOT NULL,
    para_name         VARCHAR(256) NOT NULL DEFAULT '',
    software_name     VARCHAR(128) NOT NULL DEFAULT '',
    software_category VARCHAR(32)  NOT NULL DEFAULT '',
    remark            TEXT         NOT NULL DEFAULT '',
    actual_value      VARCHAR(128) NOT NULL DEFAULT '',
    event_time        VARCHAR(64)  NOT NULL DEFAULT '',
    sort_order        INT          NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_daily_report_run_version_item_run
    ON daily_report_run_version_item(run_id);

-- 8. 运行明细备注（保存报告时更新）
CREATE TABLE IF NOT EXISTS daily_report_run_item_remark (
    run_id    BIGINT NOT NULL REFERENCES daily_report_run(id) ON DELETE CASCADE,
    item_guid VARCHAR(32) NOT NULL,
    remark    TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (run_id, item_guid)
);