/**
 * umi 4 max 运行时配置（src/app.tsx 约定导出）。
 *
 * 重要：umi 4 max 4.6.63 在 max 模式下重新定义了 PluginManager 的 validKeys，
 * app.tsx 中**只能 export 以下合法 hook**：
 *   patchRoutes, patchClientRoutes, modifyContextOpts, modifyClientRenderOpts,
 *   rootContainer, innerProvider, i18nProvider, accessProvider,
 *   dataflowProvider, outerProvider, render, onRouteChange
 *
 * 因此 layout / request / getInitialState 等老 umi 3 / 普通 umi 4 的 hook 在
 * max 4.6.63 中已不再受支持，会触发 "register failed, invalid key xxx" 错误。
 *
 * 本项目做法：
 *   - 登录态守卫：使用 `render(oldRender)`，拦截渲染前检查 localStorage，
 *     未登录跳 /login；已登录访问 /login 跳 /home。
 *   - ProLayout 布局：在 BasicLayout/index.tsx 中直接使用（umi 路由嵌套）。
 *   - request 拦截器：在 src/platform/request/index.ts 中实现（axios 实例
 *     内置拦截 + 错误处理），无需 umi request 配置。
 */

import React from 'react';
import './global.css';
// antd App：为全局 message / notification / Modal 静态方法提供 React context
// （主题、prefixCls、locale 等）。不包裹的话页面里调用 antd 静态方法会告警：
// "Static function can not consume context like dynamic theme. Please use 'App' component instead."
import { App as AntdApp } from 'antd';

/**
 * render 钩子：拦截应用渲染入口。
 *
 * 由 umi 在 mount 时调用并传入 `oldRender`。我们在 oldRender 之前
 * 根据 localStorage 中的 token 决定是否需要重定向到登录页。
 */
export function render(oldRender: () => void) {
  if (typeof window === 'undefined') {
    oldRender();
    return;
  }

  const { pathname, search } = window.location;
  const token = localStorage.getItem('sat_token');
  // 公开路径：登录页、根路径、钉钉 OAuth 回调/中转页（这些页面需要未登录也能访问）。
  // 注意：钉钉回调页必须在白名单内——否则钉钉 302 带 code 回 /auth/dingtalk/callback 时，
  // render 守卫会因 sat_token 尚未写入而把它当成受保护页踢回 /login，
  // 导致 DingtalkCallback 组件根本没机会 mount，token 永远换不出来。
  const isPublic =
    pathname === '/login' ||
    pathname === '/' ||
    pathname.startsWith('/auth/dingtalk/');

  // 已登录访问 /login：跳工作台
  if (token && pathname === '/login') {
    window.location.replace('/home');
    return;
  }

  // 未登录访问受保护页：跳登录页（带 redirect 参数）
  if (!token && !isPublic) {
    const redirect = encodeURIComponent(pathname + (search || ''));
    window.location.replace(`/login?redirect=${redirect}`);
    return;
  }

  // 通过守卫：执行原始渲染
  oldRender();
}

/**
 * onRouteChange：路由切换钩子。
 * 当前仅做 traceId 标记与日志占位；不修改路由结构。
 */
export function onRouteChange(args: {
  routes: any;
  clientRoutes: any;
  location: { pathname: string; search?: string };
  action: string;
  basename: string;
  isFirst: boolean;
}) {
  // 占位：可在此处接入前端日志/埋点。
  // 当前不需要做实际工作，因此函数体留空。
  void args;
}

/**
 * rootContainer：包裹根组件。
 * 这里我们加入一个全局错误边界，确保子模块抛错时 UI 不至于完全白屏。
 *
 * 同时用 antd <App> 包裹，让页面内的 message / notification / Modal 走 React context
 * （能吃到动态主题与 ConfigProvider 配置），消除静态方法告警。
 */
export function rootContainer(container: React.ReactNode) {
  return React.createElement(
    ErrorBoundary,
    null,
    React.createElement(AntdApp, null, container),
  );
}

interface ErrorBoundaryProps {
  children?: React.ReactNode;
}
interface ErrorBoundaryState {
  hasError: boolean;
  error?: Error;
}

class ErrorBoundary extends React.Component<ErrorBoundaryProps, ErrorBoundaryState> {
  state: ErrorBoundaryState = { hasError: false };

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, info: React.ErrorInfo) {
    // eslint-disable-next-line no-console
    console.error('[UncaughtError]', error, info);
  }

  render() {
    if (this.state.hasError) {
      return React.createElement(
        'div',
        {
          style: {
            padding: 32,
            fontFamily: 'sans-serif',
            color: '#c00',
          },
        },
        React.createElement('h2', null, '页面出错了'),
        React.createElement(
          'pre',
          { style: { whiteSpace: 'pre-wrap', background: '#fff5f5', padding: 12, borderRadius: 4 } },
          String(this.state.error?.stack ?? this.state.error ?? 'unknown'),
        ),
      );
    }
    return this.props.children ?? null;
  }
}
