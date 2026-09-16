-- 参数规则管理：移除 judge_rule.published_revision_id 列。
-- 改为每次仅用 current_revision_id 关联规则当前版本，
-- 规则最后的版本状态由 judge_rule.status 与所指向 revision 的 status 共同表达。
--
-- 迁移策略：
--   1) 将已发布规则的 current_revision_id 指向其发布版本（保证发布状态可被正确推导）；
--   2) 删除 published_revision_id 列及其索引。
--
-- 可重复执行（使用 IF EXISTS 幂等）。

-- 1) 发布中的规则：让其 current_revision_id 落到发布版本上
UPDATE judge_rule j
   SET current_revision_id = (
           SELECT r.id FROM judge_rule_revision r
            WHERE r.rule_id = j.id AND r.status = 'PUBLISHED'
            ORDER BY r.revision_no DESC LIMIT 1
       )
 WHERE j.status = 'PUBLISHED'
   AND j.published_revision_id IS NOT NULL
   AND j.current_revision_id IS DISTINCT FROM j.published_revision_id;

-- DISABLED 规则若仍有发布版本，也同样落位（便于还原）
UPDATE judge_rule j
   SET current_revision_id = (
           SELECT r.id FROM judge_rule_revision r
            WHERE r.rule_id = j.id AND r.status = 'PUBLISHED'
            ORDER BY r.revision_no DESC LIMIT 1
       )
 WHERE j.status = 'DISABLED'
   AND j.published_revision_id IS NOT NULL
   AND j.current_revision_id IS DISTINCT FROM j.published_revision_id;

-- 2) 删除列与索引
ALTER TABLE judge_rule DROP COLUMN IF EXISTS published_revision_id;

DROP INDEX IF EXISTS idx_judge_rule_published_revision;
