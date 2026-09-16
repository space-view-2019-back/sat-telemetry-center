-- TDengine 3.x 卫星遥测数据库初始化脚本
-- 与后端 internal/modules/ruleengine/telemetry/repo.go 的查询模式保持一致
-- （SELECT ts, <param> FROM <table> WHERE ts BETWEEN ? ORDER BY ts LIMIT ?）
-- 使用方式：
--   1) 直接通过 taos CLI:   taos -h 10.67.206.150 -P 6041 -u root -p <pwd> -f migrations/td_init.sql
--   2) 或 REST:             curl -u root:<pwd> -X POST "http://10.67.206.150:6041/rest/sql" -H "Content-Type: text/plain" --data-binary @migrations/td_init.sql
-- 注意：本脚本所有语句均使用 IF NOT EXISTS，可安全重复执行。

-- ============= 1. 数据库 =============
-- 说明：若已存在 space_fusion_satellite 且配置满足需求，CREATE DATABASE IF NOT EXISTS 不会变更既有参数。
-- 如需调整保留时长/副本等，请改用 ALTER DATABASE（见 tdengine-spec）。
CREATE DATABASE IF NOT EXISTS space_fusion_satellite
    VGROUPS 4
    PRECISION 'ms'
    REPLICA 1
    BUFFER 64
    CACHEMODEL 'last_value'
    CACHESIZE 16
    DURATION 10
    KEEP 30
    WAL_LEVEL 1
    WAL_FSYNC_PERIOD 3000
    SINGLE_STABLE 0;

-- ============= 2. 超级表（遥测样本）=============
-- 设计要点：
--   * 第一列必须是 TIMESTAMP（后端 repo.go 强依赖 ts 列）
--   * value 列用 DOUBLE，覆盖所有数值型遥测
--   * TAGS 仅保留 satellite_id；后续若需要按载荷/参数分组，可 ALTER STABLE ADD TAG
--   * 命名规范：参数名（"voltage"/"current"等）作为子表的"列名"使用，
--     每个卫星一张子表，子表名形如：t_<satellite_id>_<param>
CREATE STABLE IF NOT EXISTS space_fusion_satellite.telemetry_samples (
    ts           TIMESTAMP,
    sample_value DOUBLE
) TAGS (
    satellite_id VARCHAR(64),
    param        VARCHAR(64)
);

-- ============= 3. 示例子表（可选，按需执行）=============
-- 子表名规范：t_<satellite_id>_<param>
-- 仅用于功能验证 / 单测，正式数据由采集端按此模式写入。
CREATE TABLE IF NOT EXISTS space_fusion_satellite.t_demo_001_voltage
    USING space_fusion_satellite.telemetry_samples
    TAGS ('demo-001', 'voltage');

CREATE TABLE IF NOT EXISTS space_fusion_satellite.t_demo_001_current
    USING space_fusion_satellite.telemetry_samples
    TAGS ('demo-001', 'current');

-- ============= 4. 验证 =============
-- 执行后可用以下命令核对：
--   SHOW DATABASES;
--   SHOW STABLES;
--   SELECT * FROM space_fusion_satellite.t_demo_001_voltage LIMIT 10;
