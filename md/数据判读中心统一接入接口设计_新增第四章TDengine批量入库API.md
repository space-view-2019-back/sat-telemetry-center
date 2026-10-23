# 数据判读中心系统平台统一接入接口设计

## 1. 接口定义

### 1.1 基本信息

- **接口名称：** 卫星基础数据统一接入接口
- **请求方式：** `POST`
- **建议路径：** `/platform/data/sync`
- **Content-Type：** `application/json`
- **接口说明：**

该接口用于一次性接入卫星、卫星遥测包及卫星遥测参数数据。

系统按照以下层级顺序进行异步处理：

```text
卫星
  └── 遥测包
        └── 遥测参数
```

接口支持批量提交多个卫星。每个卫星对象中可以包含多个遥测包，每个遥测包中可以包含多个遥测参数。

### 1.2 数据同步规则

| 数据类型 | 匹配范围 | 匹配编码 | 同步方式 |
|---|---|---|---|
| 卫星 | 同一 `source` 下 | `satelliteCode` | 不存在则新增，存在则更新 |
| 遥测包 | 同一卫星下 | `packageCode` | 全量同步：新增、更新、删除 |
| 遥测参数 | 同一遥测包下 | `paramCode` | 全量同步：新增、更新、删除 |

新增基础数据时，需要同步创建对应的 TDengine 子表：

| 新增基础数据 | 创建的 TDengine 子表 |
|---|---|
| 卫星 | `t_frame_data` 对应的卫星帧数据子表 |
| 遥测包 | `t_package_data` 对应的子表，`type = 0` 和 `type = 1` 各一张 |
| 遥测参数 | `t_param_data` 对应的子表，`type = 0` 和 `type = 1` 各一张 |

### 1.3 数据存储说明

系统使用两类数据库：

| 数据库 | 用途 |
|---|---|
| PostgreSQL | 存储卫星、遥测包、遥测参数等基础数据 |
| TDengine | 存储卫星帧数据、遥测包数据、遥测参数数据等时序遥测数据 |

基础数据与遥测数据之间通过 PostgreSQL 基础表的雪花 ID 进行关联。

```text
PostgreSQL                         TDengine

b_satellite.id      ───────────→  t_frame_data.satellite_id
b_package.id        ───────────→  t_package_data.package_id
b_param.id          ───────────→  t_param_data.param_id
```

---

### 1.4 PostgreSQL 基础表结构

#### 1.4.1 `b_satellite` 卫星表

用于存储卫星基础信息。

| 字段名 | 数据类型 | 长度 | 默认值 | 备注 |
|---|---:|---:|---:|---|
| `id` | `int8` | 64 | - | 雪花 ID |
| `satellite_name` | `varchar` | 32 | - | 卫星名称 |
| `satellite_code` | `varchar` | 32 | - | 卫星编码，同一 `source` 下唯一 |
| `source` | `int4` | 4 | 0 | 数据来源，例如 0-AIT |
| `create_at` | `timestamp` | - | - | 创建时间 |

索引设计：

| 索引名称 | 索引类型 | 字段组合 | 说明 |
|---|---|---|---|
| `uk_source_satellite_code` | 唯一索引 | `source`, `satellite_code` | 确保同一数据来源下的卫星编码唯一 |
| `idx_satellite_code` | 普通索引 | `satellite_code` | 加速按卫星编码查询 |

建议建表及索引示例：

```sql
CREATE TABLE IF NOT EXISTS b_satellite (
    id               BIGINT       NOT NULL,
    satellite_name   VARCHAR(32)  NOT NULL,
    satellite_code   VARCHAR(32)  NOT NULL,
    source            int4      NOT NULL DEFAULT 0,
    create_at         TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_source_satellite_code
    ON b_satellite (source, satellite_code);

CREATE INDEX IF NOT EXISTS idx_satellite_code
    ON b_satellite (satellite_code);
```

---

#### 1.4.2 `b_package` 遥测包表

用于存储卫星下的遥测包基础信息。

| 字段名 | 数据类型 | 长度 | 默认值 | 备注 |
|---|---:|---:|---:|---|
| `id` | `int8` | 64 | - | 雪花 ID |
| `satellite_id` | `int8` | 64 | - | 卫星 ID，关联 `b_satellite.id` |
| `package_name` | `varchar` | 32 | - | 遥测包名称 |
| `package_code` | `varchar` | 32 | - | 遥测包编码，同一 `source + satellite_id` 下唯一 |
| `source` | `int4` | 4 | 0 | 数据来源，例如 0-AIT |
| `create_at` | `timestamp` | - | - | 创建时间 |
| `update_at` | `timestamp` | - | - | 更新时间 |

索引设计：

| 索引名称 | 索引类型 | 字段组合 | 说明 |
|---|---|---|---|
| `uk_source_satellite_id_package_code` | 唯一索引 | `source`, `satellite_id`, `package_code` | 确保同一数据来源和同一卫星下的遥测包编码唯一 |
| `idx_package_satellite_id` | 普通索引 | `satellite_id` | 加速按卫星 ID 查询遥测包 |

建议建表及索引示例：

```sql
CREATE TABLE IF NOT EXISTS b_package (
    id               BIGINT       NOT NULL,
    satellite_id     BIGINT       NOT NULL,
    package_name     VARCHAR(32)  NOT NULL,
    package_code     VARCHAR(32)  NOT NULL,
    source            int4      NOT NULL DEFAULT 0,
    create_at         TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    update_at         TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_source_satellite_id_package_code
    ON b_package (source, satellite_id, package_code);

CREATE INDEX IF NOT EXISTS idx_package_satellite_id
    ON b_package (satellite_id);
```

---

#### 1.4.3 `b_param` 遥测参数表

用于存储遥测包下的参数基础信息。

| 字段名 | 数据类型 | 长度 | 默认值 | 备注 |
|---|---:|---:|---:|---|
| `id` | `int8` | 64 | - | 雪花 ID |
| `satellite_id` | `int8` | 64 | - | 卫星 ID，关联 `b_satellite.id` |
| `package_id` | `int8` | 64 | - | 遥测包 ID，关联 `b_package.id` |
| `para_name` | `varchar` | 32 | - | 遥测参数名称 |
| `para_code` | `varchar` | 32 | - | 参数编码，同一 `source + package_id` 下唯一 |
| `proc_desc` | `varchar` | 100 | - | 处理描述 |
| `proc_id` | `int4` | 4 | - | 处理方法(67-补码 68-双精度 69-曲线 70-浮点 77-描述 82-直读 84-温度 87-外挂处理 88-补码曲线) |
| `para_type` | `int4` | 4 | 0 | 参数分类(0 - 未分类，1 - 数值类，2 - 状态类（二元状态）,3 - 状态类（多元状态）,4 - 状态类（健康状态）,5 - 状态类（无描述状态）,6 - 内存类，7 - 时间类，8 - 计数类（常规计数）,9 - 计数类（错误计数）,10 - 系统类，11 - 无用类)|
| `source` | `int4` | 4 | 0 | 数据来源，例如 0-AIT |
| `create_at` | `timestamp` | - | - | 创建时间 |
| `update_at` | `timestamp` | - | - | 更新时间 |

