-- 判读中心：条件树 + Expr + 槽位执行 引擎的核心表
-- 与 md/Go宿主函数_Expr条件树判读引擎设计说明_PostgreSQL_NUMBER版.md §25-§31 对齐。
--
-- 表清单（6 张）：
--   judge_rule                 规则身份 + 当前草稿/发布版本指针
--   judge_rule_revision        不可变修订版本 + 条件树 + 表达式 + 编译产物
--   judge_rule_dependency      修订版本依赖的参数 + 固定 C/P 槽位
--   judge_rule_scope           修订版本适用的设备范围
--   judge_rule_outbox          事务 Outbox（驱动 Redis 索引 / 缓存更新）
--   judge_evaluation_result    每次判读结果
--
-- 通用约定（与项目 §25.1 一致）：
--   - 主键 BIGINT（雪花 ID，由应用层生成）
--   - 时间 TIMESTAMPTZ(3)
--   - JSONB 存条件树与编译产物
--   - VARCHAR + CHECK 约束
--   - 使用独立 CREATE INDEX
--   - 命名 snake_case
--
-- 使用：
--   psql -h 10.67.206.150 -U postgres -d sat_telemetry_center -f migrations/009_judge_engine_init.sql
-- 可重复执行（所有 DDL 使用 IF NOT EXISTS / 幂等 ALTER）。

-- =====================================================================
-- 1. judge_rule：规则身份 + 草稿/发布指针
-- =====================================================================
CREATE TABLE IF NOT EXISTS judge_rule (
    id                     BIGINT       NOT NULL PRIMARY KEY,
    tenant_id              VARCHAR(64)  NOT NULL,
    rule_code              VARCHAR(128) NOT NULL,
    rule_name              VARCHAR(256) NOT NULL,

    -- 状态机：DRAFT / PUBLISHED / DISABLED / DELETED
    status                 VARCHAR(32)  NOT NULL DEFAULT 'DRAFT',
    priority               INTEGER      NOT NULL DEFAULT 0,

    -- 缺失数据策略：ON_ACCESS / REQUIRE_ALL
    missing_data_policy    VARCHAR(32)  NOT NULL DEFAULT 'ON_ACCESS',

    -- 当前版本指针（可空，未保存过草稿时为 NULL）。
    -- 始终指向规则最后一次保存的修订版本；规则最后的版本状态由本表 status
    -- 与所指向 revision 的 status 共同表达，不再单独维护 published_revision_id。
    current_revision_id    BIGINT,

    -- 审计字段
    created_by             VARCHAR(64)  NOT NULL,
    created_at             TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by             VARCHAR(64)  NOT NULL,
    updated_at             TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    -- 乐观锁
    row_version            BIGINT       NOT NULL DEFAULT 0,

    CONSTRAINT uk_judge_rule_tenant_code
        UNIQUE (tenant_id, rule_code),
    CONSTRAINT ck_judge_rule_status
        CHECK (status IN ('DRAFT', 'PUBLISHED', 'DISABLED', 'DELETED')),
    CONSTRAINT ck_judge_rule_priority
        CHECK (priority >= 0),
    CONSTRAINT ck_judge_rule_missing_policy
        CHECK (missing_data_policy IN ('ON_ACCESS', 'REQUIRE_ALL'))
);

CREATE INDEX IF NOT EXISTS idx_judge_rule_tenant_status
    ON judge_rule (tenant_id, status, priority DESC);

CREATE INDEX IF NOT EXISTS idx_judge_rule_current_revision
    ON judge_rule (current_revision_id) WHERE current_revision_id IS NOT NULL;

COMMENT ON TABLE judge_rule IS
    '规则身份 + 当前版本指针，不保存具体条件树（条件树在 judge_rule_revision）';

-- =====================================================================
-- 2. judge_rule_revision：不可变修订版本
-- =====================================================================
CREATE TABLE IF NOT EXISTS judge_rule_revision (
    id                 BIGINT       NOT NULL PRIMARY KEY,
    rule_id            BIGINT       NOT NULL REFERENCES judge_rule(id) ON DELETE RESTRICT,
    revision_no        INTEGER      NOT NULL,
    status             VARCHAR(32)  NOT NULL, -- DRAFT / VALIDATED / PUBLISHED / RETIRED

    -- 引擎类型：固定 EXPR（未来若引入新的表达式引擎，扩展并 bump version）
    engine_type        VARCHAR(32)  NOT NULL DEFAULT 'EXPR',
    -- 版本信息（设计文档 §57 必须显式版本化）
    expr_version              VARCHAR(64) NOT NULL,
    compiler_version          VARCHAR(64) NOT NULL,
    host_registry_version     VARCHAR(64) NOT NULL,
    normalization_policy_version VARCHAR(64) NOT NULL,

    -- 缺失数据策略
    missing_data_policy VARCHAR(32) NOT NULL,

    -- 条件树（输入 + 规范化）+ 编译产物
    rule_tree_json              JSONB NOT NULL,
    normalized_rule_tree_json   JSONB NOT NULL,
    readable_expression         TEXT   NOT NULL,
    slot_expression             TEXT   NOT NULL,
    dependency_json             JSONB NOT NULL,
    slot_mapping_json           JSONB NOT NULL,
    expression_checksum         VARCHAR(64) NOT NULL,
    validation_result_json      JSONB,

    -- 审计
    created_by         VARCHAR(64)  NOT NULL,
    created_at         TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    published_by       VARCHAR(64),
    published_at       TIMESTAMPTZ(3),

    CONSTRAINT uk_rule_revision_no
        UNIQUE (rule_id, revision_no),
    CONSTRAINT ck_rule_revision_no
        CHECK (revision_no > 0),
    CONSTRAINT ck_rule_revision_status
        CHECK (status IN ('DRAFT', 'VALIDATED', 'PUBLISHED', 'RETIRED')),
    CONSTRAINT ck_rule_revision_engine
        CHECK (engine_type = 'EXPR'),
    CONSTRAINT ck_rule_revision_missing_policy
        CHECK (missing_data_policy IN ('ON_ACCESS', 'REQUIRE_ALL'))
);

