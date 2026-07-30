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
    if (err?.response?.status === 401) {
      localStorage.removeItem('sat_token');
      // 不强制跳转；具体业务页面自行处理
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
