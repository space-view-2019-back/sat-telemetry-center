# 部门管理与钉钉同步日志 设计规格

> 模块路径
> - 后端：`backend/internal/modules/dingtalk_sync/`
> - 前端：`frontend/src/modules/dingtalk-sync/`
> - 迁移：`backend/migrations/003_create_departments_and_sync_tables.sql`

---

## 1. 背景与目标

当前仓库仅提供钉钉扫码登录与按手机号回查的最小能力，缺少：

- 部门数据模型与只读视图；
- 用户—部门的多对多关系；
- 部门、用户、完整三种同步类型的执行日志与统计；
- 定时同步、手动触发、任务互斥、运行状态；
- 管理员专属的前端页面（部门管理、同步日志）。

本规格定义一套可独立交付的子项目，覆盖后端领域模块、定时调度、前后端页面和测试。

## 2. 范围

### 2.1 在范围内

- 新增 `dingtalk_sync` 前后端业务模块。
- 新增 3 张表 + 1 个用户表字段 + 1 个迁移文件。
- 新增 6 个 HTTP 接口，全部要求管理员权限。
- 新增 `robfig/cron/v3` 调度器与 PostgreSQL advisory lock。
- 现有 `/api/v1/users/sync-org` 转为兼容入口，保留并委托新完整同步服务。
- 前端新增部门管理、同步日志两个页面。
- 后端单测与前端关键组件单测。

### 2.2 不在范围

- 撤销/重做同步、断点续跑。
- 钉钉侧工号、岗位、汇报关系、跨企业账号。
- 用户中心/游客中心入口（保留为后续版本）。
- 复杂权限模型与角色扩展。
- TDengine 写入同步结果；日志只入 PG。
- 部门手动创建/编辑/删除。

## 3. 业务规则

1. 部门数据完全由同步任务驱动，只读视图，无写接口。
2. 每个钉钉部门在系统中唯一：`departments(ding_dept_id)` 唯一约束。
3. 部门软停用：`status=0` 保留；恢复同步时自动重新激活。
4. 层级继承：`level = parent.level + 1`；父级缺失或父级 = 自身（钉钉根节点）时退化为 `level=1`、`parent_id=NULL`。
5. 用户—部门关系每个同步周期先清后建，事务内完成。
6. 自动创建缺失用户：手机号作为用户名，密码随机 12 位且仅存 bcrypt 哈希，角色默认 `user`。
7. 同步任务并发互斥：PostgreSQL advisory lock `pg_try_advisory_lock(7411)`。
8. 局部失败不中断任务，最终状态为 `success`，通过 `failed_*` 字段展示；顶层失败才记 `failed`。
9. 离职停用仅在用户同步段成功完成后执行；只停用本批次未在钉钉出现的活跃用户；同步失败不执行停用。
10. 崩溃遗留 `running` 日志：调度器/手动触发开始时把超过 30 分钟仍处于 `running` 的旧日志标记为 `failed`。

## 4. 数据模型

### 4.1 `departments`

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | `BIGSERIAL PK` | 内部主键 |
| `ding_dept_id` | `BIGINT NOT NULL` | 钉钉部门 ID |
| `name` | `VARCHAR(255) NOT NULL` | 部门名称 |
| `parent_ding_dept_id` | `BIGINT NOT NULL DEFAULT 0` | 钉钉父级 ID，0 = 根 |
| `parent_id` | `BIGINT NULL` | 系统内部父级外键 |
| `level` | `INT NOT NULL DEFAULT 1` | 层级 |
| `order_num` | `INT NOT NULL DEFAULT 0` | 同级排序 |
| `status` | `SMALLINT NOT NULL DEFAULT 1` | 1 正常 / 0 停用 |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | |
| `deleted_at` | `TIMESTAMPTZ NULL` | 软删除 |

约束：`UNIQUE (ding_dept_id)`；外键 `parent_id` → `departments(id) ON DELETE SET NULL`；索引 `(parent_id)`。

### 4.2 `user_departments`

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | `BIGSERIAL PK` | |
| `user_id` | `BIGINT NOT NULL` | 外键 → `users(id) ON DELETE CASCADE` |
| `department_id` | `BIGINT NOT NULL` | 外键 → `departments(id) ON DELETE CASCADE` |
| `is_leader` | `BOOLEAN NOT NULL DEFAULT FALSE` | 保留字段 |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | |

