# Agent 强制约定

本文件对 **任意 AI 编程助手**（Cursor / Copilot / Claude Code / Codex / Windsurf 等）生效。改后端接口时必须遵守。

## 后端 HTTP 接口 ↔ 本地调试页（强制同步）

仓库有本地接口可视化页，数据源是手维护目录，**不会**自动扫描后端路由。

| 项 | 路径 |
|----|------|
| 调试页 | `/dev/api-explorer` → `frontend/src/modules/dev/ApiExplorerPage.tsx` |
| 目录（必须改） | `frontend/src/modules/dev/apiCatalog.ts` |
| 类型 | `frontend/src/modules/dev/types.ts` |

### 触发条件（满足任一即必须同步）

- 在 `backend/internal/app/app.go` 的 `registerRoutes` 增删改挂载
- 任意模块 `Register` / `RegisterRoutes` / `RegisterProtected` / `RegisterPublic` / `RegisterAdmin` / `RegisterAuxRoutes`
- 新增、删除、改 path、改 method、改 query / path / body 参数

### 同一任务内必须做完

1. 改后端路由 / handler / DTO  
2. **立刻**改 `apiCatalog.ts` 对应条目（`id` 稳定唯一）  
3. 对齐：`method`、`path`（含 `/api/v1`）、`category`、`summary`、`auth`（`public` \| `jwt` \| `admin`）、`query`、`pathParams`、`body`、`contentType`  
4. 更新文件头「当前条目数」

未同步 `apiCatalog.ts` = **任务未完成**，不得声称接口已加好。

Cursor 侧另有规则：`.cursor/rules/dev-api-explorer.mdc`（内容与本节约一致）。