索引设计：

| 索引名称 | 索引类型 | 字段组合 | 说明 |
|---|---|---|---|
| `uk_source_package_id_para_code` | 唯一索引 | `source`, `package_id`, `para_code` | 确保同一数据来源和同一遥测包下的参数编码唯一 |
| `idx_param_satellite_id` | 普通索引 | `satellite_id` | 加速按卫星 ID 筛选或关联查询 |
| `idx_param_package_id` | 普通索引 | `package_id` | 加速按遥测包 ID 查询该包下的全部参数 |

> 原始索引定义为 `source + satellite_id + para_code`，但接口按照遥测包维度同步参数。  
> 为避免同一卫星不同遥测包之间的参数编码互相冲突，建议唯一约束调整为  
> `source + package_id + para_code`。

建议建表及索引示例：

```sql
CREATE TABLE IF NOT EXISTS b_param (
    id               BIGINT        NOT NULL,
    satellite_id     BIGINT        NOT NULL,
    package_id       BIGINT        NOT NULL,
    para_name        VARCHAR(32)   NOT NULL,
    para_code        VARCHAR(32)   NOT NULL,
	para_type        INT           NOT NULL DEFAULT 0,
    proc_desc        VARCHAR(100)  NOT NULL,
    proc_id          INT           NOT NULL DEFAULT 0,
    source           INT           NOT NULL DEFAULT 0,
    create_at        TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    update_at        TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_source_package_id_para_code
    ON b_param (source, package_id, para_code);

CREATE INDEX IF NOT EXISTS idx_param_satellite_id
    ON b_param (satellite_id);

CREATE INDEX IF NOT EXISTS idx_param_package_id
    ON b_param (package_id);
```

存量环境升级示例：

```sql
ALTER TABLE b_param
    ADD COLUMN IF NOT EXISTS proc_desc VARCHAR(100),
    ADD COLUMN IF NOT EXISTS proc_id INT;

UPDATE b_param
SET proc_desc = COALESCE(proc_desc, ''),
    proc_id = COALESCE(proc_id, 0)
WHERE proc_desc IS NULL
   OR proc_id IS NULL;

ALTER TABLE b_param
    ALTER COLUMN proc_desc SET NOT NULL,
    ALTER COLUMN proc_id SET NOT NULL,
    ALTER COLUMN proc_id SET DEFAULT 0;
```

> 增量升级时先补字段、回填历史数据，再设置非空约束，避免已有记录导致 DDL 执行失败。  
> 历史记录中的 `proc_id = 0` 仅作为迁移兜底值，后续应通过统一接入接口重新同步为实际处理方法。

---

### 1.5 TDengine 遥测数据表结构

#### 1.5.1 `t_frame_data` 卫星遥测帧数据超级表

普通字段：

| 字段名 | 数据类型 | 长度 | 备注 |
|---|---|---:|---|
| `insert_time` | `TIMESTAMP` | - | 插入时间戳 |
| `data` | `BINARY` | 1600 | 二进制帧数据 |
| `seq` | `INT` | - | 序号 |
| `satellite_time` | `TIMESTAMP` | - | 卫星时间戳 |

标签：

| 标签名 | 数据类型 | 长度 | 备注 |
|---|---|---:|---|
| `satellite_id` | `BIGINT` | - | 卫星 ID，对应 `b_satellite.id` |

超级表建表语句：

```sql
CREATE STABLE IF NOT EXISTS t_frame_data (
    insert_time TIMESTAMP,
    data BINARY(1600),
    seq INT,
    satellite_time TIMESTAMP
) TAGS (
    satellite_id BIGINT
)
TTL 7d
WITH (
    ttl_col = 'insert_time',
    sma_window = 60m
);
```

子表命名规则：

```text
t_frame_data_${satelliteId}
```

子表创建语句：

```sql
CREATE TABLE IF NOT EXISTS t_frame_data_${satelliteId}
USING t_frame_data
TAGS (${satelliteId});
```

> 原始描述中的子表语句使用了 `b_frame_data`，与超级表名称 `t_frame_data` 不一致，  
> 本文统一修正为 `USING t_frame_data`。

---

#### 1.5.2 `t_package_data` 卫星遥测包数据超级表

普通字段：

| 字段名 | 数据类型 | 长度 | 备注 |
|---|---|---:|---|
| `insert_time` | `TIMESTAMP` | - | 插入时间戳 |
| `data` | `BINARY` | 500 | 二进制遥测包数据 |
| `satellite_time` | `TIMESTAMP` | - | 卫星时间戳 |

标签：

| 标签名 | 数据类型 | 长度 | 备注 |
|---|---|---:|---|
| `package_id` | `BIGINT` | - | 遥测包 ID，对应 `b_package.id` |
| `type` | `TINYINT` | - | 数据类型：`1` 实时，`0` 延时 |

超级表建表语句：

```sql
CREATE STABLE IF NOT EXISTS t_package_data (
    insert_time TIMESTAMP,
    data BINARY(500),
    satellite_time TIMESTAMP
) TAGS (
    package_id BIGINT,
    type TINYINT
)
TTL 7d
WITH (
    ttl_col = 'insert_time',
    sma_window = 60m
);
```

子表命名规则：

```text
t_package_data_${packageId}_${type}
```

子表创建语句：

```sql
CREATE TABLE IF NOT EXISTS t_package_data_${packageId}_${type}
USING t_package_data
TAGS (${packageId}, ${type});
```

每个遥测包需要创建两张子表：

```sql
CREATE TABLE IF NOT EXISTS t_package_data_${packageId}_0
USING t_package_data
TAGS (${packageId}, 0);

CREATE TABLE IF NOT EXISTS t_package_data_${packageId}_1
USING t_package_data
TAGS (${packageId}, 1);
```

---

#### 1.5.3 `t_param_data` 卫星遥测参数数据超级表

普通字段：

| 字段名 | 数据类型 | 长度 | 备注 |
|---|---|---:|---|
| `insert_time` | `TIMESTAMP` | - | 插入时间戳 |
| `data` | `BINARY` | 500 |遥测参数数据 |
| `satellite_time` | `TIMESTAMP` | - | 卫星时间戳 |

标签：

| 标签名 | 数据类型 | 长度 | 备注 |
|---|---|---:|---|
| `param_id` | `DOUBLE  ` | - | 遥测参数 ID，对应 `b_param.id` |
| `type` | `TINYINT` | - | 数据类型：`1` 实时，`0` 延时 |

超级表建表语句：

```sql
CREATE STABLE IF NOT EXISTS t_param_data (
    insert_time TIMESTAMP,
    data DOUBLE,
    satellite_time TIMESTAMP
) TAGS (
    param_id BIGINT,
    type TINYINT
)
TTL 7d
WITH (
    ttl_col = 'insert_time',
    sma_window = 60m
);
```

子表命名规则：

```text
t_param_data_${paramId}_${type}
```

子表创建语句：

```sql
CREATE TABLE IF NOT EXISTS t_param_data_${paramId}_${type}
USING t_param_data
TAGS (${paramId}, ${type});
```

每个遥测参数需要创建两张子表：

