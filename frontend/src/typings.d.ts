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

  /** 部门 */
  interface Department {
    id: number;
    ding_dept_id: number;
    name: string;
    parent_ding_dept_id: number;
    parent_id?: number | null;
    level: number;
    order_num: number;
    status: 0 | 1;
    created_at: string;
    updated_at: string;
  }

  /** 部门列表响应 */
  interface DepartmentListResp {
    list: API.Department[];
  }

  /** 同步日志 */
  interface SyncLog {
    id: number;
    sync_type: 'department' | 'user' | 'full';
    status: 'running' | 'success' | 'failed';
    start_at: string;
    end_at?: string | null;
    duration_seconds?: number;
    total_departments: number;
    synced_departments: number;
    failed_departments: number;
    total_users: number;
    synced_users: number;
    failed_users: number;
    deactivated_users: number;
    error_message?: string;
    created_at: string;
  }

  /** 同步状态 */
  interface SyncStatus {
    is_running: boolean;
    last_sync_at?: string | null;
    last_sync_type?: string;
    last_sync_status?: string;
  }

  /** 同步日志列表请求参数 */
  interface SyncLogListParams {
    sync_type?: 'department' | 'user' | 'full';
    status?: 'running' | 'success' | 'failed';
    page?: number;
    page_size?: number;
  }
}