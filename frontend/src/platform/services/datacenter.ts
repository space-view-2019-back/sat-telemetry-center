import { request } from '@/platform/request';

/**
 * 数据中心：遥测时序数据查询
 *
 * 与 interpretation 模块的 telemetry 批量入库（frame/package/param/batch）配套：
 *  - 入库端点负责写 TDengine；
 *  - 本模块三个查询端点负责按时间范围读 TDengine 子表。
 */

// =============================================================
// 帧数据查询
// =============================================================

export interface FrameDataItem {
  insertTime: string;
  satelliteTime?: string | null;
  seq: number;
  /** base64 字符串 */
  data: string;
  targetTable: string;
}

export interface FrameDataListResp {
  total: number;
  page: number;
  page_size: number;
  list: FrameDataItem[];
  /** total=0 时返回的诊断信息 */
  diagnose?: DiagnoseInfo;
}

export interface FrameDataListParams {
  startTime: string;
  endTime: string;
  /** 雪花 ID：用 string 保留精度。 */
  satelliteId: string | number;
  page?: number;
  /** 与用户管理（user.ts）保持一致的 snake_case 命名。 */
  page_size?: number;
}

export async function listFrameData(
  params: FrameDataListParams,
): Promise<FrameDataListResp> {
  return request<FrameDataListResp>({
    url: '/api/v1/platform/datacenter/frame-data',
    method: 'GET',
    params,
  });
}

// =============================================================
// 遥测包数据查询
// =============================================================

export interface PackageDataItem {
  insertTime: string;
  satelliteTime?: string | null;
  data: string;
  targetTable: string;
  type: 0 | 1;
}

export interface PackageDataListResp {
  total: number;
  page: number;
  page_size: number;
  list: PackageDataItem[];
  diagnose?: DiagnoseInfo;
}

export interface PackageDataListParams {
  startTime: string;
  endTime: string;
  /** 雪花 ID：用 string 保留精度。 */
  packageId: string | number;
  type?: 0 | 1;
  page?: number;
  /** 与用户管理（user.ts）保持一致的 snake_case 命名。 */
  page_size?: number;
}

export async function listPackageData(
  params: PackageDataListParams,
): Promise<PackageDataListResp> {
  return request<PackageDataListResp>({
    url: '/api/v1/platform/datacenter/package-data',
    method: 'GET',
    params,
  });
}

// =============================================================
// 遥测参数数据查询
// =============================================================

export interface ParamDataItem {
  insertTime: string;
  satelliteTime?: string | null;
  data: number;
  targetTable: string;
  type: 0 | 1;
}

export interface ParamDataListResp {
  total: number;
  page: number;
  page_size: number;
  list: ParamDataItem[];
  diagnose?: DiagnoseInfo;
}

/** 后端在 total=0 时返回的诊断信息（前端展示给用户定位"查不出数据"原因） */
export interface DiagnoseInfo {
  targetTable: string;
  tableExists: boolean;
  totalInTable?: number;
  timeRangeUtc: string;
  hint: string;
}

export interface ParamDataListParams {
  startTime: string;
  endTime: string;
  /** 雪花 ID：用 string 保留精度。 */
  paramId: string | number;
  type?: 0 | 1;
  page?: number;
  /** 与用户管理（user.ts）保持一致的 snake_case 命名。 */
  page_size?: number;
}

export async function listParamData(
  params: ParamDataListParams,
): Promise<ParamDataListResp> {
  return request<ParamDataListResp>({
    url: '/api/v1/platform/datacenter/param-data',
    method: 'GET',
    params,
  });
}

// =============================================================
// 遥测指令发送日志录入（严格对齐 md/发送指令日志录入.md）
//
// 字段命名、流程与响应均按文档 §3 / §5 / §6 / §8 / §9 / §10 实现。
// =============================================================

/** 指令发送记录录入请求（对应文档 §3.1 + 三级联动选择） */
export interface InstructionSendReq {
  refWaterId: string;
  starCode: string;
  /** 指令组编码（卫星→指令组→指令 三级联动必传） */
  insGroupCode: string;
  userName: string;
  insCode: string;
  /** 格式必须为 yyyy-MM-dd HH:mm:ss（文档 §4） */
  sendTime: string;
}

/** 指令发送记录录入成功响应（对应文档 §9 data 字段） */
export interface InstructionSendResp {
  refWaterId: string;
}

/** 提交单条指令发送记录（落 PG，对应文档 §8） */
export async function sendInstructionLog(
  data: InstructionSendReq,
): Promise<InstructionSendResp> {
  return request<InstructionSendResp>({
    url: '/api/v1/platform/datacenter/instruction-send',
    method: 'POST',
    data,
  });
}

// =============================================================
// 已落库指令发送日志查询（PG，对应 ins_sengd_logs）
// =============================================================

/** 已落库指令发送日志实体（对齐文档 §11 + 缓存字段 ins_code） */
export interface InstructionSendLogItem {
  id: number;
  satelliteId: number;
  insId: number;
  insCode: string;
  insName: string;
  refWaterId: string;
  sendUser: string;
  /** 发送时间（ISO8601，业务方语义为北京时间字面） */
  sendTime: string;
  /** 入库时间（ISO8601） */
  createAt: string;
  /** LEFT JOIN b_satellite 透出的卫星编码（文档 §3 字段名 starCode） */
  starCode: string;
}

/** 指令发送日志查询参数 */
export interface InstructionSendLogListParams {
  starCode?: string;
  /** 起止时间范围（RFC3339），至少与 starCode 二选一 */
  start?: string;
  end?: string;
  page?: number;
  pageSize?: number;
}

/** 指令发送日志查询响应 */
export interface InstructionSendLogListResp {
  list: InstructionSendLogItem[];
  total: number;
  page: number;
  pageSize: number;
}

/** 查询已落库的遥测指令发送日志 */
export async function listInstructionSendLogs(
  params: InstructionSendLogListParams,
): Promise<InstructionSendLogListResp> {
  // 后端 query 参数为 satelliteCode（透出编码），前端按 starCode 暴露。
  const { starCode, ...rest } = params;
  return request<InstructionSendLogListResp>({
    url: '/api/v1/platform/datacenter/instruction-send',
    method: 'GET',
    params: { ...rest, satelliteCode: starCode },
  });
}
