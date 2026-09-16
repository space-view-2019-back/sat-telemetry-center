import React, { useRef } from 'react';
import { Tag, Tooltip } from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { listLoginLogs } from '@/platform/services/auth';
import type { LoginLogItem, ListLoginLogsParams } from '@/platform/services/auth';

/**
 * 系统管理 -> 用户日志
 *
 * 数据源：login_logs 表。仅 admin 可访问（路由 + 后端 RequireRole 双层校验）。
 */
const LoginLogList: React.FC = () => {
  const actionRef = useRef<ActionType>();

  const columns: ProColumns<LoginLogItem>[] = [
    {
      title: '登录时间',
      dataIndex: 'login_at',
      valueType: 'dateTime',
      width: 180,
    },
    {
      title: '用户名',
      dataIndex: 'username',
      width: 160,
    },
    {
      title: '登录方式',
      dataIndex: 'login_type',
      width: 110,
      valueEnum: {
        password: { text: '账号密码', status: 'Processing' },
        dingtalk: { text: '钉钉', status: 'Success' },
        guest: { text: '游客', status: 'Default' },
      },
      render: (_, r) => {
        const map: Record<string, { color: string; text: string }> = {
          password: { color: 'geekblue', text: '账号密码' },
          dingtalk: { color: 'green', text: '钉钉' },
          guest: { color: 'default', text: '游客' },
        };
        const v = map[r.login_type] ?? { color: 'default', text: r.login_type };
        return <Tag color={v.color}>{v.text}</Tag>;
      },
    },
    {
      title: '结果',
      dataIndex: 'status',
      width: 90,
      valueEnum: {
        1: { text: '成功', status: 'Success' },
        0: { text: '失败', status: 'Error' },
      },
      render: (_, r) => (
        <Tag color={r.status === 1 ? 'green' : 'red'}>
          {r.status === 1 ? '成功' : '失败'}
        </Tag>
      ),
    },
    {
      title: '失败原因',
      dataIndex: 'fail_reason',
      width: 200,
      hideInSearch: true,
      render: (_, r) =>
        r.fail_reason ? (
          <span style={{ color: '#999' }}>{r.fail_reason}</span>
        ) : (
          <span style={{ color: '#ccc' }}>-</span>
        ),
    },
    {
      title: 'IP',
      dataIndex: 'ip',
      width: 140,
    },
    {
      title: 'User-Agent',
      dataIndex: 'user_agent',
      hideInSearch: true,
      ellipsis: true,
      render: (_, r) =>
        r.user_agent ? (
          <Tooltip title={r.user_agent}>
            <span style={{ color: '#999' }}>{r.user_agent}</span>
          </Tooltip>
        ) : (
          <span style={{ color: '#ccc' }}>-</span>
        ),
    },
  ];

  return (
    <PageContainer header={{ title: '用户日志' }}>
      <ProTable<LoginLogItem>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={{
          labelWidth: 'auto',
          defaultCollapsed: false,
        }}
        // 时间区间：仅用起止日期搜索 login_at
        request={async (params) => {
          const { current, pageSize, username, login_type, status, login_at } = params as any;
          // ProTable 的 dateTimeRange 形如 ['2026-07-01 00:00:00', '2026-07-31 23:59:59']
          const range = Array.isArray(login_at) ? login_at : null;
          const req: ListLoginLogsParams = {
            username: username || undefined,
            login_type: login_type || undefined,
            status: typeof status === 'number' ? (status as 0 | 1) : undefined,
            from: range?.[0] || undefined,
            to: range?.[1] || undefined,
            page: current ?? 1,
            page_size: pageSize ?? 20,
          };
          const resp = await listLoginLogs(req);
          return { data: resp.list, total: resp.total, success: true };
        }}
        pagination={{ pageSize: 20, showSizeChanger: true }}
        options={{ reload: true, density: true, fullScreen: true }}
      />
    </PageContainer>
  );
};

export default LoginLogList;
