// Package judge 提供判读中心（条件树 → Expr → 槽位执行）核心能力。
//
// 子包分工（与设计文档 md/Go宿主函数_Expr条件树判读引擎设计说明_PostgreSQL_NUMBER版.md §54 一致）：
//
//   - model:     事件 / 数值 / 结果 / 状态 数据结构
//   - rule:      条件树模型、校验、规范化、依赖提取、槽位分配、表达式生成、Expr 编译、Checksum
//   - exprhost:  Go 宿主函数注册与 UnknownError
//   - state:     Redis current/previous 状态 + Lua 原子更新
//   - snapshot:  JudgeEnv 构建（按槽位从 Redis 批量读）
//   - index:     Redis 倒排索引（参数编码 → published revisionID）
//   - cache:     RuleCache / ProgramCache（进程内 LRU）
//   - engine:    判读编排（SyncParamStates 写 Redis 最新值 → JudgeEvent 命中规则缓存后取依赖最新值 → 执行 → 结果入库）
//   - outbox:    PostgreSQL 事务 Outbox + 异步 Dispatcher（驱动索引/缓存更新）
//   - result:    判读结果写库 + 查询
//
// 数据源边界：
//   - PostgreSQL：judge_rule / judge_rule_revision / judge_rule_dependency / judge_rule_scope
//     / judge_rule_outbox / judge_evaluation_result（事务型元数据 + 审计）；
//   - Redis：参数状态 + 规则倒排索引；
//   - Expr Program：仅进程内缓存，不入库。
//
// 数据入口：
//   - 复用 interpretation.IngestParams 入库链路（POST /api/v1/platform/telemetry/param/batch）；
//   - 入库成功后由 interpretation 分两步驱动：
//     1) 同步：SyncParamStates 把本批最新遥测参数原子写入 Redis；
//     2) 异步：JudgeEvent 判定该卫星该参数是否命中规则缓存，命中才取依赖参数
//        最新值判读并把结果写入 judge_evaluation_result，未命中直接短路返回。
//     两步顺序不可颠倒，否则判读会读到上一拍的旧快照。
package judge
