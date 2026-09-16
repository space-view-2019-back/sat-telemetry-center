# Go 宿主函数 + Expr 条件树判读引擎设计说明（PostgreSQL / NUMBER-only）

> 版本定位：条件树录入 + 固定槽位编译 + Expr 执行  
> 适用场景：数据中心持续推送设备参数，判读中心基于参数当前值、上一值和组合条件完成实时判读。  
> 技术说明：本文不再使用 JavaScript VM。业务层仍可将其称为“表达式判读引擎”，实际执行技术固定为 Expr。
> 数据约束：进入判读中心的参数值只有 `NUMBER` 类型，统一标准化为 Go `float64`；规则常量也只有数值类型。
> 数据库约束：关系数据库固定使用 PostgreSQL。

---

## 1. 文档目标

本文给出一套完整、可落地的判读引擎设计，覆盖：

1. 前端条件树规则设计器；
2. 规则树的数据结构；
3. 规则校验、规范化和固定槽位分配；
4. Expr 编译和 Go 宿主函数注册；
5. Redis 中 `current`、`previous` 状态维护；
6. PostgreSQL 中规则主表、修订版本、依赖、作用域、Outbox 和判读结果表；
7. 每张表的用途、写入时机、读取方和数据生命周期；
8. 规则发布、加载、缓存和失效；
9. 数据到达后的完整处理流程；
10. `PASS`、`FAIL`、`UNKNOWN`、`ERROR` 状态语义；
11. 并发、安全、可观测性和测试范围。

本文的数据边界固定为：

```text
参数数据类型：
    只有 NUMBER

Go 运行时类型：
    float64

PostgreSQL 数值类型：
    DOUBLE PRECISION

Expr 常量类型：
    float64 数值字面量

表达式最终结果：
    bool
```

这里的 `bool` 只用于表达式结果和结果表中的 `matched` 字段，不代表输入参数支持 BOOLEAN 类型。

核心目标：

```text
普通用户：
    通过条件树界面编辑规则，不接触代码

规则发布：
    后端将条件树编译成固定槽位 Expr 表达式

规则执行：
    使用内存快照和 Go 宿主函数完成高频数值判读

规则治理：
    PostgreSQL 持久化
    版本不可变
    依赖明确
    结果可审计
    索引可重建
```

## 2. 总体架构

```text
┌──────────────────────────────┐
│       可视化条件树设计器       │
│ 数值参数 + 当前/上一值 + 比较   │
│ 全部满足 / 任一满足 / 否定      │
└──────────────┬───────────────┘
               │ RuleTree JSON
               ▼
┌──────────────────────────────┐
│          规则发布服务          │
│ 结构校验 / 数值校验 / 依赖提取 │
│ 固定槽位 / 表达式生成 / Expr编译│
└──────────────┬───────────────┘
               │ 不可变修订版本
               ▼
┌──────────────────────────────┐
│        PostgreSQL 规则存储     │
│ 规则 / 修订 / 依赖 / 作用域     │
│ Outbox / 判读结果               │
└──────────────┬───────────────┘
               │ 发布事件
               ▼
┌──────────────────────────────┐
│       Redis 规则倒排索引        │
│ 参数编码 → 已发布 revisionID    │
└──────────────────────────────┘

数据中心 Push NUMBER 数据
        │
        ▼
Go 标准化为 float64
        │
        ▼
Redis 原子维护 current / previous
        │
        ▼
参数编码查询规则倒排索引
        │
        ▼
RuleCache 加载规则修订版本
        │
        ▼
ProgramCache 获取 Expr Program
        │
        ▼
批量读取依赖并构造 JudgeEnv
        │
        ▼
Go 数值宿主函数 + Expr 执行
        │
        ▼
PASS / FAIL / UNKNOWN / ERROR
        │
        ▼
PostgreSQL 持久化判读结果
```

## 3. 为什么使用条件树而不是让用户编辑表达式

最终执行表达式可能是：

```text
eq(C[0], 10.0) || (eq(C[1], 1.0) && eq(C[2], 2.0))
```

但普通用户不应直接编辑这类内容。

前端应展示为：

```text
任一满足：

    主温度的当前值 等于 10

    或者

    全部满足：
        温度状态的当前值 等于 1
        备用温度的当前值 等于 2
```

条件树的优势：

```text
不要求用户理解编程语法
不会出现括号不匹配
不会出现非法函数
不会出现动态变量和任意代码
天然对应规则 AST
天然支持嵌套 AND / OR
容易生成自然语言说明
容易做数据类型约束
容易转换成固定槽位
容易进行版本比较和审计
```

前端可以提供“高级信息”只读区域，显示系统生成的表达式，但不能将其作为生产发布的可信输入。

---

## 4. 核心设计原则

1. **条件树是规则的权威业务模型。**
2. **可读表达式和槽位表达式都是条件树的编译产物。**
3. **生产发布接口不信任前端提交的表达式和槽位映射。**
4. **后端必须根据条件树重新生成表达式、依赖和槽位。**
5. **所有输入参数只有 NUMBER 类型，并在进入判读中心时转换为 `float64`。**
6. **规则常量只允许有限 `float64`，拒绝 `NaN`、正无穷和负无穷。**
7. **PostgreSQL 使用 `DOUBLE PRECISION` 保存需要落库的参数快照数值，使用 `JSONB` 保存规则树和编译产物。**
8. **Redis 只维护参数状态和规则倒排索引，不保存 Expr Program。**
9. **宿主函数只访问本次判读的内存环境，不能查询 Redis、PostgreSQL 或网络。**
10. **规则发布修订版本不可变，执行必须记录明确的 `revisionID`。**
11. **Expr Program 编译一次并缓存，执行时只传入本次环境。**
12. **数据缺失不能隐式当作 `false`。**
13. **条件顺序需要保留，因为 `ON_ACCESS` 策略下短路顺序具有业务语义。**
14. **所有发布、禁用和作用域变化通过 PostgreSQL 事务 Outbox 驱动索引与缓存更新。**
15. **结果表中的 `matched BOOLEAN` 是判读结果字段，不是参数数据类型。**

## 5. 前端条件树模型

### 5.1 节点类型

第一版只需要两类节点：

```text
GROUP
CONDITION
```

`GROUP` 表示逻辑组合：

```text
ALL：
    全部满足，对应 &&

ANY：
    任一满足，对应 ||
```

`CONDITION` 表示一个数值判断。

否定建议使用节点字段：

```text
negated = true
```

避免第一版引入额外的 `NOT` 节点类型。

---

### 5.2 Go 数据结构

由于输入值只有 NUMBER，常量不再携带 `dataType`，直接使用 `float64`。

```go
package judgerule

type NodeType string

const (
    NodeTypeGroup     NodeType = "GROUP"
    NodeTypeCondition NodeType = "CONDITION"
)

type GroupConnector string

const (
    ConnectorAll GroupConnector = "ALL"
    ConnectorAny GroupConnector = "ANY"
)

type AccessType string

const (
    AccessCurrent  AccessType = "CURRENT"
    AccessPrevious AccessType = "PREVIOUS"
)

type OperandType string

const (
    OperandConstant  OperandType = "CONSTANT"
    OperandParameter OperandType = "PARAMETER"
)

type CompareOperator string

const (
    OperatorEQ      CompareOperator = "EQ"
    OperatorNEQ     CompareOperator = "NEQ"
    OperatorGT      CompareOperator = "GT"
    OperatorGTE     CompareOperator = "GTE"
    OperatorLT      CompareOperator = "LT"
    OperatorLTE     CompareOperator = "LTE"
    OperatorBetween CompareOperator = "BETWEEN"
    OperatorOutside CompareOperator = "OUTSIDE"
)

type RuleNode struct {
    ID       string   `json:"id"`
    Type     NodeType `json:"type"`
    Negated  bool     `json:"negated,omitempty"`
    Group    *GroupNode `json:"group,omitempty"`
    Condition *ConditionNode `json:"condition,omitempty"`
}

type GroupNode struct {
    Connector GroupConnector `json:"connector"`
    Children  []RuleNode      `json:"children"`
}

type ParameterOperand struct {
    AccessType    AccessType `json:"accessType"`
    ParameterCode string     `json:"parameterCode"`
}

type RightOperand struct {
    Type      OperandType       `json:"type"`
    Constant  *float64          `json:"constant,omitempty"`
    Parameter *ParameterOperand `json:"parameter,omitempty"`
}

type ConditionNode struct {
    Left     ParameterOperand `json:"left"`
    Operator CompareOperator  `json:"operator"`

    Right *RightOperand `json:"right,omitempty"`

    Lower *float64 `json:"lower,omitempty"`
    Upper *float64 `json:"upper,omitempty"`
}
```

---

### 5.3 条件树 JSON 示例

业务规则：

```text
TEMP001 当前值等于 10
或者
TEMP003 当前值等于 1 且 TEMP002 当前值等于 2
```

条件树：

```json
{
  "id": "ROOT",
  "type": "GROUP",
  "group": {
    "connector": "ANY",
    "children": [
      {
        "id": "COND-001",
        "type": "CONDITION",
        "condition": {
          "left": {
            "accessType": "CURRENT",
            "parameterCode": "TEMP001"
          },
          "operator": "EQ",
          "right": {
            "type": "CONSTANT",
            "constant": 10.0
          }
        }
      },
      {
        "id": "GROUP-002",
        "type": "GROUP",
        "group": {
          "connector": "ALL",
          "children": [
            {
              "id": "COND-003",
              "type": "CONDITION",
              "condition": {
                "left": {
                  "accessType": "CURRENT",
                  "parameterCode": "TEMP003"
                },
                "operator": "EQ",
                "right": {
                  "type": "CONSTANT",
                  "constant": 1.0
                }
              }
            },
            {
              "id": "COND-004",
              "type": "CONDITION",
              "condition": {
                "left": {
                  "accessType": "CURRENT",
                  "parameterCode": "TEMP002"
                },
                "operator": "EQ",
                "right": {
                  "type": "CONSTANT",
                  "constant": 2.0
                }
              }
            }
          ]
        }
      }
    ]
  }
}
```

## 6. 前端录入规则

### 6.1 普通用户可见字段

条件行：

```text
[参数] [当前值/上一值] [比较方式] [固定值/另一个参数]
```

示例：

```text
主温度 | 当前值 | 大于等于 | 固定值 80℃
```

条件组：

```text
全部满足
任一满足
```

支持：

```text
添加条件
添加条件组
删除条件
复制条件
拖动调整顺序
折叠条件组
自然语言预览
模拟数据试运行
```

---

### 6.2 前端不应开放的能力

普通用户不能直接录入：