```sql
CREATE TABLE IF NOT EXISTS t_param_data_${paramId}_0
USING t_param_data
TAGS (${paramId}, 0);

CREATE TABLE IF NOT EXISTS t_param_data_${paramId}_1
USING t_param_data
TAGS (${paramId}, 1);
```

---

## 2. 请求参数

### 2.1 请求示例

```json
[
  {
    "satelliteName": "sat001",
    "satelliteCode": "10661",
    "source": 0,
    "packageList": [
      {
        "packageCode": "PKG001",
        "packageName": "包0001",
        "paramList": [
          {
            "paramCode": "PAR001",
            "paramName": "参数0001",
            "procId": 77,
            "procDesc": "0-异常|1-正常"
          },
          {
            "paramCode": "PAR002",
            "paramName": "参数0002",
            "procId": 82,
            "procDesc": ""
          }
        ]
      },
      {
        "packageCode": "PKG002",
        "packageName": "包0002",
        "paramList": []
      }
    ]
  }
]
```

### 2.2 参数说明

| 字段 | 类型 | 必填 | 最大长度 | 数据库存储字段 | 说明 |
|---|---|---:|---:|---|---|
| `satelliteName` | String | 是 | 32 | `b_satellite.satellite_name` | 卫星名称 |
| `satelliteCode` | String | 是 | 32 | `b_satellite.satellite_code` | 卫星编码 |
| `source` | Integer | 是 | - | 各基础表的 `source` | 数据来源 |
| `packageList` | Array | 是 | - | `b_package` | 当前卫星下完整的遥测包列表，可为空数组 |
| `packageList[].packageCode` | String | 是 | 32 | `b_package.package_code` | 遥测包编码 |
| `packageList[].packageName` | String | 是 | 32 | `b_package.package_name` | 遥测包名称 |
| `packageList[].paramList` | Array | 是 | - | `b_param` | 当前遥测包下完整的参数列表，可为空数组 |
| `packageList[].paramList[].paramCode` | String | 是 | 32 | `b_param.para_code` | 参数编码 |
| `packageList[].paramList[].paramName` | String | 是 | 32 | `b_param.para_name` | 参数名称 |
| `packageList[].paramList[].procId` | Integer | 是 | - | `b_param.proc_id` | 处理方法：67-补码、68-双精度、69-曲线、70-浮点、77-描述、82-直读、84-温度、87-外挂处理、88-补码曲线 |
| `packageList[].paramList[].procDesc` | String | 是 | 100 | `b_param.proc_desc` | 处理描述，允许传空字符串，不允许为 `null` |

### 2.3 请求数据与数据库字段映射

```text
satelliteName
    → b_satellite.satellite_name

satelliteCode
    → b_satellite.satellite_code

source
    → b_satellite.source
    → b_package.source
    → b_param.source

packageCode
    → b_package.package_code

packageName
    → b_package.package_name

paramCode
    → b_param.para_code

paramName
    → b_param.para_name

procId
    → b_param.proc_id

procDesc
    → b_param.proc_desc
```

系统生成的关联字段：

```text
b_satellite.id
    → b_package.satellite_id
    → b_param.satellite_id
    → t_frame_data 子表标签 satellite_id

b_package.id
    → b_param.package_id
    → t_package_data 子表标签 package_id

b_param.id
    → t_param_data 子表标签 param_id
```

### 2.4 空数组说明

- `packageList: []`：表示当前卫星下不存在遥测包，系统将移除数据库中该卫星下已有的遥测包数据。
- `paramList: []`：表示当前遥测包下不存在参数，系统将移除数据库中该遥测包下已有的参数数据。
- `packageList` 或 `paramList` 未传、为 `null`：视为请求参数错误，不执行当前卫星的数据同步。

### 2.5 唯一性校验

请求数据中必须满足：

- 同一批次内，`source + satelliteCode` 不允许重复；
- 同一卫星的 `packageList` 中，`packageCode` 不允许重复；
- 同一遥测包的 `paramList` 中，`paramCode` 不允许重复。

数据库唯一约束与请求校验对应关系：

| 业务对象 | 请求校验范围 | PostgreSQL 唯一索引 |
|---|---|---|
| 卫星 | `source + satelliteCode` | `uk_source_satellite_code` |
| 遥测包 | `source + satelliteId + packageCode` | `uk_source_satellite_id_package_code` |
| 遥测参数 | `source + packageId + paramCode` | `uk_source_package_id_para_code` |

### 2.6 参数处理字段校验

对 `paramList` 中每个参数执行以下校验：

1. `procId` 必须传入且类型为整数，不接受数字字符串；
2. `procId` 必须属于允许值：`67、68、69、70、77、82、84、87、88`；
3. `procDesc` 必须传入，最大长度为 100；无处理描述时传空字符串 `""`，不能传 `null`；
4. `procId` 和 `procDesc` 不参与参数唯一性匹配，参数仍以 `source + package_id + paramCode` 作为匹配条件；
5. 当同一参数的 `procId` 或 `procDesc` 发生变化时，更新原 `b_param` 记录，不生成新的 `param_id`，也不重建 TDengine 子表。

---

## 3. 处理流程

### 3.1 总体流程

```text
接收统一接入请求
  ↓
校验请求参数及列表内部重复编码
  ↓
逐个处理卫星对象
  ↓
在 PostgreSQL 中新增或更新卫星
  ↓
在 TDengine 中创建或补建卫星帧数据子表
  ↓
全量同步卫星下的遥测包
  ↓
为新增或已有遥测包创建或补建 type=0/1 子表
  ↓
全量同步每个遥测包下的遥测参数
  ↓
为新增或已有参数创建或补建 type=0/1 子表
  ↓
提交当前卫星事务
  ↓
返回批量处理结果
```

建议每个卫星对象使用独立事务。某颗卫星处理失败时，仅回滚该卫星对应的 PostgreSQL 基础数据操作，不影响同一批次中的其他卫星。

由于 PostgreSQL 与 TDengine 属于不同数据库，无法直接使用本地数据库事务保证强一致性，建议采用以下方式之一：

1. PostgreSQL 记录 TDengine 子表创建状态；
2. 子表创建失败时回滚 PostgreSQL 当前卫星事务；
3. 增加失败补偿任务，定期补建缺失的 TDengine 子表；
4. 所有 TDengine 建表语句使用 `IF NOT EXISTS` 保证幂等。

---

### 3.2 卫星数据处理

以 `source + satelliteCode` 查询 `b_satellite`。

#### 3.2.1 卫星不存在

1. 使用雪花算法生成 `satellite_id`；
2. 新增 `b_satellite`；
3. 写入：
   - `id = satellite_id`；
   - `satellite_name`；
   - `satellite_code`；
   - `source`；
   - `create_at`；
4. 在 TDengine 中创建对应的帧数据子表；
5. 继续处理该卫星下的 `packageList`。

PostgreSQL 示例：

```sql
INSERT INTO b_satellite (
    id,
    satellite_name,
    satellite_code,
    source,
    create_at
) VALUES (
    :satelliteId,
    :satelliteName,
    :satelliteCode,
    :source,
    CURRENT_TIMESTAMP
);
```

TDengine 示例：

```sql
CREATE TABLE IF NOT EXISTS t_frame_data_${satelliteId}
USING t_frame_data
TAGS (${satelliteId});
```

