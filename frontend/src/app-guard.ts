/**
 * 应用路由守卫与跳转工具 + 替代 umi 4 已移除的 useModel/useAccess。
 *
 * 为什么单独放一个文件：
 *   src/app.tsx 是 umi 约定的运行时配置文件，umi 只识别它导出的特定 hook。
 *   业务代码里要 import 的辅助函数放在这里。
 *
 * umi 4 中 @umijs/max 不再导出 useModel / useAccess（运行时无对应 export），
 * 这里提供等价的本地实现：状态用 localStorage 持久化 + 订阅模式实时通知。
 */
import React from 'react';
import { history } from '@umijs/max';
import { fetchCurrentUser } from '@/platform/services/auth';

// =============================================================
// 路由跳转
// =============================================================

/** 已登录用户访问登录页时，直接跳到默认页。 */
export function redirectIfLoggedIn(target = '/home') {
  if (localStorage.getItem('sat_token')) {
    history.replace(target);
  }
}

/**
 * 从 URL 的 ?redirect= 中读取登录后应跳转的路径。
 * 仅接受相对路径（防止开放重定向）。
 */
export function readRedirectParam(defaultPath = '/home'): string {
  if (typeof window === 'undefined') return defaultPath;
  const search = window.location.search;
  if (!search) return defaultPath;
  const params = new URLSearchParams(search);
  const r = params.get('redirect');
  if (!r) return defaultPath;
  try {
    const decoded = decodeURIComponent(r);
    if (decoded.startsWith('/') && !decoded.startsWith('//')) {
      return decoded;
    }
  } catch {
    // ignore
  }
  return defaultPath;
}

// =============================================================
// AuthModel：替代 useModel('useAuthModel')
// =============================================================

export interface AuthSnapshot {
  token: string | null;
  user: API.CurrentUser | null;
}

type Listener = (s: AuthSnapshot) => void;

const listeners = new Set<Listener>();

function readInitial(): AuthSnapshot {
  if (typeof window === 'undefined') return { token: null, user: null };
  const rawUser = localStorage.getItem('sat_user');
  let user: API.CurrentUser | null = null;
  if (rawUser) {
    try {
      user = JSON.parse(rawUser) as API.CurrentUser;
    } catch {
      user = null;
    }
  }
  return {
    token: localStorage.getItem('sat_token'),
    user,
  };
}

let state: AuthSnapshot = readInitial();

function notify() {
  listeners.forEach((l) => l(state));
}

/** 写入 token + 用户；触发订阅者更新。 */
export function setAuth(token: string, user: API.CurrentUser) {
  state = { token, user };
  localStorage.setItem('sat_token', token);
  localStorage.setItem('sat_user', JSON.stringify(user));
  notify();
}

/** 清除 token + 用户；触发订阅者更新。 */
export function clearAuth() {
  state = { token: null, user: null };
  localStorage.removeItem('sat_token');
  localStorage.removeItem('sat_user');
  notify();
}

/**
 * 从 localStorage 读取由「钉钉内嵌二维码中转页」写入的 sat_dt_token / sat_dt_user，
 * 转换为标准 sat_token / sat_user 并触发订阅者更新。返回是否读取成功。
 */
export function setAuthFromStorage(): boolean {
  if (typeof window === 'undefined') return false;
  const token = localStorage.getItem('sat_dt_token');
  const rawUser = localStorage.getItem('sat_dt_user');
  if (!token) return false;
  let user: API.CurrentUser | null = null;
  if (rawUser) {
    try {
      user = JSON.parse(rawUser) as API.CurrentUser;
    } catch {
      user = null;
    }
  }
  if (!user) return false;
  // 清理临时键，避免污染后续登录。
  localStorage.removeItem('sat_dt_token');
  localStorage.removeItem('sat_dt_user');
  setAuth(token, user);
  return true;
}

/**
 * 监听「跨标签页 / 跨窗口」投递的登录事件。
 * 监听方式：BroadcastChannel（主）+ storage 事件（兼容旧浏览器）。
 *
 * 触发场景：钉钉 OAuth 中转页写完 sat_dt_token 后，
 *   - 同浏览器实例：通过 BroadcastChannel 投递；
 *   - 跨标签页：通过 storage 事件投递；
 * 回调里调用 setAuthFromStorage 把临时键转换为标准 token + 触发订阅者更新。
 */
export function listenCrossTabLogin(onLogin: () => void): () => void {
  if (typeof window === 'undefined') return () => undefined;
  let bc: BroadcastChannel | null = null;
  if (typeof BroadcastChannel !== 'undefined') {
    bc = new BroadcastChannel('sat_auth');
    bc.onmessage = (ev: MessageEvent) => {
      if (ev?.data?.kind === 'dingtalk_login' && setAuthFromStorage()) {
        onLogin();
      }
    };
  }
  const onStorage = (e: StorageEvent) => {
    if (e.key === 'sat_dt_token' && setAuthFromStorage()) {
      onLogin();
    }
  };
  window.addEventListener('storage', onStorage);
  return () => {
    if (bc) bc.close();
    window.removeEventListener('storage', onStorage);
  };
}

/**
 * 兼容旧的 useModel('useAuthModel') 调用方式：
 *   const { token, user, setAuth, clear } = useAuthModel();
 *
 * 通过订阅模式在 token/user 变化时自动触发组件重新渲染。
 */
export function useAuthModel(): AuthSnapshot & {
  setAuth: (token: string, user: API.CurrentUser) => void;
  clear: () => void;
} {
  const [, force] = React.useReducer((x: number) => x + 1, 0);
  React.useEffect(() => {
    const l: Listener = () => force();
    listeners.add(l);
    return () => {
      listeners.delete(l);
    };
  }, []);

  // 启动时如有 token 但缺少 user（典型场景：刷新页面 / 跨标签页），
  // 后台主动拉一次并写入 store，使所有订阅者立即刷新权限视图。
  React.useEffect(() => {
    const token = state.token;
    const hasUser = !!state.user;
    if (token && !hasUser) {
      let cancelled = false;
      fetchCurrentUser()
        .then((u) => {
          if (cancelled) return;
          setAuth(token, u);
        })
        .catch(() => {
          if (cancelled) return;
          clearAuth();
        });
      return () => {
        cancelled = true;
      };
    }
    return undefined;
  }, []);

  return {
    token: state.token,
    user: state.user,
    setAuth,
    clear: clearAuth,
  };
}

// =============================================================
// useAccess：替代 umi 4 的 useAccess
// 根据 localStorage 中的 user.role 计算 access 点位。
// 注意：前端权限仅用于 UI 隐藏，后端必须二次鉴权。
// =============================================================

export interface AccessState {
  canAdmin: boolean;
  canUserManage: boolean;
  canManageDepartments: boolean;
  canViewLoginLogs: boolean;
  canViewSyncLogs: boolean;
  canViewTelemetry: boolean;
  canWriteRule: boolean;
  isGuest: boolean;
}

export function useAccess(): AccessState {
  const { user } = useAuthModel();
  const role = user?.role;
  const isAdmin = role === 'admin';
  return {
    canAdmin: isAdmin,
    canUserManage: isAdmin,
    canManageDepartments: isAdmin,
    canViewLoginLogs: isAdmin,
    canViewSyncLogs: isAdmin,
    canViewTelemetry: role === 'admin' || role === 'user' || role === 'guest',
    canWriteRule: role === 'admin' || role === 'user',
    isGuest: role === 'guest',
  };
}