```text
Expr 源代码
C[0] / P[0] 槽位
函数名
任意变量
任意数组下标
任意脚本
自定义函数
```

管理员高级区域可以只读查看：

```text
可读表达式
固定槽位表达式
依赖列表
槽位映射
Checksum
编译器版本
```

---

### 6.3 前端提交内容

前端提交：

```json
{
  "ruleCode": "RULE_TEMP_ALARM_001",
  "ruleName": "温度与状态组合判读",
  "priority": 100,
  "missingDataPolicy": "ON_ACCESS",
  "scope": [
    {
      "scopeType": "DEVICE",
      "scopeValue": "DEVICE-01"
    }
  ],
  "ruleTree": {}
}
```

前端可以附带预览表达式，但后端必须忽略或仅用于诊断：

```json
{
  "clientPreviewExpression": "..."
}
```

生产编译结果必须由服务端重新生成。

---

## 7. 表达式编译产物

同一个规则修订版本保存四层内容：

```text
rule_tree_json：
    权威业务模型

readable_expression：
    便于技术人员阅读和审计

slot_expression：
    实际交给 Expr 编译的表达式

slot_mapping_json：
    parameterCode 与 C/P 下标映射
```

所有条件值都是 NUMBER，不再保存参数值类型。

### 7.1 可读表达式

```text
eq(current("TEMP001"), 10.0) ||
(
    eq(current("TEMP003"), 1.0) &&
    eq(current("TEMP002"), 2.0)
)
```

该表达式主要用于展示和审计，不直接执行。

### 7.2 固定槽位表达式

```text
eq(C[0], 10.0) ||
(
    eq(C[2], 1.0) &&
    eq(C[1], 2.0)
)
```

### 7.3 槽位映射

```json
{
  "currentSlots": [
    {
      "slotIndex": 0,
      "parameterCode": "TEMP001"
    },
    {
      "slotIndex": 1,
      "parameterCode": "TEMP002"
    },
    {
      "slotIndex": 2,
      "parameterCode": "TEMP003"
    }
  ],
  "previousSlots": []
}
```

槽位按参数编码排序，因此表达式生成器必须使用最终映射生成下标，不能按照前端节点出现顺序猜测槽位。

## 8. 固定槽位分配规则

推荐槽位分组：

```text
C：
    当前值槽位

P：
    上一值槽位
```

推荐排序：

```text
CurrentCodes：
    parameterCode 字典序排序

PreviousCodes：
    parameterCode 字典序排序
```

例如：

```text
current:
    TEMP001 → C[0]
    TEMP002 → C[1]
    TEMP003 → C[2]

previous:
    TEMP001 → P[0]
```

优势：

```text
同一依赖集合的槽位映射稳定
不依赖前端节点 ID
不依赖数据库自增 ID
不同服务节点生成结果一致
便于计算 Checksum
便于测试和回放
```

需要保留条件树中的子节点顺序，因为短路顺序属于表达式语义。

---

## 9. NUMBER-only 数据标准化

进入判读中心的数据只有一种业务类型：

```text
NUMBER
```

Go 内部统一为：

```text
float64
```

不允许在表达式执行阶段继续处理：

```text
int
int32
int64
uint
float32
json.Number
string 数字
```

这些源类型必须在事件入口完成转换。

```go
type NormalizedValue float64

func NormalizeNumber(
    source any,
) (float64, error) {
    var number float64

    switch value := source.(type) {
    case float64:
        number = value

    case float32:
        number = float64(value)

    case int:
        number = float64(value)

    case int32:
        number = float64(value)

    case int64:
        number = float64(value)

    case json.Number:
        parsed, err :=
            value.Float64()
        if err != nil {
            return 0, err
        }

        number = parsed

    default:
        return 0, fmt.Errorf(
            "unsupported NUMBER source type: %T",
            source,
        )
    }

    if math.IsNaN(number) ||
        math.IsInf(number, 0) {
        return 0, fmt.Errorf(
            "NUMBER must be finite",
        )
    }

    return number, nil
}
```

规则中的固定常量也统一为 `float64`：

```text
10    → 10.0
-2    → -2.0
0.25  → 0.25
```

### 9.1 浮点相等说明

`eq()` 使用 `float64` 精确相等。

适合：

```text
状态码 0、1、2
枚举型数值
整数计数
来源保证精确的小数
```

连续测量值更推荐：

```text
between(value, target - tolerance, target + tolerance)
```

后续也可以增加：

```text
approxEq(value, target, tolerance)
```

前端对于连续物理量选择“等于”时，应提示用户配置容差。

## 10. 运行时固定槽位环境

由于参数只有 NUMBER，`JudgeValue.Value` 直接使用 `float64`。

```go
type JudgeValue struct {
    ParameterCode string
    Value         float64

    Exists    bool
    QualityOK bool

    EventID    string
    Sequence   int64
    SampleTime time.Time

    ReasonCode string
}

type JudgeEnv struct {
    C []JudgeValue
    P []JudgeValue
}
```

Expr 运行时只接收：

```text
C：
    当前值槽位

P：
    上一值槽位
```

不向表达式暴露：

```text
Redis 客户端
PostgreSQL 连接
HTTP 客户端
日志客户端
系统环境变量
业务服务对象
```

## 11. Go 宿主函数规范

### 11.1 比较函数

```text
eq(left, right)
neq(left, right)
gt(left, right)
gte(left, right)
lt(left, right)
lte(left, right)
```

### 11.2 范围函数

```text
between(value, lower, upper)
outside(value, lower, upper)
```

默认闭区间：

```text
[lower, upper]
```

### 11.3 聚合函数

第一版条件树通过嵌套 `ALL`、`ANY` 表达逻辑，不必提供 `and()`、`or()`。

需要“N 个条件至少满足 M 个”时，可扩展：

```text
nOfM(required, condition...)
```

但该函数的所有参数通常会先求值，不适合依赖短路隐藏缺失数据。第一版建议暂不开放给普通用户。

---

## 12. UNKNOWN 与 ERROR 边界

宿主函数遇到以下情况时返回 `UNKNOWN`：

```text
槽位对应的 current 不存在
槽位对应的 previous 不存在
数据质量无效
```

以下问题属于 `ERROR`，不能伪装为 `UNKNOWN`：

```text
事件值无法标准化为 float64
出现 NaN 或 Infinity
槽位下标越界
生成器产生非法表达式
Expr 编译或运行异常
```

定义业务缺失异常：

```go
type UnknownError struct {
    ReasonCode    string
    ParameterCode string
    Message       string
}

func (e *UnknownError) Error() string {
    return e.Message
}
```

读取槽位：

```go
func requireJudgeValue(
    value JudgeValue,
) (float64, error) {
    if !value.Exists {
        return 0, &UnknownError{
            ReasonCode:    "VALUE_MISSING",
            ParameterCode: value.ParameterCode,
            Message:       "required value is missing",
        }
    }

    if !value.QualityOK {
        return 0, &UnknownError{
            ReasonCode:    "INVALID_QUALITY",
            ParameterCode: value.ParameterCode,
            Message:       "required value quality is invalid",
        }
    }

    if math.IsNaN(value.Value) ||
        math.IsInf(value.Value, 0) {
        return 0, fmt.Errorf(
            "parameter %s is not finite",
            value.ParameterCode,
        )
    }

    return value.Value, nil
}
```

## 13. 数值宿主函数实现

### 13.1 解析右操作数

右操作数可以是固定 `float64`，也可以是另一个 `JudgeValue`。

```go
func resolveNumber(
    value any,
) (float64, error) {
    switch actual := value.(type) {
    case float64:
        if math.IsNaN(actual) ||
            math.IsInf(actual, 0) {
            return 0, fmt.Errorf(
                "number must be finite",
            )
        }

        return actual, nil

    case JudgeValue:
        return requireJudgeValue(actual)

    default:
        return 0, fmt.Errorf(
            "unsupported number operand: %T",
            value,
        )
    }
}
```

### 13.2 相等与不等

```go
func hostEQ(
    params ...any,
) (any, error) {
    left, err :=
        resolveNumber(params[0])
    if err != nil {
        return nil, err
    }

    right, err :=
        resolveNumber(params[1])
    if err != nil {
        return nil, err
    }

    return left == right, nil
}

func hostNEQ(
    params ...any,
) (any, error) {
    result, err := hostEQ(params...)
    if err != nil {
        return nil, err
    }

    return !result.(bool), nil
}
```

### 13.3 大小比较

```go
func hostGT(
    params ...any,
) (any, error) {
    left, err :=
        resolveNumber(params[0])
    if err != nil {
        return nil, err
    }

    right, err :=
        resolveNumber(params[1])
    if err != nil {
        return nil, err
    }

    return left > right, nil
}
```

`gte`、`lt`、`lte` 使用相同模式。

### 13.4 范围判断

```go
func hostBetween(
    params ...any,
) (any, error) {
    value, err :=
        resolveNumber(params[0])
    if err != nil {
        return nil, err
    }

    lower, err :=
        resolveNumber(params[1])
    if err != nil {
        return nil, err
    }

    upper, err :=
        resolveNumber(params[2])
    if err != nil {
        return nil, err
    }

    if lower > upper {
        return nil,
            fmt.Errorf(
                "lower cannot be greater than upper",
            )
    }

    return value >= lower &&
        value <= upper, nil
}

func hostOutside(
    params ...any,
) (any, error) {
    result, err :=
        hostBetween(params...)
    if err != nil {
        return nil, err
    }

    return !result.(bool), nil
}
```

## 14. Expr 函数注册

所有宿主函数只接受 NUMBER 槽位和 `float64` 常量。

```go
func JudgeExprOptions() []expr.Option {
    return []expr.Option{
        expr.Env(JudgeEnv{}),
        expr.AsBool(),

        expr.Function(
            "eq",
            hostEQ,
            new(func(JudgeValue, float64) bool),
            new(func(JudgeValue, JudgeValue) bool),
        ),

        expr.Function(
            "neq",
            hostNEQ,
            new(func(JudgeValue, float64) bool),
            new(func(JudgeValue, JudgeValue) bool),
        ),

        expr.Function(
            "gt",
            hostGT,
            new(func(JudgeValue, float64) bool),
            new(func(JudgeValue, JudgeValue) bool),
        ),

        expr.Function(
            "gte",
            hostGTE,
            new(func(JudgeValue, float64) bool),
            new(func(JudgeValue, JudgeValue) bool),
        ),

        expr.Function(
            "lt",
            hostLT,
            new(func(JudgeValue, float64) bool),
            new(func(JudgeValue, JudgeValue) bool),
        ),

        expr.Function(
            "lte",
            hostLTE,
            new(func(JudgeValue, float64) bool),
            new(func(JudgeValue, JudgeValue) bool),
        ),

        expr.Function(
            "between",
            hostBetween,
            new(
                func(
                    JudgeValue,
                    float64,
                    float64,
                ) bool,
            ),
        ),

        expr.Function(
            "outside",
            hostOutside,
            new(
                func(
                    JudgeValue,
                    float64,
                    float64,
                ) bool,
            ),
        ),
    }
}
```

