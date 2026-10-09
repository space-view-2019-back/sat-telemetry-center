import { request } from '@/platform/request';

/**
 * 判读中心：卫星、遥测包、遥测参数只读查询
 * + 同步日志查询（每次卫星基础数据统一接入的入参与执行结果）
 * + 卫星基础数据统一接入调用
 * + TDengine 三类遥测数据批量入库调用
 */

// =============================================================
// 卫星基础数据统一接入
// =============================================================

export interface SyncParamInput {
  paramCode: string;
  paramName: string;
  procId: number;
  procDesc: string;
}

export interface SyncPackageInput {
  packageCode: string;
  packageName: string;
  paramList: SyncParamInput[];
}

export interface SyncSatelliteInput {
  satelliteName: string;
  satelliteCode: string;
  source: number;
  packageList: SyncPackageInput[];
}

export interface SyncResultItem {
  index: number;
  satelliteCode: string;
  success: boolean;
  satelliteId?: string;
  errorCode?: number;
  errorMessage?: string;
  createdPackages: number;
  updatedPackages: number;
  deletedPackages: number;
  createdParams: number;
  updatedParams: number;
  deletedParams: number;
}

export interface SyncResultResp {
  code: number;
  message: string;
  requestId?: string;
  totalCount: number;
  successCount: number;
  failedCount: number;
  status: 'SUCCESS' | 'PARTIAL_SUCCESS' | 'FAILED';
  logId: string;
  results: SyncResultItem[];
}

/** 提交卫星基础数据统一接入 */
export async function syncBaseData(
  data: SyncSatelliteInput[],
  requestId?: string,
): Promise<SyncResultResp> {
  return request<SyncResultResp>({
    url: '/api/v1/platform/data/sync',
    method: 'POST',
    data,
    headers: requestId ? { 'X-Request-Id': requestId } : undefined,
  });
}

// =============================================================
// TDengine 三类遥测数据批量入库
// =============================================================

export interface BatchItemResult {
  index: number;
  success: boolean;
  targetTable?: string;
  errorCode?: number;
  errorMessage?: string;
}

export interface BatchResponse {
  code: number;
  message: string;
  requestId: string;
  totalCount: number;
  successCount: number;
  failedCount: number;
  status: 'SUCCESS' | 'PARTIAL_SUCCESS' | 'FAILED' | '';
  results: BatchItemResult[];
}

/** 卫星帧数据批量入库 */
export async function ingestFrameBatch(
  dataList: {
    /** 业务编码 + 来源 标识唯一颗卫星；后端据此查 satelliteId。 */
    satelliteCode: string;
    source: number;
    insertTime: string;
    satelliteTime?: string | null;
    seq: number;
    data: string;
  }[],
  requestId?: string,
): Promise<BatchResponse> {
  return request<BatchResponse>({
    url: '/api/v1/platform/telemetry/frame/batch',
    method: 'POST',
    data: { dataList },
    headers: requestId ? { 'X-Request-Id': requestId } : undefined,
  });
}

/** 遥测包数据批量入库 */
export async function ingestPackageBatch(
  dataList: {
    /** 业务编码 + 业务编码 + 来源；后端据此查 packageId。 */
    satelliteCode: string;
    packageCode: string;
    source: number;
    type: 0 | 1;
    insertTime: string;
    satelliteTime?: string | null;
    data: string;
  }[],
  requestId?: string,
): Promise<BatchResponse> {
  return request<BatchResponse>({
    url: '/api/v1/platform/telemetry/package/batch',
    method: 'POST',
    data: { dataList },
    headers: requestId ? { 'X-Request-Id': requestId } : undefined,
  });
}

/** 遥测参数数据批量入库 */
export async function ingestParamBatch(
  dataList: {
    /** 业务编码 + 业务编码 + 来源；后端据此查 paramId。 */
    satelliteCode: string;
    paraCode: string;
    source: number;
    type: 0 | 1;
    insertTime: string;
    satelliteTime?: string | null;
    data: number;
  }[],
  requestId?: string,
): Promise<BatchResponse> {
  return request<BatchResponse>({
    url: '/api/v1/platform/telemetry/param/batch',
    method: 'POST',
    data: { dataList },
    headers: requestId ? { 'X-Request-Id': requestId } : undefined,
  });
}

