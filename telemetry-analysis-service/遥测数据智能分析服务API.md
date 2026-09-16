# 遥测数据智能分析服务

**版本**: `1.0.0`  
**Base URL**: `http://127.0.0.1:8002`  
**OpenAPI**: `/openapi.json` · **Swagger UI**: `/docs` · **ReDoc**: `/redoc`

> 提供基于AI的卫星遥测数据异常检测、参数分类等高级分析功能。

## 接口总览

| 分组 | 方法 | 路径 | 简介 |
| --- | --- | --- | --- |
| 参数分类 | `POST` | `/analysis-hub/params/classify` | 对参数列表进行智能分类 |
| 异常检测器 | `POST` | `/analysis-hub/anomaly/analyze` | 对遥测参数数据进行智能异常检测分析 |
| 根路径 | `GET` | `/` | Read Root |

## 公共枚举

### ProcIdEnum（处理方法）

| value | display_name |
| --- | --- |
| 67 | 补码 |
| 68 | 双精度 |
| 69 | 曲线 |
| 70 | 浮点 |
| 77 | 描述 |
| 82 | 直读 |
| 84 | 温度 |
| 87 | 外挂处理 |
| 88 | 补码曲线 |

### ParamTypeEnum（参数类型）

| 值 | 含义 |
| --- | --- |
| 数值类 | 可量化的连续/离散数值 |
| 状态类（二元状态） | 只取两种状态，proc_desc 为空或只含 1 个 '\|' 分隔项 |
| 状态类（多元状态） | proc_desc 含多个 '\|' 分隔项的状态 |
| 状态类（健康状态） | proc_desc 中包含至少 2 个健康/正常/异常等关键词 |
| 状态类（无描述状态） | 状态/标志/结果等关键词命中但无 proc_desc |
| 内存类 | 参数名含 内存 |
| 时间类 | 直读且参数名含 时间/秒值/计时 等关键词 |
| 计数类（常规计数） | 直读且参数名含 计数/次数 等关键词，不含坏/错 等错误关键词 |
| 计数类（错误计数） | 直读且参数名同时含 计数 与 坏/错/异常 等错误关键词 |
| 系统类 | 参数名含 版本/地址/指针/软件/事件 等关键词 |
| 无用类 | 参数名含 预留/备用/保留 |

### AnomalyDetectionAlgorithmEnum（异常检测算法）

| 枚举值 | 适用场景 |
| --- | --- |
| 3-sigma | 数据近似正态分布（p>0.05 且 \|skewness\|<0.5） |
| iqr | 分布未知或轻度偏斜；数据量不足时默认使用 |
| mad | 数据偏态明显（\|skewness\|>=0.5） |

## 数据模型

### BParam（参数模型）

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| id | integer | 否 | 参数主键 ID（用于分类结果的 key） |
| para_code | string | 否 | 参数代号 |
| para_name | string | 否 | 参数名称（用于分类关键词匹配） |
| para_len | integer | 否 | 字节长度 |
| para_offset | integer | 否 | 字节偏移量 |
| para_mask | string | 否 | 参数掩码 |
| proc_id | integer | 否 | 处理过程 ID（参考 ProcIdEnum） |
| proc_desc | string | 否 | 处理过程描述（用于状态类子类型判定） |
| update_time | string(date-time) | 否 | 更新时间 |
| para_unit | string | 否 | 工程单位 |
| satellite_id | integer | 否 | 卫星 ID |
| pkg_id | integer | 否 | 所属包 ID |
| sys_code | string | 否 | 系统代号 |

### BParamData（参数遥测数据）

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| raw_value | string | 否 | 源码值 |
| param_value | number | 否 | 工程值（异常检测核心使用） |
| param_value_detail | string | 否 | 工程值带详情：描述类型带详情，非描述类型带符号 |
| delay_flag | boolean | 否 | 实时/延时标志（true=延时，false=实时） |
| error_flag | integer | 否 | 异常标识：1-超出门限 2-状态错误 3-随时间变化错误 4-关联判读错误 |
| satellite_time | string(date-time) | 否 | 星上时间（yyyy-MM-dd HH:mm:ss.SSS），用于按时间排序 |
| corrected_satellite_time | string(date-time) | 否 | 校准后星上时间 |
| insert_time | string(date-time) | 否 | 入库时间 |
| param_id | integer | 否 | BParam 表主键 ID（必填，分析按此分组） |
| satellite_id | integer | 否 | 卫星 ID |
| task_id | integer | 否 | 测控/数传任务 ID |
| package_id | integer | 否 | 包 ID |
| param | BParam | 否 | 关联的 BParam 对象（可选） |
| para_name | string | 否 | 参数名（冗余字段） |
| para_code | string | 否 | 参数代号（冗余字段） |
| three_sigma_prediction | object | 否 | 3-Sigma 预测结果（可选） |
| prophet_prediction | object | 否 | Prophet 预测结果（可选） |

