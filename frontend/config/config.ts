import { defineConfig } from '@umijs/max';

// UmiJS Max 4.6 简化配置：
// max 已经默认注入 antd / access / initial-state / layout / model / request 等 plugins，
// 不需要再次在 config 中声明；这里只保留 routes / proxy / mfsu 等运行时配置。
//
// 注意：
// - umi 4 不再识别 antd / access / model / initialState / request / layout 作为顶层 config key
//   （运行时能力通过 src/app.tsx 的 layout / getInitialState / request 等导出启用）。
// - MFSU 在 vendor 加载出错时会触发 __webpack_require__.nmd 之类的运行时异常，
//   这里关闭以提升 dev 期稳定性。
export default defineConfig({
  mfsu: false,

  routes: [
    { path: '/', redirect: '/login' },
    { path: '/login', component: '@/modules/auth/Login' },
    // 钉钉 OAuth 桥接页：钉钉 302 回到前端的 `/auth/dingtalk/callback?code=...&state=...`，
    // 解析后调 /api/v1/auth/dingtalk/callback 换 token，再整页跳 /home。
    { path: '/auth/dingtalk/callback', component: '@/modules/auth/DingtalkCallback' },
    // 兜底：旧的中转页（如果后端把 redirect 配成前端 /auth/dingtalk/redirect 时）
    { path: '/auth/dingtalk/redirect', component: '@/modules/auth/DingtalkRedirect' },
    {
      path: '/',
      component: '@/layouts/BasicLayout',
      routes: [
        { path: '/home', component: '@/modules/home/Home' },
        { path: '/users', component: '@/modules/user/UserList' },
        { path: '/login-logs', component: '@/modules/auth/LoginLogList' },
        { path: '/rules', component: '@/modules/ruleengine/RuleList' },
        { path: '/rules/:id', component: '@/modules/ruleengine/RuleDetail' },
        { path: '/departments', component: '@/modules/dingtalk-sync/DepartmentListPage' },
        { path: '/sync-logs', component: '@/modules/dingtalk-sync/SyncLogListPage' },

        // 判读中心
        { path: '/interpretation/satellites', component: '@/modules/interpretation/SatelliteListPage' },
        { path: '/interpretation/packages', component: '@/modules/interpretation/PackageListPage' },
        { path: '/interpretation/params', component: '@/modules/interpretation/ParamListPage' },
        { path: '/interpretation/instruction-groups', component: '@/modules/interpretation/InstructionGroupListPage' },
        { path: '/interpretation/instructions', component: '@/modules/interpretation/InstructionListPage' },
        { path: '/interpretation/sync-logs', component: '@/modules/interpretation/SyncLogListPage' },

        // 数据中心：遥测时序数据按时间范围查询
        { path: '/datacenter/frame-data', component: '@/modules/datacenter/FrameDataListPage' },
        { path: '/datacenter/package-data', component: '@/modules/datacenter/PackageDataListPage' },
        { path: '/datacenter/param-data', component: '@/modules/datacenter/ParamDataListPage' },
        { path: '/datacenter/instruction-send', component: '@/modules/datacenter/InstructionSendPage' },

        // 判读中心（judge）
        { path: '/judge/rules', component: '@/modules/interpretation/JudgeRuleListPage' },
        { path: '/judge/evaluations', component: '@/modules/judge/EvaluationListPage' },

        // 卫星报表
        { path: '/reports', redirect: '/reports/list' },
        { path: '/reports/list', component: '@/modules/reports/ReportListPage' },
        { path: '/reports/detail/:id', component: '@/modules/reports/DailyReportPage' },
        { path: '/reports/config', component: '@/modules/reports/RuleConfigPage' },

        // 故障处置配置：菜单进入列表页；新增 / 编辑进入独立编辑页（画布）
        { path: '/fault-disposal', component: '@/modules/fault-disposal/FaultDisposalListPage' },
        { path: '/fault-disposal/:id', component: '@/modules/fault-disposal/FaultDisposalConfig' },

        // 本地开发：接口可视化调试（生产构建仍可访问路由，菜单仅在非 production 展示）
        { path: '/dev/api-explorer', component: '@/modules/dev/ApiExplorerPage' },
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
