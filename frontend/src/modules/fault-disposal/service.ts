/**
 * 故障处置配置 - 存储服务（service.ts）
 *
 * 与后端 `internal/modules/fault_disposal/handler.go` 的路由一一对应：
 *   - GET    /api/v1/fault-disposal/flows                 列表
 *   - POST   /api/v1/fault-disposal/flows                 新建（存草稿 / 保存并发布）
 *   - GET    /api/v1/fault-disposal/flows/:id             详情
 *   - PUT    /api/v1/fault-disposal/flows/:id             更新
 *   - DELETE /api/v1/fault-disposal/flows/:id             软删除
 *   - POST   /api/v1/fault-disposal/flows/:id/publish     发布
 *   - POST   /api/v1/fault-disposal/flows/:id/duplicate   复制为草稿
 *
 * 数据库表（migrations/015~017）：fault_disposal / fault_disposal_revision /
 * fault_disposal_param_ref；参数引用由后端从流程树中自动提取，前端无需关心。
 *
 * 职责边界：
 *   - YAML / Markdown 渲染器**只存在于前端**（outputModel.ts），发布时随请求体提交，
 *     后端只负责存储产物并计算校验和；这样渲染逻辑只有一份，不会双向漂移。
 *   - 提交前剥离 ConditionConfig 上的前端交互态字段（下同 sanitizeNodes），
 *     否则高亮/自增种子之类的会话状态会让同一业务内容产生不同 checksum。
 */

import { request } from '@/platform/request';
import type {
  CommandFlowNode,
  ConditionConfig,
  ConditionGroup,
  ConditionNode,
  FaultInfo,
  FaultType,
  FlowNode,
  JudgeFlowNode,
} from './types';
import { buildMarkdown, buildYamlText, toFaultInfoView } from './outputModel';

/* ------------------------------------------------------------------ *
 * 对外类型
 * ------------------------------------------------------------------ */

/** 与 fault_disposal.status 的 CHECK 约束对齐。 */
export type FaultDisposalStatus = 'DRAFT' | 'PUBLISHED' | 'DISABLED';

export interface FaultDisposalListItem {
  id: string;
  faultNo: string;
  faultName: string;
  faultType: FaultType;
  faultLevel: string;
  subSystem: string;
  /** 目标卫星业务编码；未绑定为空串。 */
  satelliteCode: string;
  status: FaultDisposalStatus;
  /** 当前版本号（fault_disposal_revision.revision_no）。 */
  revisionNo: number;
  judgeCount: number;
  commandCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface FaultDisposalDetail extends FaultDisposalListItem {
  fault: FaultInfo;
  nodes: FlowNode[];
  /** 仅已发布版本有值（对应 yaml_text）；草稿为空串，由前端实时渲染预览。 */
  yamlText: string;
  /** flow_tree_json 的校验和（后端 sha256）。 */
  checksum: string;
}

export interface ListFaultDisposalsParams {
  keyword?: string;
  status?: FaultDisposalStatus;
  faultType?: FaultType;
  page?: number;
  page_size?: number;
}

export interface ListFaultDisposalsResult {
  list: FaultDisposalListItem[];
  total: number;
  page: number;
  page_size: number;
  stats: {
    total: number;
    published: number;
    draft: number;
  };
}

export interface SaveFaultDisposalInput {
  /** 为空表示新增（POST）；非空表示覆盖保存（PUT）。 */
  id?: string;
  fault: FaultInfo;
  nodes: FlowNode[];
  /** 目标状态：DRAFT（存草稿，默认）/ PUBLISHED（保存并发布）。 */
  status?: FaultDisposalStatus;
  satelliteCode?: string;
}

/** 保存 / 发布 / 复制的返回（对应后端 SaveFlowResp）。 */
export interface FaultDisposalSaveResult {
  id: string;
  revisionId: string;
  revisionNo: number;
  status: FaultDisposalStatus;
  faultNo: string;
  faultName: string;
}

/* ------------------------------------------------------------------ *
 * 条件树：提交清洗 / 回显重建
 * ------------------------------------------------------------------ */

function clone<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T;
}

function emptyConditionTree(): ConditionGroup {
  return { id: 'g0', type: 'group', logic: 'AND', explicit: false, children: [] };
}

/** 收集 `cond_N` 的最大序号，返回下一个可用种子（保证回显后新增条件 id 不冲突）。 */
function nextConditionSeed(node: ConditionNode): number {
  let max = 0;
  const walk = (n: ConditionNode) => {
    const matched = /^cond_(\d+)$/.exec(String(n.id || ''));
    if (matched) max = Math.max(max, Number(matched[1]));
    if (n.type === 'group') (n.children || []).forEach(walk);
  };
  walk(node);
  return max + 1;
}

