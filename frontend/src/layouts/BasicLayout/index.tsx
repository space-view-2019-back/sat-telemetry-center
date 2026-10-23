import React, { useState } from 'react';
import { Dropdown, Modal, Form, Input, message } from 'antd';
import {
  ApiOutlined,
  BarChartOutlined,
  LogoutOutlined,
  LockOutlined,
  UserOutlined,
  ToolOutlined,
} from '@ant-design/icons';
import { ProLayout } from '@ant-design/pro-components';
import './reportsFill.css';
import { Outlet, history, useLocation } from '@umijs/max';
import { useAccess, useAuthModel, clearAuth } from '@/app-guard';
import { changeMyPassword } from '@/platform/services/auth';

/**
 * BasicLayout 主框架。
 *
 * 设计要点：
 *  - 使用 ProLayout 的 menuDataRender 模式生成左侧菜单；
 *  - 菜单支持二级结构：一级菜单的 `children` 透传给 ProLayout 渲染为子菜单；
 *  - 菜单项通过 path 关联路由；access 字段在渲染时按角色过滤；
 *  - 退出登录：清本地 token + 通知订阅者 + 跳 /login。
 */

type AccessKey =
  | 'canAdmin'
  | 'canUserManage'
  | 'canManageDepartments'
  | 'canViewLoginLogs'
  | 'canViewSyncLogs'
  | 'canWriteRule'
  | 'canViewTelemetry'
  | 'isGuest';

interface RouteMenuItem {
  path: string;
  name: string;
  access?: AccessKey;
  /** 菜单图标（React 节点），用于侧边栏渲染。 */
  icon?: React.ReactNode;
  /** 子菜单。存在时该节点作为父级分组展示，子项各自控制 access。 */
  children?: RouteMenuItem[];
}

/**
 * 全局菜单声明。
 *
 * 结构：
 *   首页
 *   卫星基础信息（所有登录用户可见）
 *     ├─ 卫星同步日志
 *     ├─ 卫星管理（只读）
 *     ├─ 遥测包管理（只读）
 *     ├─ 遥测参数管理（只读）
 *     ├─ 遥测参数判读（独立设计器）
 *     └─ 遥测参数规则管理（列表 + 弹窗编辑器）
 *   卫星数据接收（所有登录用户可见）
 *     ├─ 遥测帧数据（按时间范围查询 t_frame_data）
 *     ├─ 遥测包数据（按时间范围查询 t_package_data）
 *     ├─ 遥测参数数据（按时间范围查询 t_param_data）
 *     └─ 遥测指令发送数据（模拟指令发送日志录入）
 *   系统配置（仅 admin 可见）
 *     ├─ 部门管理（canManageDepartments）
 *     └─ 用户管理（canUserManage）
 *   故障处置配置（所有登录用户可见，参考故障处置流程配置设计）
 */
const routeMenu: RouteMenuItem[] = [
  { path: '/home', name: '首页' },
  {
    path: '/interpretation',
    name: '卫星基础信息',
    children: [
      { path: '/interpretation/sync-logs', name: '卫星同步日志' },
      { path: '/interpretation/satellites', name: '卫星管理' },
      { path: '/interpretation/packages', name: '遥测包管理' },
      { path: '/interpretation/params', name: '遥测参数管理' },
      { path: '/interpretation/instruction-groups', name: '指令组管理' },
      { path: '/interpretation/instructions', name: '指令管理' },
    ],
  },
  {
    path: '/datacenter',
    name: '卫星数据接收',
    children: [
      { path: '/datacenter/frame-data', name: '遥测帧数据' },
      { path: '/datacenter/package-data', name: '遥测包数据' },
      { path: '/datacenter/param-data', name: '遥测参数数据' },
      { path: '/datacenter/instruction-send', name: '遥测指令发送数据' },
    ],
  },
  {
    path: '/judge',
    name: '判读中心',
    children: [
      { path: '/judge/rules', name: '参数规则管理' },
      { path: '/judge/evaluations', name: '判读结果查询' },
    ],
  },
  {
    path: '/reports',
    name: '卫星报表',
    icon: <BarChartOutlined />,
    children: [
      // 报告列表入口；详情页与配置页都从这里点进去，不单独占位。
      { path: '/reports/list', name: '数据判读报告' },
    ],
  },
  {
    path: '/system',
    name: '系统配置',
    access: 'canAdmin',
    children: [
      { path: '/departments', name: '部门管理', access: 'canManageDepartments' },
      { path: '/users', name: '用户管理', access: 'canUserManage' },
    ],
  },
  {
    path: '/fault-disposal',
    name: '故障处置配置',
    icon: <ToolOutlined />,
  },
  // 仅本地/开发构建显示；生产 NODE_ENV=production 时不进菜单
  ...(process.env.NODE_ENV !== 'production'
    ? [
        {
          path: '/dev/api-explorer',
          name: '接口调试',
          icon: <ApiOutlined />,
        } as RouteMenuItem,
      ]
    : []),
];

