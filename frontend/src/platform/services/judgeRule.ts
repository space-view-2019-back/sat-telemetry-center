/**
 * 判读规则（判读中心）。
 *
 * 直接与后端 /api/v1/judge/* 交互，不使用 localStorage。
 * 后端不可用时由调用方捕获错误并通过 antd message 提示用户。
 */

import {
  createJudgeRuleApi,
  deleteJudgeRuleApi,
  disableJudgeRuleApi,
  enableJudgeRuleApi,
  getJudgeRuleApi,
  listJudgeRulesApi,
  listEvaluationResultsApi,
  listPublishedParameterCodesApi,
  publishJudgeRuleApi,
  updateJudgeRuleApi,
  publishJudgeRuleDirect,
  type CreateRuleReq,
  type EvaluationListItem,
  type EvaluationListParams,
  type EvaluationListResp,
  type ListRulesParams,
  type Operator,
  type RuleDetailResp,
  type RuleListItem,
  type RuleListResp,
  type RuleNode,
  type ScopeItem,
  type SimulateReq,
  type SimulateResp,
  type ValidateResp,
} from './judge';

// =============================================================
// 内部 JudgeRuleNode 类型（设计器本地形态，与后端 RuleNode 对应）
// =============================================================

export type Connector = 'all' | 'any';

export interface OperatorParams {
  v01?: string;
  v02?: string;
  v03?: string;
}

export interface Condition {
  id: string;
  type: 'condition';
  leftCode: string;       // 后端 Left.parameterCode
  operator: Operator;    // 小写 code
  params: OperatorParams;
}

export interface Group {
  id: string;
  type: 'group';
  connector: Connector;
  children: Array<Condition | Group>;
}

export type JudgeRuleNode = Condition | Group;
export type JudgeRuleStatus = 'PUBLISHED' | 'DRAFT' | 'ARCHIVED';

// 算子中文 label（前端 UI 用）。
export const OPERATOR_LABELS: Record<Operator, string> = {
  mod_add: '模加（mod_add）',
  in_range: '范围内（in_range）',
  out_of_range: '范围外（out_of_range）',
  gte: '大于等于（gte）',
  lte: '小于等于（lte）',
  in_values: '给定值命中（in_values）',
  not_in_values: '给定值未命中（not_in_values）',
  increasing: '递增（increasing）',
  decreasing: '递减（decreasing）',
  update: '更新（update）',
  skip_update: '不更新（skip_update）',
};

// 算子入参 label（用于右侧 v0x 输入框）。
export const PARAM_LABELS: Record<Operator, Array<{ key: 'v01' | 'v02' | 'v03'; label: string; placeholder: string }>> = {
  mod_add: [
    { key: 'v01', label: '步长', placeholder: '步长 (v01)' },
    { key: 'v02', label: '范围下限', placeholder: '下限 (v02)' },
    { key: 'v03', label: '范围上限', placeholder: '上限 (v03)' },
  ],
  in_range: [
    { key: 'v01', label: '范围下限', placeholder: '下限 (v01)' },
    { key: 'v02', label: '范围上限', placeholder: '上限 (v02)' },
  ],
  out_of_range: [
    { key: 'v01', label: '范围下限', placeholder: '下限 (v01)' },
    { key: 'v02', label: '范围上限', placeholder: '上限 (v02)' },
  ],
  gte: [
    { key: 'v01', label: '设定值', placeholder: '设定值 (v01)' },
  ],
  lte: [
    { key: 'v01', label: '设定值', placeholder: '设定值 (v01)' },
  ],
  in_values: [
    { key: 'v01', label: '设定值（多个用英文逗号分隔）', placeholder: '例如：1,2,3' },
  ],
  not_in_values: [
    { key: 'v01', label: '设定值（多个用英文逗号分隔）', placeholder: '例如：1,2,3' },
  ],
  increasing: [],
  decreasing: [],
  update: [],
  skip_update: [],
};

