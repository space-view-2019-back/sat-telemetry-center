// Package fault_disposal 提供「故障处置流程配置」的配置管理能力。
//
// 职责：
//   - 故障处置流程（故障基础信息 + 判读分支 + 处置指令）的草稿保存与发布；
//   - 发布时物化下发给下游的 YAML 文本，并记录流程树 / YAML 两侧校验和；
//   - 从流程树中提取遥测参数引用，支撑按参数数据范围做权限校验与参数反查。
//
// 数据源边界（仅 PostgreSQL）：
//   - fault_disposal            身份 + 当前版本指针 + 流程规模计数
//   - fault_disposal_revision   不可变修订版本（fault_info_json / flow_tree_json / yaml_text）
//   - fault_disposal_param_ref  修订版本引用的遥测参数明细
//
// 只读依赖的库表（不在本模块创建，属 interpretation 模块的领域）：
//   - b_satellite  卫星（satellite_code → id 反查）
//   - b_param      遥测参数（发布前白名单校验）
//
// 与判读中心（judge）的关系：
//   本模块只管「配置」，不参与运行期判读执行。流程中的判读条件与 judge 复用同一批
//   遥测参数（b_param），参数白名单规则保持一致（para_type = 11 的无用类不参与判读）。
//
// 版本状态机：
//   - fault_disposal.status：DRAFT / PUBLISHED / DISABLED / DELETED
//   - fault_disposal_revision.status：DRAFT / PUBLISHED / RETIRED
//   草稿原地更新（同版本多次编辑不新增 revision_no），发布时新建 / 提升版本，
//   旧发布版本置 RETIRED。
package fault_disposal
