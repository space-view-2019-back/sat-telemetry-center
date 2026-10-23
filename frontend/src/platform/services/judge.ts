/**
 * 判读中心（judge）真实后端 API 客户端。
 *
 * 与后端 internal/modules/judge/handler.go 的路由一一对应。
 * 当后端不可达时，本模块抛出的错误由调用方兜底（保留原 localStorage 路径）。
 */

import { request } from '@/platform/request';

// 与后端 rule 包 CompareOperator 同构（11 种算子，按父类分组）。
// 设计要点（2026-08 重构）：
//   - 旧 EQ/NEQ/GT/GTE/LT/LTE/BETWEEN/OUTSIDE 全部删除；
//   - 每个算子通过 params: { v01?, v02?, v03? } 命名空间承载入参；
//   - 趋势类（increasing/decreasing）当前版本由后端占位实现（永远 true）；
//     更新类（update/skip_update）由后端常量实现（永远 true / false）。
export type Operator =
  | 'mod_add'        // 计数类：v01=步长；v02=下限；v03=上限
  | 'in_range'       // 阈值类：v01=下限；v02=上限
  | 'out_of_range'   // 阈值类：v01=下限；v02=上限
  | 'gte'            // 阈值类：v01=设定值
  | 'lte'            // 阈值类：v01=设定值
  | 'in_values'      // 状态类：v01=设定值（逗号分隔）
  | 'not_in_values'  // 状态类：v01=设定值（逗号分隔）
  | 'increasing'     // 趋势类：无
  | 'decreasing'     // 趋势类：无
  | 'update'         // 更新类：无
  | 'skip_update';   // 更新类：无

/**
 * 算子入参。键仅出现该算子实际需要的 v0x 命名。
 *   - mod_add:    { v01: '2', v02: '0', v03: '10' }
 *   - in_range:   { v01: '0', v02: '10' }
 *   - gte/lte:    { v01: '80' }
 *   - in_values:  { v01: '1,2,3' }
 *   - increasing/decreasing/update/skip_update: 不需要 params
 */
export interface OperatorParams {
  v01?: string;
  v02?: string;
  v03?: string;
}

// 算子左值：仅含 parameterCode（UI 固定为当前值）。
export interface LeftOperand {
  parameterCode: string;
}

export interface Condition {
  id: string;
  type: 'condition';
  left: LeftOperand;
  operator: Operator;
  params: OperatorParams;
}

export interface Group {
  id: string;
  type: 'group';
  connector: 'ALL' | 'ANY';
  children: Array<Condition | Group>;
}

export type RuleNode = Condition | Group;

export interface ScopeItem {
  scopeType: 'DEVICE' | 'ALL_DEVICES';
  scopeValue: string;
}

export interface CreateRuleReq {
  ruleCode: string;
  ruleName: string;
  priority?: number;
  missingDataPolicy?: 'ON_ACCESS' | 'REQUIRE_ALL';
  ruleTree: RuleNode;
  scope?: ScopeItem[];
  /**
   * 目标卫星的业务编码（前端弹窗下拉用）。
   * 后端按 b_satellite.satellite_code 反查 satellite_id 落库；
   * 空值时 satellite_id 保持 NULL（向后兼容存量规则）。
   */
  satelliteCode?: string;
}

export interface UpdateRuleReq {
  ruleName: string;
  priority?: number;
  missingDataPolicy?: 'ON_ACCESS' | 'REQUIRE_ALL';
  ruleTree: RuleNode;
  scope?: ScopeItem[];
  satelliteCode?: string;
}

export interface ListRulesParams {
  keyword?: string;
  status?: 'DRAFT' | 'PUBLISHED' | 'DISABLED' | 'DELETED';
  paramCode?: string;
  /** 可选；按规则绑定的卫星主键精确过滤 */
  satelliteId?: number | string;
  page?: number;
  page_size?: number;
}