// =============================================================
// 只读查询
// =============================================================

export interface SatelliteListItem {
  id: string;
  satelliteName: string;
  satelliteCode: string;
  source: number;
  packageCount: number;
  paramCount: number;
  createAt: string;
}

export interface SatelliteListResp {
  total: number;
  page: number;
  pageSize: number;
  list: SatelliteListItem[];
}

export interface SatelliteListParams {
  keyword?: string;
  source?: number;
  page?: number;
  page_size?: number;
}

export async function listSatellites(
  params: SatelliteListParams = {},
): Promise<SatelliteListResp> {
  return request<SatelliteListResp>({
    url: '/api/v1/platform/satellites',
    method: 'GET',
    params,
  });
}

/**
 * 分页拉取全部卫星（用于下拉选择场景，避免受 page_size 上限影响）。
 *
 * 后端 /platform/satellites 的 page_size 上限为 500（超过则夹断到 500）；
 * 这里仍循环拉取直到最后一页，保证卫星数超过 500 时 Select / 级联选项也能拿到全量。
 */
export async function listAllSatellites(
  pageSize = 500,
): Promise<SatelliteListItem[]> {
  const all: SatelliteListItem[] = [];
  let page = 1;
  while (true) {
    const resp = await listSatellites({ page, page_size: pageSize });
    const list = resp.list || [];
    all.push(...list);
    if (list.length < pageSize || all.length >= resp.total) break;
    page += 1;
  }
  return all;
}

export interface SatelliteTreeParamNode {
  id: number;
  paraName: string;
  paraCode: string;
  paraType: number;
  procId: number;
  procDesc: string;
  source: number;
  createAt: string;
  updateAt: string;
}

export interface SatelliteTreePackageNode {
  id: number;
  packageName: string;
  packageCode: string;
  source: number;
  paramCount: number;
  createAt: string;
  updateAt: string;
  params: SatelliteTreeParamNode[];
}

export interface SatelliteTreeResp {
  satelliteId: string;
  satelliteName: string;
  satelliteCode: string;
  source: number;
  packageCount: number;
  paramCount: number;
  createAt: string;
  packages: SatelliteTreePackageNode[];
}

export async function getSatelliteTree(
  id: string | number,
): Promise<SatelliteTreeResp> {
  return request<SatelliteTreeResp>({
    url: `/api/v1/platform/satellites/${id}/tree`,
    method: 'GET',
  });
}

/**
 * 把 /platform/satellites/{id}/tree 的响应摊平成「包列表 + 参数列表」。
 *
 * 规则：
 *   - 包：按接口原顺序输出；
 *   - 参数：按 paraCode 升序（字典序），同 code 出现在多个包时保留首条；
 *
 * 抽成公共函数的原因：编辑规则时父组件会**先**预加载参数树、**后**加载规则详情，
 * 摊平逻辑必须与 RuleDesigner 内部完全一致，否则两边的 Cascader 选项会出现差异。
 */
export function flattenSatelliteTree(tree: SatelliteTreeResp): {
  packages: PackageListItem[];
  params: ParamListItem[];
} {
  const rawPackages = tree.packages || [];
  const packages: PackageListItem[] = rawPackages.map((p) => ({
    id: String(p.id),
    satelliteId: String(tree.satelliteId),
    satelliteCode: tree.satelliteCode,
    packageName: p.packageName,
    packageCode: p.packageCode,
    source: p.source,
    paramCount: p.paramCount,
    createAt: p.createAt,
    updateAt: p.updateAt,
  }));

  const allParams: ParamListItem[] = [];
  rawPackages.forEach((p) => {
    (p.params || []).forEach((param) => {
      allParams.push({
        id: String(param.id),
        satelliteId: String(tree.satelliteId),
        packageId: String(p.id),
        paraName: param.paraName,
        paraCode: param.paraCode,
        paraType: param.paraType,
        procId: param.procId,
        procDesc: param.procDesc,
        source: param.source,
        createAt: param.createAt,
        updateAt: param.updateAt,
      });
    });
  });

  allParams.sort((a, b) => (a.paraCode < b.paraCode ? -1 : a.paraCode > b.paraCode ? 1 : 0));
  const seen = new Set<string>();
  const params: ParamListItem[] = [];
  allParams.forEach((p) => {
    if (!seen.has(p.paraCode)) {
      seen.add(p.paraCode);
      params.push(p);
    }
  });

  return { packages, params };
}

