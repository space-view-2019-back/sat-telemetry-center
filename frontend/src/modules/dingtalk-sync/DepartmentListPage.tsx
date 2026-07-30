import React, { useEffect, useMemo, useState } from 'react';
import {
  Button,
  Modal,
  Spin,
  Tag,
  Tooltip,
  message,
} from 'antd';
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

  const tree = useMemo(() => buildDepartmentTree(data), [data]);

  const handleTrigger = () => {
    Modal.confirm({
      title: '确认同步组织架构？',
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

  const renderNode = (node: DepartmentNode): React.ReactNode => (
    <tr key={node.id}>
      <td>{node.id}</td>
      <td>
        <span style={{ paddingLeft: (node.level - 1) * 16 }}>{node.name}</span>
      </td>
      <td>{node.ding_dept_id}</td>
      <td>{node.level}</td>
      <td>{node.order_num}</td>
      <td>
        {node.status === 1 ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>}
      </td>
    </tr>
  );

  const flattenWithLevel = (nodes: DepartmentNode[], out: DepartmentNode[] = []): DepartmentNode[] => {
    nodes.forEach((n) => {
      out.push(n);
      if (n.children) flattenWithLevel(n.children, out);
    });
    return out;
  };

  const rows = flattenWithLevel(tree);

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
          同步组织架构
        </Button>
        <Button style={{ marginLeft: 8 }} onClick={reload} loading={loading}>
          刷新
        </Button>
      </div>
      <table style={{ width: '100%', borderCollapse: 'collapse' }} data-testid="dept-table">
        <thead>
          <tr style={{ background: '#fafafa', textAlign: 'left' }}>
            <th style={{ padding: 8, width: 80 }}>ID</th>
            <th style={{ padding: 8 }}>名称</th>
            <th style={{ padding: 8, width: 120 }}>钉钉部门 ID</th>
            <th style={{ padding: 8, width: 80 }}>层级</th>
            <th style={{ padding: 8, width: 80 }}>排序</th>
            <th style={{ padding: 8, width: 100 }}>状态</th>
          </tr>
        </thead>
        <tbody>
          {rows.length === 0 ? (
            <tr>
              <td colSpan={6} style={{ textAlign: 'center', padding: 24, color: '#999' }}>
                暂无数据，请先执行同步
              </td>
            </tr>
          ) : (
            rows.map(renderNode)
          )}
        </tbody>
      </table>
    </PageContainer>
  );
};

export default DepartmentListPage;
