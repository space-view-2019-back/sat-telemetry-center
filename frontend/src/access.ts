/**
 * 权限点定义（仅用于前端 UI 隐藏 / 菜单控制，后端必须二次鉴权 + 数据范围校验）
 */
export default function access(initialState: { currentUser?: API.CurrentUser } | undefined) {
  const user = initialState?.currentUser;
  const role = user?.role;
  const isAdmin = role === 'admin';

  return {
    canAdmin: isAdmin,
    canUserManage: isAdmin,
    canViewTelemetry: role === 'admin' || role === 'user' || role === 'guest',
    canWriteRule: role === 'admin' || role === 'user',
    canManageDepartments: isAdmin,
    canViewSyncLogs: isAdmin,
    isGuest: role === 'guest',
  };
}