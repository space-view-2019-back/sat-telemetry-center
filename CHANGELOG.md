# 更新日志 (Changelog)

本项目所有重要变更均记录于此文件。格式参考 [Keep a Changelog](https://keepachangelog.com/)，版本号采用日期标记。

## [2026-10-09]

### 变更 (Changed)

- **判读取值改为「先判读、后写 Redis」**（原为写 Redis 后用快照判读）：
  - 数值判读一律使用本次遥测携带的值；`snapshot.Build` 新增 `TriggerValue`，触发参数的当前值取事件值，Redis 里的 `current`（上一帧）退为该参数的历史值。
  - Redis 写入移到判读完成之后，作为下一次判读的历史值。
  - 同一（卫星, 参数）的事件串行执行，保证「读历史 → 判读 → 写 Redis」严格有序；不同参数仍然并发。
- **趋势类 / 更新类判据改为真实的历史值比对**（原为占位实现，恒返回 true/false）：
  - `JudgeValue` 新增 `Previous*` 历史值字段，快照构建时一并填充。
  - `increasing` = 本次值 > 上一帧；`decreasing` = 本次值 < 上一帧；无历史值时返回 UNKNOWN（`HISTORY_VALUE_MISSING`）而非误判。
  - `update` = 相对上一帧发生变化（首帧视为已更新）；`skip_update` = 相对上一帧未变化。
  - P 槽（依赖参数历史值）语义统一为「上一帧」：触发参数取 Redis 的 `current`，其它参数取 `previous`。
- **判读结果明确标注具体原因**：
  - `loadedRule` 增加逐条件探针（叶子条件独立编译，规则加载时只编译一次）。
  - FAIL 时逐条件求值，输出「未满足的条件: xxx（实测 25）」，而非笼统的 `EXPRESSION_NOT_MATCHED`。
  - UNKNOWN 补充参数码；REQUIRE_ALL 预检失败补充原因文案。
  - 审计快照 `snapshot_json` 记录 `previousValue` / `previousExists`。

## [2026-10-08]

### 变更 (Changed)

- **遥测参数入库联动判读（`interpretation` + `judge`）**：`POST /api/v1/platform/telemetry/param/batch` 入库成功后改为两阶段驱动判读。
  - 同步阶段：先把本批最新遥测参数原子写入 Redis（`judge:param:{tenant}:{卫星}:{参数}`），失败不阻断入库响应但整批跳过判读。
  - 判读范围收敛：只有实时数据（`type=1`）写 Redis 最新值并参与判读，延时数据（`type=0`）只入 TDengine，不覆盖实时快照、不触发判读。
  - 判读粒度收敛：同一批内同一（卫星, 参数）的多个实时采样点全部写入 Redis 保持时序，但只对最后一个采样点判读一次，避免产出多条结论完全相同的记录。
  - 异步阶段：判定该卫星该参数是否命中规则缓存，未命中直接短路；命中才取规则判读条件涉及的全部依赖参数在 Redis 的最新值执行判读并写入 `judge_evaluation_result`。
  - RuleCache miss 时回源 PostgreSQL 并回填缓存，保证冷启动期同样产出判读结果。
  - `Sequence` 由批内下标改为接收时刻的严格单调递增序号（实时覆盖语义，不做采样时刻新旧比较）。
- **判读引擎 `judge`**
  - `engine.go`：拆分为 `SyncParamState` / `SyncParamStates`（写 Redis）与 `JudgeEvent`（命中判定 + 判读 + 入库），新增 `matchRuleCache` 命中判定与 `evaluateOne`；`HandleDataEvent` 保留为兼容入口。
  - `state/redis_store.go`：新增 `BatchUpdate`，用一条 pipeline 批量提交 Lua 更新，整批 1000 条从 N 次 RTT 压到 1 次。

### 变更 (Changed)

- 移除遥测判读的幂等去重：**每条实时遥测参数都写入 Redis 最新值并触发判读**，重复推送同一条遥测同样会再判一次。
  - `state/update_lua.go`：删除 `SET dedupKey NX` 环节与 `DUPLICATE` 返回值，只保留 STALE 时序保护。
  - `state/redis_store.go`：删除 `DedupKey` / `dedupTTL` / `Store.DedupTTL()`，`NewRedisStore` 不再接收 dedupTTL。
  - `interpretation/service.go`：`fireJudgeEvents` 不再用 `updated` 门控判读，删除 `pickLastPerParam`（批内不再按参数收敛到最后一点），`updated` 仅作日志统计。

### 修复 (Fixed)

- 修复同一规则重复判读：倒排索引是 `SADD` 语义（只加不减），规则每发布一次就多一个 revisionID，旧版本从不摘除，导致一条遥测在同一 `rule_id` 下产出多行 `judge_evaluation_result`。
  - `engine.go` 新增 `dedupByRule`：命中判定后按 `rule_id` 收敛到最新 revision（兜底，对历史脏索引同样有效）。
  - `outbox/dispatcher.go` 新增 `removeRevision`：`RULE_PUBLISHED` 事件带 `previousRevisionId`，发布新版本时把上一个已发布版本从索引摘除（根治，索引不再继续积累）。
- 修复批内多采样点整批不判读：`pickLastPerParam` 先在全部事件中挑最后一点、再判断该点是否写入生效，若最后一点被幂等挡下（`insertTime` 相同时 eventID 相同 → DUPLICATE），真正写入生效的那条也因"不是最后一点"被丢掉，表现为 `fired=0`。改为先剔除 `updated=false` 再挑最后一点。
- 修复参数状态采样时间读不到：`BatchGet` 读 `current_sample` / `previous_sample`，而 Lua 写入的是 `current_sample_time` / `previous_sample_time`，采样时间恒为 0。
- 修复遥测判读全链路静默：入库成功却没判读时没有任何日志，无法定位断在哪一环。
  - `fireJudgeEvents` 新增「遥测判读触发汇总」日志，按原因分类计数（`fired` / `skipRedisNotSynced` / `skipDuplicateOrStale` / `skipNotLastSample`），可二分定位是同步阶段问题还是命中判定问题。
  - `buildJudgeEvents` 新增延时数据（type≠1）过滤计数，被过滤时打印「延时遥测不参与判读」。
- 修复停用/启用规则对倒排索引无效：`Disable`/`Enable` 写的 outbox payload 只带 `ruleId`+`revisionId`，dispatcher 拿到空的 `current`/`previous` 后既删不掉也加不回索引，表现为「停用再启用后规则永不命中」。新增 `ruleIndexPayload` 补齐依赖参数与作用域。
- 异步判读改用后台 context（不再复用会被取消的 HTTP 请求 context），并加入并发上限、WaitGroup 追踪与 panic 日志，优雅关闭时等待收尾。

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