#### 3.2.2 卫星已存在

1. 获取已有记录的 `satellite_id`；
2. 更新 `satellite_name`；
3. 检查并补建对应的 TDengine 帧数据子表；
4. 继续处理该卫星下的 `packageList`。

PostgreSQL 示例：

```sql
UPDATE b_satellite
SET satellite_name = :satelliteName
WHERE source = :source
  AND satellite_code = :satelliteCode;
```

处理流程：

```text
按 source + satelliteCode 查询 b_satellite
  ├─ 不存在
  │    ├─ 生成 satellite_id
  │    ├─ 新增 b_satellite
  │    └─ 创建 t_frame_data_${satelliteId}
  └─ 已存在
       ├─ 获取 satellite_id
       ├─ 更新 satellite_name
       └─ 检查并补建 t_frame_data_${satelliteId}
```

---

### 3.3 遥测包数据处理

使用 `source + satellite_id` 查询该卫星下全部 `b_package`，得到 `dbPackageList`。

```sql
SELECT *
FROM b_package
WHERE source = :source
  AND satellite_id = :satelliteId;
```

以 `packageCode` 作为匹配键，将数据库数据与请求中的 `packageList` 进行全量对比。

#### 3.3.1 数据库和请求中都存在

当数据库中的 `packageCode` 存在于请求 `packageList` 时：

1. 更新对应 `b_package.package_name`；
2. 更新 `b_package.update_at`；
3. 获取对应的 `package_id`；
4. 检查并补建该遥测包对应的两张 TDengine 子表；
5. 继续处理该遥测包下的 `paramList`。

PostgreSQL 示例：

```sql
UPDATE b_package
SET package_name = :packageName,
    update_at = CURRENT_TIMESTAMP
WHERE source = :source
  AND satellite_id = :satelliteId
  AND package_code = :packageCode;
```

TDengine 示例：

```sql
CREATE TABLE IF NOT EXISTS t_package_data_${packageId}_0
USING t_package_data
TAGS (${packageId}, 0);

CREATE TABLE IF NOT EXISTS t_package_data_${packageId}_1
USING t_package_data
TAGS (${packageId}, 1);
```

#### 3.3.2 仅数据库中存在

当数据库中的 `packageCode` 不存在于请求 `packageList` 时：

1. 查询该遥测包下全部 `b_param`；
2. 删除或逻辑删除遥测参数；
3. 删除或逻辑删除遥测包；
4. TDengine 历史数据子表根据系统策略处理：
   - 保留；
   - 归档；
   - 删除。

建议优先保留 TDengine 历史数据子表，避免基础配置同步导致历史遥测数据丢失。

物理删除示例：

```sql
DELETE FROM b_param
WHERE source = :source
  AND package_id = :packageId;

DELETE FROM b_package
WHERE source = :source
  AND id = :packageId;
```

#### 3.3.3 仅请求中存在

当请求中的 `packageCode` 不存在于 `dbPackageList` 时：

1. 使用雪花算法生成 `package_id`；
2. 新增 `b_package`；
3. 写入 `satellite_id` 和 `source`；
4. 创建 `type = 0` 和 `type = 1` 两张 TDengine 子表；
5. 继续处理该遥测包下的 `paramList`。

PostgreSQL 示例：

```sql
INSERT INTO b_package (
    id,
    satellite_id,
    package_name,
    package_code,
    source,
    create_at,
    update_at
) VALUES (
    :packageId,
    :satelliteId,
    :packageName,
    :packageCode,
    :source,
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
);
```

TDengine 示例：

```sql
CREATE TABLE IF NOT EXISTS t_package_data_${packageId}_0
USING t_package_data
TAGS (${packageId}, 0);

CREATE TABLE IF NOT EXISTS t_package_data_${packageId}_1
USING t_package_data
TAGS (${packageId}, 1);
```

遥测包处理流程：

```text
查询 source + satellite_id 下全部 b_package
  ↓
按 packageCode 对比数据库列表与请求列表
  ├─ 两边都存在
  │    ├─ 更新 package_name、update_at
  │    ├─ 补建 type=0/1 TDengine 子表
  │    └─ 同步 paramList
  ├─ 仅数据库存在
  │    ├─ 删除或停用包下参数
  │    └─ 删除或停用遥测包
  └─ 仅请求存在
       ├─ 生成 package_id
       ├─ 新增 b_package
       ├─ 创建 type=0/1 TDengine 子表
       └─ 同步 paramList
```

---

### 3.4 遥测参数数据处理

使用 `source + package_id` 查询当前遥测包下全部 `b_param`，得到 `dbParamList`。

```sql
SELECT *
FROM b_param
WHERE source = :source
  AND package_id = :packageId;
```

参数必须按 `package_id` 查询和同步，不能只按 `satellite_id` 查询，否则可能误删同一卫星下其他遥测包的参数。

以 `paramCode` 作为匹配键，将数据库数据与请求中的 `paramList` 进行全量对比。

#### 3.4.1 数据库和请求中都存在

当数据库中的 `paramCode` 存在于请求 `paramList` 时：

1. 更新对应 `b_param.para_name`；
2. 更新对应 `b_param.proc_id`；
3. 更新对应 `b_param.proc_desc`；
4. 更新 `b_param.update_at`；
5. 获取对应的 `param_id`；
6. 检查并补建该参数对应的两张 TDengine 子表。

`procId` 或 `procDesc` 的变化只更新参数基础信息，不改变 `param_id`，因此已有 TDengine 参数子表及历史数据关联保持不变。

PostgreSQL 示例：

```sql
UPDATE b_param
SET para_name = :paramName,
    proc_id = :procId,
    proc_desc = :procDesc,
    update_at = CURRENT_TIMESTAMP
WHERE source = :source
  AND package_id = :packageId
  AND para_code = :paramCode;
```

TDengine 示例：

```sql
CREATE TABLE IF NOT EXISTS t_param_data_${paramId}_0
USING t_param_data
TAGS (${paramId}, 0);

CREATE TABLE IF NOT EXISTS t_param_data_${paramId}_1
USING t_param_data
TAGS (${paramId}, 1);
```

#### 3.4.2 仅数据库中存在

当数据库中的 `paramCode` 不存在于请求 `paramList` 时：

1. 删除或逻辑删除对应的 `b_param`；
2. TDengine 历史参数数据子表根据系统策略保留、归档或删除。

物理删除示例：

```sql
DELETE FROM b_param
WHERE source = :source
  AND package_id = :packageId
  AND para_code = :paramCode;
```

#### 3.4.3 仅请求中存在

当请求中的 `paramCode` 不存在于 `dbParamList` 时：

1. 使用雪花算法生成 `param_id`；
2. 新增 `b_param`；
3. 写入 `satellite_id`、`package_id`、`source`、`proc_id` 和 `proc_desc`；
4. 创建 `type = 0` 和 `type = 1` 两张 TDengine 子表。

PostgreSQL 示例：

```sql
INSERT INTO b_param (
    id,
    satellite_id,
    package_id,
    para_name,
    para_code,
    proc_id,
    proc_desc,
    source,
    create_at,
    update_at
) VALUES (
    :paramId,
    :satelliteId,
    :packageId,
    :paramName,
    :paramCode,
    :procId,
    :procDesc,
    :source,
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
);
```

