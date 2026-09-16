import React, { useEffect, useMemo, useState } from 'react';
import {
  Button,
  Empty,
  Modal,
  Spin,
  Table,
  Tag,
  Tooltip,
  message,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { PageContainer } from '@ant-design/pro-components';
import {
  getSyncStatus,
  listDepartments,
  triggerFullSync,
} from '@/platform/services/dingtalk-sync';
import { buildDepartmentTree, type DepartmentNode } from './tree';

const DepartmentListPage: React.FC = () => {
  const [data, setData] = useState<API.Department[]>([]);
  const [loading, setLoading] = useState(false);
  const [running, setRunning] = useState(false);
  const [lastSyncAt, setLastSyncAt] = useState<string | null>(null);
  const [lastStatus, setLastStatus] = useState<string | undefined>();

  const reload = async () => {
    setLoading(true);
    try {
      const [d, s] = await Promise.all([listDepartments({ include_inactive: true }), getSyncStatus()]);
      setData(d.list || []);
      setRunning(s.is_running);
      setLastSyncAt(s.last_sync_at || null);
      setLastStatus(s.last_sync_status);
    } catch (e: any) {
      message.error(e?.message ?? '加载失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    reload();
  }, []);

  // 直接用 buildDepartmentTree 的输出作为 dataSource：
  // antd Table 的 expandable + childrenColumnName 即可渲染为真正的树状可折叠表格。
  const tree = useMemo(() => buildDepartmentTree(data), [data]);

  const handleTrigger = () => {
    Modal.confirm({
      title: '确认同步部门管理？',
      content: '将从钉钉拉取最新部门与用户，耗时可能较长；同步进行中将无法再次触发。',
      okText: '开始同步',
      cancelText: '取消',
      onOk: async () => {
        try {
          await triggerFullSync();
          message.success('同步任务已提交，正在后台执行');
          // 轮询状态
          const timer = setInterval(async () => {
            try {
              const s = await getSyncStatus();
              setRunning(s.is_running);
              setLastSyncAt(s.last_sync_at || null);
              setLastStatus(s.last_sync_status);
              if (!s.is_running) {
                clearInterval(timer);
                reload();
              }
            } catch {
              clearInterval(timer);
            }
          }, 3000);
        } catch (e: any) {
          if (e?.code === 40900) {
            message.error('同步任务正在运行中');
          } else {
            message.error(e?.message ?? '触发失败');
          }
        }
      },
    });
  };

  const columns: ColumnsType<DepartmentNode> = [
    {
      title: '名称',
      dataIndex: 'name',
      key: 'name',
      render: (_, r) => (
        <span style={{ color: r.status === 1 ? undefined : '#999' }}>
          {r.name}
          {r.status !== 1 && (
            <Tag color="default" style={{ marginLeft: 8 }}>
              停用
            </Tag>
          )}
        </span>
      ),
    },
    {
      title: '钉钉部门 ID',
      dataIndex: 'ding_dept_id',
      key: 'ding_dept_id',
      width: 160,
    },
    {
      title: '层级',
      dataIndex: 'level',
      key: 'level',
      width: 90,
    },
    {
      title: '排序',
      dataIndex: 'order_num',
      key: 'order_num',
      width: 90,
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 110,
      render: (status: number) =>
        status === 1 ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>,
    },
  ];

  return (
    <PageContainer
      header={{
        title: '部门管理',
        subTitle: running ? (
          <span><Spin size="small" /> 同步中…</span>
        ) : lastSyncAt ? (
          <Tooltip title={lastStatus || ''}>
            最后同步：{new Date(lastSyncAt).toLocaleString('zh-CN')}（{lastStatus || '-'}）
          </Tooltip>
        ) : (
          '尚未同步'
        ),
      }}
    >
      <div style={{ marginBottom: 12 }}>
        <Button type="primary" onClick={handleTrigger} loading={running} disabled={running}>
          同步部门管理
        </Button>
        <Button style={{ marginLeft: 8 }} onClick={reload} loading={loading}>
          刷新
        </Button>
      </div>
      {/* 树状可折叠表格：dataSource 直接传树形结构，由 antd Table 的 expandable 渲染缩进 + 展开/收起箭头。 */}
      <Table<DepartmentNode>
        rowKey="id"
        columns={columns}
        dataSource={tree}
        loading={loading}
        size="middle"
        bordered
        pagination={false}
        locale={{
          emptyText: (
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description="暂无数据，请先执行同步"
            />
          ),
        }}
        expandable={{
          // 树状折叠：childrenColumnName 指定子树字段；默认全展开。
          childrenColumnName: 'children',
          defaultExpandAllRows: true,
          indentSize: 24,
        }}
      />
    </PageContainer>
  );
};

export default DepartmentListPage;