约束：`UNIQUE (user_id, department_id)`；索引 `(user_id)`、`(department_id)`。

### 4.3 `dingtalk_sync_logs`

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | `BIGSERIAL PK` | |
| `sync_type` | `VARCHAR(16) NOT NULL` | `department` / `user` / `full` |
| `status` | `VARCHAR(16) NOT NULL` | `running` / `success` / `failed` |
| `start_at` | `TIMESTAMPTZ NOT NULL` | |
| `end_at` | `TIMESTAMPTZ NULL` | |
| `total_departments` | `INT NOT NULL DEFAULT 0` | |
| `synced_departments` | `INT NOT NULL DEFAULT 0` | |
| `failed_departments` | `INT NOT NULL DEFAULT 0` | |
| `total_users` | `INT NOT NULL DEFAULT 0` | |
| `synced_users` | `INT NOT NULL DEFAULT 0` | |
| `failed_users` | `INT NOT NULL DEFAULT 0` | |
| `deactivated_users` | `INT NOT NULL DEFAULT 0` | |
| `error_message` | `TEXT` | |
| `details` | `JSONB NOT NULL DEFAULT '{}'::jsonb` | 预留扩展 |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | |

约束：`CHECK (sync_type IN ('department','user','full'))`；`CHECK (status IN ('running','success','failed'))`；索引 `(status, created_at DESC)`、`(sync_type, created_at DESC)`。

### 4.4 `users.last_sync_time`

`ALTER TABLE users ADD COLUMN last_sync_time TIMESTAMPTZ NULL;`，仅作为本批次是否停用的依据（不再依赖 2 天未同步规则）。

## 5. API 设计

