import { request } from '@/platform/request';

/** 部门列表（默认仅启用） */
export async function listDepartments(params?: { include_inactive?: boolean }): Promise<API.DepartmentListResp> {
  return request<API.DepartmentListResp>({
    url: '/api/v1/dingtalk-sync/departments',
    method: 'GET',
    params,
  });
}

/** 用户部门列表 */
export async function listUserDepartments(userId: string | number): Promise<API.DepartmentListResp> {
  return request<API.DepartmentListResp>({
    url: `/api/v1/dingtalk-sync/users/${userId}/departments`,
    method: 'GET',
  });
}

/** 同步日志分页 */
export async function listSyncLogs(
  params: API.SyncLogListParams = {},
): Promise<API.PageResp<API.SyncLog>> {
  return request<API.PageResp<API.SyncLog>>({
    url: '/api/v1/dingtalk-sync/logs',
    method: 'GET',
    params,
  });
}

/** 同步状态 */
export async function getSyncStatus(): Promise<API.SyncStatus> {
  return request<API.SyncStatus>({
    url: '/api/v1/dingtalk-sync/status',
    method: 'GET',
  });
}

/** 手动触发完整同步 */
export async function triggerFullSync(): Promise<{ message: string }> {
  return request<{ message: string }>({
    url: '/api/v1/dingtalk-sync/trigger',
    method: 'POST',
  });
}

/** 手动处理离职用户 */
export async function deactivateInactive(): Promise<{ deactivated: number }> {
  return request<{ deactivated: number }>({
    url: '/api/v1/dingtalk-sync/deactivate-inactive',
    method: 'POST',
  });
}
