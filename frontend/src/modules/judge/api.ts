import { request } from '@/platform/request';
import type {
  CommandJudgeItem,
  CommandJudgeDetailData,
  MonitorJudgeItem,
  PaginatedResponse,
  AlgorithmItem,
  StyleOption,
  DataVersion,
  ParaClassGroup,
  CmdClassGroup,
  VersionTreeNode,
  ParamCatalogItem,
} from './types';

/** 获取可用型号列表 */
export async function fetchStyles() {
  return request<StyleOption[]>({ url: '/api/v1/judge/styles', method: 'GET' });
}

/** 获取批次列表 */
export async function fetchDataVersions(styleCode: string) {
  return request<DataVersion[]>({
    url: '/api/v1/judge/data-versions',
    method: 'GET',
    params: { styleCode },
  });
}

/** 获取参数包分组列表（常监视判读用） */
export async function fetchParaClasses(styleCode: string) {
  return request<ParaClassGroup[]>({
    url: '/api/v1/judge/para-classes',
    method: 'GET',
    params: { styleCode },
  });
}

/** 获取指令分类分组列表（指令判读用） */
export async function fetchCmdClasses(styleCode: string) {
  return request<CmdClassGroup[]>({
    url: '/api/v1/judge/cmd-classes',
    method: 'GET',
    params: { styleCode },
  });
}

/** 获取指令关联判读参数列表 */
export async function fetchCommandJudges(params: {
  styleCode: string;
  parentGUID?: string;
  cmdClassGUID?: string;
  page: number;
  pageSize: number;
  keyword?: string;
}) {
  return request<PaginatedResponse<CommandJudgeItem>>({
    url: '/api/v1/judge/command-params',
    method: 'GET',
    params,
  });
}

/** 获取指令关联判读详情 */
export async function fetchCommandJudgeDetail(styleCode: string, cmdGUID: string) {
  return request<CommandJudgeDetailData>({
    url: `/api/v1/judge/command-params/${cmdGUID}`,
    method: 'GET',
    params: { styleCode },
  });
}

/** 获取常监视判读规则列表 */
export async function fetchMonitorJudges(params: {
  styleCode: string;
  parentGUID?: string;
  paraClassGUID?: string;
  page: number;
  pageSize: number;
  keyword?: string;
  type?: string;
}) {
  return request<PaginatedResponse<MonitorJudgeItem>>({
    url: '/api/v1/judge/monitor-rules',
    method: 'GET',
    params,
  });
}

/** 获取算法列表 */
export async function fetchAlgorithms() {
  return request<AlgorithmItem[]>({ url: '/api/v1/judge/algorithms', method: 'GET' });
}

/** 获取版本树子节点（G_STYLE → G_BATH → G_SATELLITE） */
export async function fetchVersionChildren(parentGUID: string, parentType: 'style' | 'bath') {
  return request<VersionTreeNode[]>({
    url: '/api/v1/judge/version-children',
    method: 'GET',
    params: { parentGUID, parentType },
  });
}

/** 获取卫星下遥测参数目录（按 PARA_CODE 去重；日报版本统计勾选用） */
export async function fetchParams(params: {
  styleCode: string;
  parentGUID: string;
  paraClassGUID?: string;
  page: number;
  pageSize: number;
  keyword?: string;
  /** true=仅名称含「版本」的参数 */
  versionOnly?: boolean;
  /** CPU软件 | FPGA；仅 versionOnly 时生效 */
  softwareCategory?: string;
}) {
  return request<PaginatedResponse<ParamCatalogItem>>({
    url: '/api/v1/judge/params',
    method: 'GET',
    params,
  });
}