# 更新日志 (Changelog)

本项目所有重要变更均记录于此文件。格式参考 [Keep a Changelog](https://keepachangelog.com/)，版本号采用日期标记。

## [2026-09-16]

### 新增 (Added)

- **后端数据中心模块 `datacenter`**
  - `dto.go`：帧数据 / 包数据 / 参数数据 / 指令下发的 DTO 定义。
  - `handler.go`：HTTP 接口（遥测查询、指令下发、mock 数据注入）。
  - `service.go`：业务编排（时间范围分页查询、指令发送状态机）。
  - `tdengine_repo.go`：TDengine 时序数据仓储（严格携带起止时间范围查询）。
  - `package.go`：模块装配与路由注册。
- **前端数据中心模块 `datacenter`**
  - `FrameDataListPage.tsx` / `PackageDataListPage.tsx` / `ParamDataListPage.tsx`：遥测数据列表页。
  - `InstructionSendPage.tsx` / `MockInstructionSendModal.tsx`：指令下发与 mock 发送。
  - `HexView.tsx` / `SearchBar.tsx` / `formatBeijing.ts` / `tableHelpers.ts`：通用组件与工具。
  - `platform/services/datacenter.ts`：数据中心前端服务。
- **前端评估/判读模块**：新增 `interpretation`、`judge` 模块及对应 service（`interpretation.ts`、`judge.ts`、`judgeRule.ts`）。
- **数据库迁移**
  - `013_instruction_and_sync_type.sql`：指令组 / 指令表 + 同步日志 `sync_type` 字段。
  - `014_instruction_send_log.sql`：指令发送日志表。
- **遥测分析服务 (`telemetry-analysis-service`)**
  - `algorithms/anomaly_detectors/`：异常检测算法包（重构旧单文件实现）。
  - `algorithms/classifier.py` / `selector.py`：参数分类与算法选择器。
  - `app/api/anomaly_detection.py` / `app/api/param_classifier.py`：新版 FastAPI 接口。
  - `models/` `schemas/` `services/` `infrastructure/` `utils/`：分层目录结构。
  - `generate_api_doc.py` 及 API 文档生成。
- **脚本**：`scripts/inspect_basicfields.py`、`scripts/patch_basicfields.py`（基础字段检查与修复）。
- **文档**：`md/` 下补充数据库设计、TDengine 查询 API、参数分类等说明文档。

### 变更 (Changed)

- **认证模块 `auth`**
  - `dingtalk.go`：钉钉客户端与登录流程重构（部门/用户接口、token 缓存）。
  - `handler.go` / `service.go` / `repository.go` / `model.go`：新增接口与仓储逻辑，引入雪花 ID 生成。
  - `auth.go`：认证装配调整。
- **用户模块 `user`**：`dto.go` / `repository.go` / `service.go` / `user.go` 调整，强化数据范围权限与部门关联。
- **钉钉同步模块 `dingtalk_sync`**：`dto.go` / `repository.go` / `scheduler.go` / `service.go` 同步调度与仓储增强。
- **基础设施**
  - `platform/config/config.go`：配置结构扩展。
  - `platform/redisx/redis.go` / `platform/tdengine/client.go`：客户端与连接调整。
  - `internal/app/app.go`：模块装配与生命周期（含迁移、调度器）重构。
- **前端**
  - `app.tsx` 取代 `app.ts`；`layouts/BasicLayout` 大幅重构。
  - `modules/auth/Login.tsx`：登录页重构（支持钉钉登录、验证码）。
  - `modules/user/UserList.tsx`、`modules/dingtalk-sync/DepartmentListPage.tsx`：页面增强。
  - `access.ts` / `typings.d.ts` / `platform/request/index.ts` / `platform/services/*`：权限、类型与服务层调整。
  - `config/config.ts`、`package.json` / `package-lock.json`：依赖与构建配置更新。
- **遥测分析服务**：`pyproject.toml`、`README.md`、`main.py` 及 `__init__.py` 重构为新的分层结构。
- **配置文件**：`backend/configs/{dev,test,prod}.yaml` 配置项更新。
- **开发规范**：`.codebuddy/rules/05-postgresql-migration.mdc`、`06-frontend-antdpro-spec.mdc` 规则补充。

### 删除 (Removed)

- **遥测分析服务旧实现**：`algorithms/iqr.py`、`mad.py`、`prophet_detect.py`、`three_sigma.py` 及对应测试 `tests/test_iqr.py`、`test_mad.py`、`test_three_sigma.py`、`test_classifier.py`，统一迁移至 `anomaly_detectors/` 与 `classifier.py`。
- 前端旧入口 `src/app.ts`（由 `src/app.tsx` 取代）。
