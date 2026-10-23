/**
 * 报告模块 API（对齐 sat-telemetry-eval/.../daily-report/api.ts）。
 * request 签名适配为本仓单参数 AxiosRequestConfig；fetchStyles/fetchDataVersions 从 judge 复用。
 */

import { request } from '@/platform/request';
import type { PaginatedResponse } from '../judge/types';
import type {
  BulkAddPayload,
  BulkAddResult,
  ConfigItem,
  ConfigItemDetail,
  ParamRuleItem,
  ReportConfig,
  ReportTask,
  ReportRun,
  ReportRunItem,
  ReportRunVersionItem,
  VersionConfigItem,
} from './types';

// 复用 judge 模块已有的型号/数据版本 API（单一来源，避免重复封装）
export { fetchStyles, fetchDataVersions } from '../judge/api';

/** 参数判读规则列表请求参数 */
export interface ParamRuleListParams {
  /** 型号编码，如 KT_4_B_JD（定位子数据源） */
  styleCode: string;
  /** 数据版本（卫星/型号级 GUID），强烈建议传，否则双份数据翻倍 */
  parentGUID?: string;
  page: number;
  pageSize: number;
  /** 匹配参数代号/参数名/指令代号/指令名/判据号 */
  keyword?: string;
  /** 参数包 GUID（B_PARA_CLASS），仅返回该包内参数的规则；不传=不过滤 */
  paraClassGUID?: string;
}

/** 获取参数视角判读规则列表（B_JUDGE_ITEM 按参数维度聚合） */
export async function fetchParamRules(params: ParamRuleListParams) {
  return request<PaginatedResponse<ParamRuleItem>>({
    url: '/api/v1/judge/param-rules',
    method: 'GET',
    params,
  });
}

// ===== 报告配置（服务端持久化，dailyreport 模块） =====

/** 获取配置列表（可按卫星过滤），含勾选项计数与任务摘要 */
export async function fetchReportConfigs(params?: { styleCode?: string; parentGUID?: string }) {
  return request<{ items: ReportConfig[] }>({
    url: '/api/v1/daily-report/configs',
    method: 'GET',
    params,
  });
}

/** 按 ID 取配置（列表接口过滤；无独立 GET 时兜底） */
export async function fetchReportConfigById(id: string) {
  const res = await fetchReportConfigs();
  return (res?.items || []).find((c) => c.id === id) || null;
}

/** 新建配置请求体（空配置起步，参数规则在详情页逐个添加） */
export interface CreateConfigPayload {
  name: string;
  styleCode: string;
  parentGUID: string;
  satelliteName?: string;
  remark?: string;
  /** 报告周期天数（预设 3/5/7/30/90 或自定义 1~365） */
  periodDays: number;
  /** 负责人/编制人 */
  owner?: string;
}

/** 创建配置 */
export async function createReportConfig(payload: CreateConfigPayload) {
  return request<ReportConfig>({
    url: '/api/v1/daily-report/configs',
    method: 'POST',
    data: payload,
  });
}

/** 更新配置名称/说明/周期/负责人（卫星只读，只更新传入字段） */
export async function updateReportConfig(
  id: string,
  payload: { name?: string; remark?: string; periodDays?: number; owner?: string },
) {
  return request<ReportConfig>({
    url: `/api/v1/daily-report/configs/${id}`,
    method: 'PUT',
    data: payload,
  });
}

/** 删除配置（级联删除勾选项/任务/运行记录） */
export async function deleteReportConfig(id: string) {
  return request<{ deleted: boolean }>({
    url: `/api/v1/daily-report/configs/${id}`,
    method: 'DELETE',
  });
}

/** 获取配置已添加项全量（含规则详情回显；存在即参与校验） */
export async function fetchConfigItems(id: string) {
  return request<{ items: ConfigItemDetail[] }>({
    url: `/api/v1/daily-report/configs/${id}/items`,
    method: 'GET',
  });
}

/** 全量覆盖保存勾选项（提交当前完整勾选清单） */
export async function saveConfigItems(id: string, items: ConfigItem[]) {
  return request<{ saved: number }>({
    url: `/api/v1/daily-report/configs/${id}/items/batch`,
    method: 'PUT',
    data: { items },
  });
}

/**
 * 一键批量添加勾选项（服务端按条件查规则全集写入，立即生效）。
 * keyword/paraClassGUID 均不传 = 添加全集。幂等：已存在项跳过。
 */