/** ConditionConfig → 落库形态（只保留条件树，剥离交互态）。 */
function sanitizeConditionConfig(config?: ConditionConfig | null): { tree: ConditionNode } {
  return { tree: clone(config?.tree ?? emptyConditionTree()) };
}

/** 落库形态 → ConditionConfig（重建交互态字段，回显后编辑器可继续编辑）。 */
function hydrateConditionConfig(raw: unknown): ConditionConfig {
  const stored = (raw || {}) as { tree?: ConditionNode };
  const tree = (stored.tree as ConditionGroup) || emptyConditionTree();
  return {
    idSeed: nextConditionSeed(tree),
    tree,
    activeConditionId: null,
    pendingFocusConditionId: null,
    integratedFocusId: null,
  };
}

/**
 * 流程节点 → 提交形态（剥离前端交互态）。
 *
 * `idSeed` / `activeConditionId` / `pendingFocusConditionId` / `integratedFocusId`
 * 只在编辑会话内有意义，落库会让同一业务内容产生不同哈希，破坏版本比对与 checksum 校验。
 */
function sanitizeNodes(nodes: FlowNode[]): unknown[] {
  return nodes.map((node) => {
    if (node.type === 'judge') {
      return {
        id: node.id,
        type: 'judge',
        parentId: node.parentId,
        conditionConfig: sanitizeConditionConfig(node.conditionConfig),
        desc: node.desc,
        descAuto: node.descAuto,
      };
    }
    if (node.type === 'command') {
      return {
        id: node.id,
        type: 'command',
        parentId: node.parentId,
        commandGroup: node.commandGroup,
        commandGroupName: node.commandGroupName ?? '',
        commandName: node.commandName,
        commandCode: node.commandCode ?? '',
        commandParams: node.commandParams ?? '',
        commandRemarks: node.commandRemarks ?? '',
        monitorConditionConfig: sanitizeConditionConfig(node.monitorConditionConfig),
      };
    }
    return { id: node.id, type: 'fault', name: node.name, number: node.number };
  });
}

/** 提交形态 → 流程节点（回显到画布）。 */
function hydrateNodes(stored: unknown): FlowNode[] {
  const list = Array.isArray(stored) ? (stored as Array<Record<string, unknown>>) : [];
  const out: FlowNode[] = [];

  list.forEach((raw) => {
    const type = String(raw.type || '');
    const id = String(raw.id || '');
    if (!id) return;

    if (type === 'fault') {
      out.push({
        id,
        type: 'fault',
        name: String(raw.name ?? ''),
        number: String(raw.number ?? ''),
      });
      return;
    }

    if (type === 'judge') {
      out.push({
        id,
        type: 'judge',
        parentId: String(raw.parentId ?? ''),
        conditionConfig: hydrateConditionConfig(raw.conditionConfig),
        desc: String(raw.desc ?? ''),
        descAuto: raw.descAuto !== false,
      } as JudgeFlowNode);
      return;
    }

    if (type === 'command') {
      out.push({
        id,
        type: 'command',
        parentId: String(raw.parentId ?? ''),
        commandGroup: String(raw.commandGroup ?? ''),
        commandGroupName: String(raw.commandGroupName ?? ''),
        commandName: String(raw.commandName ?? ''),
        commandCode: String(raw.commandCode ?? ''),
        commandParams: String(raw.commandParams ?? ''),
        commandRemarks: String(raw.commandRemarks ?? ''),
        monitorConditionConfig: hydrateConditionConfig(raw.monitorConditionConfig),
      } as CommandFlowNode);
    }
  });

  return out;
}

/* ------------------------------------------------------------------ *
 * 请求组装
 * ------------------------------------------------------------------ */

/** 前端渲染器版本：渲染逻辑变更时必须升版，便于后端追溯历史产物。 */
const RENDERER_VERSION = '1.0.0';

interface SaveFlowBody {
  fault: FaultInfo;
  nodes: unknown[];
  status: 'DRAFT' | 'PUBLISHED';
  satelliteCode: string;
  yamlText?: string;
  markdownText?: string;
  rendererVersion: string;
}

function buildSaveBody(
  input: SaveFaultDisposalInput,
  status: 'DRAFT' | 'PUBLISHED',
): SaveFlowBody {
  const body: SaveFlowBody = {
    fault: input.fault,
    nodes: sanitizeNodes(input.nodes),
    status,
    satelliteCode: input.satelliteCode ?? input.fault.satelliteCode ?? '',
    rendererVersion: RENDERER_VERSION,
  };
  if (status === 'PUBLISHED') {
    // 渲染用**原始** nodes：渲染器只读业务字段，与提交用的精简形态结果一致。
    const info = toFaultInfoView(input.fault);
    body.yamlText = buildYamlText(info, input.nodes);
    body.markdownText = buildMarkdown(info, input.nodes);
  }
  return body;
}