/**
 * 由当前 pathname 反查应高亮的菜单项 path。
 *
 * 必要性：菜单项 path 是 `/fault-disposal`，而编辑器路由是 `/fault-disposal/:id`。
 * 直接用 pathname 做 selectedKeys 会导致进入编辑器后左侧菜单失去选中态。
 * 这里取「pathname 相等或以 `<path>/` 开头」的最长匹配项（最长匹配避免
 * `/judge` 这类父级分组抢占子项高亮）。
 */
function resolveSelectedKey(items: RouteMenuItem[], pathname: string): string {
  let matched = pathname;
  let bestLength = -1;
  const walk = (list: RouteMenuItem[]) => {
    list.forEach((item) => {
      if (item.children && item.children.length > 0) {
        walk(item.children);
        return;
      }
      const path = item.path;
      if (!path) return;
      if (pathname === path || pathname.startsWith(`${path}/`)) {
        if (path.length > bestLength) {
          bestLength = path.length;
          matched = path;
        }
      }
    });
  };
  walk(items);
  return matched;
}

/** 递归过滤 access：节点 access 不通过则整枝丢弃；父节点无 path，仅做分组。 */
function filterMenuByAccess(
  items: RouteMenuItem[],
  access: Partial<Record<AccessKey, boolean>>,
): RouteMenuItem[] {
  const out: RouteMenuItem[] = [];
  for (const it of items) {
    if (it.access && !access[it.access]) continue;
    if (it.children && it.children.length > 0) {
      const children = filterMenuByAccess(it.children, access);
      if (children.length === 0) continue; // 子项全过滤掉时，整个父组也不显示
      out.push({ path: it.path, name: it.name, icon: it.icon, children });
      continue;
    }
    out.push({ path: it.path, name: it.name, icon: it.icon });
  }
  return out;
}

