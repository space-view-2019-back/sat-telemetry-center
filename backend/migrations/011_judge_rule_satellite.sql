-- 判读中心：judge_rule 增加「目标卫星」维度
-- 与判读规则管理的新增/编辑流程对齐：
--   - 规则创建/编辑时，前端传入 satelliteCode；后端在 service 层查 b_satellite 拿到 satelliteId 写入本字段；
--   - 列表接口 LEFT JOIN b_satellite 把 satellite_code 透出，前端无需再查；
--   - 存量 judge_rule.satellite_id 默认为 NULL（不强制回填），列表展示 "-" 即可。
--
-- 使用：
--   psql -h 10.67.206.150 -U postgres -d sat_telemetry_center -f migrations/011_judge_rule_satellite.sql
-- 可重复执行（DDL 使用 IF NOT EXISTS / 幂等 ALTER）。

-- 1) 加列
ALTER TABLE judge_rule
    ADD COLUMN IF NOT EXISTS satellite_id BIGINT;

-- 2) 加索引（高频按 satellite_id 过滤 / LEFT JOIN）
CREATE INDEX IF NOT EXISTS idx_judge_rule_satellite_id
    ON judge_rule (satellite_id) WHERE satellite_id IS NOT NULL;

-- 3) 加外键约束（DEFERRABLE，与 revision 外键风格一致）
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_judge_rule_satellite'
    ) THEN
        ALTER TABLE judge_rule
            ADD CONSTRAINT fk_judge_rule_satellite
            FOREIGN KEY (satellite_id) REFERENCES b_satellite(id)
            DEFERRABLE INITIALLY DEFERRED;
    END IF;
END$$;

COMMENT ON COLUMN judge_rule.satellite_id IS
    '规则绑定的目标卫星；前端按 satelliteCode 选择，后端按 b_satellite.satellite_code 反查 id 后写入；可空，向后兼容存量规则';