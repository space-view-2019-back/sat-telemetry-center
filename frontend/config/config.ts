import { defineConfig } from '@umijs/max';

export default defineConfig({
  antd: {},
  access: {},
  model: {},
  initialState: {},
  request: {
    timeout: 15000,
    errorConfig: {
      errorThrower: () => {},
      errorHandler: (error: any) => {
        // eslint-disable-next-line no-console
        console.error('[request error]', error);
      },
    },
  },
  layout: {
    title: 'Sat Telemetry Eval',
    locale: 'zh-CN',
  },
  routes: [
    { path: '/', redirect: '/home' },
    { path: '/login', component: '@/modules/auth/Login' },
    {
      path: '/',
      component: '@/layouts/BasicLayout',
      routes: [
        { path: '/home', component: '@/modules/home/Home' },
        { path: '/users', component: '@/modules/user/UserList' },
        { path: '/rules', component: '@/modules/ruleengine/RuleList' },
        { path: '/rules/:id', component: '@/modules/ruleengine/RuleDetail' },
        { path: '/departments', component: '@/modules/dingtalk-sync/DepartmentListPage' },
        { path: '/sync-logs', component: '@/modules/dingtalk-sync/SyncLogListPage' },
      ],
    },
  ],
  proxy: {
    '/api': {
      target: 'http://localhost:8001',
      changeOrigin: true,
    },
    '/analyze': {
      target: 'http://localhost:8002',
      changeOrigin: true,
    },
  },
});
