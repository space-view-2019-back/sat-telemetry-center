// 运行时配置：通过 src/app.tsx 注入，覆盖 umi config。
import type { RunTimeLayoutConfig } from '@umijs/max';

export const layout: RunTimeLayoutConfig = () => {
  return {
    title: 'Sat Telemetry Eval',
    logo: '/logo.svg',
    menu: {
      locale: 'zh-CN',
    },
    layout: 'mix',
    contentWidth: 'Fluid',
    fixedHeader: false,
    fixSiderbar: true,
  };
};
