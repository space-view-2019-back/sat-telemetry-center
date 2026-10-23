-- 故障处置配置：fault_disposal 增加流程规模计数列
--
-- 背景：
--   列表页需要展示每条流程的「判读分支数 / 指令数」。这两个数字本可以从
--   fault_disposal_revision.flow_tree_json 现算，但列表属于高频查询，
--   每次解析整棵流程树（JSONB 可能数十 KB）代价过高。
--
-- 做法：
--   在保存 / 发布时由后端与 flow_tree_json **同一事务**写入冗余计数列。
--   同源同事务，不存在与流程树不一致的问题（相当于物化视图的轻量替代）。
--
-- 使用：
--   psql -h <host> -U postgres -d sat_telemetry_center -f migrations/017_fault_disposal_flow_count.sql
-- 可重复执行（ADD COLUMN IF NOT EXISTS / 幂等 DO 块）。

-- =====================================================================
-- 1. 新增计数列
-- =====================================================================
ALTER TABLE fault_disposal
    ADD COLUMN IF NOT EXISTS judge_count INTEGER NOT NULL DEFAULT 0;

ALTER TABLE fault_disposal
    ADD COLUMN IF NOT EXISTS command_count INTEGER NOT NULL DEFAULT 0;

-- =====================================================================
-- 2. 非负约束（幂等添加）
-- =====================================================================
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'ck_fault_disposal_judge_count'
    ) THEN
        ALTER TABLE fault_disposal
            ADD CONSTRAINT ck_fault_disposal_judge_count
            CHECK (judge_count >= 0);
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'ck_fault_disposal_command_count'
    ) THEN
        ALTER TABLE fault_disposal
            ADD CONSTRAINT ck_fault_disposal_command_count
            CHECK (command_count >= 0);
    END IF;
END$$;

-- =====================================================================
-- 3. 列注释
-- =====================================================================
COMMENT ON COLUMN fault_disposal.judge_count IS
    '当前版本的判读分支数（flow_tree_json 中 type=judge 的节点数）；保存/发布时与流程树同事务写入，供列表页展示';
COMMENT ON COLUMN fault_disposal.command_count IS
    '当前版本的指令配置数（flow_tree_json 中 type=command 的节点数）；保存/发布时与流程树同事务写入，供列表页展示';
