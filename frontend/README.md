# Frontend (UmiJS Max + Ant Design)

## 启动

```bash
npm install
npm run dev
```

默认开发地址：`http://localhost:8000`，后端代理到 `http://localhost:8001`，分析服务代理到 `http://localhost:8002`。

## 目录

- `src/layouts/`：布局
- `src/modules/`：业务模块（auth、home、user、ruleengine）
- `src/platform/`：平台层（store、request、services）
- `config/`：UmiJS 与 Vitest 配置

## Lint / Test

```bash
npm run lint
npm run test
```
