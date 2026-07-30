import type { Settings as LayoutSettings } from '@ant-design/pro-components';
import { RequestConfig } from '@umijs/max';
import { fetchCurrentUser } from '@/platform/services/auth';

/** 全局初始化状态 */
export async function getInitialState(): Promise<{
  settings?: Partial<LayoutSettings>;
  currentUser?: API.CurrentUser | null;
  loading?: boolean;
}> {
  const token = localStorage.getItem('sat_token');
  if (!token) {
    return {
      settings: { title: 'Sat Telemetry Eval' },
      currentUser: null,
    };
  }
  try {
    const currentUser = await fetchCurrentUser();
    return {
      settings: { title: 'Sat Telemetry Eval' },
      currentUser,
    };
  } catch {
    // token 失效或后端不可用
    localStorage.removeItem('sat_token');
    return {
      settings: { title: 'Sat Telemetry Eval' },
      currentUser: null,
    };
  }
}

export const request: RequestConfig = {
  timeout: 15000,
  errorConfig: {
    errorThrower: (res: any) => {
      if (res && res.code !== 0) {
        const err: any = new Error(res.message || 'Request error');
        err.code = res.code;
        throw err;
      }
    },
  },
  responseInterceptors: [
    (response) => {
      const data = response.data as API.Response<unknown>;
      if (data && typeof data === 'object' && 'code' in data) {
        return data as any;
      }
      return response;
    },
  ],
};