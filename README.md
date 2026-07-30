# Sat Telemetry Eval

> 前后端分离的卫星遥测数据评估平台，核心为动态规则引擎。

详细设计与功能说明见 [`项目介绍.md`](./项目介绍.md)。

## 目录

| 目录 | 说明 |
|------|------|
| `backend/` | Go + Gin 后端服务 |
| `frontend/` | UmiJS Max + Ant Design 前端 |
| `telemetry-analysis-service/` | Python FastAPI 异常检测服务 |
| `docs/` | 设计文档与计划 |
| `md/` | 算法设计文档 |
| `scripts/` | 通用脚本（建库、启动辅助） |

## 快速开始

```bash
# 1. 创建数据库
python scripts/create_db.py
# 或
go run scripts/create_db.go

# 2. 启动后端（端口 8001）
cd backend
go run cmd/main.go

# 3. 启动前端（端口 8000）
cd frontend
npm install
npm run dev

# 4. 启动遥测分析服务（端口 8002）
cd telemetry-analysis-service
uv run uvicorn main:app --reload --host 0.0.0.0 --port 8002
```

## 环境要求

- Go 1.26+
- Node.js 18+
- Python 3.11+（推荐使用 [uv](https://github.com/astral-sh/uv)）
- PostgreSQL 14+
- Redis 6+
- TDengine 3.3.6.0