function normalizeStatus(status?: FaultDisposalStatus): 'DRAFT' | 'PUBLISHED' {
  return status === 'PUBLISHED' ? 'PUBLISHED' : 'DRAFT';
}

function toListItem(dto: FaultDisposalListItem): FaultDisposalListItem {
  return {
    ...dto,
    satelliteCode: dto.satelliteCode ?? '',
    judgeCount: dto.judgeCount ?? 0,
    commandCount: dto.commandCount ?? 0,
  };
}

/* ------------------------------------------------------------------ *
 * 对外 API
 * ------------------------------------------------------------------ */

export async function listFaultDisposals(
  params: ListFaultDisposalsParams = {},
): Promise<ListFaultDisposalsResult> {
  const data = await request<ListFaultDisposalsResult>({
    url: '/api/v1/fault-disposal/flows',
    method: 'GET',
    params: {
      keyword: params.keyword,
      status: params.status,
      faultType: params.faultType,
      page: params.page,
      page_size: params.page_size,
    },
  });
  return {
    ...data,
    list: (data.list || []).map(toListItem),
    stats: data.stats ?? { total: 0, published: 0, draft: 0 },
  };
}

export async function getFaultDisposal(id: string): Promise<FaultDisposalDetail | null> {
  try {
    const data = await request<FaultDisposalDetail & { nodes: unknown }>({
      url: `/api/v1/fault-disposal/flows/${id}`,
      method: 'GET',
    });
    return {
      ...toListItem(data),
      fault: data.fault,
      nodes: hydrateNodes(data.nodes),
      yamlText: data.yamlText ?? '',
      checksum: data.checksum ?? '',
    };
  } catch (e: any) {
    // 404 视为「不存在」，返回 null 由调用方提示；其余错误继续上抛。
    if (e?.response?.status === 404 || e?.code === 40401) return null;
    throw e;
  }
}

/**
 * 保存故障处置流程。
 *
 * 状态机语义（后端实现）：
 *   - DRAFT：原地更新当前草稿版本；无草稿则新建 revision_no = max + 1；
 *   - PUBLISHED：草稿提升为发布版本（物化 yaml_text），旧发布版本置 RETIRED。
 */
export async function saveFaultDisposal(
  input: SaveFaultDisposalInput,
): Promise<FaultDisposalSaveResult> {
  const status = normalizeStatus(input.status);
  const body = buildSaveBody(input, status);

  if (input.id) {
    return request<FaultDisposalSaveResult>({
      url: `/api/v1/fault-disposal/flows/${input.id}`,
      method: 'PUT',
      data: body,
    });
  }
  return request<FaultDisposalSaveResult>({
    url: '/api/v1/fault-disposal/flows',
    method: 'POST',
    data: body,
  });
}

/**
 * 发布。
 *
 * 发布同样需要提交完整流程体：YAML 由前端渲染器生成（渲染器唯一在前端）。
 * 列表页调用前会先拉详情拿到 fault / nodes。
 */
export async function publishFaultDisposal(id: string): Promise<FaultDisposalSaveResult> {
  const detail = await getFaultDisposal(id);
  if (!detail) throw new Error('故障处置流程不存在');

  return request<FaultDisposalSaveResult>({
    url: `/api/v1/fault-disposal/flows/${id}/publish`,
    method: 'POST',
    data: buildSaveBody(
      {
        fault: detail.fault,
        nodes: detail.nodes,
        satelliteCode: detail.satelliteCode,
      },
      'PUBLISHED',
    ),
  });
}

/** 复制为草稿：新编号由后端在同类型已用编号中分配。 */
export async function duplicateFaultDisposal(id: string): Promise<FaultDisposalSaveResult> {
  return request<FaultDisposalSaveResult>({
    url: `/api/v1/fault-disposal/flows/${id}/duplicate`,
    method: 'POST',
  });
}

export async function deleteFaultDisposal(id: string): Promise<boolean> {
  const data = await request<{ ok: boolean }>({
    url: `/api/v1/fault-disposal/flows/${id}`,
    method: 'DELETE',
  });
  return Boolean(data?.ok);
}

/** 取 YAML 文本：优先用已物化的 yamlText，否则按当前模型实时生成。 */
export function resolveYamlText(detail: FaultDisposalDetail): string {
  if (detail.yamlText) return detail.yamlText;
  return buildYamlText(toFaultInfoView(detail.fault), detail.nodes);
}
