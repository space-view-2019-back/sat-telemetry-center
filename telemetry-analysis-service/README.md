# 遥测数据智能分析服务

提供基于AI的卫星遥测数据异常检测、参数分类等高级分析功能。

## 项目结构

```
telemetry-analysis-service/
├── app/                              # 应用层
│   ├── main.py                       # FastAPI 入口
│   └── api/                          # API 路由层
│       ├── anomaly_detection.py      # 智能异常检测 API
│       └── param_classifier.py       # 参数分类 API
├── algorithms/                       # 算法层
│   ├── anomaly_detectors/            # 异常检测算法
│   │   ├── base.py                   # 基础定义（枚举、抽象基类）
│   │   ├── three_sigma.py            # 3-Sigma 检测器
│   │   ├── iqr.py                    # IQR 检测器
│   │   ├── mad.py                    # MAD 检测器
│   │   └── toolkit.py                # 算法工具包
│   ├── classifier.py                 # 参数分类器
│   └── selector.py                   # 智能算法选择器
├── infrastructure/                   # 基础设施层
│   └── config.py                     # 配置管理
├── models/                           # 数据模型
│   └── b_param.py                    # 参数模型
├── schemas/                          # DTO/Schema 层
│   ├── satellite_telemetry.py        # 卫星遥测 DTO
│   ├── b_param_data.py               # 遥测参数数据
│   ├── anomaly_detection.py          # 异常检测结果
│   ├── analysis_results.py           # 分析结果（健康状态/错误计数/时间类）
│   ├── prophet_prediction.py         # Prophet 预测结果
│   └── three_sigma_prediction.py     # 3-Sigma 结果
├── services/                         # 业务服务层
│   └── prophet_anomaly_detector.py   # Prophet 异常检测
├── utils/                            # 通用工具
├── tests/                            # 测试层
│   ├── test_param_classifier.py
│   └── test_smart_anomaly_detection.py
├── configs/                          # 配置文件
├── main.py                           # 启动入口
├── pyproject.toml
└── README.md
```

## 安装与运行

### 1. 安装 UV

如果您的系统中还未安装 `uv`，请执行以下命令进行安装：

```powershell
powershell -ExecutionPolicy ByPass -c "irm https://astral.sh/uv/install.ps1 | iex"
```

### 2. 激活虚拟环境

项目根目录下已包含 `.venv` 虚拟环境，请根据您的终端选择相应的命令激活：

- **Windows (PowerShell):**
  ```powershell
  .venv\Scripts\Activate.ps1
  ```
- **Windows (CMD):**
  ```cmd
  .venv\Scripts\activate.bat
  ```

### 3. 同步依赖

激活虚拟环境后，执行以下命令来安装项目所需的所有依赖：

```shell
uv sync
```

### 4. 运行程序

完成依赖安装后，可以通过以下命令启动应用：

```shell
uv run python main.py
```

或者，在您偏好的 IDE (如 VSCode, PyCharm) 中打开项目，并确保解释器已设置为项目根目录下的 `.venv` 环境。之后直接运行 `main.py` 文件即可。