export interface PackageListItem {
  id: string;
  satelliteId: string;
  satelliteCode: string;
  packageName: string;
  packageCode: string;
  source: number;
  paramCount: number;
  createAt: string;
  updateAt: string;
}

export interface PackageListResp {
  total: number;
  page: number;
  pageSize: number;
  list: PackageListItem[];
}

export interface PackageListParams {
  satellite_id?: string;
  keyword?: string;
  page?: number;
  page_size?: number;
}

export async function listPackages(
  params: PackageListParams = {},
): Promise<PackageListResp> {
  return request<PackageListResp>({
    url: '/api/v1/platform/packages',
    method: 'GET',
    params,
  });
}

export interface ParamListItem {
  id: string;
  satelliteId: string;
  packageId: string;
  paraName: string;
  paraCode: string;
  paraType: number;
  procId: number;
  procDesc: string;
  source: number;
  createAt: string;
  updateAt: string;
}

export interface ParamListResp {
  total: number;
  page: number;
  pageSize: number;
  list: ParamListItem[];
}

export interface ParamListParams {
  package_id?: string;
  satellite_id?: string;
  keyword?: string;
  para_type?: number;
  proc_id?: number;
  page?: number;
  page_size?: number;
}

export async function listParams(
  params: ParamListParams = {},
): Promise<ParamListResp> {
  return request<ParamListResp>({
    url: '/api/v1/platform/params',
    method: 'GET',
    params,
  });
}

// =============================================================
// 指令组 / 指令 只读查询
// =============================================================

export interface InstructionGroupListItem {
  id: string;
  satelliteId: string;
  satelliteCode: string;
  insGroupName: string;
  insGroupCode: string;
  source: number;
  tags: number;
  instructionCount: number;
  createAt: string;
  updateAt: string;
}

export interface InstructionGroupListResp {
  total: number;
  page: number;
  pageSize: number;
  list: InstructionGroupListItem[];
}

export interface InstructionGroupListParams {
  satellite_id?: string;
  keyword?: string;
  page?: number;
  page_size?: number;
}

export async function listInstructionGroups(
  params: InstructionGroupListParams = {},
): Promise<InstructionGroupListResp> {
  return request<InstructionGroupListResp>({
    url: '/api/v1/platform/instruction-groups',
    method: 'GET',
    params,
  });
}

export interface InstructionListItem {
  id: string;
  satelliteId: string;
  satelliteCode: string;
  insGroupId: string;
  insGroupName: string;
  insGroupCode: string;
  insName: string;
  insCode: string;
  createAt: string;
  updateAt: string;
}

export interface InstructionListResp {
  total: number;
  page: number;
  pageSize: number;
  list: InstructionListItem[];
}

export interface InstructionListParams {
  ins_group_id?: string;
  satellite_id?: string;
  keyword?: string;
  page?: number;
  page_size?: number;
}

export async function listInstructions(
  params: InstructionListParams = {},
): Promise<InstructionListResp> {
  return request<InstructionListResp>({
    url: '/api/v1/platform/instructions',
    method: 'GET',
    params,
  });
}

// =============================================================
// 卫星指令同步（全量）
// =============================================================

export interface SyncInstructionItem {
  insName: string;
  insCode: string;
}

export interface SyncInsGroupItem {
  insGroupName: string;
  insGroupCode: string;
  tags: number;
  instructions: SyncInstructionItem[];
}

export interface SyncInstructionsReq {
  satelliteName: string;
  satelliteCode: string;
  source: number;
  insGroups: SyncInsGroupItem[];
}

export interface SyncInstructionsCount {
  insertCount: number;
  updateCount: number;
  deleteCount: number;
}

export interface SyncInstructionsResult {
  satelliteName: string;
  satelliteCode: string;
  group: SyncInstructionsCount;
  instruction: SyncInstructionsCount;
}

