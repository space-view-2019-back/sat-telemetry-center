-- 故障处置配置：故障编号唯一约束改为「仅约束未删除行」
--
-- 问题现象：
--   列表里已经把流程删干净了，但用同一个故障编号新建仍然报
--   `pq: 重复键违反唯一约束 "uk_fault_disposal_no"`。
--
-- 原因：
--   删除走的是软删除（fault_disposal.status = 'DELETED'），记录始终留在表里，
--   而 uk_fault_disposal_no 是**物理唯一约束**，会把已删除记录的编号一并占用。
--
--   同时应用层存在前后不一致：查重与编号分配都带 `status <> 'DELETED'` 过滤
--   （见 repository.go 的 FindFlowByFaultNo / ListFaultNos），于是前置查重放行、
--   最终被数据库唯一约束拦下，错误直接冒到前端。
--
-- 做法：
--   把唯一约束换成**部分唯一索引**，只约束 status <> 'DELETED' 的行，
--   与应用层过滤条件对齐。已删除记录的编号因此可以被重新使用。
--
-- 注意事项：
--   1. 执行前表内 fault_no 在物理上仍是唯一的（旧约束一直生效），
--      因此创建部分唯一索引不会失败；
--   2. PostgreSQL 的部分唯一索引不能直接作为 ON CONFLICT 的 conflict target；
--      若将来需要「插入或忽略」，须写成
--      `ON CONFLICT (tenant_id, fault_no) WHERE status <> 'DELETED' DO ...`；
--   3. 若将来支持「恢复已删除流程」，需先校验该编号是否已被其它活跃流程占用。
--
-- 使用：
--   psql -h <host> -U postgres -d sat_telemetry_center -f migrations/018_fault_disposal_unique_active.sql
-- 可重复执行（DROP ... IF EXISTS / CREATE ... IF NOT EXISTS）。

-- =====================================================================
-- 1. 删除原唯一约束
-- =====================================================================
ALTER TABLE fault_disposal
    DROP CONSTRAINT IF EXISTS uk_fault_disposal_no;

-- =====================================================================
-- 2. 建立部分唯一索引（只约束未删除行）
-- =====================================================================
CREATE UNIQUE INDEX IF NOT EXISTS uk_fault_disposal_no
    ON fault_disposal (tenant_id, fault_no)
    WHERE status <> 'DELETED';

COMMENT ON INDEX uk_fault_disposal_no IS
    '故障编号唯一（仅约束未删除行）：软删除的流程释放编号，可被重新使用';
