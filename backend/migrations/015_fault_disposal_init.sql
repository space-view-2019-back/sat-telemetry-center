-- 故障处置配置：故障处置流程 + 生成 YAML 的持久化表
--
-- 表清单（3 张）：
--   fault_disposal             故障处置身份 + 当前版本指针（列表页数据源）
--   fault_disposal_revision    不可变修订版本（基础信息 + 流程树 + 物化 YAML / Markdown）
--   fault_disposal_param_ref   修订版本引用的遥测参数（数据范围权限 / 参数反查）
--
-- 通用约定（与 009_judge_engine_init.sql 保持一致）：
--   - 主键 BIGINT（雪花 ID，由应用层生成）
--   - 时间 TIMESTAMPTZ(3)
--   - JSONB 存流程树 / 条件树
--   - VARCHAR + CHECK 约束
--   - 使用独立 CREATE INDEX；命名 snake_case
--   - 表 / 列注释统一用 COMMENT ON 语句写在 CREATE 之后
--
-- 设计要点：
--   1. flow_tree_json 是唯一真相（前端 FlowNode[]，落库前已剥离 idSeed /
--      activeConditionId / pendingFocusConditionId / integratedFocusId 等前端交互态字段）；
--      yaml_text 只是发布时的派生投影，与 flow_tree_json 通过 flow_checksum /
--      yaml_checksum 双向绑定校验。禁止把 YAML 当主存储：前端改字段名会让文本永久漂移，
--      且无法回填画布。
--   2. 版本不可变：草稿原地更新（同版本多次编辑不新增 revision_no），发布时生成新
--      revision_no；旧 PUBLISHED 版本置为 RETIRED。
--   3. 参数引用单独落 fault_disposal_param_ref，支撑「按参数数据范围做权限校验」与
--      「某参数被哪些故障流程引用」的反查，避免全表扫描 JSONB。
--
-- 使用：
--   psql -h <host> -U postgres -d sat_telemetry_center -f migrations/015_fault_disposal_init.sql
-- 可重复执行（所有 DDL 使用 IF NOT EXISTS / 幂等 ALTER）。

-- =====================================================================
-- 1. fault_disposal：故障处置身份 + 草稿/发布指针
-- =====================================================================
CREATE TABLE IF NOT EXISTS fault_disposal (
    id                  BIGINT         NOT NULL PRIMARY KEY,
    tenant_id           VARCHAR(64)    NOT NULL,
    fault_no            VARCHAR(16)    NOT NULL,
    fault_type          VARCHAR(2)     NOT NULL,
    fault_name          VARCHAR(256)   NOT NULL,
    fault_level         VARCHAR(32),
    sub_system          VARCHAR(128),
    satellite_code      VARCHAR(32),
    status              VARCHAR(32)    NOT NULL DEFAULT 'DRAFT',
    current_revision_id BIGINT,
    created_by          VARCHAR(64)    NOT NULL,
    created_at          TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by          VARCHAR(64)    NOT NULL,
    updated_at          TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    row_version         BIGINT         NOT NULL DEFAULT 0,

    CONSTRAINT uk_fault_disposal_no
        UNIQUE (tenant_id, fault_no),
    CONSTRAINT ck_fault_disposal_status
        CHECK (status IN ('DRAFT', 'PUBLISHED', 'DISABLED', 'DELETED')),
    CONSTRAINT ck_fault_disposal_type
        CHECK (fault_type IN ('E', 'G'))
);

CREATE INDEX IF NOT EXISTS idx_fault_disposal_tenant_status
    ON fault_disposal (tenant_id, status, updated_at DESC);

CREATE INDEX IF NOT EXISTS idx_fault_disposal_name
    ON fault_disposal (tenant_id, fault_name);

CREATE INDEX IF NOT EXISTS idx_fault_disposal_current_revision
    ON fault_disposal (current_revision_id) WHERE current_revision_id IS NOT NULL;

COMMENT ON TABLE fault_disposal IS
    '故障处置流程身份：只保存身份信息与当前版本指针，流程明细在 fault_disposal_revision';
COMMENT ON COLUMN fault_disposal.id IS
    '主键，雪花 ID，由应用层生成';
COMMENT ON COLUMN fault_disposal.tenant_id IS
    '租户 / 单位标识，用于多租户数据隔离';
COMMENT ON COLUMN fault_disposal.fault_no IS
    '故障编号，由故障类型 + 三位流水号组成（如 E001 / G012）';