export interface SyncInstructionsResp {
  code: number;
  message: string;
  requestId?: string;
  logId: string;
  data: SyncInstructionsResult;
}

export async function syncInstructions(
  data: SyncInstructionsReq,
  requestId?: string,
): Promise<SyncInstructionsResp> {
  return request<SyncInstructionsResp>({
    url: '/api/v1/platform/satellite/instructions/sync',
    method: 'POST',
    data,
    headers: requestId ? { 'X-Request-Id': requestId } : undefined,
  });
}

// =============================================================
// 同步日志
// =============================================================

export interface SyncLogListItem {
  id: string;
  requestId?: string;
  /** 同步类型：0=参数同步（遥测包/参数），1=指令同步（指令组/指令） */
  syncType: number;
  status: 'running' | 'success' | 'partial' | 'failed';
  totalSatellites: number;
  syncSatellites: number;
  failedSatellites: number;
  totalPackages: number;
  syncPackages: number;
  failedPackages: number;
  totalParams: number;
  syncParams: number;
  failedParams: number;
  errorMessage?: string;
  startAt: string;
  endAt?: string | null;
  durationMs?: number;
  createdAt: string;
}

export interface SyncLogListResp {
  total: number;
  page: number;
  pageSize: number;
  list: SyncLogListItem[];
}

export interface SyncLogListParams {
  status?: 'running' | 'success' | 'partial' | 'failed';
  /** 同步类型过滤：0=参数同步，1=指令同步 */
  sync_type?: number;
  page?: number;
  page_size?: number;
}

export async function listSyncLogs(
  params: SyncLogListParams = {},
): Promise<SyncLogListResp> {
  return request<SyncLogListResp>({
    url: '/api/v1/platform/sync-logs',
    method: 'GET',
    params,
  });
}

export interface SyncLogDetailResp extends SyncLogListItem {
  /** 原始入参（JSON 字符串） */
  requestPayload: string;
  /** 执行结果摘要（JSON 字符串） */
  resultSummary: string;
}

export async function getSyncLogDetail(id: string | number): Promise<SyncLogDetailResp> {
  return request<SyncLogDetailResp>({
    url: `/api/v1/platform/sync-logs/${id}`,
    method: 'GET',
  });
}

// =============================================================
// AI 参数分类（代理 telemetry-analysis-service）
// =============================================================

/**
 * AI 分类结果单条。
 *  - paramId：参数主键
 *  - currentType：当前数据库中的 para_type
 *  - newType：AI 建议的新分类（已映射为内部 int）
 *  - newTypeName：AI 返回的分类中文名（原始字符串）
 */
export interface ClassifyResultItem {
  paramId: string;
  paraCode: string;
  paraName: string;
  currentType: number;
  newType: number;
  newTypeName: string;
}

/** 单颗卫星下的 AI 参数分类结果响应。 */
export interface ClassifyParamsResp {
  satelliteId: string;
  satelliteName: string;
  totalParams: number;
  results: ClassifyResultItem[];
}

/**
 * 调用 AI 服务对某颗卫星的全部参数进行分类（不写库）。
 *
 * 流程：后端拉取 b_param → 转发到 telemetry-analysis-service →
 * 把分类结果（中文名 → int）回传前端。
 */
export async function classifySatelliteParams(
  satelliteId: string | number,
): Promise<ClassifyParamsResp> {
  return request<ClassifyParamsResp>({
    url: `/api/v1/platform/satellites/${satelliteId}/classify-params`,
    method: 'POST',
  });
}

/** 应用分类单条请求项。 */
export interface ApplyClassificationItem {
  paramId: string | number;
  newType: number;
}

/** 应用分类响应。 */
export interface ApplyClassificationResp {
  totalCount: number;
  successCount: number;
  failedCount: number;
}

/**
 * 批量更新 b_param.para_type（应用 AI 分类结果）。
 *
 * 入参 items 一般来自 classifySatelliteParams 响应的 results 字段。
 */
export async function applyParamClassification(
  items: ApplyClassificationItem[],
): Promise<ApplyClassificationResp> {
  return request<ApplyClassificationResp>({
    url: '/api/v1/platform/params/apply-classification',
    method: 'POST',
    data: { items },
  });
}
