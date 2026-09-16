# 判读规则发布接口（一键发布）说明

## 1. 接口概览

- **URL**：`POST /api/v1/judge/rules/publish`
- **方法**：`POST`
- **鉴权**：需要 JWT 登录（已过鉴权的路由组），后端二次鉴权。
- **功能**：一站式发布。服务端先对传入的规则树做结构与数值校验，校验通过后直接保存（新增规则或覆盖已有规则草稿）并发布，**无需前端再额外调用** `POST /api/v1/judge/rules/:id/publish`。
- **幂等说明**：
  - `ruleId` 为空 → 视为**新增**规则，后端自动生成 `ruleCode` 与草稿，再发布；
  - `ruleId` 非空 → 视为**编辑已有规则**，覆盖其草稿后再发布（`ruleCode` 保持不变）。

> 源码位置：
> - 路由：`backend/internal/modules/judge/handler.go`（`PublishDirect`）
> - 入参 DTO：`backend/internal/modules/judge/dto.go`（`PublishRuleReq` / `PublishRuleResult`）
> - 领域模型：`backend/internal/modules/judge/rule/model.go`
> - 校验逻辑：`backend/internal/modules/judge/rule/validator.go`

---

## 2. 请求体（Request Body）字段说明

顶层为 `PublishRuleReq`，整体字段如下：

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `ruleId` | `string` | 否 | 已有规则的主键 ID（雪花 ID 字符串）。为空表示新增；非空表示覆盖该规则草稿后发布。`ruleId` 非空时后端会忽略请求中的 `ruleCode`（编码不变）。 |
| `ruleCode` | `string` | 否 | 规则业务编码，最大 128 字符。`ruleId` 为空且本字段为空时，由后端按 `RULE_<unix-nano>` 自动生成；`ruleId` 非空时本字段无效。 |
| `ruleName` | `string` | **是** | 规则名称，最大 256 字符。 |
| `priority` | `int` | 否 | 优先级数值，整数。数值越大优先级越高，用于多条规则命中时的排序。默认 0。 |
| `missingDataPolicy` | `string` | 否 | 缺数处理策略，枚举见下文。默认 `"ON_ACCESS"`。 |
| `ruleTree` | `object` | **是** | 判读条件树（规则核心逻辑），结构见第 4 节。 |
| `satelliteCode` | `string` | 否 | 目标卫星的业务编码，最大 32 字符。后端按 `b_satellite.satellite_code` 反查 `satellite_id` 落库；空值或查不到时 `satellite_id` 保持 NULL（向后兼容存量规则）。仅用于归属标记，规则执行本身只依赖 `parameterCode`。 |

### 2.1 `missingDataPolicy` 枚举

| 值 | 含义 |
|----|------|
| `ON_ACCESS` | 访问到即判读（缺数时不强制阻塞，按现状处理，默认值）。 |
| `REQUIRE_ALL` | 要求所有相关参数数据齐备才进行判读，缺数则不执行。 |

---

## 3. 响应体（Response Body）字段说明

成功时 HTTP 状态码为 `200`，返回 `PublishRuleResult`：

| 字段 | 类型 | 说明 |
|------|------|------|
| `valid` | `boolean` | 校验是否通过。`false` 时不写库，并附带 `errors` 列表。 |
| `errors` | `array<string>` | 校验未通过时的错误信息数组（仅在 `valid=false` 时出现）。 |
| `ruleId` | `string` | 规则主键 ID（新增时由后端返回，编辑时回传传入的 `ruleId`）。 |
| `revisionId` | `string` | 本次发布的修订版本号（revision）。 |
| `retiredRevisionId` | `string` | 被退役（替换）的旧发布版本号；首次发布时不存在此字段。 |

> 注意：校验失败时（如条件树不合法、参数不在白名单内），HTTP 仍返回 `200`，业务状态通过 `valid=false` + `errors` 表达；只有在请求体 JSON 无法解析、或 `ruleId` 非法时返回 `400`，规则不存在返回 `404`。

---

## 4. `ruleTree` 条件树结构

条件树是一个递归节点结构。**每个节点都是一个 `RuleNode` 对象**，通过 `type` 区分是条件（`CONDITION`）还是分组（`GROUP`）。

### 4.1 通用节点字段 `RuleNode`

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `id` | `string` | **是** | 节点唯一标识，前端生成，用于前端定位/回显；**不可为空**。 |
| `type` | `string` | **是** | 节点类型，枚举：`"GROUP"` 或 `"CONDITION"`（大小写不敏感，后端会统一转大写）。 |
| `negated` | `boolean` | 否 | 是否取反。为 `true` 时整节点逻辑取反（GROUP 整组取反 / CONDITION 单条件取反）。默认 `false`。 |
| `group` | `object` | 条件见下 | 当 `type="GROUP"` 时必填，见 4.3。 |
| `condition` | `object` | 条件见下 | 当 `type="CONDITION"` 时必填，见 4.2。 |

