# 判读规则：新增"卫星"维度

## 需求
1. 判读规则新增/编辑弹窗：**新增一列卫星列表**（值 = satelliteCode），与「规则基本信息」并列；后端按 satelliteCode 查 satelliteId 存储。
2. 选中卫星后，业务条件组里的参数下拉改为**二级菜单**：第一层 = 遥测包（显示 `packageName（packageCode）`），第二层 = 遥测参数（显示 `paraName（paraCode）`，按 paraCode 升序）。
3. 判读规则列表增加**卫星代号**列，显示对应 satelliteCode。

## 设计要点

### 后端
- **迁移 `011_judge_rule_satellite.sql`**：`judge_rule` 增加 `satellite_id BIGINT NULL`，加 `b_satellite.id` 外键（DEFERRABLE）+ 索引；存量数据 `NULL`（不强制回填）。
- **`rule.RuleDefinition`** 增加 `SatelliteCode string`（由前端传业务编码）。
- **`CreateRuleReq` / `UpdateRuleReq`**：增加 `SatelliteCode string`（业务编码）。
- **`RuleListItem`**：增加 `SatelliteCode string`（LEFT JOIN 带回）。
- **`Service.CreateRule` / `UpdateRule`**：用 SatelliteLookup 把 code → id；未传或查不到时 **satellite_id = NULL**（不强阻，向后兼容已有规则）。
- **`Repository.ListRules`**：LEFT JOIN `b_satellite s ON s.id = j.satellite_id`，SELECT `s.satellite_code AS satellite_code`。
- 新增小接口 `SatelliteLookup`：定义在 judge 包内（不引入 interpretation 包以免循环），由 app 层注入 `b_satellite` 的查询实现。

### 前端
- **`RuleDesignerPage.tsx`**：
  - 提升"卫星" Select 为强制项；弹窗模式也必须选。
  - 卫星选中后改用 **`getSatelliteTree(id)` 一次拉包+参数**（替换原 N+1 的 `listPackages` + 逐包 `listParams`）。
  - **参数下拉改用 Cascader**：第一层 `packageName（packageCode）`，第二层 `paraName（paraCode）`，按 paraCode 升序。`leftCode` / `rightCode` 的值仍是 `paraCode`（后端不变）。
  - Cascader 的搜索 label 形如 `AD_遥测包 / AD001_温度010（AD001_TEMP010）`。
- **`JudgeRuleListPage.tsx`**：
  - 弹窗的 `BasicFields` 改为 3 列（规则编码 / 规则名称 / 目标卫星），卫星下拉与 RuleDesigner 共享样式。
  - 提交时把 satelliteCode 传给 `upsertJudgeRule` → `createJudgeRuleApi` / `updateJudgeRuleApi`。
  - **新增"卫星代号"列**，显示 satelliteCode。
- **`judge.ts` / `judgeRule.ts`**：`CreateRuleReq` / `UpdateRuleReq` / `RuleListItem` / `JudgeRule` 加 `satelliteCode` / `satelliteId` 字段透传。
- **后端 NULL 兼容**：存量 judge_rule.satellite_id IS NULL 的行，列表显示空（"- 暂未绑定 -"），不报错。

## 兼容性
- 现有规则不强制绑定卫星（satellite_id 可空），发布/禁用/启用/判读流程不受影响。
- 编译/校验不感知卫星（校验器只看 parameter_code 白名单）。