### SmartAnomalyDetectionResult（异常检测结果）

接口响应为 `Dict[int, SmartAnomalyDetectionResult]`，key 为 `param_id`。

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| recommendation.algorithm | string(enum) | 是 | 推荐的算法：3-sigma / iqr / mad |
| recommendation.is_normal | boolean | 是 | 数据是否被判定为正态分布 |
| recommendation.reason | string | 是 | 推荐理由（含数据量、偏度等） |
| normal_range.lower_bound | number | 是 | 正常值下界 |
| normal_range.upper_bound | number | 是 | 正常值上界 |
| normal_range.algorithm_name | string(enum) | 是 | 用于计算正常范围的算法 |
| normal_range.data_points_count | integer | 是 | 参与计算的数据点数量 |
| normal_range.additional_info | object | 否 | 算法特定附加信息（mean/std/quantiles/MAD 等） |

## 参数分类

### POST /analysis-hub/params/classify

**简介**: 对参数列表进行智能分类  
**说明**: 接收一个参数对象列表，返回每个参数ID及其对应的分类类型枚举。  
**operationId**: `classify_parameters_analysis_hub_params_classify_post`  

#### 请求体 (Request Body)

**Content-Type**: `application/json`  
**是否必填**: 是  
**结构**: `List[object]`

**字段说明（数组元素）**:

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| id | integer | 否 |  |
| para_code | string | 否 | 参数代号 |
| para_name | string | 否 | 参数名称 |
| para_len | integer | 否 | 字节长度 |
| para_offset | integer | 否 | 字节偏移量 |
| para_mask | string | 否 | 参数掩码 |
| proc_id | integer | 否 | 处理过程ID |
| proc_desc | string | 否 | 处理过程描述 |
| update_time | string(date-time) | 否 | 更新时间 |
| para_unit | string | 否 | 工程单位 |
| satellite_id | integer | 否 | 卫星ID |
| pkg_id | integer | 否 | 所属包ID |
| sys_code | string | 否 | 系统代号 |

#### 响应

**HTTP 200**: Successful Response  
- Content-Type: `application/json` · Schema: `object`

**HTTP 422**: Validation Error  
- Content-Type: `application/json` · Schema: `object`

#### 真实调用样例

**调用**: `POST http://127.0.0.1:8002/analysis-hub/params/classify`

**请求**

```json
[
  {
    "id": 1,
    "para_code": "TEMP_001",
    "para_name": "蓄电池温度",
    "para_len": 2,
    "para_offset": 0,
    "para_mask": "FFFF",
    "proc_id": 84,
    "proc_desc": "",
    "update_time": "2026-08-04T08:00:00",
    "para_unit": "℃",
    "satellite_id": 1,
    "pkg_id": 1,
    "sys_code": "EPS"
  },
  {
    "id": 2,
    "para_code": "STAT_001",
    "para_name": "太阳翼展开状态",
    "para_len": 1,
    "para_offset": 2,
    "para_mask": "FF",
    "proc_id": 77,
    "proc_desc": "展开|未展开",
    "update_time": "2026-08-04T08:00:00",
    "para_unit": "",
    "satellite_id": 1,
    "pkg_id": 1,
    "sys_code": "AOCS"
  },
  {
    "id": 3,
    "para_code": "CNT_001",
    "para_name": "通信错误计数",
    "para_len": 2,
    "para_offset": 4,
    "para_mask": "FFFF",
    "proc_id": 82,
    "proc_desc": "",
    "update_time": "2026-08-04T08:00:00",
    "para_unit": "次",
    "satellite_id": 1,
    "pkg_id": 1,
    "sys_code": "COMM"
  },
  {
    "id": 4,
    "para_code": "MEM_001",
    "para_name": "内存使用率",
    "para_len": 1,
    "para_offset": 6,
    "para_mask": "FF",
    "proc_id": 82,
    "proc_desc": "",
    "update_time": "2026-08-04T08:00:00",
    "para_unit": "%",
    "satellite_id": 1,
    "pkg_id": 1,
    "sys_code": "OBC"
  },
  {
    "id": 5,
    "para_code": "VER_001",
    "para_name": "软件版本号",
    "para_len": 4,
    "para_offset": 8,
    "para_mask": "FFFFFFFF",
    "proc_id": 82,
    "proc_desc": "",
    "update_time": "2026-08-04T08:00:00",
    "para_unit": "",
    "satellite_id": 1,
    "pkg_id": 1,
    "sys_code": "OBC"
  }
]
```

