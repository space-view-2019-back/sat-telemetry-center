-- ============================================================
-- 遥测指令发送日志表（业务事务数据，落 PostgreSQL）
-- 业务归属：datacenter 模块 / 卫星数据接收 → 遥测指令发送数据
-- 表结构严格对齐 md/发送指令日志录入.md §11（ins_sengd_logs）
-- ============================================================

CREATE TABLE IF NOT EXISTS "public"."ins_sengd_logs" (
    "id" int8 NOT NULL,
    "satellite_id" int8 NOT NULL,
    "ins_id" int8 NOT NULL,
    "ins_code" varchar(32) COLLATE "pg_catalog"."default" NOT NULL,
    "ins_name" varchar(32) COLLATE "pg_catalog"."default" NOT NULL,
    "ref_water_id" varchar(32) COLLATE "pg_catalog"."default" NOT NULL,
    "send_user" varchar(10) COLLATE "pg_catalog"."default" NOT NULL,
    "send_time" timestamptz(6),
    "create_at" timestamptz(6) NOT NULL DEFAULT now(),
    CONSTRAINT "ins_sengd_logs_pkey" PRIMARY KEY ("id")
);
