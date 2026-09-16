# 判读规则：操作符重构 + JSON 输出精简

## 背景
判读规则当前的条件树模型 `RuleNode.Condition` 暴露了 8 个算子（EQ/NEQ/GT/GTE/LT/LTE/BETWEEN/OUTSIDE），配套 `Right/Lower/Upper/RightMode/RightCode/RightAccess` 等冗余字段；前端 publish JSON 里能看到 `rightValue/rightAccess/rightCode/lowerValue/upperValue` 等无效属性。本期按产品需求：
1. 删除冗余字段，引入统一的 `params: {v01, v02, v03}` 命名空间；
2. 算子改为二级菜单（5 大类 → 11 个具体算子）；
3. 后端 Expr 编译器按新算子重新实现；
4. 由于 UI 已固定"当前值"，删除 `AccessType / Previous` 概念；
5. "趋势类 / 更新类" 涉及历史窗口，本期按占位实现（永远 true / false），文档标注 TODO。

## 新算子清单

| 父类 | 算子 code | 入参 | 语义 |
|---|---|---|---|
| 计数类 | `mod_add` | v01=步长；v02=下限；v03=上限 | `(v - v02) % v01 == 0 && v >= v02 && v <= v03` |
| 阈值类 | `in_range` | v01=下限；v02=上限 | `v >= v01 && v <= v02` |
| 阈值类 | `out_of_range` | v01=下限；v02=上限 | `v < v01 \|\| v > v02` |
| 阈值类 | `gte` | v01=设定值 | `v >= v01` |
| 阈值类 | `lte` | v01=设定值 | `v <= v01` |
| 状态类 | `in_values` | v01=设定值（逗号分隔） | `v ∈ [v1, v2, ...]` |
| 状态类 | `not_in_values` | v01=设定值（逗号分隔） | `v ∉ [v1, v2, ...]` |
| 趋势类 | `increasing` | — | TODO（本期：永远 true） |
| 趋势类 | `decreasing` | — | TODO（本期：永远 true） |
| 更新类 | `update` | — | 永远 true |
| 更新类 | `skip_update` | — | 永远 false |

## 后端

### rule/model.go
- `CompareOperator` 枚举替换为 11 个新 code（字符串值小写）
- `ConditionNode.Right` / `Lower` / `Upper` 字段删除
- `ConditionNode` 新增 `Params map[string]string`（仅放实际用到的 v01/v02/v03）
- `ParameterOperand.AccessType` 删除（永远 current）
- `AccessType` / `AccessCurrent` / `AccessPrevious` / `OperandType` / `RightOperand` 整类型删除
- `Dependency.PreviousCodes` 删除
- `SlotMapping.PreviousSlots` 删除
- `DependencyJSON` / `SlotMappingJSON` 简化为只含 current

### rule/normalizer.go
- 移除对 accessType/right type 的归一化（不再存在）

### rule/validator.go
- 重写 `validOperator`：仅接受 11 个新算子
- 按算子校验 `Params`：
  - `mod_add`：v01/v02/v03 必填且有限数值；v01 > 0；v02 <= v03
  - `in_range` / `out_of_range`：v01/v02 必填；v01 <= v03
  - `gte` / `lte`：v01 必填
  - `in_values` / `not_in_values`：v01 必填且至少含一个数值
  - 其余（increasing/decreasing/update/skip_update）：无参数
- 移除 Right/Lower/Upper 校验

### rule/expression.go
- `BuildReadableExpression` / `BuildSlotExpression` 按新算子分支生成
- 旧 `between/outside` 生成逻辑删除

### rule/dependency.go
- `CollectRequirement` 只收集 `c.Left.ParameterCode` 到 `CurrentCodes`

### exprhost/functions.go
- 删除 `hostEQ/hostNEQ/hostGT/hostGTE/hostLT/hostLTE/hostBetween/hostOutside`
- 新增：
  - `hostModAdd(C, v01, v02, v03) bool`
  - `hostInRange(C, v01, v02) bool`
  - `hostOutOfRange(C, v01, v02) bool`
  - `hostGte(C, v01) bool`
  - `hostLte(C, v01) bool`
  - `hostInValues(C, v01 string) bool`（v01 解析为 []float64）
  - `hostNotInValues(C, v01) bool`
  - `hostIncreasing(C) bool`（永远 true）
  - `hostDecreasing(C) bool`（永远 true）
  - `hostUpdate(C) bool`（永远 true）
  - `hostSkipUpdate(C) bool`（永远 false）
- 在 `JudgeExprOptions` 注册新函数

### exprhost/options.go
- `CompilerVersion` 升 `v2`
- 删除 `eq/neq/gt/gte/lt/lte/between/outside` 注册
- 注册 11 个新函数

### rule/slot.go / dependency.go
- `AssignSlots` 不再处理 `PreviousCodes`

### rule/rule_test.go
- 重写 / 替换旧测试

## 前端

### platform/services/judge.ts
- `Operator` 联合类型更新
- `Condition` 类型：
  - `leftAccess` / `rightMode` / `rightValue` / `rightAccess` / `rightCode` / `lowerValue` / `upperValue` 全部删除
  - 新增 `params: { v01?, v02?, v03? }`
  - `left` 仅含 `parameterCode`
- `RuleNode` 类型同步

### platform/services/judgeRule.ts
- `JudgeRuleNode` / `Condition` / `Group` 类型更新
- `treeToBackend` / `treeFromBackend` / `summarizeRule` 重写
- `applyImportedJson` 适配新结构

### modules/interpretation/RuleDesignerPage.tsx
- 操作符 Select → Cascader 二级菜单（5 父类 × N 子类）
- 右值区按 `operator` 动态渲染对应 v0x 输入框
- 简化 publish JSON 输出（不再含 rightValue/rightAccess/rightCode/lowerValue/upperValue）

## 兼容性
- 存量 `judge_rule_revision` 里的旧 JSON（EQ/NEQ/... + Right/Lower/Upper）暂时无法被新版编译器编译（会因未知算子报错）。
- 处理方案：用户在编辑旧规则时通过"以空白模板打开"重建条件；存量发布规则继续运行（运行时走的是已编译 SlotExpression，不依赖条件树 JSON）。
- 不做自动迁移脚本；存量条件树的"以空白模板打开"路径已存在。

## 版本
- `CompilerVersion` v1 → v2
- `HostRegistryVersion` v1 → v2
- `NormalizationPolicyVersion` v1 → v2

## 范围外（本期不做）
- "趋势类 increasing / decreasing" 的历史窗口语义（需要窗口数据或状态机）。
- 字段值回退到 PostgreSQL 历史树 JSON 的自动兼容。
- 算子的 i18n key（中文 label 已硬编码在前端菜单）。