> 校验约束（来自 `validator.go`，发布时强制执行）：
> - 树深度不可超过上限（`MaxTreeDepth`）；
> - 总节点数不可超过上限（`MaxTreeNodes`）；
> - 每个 GROUP 子节点数不可超过上限（`MaxGroupChildren`），且不能为空；
> - 每个节点必须含 `id`；
> - 参数编码长度不可超过 `MaxParameterCodeLen`。

### 4.2 条件节点 `ConditionNode`（`type="CONDITION"` 时由 `condition` 承载）

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `left` | `object` | **是** | 左操作数，引用一个参数。结构：`{ "parameterCode": "参数编码" }`，其中 `parameterCode` 为必填非空字符串（发布时必须在 `b_param` 白名单内且启用）。 |
| `operator` | `string` | **是** | 比较算子，取值见第 5 节完整枚举。 |
| `params` | `object` | 否 | 算子入参命名空间，键为 `v01`/`v02`/`v03`（字符串类型），含义随算子不同而不同，详见第 5 节。无需入参的算子可省略或传空对象。 |

示例：
```json
{
  "id": "c1",
  "type": "CONDITION",
  "condition": {
    "left": { "parameterCode": "VOLTAGE_01" },
    "operator": "gte",
    "params": { "v01": "80" }
  }
}
```

### 4.3 分组节点 `GroupNode`（`type="GROUP"` 时由 `group` 承载）

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `connector` | `string` | **是** | 连接词（子节点间逻辑关系），枚举：`"ALL"`（逻辑与，全部满足）或 `"ANY"`（逻辑或，任一满足）。 |
| `children` | `array` | **是** | 子节点数组，元素为 `RuleNode`（可嵌套 GROUP 或 CONDITION），**不能为空**，且数量不超过上限。 |

示例（嵌套）：
```json
{
  "id": "g1",
  "type": "GROUP",
  "group": {
    "connector": "ALL",
    "children": [
      { "id": "c1", "type": "CONDITION", "condition": { "left": { "parameterCode": "VOLTAGE_01" }, "operator": "gte", "params": { "v01": "80" } } },
      { "id": "g2", "type": "GROUP", "group": { "connector": "ANY", "children": [
        { "id": "c2", "type": "CONDITION", "condition": { "left": { "parameterCode": "TEMP_01" }, "operator": "in_range", "params": { "v01": "0", "v02": "10" } } }
      ] } }
    ]
  }
}
```

---

## 5. 操作符（operator）完整枚举

`operator` 共 **11 种**，按功能父类分组。所有入参 `params` 的键为字符串 `"v01"` / `"v02"` / `"v03"`（仅出现该算子实际需要的键），值均为字符串形式数值/列表。

### 5.1 计数类

| 算子 | 说明 | `params` 含义 | 校验规则 |
|------|------|--------------|----------|
| `mod_add` | 模加（周期计数）：满足 `(v - v02) % v01 == 0` 且 `v ∈ [v02, v03]`。 | `v01`=步长；`v02`=下限；`v03`=上限 | 三者均必填且为有限数值；步长必须 `> 0`；下限不可大于上限。 |

### 5.2 阈值类

| 算子 | 说明 | `params` 含义 | 校验规则 |
|------|------|--------------|----------|
| `in_range` | 范围内（闭区间）：`v01 ≤ v ≤ v02`。 | `v01`=下限；`v02`=上限 | 两者均必填且为有限数值；下限不可大于上限。 |
| `out_of_range` | 范围外（开区间补集）：`v < v01` 或 `v > v02`。 | `v01`=下限；`v02`=上限 | 同 `in_range`。 |
| `gte` | 大于等于：`v ≥ v01`。 | `v01`=设定值 | 必填且为有限数值。 |
| `lte` | 小于等于：`v ≤ v01`。 | `v01`=设定值 | 必填且为有限数值。 |

### 5.3 状态类

| 算子 | 说明 | `params` 含义 | 校验规则 |
|------|------|--------------|----------|
| `in_values` | 给定值命中：`v` 命中集合（`v01` 以英文逗号 `,` 分隔的多个数值之一）。 | `v01`=设定值列表（逗号分隔） | 必填且非空；拆分后每个元素必须是合法有限数值；至少含一个合法数值。 |
| `not_in_values` | 给定值未命中：`v` 不在 `v01` 集合中。 | `v01`=设定值列表（逗号分隔） | 同 `in_values`。 |

