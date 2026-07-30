import React, { useRef, useState } from 'react';
import {
  Button,
  Modal,
  Popconfirm,
  Switch,
  Tag,
  Tooltip,
  message,
} from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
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
import { triggerFullSync } from '@/platform/services/dingtalk-sync';
import type { CreateUserBody, UpdateUserBody } from '@/platform/services/user';
import UserFormModal from './UserFormModal';
import ResetPasswordModal from './ResetPasswordModal';
import ChangePhoneModal from './ChangePhoneModal';

const UserList: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [formOpen, setFormOpen] = useState(false);
  const [formMode, setFormMode] = useState<'create' | 'edit'>('create');
  const [editing, setEditing] = useState<API.UserListItem | null>(null);
  const [resetOpen, setResetOpen] = useState(false);
  const [resetTarget, setResetTarget] = useState<API.UserListItem | null>(null);
  const [phoneOpen, setPhoneOpen] = useState(false);
  const [phoneTarget, setPhoneTarget] = useState<API.UserListItem | null>(null);

  const reload = () => actionRef.current?.reload();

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

  const handleDelete = async (id: number) => {
    await deleteUser(id);
    message.success('删除成功');
    reload();
  };

  const handleToggleStatus = async (id: number, status: 0 | 1) => {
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

  const handleSyncDing = async (id: number) => {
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
    { title: 'ID', dataIndex: 'id', width: 80 },
    { title: '用户名', dataIndex: 'username', width: 160 },
    { title: '姓名', dataIndex: 'real_name', width: 120 },
    { title: '手机号', dataIndex: 'phone', width: 140 },
    { title: '邮箱', dataIndex: 'email', width: 180, hideInSearch: true },
    {
      title: '角色',
      dataIndex: 'role',
      width: 100,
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
      title: '状态',
      dataIndex: 'status',
      width: 90,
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
        rowKey="id"
        columns={columns}
        search={{
          labelWidth: 'auto',
          defaultCollapsed: false,
        }}
        request={async (params) => {
          const { current, pageSize, keyword, status, role } = params as any;
          const resp = await listUsers({
            keyword,
            status: typeof status === 'number' ? status : undefined,
            role,
            page: current ?? 1,
            page_size: pageSize ?? 10,
          });
          return { data: resp.list, total: resp.total, success: true };
        }}
        pagination={{ pageSize: 10, showSizeChanger: true }}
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