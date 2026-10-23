/**
 * daily-report 模块 — 类型定义
 */

/** 报表列表项 */
export interface ReportListItem {
  /** 唯一标识（使用日期字符串，便于 URL 语义化） */
  id: string;
  /** 报告日期，格式 YYYY-MM-DD */
  reportDate: string;
  /** 报告标题 */
  reportTitle: string;
  /** 报告状态 */
  status: 'completed' | 'in_progress' | 'draft' | 'failed';
  /** 创建时间（ISO 8601） */
  createdAt: string;
  /** 更新时间（ISO 8601） */
  updatedAt: string;
  /** 关联配置 ID（运行记录列表用） */
  configId?: string;
  /** 卫星名称 */
  satelliteName?: string;
  /** 触发方式 cron | manual */
  triggerType?: string;
  /** 运行摘要 */
  message?: string;
  /** 勾选规则数 */
  enabledRules?: number;
}

/** 报告运行记录（每次定时/手动触发一条） */
export interface ReportRun {
  id: string;
  taskId: string;
  configId: string;
  configName: string;
  satelliteName: string;
  styleCode: string;
  parentGUID: string;
  triggerType: string;
  startedAt: string;
  finishedAt: string;
  status: string;
  totalRules: number;
  enabledRules: number;
  message: string;
  /** 报告结论（详情页可编辑保存；空表示未保存过） */
  conclusion?: string;
}

/** 单次运行的判读明细（逐条规则真实结果） */
export interface ReportRunItem {
  itemGUID: string;
  paraCode: string;
  paraName: string;
  paraUnit: string;
  cmdCode: string;
  cmdName: string;
  algorithmName: string;
  values: Record<string, string>;
  remark: string;
  /** 实测工程值（判读时采集，未接入遥测时为空） */
  actualValue: string;
  passed: boolean;
  message: string;
  /** 首个异常点时间（RFC3339；正常或无时间时为空） */
  eventTime?: string;
}

// ===== 参数判读规则（来自卫星测控配置库，只读） =====

/**
 * 参数判读规则项（后端 GET /api/judge/param-rules 返回）
 * B_JUDGE_ITEM 按参数维度聚合，int64 字段均为 string（防 JS 精度丢失）
 */
export interface ParamRuleItem {
  /** 判读项 GUID（B_JUDGE_ITEM.GUID，覆盖层主键） */
  itemGUID: string;
  /** 参数代号（VALUE01），如 "NS0014" */
  paraCode: string;
  /** 参数名称（LEFT JOIN B_PARAM，可能为空） */
  paraName: string;
  /** 参数单位（LEFT JOIN B_PARAM，可能为空），如 "A" */
  paraUnit: string;
  /** 参数包 GUID（B_PARAM.PARA_CLASS_GUID，int64 → string；"0"=无归属） */
  paraClassGUID: string;
  /** 判读算法 GUID（主库 B_ALGORITHM） */
  algorithmGUID: string;
  /** 判读算法名称，如 "区间范围" */
  algorithmName: string;
  /** 判据 GUID（B_JUDGE） */
  judgeGUID: string;
  /** 判据编码，如 "A0001_B001" */
  judgeCode: string;
  /** 关联指令编码，如 "A0001" */
  cmdCode: string;
  /** 关联指令名称，如 "星载机A开B关" */
  cmdName: string;
  /** 超时时间（毫秒），如 "12000" */
  timeout: string;
  /** 是否影响序列：2301=影响，2300=不影响 */
  isEftSeq: string;
  /** 前缀标志：1=前缀判读，0=非前缀 */
  prenexFlag: string;
  /** 算法参数 VALUE01~VALUE20 中的非空项 */
  values: Record<string, string>;
  /** 判读项摘要，如 "NS0014_星载计算机A机工作电流；0.5；0.7；" */
  itemDesc: string;
  /** 项内排序 */
  orderBy: string;
}

/** 本地覆盖层单项（启用状态 + 备注，按卫星隔离存储于 localStorage） */
export interface ParamRuleOverride {
  enabled?: boolean;
  remark?: string;
}

/** 本地覆盖层：itemGUID → 覆盖内容 */
export type ParamRuleOverrides = Record<string, ParamRuleOverride>;

// ===== 每日判读报告配置（服务端持久化，替代本地覆盖层） =====

/** 配置列表中附带的任务摘要 */
export interface ReportTaskSummary {
  cronExpr: string;
  enabled: boolean;
  /** success | failed | running | '' */
  lastStatus: string;
  /** RFC3339，未运行为空串 */
  lastRunAt: string;
}

/** 报告配置实体（命名配置绑定单颗卫星） */
export interface ReportConfig {
  /** int64 → string（防 JS 精度丢失，仓库既有约定） */
  id: string;
  name: string;
  styleCode: string;
  parentGUID: string;
  satelliteName: string;
  remark: string;
  /** 报告周期天数（预设 3/5/7/30/90 或自定义 1~365） */
  periodDays: number;
  /** 负责人/编制人 */
  owner: string;
  itemCount: string;
  createdAt: string;
  updatedAt: string;
  /** 无任务时为 null */
  task: ReportTaskSummary | null;
}

/** 勾选项（存在即参与校验，保存用） */
export interface ConfigItem {
  itemGUID: string;
  remark: string;
}

/** 批量添加请求（字段全可选，都不传=添加全集） */
export interface BulkAddPayload {
  /** 与 param-rules 相同的关键词匹配 */
  keyword?: string;
  /** 参数包 GUID（string 防精度丢失）；不传=不按包过滤 */
  paraClassGUID?: string;
}

/** 批量添加结果 */
export interface BulkAddResult {
  /** 本次实际新增条数 */
  added: number;
  /** 已存在跳过条数 */
  skipped: number;
  /** 条件匹配到的规则总数 */
  total: number;
}

/** 已添加项 + 规则详情回显（后端经 judge 按 GUID 回显；exists=false 表示规则已从配置库移除） */
export interface ConfigItemDetail extends ParamRuleItem {
  remark: string;
  exists: boolean;
}

/** 定时任务（挂配置 1:1；无任务时 exists=false 其余为零值） */
export interface ReportTask {
  exists: boolean;
  id: string;
  configId: string;
  cronExpr: string;
  enabled: boolean;
  /** RFC3339，未运行为空串 */
  lastRunAt: string;
  /** success | failed | running | '' */
  lastStatus: string;
  lastMessage: string;
  createdAt: string;
  updatedAt: string;
}

/** 星上软件版本统计配置项（按遥测参数代号，与判读规则分离） */
export interface VersionConfigItem {
  paraCode: string;
  paraName: string;
  softwareName: string;
  /** CPU软件 | FPGA | '' */
  softwareCategory: string;
  remark: string;
  sortOrder: number;
}

/** 某次运行的星上软件版本统计快照 */
export interface ReportRunVersionItem {
  paraCode: string;
  paraName: string;
  softwareName: string;
  softwareCategory: string;
  remark: string;
  /** 周期内该点工程值，无遥测时为空 */
  actualValue: string;
  /** 出现时刻（RFC3339；无时间时为空） */
  eventTime?: string;
  sortOrder: number;
}
