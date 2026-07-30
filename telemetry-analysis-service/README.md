# Telemetry Analysis Service (FastAPI)

卫星遥测异常检测分析服务。当前提供 3-Sigma、IQR、MAD 算法，Prophet 作为可选依赖。

## 启动

```bash
# 安装基础依赖
uv sync

# 启动（默认 0.0.0.0:8002，启用热重载）
uv run uvicorn main:app --reload --host 0.0.0.0 --port 8002
```

如需 Prophet：

```bash
uv sync --extra ml
```

## 接口

- `GET /analyze/health`：健康检查
- `POST /analyze/api/v1/classify`：参数类型分类
- `POST /analyze/api/v1/detect`：异常检测

## 测试

```bash
uv run pytest
```