CREATE INDEX IF NOT EXISTS idx_rule_revision_rule_status
    ON judge_rule_revision (rule_id, status, revision_no DESC);

CREATE INDEX IF NOT EXISTS idx_rule_revision_checksum
    ON judge_rule_revision (expression_checksum);

COMMENT ON TABLE judge_rule_revision IS
    '不可变修订版本：保存条件树、固定槽位表达式、依赖、Checksum、引擎/编译器/宿主函数版本';

-- 跨表外键：rule → revision（DEFERRABLE INITIALLY DEFERRED，便于同事务内先插 rule 再插 revision）
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_rule_current_revision'
    ) THEN
        ALTER TABLE judge_rule
            ADD CONSTRAINT fk_rule_current_revision
            FOREIGN KEY (current_revision_id) REFERENCES judge_rule_revision(id)
            DEFERRABLE INITIALLY DEFERRED;
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_rule_published_revision'
    ) THEN
        ALTER TABLE judge_rule
            ADD CONSTRAINT fk_rule_published_revision
            FOREIGN KEY (published_revision_id) REFERENCES judge_rule_revision(id)
            DEFERRABLE INITIALLY DEFERRED;
    END IF;
END$$;

-- =====================================================================
-- 3. judge_rule_dependency：参数依赖 + 固定 C/P 槽位
-- =====================================================================
CREATE TABLE IF NOT EXISTS judge_rule_dependency (
    revision_id    BIGINT      NOT NULL REFERENCES judge_rule_revision(id) ON DELETE CASCADE,
    access_type    VARCHAR(16) NOT NULL,         -- CURRENT / PREVIOUS
    parameter_code VARCHAR(128) NOT NULL,
    slot_index     INTEGER     NOT NULL,

    PRIMARY KEY (revision_id, access_type, parameter_code),

    CONSTRAINT uk_revision_access_slot
        UNIQUE (revision_id, access_type, slot_index),
    CONSTRAINT ck_dependency_access_type
        CHECK (access_type IN ('CURRENT', 'PREVIOUS')),
    CONSTRAINT ck_dependency_slot_index
        CHECK (slot_index >= 0)
);

CREATE INDEX IF NOT EXISTS idx_dependency_parameter
    ON judge_rule_dependency (parameter_code, access_type, revision_id);

CREATE INDEX IF NOT EXISTS idx_dependency_revision_slot
    ON judge_rule_dependency (revision_id, access_type, slot_index);

COMMENT ON TABLE judge_rule_dependency IS
    '修订版本依赖的参数 + 固定 C/P 槽位（按 parameterCode 字典序排序，保证槽位稳定）';

-- =====================================================================
-- 4. judge_rule_scope：修订版本适用的设备范围
-- =====================================================================
CREATE TABLE IF NOT EXISTS judge_rule_scope (
    id           BIGINT       NOT NULL PRIMARY KEY,
    revision_id  BIGINT       NOT NULL REFERENCES judge_rule_revision(id) ON DELETE CASCADE,
    tenant_id    VARCHAR(64)  NOT NULL,
    scope_type   VARCHAR(32)  NOT NULL,  -- DEVICE / ALL_DEVICES
    scope_value  VARCHAR(256) NOT NULL,  -- DEVICE → deviceId；ALL_DEVICES → '*'
    created_at   TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT uk_rule_revision_scope
        UNIQUE (revision_id, scope_type, scope_value),
    CONSTRAINT ck_rule_scope_type
        CHECK (scope_type IN ('DEVICE', 'ALL_DEVICES')),
    CONSTRAINT ck_all_devices_scope_value
        CHECK (scope_type <> 'ALL_DEVICES' OR scope_value = '*')
);

CREATE INDEX IF NOT EXISTS idx_rule_scope_lookup
    ON judge_rule_scope (tenant_id, scope_type, scope_value, revision_id);

COMMENT ON TABLE judge_rule_scope IS
    '修订版本适用的设备或设备范围（绑定 revision 而非 rule，便于回放）';