### 5.4 趋势类（本期占位实现）

| 算子 | 说明 | `params` 含义 |
|------|------|--------------|
| `increasing` | 递增（趋势类）。本期后端占位实现，永远返回 `true`，待接入历史窗口。 | 无入参。 |
| `decreasing` | 递减（趋势类）。本期后端占位实现，永远返回 `true`。 | 无入参。 |

### 6.5 更新类

| 算子 | 说明 | `params` 含义 |
|------|------|--------------|
| `update` | 更新（更新类）。后端常量实现，永远返回 `true`。 | 无入参。 |
| `skip_update` | 不更新（更新类）。后端常量实现，永远返回 `false`。 | 无入参。 |

> 说明：`increasing` / `decreasing` / `update` / `skip_update` 不接受任何 `params`，传参会被忽略。

---

## 7. 完整请求示例

```json
{
  "ruleId": "",
  "ruleCode": "RULE_BATTERY_VOLTAGE",
  "ruleName": "电池电压综合判读",
  "priority": 10,
  "missingDataPolicy": "ON_ACCESS",
  "satelliteCode": "SAT-001",
  "ruleTree": {
    "id": "root",
    "type": "GROUP",
    "group": {
      "connector": "ALL",
      "children": [
        {
          "id": "c1",
          "type": "CONDITION",
          "condition": {
            "left": { "parameterCode": "VOLTAGE_01" },
            "operator": "gte",
            "params": { "v01": "80" }
          }
        },
        {
          "id": "c2",
          "type": "CONDITION",
          "condition": {
            "left": { "parameterCode": "TEMP_01" },
            "operator": "in_range",
            "params": { "v01": "0", "v02": "10" }
          }
        },
        {
          "id": "c3",
          "type": "CONDITION",
          "negated": true,
          "condition": {
            "left": { "parameterCode": "STATUS_01" },
            "operator": "in_values",
            "params": { "v01": "3,4,5" }
          }
        },
        {
          "id": "g_sub",
          "type": "GROUP",
          "group": {
            "connector": "ANY",
            "children": [
              {
                "id": "c4",
                "type": "CONDITION",
                "condition": {
                  "left": { "parameterCode": "CYCLE_01" },
                  "operator": "mod_add",
                  "params": { "v01": "2", "v02": "0", "v03": "10" }
                }
              }
            ]
          }
        }
      ]
    }
  }
}
```

### 7.1 对应响应示例（成功）

```json
{
  "valid": true,
  "ruleId": "1881234567890123456",
  "revisionId": "1881234567890123457",
  "retiredRevisionId": "1881234567890123000"
}
```

### 7.2 对应响应示例（校验失败，HTTP 仍为 200）

```json
{
  "valid": false,
  "errors": [
    "CONDITION id=c1 操作符不合法: GT",
    "CONDITION id=c2 参数 TEMP_99 不在白名单内"
  ]
}
```

---

## 8. 常见错误码

| HTTP 状态 | 业务错误码 | 含义 |
|-----------|-----------|------|
| 400 | `40010` (CodeInvalidRequest) | 请求体 JSON 解析失败。 |
| 400 | `40000` (CodeInvalidArgument) | 参数错误（如 `ruleId` 非法）。 |
| 404 | `40401` (CodeRuleNotFound) | 编辑发布时 `ruleId` 对应规则不存在。 |
| 409 | `40901` (CodeRuleConflict) | `ruleCode` 冲突。 |
| 409 | `40902` (CodeRuleInvalidStatus) | 当前状态不允许该操作。 |
| 500 | `50010` (CodeCompileFailed) | 条件树编译失败。 |
| 500 | `50000` (CodeInternal) | 内部错误。 |
| 503 | `50300` (CodeDependencyUnavailable) | Redis / PostgreSQL 不可用。 |

---

## 9. 注意事项

1. 所有 `params` 值均以**字符串**形式传输（如 `"80"`、`"0,10"`），后端按有限数值/列表解析校验。
2. 发布时后端会校验 `condition.left.parameterCode` 必须在已启用的参数白名单内，否则返回 `valid=false`。
3. `ruleId` 与 `ruleCode` 二选一用于定位规则；编辑已有规则时传 `ruleId` 即可，`ruleCode` 会被忽略。
4. 趋势类（`increasing`/`decreasing`）与更新类（`update`/`skip_update`）为占位/常量实现，当前版本语义固定，请谨慎用于生产判读。
5. `satelliteCode` 仅作归属标记，不影响规则执行逻辑；规则执行只依赖 `parameterCode`。