const BasicLayout: React.FC = () => {
  const access = useAccess();
  const { user: currentUser } = useAuthModel();
  // 使用 useLocation 让组件订阅路由变化：每次 history.push 后，pathname 会更新，
  // 组件重渲染，selectedKeys 才会指向新的菜单项，实现点击即高亮。
  const { pathname } = useLocation();
  const [pwdOpen, setPwdOpen] = useState(false);
  const [pwdForm] = Form.useForm();
  const [pwdLoading, setPwdLoading] = useState(false);
  const [userCenterOpen, setUserCenterOpen] = useState(false);

  // ProLayout 菜单数据：二级菜单通过 children 嵌套。
  // 真正路由匹配由 umi 路由系统负责（见 config/config.ts），ProLayout 仅负责渲染侧边栏。
  // 因此不在 ProLayout.route 上挂菜单，避免误覆盖 umi 路由表导致 Outlet 无内容。

  const onLogout = () => {
    Modal.confirm({
      title: '确认退出登录？',
      okText: '退出',
      cancelText: '取消',
      onOk: () => {
        clearAuth();
        history.push('/login');
      },
    });
  };

  const onSubmitPassword = async () => {
    try {
      const values = await pwdForm.validateFields();
      setPwdLoading(true);
      await changeMyPassword({
        old_password: values.old_password,
        new_password: values.new_password,
      });
      message.success('密码修改成功，请使用新密码重新登录');
      pwdForm.resetFields();
      setPwdOpen(false);
      // 改密成功后 token_version+1，旧 JWT 自动失效；强制登出。
      clearAuth();
      history.push('/login');
    } catch (e: any) {
      // antd validateFields 抛出的也是 error，需要区分
      if (e?.errorFields) return;
      message.error(e?.message ?? '修改密码失败');
    } finally {
      setPwdLoading(false);
    }
  };

  const userMenuItems = [
    {
      key: 'profile',
      icon: <UserOutlined />,
      label: '用户中心',
      onClick: () => setUserCenterOpen(true),
    },
    {
      key: 'password',
      icon: <LockOutlined />,
      label: '修改密码',
      onClick: () => setPwdOpen(true),
    },
    { type: 'divider' as const },
    {
      key: 'logout',
      icon: <LogoutOutlined />,
      label: '退出登录',
      onClick: onLogout,
      danger: true,
    },
  ];

  return (
    <>
      <ProLayout
        title="Sat Telemetry Center"
        layout="mix"
        // 不传 route，让 ProLayout 走默认行为（菜单由 menuDataRender 提供，路由由 umi 解析）。
        // 这样能确保 Outlet 正确渲染路由表中的页面（/home /users /departments /login-logs /rules）。
        location={{ pathname }}
        // 报表 / 本地接口调试：内容区固定为视口剩余高度，供一屏布局占满
        className={
          pathname.startsWith('/reports') || pathname.startsWith('/dev')
            ? 'layout-reports-fill'
            : undefined
        }
        contentStyle={
          pathname.startsWith('/reports') || pathname.startsWith('/dev')
            ? {
                padding: pathname.startsWith('/dev') ? 0 : 8,
                boxSizing: 'border-box',
                // 顶栏 56px；用 calc 相对 100% 根高度，避免 body 默认 margin 叠加 100vh 溢出
                height: 'calc(100% - 56px)',
                maxHeight: 'calc(100% - 56px)',
                overflow: 'hidden',
                display: 'flex',
                flexDirection: 'column',
              }
            : undefined
        }
        menuDataRender={() => filterMenuByAccess(routeMenu, access)}
        // 关键：ProLayout 内部用的是它自己的 history（基于 window.location），
        // 跟 umi 的 history 实例不同，会导致点击菜单 URL 变了但 Outlet 不重渲染。
        // 用 menuProps.onClick 接管点击，调用 umi 的 history.push，
        // 并把菜单的 selectedKeys 同步到当前 pathname，让 ProLayout 渲染选中态。
        menuProps={{
          selectedKeys: [resolveSelectedKey(filterMenuByAccess(routeMenu, access), pathname)],
          onClick: ({ key }) => {
            // 父级分组（系统配置等）没有 path，key 不是 path，不跳转。
            // 子项 key 是 path，umimax 的 history.push 会触发 Outlet 重渲染。
            if (typeof key === 'string' && key.startsWith('/')) {
              if (key !== pathname) {
                history.push(key);
              }
            }
          },
          // 浅色侧边栏 + 蓝色高亮：选中项用主色蓝实底 + 白字加粗，未选中项浅蓝色文字。
          // 通过 ProLayout 的 token 把侧边栏整体染白，再通过 menu styles 强化菜单项/菜单标题的对比。
          // 注意：不动顶部头（header），只控制侧边栏区域。
          styles: {
            item: {
              borderRadius: 6,
              marginInline: 8,
              marginBlock: 2,
              color: '#91caff', // 浅蓝色未选中文字
            },
            itemSelected: {
              backgroundColor: '#1677ff',
              color: '#fff',
              fontWeight: 600,
            },
            itemHover: {
              backgroundColor: '#e6f4ff',
              color: '#1677ff',
            },
            subMenuItemSelected: {
              backgroundColor: '#1677ff',
              color: '#fff',
              fontWeight: 600,
            },
            subMenuItemHover: {
              backgroundColor: '#e6f4ff',
              color: '#1677ff',
            },
            icon: {
              color: 'inherit',
            },
          },
        }}
        // ProLayout 的 token：只改侧边栏（不写 token.header，避免影响顶部样式）。
        // 侧边栏背景统一改成白色，未选中菜单文字使用更浅的蓝色 #91caff，选中态由 menuProps.styles 接管。
        token={{
          sider: {
            background: '#ffffff',
            colorMenuSecondary: '#91caff',
            colorTextMenuSecondary: '#91caff',
            colorTextMenuSelected: '#ffffff',
            colorBgMenuItemSelected: '#1677ff',
            colorBgMenuItemHover: '#e6f4ff',
            colorTextMenuHover: '#1677ff',
            colorBgMenuSubItemSelected: '#1677ff',
            colorTextMenuSubItemSelected: '#ffffff',
            colorTextMenuItem: '#91caff',
          },
          bgLayout: '#f0f2f5',
        }}
        // 用户信息浮在右上角：mix 布局下 header 区域被 splitMenus 占据，avatarProps/headerContentRender
        // 都不稳定，所以用 absolute 浮层最稳。位置：距顶 12px，距右 24px。
        avatarProps={{
          render: () => null, // 不渲染 ProLayout 自带 avatar（占位用）
        }}
      >
        <Outlet />
      </ProLayout>

      {/* 右上角用户信息浮层（absolute 定位，蓝色主题） */}
      {currentUser && (
        <div
          style={{
            position: 'fixed',
            top: 14,
            right: 24,
            zIndex: 100,
          }}
        >
          <Dropdown menu={{ items: userMenuItems }} placement="bottomRight">
            <span
              data-testid="user-info"
              style={{
                color: '#1677ff',
                cursor: 'pointer',
                display: 'inline-flex',
                alignItems: 'center',
                gap: 8,
                padding: '4px 12px',
                borderRadius: 20,
                background: '#fff',
                border: '1px solid #1677ff',
                boxShadow: '0 2px 8px rgba(22, 119, 255, 0.15)',
                fontSize: 14,
                fontWeight: 500,
              }}
            >
              {currentUser.avatar ? (
                <img
                  src={currentUser.avatar}
                  alt="avatar"
                  style={{
                    width: 28,
                    height: 28,
                    borderRadius: '50%',
                    objectFit: 'cover',
                    border: '1px solid #1677ff',
                  }}
                />
              ) : (
                <span
                  style={{
                    width: 28,
                    height: 28,
                    borderRadius: '50%',
                    background: '#1677ff',
                    color: '#fff',
                    display: 'inline-flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    fontSize: 13,
                    fontWeight: 600,
                  }}
                >
                  {(currentUser.real_name || currentUser.username || '?').charAt(0).toUpperCase()}
                </span>
              )}
              <span>{currentUser.real_name || currentUser.username}</span>
              <span
                style={{
                  opacity: 0.7,
                  marginLeft: 4,
                  fontSize: 12,
                  background: '#e6f4ff',
                  color: '#1677ff',
                  padding: '1px 8px',
                  borderRadius: 10,
                }}
              >
                {currentUser.role}
              </span>
            </span>
          </Dropdown>
        </div>
      )}

      {/* 用户中心弹窗（基础信息） */}
      <Modal
        title="用户中心"
        open={userCenterOpen}
        onCancel={() => setUserCenterOpen(false)}
        footer={null}
      >
        {currentUser && (
          <div style={{ lineHeight: 2 }}>
            <div><b>用户名：</b>{currentUser.username}</div>
            {currentUser.real_name && <div><b>姓名：</b>{currentUser.real_name}</div>}
            <div><b>角色：</b>{currentUser.role}</div>
            {currentUser.avatar && (
              <div style={{ marginTop: 12 }}>
                <img src={currentUser.avatar} alt="avatar" style={{ width: 64, height: 64, borderRadius: 32 }} />
              </div>
            )}
          </div>
        )}
      </Modal>

      {/* 修改密码弹窗 */}
      <Modal
        title="修改密码"
        open={pwdOpen}
        onCancel={() => {
          setPwdOpen(false);
          pwdForm.resetFields();
        }}
        onOk={onSubmitPassword}
        confirmLoading={pwdLoading}
        okText="提交"
        cancelText="取消"
      >
        <Form form={pwdForm} layout="vertical" disabled={pwdLoading}>
          <Form.Item
            label="旧密码"
            name="old_password"
            rules={[{ required: true, message: '请输入旧密码' }]}
          >
            <Input.Password placeholder="6-50 位" autoComplete="current-password" />
          </Form.Item>
          <Form.Item
            label="新密码"
            name="new_password"
            rules={[
              { required: true, message: '请输入新密码' },
              { min: 6, max: 50, message: '新密码长度需在 6-50 位' },
            ]}
          >
            <Input.Password placeholder="6-50 位" autoComplete="new-password" />
          </Form.Item>
          <Form.Item
            label="确认新密码"
            name="confirm_password"
            dependencies={['new_password']}
            rules={[
              { required: true, message: '请再次输入新密码' },
              ({ getFieldValue }) => ({
                validator(_, value) {
                  if (!value || getFieldValue('new_password') === value) {
                    return Promise.resolve();
                  }
                  return Promise.reject(new Error('两次输入的新密码不一致'));
                },
              }),
            ]}
          >
            <Input.Password placeholder="再输一次新密码" autoComplete="new-password" />
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
};

export default BasicLayout;