export interface RuleListItem {
  id: string;
  ruleCode: string;
  ruleName: string;
  status: string;
  priority: number;
  missingDataPolicy: string;
  currentRevisionId?: string;
  paramCount: number;
  /**
   * 可读表达式（取当前版本，已发布规则即为发布版本），用于列表「判读条件」列直接展示，
   * 避免前端再做 walk-tree。后端 RuleListItem.readable_expression。
   */
  readableExpression?: string;
  /**
   * 目标卫星代号（来自后端 LEFT JOIN b_satellite 透传）。
   * 规则未绑定卫星时为空字符串，列表展示降级为「-」。
   */
  satelliteCode?: string;
  /**
   * 目标卫星主键 ID（后端 RuleListItem.satellite_id 透传，**字符串**）。
   *
   * 必须是字符串：雪花 ID 普遍超过 JS 安全整数范围（2^53），按 number 传输会丢精度，
   * 拼出的 /platform/satellites/{id}/tree 会是错的 ID（表现为参数树重复请求 / 加载失败）。
   *
   * 列表页点「编辑」时用它先拉参数树，保证「先加载参数信息、再加载规则信息」的顺序。
   * 规则未绑定卫星时为 null/undefined。
   */
  satelliteId?: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface RuleListResp {
  total: number;
  page: number;
  pageSize: number;
  list: RuleListItem[];
  stats: {
    total: number;
    published: number;
    draft: number;
    disabled: number;
    parameterCodes: number;
  };
}

export interface RuleDetailResp {
  rule: RuleListItem;
  draftRuleTree?: RuleNode;
  draftReadableExpression?: string;
  publishedRuleTree?: RuleNode;
  publishedReadableExpression?: string;
  publishedSlotExpression?: string;
  publishedChecksum?: string;
  publishedDependency?: { currentCodes: string[]; previousCodes: string[] };
  publishedSlotMapping?: { currentSlots: { slotIndex: number; parameterCode: string }[]; previousSlots: { slotIndex: number; parameterCode: string }[] };
  scope?: ScopeItem[];
}

export interface ValidateResp {
  valid: boolean;
  errors?: string[];
  warnings?: string[];
  readableExpression?: string;
  slotExpression?: string;
  dependency?: { currentCodes: string[]; previousCodes: string[] };
  slotMapping?: { currentSlots: { slotIndex: number; parameterCode: string }[]; previousSlots: { slotIndex: number; parameterCode: string }[] };
  checksum?: string;
}

export interface SimulateReq {
  ruleCode: string;
  scope?: ScopeItem[];
  missingDataPolicy?: 'ON_ACCESS' | 'REQUIRE_ALL';
  ruleTree: RuleNode;
  current: Record<string, number>;
  previous: Record<string, number>;
}

export interface SimulateResp {
  status: 'PASS' | 'FAIL' | 'UNKNOWN' | 'ERROR' | 'INVALID';
  matched?: boolean;
  reasonCode: string;
  message?: string;
  slotExpression: string;
  durationMicroseconds: number;
}

export interface EvaluationListItem {
  id: string;
  deviceId: string;
  ruleId: string;
  revisionId: string;
  ruleCode: string;
  triggerEventId: string;
  triggerParameterCode: string;
  triggerSampleTime: string;
  evaluationStatus: 'PASS' | 'FAIL' | 'UNKNOWN' | 'ERROR';
  matched?: boolean;
  reasonCode: string;
  message?: string;
  durationMicroseconds: number;
  createdAt: string;
}

export interface EvaluationListParams {
  ruleId?: string;
  deviceId?: string;
  status?: 'PASS' | 'FAIL' | 'UNKNOWN' | 'ERROR';
  startTime?: string;
  endTime?: string;
  page?: number;
  page_size?: number;
}

export interface EvaluationListResp {
  total: number;
  page: number;
  pageSize: number;
  list: EvaluationListItem[];
}

// =============================================================
// API 调用
// =============================================================

export async function listJudgeRulesApi(params: ListRulesParams = {}): Promise<RuleListResp> {
  return request<RuleListResp>({
    url: '/api/v1/judge/rules',
    method: 'GET',
    params,
  });
}

export async function getJudgeRuleApi(id: string): Promise<RuleDetailResp> {
  return request<RuleDetailResp>({
    url: `/api/v1/judge/rules/${id}`,
    method: 'GET',
  });
}

export async function createJudgeRuleApi(body: CreateRuleReq): Promise<{ id: string; revisionId: string; ruleCode: string }> {
  return request<{ id: string; revisionId: string; ruleCode: string }>({
    url: '/api/v1/judge/rules',
    method: 'POST',
    data: body,
  });
}

export async function updateJudgeRuleApi(
  id: string,
  body: {
    ruleName: string;
    priority?: number;
    missingDataPolicy?: 'ON_ACCESS' | 'REQUIRE_ALL';
    ruleTree: RuleNode;
    scope?: ScopeItem[];
    satelliteCode?: string;
  },
): Promise<{ revisionId: string }> {
  return request<{ revisionId: string }>({
    url: `/api/v1/judge/rules/${id}`,
    method: 'PUT',
    data: body,
  });
}

export async function deleteJudgeRuleApi(id: string): Promise<{ id: string }> {
  return request<{ id: string }>({
    url: `/api/v1/judge/rules/${id}`,
    method: 'DELETE',
  });
}

export async function publishJudgeRuleApi(id: string): Promise<{ id: string; retiredRevisionId?: string }> {
  return request<{ id: string; retiredRevisionId?: string }>({
    url: `/api/v1/judge/rules/${id}/publish`,
    method: 'POST',
  });
}

export async function disableJudgeRuleApi(id: string): Promise<{ id: string }> {
  return request<{ id: string }>({
    url: `/api/v1/judge/rules/${id}/disable`,
    method: 'POST',
  });
}

export async function enableJudgeRuleApi(id: string): Promise<{ id: string }> {
  return request<{ id: string }>({
    url: `/api/v1/judge/rules/${id}/enable`,
    method: 'POST',
  });
}

export interface PublishRuleReq {
  ruleId?: string;
  ruleCode?: string;
  ruleName: string;
  priority?: number;
  missingDataPolicy?: string;
  ruleTree: any;
  scope?: any[];
  satelliteCode?: string;
}

export interface PublishRuleResult {
  valid: boolean;
  errors?: string[];
  ruleId: string;
  revisionId: string;
  retiredRevisionId?: string;
}

export async function publishJudgeRuleDirect(body: PublishRuleReq): Promise<PublishRuleResult> {
  // 一站式发布：后端 POST /api/v1/judge/rules/publish
  // 服务端先校验，校验通过直接保存（新增或覆盖草稿）并发布，不再需要前端额外调用 :id/publish。
  return request<PublishRuleResult>({
    url: '/api/v1/judge/rules/publish',
    method: 'POST',
    data: body,
  });
}

export async function simulateJudgeRuleApi(body: SimulateReq): Promise<SimulateResp> {
  return request<SimulateResp>({
    url: '/api/v1/judge/rules/simulate',
    method: 'POST',
    data: body,
  });
}

export async function listRuleRevisionsApi(id: string): Promise<{ list: { id: number; revisionNo: number; status: string; checksum: string; createdBy: string; createdAt: string; publishedBy?: string; publishedAt?: string }[] }> {
  return request<{ list: { id: number; revisionNo: number; status: string; checksum: string; createdBy: string; createdAt: string; publishedBy?: string; publishedAt?: string }[] }>({
    url: `/api/v1/judge/rules/${id}/revisions`,
    method: 'GET',
  });
}

export async function listEvaluationResultsApi(params: EvaluationListParams = {}): Promise<EvaluationListResp> {
  return request<EvaluationListResp>({
    url: '/api/v1/judge/evaluations',
    method: 'GET',
    params,
  });
}

export async function listPublishedParameterCodesApi(): Promise<{ list: string[] }> {
  return request<{ list: string[] }>({
    url: '/api/v1/judge/rule-params',
    method: 'GET',
  });
}
