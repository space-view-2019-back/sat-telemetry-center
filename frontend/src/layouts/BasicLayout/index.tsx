import { ProLayout } from '@ant-design/pro-components';
import { Outlet, useAccess, useLocation, useModel } from '@umijs/max';
import React from 'react';

const BasicLayout: React.FC = () => {
  const location = useLocation();
  const access = useAccess();
  const { initialState } = useModel('@@initialState');

  const menu = {
    type: 'group' as const,
    list: [
      {
        key: 'home',
        label: '首页',
        path: '/home',
      },
      {
        key: 'users',
        label: '用户管理',
        path: '/users',
        // 仅管理员可见
        // @ts-expect-error antd menu 不识别自定义字段
        access: 'canUserManage',
      },
      {
        key: 'departments',
        label: '部门管理',
        path: '/departments',
        // 仅管理员可见
        // @ts-expect-error antd menu 不识别自定义字段
        access: 'canManageDepartments',
      },
      {
        key: 'sync-logs',
        label: '同步日志',
        path: '/sync-logs',
        // 仅管理员可见
        // @ts-expect-error antd menu 不识别自定义字段
        access: 'canViewSyncLogs',
      },
      {
        key: 'rules',
        label: '规则引擎',
        path: '/rules',
      },
    ],
  };

  return (
    <ProLayout
      route={location}
      location={location}
      title="Sat Telemetry Eval"
      layout="mix"
      menu={menu}
      // 顶层过滤：通过 menuDataRender 可二次过滤
      menuDataRender={(items) =>
        items.filter((it: any) => {
          if (!it.access) return true;
          return Boolean(access[it.access as keyof typeof access]);
        })
      }
      rightContentRender={() => (
        <div style={{ color: '#fff', paddingRight: 16 }}>
          {initialState?.currentUser?.username
            ? `${initialState.currentUser.username}（${initialState.currentUser.role}）`
            : '未登录'}
        </div>
      )}
    >
      <Outlet />
    </ProLayout>
  );
};

export default BasicLayout;