-- =====================================================================
-- 5. judge_rule_outbox：事务 Outbox（驱动 Redis 索引 / 缓存更新）
-- =====================================================================
CREATE TABLE IF NOT EXISTS judge_rule_outbox (
    id            BIGINT       NOT NULL PRIMARY KEY,
    tenant_id     VARCHAR(64)  NOT NULL,
    aggregate_id  BIGINT       NOT NULL,             -- judge_rule.id
    event_type    VARCHAR(64)  NOT NULL,             -- RULE_PUBLISHED / RULE_DISABLED / RULE_DELETED / RULE_SCOPE_CHANGED
    event_version BIGINT       NOT NULL,             -- 严格递增的版本号（用于乱序保护）
    payload_json  JSONB        NOT NULL,
    status        VARCHAR(32)  NOT NULL DEFAULT 'PENDING',  -- PENDING / PROCESSING / PUBLISHED / FAILED
    retry_count   INTEGER      NOT NULL DEFAULT 0,
    next_retry_at TIMESTAMPTZ(3),
    created_at    TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    published_at  TIMESTAMPTZ(3),

    CONSTRAINT ck_rule_outbox_status
        CHECK (status IN ('PENDING', 'PROCESSING', 'PUBLISHED', 'FAILED')),
    CONSTRAINT ck_rule_outbox_retry
        CHECK (retry_count >= 0),
    CONSTRAINT uk_rule_outbox_version
        UNIQUE (tenant_id, aggregate_id, event_version)
);

CREATE INDEX IF NOT EXISTS idx_rule_outbox_pending
    ON judge_rule_outbox (next_retry_at, created_at)
    WHERE status IN ('PENDING', 'FAILED');

CREATE INDEX IF NOT EXISTS idx_rule_outbox_aggregate
    ON judge_rule_outbox (tenant_id, aggregate_id, event_version DESC);

COMMENT ON TABLE judge_rule_outbox IS
    '规则事务 Outbox：同事务写入，靠 Dispatcher 异步驱动 Redis 索引与缓存更新';

-- =====================================================================
-- 6. judge_evaluation_result：判读结果
-- =====================================================================
CREATE TABLE IF NOT EXISTS judge_evaluation_result (
    id                       BIGINT       NOT NULL PRIMARY KEY,
    tenant_id                VARCHAR(64)  NOT NULL,
    device_id                VARCHAR(128) NOT NULL,
    rule_id                  BIGINT       NOT NULL,
    revision_id              BIGINT       NOT NULL,
    rule_code                VARCHAR(128) NOT NULL,
    expression_checksum      VARCHAR(64)  NOT NULL,

    trigger_event_id         VARCHAR(128) NOT NULL,
    trigger_parameter_code   VARCHAR(128) NOT NULL,
    trigger_sample_time      TIMESTAMPTZ(3) NOT NULL,

    -- 状态：PASS / FAIL / UNKNOWN / ERROR；matched 约束见下
    evaluation_status        VARCHAR(32)  NOT NULL,
    matched                  BOOLEAN,

    reason_code              VARCHAR(128) NOT NULL,
    message                  VARCHAR(1024),

    -- 数值快照摘要（JSONB；可空，未知场景可空）
    snapshot_json            JSONB,

    duration_microseconds    BIGINT       NOT NULL,

    engine_type              VARCHAR(32)  NOT NULL DEFAULT 'EXPR',
    expr_version             VARCHAR(64)  NOT NULL,
    host_registry_version    VARCHAR(64)  NOT NULL,

    trace_id                 VARCHAR(128),
    created_at               TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT ck_evaluation_status
        CHECK (evaluation_status IN ('PASS', 'FAIL', 'UNKNOWN', 'ERROR')),
    -- matched 语义：PASS=true, FAIL=false, UNKNOWN/ERROR=NULL
    CONSTRAINT ck_evaluation_matched
        CHECK (
            (evaluation_status = 'PASS'  AND matched IS TRUE)  OR
            (evaluation_status = 'FAIL'  AND matched IS FALSE) OR
            (evaluation_status IN ('UNKNOWN', 'ERROR') AND matched IS NULL)
        ),
    CONSTRAINT ck_evaluation_duration
        CHECK (duration_microseconds >= 0),
    CONSTRAINT ck_evaluation_engine
        CHECK (engine_type = 'EXPR')
);

CREATE INDEX IF NOT EXISTS idx_result_rule_time
    ON judge_evaluation_result (tenant_id, rule_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_result_device_time
    ON judge_evaluation_result (tenant_id, device_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_result_trigger
    ON judge_evaluation_result (tenant_id, trigger_event_id);

CREATE INDEX IF NOT EXISTS idx_result_status_time
    ON judge_evaluation_result (tenant_id, evaluation_status, created_at DESC);

COMMENT ON TABLE judge_evaluation_result IS
    '判读结果：每次规则执行一条记录；高频表，不对 rule_id/revision_id 建外键（应用层保证引用）';