项目必须在 `go.mod` 中固定 Expr 版本，并将版本号写入规则修订版本和判读结果。

## 15. 规则树校验

发布前必须执行结构和数值校验。

### 15.1 根节点

```text
必须存在
必须是 GROUP 或 CONDITION
第一版建议根节点固定为 GROUP
```

### 15.2 GROUP

```text
Connector 必须是 ALL 或 ANY
至少包含一个子节点
最大子节点数受限
最大嵌套深度受限
节点 ID 在树内唯一
```

发布时建议自动折叠只有一个子节点的无意义分组。

### 15.3 CONDITION

```text
参数编码不能为空
参数必须存在于参数中心
AccessType 必须是 CURRENT 或 PREVIOUS
操作符必须在白名单中
右操作数必须完整
固定值必须可转换为有限 float64
参数与参数比较时两侧都必须是 NUMBER 参数
BETWEEN / OUTSIDE 必须提供上下限
范围上下限必须是有限 float64
范围下限不能大于上限
```

### 15.4 限制建议

```text
最大树深度：10
最大节点数：200
单组最大子节点数：50
参数编码长度：128
数值常量必须是有限 float64
```

## 16. NUMBER-only 校验

参数中心只需向判读中心提供参数是否存在、是否启用以及单位等元数据，不再提供多类型分支。

```go
type ParameterDefinition struct {
    ParameterCode string
    Unit          string
    Enabled       bool
}
```

所有比较操作符均作用于 NUMBER：

| 操作符 | NUMBER |
|---|---:|
| EQ / NEQ | 支持 |
| GT / GTE / LT / LTE | 支持 |
| BETWEEN / OUTSIDE | 支持 |

发布阶段必须校验：

```text
固定常量可以转换为 float64
固定常量不是 NaN 或 Infinity
左右参数都存在且启用
范围上下限都是有限数值
lower <= upper
```

不执行任何隐式字符串转换：

```text
"10" 不作为规则常量保存
空字符串不转为 0
"NaN" 不转为 NaN
"Infinity" 不转为 Infinity
```

前端 JSON 中常量必须直接使用 JSON number：

```json
{
  "type": "CONSTANT",
  "constant": 10.0
}
```

## 17. 条件树规范化

规范化目的：

```text
移除前端无关字段
校验并统一枚举大小写
将数值标准化为 float64
折叠只有一个子节点的无意义分组
删除 UI 坐标、折叠状态和显示颜色
生成稳定 JSON
```

不能为了“优化”而排序条件组中的子节点：

```text
ON_ACCESS 下，短路顺序会影响 UNKNOWN 是否出现
```

以下条件顺序具有不同的访问行为：

```text
trueCondition || missingCondition
missingCondition || trueCondition
```

因此：

```text
依赖槽位可排序
条件执行顺序不可随意排序
```

---

## 18. 依赖提取

```go
type RuleRequirement struct {
    CurrentCodes  []string
    PreviousCodes []string
}
```

递归遍历条件树：

```go
func CollectRequirement(
    node RuleNode,
    result *RuleRequirementSet,
) error {
    switch node.Type {
    case NodeTypeGroup:
        for _, child :=
            range node.Group.Children {

            if err :=
                CollectRequirement(
                    child,
                    result,
                ); err != nil {
                return err
            }
        }

    case NodeTypeCondition:
        condition := node.Condition

        result.Add(
            condition.Left.AccessType,
            condition.Left.ParameterCode,
        )

        if condition.Right != nil &&
            condition.Right.Type ==
                OperandParameter {

            right :=
                condition.Right.Parameter

            result.Add(
                right.AccessType,
                right.ParameterCode,
            )
        }

    default:
        return fmt.Errorf(
            "unknown node type: %s",
            node.Type,
        )
    }

    return nil
}
```

提取后去重，并对各分组的参数编码排序。

---

## 19. 表达式生成

### 19.1 条件节点

```text
EQ      → eq(left, right)
NEQ     → neq(left, right)
GT      → gt(left, right)
GTE     → gte(left, right)
LT      → lt(left, right)
LTE     → lte(left, right)
BETWEEN → between(left, lower, upper)
OUTSIDE → outside(left, lower, upper)
```

### 19.2 GROUP 节点

```text
ALL → child1 && child2 && child3
ANY → child1 || child2 || child3
```

嵌套组必须加括号。

### 19.3 否定

```text
negated = true
    → !(nodeExpression)
```

### 19.4 生成器伪代码

```go
func BuildSlotExpression(
    node RuleNode,
    slots SlotMapping,
) (string, error) {
    expression, err :=
        buildNodeExpression(
            node,
            slots,
        )
    if err != nil {
        return "", err
    }

    return expression, nil
}
```

生成器只接受已经通过结构和类型校验的规范化规则树。

---

## 20. Expr 编译

```go
func CompileRule(
    ruleCode string,
    slotExpression string,
) (*vm.Program, error) {
    options :=
        JudgeExprOptions()

    program, err :=
        expr.Compile(
            slotExpression,
            options...,
        )
    if err != nil {
        return nil, fmt.Errorf(
            "compile rule %s: %w",
            ruleCode,
            err,
        )
    }

    return program, nil
}
```

`expr.AsBool()` 保证规则最终返回 Boolean。

发布阶段必须执行一次编译验证；各判读节点首次加载该 Checksum 时再次编译并缓存。

数据库不存储 Expr Program。

---

## 21. Checksum

Checksum 必须覆盖所有影响执行语义的内容：

```text
normalized_rule_tree_json
slot_expression
slot_mapping_json
missing_data_policy
engine_type
expr_version
compiler_version
host_function_registry_version
normalization_policy_version
```

伪代码：

```go
checksumInput := strings.Join(
    []string{
        normalizedTreeJSON,
        slotExpression,
        slotMappingJSON,
        string(missingDataPolicy),
        "EXPR",
        exprVersion,
        compilerVersion,
        hostFunctionRegistryVersion,
        normalizationPolicyVersion,
    },
    "\n",
)

checksum :=
    sha256.Sum256(
        []byte(checksumInput),
    )
```

不能只对显示表达式计算 Checksum。

---

## 22. 数据中心 Push 格式

进入判读中心的数据已经约束为 NUMBER，因此不再需要业务 `dataType` 字段。

```json
{
  "eventId": "EVT-100001",
  "tenantId": "TENANT-01",
  "deviceId": "DEVICE-01",
  "parameterCode": "TEMP001",

  "value": 85.2,
  "unit": "C",
  "quality": "GOOD",

  "sequence": 10025,
  "sampleTime": 1785902400000,
  "receiveTime": 1785902400050,

  "traceId": "TRACE-001"
}
```

关键字段：

```text
eventId
tenantId
deviceId
parameterCode
value
quality
sequence
sampleTime
receiveTime
```

入口校验：

```text
value 必须能够转换为有限 float64
拒绝 NaN
拒绝正无穷和负无穷
参数编码不能为空
quality 必须属于允许集合
```

职责划分：

```text
数据中心：
    推送单个 NUMBER 数据点

判读中心：
    转换为 float64
    维护 current / previous
    查询相关规则
    构造快照
    执行判读
```

## 23. 参数状态 Redis 设计

### 23.1 Key

```text
judge:param:{tenantId}:{deviceId}:{parameterCode}
```

示例：

```text
judge:param:TENANT-01:DEVICE-01:TEMP001
```

所有值均为 NUMBER，因此 Hash 不再保存 `current_data_type` 和 `previous_data_type`。

Hash 字段：

```text
current_value
current_quality
current_sequence
current_sample_time
current_event_id

previous_value
previous_quality
previous_sequence
previous_sample_time
previous_event_id

updated_at
```

Redis 中 `current_value` 和 `previous_value` 以十进制字符串保存，读取后统一解析为 `float64`。

---

### 23.2 幂等 Key

```text
judge:event-dedup:{tenantId}:{eventId}
```

使用：

```text
SET key 1 NX EX dedupTTL
```

---

### 23.3 原子更新原则

每次有效数据到达：

```text
旧 current → previous
新数据     → current
```

必须使用 Redis Lua 或 Redis Function，不能用多个独立 Redis 命令拼接。

---

### 23.4 Lua 伪代码

```lua
-- KEYS[1] 参数状态 Hash
-- KEYS[2] 幂等 Key
--
-- ARGV[1] eventId
-- ARGV[2] numberValue
-- ARGV[3] quality
-- ARGV[4] sequence
-- ARGV[5] sampleTime
-- ARGV[6] receiveTime
-- ARGV[7] dedupTTL
-- ARGV[8] stateTTL

local stateKey = KEYS[1]
local dedupKey = KEYS[2]

local accepted = redis.call(
    "SET",
    dedupKey,
    "1",
    "NX",
    "EX",
    tonumber(ARGV[7])
)

if not accepted then
    return {"DUPLICATE"}
end

local oldCurrent = redis.call(
    "HMGET",
    stateKey,
    "current_value",
    "current_quality",
    "current_sequence",
    "current_sample_time",
    "current_event_id"
)

local oldSequence =
    tonumber(oldCurrent[3])

local oldSampleTime =
    tonumber(oldCurrent[4])

local newSequence =
    tonumber(ARGV[4])

local newSampleTime =
    tonumber(ARGV[5])

if oldSequence and newSequence > 0 then
    if newSequence <= oldSequence then
        return {"STALE"}
    end
elseif oldSampleTime then
    if newSampleTime <= oldSampleTime then
        return {"STALE"}
    end
end

if oldCurrent[1] then
    redis.call(
        "HSET",
        stateKey,

        "previous_value",
        oldCurrent[1],

        "previous_quality",
        oldCurrent[2] or "",

        "previous_sequence",
        oldCurrent[3] or "0",

        "previous_sample_time",
        oldCurrent[4] or "0",

        "previous_event_id",
        oldCurrent[5] or ""
    )
end

redis.call(
    "HSET",
    stateKey,

    "current_value",
    ARGV[2],

    "current_quality",
    ARGV[3],

    "current_sequence",
    ARGV[4],

    "current_sample_time",
    ARGV[5],

    "current_event_id",
    ARGV[1],

    "updated_at",
    ARGV[6]
)

redis.call(
    "EXPIRE",
    stateKey,
    tonumber(ARGV[8])
)

return {"UPDATED"}
```

## 24. 缺失数据策略

