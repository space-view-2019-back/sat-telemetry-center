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