-- =====================================================================
-- 优化 GET /api/v1/platform/satellites/:id/tree 接口
-- 背景：
--   原实现 service.GetSatelliteTree 用 1+N 次查询：1 次查 packages，再循环 N 次
--   对每个 package 调用 ListParamsByPackage。当某卫星下包/参数量很大时，
--   多次往返 PG 带来明显延迟；同时排序用 id ASC 而不是用户要求的 code 升序。
--
-- 优化：
--   repository.GetSatelliteTreeData 用单条 LEFT JOIN 同时拉出 packages 和 params，
--   排序键改为 package_code / para_code ASC。本迁移为该 SQL 加配套索引。
--
-- 设计：
--   - idx_package_satellite_id_code : 支持 WHERE satellite_id = $1 ORDER BY package_code
--   - idx_param_package_id_code     : 支持 LEFT JOIN ON package_id + 按 para_code 排序
--   两者均与已有 idx_package_satellite_id / idx_param_package_id 形成对比，
--   但覆盖了「按 code 排序」这一额外列，避免 PG 在内存里 Sort。
-- =====================================================================

CREATE INDEX IF NOT EXISTS idx_package_satellite_id_code
    ON b_package (satellite_id, package_code);

CREATE INDEX IF NOT EXISTS idx_param_package_id_code
    ON b_param (package_id, para_code);
