import { request } from '@/platform/request';

export interface LoginParams {
  username: string;
  password: string;
  captcha_id?: string;
  captcha_code?: string;
}

export interface LoginResult {
  token: string;
  user: API.CurrentUser;
}

/** 拉取图形验证码 */
export async function fetchCaptcha(): Promise<API.CaptchaResp> {
  return request<API.CaptchaResp>({
    url: '/api/v1/auth/captcha',
    method: 'GET',
  });
}

/** 账号密码登录 */
export async function loginByPassword(params: LoginParams): Promise<LoginResult> {
  return request<LoginResult>({
    url: '/api/v1/auth/login',
    method: 'POST',
    data: params,
  });
}

/** 获取钉钉授权跳转地址 */
export async function fetchDingTalkLoginURL(redirect: string): Promise<{ url: string; state: string }> {
  // redirect 透传至后端，用于回跳；当前由后端以配置的 redirect 为准，前端仅消费 url/state
  void redirect;
  return request<{ url: string; state: string }>({
    url: '/api/v1/auth/dingtalk/url',
    method: 'GET',
  });
}

/** 获取钉钉内嵌二维码场景 */
export async function fetchDingTalkQRCode(): Promise<{
  scene: string;
  qr_url: string;
  expires_in: number;
}> {
  return request<{ scene: string; qr_url: string; expires_in: number }>({
    url: '/api/v1/auth/dingtalk/qrcode',
    method: 'GET',
  });
}

/** 轮询扫码结果 */
export async function pollDingTalkQRCode(scene: string): Promise<{
  status: 'pending' | 'success' | 'expired' | 'failed';
  data?: LoginResult;
  msg?: string;
}> {
  return request<{
    status: 'pending' | 'success' | 'expired' | 'failed';
    data?: LoginResult;
    msg?: string;
  }>({
    url: `/api/v1/auth/dingtalk/poll?scene=${encodeURIComponent(scene)}`,
    method: 'GET',
  });
}

/** 钉钉授权码换 token */
export async function loginByDingTalk(code: string, state: string): Promise<LoginResult> {
  return request<LoginResult>({
    url: '/api/v1/auth/dingtalk/callback',
    method: 'POST',
    data: { code, state },
  });
}

/** 游客登录 */
export async function loginAsGuest(): Promise<LoginResult> {
  return request<LoginResult>({ url: '/api/v1/auth/guest', method: 'POST' });
}

/** 当前用户 */
export async function fetchCurrentUser(): Promise<API.CurrentUser> {
  return request<API.CurrentUser>({ url: '/api/v1/auth/me', method: 'GET' });
}

/** 修改当前登录用户的密码 */
export async function changeMyPassword(params: {
  old_password: string;
  new_password: string;
}): Promise<void> {
  await request<void>({
    url: '/api/v1/auth/change-password',
    method: 'POST',
    data: params,
  });
}

/** 退出登录（服务端目前仅返回成功，由前端清本地 token） */
export async function logout(): Promise<void> {
  await request<void>({
    url: '/api/v1/auth/logout',
    method: 'POST',
  });
}

/** 登录日志查询参数（系统管理 -> 用户日志） */
export interface ListLoginLogsParams {
  username?: string;
  login_type?: 'password' | 'dingtalk' | 'guest';
  status?: 0 | 1;
  from?: string;
  to?: string;
  page?: number;
  page_size?: number;
}

/** 登录日志条目 */
export interface LoginLogItem {
  id: number;
  user_id?: number;
  username: string;
  login_type: 'password' | 'dingtalk' | 'guest';
  status: 0 | 1;
  fail_reason?: string;
  ip: string;
  user_agent: string;
  login_at: string;
}

/** 分页查询登录日志（仅 admin） */
export async function listLoginLogs(params: ListLoginLogsParams): Promise<{
  total: number;
  page: number;
  page_size: number;
  list: LoginLogItem[];
}> {
  return request<{
    total: number;
    page: number;
    page_size: number;
    list: LoginLogItem[];
  }>({
    url: '/api/v1/auth/login-logs',
    method: 'GET',
    params,
  });
}