# Backend (Go + Gin)

## 目录

- `cmd/`：程序入口
- `configs/`：YAML 配置（dev / test / prod）
- `migrations/`：PG SQL 迁移
- `internal/app/`：应用启动与路由装配
- `internal/platform/`：基础设施（config、db、redis、logger、tdengine）
- `internal/modules/`：业务模块（auth、user、ruleengine）
- `internal/shared/`：公共工具（response、errors）
- `scripts/`：建库脚本等运维脚本

## 多数据源

本服务使用两类数据源（通过 `internal/platform/db.DataSourceManager` 统一管理）：

| 名称 (`datasources.X`) | 驱动 | 用途 |
|------------------------|------|------|
| `primary` | PostgreSQL (`lib/pq`) | 基础业务库：用户、规则、字典、审计等 |
| `telemetry` | TDengine (REST `/rest/sql`) | 卫星遥测时序库：原始参数查询 |

Redis 仍为单例（`redis.*`），不参与多数据源。

`configs/dev.yaml` 中的默认连接：

```yaml
datasources:
  primary:
    host: 10.67.206.150
    port: 5432
    user: postgres
    password: postgres
    name: sat_telemetry_center
  telemetry:
    host: 10.67.206.150
    port: 6030
    user: root
    password: "SpaceView2019@TD"
    db: space_fusion_satellite
```

TDengine 客户端使用 REST 协议（零依赖、跨平台）。如需更高吞吐，可在
`internal/platform/tdengine` 内替换为 WebSocket 或 Native 驱动。

## 启动

```bash
# 创建数据库
go run scripts/create_db.go

# 应用迁移
psql -h 10.67.206.150 -U postgres -d sat_telemetry_center -f migrations/001_init.sql

# 启动（默认 dev 配置）
go run cmd/main.go
```

环境变量覆盖（优先级高于 YAML）：

- `APP_ENV`：dev / test / prod
- `APP_DATASOURCES_PRIMARY_HOST` 等
- `APP_DATASOURCES_TELEMETRY_URL` / `_USER` / `_PASSWORD` / `_DB`
- `APP_REDIS_HOST`、`APP_REDIS_PORT`、`APP_REDIS_PASSWORD`
- `APP_JWT_SECRET`
- `APP_AUTH_DINGTALK_APP_KEY` / `_APP_SECRET` / `_CORP_ID` / `_REDIRECT`

## 健康检查

```bash
curl http://localhost:8001/health
# {"code":0,"message":"ok","data":{"status":"ok","time":"...","datasources":["primary","telemetry"]}}
```

## 认证接口

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/v1/auth/login` | 账号密码登录，返回 JWT |
| POST | `/api/v1/auth/guest` | 游客登录，返回短期 JWT |
| GET  | `/api/v1/auth/dingtalk/url` | 返回钉钉扫码授权 URL（含 state，并写入 cookie） |
| POST | `/api/v1/auth/dingtalk/callback` | 浏览器收到 `code` 后调此接口，后端换 unionid 并签发 JWT；首次登录会在 `users` 表插入一条以 `ding_union_id` 关联的记录 |

钉钉配置使用 `app_key` / `app_secret` / `corp_id`（与开放平台控制台一致）。

## 规则引擎预览接口（多数据源联动示例）

```bash
curl "http://localhost:8001/api/v1/ruleengine/telemetry/preview?rule_id=r1&param=voltage&start=2026-07-30T00:00:00Z&end=2026-07-30T01:00:00Z&limit=200"
```

按 `rule_id` 读取规则 → 从 TDengine 拉取时序样本 → 调用执行器返回判定结果。
