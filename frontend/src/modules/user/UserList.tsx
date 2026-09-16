import React, { useEffect, useRef, useState } from 'react';
import {
  Avatar,
  Button,
  Modal,
  Popconfirm,
  Select,
  Switch,
  Tag,
  Tooltip,
  message,
} from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns, ProFormInstance } from '@ant-design/pro-components';
import {
  changeUserPhone,
  changeUserStatus,
  createUser,
  deleteUser,
  getUser,
  listUsers,
  resetPassword,
  syncUserDing,
  updateUser,
} from '@/platform/services/user';
import { triggerFullSync, listDepartments } from '@/platform/services/dingtalk-sync';
import type { CreateUserBody, UpdateUserBody } from '@/platform/services/user';
import UserFormModal from './UserFormModal';
import ResetPasswordModal from './ResetPasswordModal';
import ChangePhoneModal from './ChangePhoneModal';

/**
 * 把扁平部门列表按 parent_id 拼成树，再拍平成「带缩进前缀」的平铺数组，
 * 供 antd Select 直接渲染：父→子层级一目了然，又不依赖跨模块 tree 工具。
 */
function buildDeptOptions(list: API.Department[]): { value: string; label: string }[] {
  // Department.id 是 string（雪花 ID ,string 序列化），内部 Map 用 string 做 key。
  // 输出 value 也用 string，直接透传给后端 ListUsersReq.DeptID *string，
  // 整条链路不经过 JS number，雪花 ID 无精度损失。
  const byId = new Map<string, API.Department & { children?: API.Department[] }>();
  list.forEach((d) => byId.set(String(d.id), { ...d, children: [] }));
  const roots: (API.Department & { children?: API.Department[] })[] = [];
  byId.forEach((n) => {
    if (n.parent_id == null || n.parent_id === '' || !byId.has(String(n.parent_id))) {
      roots.push(n);
      return;
    }
    byId.get(String(n.parent_id))!.children!.push(n);
  });
  const sortRec = (arr: (API.Department & { children?: API.Department[] })[]) => {
    arr.sort((a, b) => a.order_num - b.order_num || a.name.localeCompare(b.name, 'zh-Hans-CN'));
    arr.forEach((n) => n.children && sortRec(n.children));
  };
  sortRec(roots);
  const out: { value: string; label: string }[] = [];
  const walk = (
    arr: (API.Department & { children?: API.Department[] })[],
    depth: number,
  ) => {
    arr.forEach((n) => {
      // 缩进用两个全角空格 + 短横线，视觉上清晰且对齐稳定。
      out.push({ value: String(n.id), label: `${'　'.repeat(Math.max(0, depth - 1))}${depth > 1 ? '└ ' : ''}${n.name}` });
      if (n.children && n.children.length) walk(n.children, depth + 1);
    });
  };
  walk(roots, 1);
  return out;
}