COMMENT ON COLUMN fault_disposal.fault_type IS
    '故障类型：E=紧急处置故障，G=一般处置故障';
COMMENT ON COLUMN fault_disposal.fault_name IS
    '故障名称';
COMMENT ON COLUMN fault_disposal.fault_level IS
    '故障等级（如 Ⅰ级 / Ⅱ级）';
COMMENT ON COLUMN fault_disposal.sub_system IS
    '责任分系统';
COMMENT ON COLUMN fault_disposal.satellite_code IS
    '归属卫星业务编码，对应 b_satellite.satellite_code；可空，当前前端未绑定卫星维度故为 NULL';
COMMENT ON COLUMN fault_disposal.status IS
    '流程状态机：DRAFT=草稿，PUBLISHED=已发布，DISABLED=已停用，DELETED=已删除（软删）';
COMMENT ON COLUMN fault_disposal.current_revision_id IS
    '当前版本指针，指向 fault_disposal_revision.id；最终发布态由本表 status 与所指向 revision 的 status 共同表达';
COMMENT ON COLUMN fault_disposal.row_version IS
    '乐观锁版本号，每次更新 +1，用于并发编辑冲突检测';

-- =====================================================================
-- 2. fault_disposal_revision：不可变修订版本
-- =====================================================================
CREATE TABLE IF NOT EXISTS fault_disposal_revision (
    id                     BIGINT         NOT NULL PRIMARY KEY,
    disposal_id            BIGINT         NOT NULL REFERENCES fault_disposal(id) ON DELETE RESTRICT,
    revision_no            INTEGER        NOT NULL,
    status                 VARCHAR(32)    NOT NULL,

    -- YAML 契约版本（对应输出 YAML 的 schema_version / config_type）
    schema_version         VARCHAR(32)    NOT NULL,
    config_type            VARCHAR(64)    NOT NULL,
    renderer_version       VARCHAR(64)    NOT NULL,

    -- 真相来源（落库前已剥离前端交互态）
    fault_info_json        JSONB          NOT NULL,
    flow_tree_json         JSONB          NOT NULL,
    flow_checksum          VARCHAR(64)    NOT NULL,

    -- 派生产物：仅 PUBLISHED 版本物化
    yaml_text              TEXT,
    yaml_checksum          VARCHAR(64),
    markdown_text          TEXT,

    validation_result_json JSONB,

    created_by             VARCHAR(64)    NOT NULL,
    created_at             TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    published_by           VARCHAR(64),
    published_at           TIMESTAMPTZ(3),

    CONSTRAINT uk_fault_revision_no
        UNIQUE (disposal_id, revision_no),
    CONSTRAINT ck_fault_revision_no
        CHECK (revision_no > 0),
    CONSTRAINT ck_fault_revision_status
        CHECK (status IN ('DRAFT', 'VALIDATED', 'PUBLISHED', 'RETIRED')),
    CONSTRAINT ck_fault_revision_yaml
        CHECK (status <> 'PUBLISHED' OR yaml_text IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS idx_fault_revision_disposal_status
    ON fault_disposal_revision (disposal_id, status, revision_no DESC);

CREATE INDEX IF NOT EXISTS idx_fault_revision_flow_checksum
    ON fault_disposal_revision (flow_checksum);

CREATE INDEX IF NOT EXISTS idx_fault_revision_published
    ON fault_disposal_revision (disposal_id, published_at DESC)
    WHERE status = 'PUBLISHED';

COMMENT ON TABLE fault_disposal_revision IS
    '不可变修订版本：保存故障基础信息、流程节点树、物化 YAML/Markdown 与版本契约信息';
COMMENT ON COLUMN fault_disposal_revision.disposal_id IS
    '所属故障处置身份，外键指向 fault_disposal.id';
COMMENT ON COLUMN fault_disposal_revision.revision_no IS
    '版本号，同一 disposal_id 内自增；草稿原地更新不新增，发布时 +1';
COMMENT ON COLUMN fault_disposal_revision.status IS
    '版本状态机：DRAFT=草稿，VALIDATED=已校验，PUBLISHED=已发布，RETIRED=已退役';
COMMENT ON COLUMN fault_disposal_revision.schema_version IS
    'YAML 契约版本，对应输出 yaml 的 schema_version 字段（如 1.0）';
COMMENT ON COLUMN fault_disposal_revision.config_type IS
    'YAML 配置类型，对应输出 yaml 的 config_type 字段（satellite_fault_disposal_flow）';
COMMENT ON COLUMN fault_disposal_revision.renderer_version IS
    'YAML / Markdown 渲染器版本，生成逻辑变更时必须升版，便于追溯历史产物';
COMMENT ON COLUMN fault_disposal_revision.fault_info_json IS
    '故障基础信息（FaultInfo）JSONB，对应输出 yaml 的 fault 段';
COMMENT ON COLUMN fault_disposal_revision.flow_tree_json IS
    '流程节点树（FlowNode[]：fault 根 + judge/command 子节点 + 各自条件树）JSONB，是唯一业务真相';
COMMENT ON COLUMN fault_disposal_revision.flow_checksum IS
    'flow_tree_json 归一化后的校验和（sha256），用于版本比对与 YAML 漂移检测';
COMMENT ON COLUMN fault_disposal_revision.yaml_text IS
    '发布时物化的 YAML 文本（下游系统消费契约）；草稿版本为 NULL，由前端实时生成预览';
COMMENT ON COLUMN fault_disposal_revision.yaml_checksum IS
    'yaml_text 的校验和；与 flow_checksum 同时存在时可验证文本产物是否仍与模型一致';
COMMENT ON COLUMN fault_disposal_revision.markdown_text IS
    '发布时物化的 Markdown 说明文本（预案文档用），可为空';
COMMENT ON COLUMN fault_disposal_revision.validation_result_json IS
    '发布前校验结果（错误列表 / 警告），校验通过时为 NULL 或 {valid:true}';
COMMENT ON COLUMN fault_disposal_revision.published_at IS
    '发布时间，仅 PUBLISHED 版本有值';

-- 跨表外键：disposal → revision（DEFERRABLE INITIALLY DEFERRED，
-- 便于同一事务内先插 fault_disposal 再插 fault_disposal_revision）
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_fault_disposal_current_revision'
    ) THEN
        ALTER TABLE fault_disposal
            ADD CONSTRAINT fk_fault_disposal_current_revision
            FOREIGN KEY (current_revision_id) REFERENCES fault_disposal_revision(id)
            DEFERRABLE INITIALLY DEFERRED;
    END IF;
END$$;

-- =====================================================================
-- 3. fault_disposal_param_ref：修订版本引用的遥测参数
-- =====================================================================
CREATE TABLE IF NOT EXISTS fault_disposal_param_ref (
    revision_id    BIGINT       NOT NULL REFERENCES fault_disposal_revision(id) ON DELETE CASCADE,
    usage_type     VARCHAR(16)  NOT NULL,
    node_key       VARCHAR(128) NOT NULL,
    parameter_code VARCHAR(128) NOT NULL,
    signal_path    VARCHAR(512),
    operator       VARCHAR(32)  NOT NULL,

    PRIMARY KEY (revision_id, usage_type, node_key, parameter_code),
    CONSTRAINT ck_fault_param_usage
        CHECK (usage_type IN ('JUDGE', 'MONITOR'))
);

CREATE INDEX IF NOT EXISTS idx_fault_param_ref_code
    ON fault_disposal_param_ref (parameter_code, revision_id);

CREATE INDEX IF NOT EXISTS idx_fault_param_ref_revision
    ON fault_disposal_param_ref (revision_id, usage_type);

COMMENT ON TABLE fault_disposal_param_ref IS
    '修订版本引用的遥测参数明细：支撑按参数数据范围做权限校验，以及「某参数被哪些故障流程引用」的反查，避免全表扫描 JSONB';
COMMENT ON COLUMN fault_disposal_param_ref.revision_id IS
    '所属修订版本，外键指向 fault_disposal_revision.id';
COMMENT ON COLUMN fault_disposal_param_ref.usage_type IS
    '参数用途：JUDGE=判读节点的判读条件，MONITOR=指令节点的遥测监视条件';
COMMENT ON COLUMN fault_disposal_param_ref.node_key IS
    '前端流程节点业务键（如 judge_1 / cmd_1，对应 flow_tree_json 中节点的 id）';
COMMENT ON COLUMN fault_disposal_param_ref.parameter_code IS
    '遥测参数编码，对应 b_param.para_code；是唯一权威引用键（执行与权限只依赖该字段）';
COMMENT ON COLUMN fault_disposal_param_ref.signal_path IS
    '参数展示路径快照（如 AD_模拟量遥测包/AD001_星务接口板工作电流）；仅作展示，参数改名后可能过期';
COMMENT ON COLUMN fault_disposal_param_ref.operator IS
    '条件算子（between / notBetween / gt / gte / lt / lte / eq / update / notUpdate）';