```go
type MissingDataPolicy string

const (
    MissingOnAccess MissingDataPolicy =
        "ON_ACCESS"

    MissingRequireAll MissingDataPolicy =
        "REQUIRE_ALL"
)
```

### 24.1 ON_ACCESS

只有真正执行到缺失数据时返回 `UNKNOWN`。

```text
false && missingCondition → FAIL
true  || missingCondition → PASS
true  && missingCondition → UNKNOWN
false || missingCondition → UNKNOWN
```

该模式利用 Expr 的逻辑短路。

### 24.2 REQUIRE_ALL

执行表达式前检查所有依赖：

```text
任一 current / previous 缺失
任一依赖质量无效
    → UNKNOWN
```

即使对应条件会被短路，也不执行表达式。

### 24.3 建议

默认：

```text
ON_ACCESS
```

对要求“全部测点必须到齐”的质量规则，使用：

```text
REQUIRE_ALL
```

---

## 25. PostgreSQL 规则存储总体设计

推荐使用以下六张核心表：

| 表名 | 主要用途 | 主要写入时机 | 主要读取方 | 数据特征 |
|---|---|---|---|---|
| `judge_rule` | 保存规则身份、名称、状态以及当前草稿和生产版本指针 | 创建规则、发布、启停、删除 | 管理后台、发布服务、规则查询服务 | 行数较少、频繁更新指针 |
| `judge_rule_revision` | 保存每一个不可变规则版本及其条件树、表达式、槽位和编译版本 | 保存草稿、校验、发布 | 发布服务、RuleLoader、审计和回放 | 只增不改为主 |
| `judge_rule_dependency` | 将修订版本依赖的参数和固定槽位拆成关系型明细 | 发布修订版本 | 快照构建、索引重建、影响分析 | 每个修订版本多行 |
| `judge_rule_scope` | 保存某个修订版本适用的设备或设备范围 | 保存和发布修订版本 | 索引构建、规则审计 | 每个修订版本少量行 |
| `judge_rule_outbox` | 在规则事务内记录待发布事件，可靠驱动 Redis 索引和缓存更新 | 发布、启停、删除、作用域变化 | Outbox Dispatcher | 短生命周期、需要重试 |
| `judge_evaluation_result` | 保存每次规则判读的结果和审计上下文 | 每次规则执行完成后 | 查询、报表、告警、审计、回放 | 最大数据量、持续增长 |

如果参数定义由数据中心统一管理，判读中心不重复建立参数主表，只保存 `parameter_code` 引用。

核心关系：

```text
judge_rule
    1 ── N judge_rule_revision

judge_rule_revision
    1 ── N judge_rule_dependency

judge_rule_revision
    1 ── N judge_rule_scope

judge_rule
    1 ── N judge_evaluation_result

judge_rule_revision
    1 ── N judge_evaluation_result
```

### 25.1 PostgreSQL 通用约定

```text
主键：
    BIGINT GENERATED BY DEFAULT AS IDENTITY

时间：
    TIMESTAMPTZ(3)

JSON：
    JSONB

规则状态：
    VARCHAR + CHECK

索引：
    使用独立 CREATE INDEX

外键：
    规则配置表启用外键
    超大结果表可根据写入压力评估是否保留外键

命名：
    snake_case
```

所有时间使用带时区类型，应用连接统一使用 UTC。

## 26. `judge_rule`：规则主表

### 26.1 这张表是干什么的

`judge_rule` 表示一条规则的长期身份，不保存具体条件内容。

它负责回答：

```text
这条规则是谁
属于哪个租户
规则编码和名称是什么
当前是否启用
编辑器正在编辑哪个草稿版本
生产环境正在执行哪个发布版本
```

写入时机：

```text
创建规则
修改规则名称或优先级
创建新草稿后更新 current_revision_id
发布后切换 published_revision_id
启用、禁用或逻辑删除
```

读取方：

```text
规则管理列表
规则详情页
发布服务
权限和状态检查
```

不要把条件树直接放在该表中，因为条件内容需要保留完整历史版本。

### 26.2 PostgreSQL DDL

```sql
CREATE TABLE judge_rule (
    id BIGINT GENERATED BY DEFAULT AS IDENTITY
        PRIMARY KEY,

    tenant_id VARCHAR(64) NOT NULL,
    rule_code VARCHAR(128) NOT NULL,
    rule_name VARCHAR(256) NOT NULL,

    status VARCHAR(32) NOT NULL,
    priority INTEGER NOT NULL DEFAULT 0,

    current_revision_id BIGINT,
    published_revision_id BIGINT,

    created_by VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ(3) NOT NULL
        DEFAULT CURRENT_TIMESTAMP,

    updated_by VARCHAR(64) NOT NULL,
    updated_at TIMESTAMPTZ(3) NOT NULL
        DEFAULT CURRENT_TIMESTAMP,

    row_version BIGINT NOT NULL DEFAULT 0,

    CONSTRAINT uk_judge_rule_tenant_code
        UNIQUE (tenant_id, rule_code),

    CONSTRAINT ck_judge_rule_status
        CHECK (
            status IN (
                'DRAFT',
                'PUBLISHED',
                'DISABLED',
                'DELETED'
            )
        ),

    CONSTRAINT ck_judge_rule_priority
        CHECK (priority >= 0)
);

CREATE INDEX idx_judge_rule_tenant_status
    ON judge_rule (
        tenant_id,
        status,
        priority DESC
    );

COMMENT ON TABLE judge_rule IS
    '规则身份和当前草稿/发布版本指针，不保存具体条件树';
```

`row_version` 用于乐观锁：

```sql
UPDATE judge_rule
SET
    rule_name = $1,
    updated_by = $2,
    updated_at = CURRENT_TIMESTAMP,
    row_version = row_version + 1
WHERE id = $3
  AND tenant_id = $4
  AND row_version = $5;
```

更新行数为 0 时表示发生并发修改。

## 27. `judge_rule_revision`：规则修订版本表

### 27.1 这张表是干什么的

`judge_rule_revision` 保存规则每一次草稿和发布版本的完整内容，是规则审计和回放的核心表。

它负责保存：

```text
前端条件树
后端规范化条件树
可读表达式
固定槽位表达式
依赖摘要
槽位映射
缺失数据策略
Expr 和宿主函数版本
Checksum
校验结果
```

写入时机：

```text
用户保存新草稿
后端校验草稿
发布时写入最终编译产物
旧发布版本退役
```

读取方：

```text
规则编辑器
发布服务
RuleLoader
历史版本查看
结果审计
数据回放
```

发布后的修订版本必须不可变；新的业务修改通过创建新 `revision_no` 完成。

### 27.2 PostgreSQL DDL

```sql
CREATE TABLE judge_rule_revision (
    id BIGINT GENERATED BY DEFAULT AS IDENTITY
        PRIMARY KEY,

    rule_id BIGINT NOT NULL
        REFERENCES judge_rule(id)
        ON DELETE RESTRICT,

    revision_no INTEGER NOT NULL,
    status VARCHAR(32) NOT NULL,

    engine_type VARCHAR(32) NOT NULL
        DEFAULT 'EXPR',

    expr_version VARCHAR(64) NOT NULL,
    compiler_version VARCHAR(64) NOT NULL,
    host_registry_version VARCHAR(64) NOT NULL,
    normalization_policy_version VARCHAR(64) NOT NULL,

    missing_data_policy VARCHAR(32) NOT NULL,

    rule_tree_json JSONB NOT NULL,
    normalized_rule_tree_json JSONB NOT NULL,

    readable_expression TEXT NOT NULL,
    slot_expression TEXT NOT NULL,

    dependency_json JSONB NOT NULL,
    slot_mapping_json JSONB NOT NULL,

    expression_checksum VARCHAR(64) NOT NULL,
    validation_result_json JSONB,

    created_by VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ(3) NOT NULL
        DEFAULT CURRENT_TIMESTAMP,

    published_by VARCHAR(64),
    published_at TIMESTAMPTZ(3),

    CONSTRAINT uk_rule_revision_no
        UNIQUE (rule_id, revision_no),

    CONSTRAINT ck_rule_revision_no
        CHECK (revision_no > 0),

    CONSTRAINT ck_rule_revision_status
        CHECK (
            status IN (
                'DRAFT',
                'VALIDATED',
                'PUBLISHED',
                'RETIRED'
            )
        ),

    CONSTRAINT ck_rule_revision_engine
        CHECK (engine_type = 'EXPR'),

    CONSTRAINT ck_missing_data_policy
        CHECK (
            missing_data_policy IN (
                'ON_ACCESS',
                'REQUIRE_ALL'
            )
        )
);

CREATE INDEX idx_rule_revision_rule_status
    ON judge_rule_revision (
        rule_id,
        status,
        revision_no DESC
    );

CREATE INDEX idx_rule_revision_checksum
    ON judge_rule_revision (
        expression_checksum
    );

-- 只有确实需要按条件树 JSONB 内容检索时才创建：
-- CREATE INDEX idx_rule_revision_tree_gin
--     ON judge_rule_revision
--     USING GIN (normalized_rule_tree_json);

COMMENT ON TABLE judge_rule_revision IS
    '规则的不可变修订版本，保存条件树、固定槽位表达式和完整编译产物';
```

创建该表后，再补充 `judge_rule` 的版本指针外键：

```sql
ALTER TABLE judge_rule
    ADD CONSTRAINT fk_rule_current_revision
    FOREIGN KEY (current_revision_id)
    REFERENCES judge_rule_revision(id)
    DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE judge_rule
    ADD CONSTRAINT fk_rule_published_revision
    FOREIGN KEY (published_revision_id)
    REFERENCES judge_rule_revision(id)
    DEFERRABLE INITIALLY DEFERRED;
```

应用层仍需校验指针所指修订版本属于同一个 `rule_id`，因为普通外键不能表达“修订版本必须属于当前规则”这一跨列约束。

## 28. `judge_rule_dependency`：规则依赖与槽位表

### 28.1 这张表是干什么的

该表把修订版本依赖的参数拆成结构化明细，并固定每个参数在 `C[]` 或 `P[]` 中的槽位。

它负责回答：

```text
规则依赖哪些参数
依赖当前值还是上一值
该参数位于哪个固定槽位
某个参数变化会触发哪些规则
删除参数会影响哪些发布版本
```

写入时机：

```text
规则发布事务中
由后端根据规范化条件树重新生成
```

读取方：

```text
SnapshotBuilder
Redis 倒排索引重建程序
规则影响分析
参数删除前检查
审计工具
```

虽然修订表中已有 `dependency_json`，仍保留明细表，因为关系型查询和索引重建不应依赖遍历 JSONB。

### 28.2 PostgreSQL DDL

