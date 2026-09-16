import { request } from '@/platform/request';

export interface ListUsersParams {
  keyword?: string;
  status?: 0 | 1;
  role?: string;
  /** 部门过滤：仅返回属于该部门（含子部门）的用户。雪花 ID 走字符串避免前端 number 精度丢失。 */
  dept_id?: string;
  page?: number;
  page_size?: number;
}

/** 列表 */
export async function listUsers(params: ListUsersParams): Promise<API.PageResp<API.UserListItem>> {
  return request<API.PageResp<API.UserListItem>>({
    url: '/api/v1/users',
    method: 'GET',
    params,
  });
}

/** 详情 */
export async function getUser(id: string | number): Promise<API.UserDetail> {
  return request<API.UserDetail>({ url: `/api/v1/users/${id}`, method: 'GET' });
}

export interface CreateUserBody {
  username: string;
  password: string;
  phone: string;
  email?: string;
  real_name?: string;
  role?: 'admin' | 'user';
}

/** 创建 */
export async function createUser(body: CreateUserBody): Promise<API.UserDetail> {
  return request<API.UserDetail>({ url: '/api/v1/users', method: 'POST', data: body });
}

export interface UpdateUserBody {
  email?: string | null;
  phone?: string | null;
  real_name?: string | null;
  avatar?: string | null;
}

/** 更新基础信息 */
export async function updateUser(id: string | number, body: UpdateUserBody): Promise<void> {
  await request<unknown>({ url: `/api/v1/users/${id}`, method: 'PUT', data: body });
}

/** 切换状态 */
export async function changeUserStatus(id: string | number, status: 0 | 1): Promise<void> {
  await request<unknown>({ url: `/api/v1/users/${id}/status`, method: 'PATCH', data: { status } });
}

/** 软删 */
export async function deleteUser(id: string | number): Promise<void> {
  await request<unknown>({ url: `/api/v1/users/${id}`, method: 'DELETE' });
}

/** 重置密码 */
export async function resetPassword(id: string | number, new_password: string): Promise<void> {
  await request<unknown>({
    url: `/api/v1/users/${id}/reset-password`,
    method: 'POST',
    data: { new_password },
  });
}

/** 按当前手机号同步钉钉 */
export async function syncUserDing(id: string | number): Promise<API.SyncDingResp> {
  return request<API.SyncDingResp>({
    url: `/api/v1/users/${id}/sync-dinginfo`,
    method: 'POST',
  });
}

/** 修改手机号 */
export async function changeUserPhone(id: string | number, phone: string): Promise<API.SyncDingResp> {
  return request<API.SyncDingResp>({
    url: `/api/v1/users/${id}/phone`,
    method: 'PATCH',
    data: { phone },
  });
}

/**
 * @deprecated 请使用 dingtalk-sync.ts 的 triggerFullSync。
 * 该接口保留为兼容入口，内部已切换为新完整同步。
 */
export async function syncOrg(): Promise<API.SyncOrgResp> {
  return request<API.SyncOrgResp>({ url: '/api/v1/users/sync-org', method: 'POST' });
}