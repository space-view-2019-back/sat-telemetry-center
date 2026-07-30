import { request } from '@/platform/request';

export interface ListRulesParams {
  page?: number;
  pageSize?: number;
  keyword?: string;
  status?: API.Rule['status'];
}

export interface ListRulesResult {
  list: API.Rule[];
  total: number;
}

export async function listRules(params: ListRulesParams = {}): Promise<ListRulesResult> {
  return request<ListRulesResult>({
    url: '/api/v1/rules',
    method: 'GET',
    params,
  });
}

export async function getRule(id: string): Promise<API.Rule> {
  return request<API.Rule>({ url: `/api/v1/rules/${id}`, method: 'GET' });
}

export interface UpsertRulePayload {
  id?: string;
  name: string;
  algorithm: string;
  params: Record<string, unknown>;
  enabled?: boolean;
}

export async function saveRule(payload: UpsertRulePayload): Promise<API.Rule> {
  return request<API.Rule>({ url: '/api/v1/rules', method: 'POST', data: payload });
}

export async function publishRule(id: string): Promise<API.Rule> {
  return request<API.Rule>({ url: `/api/v1/rules/${id}/publish`, method: 'POST' });
}

export async function archiveRule(id: string): Promise<API.Rule> {
  return request<API.Rule>({ url: `/api/v1/rules/${id}/archive`, method: 'POST' });
}