```sql
CREATE TABLE judge_rule_dependency (
    revision_id BIGINT NOT NULL
        REFERENCES judge_rule_revision(id)
        ON DELETE CASCADE,

    access_type VARCHAR(16) NOT NULL,
    parameter_code VARCHAR(128) NOT NULL,
    slot_index INTEGER NOT NULL,

    PRIMARY KEY (
        revision_id,
        access_type,
        parameter_code
    ),

    CONSTRAINT uk_revision_access_slot
        UNIQUE (
            revision_id,
            access_type,
            slot_index
        ),

    CONSTRAINT ck_dependency_access_type
        CHECK (
            access_type IN (
                'CURRENT',
                'PREVIOUS'
            )
        ),

    CONSTRAINT ck_dependency_slot_index
        CHECK (slot_index >= 0)
);

CREATE INDEX idx_dependency_parameter
    ON judge_rule_dependency (
        parameter_code,
        access_type,
        revision_id
    );

CREATE INDEX idx_dependency_revision_slot
    ON judge_rule_dependency (
        revision_id,
        access_type,
        slot_index
    );

COMMENT ON TABLE judge_rule_dependency IS
    '规则修订版本依赖的参数及其固定 C/P 槽位';
```

所有参数都是 NUMBER，因此不再保存 `value_type` 字段。

## 29. `judge_rule_scope`：规则作用域表

### 29.1 这张表是干什么的

该表保存一个规则修订版本适用于哪些设备范围。

它负责回答：

```text
这个发布版本在哪些设备上生效
是指定设备还是租户全部设备
构建倒排索引时需要写入哪些 deviceId
```

作用域会影响生产执行语义，因此绑定 `revision_id`，而不是只绑定可变的 `rule_id`。这样历史版本回放时可以还原当时作用域。

写入时机：

```text
保存修订版本
发布修订版本
```

读取方：

```text
规则发布服务
Redis 索引消费者
索引重建程序
规则审计和回放
```

### 29.2 PostgreSQL DDL

```sql
CREATE TABLE judge_rule_scope (
    id BIGINT GENERATED BY DEFAULT AS IDENTITY
        PRIMARY KEY,

    revision_id BIGINT NOT NULL
        REFERENCES judge_rule_revision(id)
        ON DELETE CASCADE,

    tenant_id VARCHAR(64) NOT NULL,
    scope_type VARCHAR(32) NOT NULL,
    scope_value VARCHAR(256) NOT NULL,

    created_at TIMESTAMPTZ(3) NOT NULL
        DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT uk_rule_revision_scope
        UNIQUE (
            revision_id,
            scope_type,
            scope_value
        ),

    CONSTRAINT ck_rule_scope_type
        CHECK (
            scope_type IN (
                'DEVICE',
                'ALL_DEVICES'
            )
        ),

    CONSTRAINT ck_all_devices_scope_value
        CHECK (
            scope_type <> 'ALL_DEVICES'
            OR scope_value = '*'
        )
);

CREATE INDEX idx_rule_scope_lookup
    ON judge_rule_scope (
        tenant_id,
        scope_type,
        scope_value,
        revision_id
    );

COMMENT ON TABLE judge_rule_scope IS
    '规则修订版本适用的设备或设备范围';
```

第一版：

```text
DEVICE：
    scope_value = deviceId

ALL_DEVICES：
    scope_value = "*"
```

后续增加 `DEVICE_GROUP` 等作用域时，应同步升级编译和索引版本。

## 30. `judge_rule_outbox`：可靠事件表

### 30.1 这张表是干什么的

该表实现事务 Outbox，解决“PostgreSQL 已发布规则，但 Redis 索引或其他节点没有收到变更”的一致性问题。

规则发布事务同时完成：

```text
切换 published_revision_id
写入依赖和作用域
插入一条 Outbox 事件
提交 PostgreSQL 事务
```

独立 Dispatcher 再将事件发送到消息系统或直接交给索引消费者。

写入时机：

```text
规则发布
规则启用
规则禁用
规则删除
需要重建索引的作用域变化
```

读取方：

```text
Outbox Dispatcher
失败重试任务
运维监控
```

处理成功后可以定期归档或删除历史已发布事件。

### 30.2 PostgreSQL DDL

```sql
CREATE TABLE judge_rule_outbox (
    id BIGINT GENERATED BY DEFAULT AS IDENTITY
        PRIMARY KEY,

    tenant_id VARCHAR(64) NOT NULL,
    aggregate_id BIGINT NOT NULL,

    event_type VARCHAR(64) NOT NULL,
    event_version BIGINT NOT NULL,
    payload_json JSONB NOT NULL,

    status VARCHAR(32) NOT NULL
        DEFAULT 'PENDING',

    retry_count INTEGER NOT NULL
        DEFAULT 0,

    next_retry_at TIMESTAMPTZ(3),

    created_at TIMESTAMPTZ(3) NOT NULL
        DEFAULT CURRENT_TIMESTAMP,

    published_at TIMESTAMPTZ(3),

    CONSTRAINT ck_rule_outbox_status
        CHECK (
            status IN (
                'PENDING',
                'PROCESSING',
                'PUBLISHED',
                'FAILED'
            )
        ),

    CONSTRAINT ck_rule_outbox_retry
        CHECK (retry_count >= 0),

    CONSTRAINT uk_rule_outbox_version
        UNIQUE (
            tenant_id,
            aggregate_id,
            event_version
        )
);

CREATE INDEX idx_rule_outbox_pending
    ON judge_rule_outbox (
        next_retry_at,
        created_at
    )
    WHERE status IN (
        'PENDING',
        'FAILED'
    );

COMMENT ON TABLE judge_rule_outbox IS
    '规则事务 Outbox，可靠驱动 Redis 索引和各判读节点缓存更新';
```

Dispatcher 抢占任务时建议使用 PostgreSQL：

```sql
SELECT id
FROM judge_rule_outbox
WHERE status IN ('PENDING', 'FAILED')
  AND (
      next_retry_at IS NULL
      OR next_retry_at <= CURRENT_TIMESTAMP
  )
ORDER BY created_at
FOR UPDATE SKIP LOCKED
LIMIT 100;
```

## 31. `judge_evaluation_result`：判读结果表

### 31.1 这张表是干什么的

该表保存规则每一次实际执行的结果，是查询、告警、报表和审计的数据来源。

它负责回答：

```text
哪个设备在什么时间触发了哪条规则
执行的是哪个不可变 revision
结果是 PASS、FAIL、UNKNOWN 还是 ERROR
使用了哪个表达式 Checksum
由哪个数据事件触发
执行耗时是多少
当时使用了哪些数值槽位
```

写入时机：

```text
每次规则判读完成后
包括 PASS、FAIL、UNKNOWN 和表达式 ERROR
```

读取方：

```text
判读结果查询
告警服务
报表统计
规则效果分析
审计和问题排查
历史回放
```

这通常是数据量最大的表，应重点关注分区、保留周期和批量写入。

`matched BOOLEAN` 仅表示表达式最终真假：

```text
PASS    → true
FAIL    → false
UNKNOWN → NULL
ERROR   → NULL
```

它不表示参数支持 BOOLEAN 类型。

### 31.2 PostgreSQL DDL

```sql
CREATE TABLE judge_evaluation_result (
    id BIGINT GENERATED BY DEFAULT AS IDENTITY
        PRIMARY KEY,

    tenant_id VARCHAR(64) NOT NULL,
    device_id VARCHAR(128) NOT NULL,

    rule_id BIGINT NOT NULL,
    revision_id BIGINT NOT NULL,
    rule_code VARCHAR(128) NOT NULL,
    expression_checksum VARCHAR(64) NOT NULL,

    trigger_event_id VARCHAR(128) NOT NULL,
    trigger_parameter_code VARCHAR(128) NOT NULL,
    trigger_sample_time TIMESTAMPTZ(3) NOT NULL,

    evaluation_status VARCHAR(32) NOT NULL,
    matched BOOLEAN,

    reason_code VARCHAR(128) NOT NULL,
    message VARCHAR(1024),

    snapshot_json JSONB,

    duration_microseconds BIGINT NOT NULL,

    engine_type VARCHAR(32) NOT NULL
        DEFAULT 'EXPR',

    expr_version VARCHAR(64) NOT NULL,
    host_registry_version VARCHAR(64) NOT NULL,

    trace_id VARCHAR(128),

    created_at TIMESTAMPTZ(3) NOT NULL
        DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT ck_evaluation_status
        CHECK (
            evaluation_status IN (
                'PASS',
                'FAIL',
                'UNKNOWN',
                'ERROR'
            )
        ),

    CONSTRAINT ck_evaluation_matched
        CHECK (
            (
                evaluation_status = 'PASS'
                AND matched IS TRUE
            )
            OR
            (
                evaluation_status = 'FAIL'
                AND matched IS FALSE
            )
            OR
            (
                evaluation_status IN (
                    'UNKNOWN',
                    'ERROR'
                )
                AND matched IS NULL
            )
        ),

    CONSTRAINT ck_evaluation_duration
        CHECK (duration_microseconds >= 0),

    CONSTRAINT ck_evaluation_engine
        CHECK (engine_type = 'EXPR')
);

CREATE INDEX idx_result_rule_time
    ON judge_evaluation_result (
        tenant_id,
        rule_id,
        created_at DESC
    );

CREATE INDEX idx_result_device_time
    ON judge_evaluation_result (
        tenant_id,
        device_id,
        created_at DESC
    );

CREATE INDEX idx_result_trigger
    ON judge_evaluation_result (
        tenant_id,
        trigger_event_id
    );

CREATE INDEX idx_result_status_time
    ON judge_evaluation_result (
        tenant_id,
        evaluation_status,
        created_at DESC
    );

-- 高频结果表默认不创建 snapshot_json GIN 索引。
-- 只有存在稳定 JSONB 查询需求时，评估写入成本后再创建。
-- CREATE INDEX idx_result_snapshot_gin
--     ON judge_evaluation_result
--     USING GIN (snapshot_json);

COMMENT ON TABLE judge_evaluation_result IS
    '每次规则执行的判读结果、版本信息和数值快照摘要';
```

为了避免高频结果写入受到配置表外键锁和历史清理影响，基线 DDL 不对 `rule_id`、`revision_id` 建立外键，而是在应用层保证引用正确。

如果写入量可控，也可以增加外键：

```sql
ALTER TABLE judge_evaluation_result
    ADD CONSTRAINT fk_result_rule
    FOREIGN KEY (rule_id)
    REFERENCES judge_rule(id);

ALTER TABLE judge_evaluation_result
    ADD CONSTRAINT fk_result_revision
    FOREIGN KEY (revision_id)
    REFERENCES judge_rule_revision(id);
```