**响应 (HTTP 200)**

```json
{
  "1": "数值类",
  "2": "状态类（二元状态）",
  "3": "计数类（错误计数）",
  "4": "内存类",
  "5": "系统类"
}
```


## 异常检测器

### POST /analysis-hub/anomaly/analyze

**简介**: 对遥测参数数据进行智能异常检测分析  
**说明**: 接收一个包含多个参数的遥测数据列表，为每个参数推荐最适合的异常检测算法并计算正常值范围。  
**operationId**: `run_anomaly_analyzer_analysis_hub_anomaly_analyze_post`  

#### 请求体 (Request Body)

**Content-Type**: `application/json`  
**是否必填**: 是  
**结构**: `List[object]`

**字段说明（数组元素）**:

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| raw_value | string | 否 |  |
| param_value | number | 否 |  |
| param_value_detail | string | 否 |  |
| delay_flag | boolean | 否 |  |
| error_flag | integer | 否 |  |
| satellite_time | string(date-time) | 否 |  |
| corrected_satellite_time | string(date-time) | 否 |  |
| insert_time | string(date-time) | 否 |  |
| param_id | integer | 否 |  |
| satellite_id | integer | 否 |  |
| task_id | integer | 否 |  |
| package_id | integer | 否 |  |
| param | BParam | 否 |  |
| para_name | string | 否 |  |
| para_code | string | 否 |  |
| mad_prediction | any | 否 |  |
| iqr_prediction | any | 否 |  |
| bollinger_prediction | any | 否 |  |
| three_sigma_prediction | ThreeSigmaPrediction | 否 |  |
| prophet_prediction | ProphetPrediction | 否 |  |

#### 响应

**HTTP 200**: Successful Response  
- Content-Type: `application/json` · Schema: `object`

**HTTP 422**: Validation Error  
- Content-Type: `application/json` · Schema: `object`

#### 真实调用样例

**调用**: `POST http://127.0.0.1:8002/analysis-hub/anomaly/analyze`

**请求**

