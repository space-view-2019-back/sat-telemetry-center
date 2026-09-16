-- ============================================================
-- 卫星指令组 / 指令 表
-- 业务归属：卫星基础信息（interpretation 模块）
-- 本文件属于「标准功能迁移」，不带环境相关的唯一约束调整。
-- 注意：迁移按文件名升序执行，本文件须晚于 007_interpretation_init.sql。
-- ============================================================

-- 指令组表：唯一业务标识 (satellite_id, ins_group_code)
CREATE TABLE IF NOT EXISTS "public"."b_instruction_group" (
  "id"              int8          NOT NULL,
  "satellite_id"    int8          NOT NULL,
  "ins_group_name"  varchar(32)   NOT NULL,
  "ins_group_code"  varchar(32)   NOT NULL,
  "source"          int4          NOT NULL DEFAULT 0,
  "tags"            int4          NOT NULL DEFAULT 0,
  "create_at"       timestamptz(6) NOT NULL DEFAULT now(),
  "update_at"       timestamptz(6) NOT NULL DEFAULT now(),
  CONSTRAINT "b_instruction_group_pkey" PRIMARY KEY ("id")
);

CREATE UNIQUE INDEX IF NOT EXISTS "uk_instruction_group_satellite_code"
  ON "public"."b_instruction_group" ("satellite_id", "ins_group_code");

-- 指令表：唯一业务标识 (satellite_id, ins_group_id, ins_code)
CREATE TABLE IF NOT EXISTS "public"."b_instruction" (
  "id"             int8          NOT NULL,
  "satellite_id"   int8          NOT NULL,
  "ins_group_id"   int8          NOT NULL,
  "ins_name"       varchar(32)   NOT NULL,
  "ins_code"       varchar(32)   NOT NULL,
  "create_at"      timestamptz(6) NOT NULL DEFAULT now(),
  "update_at"      timestamptz(6) NOT NULL DEFAULT now(),
  CONSTRAINT "b_instruction_pkey" PRIMARY KEY ("id")
);

CREATE UNIQUE INDEX IF NOT EXISTS "uk_instruction_satellite_group_code"
  ON "public"."b_instruction" ("satellite_id", "ins_group_id", "ins_code");

-- 同步日志增加同步类型：
--   0 = 参数同步（遥测包 / 遥测参数）
--   1 = 指令同步（指令组 / 指令）
ALTER TABLE "public"."satellite_sync_logs"
  ADD COLUMN IF NOT EXISTS "sync_type" smallint NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS "idx_satellite_sync_logs_sync_type"
  ON "public"."satellite_sync_logs" ("sync_type");