export async function bulkAddConfigItems(id: string, payload: BulkAddPayload = {}) {
  return request<BulkAddResult>({
    url: `/api/v1/daily-report/configs/${id}/items/bulk-add`,
    method: 'POST',
    data: payload,
  });
}

/** 获取配置的定时任务（无任务返回 exists=false） */
export async function fetchReportTask(id: string) {
  return request<ReportTask>({
    url: `/api/v1/daily-report/configs/${id}/task`,
    method: 'GET',
  });
}

/** 保存定时任务（cron 表达式服务端权威校验） */
export async function saveReportTask(id: string, payload: { cronExpr: string; enabled: boolean }) {
  return request<ReportTask>({
    url: `/api/v1/daily-report/configs/${id}/task`,
    method: 'PUT',
    data: payload,
  });
}

/** 手动触发任务（任务缺失/停用 → 400，运行中 → 409） */
export async function triggerReportTask(id: string) {
  return request<{ triggered: boolean }>({
    url: `/api/v1/daily-report/configs/${id}/task/trigger`,
    method: 'POST',
  });
}

/** 获取报告运行记录列表（定时/手动触发后生成） */
export async function fetchReportRuns(params?: { configId?: string; limit?: number }) {
  return request<{ items: ReportRun[] }>({
    url: '/api/v1/daily-report/runs',
    method: 'GET',
    params,
  });
}

/** 获取单条运行记录 */
export async function fetchReportRun(runId: string) {
  return request<ReportRun>({
    url: `/api/v1/daily-report/runs/${runId}`,
    method: 'GET',
  });
}

/** 删除报告运行记录（进行中不可删） */
export async function deleteReportRun(runId: string) {
  return request<{ deleted: boolean }>({
    url: `/api/v1/daily-report/runs/${runId}`,
    method: 'DELETE',
  });
}

/** 批量删除报告运行记录（逐条调用单删接口，返回成功/失败计数） */
export async function batchDeleteReportRuns(runIds: string[]) {
  const results = await Promise.allSettled(runIds.map((id) => deleteReportRun(id)));
  let deleted = 0;
  let failed = 0;
  let firstError = '';
  for (const r of results) {
    if (r.status === 'fulfilled') deleted += 1;
    else {
      failed += 1;
      if (!firstError) firstError = (r.reason as Error)?.message || '删除失败';
    }
  }
  return { deleted, failed, firstError };
}

/** 获取运行判读明细（逐条规则真实判读结果） */
export async function fetchReportRunItems(runId: string) {
  return request<{ items: ReportRunItem[] }>({
    url: `/api/v1/daily-report/runs/${runId}/items`,
    method: 'GET',
  });
}

/** 获取配置的星上软件版本统计项 */
export async function fetchVersionItems(configId: string) {
  return request<{ items: VersionConfigItem[] }>({
    url: `/api/v1/daily-report/configs/${configId}/version-items`,
    method: 'GET',
  });
}

/** 全量覆盖保存星上软件版本统计项 */
export async function saveVersionItems(configId: string, items: VersionConfigItem[]) {
  return request<{ saved: number }>({
    url: `/api/v1/daily-report/configs/${configId}/version-items/batch`,
    method: 'PUT',
    data: { items },
  });
}

/** 获取运行星上软件版本统计快照 */
export async function fetchReportRunVersionItems(runId: string) {
  return request<{ items: ReportRunVersionItem[] }>({
    url: `/api/v1/daily-report/runs/${runId}/version-items`,
    method: 'GET',
  });
}

/** 保存报告结论与明细备注 */
export async function saveReportRun(
  runId: string,
  payload: {
    conclusion: string;
    itemRemarks: Array<{ itemGUID: string; remark: string }>;
  },
) {
  return request<{ run: ReportRun; updatedRemarks: number }>({
    url: `/api/v1/daily-report/runs/${runId}/save`,
    method: 'PUT',
    data: payload,
  });
}

// 报告运行/配置类型对外再导出（方便上层页面 import { type ReportRun } from './api'）
export type {
  ReportConfig,
  ReportTask,
  ReportRun,
  ReportRunItem,
  ReportRunVersionItem,
  ConfigItem,
  ConfigItemDetail,
  ParamRuleItem,
  VersionConfigItem,
  BulkAddPayload,
  BulkAddResult,
};

// 文档导出（re-export，方便 DailyReportPage 直接 import from './api'）
export { exportDailyReportDocx } from './exportDocx';