export interface JudgeRule {
  id: string;
  ruleCode: string;
  ruleName: string;
  status: JudgeRuleStatus;
  createdAt: string;
  updatedAt: string;
  /** 后端透传的可读表达式（已发布优先，否则回退到草稿）。 */
  readableExpression?: string;
  /** 后端透传的「涉及参数 code 数」。 */
  paramCount?: number;
  /** 目标卫星代号（业务编码，LEFT JOIN b_satellite 透传）。 */
  satelliteCode?: string;
  /** 目标卫星主键 ID；编辑时直接用它请求 /platform/satellites/{id}/tree，无需拉全量卫星列表反查。 */
  satelliteId?: string;
  /**
   * 规则条件树。
   *   - 列表接口（listJudgeRules）返回的 JudgeRule 这里是一个空占位 group；
   *   - 详情接口（getJudgeRule）正常返回时是完整的 GROUP/CONDITION 结构。
   */
  ruleTree?: JudgeRuleNode;
}

// =============================================================
// 内部：树形转换
// =============================================================

/**
 * 把前端 JudgeRuleNode 转为后端 RuleNode JSON 形态。
 *
 * 设计要点（2026-08 重构）：
 *   - 算子统一输出小写 code（如 mod_add / gte / in_range）；
 *   - 入参放在 `params: { v01, v02, v03 }` 命名空间；
 *   - 右值 / 上下限 / accessType 等冗余字段全部移除，发布 JSON 干净。
 */
export function treeToBackend(node: JudgeRuleNode): any {
  if (node.type === 'condition') {
    const c: any = {
      id: node.id,
      type: 'CONDITION',
      condition: {
        left: { parameterCode: node.leftCode },
        operator: node.operator,
        params: sanitizeParams(node.operator, node.params),
      },
    };
    return c;
  }
  return {
    id: node.id,
    type: 'GROUP',
    group: {
      connector: (node.connector || 'all').toUpperCase(),
      children: node.children.map(treeToBackend),
    },
  };
}

/**
 * 仅保留算子实际需要的 v0x 键（保持发布 JSON 干净；空对象不写入）。
 */
function sanitizeParams(op: Operator, p: OperatorParams): Record<string, string> {
  const out: Record<string, string> = {};
  const keys = (PARAM_LABELS[op] || []).map((x) => x.key);
  keys.forEach((k) => {
    const v = (p as any)[k];
    if (v !== undefined && v !== null && String(v).trim() !== '') {
      out[k] = String(v);
    }
  });
  return out;
}

/**
 * 把后端 RuleNode 树转成前端 JudgeRuleNode（小写 type）。
 *
 * 防御：脏数据 / 未知算子 / 缺失字段一律返回 null；调用方应识别并提示用户。
 */
function treeFromBackend(node: any): JudgeRuleNode | null {
  if (!node || typeof node !== 'object') return null;
  const rawType = node.type;
  if (typeof rawType !== 'string' || rawType === '') return null;
  const t = rawType.toLowerCase();
  if (t === 'condition') {
    // 兼容两种存储形态：
    //   1) 标准后端结构：{ condition: { left: { parameterCode }, operator, params } }
    //   2) 前端扁平结构（历史数据）：{ leftCode, operator, params }
    const c = node.condition || {};
    const leftCode =
      (c.left && c.left.parameterCode) ||
      node.leftCode ||
      '';
    const op = (c.operator || node.operator || '').toLowerCase();
    if (!op) return null;
    return {
      id: node.id || `cond_${Math.random()}`,
      type: 'condition',
      leftCode,
      operator: op as Operator,
      params: sanitizeParams(op as Operator, c.params || node.params || {}),
    };
  }
  if (t === 'group') {
    // 兼容标准结构（node.group.children）与扁平结构（node.children）
    const g = node.group || {};
    const rawChildren = Array.isArray(g.children)
      ? g.children
      : Array.isArray(node.children)
        ? node.children
        : [];
    const mapped = rawChildren
      .map(treeFromBackend)
      .filter((c: JudgeRuleNode | null): c is JudgeRuleNode => c !== null);
    return {
      id: node.id || `group_${Math.random()}`,
      type: 'group',
      connector: ((g.connector || node.connector || 'ALL')).toLowerCase() as Connector,
      children: mapped,
    };
  }
  return null;
}

