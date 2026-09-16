/// <reference types="react" />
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
    // 后端使用 snowflake int64，wire 上序列化为字符串以避免 JS number 精度丢失
    id: string;
    username: string;
    email?: string;
    phone?: string;
    real_name?: string;
    avatar?: string;
    ding_id?: string;
    role: 'admin' | 'user' | 'guest';
    status: 0 | 1;
    created_at: number;
    /** 所属部门列表（一个人可能属于多个部门） */
    departments?: DepartmentRef[];
  }

  /** 用户详情 */
  interface UserDetail {
    // 后端使用 snowflake int64，wire 上序列化为字符串以避免 JS number 精度丢失
    id: string;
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
    id: string;
    ding_dept_id: string;
    name: string;
    parent_ding_dept_id: string;
    parent_id?: string | null;
    level: number;
    order_num: number;
    status: 0 | 1;
    created_at: string;
    updated_at: string;
  }

  /** 部门精简引用（嵌套在用户列表中） */
  interface DepartmentRef {
    id: string;
    name: string;
    ding_dept_id: string;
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

  // ============= 判读中心 =============

  interface Satellite {
    id: string;
    satelliteName: string;
    satelliteCode: string;
    source: number;
    packageCount: number;
    paramCount: number;
    createAt: string;
  }

  interface SatelliteListResp {
    total: number;
    page: number;
    page_size: number;
    list: Satellite[];
  }

  interface TelemetryPackage {
    id: string;
    satelliteId: string;
    satelliteCode: string;
    packageName: string;
    packageCode: string;
    source: number;
    paramCount: number;
    createAt: string;
    updateAt: string;
  }

  interface PackageListResp {
    total: number;
    page: number;
    page_size: number;
    list: TelemetryPackage[];
  }

  interface TelemetryParam {
    id: string;
    satelliteId: string;
    packageId: string;
    paraName: string;
    paraCode: string;
    paraType: number;
    procId: number;
    procDesc: string;
    source: number;
    createAt: string;
    updateAt: string;
  }

  interface ParamListResp {
    total: number;
    page: number;
    page_size: number;
    list: TelemetryParam[];
  }

  interface SatelliteSyncLog {
    id: string;
    requestId?: string;
    status: 'running' | 'success' | 'partial' | 'failed';
    totalSatellites: number;
    syncSatellites: number;
    failedSatellites: number;
    totalPackages: number;
    syncPackages: number;
    failedPackages: number;
    totalParams: number;
    syncParams: number;
    failedParams: number;
    errorMessage?: string;
    startAt: string;
    endAt?: string | null;
    durationMs?: number;
    createdAt: string;
  }

  interface SatelliteSyncLogListResp {
    total: number;
    page: number;
    page_size: number;
    list: SatelliteSyncLog[];
  }

  interface SatelliteSyncLogDetailResp extends SatelliteSyncLog {
    requestPayload: string;
    resultSummary: string;
  }
}

// =============================================================
// umi 4 全局运行时类型增强
// 这些变量由 umi 运行时注入；umijs/max 的 ESM 构建未导出类型，
// 因此在此显式声明，供源代码以 import 形式或全局方式访问。
// =============================================================
declare module '@umijs/max' {
  // 运行时注入的 history 实例（基于 history@5）
  export const history: {
    push: (path: string | { pathname: string; search?: string; query?: Record<string, unknown> }) => void;
    replace: (path: string | { pathname: string; search?: string; query?: Record<string, unknown> }) => void;
    go: (n: number) => void;
    goBack: () => void;
    location: { pathname: string; search: string; query: Record<string, unknown> };
    listen: (cb: (loc: { pathname: string }) => void) => () => void;
  };

  export const Outlet: React.FC;
}