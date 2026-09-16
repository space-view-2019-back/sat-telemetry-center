-- 判读中心：TDengine 时序数据超级表
-- 三类遥测超级表：t_frame_data / t_package_data / t_param_data
-- 子表命名规则见 /docs/数据判读中心统一接入接口设计.md
-- 使用：
--   taos -h 10.67.206.150 -P 6041 -u root -p <pwd> -f migrations/008_interpretation_tdengine.sql

-- =====================================================================
-- 数据库沿用 td_init.sql 已有的 space_fusion_satellite
-- =====================================================================

-- 1. 卫星帧数据超级表
CREATE STABLE IF NOT EXISTS space_fusion_satellite.t_frame_data (
    insert_time    TIMESTAMP,
    data           BINARY(1600),
    seq            INT,
    satellite_time TIMESTAMP
) TAGS (
    satellite_id BIGINT
)
KEEP 7d;

-- 2. 遥测包数据超级表
CREATE STABLE IF NOT EXISTS space_fusion_satellite.t_package_data (
    insert_time    TIMESTAMP,
    data           BINARY(500),
    satellite_time TIMESTAMP
) TAGS (
    package_id BIGINT,
    type       TINYINT
)
KEEP 7d;

-- 3. 遥测参数数据超级表
CREATE STABLE IF NOT EXISTS space_fusion_satellite.t_param_data (
    insert_time    TIMESTAMP,
    data           DOUBLE,
    satellite_time TIMESTAMP
) TAGS (
    param_id BIGINT,
    type     TINYINT
)
KEEP 7d;