TDengine 示例：

```sql
CREATE TABLE IF NOT EXISTS t_param_data_${paramId}_0
USING t_param_data
TAGS (${paramId}, 0);

CREATE TABLE IF NOT EXISTS t_param_data_${paramId}_1
USING t_param_data
TAGS (${paramId}, 1);
```

遥测参数处理流程：

```text
查询 source + package_id 下全部 b_param
  ↓
按 paramCode 对比数据库列表与请求列表
  ├─ 两边都存在
  │    ├─ 更新 para_name、proc_id、proc_desc、update_at
  │    ├─ 保持原 param_id 不变
  │    └─ 补建 type=0/1 TDengine 子表
  ├─ 仅数据库存在
  │    └─ 删除或停用参数
  └─ 仅请求存在
       ├─ 生成 param_id
       ├─ 写入 para_name、para_code、proc_id、proc_desc
       ├─ 新增 b_param
       └─ 创建 type=0/1 TDengine 子表
```

---

### 3.5 完整处理逻辑

```text
遍历请求中的卫星列表
  ↓
按 source + satelliteCode 查询 b_satellite
  ├─ 不存在
  │    ├─ 生成 satellite_id
  │    ├─ 新增卫星
  │    └─ 创建 t_frame_data_${satelliteId}
  └─ 已存在
       ├─ 更新卫星名称
       └─ 检查并补建帧数据子表
  ↓
按 source + satellite_id 查询 b_package
  ↓
按 packageCode 执行全量同步
  ├─ 更新已有遥测包
  ├─ 删除请求中不存在的遥测包
  └─ 新增数据库中不存在的遥测包
  ↓
为新增或已有遥测包补建：
  ├─ t_package_data_${packageId}_0
  └─ t_package_data_${packageId}_1
  ↓
针对请求中的每个遥测包
  ↓
按 source + package_id 查询 b_param
  ↓
按 paramCode 执行全量同步
  ├─ 更新已有参数的 para_name、proc_id、proc_desc
  ├─ 删除请求中不存在的参数
  └─ 新增数据库中不存在的参数并写入 proc_id、proc_desc
  ↓
为新增或已有参数补建：
  ├─ t_param_data_${paramId}_0
  └─ t_param_data_${paramId}_1
  ↓
提交当前卫星处理结果
```

### 3.6 数据一致性要求

1. PostgreSQL 新增基础数据前，必须先生成对应的雪花 ID；
2. TDengine 子表标签必须使用 PostgreSQL 基础表的实际主键 ID；
3. 子表创建必须使用 `IF NOT EXISTS`，保证接口重复调用时不会报错；
4. 遥测包按 `source + satellite_id` 查询；
5. 遥测参数按 `source + package_id` 查询；
6. `source` 必须同步写入 `b_satellite`、`b_package` 和 `b_param`；
7. 新增或更新参数时，必须同步写入 `proc_id` 和 `proc_desc`，不得只更新参数名称；
8. 更新遥测包和参数时必须同步更新 `update_at`；
9. `proc_id` 或 `proc_desc` 变化时必须复用原 `param_id`，保证 TDengine 历史数据关联不变；
10. 删除基础数据时，应明确 TDengine 历史子表采用保留、归档还是删除策略；
11. PostgreSQL 操作失败时，不得继续创建对应的 TDengine 子表；
12. TDengine 子表创建失败时，需要记录失败状态并进行补偿或回滚当前卫星的基础数据操作。

---

## 4. TDengine 遥测数据存储

### 4.1 设计目标

将以下三类 TDengine 遥测数据写入能力封装为应用层 API，供数据接收、解析和判读服务统一调用：

| 数据类型 | TDengine 超级表 | 子表路由依据 |
|---|---|---|
| 卫星帧数据 | `t_frame_data` | `satelliteId` |
| 遥测包数据 | `t_package_data` | `packageId + type` |
| 遥测参数数据 | `t_param_data` | `paramId + type` |

接口应满足：

1. 支持单次请求批量提交多条遥测数据；
2. 同一批次允许包含不同卫星、遥测包、遥测参数的数据；
3. 服务端根据基础数据 ID 和数据类型自动路由到对应 TDengine 子表；
4. 批量数据按目标子表分组后写入，减少数据库交互次数；
5. 对每条数据返回明确的成功或失败结果；
6. 支持请求级幂等控制，避免调用方重试造成重复处理；
7. 不允许仅根据请求中的 ID 创建未知业务对象；
8. PostgreSQL 中基础记录存在、但 TDengine 子表缺失时，允许使用 `IF NOT EXISTS` 自动补建子表；
9. 二进制帧数据和包数据通过 16 进制（Hex）字符串传输，服务端解码后写入 `BINARY` 字段；
10. 参数数据按照 `t_param_data` 建表语句中的 `DOUBLE` 类型写入。

> `t_param_data` 在 1.5.3 的字段说明表中曾描述为 `BINARY(500)`，但超级表建表 SQL 定义为 `data DOUBLE`。  
> 本章接口按照建表 SQL 设计，即参数值使用 JSON Number，并写入 TDengine `DOUBLE` 字段。

---

### 4.2 API 列表

| 接口名称 | 请求方式 | 建议路径 | 说明 |
|---|---|---|---|
| 卫星帧数据批量写入 | `POST` | `/platform/telemetry/frame/batch` | 批量写入 `t_frame_data` 子表 |
| 遥测包数据批量写入 | `POST` | `/platform/telemetry/package/batch` | 批量写入 `t_package_data` 子表 |
| 遥测参数数据批量写入 | `POST` | `/platform/telemetry/param/batch` | 批量写入 `t_param_data` 子表 |

公共请求头：

| 请求头 | 必填 | 示例 | 说明 |
|---|---:|---|---|
| `Content-Type` | 是 | `application/json` | 请求体格式 |
| `X-Request-Id` | 是 | `01J4TD8J9WQ6H5A8K3M2P7R1XZ` | 请求幂等标识，同一个请求重试时必须保持一致 |
| `Authorization` | 是 | `Bearer <token>` | 调用方身份认证信息 |

建议限制：

- 单次请求最多 `1000` 条数据；
- 单次请求体不超过 `10 MB`；
- 超过限制时调用方应拆分批次；
- 服务端内部可按每 `200～500` 条或按 SQL 长度再次分片写入；
- 接口超时时，调用方应使用相同的 `X-Request-Id` 重试，不能生成新的请求 ID。

---

### 4.3 公共数据规则

#### 4.3.1 时间字段

接口中的时间统一使用 ISO 8601 格式，必须包含时区或使用 UTC：

```text
2026-07-30T12:30:45.123+08:00
2026-07-30T04:30:45.123Z
```

字段说明：

| 字段 | 必填 | 说明 |
|---|---:|---|
| `insertTime` | 是 | TDengine 主时间戳，对应各超级表的 `insert_time` |
| `satelliteTime` | 否 | 卫星时间，对应各超级表的 `satellite_time`；无有效卫星时间时允许为 `null` |