function listItemToRule(it: RuleListItem): JudgeRule {
  return {
    id: it.id,
    ruleCode: it.ruleCode,
    ruleName: it.ruleName,
    status: it.status === 'DISABLED' ? 'ARCHIVED' : (it.status as JudgeRuleStatus),
    createdAt: it.createdAt,
    updatedAt: it.updatedAt,
    readableExpression: it.readableExpression,
    paramCount: it.paramCount,
    satelliteCode: it.satelliteCode,
    satelliteId: it.satelliteId != null ? String(it.satelliteId) : undefined,
    ruleTree: { id: 'root', type: 'group', connector: 'all', children: [] } as Group,
  };
}

// =============================================================
// 公开 API
// =============================================================

export interface ListJudgeRulesParams {
  keyword?: string;
  status?: JudgeRuleStatus;
  paramCode?: string;
  /** 可选；按规则绑定的卫星主键精确过滤 */
  satelliteId?: number | string;
  page?: number;
  page_size?: number;
}

export interface ListJudgeRulesResult {
  list: JudgeRule[];
  total: number;
  page: number;
  page_size: number;
  stats: {
    total: number;
    published: number;
    draft: number;
    parameterCodes: number;
  };
}

export async function listJudgeRules(params: ListJudgeRulesParams = {}): Promise<ListJudgeRulesResult> {
  const apiParams: ListRulesParams = {
    keyword: params.keyword,
    paramCode: params.paramCode,
    satelliteId: params.satelliteId,
    page: params.page,
    page_size: params.page_size,
  };
  if (params.status) {
    apiParams.status = params.status === 'ARCHIVED' ? 'DISABLED' : params.status;
  }
  const resp: RuleListResp = await listJudgeRulesApi(apiParams);
  return {
    list: resp.list.map(listItemToRule),
    total: resp.total,
    page: resp.page,
    page_size: resp.pageSize,
    stats: {
      total: resp.stats.total,
      published: resp.stats.published,
      draft: resp.stats.draft,
      parameterCodes: resp.stats.parameterCodes,
    },
  };
}

/**
 * 取规则详情。
 *
 * 数据完整性保证：草稿/发布版本的 revision 一定能查到（DB FK 约束）。
 * 若两者都缺失或格式异常，ruleTree 字段为 null（前端弹窗「以空白模板打开」路径已处理）。
 */
export async function getJudgeRule(id: string): Promise<JudgeRule | null> {
  const resp: RuleDetailResp = await getJudgeRuleApi(id);
  // 编辑场景优先使用草稿树（草稿是用户编辑的源，且未经过发布时的规范化折叠）；
  // 无草稿树时（如仅有发布版本）再回退到发布树。
  const rawTree = resp.draftRuleTree || resp.publishedRuleTree;
  const tree = rawTree ? treeFromBackend(rawTree) : null;
  return {
    id: resp.rule.id,
    ruleCode: resp.rule.ruleCode,
    ruleName: resp.rule.ruleName,
    status: (resp.rule.status === 'DISABLED' ? 'ARCHIVED' : resp.rule.status) as JudgeRuleStatus,
    createdAt: resp.rule.createdAt,
    updatedAt: resp.rule.updatedAt,
    readableExpression: resp.rule.readableExpression,
    paramCount: resp.rule.paramCount,
    satelliteCode: resp.rule.satelliteCode,
    satelliteId: resp.rule.satelliteId != null ? String(resp.rule.satelliteId) : undefined,
    ruleTree: (tree ?? undefined) as JudgeRuleNode | undefined,
  };
}

export interface UpsertJudgeRuleInput {
  id?: string;
  ruleCode: string;
  ruleName: string;
  ruleTree: JudgeRuleNode;
  status?: JudgeRuleStatus;
  /** 目标卫星的业务编码（弹窗内选择）。 */
  satelliteCode?: string;
}

