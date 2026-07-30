import React, { useRef } from 'react';
import { Tag, Tooltip } from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { listSyncLogs } from '@/platform/services/dingtalk-sync';

const statusColor: Record<string, string> = {
  running: 'processing',
  success: 'success',
  failed: 'error',
};

const syncTypeLabel: Record<string, string> = {
  department: '部门',
  user: '用户',
  full: '完整',
};

const SyncLogListPage: React.FC = () => {
  const actionRef = useRef<ActionType>();

  const columns: ProColumns<API.SyncLog>[] = [
    { title: 'ID', dataIndex: 'id', width: 80 },
    {
      title: '同步类型',
      dataIndex: 'sync_type',
      width: 100,
      valueEnum: {
        department: { text: '部门' },
        user: { text: '用户' },
        full: { text: '完整' },
      },
      render: (_, r) => <Tag>{syncTypeLabel[r.sync_type] || r.sync_type}</Tag>,
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: {
        running: { text: '运行中', status: 'Processing' },
        success: { text: '成功', status: 'Success' },
        failed: { text: '失败', status: 'Error' },
      },
      render: (_, r) => <Tag color={statusColor[r.status] || 'default'}>{r.status}</Tag>,
    },
    {
      title: '部门（总数 / 成功 / 失败）',
      width: 220,
      hideInSearch: true,
      render: (_, r) => (
        <span>
          {r.total_departments} / <span style={{ color: '#52c41a' }}>{r.synced_departments}</span> /{' '}
          <span style={{ color: r.failed_departments > 0 ? '#ff4d4f' : undefined }}>
            {r.failed_departments}
          </span>
        </span>
      ),
    },
    {
      title: '用户（总数 / 成功 / 失败 / 离职）',
      width: 260,
      hideInSearch: true,
      render: (_, r) => (
        <span>
          {r.total_users} / <span style={{ color: '#52c41a' }}>{r.synced_users}</span> /{' '}
          <span style={{ color: r.failed_users > 0 ? '#ff4d4f' : undefined }}>
            {r.failed_users}
          </span>{' '}
          /{' '}
          <span style={{ color: r.deactivated_users > 0 ? '#fa8c16' : undefined }}>
            {r.deactivated_users}
          </span>
        </span>
      ),
    },
    {
      title: '错误信息',
      dataIndex: 'error_message',
      ellipsis: true,
      width: 240,
      hideInSearch: true,
      render: (_, r) =>
        r.error_message ? (
          <Tooltip title={r.error_message}>
            <span style={{ color: '#ff4d4f' }}>{r.error_message}</span>
          </Tooltip>
        ) : (
          '-'
        ),
    },
    {
      title: '开始时间',
      dataIndex: 'start_at',
      valueType: 'dateTime',
      width: 170,
      hideInSearch: true,
    },
    {
      title: '结束时间',
      dataIndex: 'end_at',
      valueType: 'dateTime',
      width: 170,
      hideInSearch: true,
    },
    {
      title: '耗时（秒）',
      dataIndex: 'duration_seconds',
      width: 110,
      hideInSearch: true,
      render: (_, r) => (r.duration_seconds != null ? `${r.duration_seconds}s` : '-'),
    },
  ];

  return (
    <PageContainer header={{ title: '同步日志' }}>
      <ProTable<API.SyncLog>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={{
          labelWidth: 'auto',
          defaultCollapsed: false,
        }}
        request={async (params) => {
          const { current, pageSize, sync_type, status } = params as any;
          const resp = await listSyncLogs({
            sync_type,
            status,
            page: current ?? 1,
            page_size: pageSize ?? 20,
          });
          return { data: resp.list, total: resp.total, success: true };
        }}
        pagination={{ pageSize: 20, showSizeChanger: true }}
      />
    </PageContainer>
  );
};

export default SyncLogListPage;