同一目标子表中，批次内的 `insertTime` 不允许重复。按照当前表结构，数据点的定位维度为：

```text
目标子表 + insert_time
```

服务端应在写入前检查同一批次、同一目标子表中的重复时间戳，避免一批数据内部互相覆盖或产生不确定结果。

#### 4.3.2 二进制数据

`t_frame_data.data` 和 `t_package_data.data` 通过标准 16 进制（Hex）字符串传输。

服务端处理顺序：

```text
接收 16 进制（Hex）字符串
  ↓
校验 16 进制格式
  ↓
解码为 byte[]
  ↓
校验解码后的字节长度
  ↓
通过参数化方式写入 TDengine BINARY 字段
```

长度限制：

| 接口字段 | TDengine 类型 | 最大解码长度 |
|---|---|---:|
| 帧数据 `data` | `BINARY(1600)` | 1600 字节 |
| 包数据 `data` | `BINARY(500)` | 500 字节 |

禁止直接拼接二进制内容生成 SQL，应使用驱动参数绑定或经过严格转义的批量写入能力。

#### 4.3.3 数据类型

遥测包和遥测参数使用 `type` 区分实时和延时数据：

| `type` | 说明 |
|---:|---|
| `0` | 延时数据 |
| `1` | 实时数据 |

其他值均视为请求参数错误。

#### 4.3.4 基础数据校验与子表补建

写入前必须校验请求中的基础数据 ID：

```text
satelliteId → b_satellite.id
packageId   → b_package.id
paramId     → b_param.id
```

处理规则：

1. PostgreSQL 中不存在对应基础记录时，该条数据写入失败；
2. PostgreSQL 中存在基础记录时，根据 ID 计算目标子表名；
3. 目标 TDengine 子表不存在时，使用 `CREATE TABLE IF NOT EXISTS` 补建；
4. 子表标签必须使用 PostgreSQL 中的实际主键 ID；
5. 请求中的 ID 只能作为查询和路由条件，不能绕过 PostgreSQL 基础数据校验；
6. 子表补建失败时，不执行该子表对应的数据写入，并返回明确错误。

建议一次批量查询本批次涉及的全部 ID，避免逐条访问 PostgreSQL：

```sql
SELECT id
FROM b_satellite
WHERE id IN (:satelliteIds);

SELECT id
FROM b_package
WHERE id IN (:packageIds);

SELECT id
FROM b_param
WHERE id IN (:paramIds);
```

#### 4.3.5 幂等处理

`X-Request-Id` 用于请求级幂等控制。

建议处理规则：

1. 首次收到 `X-Request-Id` 时记录请求状态和请求体摘要；
2. 相同请求 ID、相同请求体再次提交时，直接返回首次处理结果；
3. 相同请求 ID、不同请求体再次提交时，返回幂等冲突；
4. 请求处理中发生超时，调用方使用相同请求 ID重试；
5. 幂等记录建议保存至少 24 小时，具体时间可根据数据补传周期配置。

可在 PostgreSQL 中增加请求日志表，或使用具备持久化能力的幂等存储。请求日志至少包含：

```text
request_id
api_type
payload_hash
status
total_count
success_count
failed_count
create_at
finish_at
result_summary
```

> 请求级幂等用于防止整个批次被重复执行。  
> 对于跨请求提交的相同遥测点，如需严格去重，还应由调用方保证同一子表下 `insertTime` 的稳定性。

---

### 4.4 卫星帧数据批量写入接口

#### 4.4.1 基本信息

- **接口名称：** 卫星帧数据批量写入
- **请求方式：** `POST`
- **建议路径：** `/platform/telemetry/frame/batch`
- **目标超级表：** `t_frame_data`
- **目标子表：** `t_frame_data_${satelliteId}`

#### 4.4.2 请求示例

```json
{
  "dataList": [
    {
      "satelliteId": 1908838205134737408,
      "insertTime": "2026-07-30T12:30:45.123+08:00",
      "satelliteTime": "2026-07-30T12:30:44.980+08:00",
      "seq": 10001,
      "data": "0102030405060708"
    },
    {
      "satelliteId": 1908838205134737408,
      "insertTime": "2026-07-30T12:30:45.223+08:00",
      "satelliteTime": null,
      "seq": 10002,
      "data": "090a0b0c0d0e0f10"
    },
    {
      "satelliteId": 1908838205134737410,
      "insertTime": "2026-07-30T12:30:46.123+08:00",
      "satelliteTime": "2026-07-30T12:30:45.980+08:00",
      "seq": 20001,
      "data": "1112131415161718"
    }
  ]
}
```

#### 4.4.3 参数说明

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `dataList` | Array | 是 | 待写入帧数据列表，不能为空 |
| `dataList[].satelliteId` | Long | 是 | 卫星 ID，对应 `b_satellite.id` |
| `dataList[].insertTime` | String | 是 | 插入时间，对应 `t_frame_data.insert_time` |
| `dataList[].satelliteTime` | String | 否 | 卫星时间，对应 `t_frame_data.satellite_time` |
| `dataList[].seq` | Integer | 是 | 帧序号，对应 `t_frame_data.seq` |
| `dataList[].data` | String | 是 | 16 进制（Hex）帧数据，解码后最大 1600 字节 |

#### 4.4.4 子表路由

```text
satelliteId = 1908838205134737408
    ↓
校验 b_satellite.id
    ↓
t_frame_data_1908838205134737408
```

子表补建 SQL：

```sql
CREATE TABLE IF NOT EXISTS t_frame_data_${satelliteId}
USING t_frame_data
TAGS (${satelliteId});
```

#### 4.4.5 批量写入 SQL 示例

同一子表的数据应合并写入：

```sql
INSERT INTO t_frame_data_1908838205134737408
VALUES
    (:insertTime1, :data1, :seq1, :satelliteTime1)
    (:insertTime2, :data2, :seq2, :satelliteTime2);
```

一个请求包含多个卫星时，服务端先按 `satelliteId` 分组，再分别执行各子表的批量写入。

---

### 4.5 遥测包数据批量写入接口

#### 4.5.1 基本信息

- **接口名称：** 遥测包数据批量写入
- **请求方式：** `POST`
- **建议路径：** `/platform/telemetry/package/batch`
- **目标超级表：** `t_package_data`
- **目标子表：** `t_package_data_${packageId}_${type}`

#### 4.5.2 请求示例

```json
{
  "dataList": [
    {
      "packageId": 1908838205134737501,
      "type": 1,
      "insertTime": "2026-07-30T12:31:00.100+08:00",
      "satelliteTime": "2026-07-30T12:30:59.980+08:00",
      "data": "0102030405060708"
    },
    {
      "packageId": 1908838205134737501,
      "type": 0,
      "insertTime": "2026-07-30T12:31:00.200+08:00",
      "satelliteTime": "2026-07-30T12:30:58.980+08:00",
      "data": "090a0b0c0d0e0f10"
    },
    {
      "packageId": 1908838205134737502,
      "type": 1,
      "insertTime": "2026-07-30T12:31:00.300+08:00",
      "satelliteTime": null,
      "data": "1112131415161718"
    }
  ]
}
```