export async function upsertJudgeRule(input: UpsertJudgeRuleInput): Promise<JudgeRule> {
  const safeTree: JudgeRuleNode =
    input.ruleTree ?? ({ id: 'root', type: 'group', connector: 'all', children: [] } as Group);
  if (input.id) {
    await updateJudgeRuleApi(input.id, {
      ruleName: input.ruleName,
      ruleTree: treeToBackend(safeTree) as RuleNode,
      scope: [],
      satelliteCode: input.satelliteCode,
    });
    return (await getJudgeRule(input.id))!;
  }
  const body: CreateRuleReq = {
    ruleCode: input.ruleCode || '',
    ruleName: input.ruleName,
    ruleTree: treeToBackend(safeTree) as RuleNode,
    scope: [],
    satelliteCode: input.satelliteCode,
  };
  const created = await createJudgeRuleApi(body);
  const finalCode = (created as any).ruleCode || input.ruleCode;
  return {
    id: created.id,
    ruleCode: finalCode,
    ruleName: input.ruleName,
    status: (input.status || 'DRAFT') as JudgeRuleStatus,
    createdAt: new Date().toISOString(),
    updatedAt: new Date().toISOString(),
    satelliteCode: input.satelliteCode,
    ruleTree: safeTree,
  };
}

export async function duplicateJudgeRule(id: string): Promise<JudgeRule | null> {
  const src = await getJudgeRule(id);
  if (!src) return null;
  if (!src.ruleTree) {
    return upsertJudgeRule({
      id: undefined,
      ruleCode: '',
      ruleName: `${src.ruleName}（副本）`,
      ruleTree: { id: 'root', type: 'group', connector: 'all', children: [] } as Group,
      status: 'DRAFT',
      satelliteCode: src.satelliteCode,
    });
  }
  return upsertJudgeRule({
    id: undefined,
    ruleCode: '',
    ruleName: `${src.ruleName}（副本）`,
    ruleTree: src.ruleTree,
    status: 'DRAFT',
    satelliteCode: src.satelliteCode,
  });
}

export async function deleteJudgeRule(id: string): Promise<boolean> {
  await deleteJudgeRuleApi(id);
  return true;
}

export async function setJudgeRuleStatus(id: string, status: JudgeRuleStatus): Promise<JudgeRule | null> {
  if (status === 'PUBLISHED') {
    await publishJudgeRuleApi(id);
  } else if (status === 'ARCHIVED') {
    await disableJudgeRuleApi(id);
  } else {
    await disableJudgeRuleApi(id);
  }
  return await getJudgeRule(id);
}

export async function listJudgeRuleParamCodes(): Promise<string[]> {
  const resp = await listPublishedParameterCodesApi();
  return resp.list || [];
}

/**
 * 发布规则：调用后端 POST /api/v1/judge/rules/:id/publish，
 * 将已保存的规则状态由 DRAFT 变更为 PUBLISHED（生成发布版本）。
 * 该接口基于已保存的规则数据，因此调用前需先 upsertJudgeRule 落库。
 */
export async function publishJudgeRule(id: string): Promise<{ id: string; retiredRevisionId?: string }> {
  return publishJudgeRuleApi(id);
}

// 暴露后端直连 API（给更高级页面使用）
export {
  createJudgeRuleApi,
  deleteJudgeRuleApi,
  disableJudgeRuleApi,
  enableJudgeRuleApi,
  getJudgeRuleApi,
  listJudgeRulesApi,
  listEvaluationResultsApi,
  listPublishedParameterCodesApi,
  publishJudgeRuleApi,
  updateJudgeRuleApi,
  publishJudgeRuleDirect,
  type CreateRuleReq,
  type EvaluationListItem,
  type EvaluationListParams,
  type EvaluationListResp,
  type RuleDetailResp,
  type RuleListItem,
  type RuleListResp,
  type RuleNode,
  type ScopeItem,
  type SimulateReq,
  type SimulateResp,
  type ValidateResp,
};