### 31.3 数值快照 JSONB 示例

```json
{
  "current": [
    {
      "slot": 0,
      "parameterCode": "TEMP001",
      "value": 10.0,
      "quality": "GOOD"
    }
  ],
  "previous": []
}
```

`snapshot_json` 中参数值只能是 JSON number。

### 31.4 分区建议

结果量较大时，建议按 `created_at` 月度范围分区。采用分区表时，PostgreSQL 的主键或唯一约束需要包含分区键，表结构可调整为：

```text
PRIMARY KEY (created_at, id)
PARTITION BY RANGE (created_at)
```

保留策略示例：

```text
在线热数据：
    3~6 个月

归档数据：
    对象存储或分析库

过期分区：
    直接 DROP PARTITION
```

## 32. 规则倒排索引

### 32.1 Redis Key

```text
judge:rule-index:v{version}:{tenantId}:{deviceId}:{parameterCode}
```

值：

```text
Set<revisionID>
```

全设备作用域：

```text
judge:rule-index:v{version}:{tenantId}:*:{parameterCode}
```

活动版本：

```text
judge:rule-index:active-version
```

---

### 32.2 查询

数据事件到达：

```text
精确设备索引
+
租户全设备索引
```

在 Go 中合并并去重。

```go
func (i *RedisRuleIndex) FindRules(
    ctx context.Context,
    tenantID string,
    deviceID string,
    parameterCode string,
) ([]int64, error) {
    version, err :=
        i.activeVersion(ctx)
    if err != nil {
        return nil, err
    }

    exactKey :=
        BuildRuleIndexKey(
            version,
            tenantID,
            deviceID,
            parameterCode,
        )

    wildcardKey :=
        BuildRuleIndexKey(
            version,
            tenantID,
            "*",
            parameterCode,
        )

    return i.unionSets(
        ctx,
        exactKey,
        wildcardKey,
    )
}
```

---

### 32.3 索引只包含

```text
规则状态为 PUBLISHED
规则当前启用
revisionID 等于 published_revision_id
作用域有效
参数属于 current 或 previous 依赖
```

草稿、退役和禁用规则不能进入索引。

---

## 33. 规则发布流程

### 33.1 保存草稿

```text
创建或更新 judge_rule
创建新的 DRAFT revision
保存前端 RuleTree JSONB
保存该修订版本的作用域草稿
不生成生产索引
不参与判读
```

### 33.2 校验与编译

```text
1. 加载参数定义
2. 校验条件树结构
3. 校验参数存在和启用状态
4. 校验所有常量都是有限 float64
5. 校验数值操作符和范围边界
6. 规范化条件树
7. 提取 current / previous 依赖
8. 分配固定槽位
9. 生成可读表达式
10. 生成槽位表达式
11. 使用 Expr 编译并要求 Boolean
12. 生成 Checksum
13. 生成 validation_result_json
```

### 33.3 PostgreSQL 原子发布事务

```text
1. SELECT judge_rule FOR UPDATE
2. 校验 revision 属于 rule 和 tenant
3. 再次执行服务端编译
4. 保存规范化树、表达式、依赖摘要和槽位映射
5. 替换 judge_rule_dependency
6. 校验并保存 judge_rule_scope
7. 旧发布 revision → RETIRED
8. 新 revision → PUBLISHED
9. 更新 judge_rule.published_revision_id
10. 更新 judge_rule.status
11. 插入 RULE_PUBLISHED Outbox
12. 提交 PostgreSQL 事务
```

依赖、作用域、发布指针和 Outbox 必须在同一个事务中提交，否则可能出现：

```text
规则已发布但没有依赖
规则已发布但作用域仍是旧版本
PostgreSQL 已发布但 Redis 索引没有更新通知
```

---

### 33.4 发布伪代码

```go
func (s *RuleService) Publish(
    ctx context.Context,
    ruleID int64,
    revisionID int64,
    operator string,
) error {
    return s.txManager.WithTransaction(
        ctx,
        func(txCtx context.Context) error {
            rule, err :=
                s.repository.
                    GetRuleForUpdate(
                        txCtx,
                        ruleID,
                    )
            if err != nil {
                return err
            }

            revision, err :=
                s.repository.
                    GetRevisionForUpdate(
                        txCtx,
                        revisionID,
                    )
            if err != nil {
                return err
            }

            if revision.RuleID != rule.ID ||
                revision.TenantID !=
                    rule.TenantID {
                return ErrRevisionRuleMismatch
            }

            artifact, err :=
                s.compiler.CompileTree(
                    txCtx,
                    revision.RuleTree,
                    revision.
                        MissingDataPolicy,
                )
            if err != nil {
                return err
            }

            scopes, err :=
                s.scopeValidator.Validate(
                    txCtx,
                    rule.TenantID,
                    revision.Scopes,
                )
            if err != nil {
                return err
            }

            if err :=
                s.repository.
                    SaveCompileArtifact(
                        txCtx,
                        revision.ID,
                        artifact,
                    ); err != nil {
                return err
            }

            if err :=
                s.repository.
                    ReplaceDependencies(
                        txCtx,
                        revision.ID,
                        artifact.Dependencies,
                    ); err != nil {
                return err
            }

            if err :=
                s.repository.
                    ReplaceScopes(
                        txCtx,
                        revision.ID,
                        scopes,
                    ); err != nil {
                return err
            }

            oldRevisionID :=
                rule.PublishedRevisionID

            if err :=
                s.repository.
                    SwitchPublishedRevision(
                        txCtx,
                        rule,
                        revision,
                        operator,
                    ); err != nil {
                return err
            }

            return s.outbox.Append(
                txCtx,
                BuildRulePublishedEvent(
                    rule,
                    oldRevisionID,
                    revision.ID,
                    artifact,
                    scopes,
                ),
            )
        },
    )
}
```

## 34. 发布事件与索引更新

事件 Payload：

```json
{
  "tenantId": "TENANT-01",
  "ruleId": 1001,
  "oldRevisionId": 2001,
  "newRevisionId": 2002,
  "eventVersion": 12,
  "scopes": [
    {
      "scopeType": "DEVICE",
      "scopeValue": "DEVICE-01"
    }
  ],
  "currentCodes": [
    "TEMP001",
    "TEMP002",
    "TEMP003"
  ],
  "previousCodes": [],
  "checksum": "..."
}
```

消费者：

```text
移除旧 revisionID 的索引
加入新 revisionID 的索引
失效 RuleCache
旧 Program 可等待自然淘汰
广播规则变更事件
记录已处理 eventVersion
```

消费者必须幂等。

乱序保护：

```go
if event.EventVersion <=
    localAppliedVersion {
    return nil
}
```

---

## 35. 规则加载与缓存

两级缓存：

```text
RuleCache：
    revisionID → PublishedRuleRevision

ProgramCache：
    checksum → *vm.Program
```

规则对象：

```go
type PublishedRuleRevision struct {
    RuleID      int64
    RevisionID  int64
    TenantID    string
    RuleCode    string
    RuleName    string
    Priority    int

    MissingDataPolicy MissingDataPolicy

    Checksum       string
    SlotExpression string

    CurrentSlots []SlotDefinition
    PreviousSlots []SlotDefinition

    ExprVersion         string
    HostRegistryVersion string
}

type SlotDefinition struct {
    SlotIndex     int
    ParameterCode string
}
```

---

### 35.1 加载顺序

```text
revisionID
    ↓
RuleCache
    ↓ miss
数据库加载已发布 revision
    ↓
校验状态、指针和 Checksum
    ↓
ProgramCache 按 Checksum 查询
    ↓ miss
Expr 编译 slot_expression
    ↓
缓存 Program
```

使用 `singleflight` 防止并发冷启动重复查询和编译。

---

### 35.2 RuleLoader

```go
type RuleLoader struct {
    repository   RuleRepository
    ruleCache    RuleCache
    programCache ProgramCache

    loadGroup singleflight.Group
}
```

```go
func (l *RuleLoader) Load(
    ctx context.Context,
    revisionID int64,
) (
    *PublishedRuleRevision,
    *vm.Program,
    error,
) {
    rule, err :=
        l.loadRule(
            ctx,
            revisionID,
        )
    if err != nil {
        return nil, nil, err
    }

    program, err :=
        l.loadProgram(rule)
    if err != nil {
        return nil, nil, err
    }

    return rule, program, nil
}
```

---

## 36. Program 生命周期

```text
数据库：
    不保存 Program

Redis：
    不保存 Program

进程内：
    按 Checksum 缓存 Program
```

缓存策略：

```text
容量限制 LRU
+
较长 TTL
+
发布事件主动失效 RuleCache
```

新版本发布时：

```text
新事件使用新 revisionID
已开始执行的旧 revisionID 允许完成
旧 Program 无引用后自然淘汰
```

不需要强制中断旧版本判读。

---

## 37. 快照构建

执行表达式期间不能查询 Redis。

正确流程：

```text
RuleLoader 得到槽位定义
        ↓
一次 Pipeline / MGET 批量读取参数状态
        ↓
按槽位构造 C 和 P
        ↓
Expr 执行期间只读内存
```

```go
type SnapshotBuilder interface {
    Build(
        ctx context.Context,
        tenantID string,
        deviceID string,
        currentSlots []SlotDefinition,
        previousSlots []SlotDefinition,
    ) (JudgeEnv, error)
}
```

构建结果必须是本次判读独立对象，不与其他 goroutine 共享可变数据。

---

## 38. 快照构建伪代码

```go
func (b *RedisSnapshotBuilder) Build(
    ctx context.Context,
    tenantID string,
    deviceID string,
    currentSlots []SlotDefinition,
    previousSlots []SlotDefinition,
) (JudgeEnv, error) {
    codes :=
        UnionParameterCodes(
            currentSlots,
            previousSlots,
        )

    states, err :=
        b.stateStore.BatchGet(
            ctx,
            tenantID,
            deviceID,
            codes,
        )
    if err != nil {
        return JudgeEnv{}, err
    }

    env := JudgeEnv{
        C: make(
            []JudgeValue,
            len(currentSlots),
        ),
        P: make(
            []JudgeValue,
            len(previousSlots),
        ),
    }

    for _, slot :=
        range currentSlots {

        env.C[slot.SlotIndex] =
            BuildCurrentJudgeValue(
                slot,
                states[
                    slot.ParameterCode
                ],
            )
    }

    for _, slot :=
        range previousSlots {

        env.P[slot.SlotIndex] =
            BuildPreviousJudgeValue(
                slot,
                states[
                    slot.ParameterCode
                ],
            )
    }

    return env, nil
}
```

---

## 39. 表达式执行

状态：

