/**
 * 权限点定义（仅用于前端 UI 隐藏 / 菜单控制，后端必须二次鉴权 + 数据范围校验）。
 *
 * umi 4 不再支持 access 函数接收 initialState 参数（getInitialState 已废弃），
 * 这里直接从 localStorage 读取 sat_user 拿当前用户与角色；保持与
 * src/app-guard.ts 中的 useAccess / useAuthModel 单一数据源。
 */

function readUser(): API.CurrentUser | null {
  if (typeof window === 'undefined') return null;
  const raw = localStorage.getItem('sat_user');
  if (!raw) return null;
  try {
    return JSON.parse(raw) as API.CurrentUser;
  } catch {
    return null;
  }
}

export default function access() {
  const user = readUser();
  const role = user?.role;
  const isAdmin = role === 'admin';

  return {
    canAdmin: isAdmin,
    canUserManage: isAdmin,
    canViewTelemetry: role === 'admin' || role === 'user' || role === 'guest',
    canWriteRule: role === 'admin' || role === 'user',
    canManageDepartments: isAdmin,
    canViewLoginLogs: isAdmin,
    canViewSyncLogs: isAdmin,
    isGuest: role === 'guest',
  };
}