全部位于 `/api/v1/dingtalk-sync/*`，受 JWT + `RequireRole("admin")` 保护。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/dingtalk-sync/departments` | 部门扁平列表（前端构建树） |
| `GET` | `/dingtalk-sync/users/:id/departments` | 用户所属部门 |
| `GET` | `/dingtalk-sync/logs` | 日志分页 |
| `GET` | `/dingtalk-sync/status` | 运行状态与最近一次成功日志 |
| `POST` | `/dingtalk-sync/trigger` | 手动完整同步（互斥） |
| `POST` | `/dingtalk-sync/deactivate-inactive` | 仅执行离职停用（不拉取钉钉） |

请求参数：
- `GET /logs?sync_type&status&page&page_size`：`sync_type` ∈ {`department`,`user`,`full`}，`status` ∈ {`running`,`success`,`failed`}，`page ≥ 1`，`1 ≤ page_size ≤ 100`，缺省 `page=1, page_size=20`。
- `GET /departments` 缺省仅返回 `status=1`；可选 `include_inactive=true` 包含停用。

响应时间：DB `TIMESTAMPTZ` 直接序列化为 RFC3339 字符串，零时区歧义。

## 6. 同步流程

### 6.1 任务互斥

```go
// pg_try_advisory_lock 返回 false 时返回 409 任务正在运行
const syncLockKey int64 = 7411
```

调度器和手动触发共用同一锁。

### 6.2 完整同步步骤

1. 启动：尝试 `pg_try_advisory_lock`；失败返回 409；成功创建 `running` 日志。
2. **拉取部门**：调用 `/topapi/v2/department/listsub` 获取根部门及子部门；多轮 `listsub` 拼接得到完整树；upsert 到 `departments`，维护 `parent_id` / `level` / `order_num`。
3. **停用部门**：将本轮未命中的 `status=1` 部门置为 `0`。
4. **拉取用户**：按每个系统部门 `ding_dept_id` 调用 `/topapi/v2/user/listbypage` 分页拉取（每页 ≤ 100），用 `processedUsers` 集合去重。命中手机号时复用本系统用户。
5. **upsert 用户**：手机号匹配 → 更新 `ding_id`/`avatar`/`real_name`；未匹配 → 自动创建（随机密码 + bcrypt）。
6. **重建关系**：事务内先 `DELETE FROM user_departments WHERE user_id = ?`，再 `INSERT` 钉钉返回的部门列表。
7. **离职停用**：将 `status=1 AND role != 'guest' AND id NOT IN (本批次处理的活跃用户ID)` 的用户置为 `status=0`，并 `BumpTokenVersion` 吊销其会话。
8. **收尾**：日志更新为 `success`，写入结束时间与统计；任何顶层异常写 `failed` + `error_message`，保留已累计统计。
9. **释放锁**：函数返回前 `pg_advisory_unlock`；进程崩溃依赖 PG 会话终止自动释放。

### 6.3 部门同步

仅步骤 2-3；写 `sync_type='department'` 日志。

### 6.4 用户同步

复用部门表，步骤 4-6；写 `sync_type='user'` 日志；不执行步骤 7 离职停用。

### 6.5 离职处理

直接执行步骤 7，使用最近一次 `success` 日志的 `synced_users` 集合做差集；如果没有任何成功日志，返回 0 并提示。

## 7. 钉钉客户端扩展

在 `auth/dingtalk.go` 中追加：
- `ListDepartments(ctx)` → `[]DingDept`（递归 `listsub` 拉取所有子部门 ID 与父 ID、order）。
- `ListSubDepartments(ctx, parentDingID, lang)` → `[]DingDept`。
- `ListDeptUsers(ctx, dingDeptID, cursor, size)` → `[]DingUser, nextCursor, hasMore`。
- `GetUserDetail(ctx, dingUserID)` → `*DingUser`（获取手机号）。
- `accessToken` 在客户端内做内存缓存（带 60 秒提前续期），避免每个用户都请求一次。

新增错误码归一化：`ErrDingTalkDeptNotFound` / `ErrDingTalkRateLimited`，在 `model.go` 增加对应 `var`。

## 8. 调度器

新增 `internal/modules/dingtalk_sync/scheduler.go`：
- 使用 `github.com/robfig/cron/v3`。
- 表达式：`0 */2 * * *`（每 2 小时整点）。
- 启动：`app.Run()` 中创建并 `Start()`，进程退出时 `Stop(ctx)`。
- 重复触发检测：调度任务和手动触发共用 `Service.Trigger()`，内部用 `pg_try_advisory_lock` 互斥。

## 9. 前端设计

### 9.1 路由与菜单

- `/departments` → `DepartmentListPage`（仅 `canAdmin`）。
- `/sync-logs` → `SyncLogListPage`（仅 `canAdmin`）。

`access.ts` 追加 `canAdmin` 已存在；新增 `canManageDepartments` 别名指向 `canAdmin`。

`layouts/BasicLayout/index.tsx` 菜单增加 `部门管理` / `同步日志` 两条。

### 9.2 部门管理页

- `ProTable` + `expandable` 树形。
- 数据源：`GET /dingtalk-sync/departments`。
- 树形构建：扁平 → 根 `parent_id == null` → 同层 `order_num asc`。
- 工具栏：
  - 状态徽标（`Spin` 或最后同步时间）。
  - `同步组织架构` 按钮：`Modal.confirm` 二次确认 → 调用 `/trigger`。
  - 冲突：捕获 409 提示「同步任务正在运行中」。

### 9.3 同步日志页

- `ProTable`，分页默认 20。
- 列：ID、同步类型、状态徽标、部门统计、用户统计、错误信息（ellipsis + Tooltip）、开始/结束时间、耗时。
- 筛选：`sync_type`、`status`。
- 状态颜色：运行中蓝色，成功绿色，失败红色；`failed_* > 0` 红色，`deactivated_users > 0` 橙色。

### 9.4 用户管理页改造

- 现有 `同步组织架构` 按钮：切换为调用 `/dingtalk-sync/trigger`，并增加 `Modal.confirm` 二次确认。
- 删除旧的 `syncOrg` service（保留导出但标记为 deprecated）；后续版本移除。

### 9.5 共享

- 新建 `frontend/src/platform/services/dingtalk-sync.ts` 封装所有 `/api/v1/dingtalk-sync/*` 调用。
- `typings.d.ts` 新增 `Department`、`SyncLog`、`SyncLogListItem`、`SyncStatus` 等类型。

## 10. 错误处理

| 场景 | 行为 |
| --- | --- |
| 任务已在运行 | 返回 409 + 中文「同步任务正在运行中」 |
| 钉钉接口失败 | 顶层 `error_message`；统计字段保留已累计值 |
| 部门拉取成功但用户失败 | 用户字段递增，整体仍 `success` |
| 用户无手机号 | 计入 `failed_users`，不创建账号 |
| 钉钉中存在但系统不存在 | 自动创建普通用户（手机号作用户名，bcrypt 哈希） |
| 钉钉用户在多个部门 | `processedUsers` 集合保证只处理一次；部门关系按钉钉 `dept_id_list` 重建 |
| 旧 `running` 超过 30 分钟 | 任务启动时一次性标记为 `failed` 并清空 `running` |
| 非管理员调用 | 后端 403，前端不展示入口 |

## 11. 测试策略

### 11.1 后端单测

- `repository`：`departments` upsert、停用、激活、`user_departments` 唯一约束重建、日志分页过滤、状态机推进。
- `dingtalk_sync/service`：根部门识别、父级缺失降级、跨部门去重、自动创建用户、事务重建、advisory lock 互斥、运行中 409。
- `dingtalk_sync/handler`：参数校验（`page_size` 越界、非法 `sync_type`/`status`）、权限拒绝 403、任务运行中 409、正常路径。

### 11.2 前端单测（vitest）

- 树形构建工具：扁平数组 → 树，验证排序与默认展开。
- 日志页：耗时计算 `end - start` 边界。
- 工具方法：`formatStatus`、`formatDuration`。

### 11.3 验证清单

- `go test ./...` 全绿。
- `npm run test` 全绿。
- `npm run lint` 通过。
- 关键页面手测：管理员账号可触发同步、看到日志；非管理员 403。

## 12. 迁移与回滚

迁移：`backend/migrations/003_create_departments_and_sync_tables.sql`，幂等 `IF NOT EXISTS`，可重复执行。

回滚：

```sql
DROP TABLE IF EXISTS dingtalk_sync_logs;
DROP TABLE IF EXISTS user_departments;
DROP TABLE IF EXISTS departments;
ALTER TABLE users DROP COLUMN IF EXISTS last_sync_time;
```

模块代码独立可移除：删除 `internal/modules/dingtalk_sync`、`frontend/src/modules/dingtalk-sync` 及路由/菜单配置即可。

## 13. 关键文件清单

### 后端新增

- `backend/migrations/003_create_departments_and_sync_tables.sql`
- `backend/internal/modules/dingtalk_sync/model.go` — Model
- `backend/internal/modules/dingtalk_sync/dto.go` — DTO
- `backend/internal/modules/dingtalk_sync/repository.go` — 仓储
- `backend/internal/modules/dingtalk_sync/service.go` — 业务
- `backend/internal/modules/dingtalk_sync/handler.go` — HTTP
- `backend/internal/modules/dingtalk_sync/scheduler.go` — 调度
- `backend/internal/modules/dingtalk_sync/deps.go` — DI
- `backend/internal/modules/dingtalk_sync/service_test.go`
- `backend/internal/modules/dingtalk_sync/repository_test.go`
- `backend/internal/modules/dingtalk_sync/handler_test.go`

### 后端修改

- `backend/internal/modules/auth/dingtalk.go` — 增加部门/部门用户接口与 token 缓存
- `backend/internal/modules/auth/model.go` — 新增错误
- `backend/internal/app/app.go` — 装配新模块与调度器
- `backend/internal/modules/user/service.go` — 旧的 `SyncOrg` 委托到新服务
- `backend/go.mod` — 新增 `robfig/cron/v3`

### 前端新增

- `frontend/src/modules/dingtalk-sync/DepartmentListPage.tsx`
- `frontend/src/modules/dingtalk-sync/SyncLogListPage.tsx`
- `frontend/src/modules/dingtalk-sync/tree.ts`
- `frontend/src/modules/dingtalk-sync/tree.test.ts`
- `frontend/src/platform/services/dingtalk-sync.ts`

### 前端修改

- `frontend/config/config.ts` — 路由
- `frontend/src/access.ts` — 权限点
- `frontend/src/layouts/BasicLayout/index.tsx` — 菜单
- `frontend/src/typings.d.ts` — 类型
- `frontend/src/modules/user/UserList.tsx` — 切到新触发接口
- `frontend/src/platform/services/user.ts` — 标记旧接口