```go
type EvaluationStatus string

const (
    StatusPass    EvaluationStatus = "PASS"
    StatusFail    EvaluationStatus = "FAIL"
    StatusUnknown EvaluationStatus = "UNKNOWN"
    StatusError   EvaluationStatus = "ERROR"
)
```

结果：

```go
type EvaluationResult struct {
    Status     EvaluationStatus
    Matched    *bool
    ReasonCode string
    Message    string
    Duration   time.Duration
}
```

执行：

```go
func Evaluate(
    program *vm.Program,
    env JudgeEnv,
) EvaluationResult {
    startedAt := time.Now()

    output, err :=
        expr.Run(
            program,
            env,
        )

    if err != nil {
        var unknown *UnknownError

        if errors.As(
            err,
            &unknown,
        ) {
            return EvaluationResult{
                Status:
                    StatusUnknown,

                ReasonCode:
                    unknown.ReasonCode,

                Message:
                    unknown.Message,

                Duration:
                    time.Since(
                        startedAt,
                    ),
            }
        }

        return EvaluationResult{
            Status:
                StatusError,

            ReasonCode:
                "EXPRESSION_EXECUTION_ERROR",

            Message:
                err.Error(),

            Duration:
                time.Since(
                    startedAt,
                ),
        }
    }

    matched, ok := output.(bool)
    if !ok {
        return EvaluationResult{
            Status:
                StatusError,

            ReasonCode:
                "BOOLEAN_RESULT_REQUIRED",

            Message:
                fmt.Sprintf(
                    "expected bool, got %T",
                    output,
                ),

            Duration:
                time.Since(
                    startedAt,
                ),
        }
    }

    if matched {
        return EvaluationResult{
            Status: StatusPass,
            Matched: boolPointer(true),
            ReasonCode:
                "EXPRESSION_MATCHED",
            Duration:
                time.Since(startedAt),
        }
    }

    return EvaluationResult{
        Status: StatusFail,
        Matched: boolPointer(false),
        ReasonCode:
            "EXPRESSION_NOT_MATCHED",
        Duration:
            time.Since(startedAt),
    }
}
```

---

## 40. Expr 执行安全

Expr 本身是表达式语言，但仍需限制业务输入。

本方案的关键安全边界是：

```text
不接受用户直接提交的 Expr 表达式
只接受条件树
后端生成固定模板表达式
```

因此用户无法生成：

```text
任意内建函数调用
任意字段访问
任意数组访问
let 变量
map / filter
正则表达式
日期函数
未知标识符
```

实际生成器只可能生成：

```text
C[index]
P[index]
eq
neq
gt
gte
lt
lte
between
outside
&&
||
!
括号
数字、字符串、布尔常量
```

宿主函数必须：

```text
纯内存
无 Redis
无数据库
无网络
无文件 IO
无锁等待
无 goroutine 泄漏
```

这样表达式运行时间由有限节点数和纯函数开销决定。

---

## 41. 数据事件完整处理流程

```text
1. 接收 DataEvent
2. 校验租户、设备、参数编码和质量码
3. 将 NUMBER 值转换为有限 float64
4. 转换失败、NaN 或 Infinity 时拒绝事件并记录数据错误
5. Redis Lua 原子更新 current / previous
6. DUPLICATE 或 STALE 直接结束
7. 根据 parameterCode 查询 Redis 倒排索引
8. 合并设备精确索引和租户全设备索引
9. 得到 revisionID 列表并去重
10. 按优先级加载规则
11. RuleCache 获取规则元数据
12. ProgramCache 获取 Expr Program
13. 按固定槽位批量读取 Redis
14. 构造 JudgeEnv.C 和 JudgeEnv.P
15. REQUIRE_ALL 时预检查所有槽位
16. expr.Run 执行
17. 映射 PASS / FAIL / UNKNOWN / ERROR
18. 写入 PostgreSQL 判读结果
19. 发布结果事件或触发后续告警
```

数据类型不再进入运行期分支；事件通过第 3 步后，后续所有数值都固定为 `float64`。

## 42. 数据事件处理伪代码

```go
func (e *JudgeEngine) HandleDataEvent(
    ctx context.Context,
    event DataEvent,
) error {
    normalizedEvent, err :=
        e.normalizer.Normalize(event)
    if err != nil {
        return err
    }

    updateResult, err :=
        e.stateStore.Update(
            ctx,
            normalizedEvent,
        )
    if err != nil {
        return err
    }

    switch updateResult.Status {
    case "DUPLICATE", "STALE":
        return nil
    }

    revisionIDs, err :=
        e.ruleIndex.FindRules(
            ctx,
            event.TenantID,
            event.DeviceID,
            event.ParameterCode,
        )
    if err != nil {
        return err
    }

    rules, err :=
        e.ruleLoader.LoadMany(
            ctx,
            revisionIDs,
        )
    if err != nil {
        return err
    }

    SortByPriority(rules)

    for _, loaded := range rules {
        env, err :=
            e.snapshotBuilder.Build(
                ctx,
                event.TenantID,
                event.DeviceID,
                loaded.Rule.CurrentSlots,
                loaded.Rule.PreviousSlots,
            )
        if err != nil {
            e.recordInfrastructureError(
                event,
                loaded.Rule,
                err,
            )
            continue
        }

        var result EvaluationResult

        if loaded.Rule.
            MissingDataPolicy ==
            MissingRequireAll {

            if err :=
                ValidateAllSlots(env); err != nil {

                result =
                    BuildUnknownResult(err)
            } else {
                result =
                    Evaluate(
                        loaded.Program,
                        env,
                    )
            }
        } else {
            result =
                Evaluate(
                    loaded.Program,
                    env,
                )
        }

        persisted :=
            BuildPersistedResult(
                event,
                loaded.Rule,
                env,
                result,
            )

        if err :=
            e.resultRepository.Save(
                ctx,
                persisted,
            ); err != nil {

            e.recordResultSaveError(
                event,
                loaded.Rule,
                err,
            )
        }

        e.resultPublisher.Publish(
            ctx,
            persisted,
        )
    }

    return nil
}
```

---

## 43. 规则加载失败与基础设施错误

需要区分：

```text
规则业务结果：
    PASS
    FAIL
    UNKNOWN
    ERROR

系统基础设施错误：
    Redis 不可用
    规则数据库不可用
    Program 编译缓存异常
    结果数据库写入失败
```

建议：

```text
表达式自身错误：
    保存 ERROR 判读结果

快照读取基础设施失败：
    记录系统错误并进入重试或死信
    不伪装成业务 UNKNOWN

结果保存失败：
    使用消息队列或本地 Outbox 保证结果最终写入
```

---

## 44. API 设计

### 44.1 参数查询

```http
GET /api/judge/parameters
```

查询条件：

```text
tenantId
deviceId
keyword
```

参数都是 NUMBER，因此不再提供 `dataType` 过滤条件。

### 44.2 创建规则

```http
POST /api/judge/rules
```

### 44.3 保存新修订版本

```http
POST /api/judge/rules/{ruleId}/revisions
```

请求中的固定值必须是 JSON number：

```json
{
  "right": {
    "type": "CONSTANT",
    "constant": 10.0
  }
}
```

### 44.4 校验规则

```http
POST /api/judge/rules/{ruleId}/revisions/{revisionId}/validate
```

返回：

```json
{
  "valid": true,
  "readableExpression": "...",
  "slotExpression": "...",
  "dependencies": {},
  "slots": {},
  "warnings": []
}
```

### 44.5 模拟运行

```http
POST /api/judge/rules/simulate
```

模拟值同样只能是 JSON number。模拟运行必须由后端重新校验和编译，前端模拟器只作交互辅助。

### 44.6 发布

```http
POST /api/judge/rules/{ruleId}/revisions/{revisionId}/publish
```

### 44.7 禁用

```http
POST /api/judge/rules/{ruleId}/disable
```

## 45. 缓存一致性

### 45.1 RuleCache

Key：

```text
revisionID
```

Value：

```text
PublishedRuleRevision
```

失效：

```text
RULE_PUBLISHED
RULE_DISABLED
RULE_DELETED
RULE_SCOPE_CHANGED
```

### 45.2 ProgramCache

Key：

```text
expression_checksum
```

Value：

```text
*vm.Program
```

Program 内容不可变，可由多个执行请求复用。

### 45.3 TTL

建议：

```text
RuleCache：
    主动失效 + 5~30 分钟 TTL

ProgramCache：
    容量 LRU + 较长 TTL

规则倒排索引：
    事件维护，不依赖短 TTL
```

TTL 只能作为故障兜底。

---

## 46. 索引重建

Redis 索引丢失或出现不一致时：

```text
1. 查询全部已启用规则
2. 读取 published_revision_id
3. 加载作用域
4. 加载依赖
5. 写入新版本索引
6. 校验规则数、依赖数和摘要
7. 原子切换 active-version
8. 延迟删除旧版本索引
```

不能直接清空线上索引再逐条重建。

---

## 47. 并发模型

推荐：

```text
Program：
    编译后共享

JudgeEnv：
    每次执行独立创建

JudgeValue：
    执行期间不可变

RuleCache：
    并发安全

ProgramCache：
    并发安全

Runtime：
    Expr 不需要为每次执行创建 JavaScript Runtime
```

事件处理可并发，但需要限制：

```text
单设备并发
单参数顺序
规则执行总并发
Redis Pipeline 大小
结果写入批量大小
```

如果数据中心已经按设备或参数保证顺序，可以按消息分区键：

```text
tenantId + deviceId + parameterCode
```

---

## 48. 性能优化

优先级从高到低：

1. 参数状态 Redis 原子更新；
2. 参数编码倒排索引，避免扫描规则；
3. Program 按 Checksum 缓存；
4. 固定槽位，避免运行时字符串 Map 查找；
5. Redis Pipeline 批量读取快照；
6. 数值预先标准化为 `float64`；
7. 规则加载使用 `singleflight`；
8. 热点规则预热；
9. 判读结果异步批量写入；
10. 对同一事件涉及的规则共享参数状态读取结果。

### 48.1 事件级状态共享

一个参数事件可能触发多个规则，这些规则可能依赖相同参数。

可引入事件级读取缓存：

```go
type EventStateCache map[string]ParameterState
```

在一个事件处理过程中：

```text
第一次需要 TEMP002：
    查询 Redis

后续规则需要 TEMP002：
    复用本次事件缓存
```

必须保证缓存只在单次事件处理范围内使用。

---

## 49. 规则执行顺序

规则索引返回集合没有稳定顺序。

加载后按：

```text
priority DESC
rule_id ASC
revision_id ASC
```

排序。

如果各规则互相独立，排序只用于结果稳定和可观测性。

如果未来规则之间存在依赖，则不应继续复用当前简单判读模型，而应引入明确的规则编排层。