```json
[
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.0,
    "satellite_time": "2026-08-04T00:00:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.21920159847704,
    "satellite_time": "2026-08-04T00:01:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.43365100538519,
    "satellite_time": "2026-08-04T00:02:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.638785484037022,
    "satellite_time": "2026-08-04T00:03:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.83041365453971,
    "satellite_time": "2026-08-04T00:04:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 26.004882590884737,
    "satellite_time": "2026-08-04T00:05:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 26.15922345158034,
    "satellite_time": "2026-08-04T00:06:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.591269837993075,
    "satellite_time": "2026-08-04T00:07:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.699744161824903,
    "satellite_time": "2026-08-04T00:08:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.784308578526915,
    "satellite_time": "2026-08-04T00:09:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.84557845609541,
    "satellite_time": "2026-08-04T00:10:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.885097842291753,
    "satellite_time": "2026-08-04T00:11:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.90527790833069,
    "satellite_time": "2026-08-04T00:12:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.90930082309288,
    "satellite_time": "2026-08-04T00:13:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.20099289009354,
    "satellite_time": "2026-08-04T00:14:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.18467200483592,
    "satellite_time": "2026-08-04T00:15:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.16497551394345,
    "satellite_time": "2026-08-04T00:16:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.1466753387839,
    "satellite_time": "2026-08-04T00:17:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.134487734023086,
    "satellite_time": "2026-08-04T00:18:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.132885265434368,
    "satellite_time": "2026-08-04T00:19:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.145918502815245,
    "satellite_time": "2026-08-04T00:20:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.477054536551847,
    "satellite_time": "2026-08-04T00:21:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.529038755666292,
    "satellite_time": "2026-08-04T00:22:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.60378539781992,
    "satellite_time": "2026-08-04T00:23:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.702301234698496,
    "satellite_time": "2026-08-04T00:24:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.824645435202115,
    "satellite_time": "2026-08-04T00:25:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.96992720656791,
    "satellite_time": "2026-08-04T00:26:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.13634130746641,
    "satellite_time": "2026-08-04T00:27:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.621240017276605,
    "satellite_time": "2026-08-04T00:28:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.82123869235175,
    "satellite_time": "2026-08-04T00:29:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.032350701080645,
    "satellite_time": "2026-08-04T00:30:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.250146358309504,
    "satellite_time": "2026-08-04T00:31:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.469929522910295,
    "satellite_time": "2026-08-04T00:32:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.686924818108025,
    "satellite_time": "2026-08-04T00:33:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.896468010683165,
    "satellite_time": "2026-08-04T00:34:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.394191959231275,
    "satellite_time": "2026-08-04T00:35:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.576200718309494,
    "satellite_time": "2026-08-04T00:36:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.739224857486974,
    "satellite_time": "2026-08-04T00:37:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.880751803218892,
    "satellite_time": "2026-08-04T00:38:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.99912600722476,
    "satellite_time": "2026-08-04T00:39:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 26.09361494797403,
    "satellite_time": "2026-08-04T00:40:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 26.164438334007865,
    "satellite_time": "2026-08-04T00:41:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.512759344852967,
    "satellite_time": "2026-08-04T00:42:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.54063825872447,
    "satellite_time": "2026-08-04T00:43:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.550950315735058,
    "satellite_time": "2026-08-04T00:44:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.547271091145056,
    "satellite_time": "2026-08-04T00:45:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.533733948460146,
    "satellite_time": "2026-08-04T00:46:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.514865255272014,
    "satellite_time": "2026-08-04T00:47:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.495403931266214,
    "satellite_time": "2026-08-04T00:48:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.780112522448842,
    "satellite_time": "2026-08-04T00:49:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.77358733346638,
    "satellite_time": "2026-08-04T00:50:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.780075187443874,
    "satellite_time": "2026-08-04T00:51:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.80330411854861,
    "satellite_time": "2026-08-04T00:52:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.846334747032316,
    "satellite_time": "2026-08-04T00:53:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.911438261960104,
    "satellite_time": "2026-08-04T00:54:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 25.00000587606958,
    "satellite_time": "2026-08-04T00:55:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.41249336250921,
    "satellite_time": "2026-08-04T00:56:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.548402884601195,
    "satellite_time": "2026-08-04T00:57:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.706302843018776,
    "satellite_time": "2026-08-04T00:58:00.000"
  },
  {
    "param_id": 1,
    "satellite_id": 1,
    "param_value": 24.883884949133726,
    "satellite_time": "2026-08-04T00:59:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 11.0,
    "satellite_time": "2026-08-04T00:00:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 10.5,
    "satellite_time": "2026-08-04T00:01:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 11.0,
    "satellite_time": "2026-08-04T00:02:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 11.5,
    "satellite_time": "2026-08-04T00:03:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 12.0,
    "satellite_time": "2026-08-04T00:04:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 12.5,
    "satellite_time": "2026-08-04T00:05:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 13.0,
    "satellite_time": "2026-08-04T00:06:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 13.5,
    "satellite_time": "2026-08-04T00:07:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 14.0,
    "satellite_time": "2026-08-04T00:08:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 14.5,
    "satellite_time": "2026-08-04T00:09:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 15.0,
    "satellite_time": "2026-08-04T00:10:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 15.5,
    "satellite_time": "2026-08-04T00:11:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 16.0,
    "satellite_time": "2026-08-04T00:12:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 16.5,
    "satellite_time": "2026-08-04T00:13:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 17.0,
    "satellite_time": "2026-08-04T00:14:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 17.5,
    "satellite_time": "2026-08-04T00:15:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 18.0,
    "satellite_time": "2026-08-04T00:16:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 19.5,
    "satellite_time": "2026-08-04T00:17:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 19.0,
    "satellite_time": "2026-08-04T00:18:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 19.5,
    "satellite_time": "2026-08-04T00:19:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 20.0,
    "satellite_time": "2026-08-04T00:20:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 20.5,
    "satellite_time": "2026-08-04T00:21:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 21.0,
    "satellite_time": "2026-08-04T00:22:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 21.5,
    "satellite_time": "2026-08-04T00:23:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 22.0,
    "satellite_time": "2026-08-04T00:24:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 22.5,
    "satellite_time": "2026-08-04T00:25:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 23.0,
    "satellite_time": "2026-08-04T00:26:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 23.5,
    "satellite_time": "2026-08-04T00:27:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 24.0,
    "satellite_time": "2026-08-04T00:28:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 24.5,
    "satellite_time": "2026-08-04T00:29:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 25.0,
    "satellite_time": "2026-08-04T00:30:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 25.5,
    "satellite_time": "2026-08-04T00:31:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 26.0,
    "satellite_time": "2026-08-04T00:32:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 26.5,
    "satellite_time": "2026-08-04T00:33:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 28.0,
    "satellite_time": "2026-08-04T00:34:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 27.5,
    "satellite_time": "2026-08-04T00:35:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 28.0,
    "satellite_time": "2026-08-04T00:36:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 28.5,
    "satellite_time": "2026-08-04T00:37:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 29.0,
    "satellite_time": "2026-08-04T00:38:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 29.5,
    "satellite_time": "2026-08-04T00:39:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 30.0,
    "satellite_time": "2026-08-04T00:40:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 30.5,
    "satellite_time": "2026-08-04T00:41:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 31.0,
    "satellite_time": "2026-08-04T00:42:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 31.5,
    "satellite_time": "2026-08-04T00:43:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 32.0,
    "satellite_time": "2026-08-04T00:44:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 32.5,
    "satellite_time": "2026-08-04T00:45:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 33.0,
    "satellite_time": "2026-08-04T00:46:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 33.5,
    "satellite_time": "2026-08-04T00:47:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 34.0,
    "satellite_time": "2026-08-04T00:48:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 34.5,
    "satellite_time": "2026-08-04T00:49:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 35.0,
    "satellite_time": "2026-08-04T00:50:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 36.5,
    "satellite_time": "2026-08-04T00:51:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 36.0,
    "satellite_time": "2026-08-04T00:52:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 36.5,
    "satellite_time": "2026-08-04T00:53:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 37.0,
    "satellite_time": "2026-08-04T00:54:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 37.5,
    "satellite_time": "2026-08-04T00:55:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 38.0,
    "satellite_time": "2026-08-04T00:56:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 38.5,
    "satellite_time": "2026-08-04T00:57:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 39.0,
    "satellite_time": "2026-08-04T00:58:00.000"
  },
  {
    "param_id": 2,
    "satellite_id": 1,
    "param_value": 39.5,
    "satellite_time": "2026-08-04T00:59:00.000"
  }
]
```

