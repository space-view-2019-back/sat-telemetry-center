import axios, { AxiosInstance, AxiosRequestConfig } from 'axios';

const instance: AxiosInstance = axios.create({
  baseURL: '/',
  timeout: 15000,
});

instance.interceptors.request.use((config) => {
  const token = localStorage.getItem('sat_token');
  if (token && config.headers) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

instance.interceptors.response.use(
  (resp) => resp,
  (err) => {
    const status = err?.response?.status;
    if (status === 401) {
      localStorage.removeItem('sat_token');
      // 不强制跳转；具体业务页面自行处理
    }
    // 把后端业务码 message 提到 err.message，便于前端 catch 时 message.error 显示真实原因。
    if (status && status >= 400 && err?.response?.data) {
      const body = err.response.data as { code?: number; message?: string };
      if (body && body.message) {
        err.message = body.message;
      }
    }
    return Promise.reject(err);
  },
);

export async function request<T>(config: AxiosRequestConfig): Promise<T> {
  const resp = await instance.request<API.Response<T>>(config);
  const body = resp.data as API.Response<T>;
  if (body && body.code !== 0) {
    const e: any = new Error(body.message || 'Request error');
    e.code = body.code;
    throw e;
  }
  return body.data as T;
}

export default instance;