---

## 50. 结果语义

| 状态 | 含义 |
|---|---|
| PASS | Expr 表达式返回 `true` |
| FAIL | Expr 表达式返回 `false` |
| UNKNOWN | 所需 NUMBER 数据缺失或质量无效 |
| ERROR | 数值标准化、规则编译或运行错误 |

常见 ReasonCode：

```text
EXPRESSION_MATCHED
EXPRESSION_NOT_MATCHED

CURRENT_VALUE_MISSING
PREVIOUS_VALUE_MISSING
INVALID_CURRENT_QUALITY
INVALID_PREVIOUS_QUALITY

INVALID_NUMBER_VALUE
NON_FINITE_NUMBER
INVALID_RANGE_BOUNDARY
BOOLEAN_RESULT_REQUIRED
EXPRESSION_COMPILE_ERROR
EXPRESSION_EXECUTION_ERROR
```

参数值不存在或质量无效属于 `UNKNOWN`；参数值不是合法有限 NUMBER 属于入口校验错误或 `ERROR`。

## 51. 数据回放

规则版本和结果必须支持回放。

回放输入：

```text
指定 revisionID
历史参数状态快照
指定触发事件
```

回放不能自动使用当前发布版本，否则历史结果不可复现。

```go
func Replay(
    ctx context.Context,
    revisionID int64,
    snapshot JudgeEnv,
) EvaluationResult
```

审计时应展示：

```text
当时规则树
当时槽位映射
当时 Expr 版本
当时宿主函数版本
当时数据快照
当时判读结果
```

---

## 52. 可观测性

指标：

```text
data_event_total
data_event_duplicate_total
data_event_stale_total

rule_index_lookup_duration
rule_index_revision_count

rule_cache_hit_ratio
program_cache_hit_ratio
program_compile_duration

snapshot_build_duration
snapshot_redis_command_count

evaluation_duration
evaluation_total{status}
evaluation_unknown_total{reason}
evaluation_error_total{reason}

rule_publish_total{status}
rule_validation_total{status}
outbox_pending_count
outbox_max_delay
```

日志字段：

```text
tenantId
deviceId
parameterCode
eventId
traceId

ruleId
revisionId
ruleCode
checksum

status
reasonCode
duration
```

---

## 53. 安全与权限

### 53.1 权限

```text
规则查看
规则创建
规则编辑
规则校验
规则发布
规则禁用
规则删除
规则回放
高级信息查看
```

发布权限应独立于编辑权限。

### 53.2 租户隔离

所有查询必须包含：

```text
tenant_id
```

不能仅凭：

```text
rule_id
revision_id
device_id
```

访问数据。

### 53.3 参数权限

前端参数列表只展示当前用户、租户和设备作用域允许使用的参数。

发布时后端重新校验参数权限。

---

## 54. 推荐项目目录

```text
internal/judge/
    model/
        event.go
        value.go
        result.go

    rule/
        model.go
        tree.go
        validator.go
        normalizer.go
        dependency.go
        slot.go
        expression.go
        compiler.go
        publisher.go
        loader.go
        repository.go

    exprhost/
        options.go
        value.go
        compare.go
        range.go
        error.go

    state/
        store.go
        redis_store.go
        update.lua

    snapshot/
        builder.go
        redis_builder.go

    index/
        rule_index.go
        redis_rule_index.go
        rebuild.go

    cache/
        rule_cache.go
        program_cache.go

    engine/
        engine.go
        evaluate.go
        replay.go

    outbox/
        repository.go
        dispatcher.go
        consumer.go

    result/
        repository.go
        publisher.go
```

---

## 55. 单元测试范围

### 条件树

```text
单条件
ALL 条件组
ANY 条件组
多层嵌套
否定节点
空条件组
重复节点 ID
最大深度
最大节点数
```

### NUMBER 标准化

```text
int / int32 / int64 转 float64
float32 转 float64
json.Number 转 float64
拒绝字符串数字
拒绝 NaN
拒绝正无穷和负无穷
```

### 数值比较

```text
EQ / NEQ
GT / GTE / LT / LTE
参数与固定数值比较
参数与参数比较
BETWEEN / OUTSIDE
范围下限大于上限
连续测量值容差提示
```

### 依赖与槽位

```text
current 依赖
previous 依赖
左右参数依赖
去重
排序
固定槽位稳定性
不同树顺序保留表达式顺序
```

### 表达式生成

```text
单条件
ALL → &&
ANY → ||
嵌套括号
否定
数值统一 float64
```

### Expr

```text
编译成功
根结果非 Boolean 被拒绝
Program 缓存复用
宿主函数错误映射
```

### 缺失数据

```text
ON_ACCESS 的 && 短路
ON_ACCESS 的 || 短路
REQUIRE_ALL 预检查
current 缺失
previous 缺失
质量无效
```

### Redis

```text
首次写入
current → previous
重复 eventId
乱序 sequence
乱序 sampleTime
NUMBER 字符串解析
TTL
原子性
```

### PostgreSQL 规则存储

```text
IDENTITY 主键
JSONB 编译产物
草稿创建
修订号唯一
发布事务
旧版本退役
发布版本不可变
作用域绑定 revision
依赖槽位唯一
Outbox 同事务
SKIP LOCKED 并发派发
禁用后索引移除
结果状态与 matched CHECK
```

### 加载和缓存

```text
RuleCache 命中
ProgramCache 命中
singleflight
PostgreSQL 回源
Checksum 校验
发布事件失效
```

## 56. 集成测试场景

### 示例一

规则：

```text
TEMP001 当前值等于 10
```

数据：

```text
TEMP001 current = 10
```

结果：

```text
PASS
```

### 示例二

规则：

```text
TEMP001 当前值等于 10
或者
TEMP003 当前值等于 1 且 TEMP002 当前值等于 2
```

数据：

```text
TEMP001 = 5
TEMP003 = 1
TEMP002 = 2
```

结果：

```text
PASS
```

### 示例三：ON_ACCESS 短路

规则：

```text
TEMP001 当前值等于 10
或者
MISSING 当前值等于 1
```

数据：

```text
TEMP001 = 10
MISSING 不存在
```

结果：

```text
PASS
```

### 示例四：REQUIRE_ALL

相同规则和数据，策略为：

```text
REQUIRE_ALL
```

结果：

```text
UNKNOWN
```

---

## 57. 版本升级策略

必须版本化：

```text
Expr 依赖版本
规则编译器版本
宿主函数注册版本
规范化策略版本
NUMBER 标准化策略版本
```

升级流程：

```text
1. 新版本在影子环境重新编译历史规则
2. 比较编译成功率
3. 使用历史数值快照双跑
4. 比较结果差异
5. 明确是否需要重新发布
6. 灰度升级判读节点
```

不能静默升级宿主函数语义。

例如：

```text
float64 精确相等策略改变
容差比较策略改变
NaN / Infinity 拒绝策略改变
质量码策略改变
范围边界是否包含端点发生改变
```

这些变化都必须升级 `host_registry_version` 或 `normalization_policy_version`。

## 58. 推荐的第一版范围

第一版支持：

```text
条件树
ALL / ANY
节点否定
current / previous
NUMBER 参数与常量比较
NUMBER 参数与参数比较
EQ / NEQ / GT / GTE / LT / LTE
BETWEEN / OUTSIDE
ON_ACCESS / REQUIRE_ALL
PostgreSQL 规则修订和发布
JSONB 条件树与编译产物
固定槽位
Expr Program 缓存
Redis current / previous
Redis 规则倒排索引
PASS / FAIL / UNKNOWN / ERROR
```

第一版不支持：

```text
STRING 参数
BOOLEAN 参数
字符串常量
布尔常量
循环
变量
任意 Expr 源码
时间窗口
连续 N 次
持续时间
滑动平均
事件序列
告警动作编排
远程函数
数据库查询函数
```

这些能力应作为独立的时序规则或工作流模块设计，不能强行塞进单次快照表达式。

## 59. 最终结论

推荐最终架构：

```text
前端：
    NUMBER-only 条件树可视化设计器

权威规则模型：
    RuleTree JSON

发布编译：
    结构校验
    float64 数值校验
    规范化
    依赖提取
    固定槽位
    表达式生成
    Expr 编译
    Checksum

数据库：
    PostgreSQL
    JSONB 保存条件树和编译产物
    TIMESTAMPTZ 保存业务时间
    Outbox 保证发布事件可靠

状态：
    Redis 原子维护 current / previous NUMBER

索引：
    parameterCode → published revisionID

执行：
    批量构造 JudgeEnv
    JudgeValue.Value 固定为 float64
    Go 宿主函数只读固定槽位
    Expr 执行 && / || / !
    Program 按 Checksum 缓存

结果：
    true  → PASS
    false → FAIL
    数值缺失或质量无效 → UNKNOWN
    非法数值或规则执行异常 → ERROR

存储：
    judge_rule：
        规则身份和发布指针

    judge_rule_revision：
        不可变条件树和编译版本

    judge_rule_dependency：
        参数依赖和固定槽位

    judge_rule_scope：
        修订版本适用设备范围

    judge_rule_outbox：
        可靠驱动索引和缓存更新

    judge_evaluation_result：
        每次判读结果和数值快照
```

最关键的落地原则：

1. 用户只编辑条件树，不编辑 Expr；
2. 所有输入参数和规则常量都只有 NUMBER；
3. NUMBER 在入口统一转换为有限 `float64`；
4. 后端只信任条件树，并重新生成全部编译产物；
5. 固定槽位只存在于发布版本和执行层；
6. Expr Program 只缓存在进程内；
7. current / previous 在 Redis 中原子维护；
8. PostgreSQL 发布事务与 Outbox 同时提交；
9. 执行结果必须绑定明确的规则修订版本；
10. 规则索引可版本化重建；
11. 规则语义变化必须显式版本化。

## 60. 技术依据与版本说明

本文中的 Expr 用法基于其官方能力：

```text
expr.Compile
expr.Env
expr.AsBool
expr.Function
expr.Run
```

Expr 官方文档说明其编译过程包含 AST 解析、类型检查、优化和字节码编译；自定义函数可通过 `expr.Function` 注册并提供类型签名；`expr.AsBool()` 可在编译阶段要求结果为 Boolean。

项目落地时应在 `go.mod` 中锁定确切版本，不应依赖未固定的最新版本。

参考：

- [Expr 官方网站](https://expr-lang.org/)
- [Expr Configuration](https://expr-lang.org/docs/configuration)
- [Expr Functions](https://expr-lang.org/docs/functions)
- [Expr Language Definition](https://expr-lang.org/docs/language-definition)
- [Expr GitHub](https://github.com/expr-lang/expr)