**响应 (HTTP 200)**

```json
{
  "1": {
    "recommendation": {
      "algorithm": "iqr",
      "is_normal": false,
      "reason": "分布未知或轻度偏斜：推荐使用IQR"
    },
    "normal_range": {
      "lower_bound": 23.65104901546507,
      "upper_bound": 26.91357803718055,
      "algorithm_name": "iqr",
      "data_points_count": 60,
      "additional_info": {
        "q1": 24.874497398608373,
        "q3": 25.690129654037243,
        "iqr": 0.81563225542887,
        "multiplier": 1.5
      }
    }
  },
  "2": {
    "recommendation": {
      "algorithm": "iqr",
      "is_normal": false,
      "reason": "分布未知或轻度偏斜：推荐使用IQR"
    },
    "normal_range": {
      "lower_bound": -4.75,
      "upper_bound": 54.25,
      "algorithm_name": "iqr",
      "data_points_count": 60,
      "additional_info": {
        "q1": 17.375,
        "q3": 32.125,
        "iqr": 14.75,
        "multiplier": 1.5
      }
    }
  }
}
```


## 根路径

### GET /

**简介**: Read Root  
**说明**: 根路径，返回欢迎信息。  
**operationId**: `read_root__get`  

#### 响应

**HTTP 200**: Successful Response  
- Content-Type: `application/json` · Schema: `any`

