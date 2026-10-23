/**
 * 故障处置配置 - 共享数据模型（types.ts）
 *
 * 严格对齐参考产物 fault_disposal_flow_config_vertical_plus_v17_yaml_preview.html
 * 的运行时模型：
 *   - 流程以「节点数组 + parentId」表达：fault（唯一根）/ judge / command；
 *   - 判读节点与指令节点的条件统一使用条件树 ConditionConfig（AND / OR 可嵌套）；
 *   - 布局坐标在运行时按 parentId 推导（竖向布局），不写入模型。
 *
 * 各组件统一从本文件导入类型，禁止各自造一套类型。
 */

/* ------------------------------------------------------------------ *
 * 条件树
 * ------------------------------------------------------------------ */

export type ConditionOperator =
  | 'between'
  | 'notBetween'
  | 'gt'
  | 'gte'
  | 'lt'
  | 'lte'
  | 'eq'
  | 'notUpdate'
  | 'update';

/** 条件叶子节点：单个遥测参数判读。 */
export interface ConditionLeaf {
  id: string;
  type: 'condition';
  /** 遥测参数代号（signal code）。 */
  signalCode: string;
  /** 遥测参数完整路径。 */
  signalPath: string;
  operator: ConditionOperator;
  /** 区间下界（between / notBetween）。 */
  min?: string;
  /** 区间上界（between / notBetween）。 */
  max?: string;
  /** 单一阈值（gt/gte/lt/lte/eq）。 */
  value?: string;
}

/** 条件分组节点：AND / OR 组合。 */
export interface ConditionGroup {
  id: string;
  type: 'group';
  logic: 'AND' | 'OR';
  /** 是否为显式创建的条件组（根容器为 false，不显示逻辑切换）。 */
  explicit?: boolean;
  children: ConditionNode[];
}

export type ConditionNode = ConditionGroup | ConditionLeaf;

/** 条件树配置：挂在 judge / command.monitor 上。 */
export interface ConditionConfig {
  /** 条件 id 自增种子。 */
  idSeed: number;
  tree: ConditionGroup;
  /** 属性面板中当前高亮的条件卡片。 */
  activeConditionId?: string | null;
  /** 主画布条件节点点击后待高亮的条件 id。 */
  pendingFocusConditionId?: string | null;
  /** 主画布条件节点高亮 id。 */
  integratedFocusId?: string | null;
}

/* ------------------------------------------------------------------ *
 * 故障基础信息（左栏表单）
 * ------------------------------------------------------------------ */

export type FaultType = 'E' | 'G';

export interface FaultInfo {
  faultType: FaultType;
  /** 三位流水号。 */
  faultSeq: string;
  /** 故障编号 = 故障类型 + 三位流水号。 */
  faultNo: string;
  /**
   * 目标卫星业务编码（对应 b_satellite.satellite_code）。
   *
   * 判读条件中的遥测参数按卫星隔离（b_param 通过 satellite_id 组织），
   * 因此必须先绑定卫星，才能加载该卫星的可选参数目录。空串表示未绑定。
   */
  satelliteCode: string;
  faultName: string;
  /** 故障等级（如「Ⅱ级」）。 */
  faultLevel: string;
  /** 责任分系统。 */
  subSystem: string;
  /** 相关分系统。 */
  relatedSubSystem: string;
  /** 处理方式。 */
  handlingMethod: string;
  /** 是否发生使用过：否 / 是 / 未知。 */
  usedBefore: string;
  /** 发生时段。 */
  occurPhase: string;
  /** 处理程序。 */
  handlingProcedure: string;
  /** 处理要求与注意事项。 */
  handlingRequirements: string;
  /** 风险分析说明。 */
  riskAnalysis: string;
}

/* ------------------------------------------------------------------ *
 * 流程节点
 * ------------------------------------------------------------------ */

/** 故障根节点（由 FaultInfo 同步）。 */
export interface FaultFlowNode {
  id: string;
  type: 'fault';
  name: string;
  number: string;
}

/** 判读节点。 */
export interface JudgeFlowNode {
  id: string;
  type: 'judge';
  parentId: string;
  conditionConfig: ConditionConfig;
  /** 判读描述（默认自动生成中文描述）。 */
  desc: string;
  /** 是否自动跟随条件生成描述。 */
  descAuto: boolean;
}

/** 指令节点。 */
export interface CommandFlowNode {
  id: string;
  type: 'command';
  parentId: string;
  /**
   * 指令组编码（b_instruction_group.ins_group_code）。
   *
   * 存**编码**而非组名：组名（ins_group_name）在库里没有唯一约束，
   * 同一卫星下可能存在多个同名组，用名字做引用会张冠李戴。
   * 展示用名称见 commandGroupName。
   */
  commandGroup: string;
  /**
   * 指令组名称（b_instruction_group.ins_group_name），仅用于界面与 Markdown 展示。
   *
   * 冗余自指令库，避免展示时再依赖指令库上下文（如保存阶段生成 markdown_text 时）。
   */
  commandGroupName?: string;
  /** 指令信息展示名，形如「K19_测控A复位FPGA」。 */
  commandName: string;
  /** 指令代号。 */
  commandCode?: string;
  /** 指令参数。 */
  commandParams?: string;
  /** 备注。 */
  commandRemarks?: string;
  /** 遥测监视条件树。 */
  monitorConditionConfig: ConditionConfig;
}

export type FlowNode = FaultFlowNode | JudgeFlowNode | CommandFlowNode;

/* ------------------------------------------------------------------ *
 * 故障库（DOC/DOCX 或百炼解析导入的原始结构）
 * ------------------------------------------------------------------ */

export interface RawCondition {
  signalCode?: string;
  signalPath?: string;
  telemetry?: string;
  parameter?: string;
  operator?: string;
  min?: string;
  max?: string;
  value?: string;
}

export interface RawStep {
  type?: string;
  commandCode?: string;
  commandName?: string;
  commandParams?: string;
  telemetryConditions?: RawCondition[];
  telemetryLogic?: string;
  remarks?: string;
  description?: string;
  desc?: string;
  conditions?: RawCondition[];
  logic?: string;
}

export interface RawFault {
  faultNo?: string;
  number?: string;
  faultName?: string;
  name?: string;
  responsibilitySubsystem?: string;
  subsystem?: string;
  faultLevel?: string;
  relatedSubsystem?: string;
  handlingMethod?: string;
  handling?: string;
  usedBefore?: string;
  determination?: string;
  faultDetermination?: string;
  determinationLogic?: string;
  determinationConditions?: RawCondition[];
  occurrencePeriod?: string;
  period?: string;
  procedure?: string;
  handlingRequirements?: string;
  riskAnalysis?: string;
  riskAnalysisDescription?: string;
}

/** 故障库条目（fault + flow 均为解析原始结构）。 */
export interface FaultLibraryEntry {
  id: string;
  sourceFileName: string;
  fault: RawFault;
  flow: RawStep[];
}

export interface RawPayload {
  chapterFound?: boolean;
  chapterTitle?: string;
  documentTitle?: string;
  warnings?: string[];
  faults?: Array<{ fault?: RawFault; flow?: RawStep[] } | RawFault>;
  fault?: RawFault;
  flow?: RawStep[];
  steps?: RawStep[];
}

/** 底部预览模式。 */
export type OutputMode = 'markdown' | 'yaml' | 'table';
