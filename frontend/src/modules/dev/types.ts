/** 本地开发接口可视化 — 接口目录类型（与 apiCatalog 同步维护） */

export type ApiAuth = 'public' | 'jwt' | 'admin';

export type ApiParamType = 'string' | 'number' | 'boolean' | 'object' | 'array';

export interface ApiParamField {
  /** 请求参数名（英文，与后端一致） */
  name: string;
  type: ApiParamType;
  required?: boolean;
  /** 中文展示名；缺省时由 paramLabels 兜底 */
  label?: string;
  /** 补充说明（中文） */
  description?: string;
}

export interface ApiEndpoint {
  /** 稳定唯一 ID，如 auth.login */
  id: string;
  /** 分类（侧边栏分组） */
  category: string;
  method: 'GET' | 'POST' | 'PUT' | 'DELETE' | 'PATCH';
  /** 完整路径，含 /api/v1 前缀；path 参数用 :name */
  path: string;
  summary: string;
  auth: ApiAuth;
  query?: ApiParamField[];
  pathParams?: ApiParamField[];
  body?: { fields: ApiParamField[] } | null;
  contentType?: 'application/json' | null;
}
