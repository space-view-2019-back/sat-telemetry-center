declare namespace API {
  /** 后端统一响应体 */
  interface Response<T> {
    code: number;
    message: string;
    data?: T;
  }

  interface CurrentUser {
    id: number;
    username: string;
    real_name?: string;
    avatar?: string;
    role: 'admin' | 'user' | 'guest';
  }

  /** 列表中的用户精简信息 */
  interface UserListItem {
    id: number;
    username: string;
    email?: string;
    phone?: string;
    real_name?: string;
    avatar?: string;
    ding_id?: string;
    role: 'admin' | 'user' | 'guest';
    status: 0 | 1;
    created_at: number;
  }

  /** 用户详情 */
  interface UserDetail {
    id: number;
    username: string;
    email?: string;
    phone?: string;
    real_name?: string;
    avatar?: string;
    ding_id?: string;
    role: 'admin' | 'user' | 'guest';
    status: 0 | 1;
    last_login_at?: number;
    last_login_ip?: string;
    created_at: number;
    updated_at: number;
  }

  /** 通用分页 */
  interface PageResp<T> {
    total: number;
    page: number;
    page_size: number;
    list: T[];
  }

  /** 图形验证码 */
  interface CaptchaResp {
    captcha_id: string;
    image_base64: string;
  }

  /** 登录请求/响应 */
  interface LoginResult {
    token: string;
    user: API.CurrentUser;
  }

  /** 同步钉钉返回 */
  interface SyncDingResp {
    ding_id?: string;
    avatar?: string;
    bound: boolean;
  }

  /** 整体组织架构同步报告 */
  interface SyncOrgResp {
    updated: number;
    created: number;
    skipped: number;
    failures?: string[];
  }

  interface Rule {
    id: string;
    name: string;
    algorithm: string;
    params: Record<string, unknown>;
    status: 'draft' | 'checked' | 'published' | 'archived';
    updatedAt: number;
  }
}