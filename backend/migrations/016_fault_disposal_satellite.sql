-- 故障处置配置：fault_disposal 补充「目标卫星」归属
--
-- 背景：
--   判读条件中的遥测参数来自 b_param，而 b_param 通过 satellite_id 组织
--   （卫星 → 遥测包 b_package → 遥测参数 b_param）。因此故障处置流程必须先绑定目标卫星，
--   前端才能加载该卫星的可选参数目录，供判读节点 / 指令遥测监视节点的条件树选择。
--
-- 与 011_judge_rule_satellite.sql 的做法完全一致：
--   - 只新增可空的 satellite_id 外键列 + 部分索引，向后兼容存量数据；
--   - satellite_code 已在 015_fault_disposal_init.sql 中定义，本文件只补充注释说明其用途。
--
-- 唯一键说明：
--   仍保留 UNIQUE (tenant_id, fault_no)，未改成 (tenant_id, satellite_id, fault_no)。
--   原因：satellite_id 可空，而 PostgreSQL 的唯一约束把 NULL 视为互不相等，
--   带上可空列反而会失去约束力。待存量数据全部绑定卫星（列改 NOT NULL）后再迁移。
--
-- 使用：
--   psql -h <host> -U postgres -d sat_telemetry_center -f migrations/016_fault_disposal_satellite.sql
-- 可重复执行（ADD COLUMN IF NOT EXISTS / 幂等 ALTER）。

-- =====================================================================
-- 1. 新增 satellite_id 列
-- =====================================================================
ALTER TABLE fault_disposal
    ADD COLUMN IF NOT EXISTS satellite_id BIGINT;

-- =====================================================================
-- 2. 部分索引（仅对已绑定卫星的行建索引）
-- =====================================================================
CREATE INDEX IF NOT EXISTS idx_fault_disposal_satellite_id
    ON fault_disposal (satellite_id) WHERE satellite_id IS NOT NULL;

-- =====================================================================
-- 3. 外键（DEFERRABLE INITIALLY DEFERRED，与 009 / 011 保持一致）
-- =====================================================================
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_fault_disposal_satellite'
    ) THEN
        ALTER TABLE fault_disposal
            ADD CONSTRAINT fk_fault_disposal_satellite
            FOREIGN KEY (satellite_id) REFERENCES b_satellite(id)
            DEFERRABLE INITIALLY DEFERRED;
    END IF;
END$$;

-- =====================================================================
-- 4. 列注释
-- =====================================================================
COMMENT ON COLUMN fault_disposal.satellite_id IS
    '目标卫星主键，外键指向 b_satellite.id；后端按 satellite_code 反查写入，可空（存量数据未绑定）';
COMMENT ON COLUMN fault_disposal.satellite_code IS
    '目标卫星业务编码，对应 b_satellite.satellite_code；决定判读条件可选的遥测参数目录（b_param 按 satellite_id 组织）';