#### 4.5.3 参数说明

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `dataList` | Array | 是 | 待写入遥测包数据列表，不能为空 |
| `dataList[].packageId` | Long | 是 | 遥测包 ID，对应 `b_package.id` |
| `dataList[].type` | Integer | 是 | `0` 延时，`1` 实时 |
| `dataList[].insertTime` | String | 是 | 插入时间，对应 `t_package_data.insert_time` |
| `dataList[].satelliteTime` | String | 否 | 卫星时间，对应 `t_package_data.satellite_time` |
| `dataList[].data` | String | 是 | 16 进制（Hex）包数据，解码后最大 500 字节 |

#### 4.5.4 子表路由

```text
packageId = 1908838205134737501
type = 1
    ↓
校验 b_package.id
    ↓
t_package_data_1908838205134737501_1
```

子表补建 SQL：

```sql
CREATE TABLE IF NOT EXISTS t_package_data_${packageId}_${type}
USING t_package_data
TAGS (${packageId}, ${type});
```

#### 4.5.5 批量写入 SQL 示例

```sql
INSERT INTO t_package_data_1908838205134737501_1
VALUES
    (:insertTime1, :data1, :satelliteTime1)
    (:insertTime2, :data2, :satelliteTime2);
```

服务端按以下组合键分组：

```text
packageId + type
```

同一个 `packageId` 的实时数据和延时数据必须写入不同子表，不能混写。

---

### 4.6 遥测参数数据批量写入接口

#### 4.6.1 基本信息

- **接口名称：** 遥测参数数据批量写入
- **请求方式：** `POST`
- **建议路径：** `/platform/telemetry/param/batch`
- **目标超级表：** `t_param_data`
- **目标子表：** `t_param_data_${paramId}_${type}`

#### 4.6.2 请求示例

```json
{
  "dataList": [
    {
      "paramId": 1908838205134737601,
      "type": 1,
      "insertTime": "2026-07-30T12:31:10.100+08:00",
      "satelliteTime": "2026-07-30T12:31:09.980+08:00",
      "data": 25.68
    },
    {
      "paramId": 1908838205134737601,
      "type": 0,
      "insertTime": "2026-07-30T12:31:10.200+08:00",
      "satelliteTime": "2026-07-30T12:31:08.980+08:00",
      "data": 25.72
    },
    {
      "paramId": 1908838205134737602,
      "type": 1,
      "insertTime": "2026-07-30T12:31:10.300+08:00",
      "satelliteTime": null,
      "data": -0.0045
    }
  ]
}
```

#### 4.6.3 参数说明

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `dataList` | Array | 是 | 待写入参数数据列表，不能为空 |
| `dataList[].paramId` | Long | 是 | 参数 ID，对应 `b_param.id` |
| `dataList[].type` | Integer | 是 | `0` 延时，`1` 实时 |
| `dataList[].insertTime` | String | 是 | 插入时间，对应 `t_param_data.insert_time` |
| `dataList[].satelliteTime` | String | 否 | 卫星时间，对应 `t_param_data.satellite_time` |
| `dataList[].data` | Number | 是 | 遥测参数值，对应 `t_param_data.data DOUBLE` |

`data` 校验要求：

1. 必须是 JSON Number，不能传数字字符串；
2. 不允许传 `NaN`、`Infinity`、`-Infinity`；
3. 不允许为 `null`；
4. 超出服务端或 TDengine `DOUBLE` 可处理范围时返回参数错误；
5. 参数值应是完成 `proc_id` 对应处理方法后的最终工程值；原始字节及处理过程不写入 `t_param_data`。

#### 4.6.4 子表路由

```text
paramId = 1908838205134737601
type = 1
    ↓
校验 b_param.id
    ↓
t_param_data_1908838205134737601_1
```

子表补建 SQL：

```sql
CREATE TABLE IF NOT EXISTS t_param_data_${paramId}_${type}
USING t_param_data
TAGS (${paramId}, ${type});
```

#### 4.6.5 批量写入 SQL 示例

```sql
INSERT INTO t_param_data_1908838205134737601_1
VALUES
    (:insertTime1, :data1, :satelliteTime1)
    (:insertTime2, :data2, :satelliteTime2);
```

服务端按以下组合键分组：

```text
paramId + type
```

---

### 4.7 公共响应结构

接口采用批次级结果和明细级结果同时返回。

成功或部分成功响应示例：

```json
{
  "code": 0,
  "message": "processed",
  "requestId": "01J4TD8J9WQ6H5A8K3M2P7R1XZ",
  "totalCount": 3,
  "successCount": 2,
  "failedCount": 1,
  "status": "PARTIAL_SUCCESS",
  "results": [
    {
      "index": 0,
      "success": true,
      "targetTable": "t_package_data_1908838205134737501_1",
      "errorCode": null,
      "errorMessage": null
    },
    {
      "index": 1,
      "success": true,
      "targetTable": "t_package_data_1908838205134737501_0",
      "errorCode": null,
      "errorMessage": null
    },
    {
      "index": 2,
      "success": false,
      "targetTable": null,
      "errorCode": "PACKAGE_NOT_FOUND",
      "errorMessage": "packageId does not exist"
    }
  ]
}
```

字段说明：

| 字段 | 类型 | 说明 |
|---|---|---|
| `code` | Integer | 批次级业务码，`0` 表示请求已完成处理 |
| `message` | String | 批次处理说明 |
| `requestId` | String | 对应 `X-Request-Id` |
| `totalCount` | Integer | 请求数据总数 |
| `successCount` | Integer | 成功写入数量 |
| `failedCount` | Integer | 失败数量 |
| `status` | String | `SUCCESS`、`PARTIAL_SUCCESS` 或 `FAILED` |
| `results` | Array | 数据明细结果，顺序与请求 `dataList` 一致 |
| `results[].index` | Integer | 原请求数组下标，从 0 开始 |
| `results[].success` | Boolean | 当前数据是否成功 |
| `results[].targetTable` | String | 实际写入的 TDengine 子表 |
| `results[].errorCode` | String | 失败错误码 |
| `results[].errorMessage` | String | 失败原因 |

HTTP 状态建议：

| HTTP 状态 | 使用场景 |
|---:|---|
| `200` | 全部成功或部分成功，具体结果查看响应体 |
| `400` | 请求结构错误、列表为空、字段类型错误或批次超限 |
| `401` | 未认证 |
| `403` | 无接口调用权限 |
| `409` | 相同 `X-Request-Id` 对应不同请求体 |
| `429` | 调用频率或并发超过限制 |
| `500` | 服务内部异常 |
| `503` | TDengine 或依赖服务暂时不可用 |

---

### 4.8 批量数据处理流程

```text
接收批量写入请求
  ↓
校验 X-Request-Id 和请求体
  ↓
执行请求级幂等检查
  ├─ 已成功处理且请求体一致 → 返回历史结果
  ├─ 正在处理中 → 返回处理中或重试提示
  └─ 请求 ID 冲突 → 返回 409
  ↓
校验 dataList 数量、字段类型和时间格式
  ↓
帧/包数据执行 16 进制解码和字节长度校验
  ↓
收集本批次涉及的 satelliteId / packageId / paramId
  ↓
批量查询 PostgreSQL 基础数据
  ↓
标记不存在的基础数据 ID
  ↓
根据 ID 和 type 计算目标 TDengine 子表
  ↓
检查并补建合法基础数据对应的缺失子表
  ↓
按目标子表对数据分组
  ↓
检查同一目标子表下重复 insertTime
  ↓
将每组数据按条数或 SQL 大小再次分片
  ↓
执行 TDengine 批量写入
  ↓
记录每条数据的成功或失败状态
  ↓
保存幂等处理结果
  ↓
返回批次汇总及明细结果
```