const UserList: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const formRef = useRef<ProFormInstance>();
  // 搜索框输入防抖定时器句柄（search.form.onValuesChange 内部使用）
  const searchDebounceRef = useRef<number | null>(null);
  // 部门下拉选项：进入页面时一次性拉取，平铺 + 缩进展示。
  const [deptOptions, setDeptOptions] = useState<{ value: string; label: string }[]>([]);
  const [deptLoading, setDeptLoading] = useState(false);
  const [formOpen, setFormOpen] = useState(false);
  const [formMode, setFormMode] = useState<'create' | 'edit'>('create');
  const [editing, setEditing] = useState<API.UserListItem | null>(null);
  const [resetOpen, setResetOpen] = useState(false);
  const [resetTarget, setResetTarget] = useState<API.UserListItem | null>(null);
  const [phoneOpen, setPhoneOpen] = useState(false);
  const [phoneTarget, setPhoneTarget] = useState<API.UserListItem | null>(null);

  const reload = () => actionRef.current?.reload();

  // 进入页面时拉取部门列表（含停用），构建搜索下拉选项。
  useEffect(() => {
    let cancelled = false;
    (async () => {
      setDeptLoading(true);
      try {
        const resp = await listDepartments({ include_inactive: true });
        if (!cancelled) {
          setDeptOptions(buildDeptOptions(resp.list || []));
        }
      } catch (e: any) {
        if (!cancelled) message.error(e?.message ?? '加载部门失败');
      } finally {
        if (!cancelled) setDeptLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const handleCreate = async (v: CreateUserBody) => {
    await createUser(v);
    message.success('创建成功');
    setFormOpen(false);
    reload();
  };

  const handleUpdate = async (v: UpdateUserBody) => {
    if (!editing) return;
    await updateUser(editing.id, v);
    message.success('更新成功');
    setFormOpen(false);
    setEditing(null);
    reload();
  };

  const handleDelete = async (id: string | number) => {
    await deleteUser(id);
    message.success('删除成功');
    reload();
  };

  const handleToggleStatus = async (id: string | number, status: 0 | 1) => {
    await changeUserStatus(id, status);
    message.success(status === 1 ? '已启用' : '已禁用');
    reload();
  };

  const handleReset = async (newPwd: string) => {
    if (!resetTarget) return;
    await resetPassword(resetTarget.id, newPwd);
    message.success('密码已重置');
    setResetOpen(false);
    setResetTarget(null);
  };

  const handleChangePhone = async (phone: string) => {
    if (!phoneTarget) return;
    const res = await changeUserPhone(phoneTarget.id, phone);
    message.success(res.bound ? `已修改并绑定钉钉：${res.ding_id ?? ''}` : '已修改（未找到钉钉账号）');
    setPhoneOpen(false);
    setPhoneTarget(null);
    reload();
  };

  const handleSyncDing = async (id: string | number) => {
    try {
      const res = await syncUserDing(id);
      if (res.bound) {
        message.success(`已绑定钉钉：${res.ding_id ?? ''}`);
      } else {
        message.warning('钉钉未找到对应用户，已清空钉钉绑定');
      }
      reload();
    } catch (e: any) {
      message.error(e?.message ?? '同步失败');
    }
  };

  const handleSyncOrg = () => {
    Modal.confirm({
      title: '确认同步组织架构？',
      content: '将从钉钉拉取最新部门与用户，耗时可能较长；同步进行中将无法再次触发。',
      okText: '开始同步',
      cancelText: '取消',
      onOk: async () => {
        const hide = message.loading('已提交同步任务…', 0);
        try {
          await triggerFullSync();
          message.success('同步任务已提交');
          reload();
        } catch (e: any) {
          if (e?.code === 40900 || e?.data?.code === 40900) {
            message.error('同步任务正在运行中');
          } else {
            message.error(e?.message ?? '同步失败');
          }
        } finally {
          hide();
        }
      },
    });
  };

  const openEdit = async (r: API.UserListItem) => {
    try {
      const detail = await getUser(r.id);
      setEditing({
        ...r,
        email: detail.email,
        phone: detail.phone,
        real_name: detail.real_name,
      });
      setFormMode('edit');
      setFormOpen(true);
    } catch (e: any) {
      message.error(e?.message ?? '加载失败');
    }
  };

  const columns: ProColumns<API.UserListItem>[] = [
    {
      title: 'ID',
      dataIndex: 'id',
      width: 80,
      hideInSearch: true, // 不作为搜索字段
    },
    {
      title: '用户名',
      dataIndex: 'username',
      width: 140,
      hideInSearch: true, // 不作为搜索字段
    },
    {
      title: '用户',
      // 不展示在表格里（hideInTable: true），仅作为搜索项存在。
      // 用 formItemProps.name 显式声明 form 字段名为 keyword，
      // 避免 dataIndex: 'keyword' 触发 ProTable 内部按 record 字段取值时的
      // "Cannot set properties of undefined (setting 'name')" 错。
      hideInTable: true,
      formItemProps: { name: 'keyword' },
      fieldProps: { placeholder: '姓名 / 手机号 / 用户名', allowClear: true },
    },
    {
      title: '姓名',
      dataIndex: 'real_name',
      width: 200,
      hideInSearch: true, // 搜索用上面的「用户」字段
      render: (_, r) => {
        const display = r.real_name || r.username;
        return (
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
            {r.avatar ? (
              <img
                src={r.avatar}
                alt="avatar"
                style={{ width: 28, height: 28, borderRadius: '50%', objectFit: 'cover' }}
              />
            ) : (
              <Avatar size={28} style={{ background: '#87d068' }}>
                {display.charAt(0).toUpperCase()}
              </Avatar>
            )}
            <span>{display}</span>
          </span>
        );
      },
    },
    { title: '手机号', dataIndex: 'phone', width: 140, hideInSearch: true },
    {
      title: '邮箱',
      dataIndex: 'email',
      width: 180,
      hideInSearch: true,
    },
    {
      // 所属部门：一个人可能属于多个部门，渲染为多个 Tag。
      title: '所属部门',
      dataIndex: 'departments',
      width: 220,
      hideInSearch: true,
      render: (_, r) => {
        const deps = r.departments ?? [];
        if (deps.length === 0) return <span style={{ color: '#bbb' }}>-</span>;
        return (
          <span style={{ display: 'inline-flex', flexWrap: 'wrap', gap: 4 }}>
            {deps.map((d) => (
              <Tag key={d.id} color="cyan">
                {d.name}
              </Tag>
            ))}
          </span>
        );
      },
    },
    {
      title: '角色',
      dataIndex: 'role',
      width: 100,
      valueType: 'select',
      valueEnum: {
        admin: { text: '管理员', status: 'Error' },
        user: { text: '普通用户', status: 'Processing' },
        guest: { text: '游客', status: 'Default' },
      },
      render: (_, r) => (
        <Tag color={r.role === 'admin' ? 'geekblue' : r.role === 'guest' ? 'default' : 'blue'}>
          {r.role}
        </Tag>
      ),
    },
    {
      title: '钉钉绑定',
      dataIndex: 'ding_id',
      width: 160,
      render: (_, r) =>
        r.ding_id ? <Tag color="green">{r.ding_id}</Tag> : <Tag>未绑定</Tag>,
      hideInSearch: true,
    },
    {
      // 部门筛选（仅搜索项，不在表格中展示）。
      // 用 formItemProps.name 显式声明为 dept_id，避免按 dataIndex:'dept_id' 去 record 取值报错。
      title: '部门',
      dataIndex: 'dept_id',
      hideInTable: true,
      formItemProps: { name: 'dept_id' },
      valueType: 'select',
      fieldProps: {
        allowClear: true,
        placeholder: deptLoading ? '加载部门中…' : '选择部门（含子部门）',
        disabled: deptLoading,
        options: deptOptions,
        // 选项过多时支持搜索过滤
        showSearch: true,
        optionFilterProp: 'label',
      },
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 90,
      valueType: 'select',
      valueEnum: {
        1: { text: '启用', status: 'Success' },
        0: { text: '禁用', status: 'Error' },
      },
      render: (_, r) => (
        <Switch
          checked={r.status === 1}
          checkedChildren="启用"
          unCheckedChildren="禁用"
          onChange={(v) => handleToggleStatus(r.id, v ? 1 : 0 as 0 | 1)}
        />
      ),
    },
    {
      title: '创建时间',
      dataIndex: 'created_at',
      valueType: 'dateTime',
      width: 160,
      hideInSearch: true,
    },
    {
      title: '操作',
      valueType: 'option',
      width: 280,
      fixed: 'right',
      render: (_, r) => [
        <a key="edit" onClick={() => openEdit(r)}>编辑</a>,
        <a
          key="phone"
          onClick={() => {
            setPhoneTarget(r);
            setPhoneOpen(true);
          }}
        >
          改手机号
        </a>,
        <a
          key="reset"
          onClick={() => {
            setResetTarget(r);
            setResetOpen(true);
          }}
        >
          重置密码
        </a>,
        <Tooltip title="按当前手机号回查钉钉" key="sync">
          <a onClick={() => handleSyncDing(r.id)}>同步钉钉</a>
        </Tooltip>,
        <Popconfirm
          key="del"
          title={`确认删除 ${r.username} ？`}
          okText="确定"
          cancelText="取消"
          onConfirm={() => handleDelete(r.id)}
        >
          <a style={{ color: '#ff4d4f' }}>删除</a>
        </Popconfirm>,
      ],
    },
  ];

  return (
    <PageContainer header={{ title: '用户管理' }}>
      <ProTable<API.UserListItem>
        actionRef={actionRef}
        formRef={formRef}
        rowKey="id"
        columns={columns}
        search={{
          labelWidth: 'auto',
          defaultCollapsed: false, // 默认展开搜索项
          // 关键：onValuesChange 是 antd FormProps 继承的回调，必须放在 search 顶层
          // （不能放在 search.form —— 那个字段期望是 FormInstance 实例）。
          onValuesChange: (_changed, allValues) => {
            // 1) 角色 / 状态 / 部门 是下拉框，值变化需要立即刷新（不走防抖），否则会感觉「点了不响应」。
            // 2) 其他字段（主要是 keyword 文本输入）走 500ms 防抖，避免每个字符都触发请求。
            const isInstantField =
              'role' in allValues || 'status' in allValues || 'dept_id' in allValues;
            if (isInstantField) {
              if (searchDebounceRef.current) {
                clearTimeout(searchDebounceRef.current);
                searchDebounceRef.current = null;
              }
              formRef.current?.submit();
              return;
            }
            if (searchDebounceRef.current) {
              clearTimeout(searchDebounceRef.current);
            }
            searchDebounceRef.current = window.setTimeout(() => {
              formRef.current?.submit();
            }, 500);
          },
        }}
        request={async (params) => {
          const { current, pageSize, keyword, status, role, dept_id } = params as any;
          // ProTable valueType:'select' + valueEnum 的 key 会被 antd 当作 string，
          // 因此表单里 status 可能是 string('0'/'1') 而非 number；这里两种形态都放行，
          // 并把数字字符串归一为 number，避免后端 *int 永远收不到过滤值。
          let statusParam: 0 | 1 | undefined;
          if (status === 0 || status === '0') statusParam = 0;
          else if (status === 1 || status === '1') statusParam = 1;
          // dept_id 走 string 路径透传，避免雪花 ID 在 JS number 精度截断。
          // ProTable 表单值可能为 string 或 number，统一转 string。
          let deptIdParam: string | undefined;
          if (typeof dept_id === 'string' && dept_id !== '') {
            deptIdParam = dept_id;
          } else if (typeof dept_id === 'number' && !Number.isNaN(dept_id)) {
            deptIdParam = String(dept_id);
          }
          const resp = await listUsers({
            keyword,
            status: statusParam,
            role,
            dept_id: deptIdParam,
            page: current ?? 1,
            page_size: pageSize ?? 10,
          });
          return { data: resp.list, total: resp.total, success: true };
        }}
        pagination={{
          showSizeChanger: true,
          // 不写死 pageSize：让 ProTable 完全由内部 params 驱动，
          // 避免 prop 写死的 pageSize:10 与用户改的 pageSize 不一致导致请求用旧值。
          showQuickJumper: true,
        }}
        toolBarRender={() => [
          <Button key="sync-org" onClick={handleSyncOrg}>
            同步组织架构
          </Button>,
          <Button
            key="add"
            type="primary"
            onClick={() => {
              setFormMode('create');
              setEditing(null);
              setFormOpen(true);
            }}
          >
            新建用户
          </Button>,
        ]}
      />

      <UserFormModal
        open={formOpen}
        mode={formMode}
        initial={editing ?? undefined}
        onCancel={() => {
          setFormOpen(false);
          setEditing(null);
        }}
        onSubmit={
          formMode === 'create'
            ? (handleCreate as (v: CreateUserBody | UpdateUserBody) => Promise<void>)
            : (handleUpdate as (v: CreateUserBody | UpdateUserBody) => Promise<void>)
        }
      />
      <ResetPasswordModal
        open={resetOpen}
        username={resetTarget?.username}
        onCancel={() => {
          setResetOpen(false);
          setResetTarget(null);
        }}
        onSubmit={handleReset}
      />
      <ChangePhoneModal
        open={phoneOpen}
        username={phoneTarget?.username}
        oldPhone={phoneTarget?.phone}
        onCancel={() => {
          setPhoneOpen(false);
          setPhoneTarget(null);
        }}
        onSubmit={handleChangePhone}
      />
    </PageContainer>
  );
};

export default UserList;