默认采用“合法数据继续写入、非法数据单条失败”的部分成功模式。

由于一个批次可能涉及多张 TDengine 子表，无法依赖单个本地事务保证整个批次全部成功或全部回滚。因此：

1. 不承诺跨子表的批次原子性；
2. 每个目标子表或每个内部写入分片作为一个执行单元；
3. 某个分组写入失败时，不回滚已经成功写入的其他分组；
4. 响应中必须返回失败数据下标，便于调用方精准补传；
5. 调用方补传时应提交失败数据，并使用新的请求 ID；
6. 整个原始请求因网络超时而结果未知时，应使用原请求 ID 重试。

---

### 4.9 批量分组与写入策略

#### 4.9.1 分组键

| 数据类型 | 分组键 | 目标子表 |
|---|---|---|
| 帧数据 | `satelliteId` | `t_frame_data_${satelliteId}` |
| 包数据 | `packageId + type` | `t_package_data_${packageId}_${type}` |
| 参数数据 | `paramId + type` | `t_param_data_${paramId}_${type}` |

#### 4.9.2 执行建议

1. 保留原始数组下标，确保响应结果可与请求逐条对应；
2. 基础数据校验、子表补建和数据写入均按去重后的 ID 或表名批量执行；
3. 同一子表内的数据按 `insertTime` 升序排列后写入；
4. 每个分组达到内部批次上限时拆分执行；
5. 使用数据库连接池，限制并发写入线程数；
6. 相同目标子表的写入任务应避免无序高并发，降低时间戳冲突和写入竞争；
7. 记录 TDengine 执行耗时、写入条数、失败条数和目标子表数量；
8. 不在日志中输出完整 16 进制数据，只记录请求 ID、数据长度和摘要；
9. TDengine 写入失败时记录可重试错误和不可重试错误；
10. 对连接中断、服务繁忙等临时错误可执行有限次数重试；参数错误和基础数据不存在不自动重试。

---

### 4.10 错误码

| 错误码 | 说明 | 是否建议重试 |
|---|---|---:|
| `INVALID_REQUEST` | 请求体结构不正确 | 否 |
| `EMPTY_DATA_LIST` | `dataList` 为空 | 否 |
| `BATCH_SIZE_EXCEEDED` | 批次条数超过限制 | 拆分后重试 |
| `PAYLOAD_TOO_LARGE` | 请求体超过限制 | 拆分后重试 |
| `INVALID_TIMESTAMP` | 时间格式错误或缺少时区 | 否 |
| `DUPLICATE_TIMESTAMP_IN_BATCH` | 同一目标子表内存在重复 `insertTime` | 否 |
| `INVALID_HEX` | 二进制数据不是合法 16 进制字符串 | 否 |
| `FRAME_DATA_TOO_LONG` | 帧数据解码后超过 1600 字节 | 否 |
| `PACKAGE_DATA_TOO_LONG` | 包数据解码后超过 500 字节 | 否 |
| `INVALID_TYPE` | `type` 不是 0 或 1 | 否 |
| `INVALID_PARAM_VALUE` | 参数值不是合法有限数值 | 否 |
| `SATELLITE_NOT_FOUND` | `satelliteId` 不存在 | 基础数据同步后重试 |
| `PACKAGE_NOT_FOUND` | `packageId` 不存在 | 基础数据同步后重试 |
| `PARAM_NOT_FOUND` | `paramId` 不存在 | 基础数据同步后重试 |
| `SUBTABLE_CREATE_FAILED` | TDengine 子表补建失败 | 是 |
| `TDENGINE_WRITE_FAILED` | TDengine 数据写入失败 | 视错误类型 |
| `IDEMPOTENCY_CONFLICT` | 相同请求 ID 对应不同请求体 | 否 |
| `DEPENDENCY_UNAVAILABLE` | PostgreSQL 或 TDengine 暂时不可用 | 是 |

---

### 4.11 数据一致性要求

1. 所有遥测数据必须先存在对应 PostgreSQL 基础数据，再写入 TDengine；
2. 帧数据的 `satelliteId` 必须对应 `b_satellite.id`；
3. 包数据的 `packageId` 必须对应 `b_package.id`；
4. 参数数据的 `paramId` 必须对应 `b_param.id`；
5. 包数据和参数数据的 `type` 必须同时用于子表名和 TDengine 标签；
6. 服务端计算的子表名必须与第 1.5 节命名规则完全一致；
7. 不接受调用方直接传入 TDengine 表名，避免越权写表和 SQL 注入；
8. `insertTime` 必须由调用方稳定生成，不应在每次重试时改变；
9. `satelliteTime` 缺失时写入 `NULL`，不得使用当前服务器时间冒充卫星时间；
10. 帧数据和包数据必须先完成 16 进制解码，写入的是原始二进制内容；
11. 参数数据写入的是完成处理后的工程值，数据类型为 `DOUBLE`；
12. 子表补建必须使用 `IF NOT EXISTS`，保证并发调用时幂等；
13. 部分成功响应必须准确返回失败记录，不能仅返回批次总失败；
14. 请求处理结果必须与 `X-Request-Id` 绑定，支持结果查询和安全重试；
15. 业务日志、审计日志和监控指标中不得记录完整遥测二进制内容。

---

### 4.12 安全与监控要求

安全要求：

1. API 必须进行身份认证和接口权限校验；
2. 调用方只能写入授权数据来源或授权卫星范围的数据；
3. 对请求频率、并发数、批次大小和请求体大小进行限制；
4. 表名只能由服务端根据已校验的数字 ID 和固定规则生成；
5. SQL 值必须使用参数绑定，禁止直接拼接请求字段；
6. 对异常调用、连续失败、超大请求和幂等冲突记录审计日志。

建议监控指标：

| 指标 | 说明 |
|---|---|
| `telemetry_ingest_requests_total` | 接口请求总数 |
| `telemetry_ingest_points_total` | 接收数据点总数 |
| `telemetry_ingest_success_total` | 成功写入数据点数量 |
| `telemetry_ingest_failed_total` | 写入失败数据点数量 |
| `telemetry_ingest_latency_ms` | 批量接口处理耗时 |
| `telemetry_tdengine_write_latency_ms` | TDengine 写入耗时 |
| `telemetry_subtable_create_total` | 自动补建子表数量 |
| `telemetry_idempotent_hit_total` | 幂等命中次数 |
| `telemetry_dependency_error_total` | PostgreSQL 或 TDengine 依赖异常次数 |

告警建议：

- 连续多个批次写入失败；
- TDengine 写入延迟持续升高；
- 单位时间失败率超过阈值；
- 子表补建失败；
- 基础数据不存在错误突然增加；
- 接口积压、线程池或连接池使用率超过阈值。

