import React, { useEffect, useState } from 'react';
import {
  Button,
  Empty,
  Input,
  message,
  Pagination,
  Popconfirm,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { PageContainer } from '@ant-design/pro-components';
import { history } from '@umijs/max';
import type { FaultType } from './types';
import {
  deleteFaultDisposal,
  duplicateFaultDisposal,
  getFaultDisposal,
  listFaultDisposals,
  publishFaultDisposal,
  resolveYamlText,
  type FaultDisposalListItem,
  type FaultDisposalStatus,
  type ListFaultDisposalsResult,
} from './service';

/**
 * 故障处置配置（列表页）
 *
 * 信息架构：
 *   菜单「故障处置」 → 本列表页（/fault-disposal）
 *     ├─ 新增 → /fault-disposal/new（编辑器，空白模板）
 *     └─ 编辑 → /fault-disposal/:id（编辑器，按 id 回显）
 *
 * 编辑器之所以是独立路由页而非弹窗：画布内含 position:fixed 浮层
 * （MonitorFlowPopover z-index 40 / fault-library-modal z-index 80）与 Ctrl+滚轮缩放，
 * 与 antd Modal / Drawer 的 z-index（1000）和 body 滚动结构性冲突；且画布高度按
 * calc(100vh - 118px) 设计，弹窗内需整套重算。详见 FaultDisposalConfig.tsx 头注释。
 *
 * 数据来源：service.ts（当前为 localStorage 实现，表结构对齐
 * migrations/015_fault_disposal_init.sql；后端 /api/v1/fault-disposal/* 就绪后替换实现即可）。
 */

const STATUS_OPTIONS: { value: FaultDisposalStatus | 'ALL'; label: string }[] = [
  { value: 'ALL', label: '全部状态' },
  { value: 'PUBLISHED', label: '已发布' },
  { value: 'DRAFT', label: '草稿' },
  { value: 'DISABLED', label: '已停用' },
];

const STATUS_TAG: Record<FaultDisposalStatus, { color: string; text: string }> = {
  PUBLISHED: { color: 'green', text: '已发布' },
  DRAFT: { color: 'orange', text: '草稿' },
  DISABLED: { color: 'default', text: '已停用' },
};

const TYPE_OPTIONS: { value: FaultType | 'ALL'; label: string }[] = [
  { value: 'ALL', label: '全部类型' },
  { value: 'E', label: '紧急处置故障（E）' },
  { value: 'G', label: '一般处置故障（G）' },
];

function formatDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function downloadText(text: string, filename: string, mime: string): void {
  const blob = new Blob([text], { type: `${mime};charset=utf-8` });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

const StatCard: React.FC<{ label: string; value: number; color?: string }> = ({
  label,
  value,
  color,
}) => (
  <div
    style={{
      padding: '17px 18px',
      border: '1px solid #dfe5ee',
      borderRadius: 14,
      background: 'rgba(255,255,255,.9)',
      boxShadow: '0 8px 24px rgba(15,23,42,.05)',
    }}
  >
    <span style={{ color: '#667085', fontSize: 13 }}>{label}</span>
    <strong
      style={{
        display: 'block',
        marginTop: 8,
        fontSize: 27,
        lineHeight: 1,
        color: color ?? '#0f172a',
      }}
    >
      {value}
    </strong>
  </div>
);

const FaultDisposalListPage: React.FC = () => {
  const [keyword, setKeyword] = useState('');
  const [statusFilter, setStatusFilter] = useState<FaultDisposalStatus | 'ALL'>('ALL');
  const [typeFilter, setTypeFilter] = useState<FaultType | 'ALL'>('ALL');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);

  const [data, setData] = useState<ListFaultDisposalsResult>({
    list: [],
    total: 0,
    page: 1,
    page_size: 10,
    stats: { total: 0, published: 0, draft: 0 },
  });
  const [loading, setLoading] = useState(false);

  const reload = async (override?: { page?: number; page_size?: number }) => {
    setLoading(true);
    try {
      const result = await listFaultDisposals({
        keyword: keyword.trim() || undefined,
        status: statusFilter === 'ALL' ? undefined : statusFilter,
        faultType: typeFilter === 'ALL' ? undefined : typeFilter,
        page: override?.page ?? page,
        page_size: override?.page_size ?? pageSize,
      });
      setData(result);
    } catch (e: any) {
      message.error(e?.message ?? '加载故障处置流程列表失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, pageSize]);

  const onSearch = () => {
    setPage(1);
    void reload({ page: 1 });
  };

  const onResetFilter = () => {
    setKeyword('');
    setStatusFilter('ALL');
    setTypeFilter('ALL');
    setPage(1);
    setTimeout(() => void reload({ page: 1 }), 0);
  };

  const onDelete = async (record: FaultDisposalListItem) => {
    const ok = await deleteFaultDisposal(record.id);
    if (ok) {
      message.success('故障处置流程已删除');
      void reload();
    } else {
      message.error('删除失败：记录不存在');
    }
  };

  const onDuplicate = async (record: FaultDisposalListItem) => {
    try {
      const dup = await duplicateFaultDisposal(record.id);
      message.success(`已复制为草稿：${dup.faultNo} ${dup.faultName}`);
      void reload();
    } catch (e: any) {
      message.error(e?.message ?? '复制失败');
    }
  };

  const onPublish = async (record: FaultDisposalListItem) => {
    try {
      await publishFaultDisposal(record.id);
      message.success('已发布');
      void reload();
    } catch (e: any) {
      message.error(e?.message ?? '发布失败');
    }
  };

  const onDownloadYaml = async (record: FaultDisposalListItem) => {
    try {
      const detail = await getFaultDisposal(record.id);
      if (!detail) {
        message.error('记录不存在');
        return;
      }
      const safeName = `${detail.faultNo}_${detail.faultName}`.replace(/[\\/:*?"<>|]+/g, '_');
      downloadText(resolveYamlText(detail), `${safeName}_故障处置流程.yaml`, 'application/yaml');
      message.success('YAML 已下载');
    } catch (e: any) {
      message.error(e?.message ?? '下载失败');
    }
  };

  const columns: ColumnsType<FaultDisposalListItem> = [
    {
      title: '序号',
      key: 'index',
      width: 64,
      align: 'center',
      render: (_v, _r, index) => (page - 1) * pageSize + index + 1,
    },
    {
      title: '故障编号',
      dataIndex: 'faultNo',
      key: 'faultNo',
      width: 110,
      render: (v: string, r) => (
        <Tag color={r.faultType === 'E' ? 'red' : 'blue'} style={{ fontFamily: 'monospace' }}>
          {v}
        </Tag>
      ),
    },
    {
      title: '故障名称',
      dataIndex: 'faultName',
      key: 'faultName',
      width: 220,
      ellipsis: { showTitle: true },
      render: (v: string) => <span style={{ fontWeight: 600, fontSize: 14 }}>{v}</span>,
    },
    {
      title: '故障等级',
      dataIndex: 'faultLevel',
      key: 'faultLevel',
      width: 100,
      render: (v: string) => v || <span style={{ color: '#94a3b8' }}>—</span>,
    },
    {
      title: '责任分系统',
      dataIndex: 'subSystem',
      key: 'subSystem',
      width: 160,
      ellipsis: { showTitle: true },
      render: (v: string) => v || <span style={{ color: '#94a3b8' }}>—</span>,
    },
    {
      title: '目标卫星',
      dataIndex: 'satelliteCode',
      key: 'satelliteCode',
      width: 130,
      render: (v: string) =>
        v ? (
          <Tag color="geekblue">{v}</Tag>
        ) : (
          <span style={{ color: '#94a3b8' }}>- 未绑定 -</span>
        ),
    },
    {
      title: '流程规模',
      key: 'scale',
      width: 130,
      render: (_, r) => (
        <span style={{ fontSize: 13, color: '#475569' }}>
          判读 {r.judgeCount} · 指令 {r.commandCount}
        </span>
      ),
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 100,
      render: (s: FaultDisposalStatus) => (
        <Tag color={STATUS_TAG[s].color}>{STATUS_TAG[s].text}</Tag>
      ),
    },
    {
      title: '版本',
      dataIndex: 'revisionNo',
      key: 'revisionNo',
      width: 80,
      align: 'center',
      render: (v: number) => <span style={{ color: '#475569' }}>v{v}</span>,
    },
    {
      title: '更新时间',
      dataIndex: 'updatedAt',
      key: 'updatedAt',
      width: 170,
      render: (v: string) => formatDate(v),
    },
    {
      title: '操作',
      key: 'actions',
      width: 260,
      render: (_, r) => (
        <Space size={4} wrap>
          <Button size="small" type="link" onClick={() => history.push(`/fault-disposal/${r.id}`)}>
            编辑
          </Button>
          <Button size="small" type="link" onClick={() => void onDuplicate(r)}>
            复制
          </Button>
          {r.status === 'DRAFT' && (
            <Button size="small" type="link" onClick={() => void onPublish(r)}>
              发布
            </Button>
          )}
          <Tooltip
            title={r.status === 'PUBLISHED' ? '下载已发布的 YAML' : '按当前配置实时生成 YAML'}
          >
            <Button size="small" type="link" onClick={() => void onDownloadYaml(r)}>
              下载 YAML
            </Button>
          </Tooltip>
          <Popconfirm
            title={`确认删除「${r.faultNo} ${r.faultName}」？该操作不可恢复。`}
            okText="删除"
            okType="danger"
            cancelText="取消"
            onConfirm={() => void onDelete(r)}
          >
            <Button size="small" type="link" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <PageContainer
      header={{
        title: '故障处置配置',
        subTitle:
          '集中维护卫星故障处置预案：新增或编辑后进入流程画布，配置判读分支与处置指令，并生成下发用 YAML。',
      }}
      extra={[
        <Button key="create" type="primary" onClick={() => history.push('/fault-disposal/new')}>
          ＋ 新增故障处置流程
        </Button>,
      ]}
    >
      {/* 顶部统计卡片 */}
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
          gap: 14,
          marginBottom: 18,
        }}
      >
        <StatCard label="流程总数" value={data.stats.total} />
        <StatCard label="已发布" value={data.stats.published} color="#15803d" />
        <StatCard label="草稿" value={data.stats.draft} color="#b54708" />
      </div>

      {/* 筛选条 */}
      <div
        style={{
          background: '#fff',
          border: '1px solid #dfe5ee',
          borderRadius: 16,
          boxShadow: '0 12px 32px rgba(15, 23, 42, .08)',
          padding: 18,
        }}
      >
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'minmax(260px, 1fr) 180px 200px auto',
            gap: 10,
            alignItems: 'center',
          }}
        >
          <Input
            allowClear
            placeholder="搜索故障编号、故障名称或责任分系统"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onPressEnter={onSearch}
          />
          <Select value={statusFilter} onChange={setStatusFilter} options={STATUS_OPTIONS} />
          <Select value={typeFilter} onChange={setTypeFilter} options={TYPE_OPTIONS} />
          <Space>
            <Button type="primary" onClick={onSearch}>
              查询
            </Button>
            <Button onClick={onResetFilter}>重置筛选</Button>
          </Space>
        </div>
        <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginTop: 10 }}>
          共 {data.stats.total} 条流程；当前筛选命中 {data.total} 条
        </Typography.Text>
      </div>

      {/* 表格 + 分页 */}
      <div
        style={{
          background: '#fff',
          border: '1px solid #dfe5ee',
          borderRadius: 16,
          boxShadow: '0 12px 32px rgba(15, 23, 42, .08)',
          padding: 18,
          marginTop: 18,
        }}
      >
        {data.list.length === 0 && !loading ? (
          <Empty
            description={
              keyword || statusFilter !== 'ALL' || typeFilter !== 'ALL'
                ? '没有找到匹配的故障处置流程'
                : '还没有任何故障处置流程，点击「新增故障处置流程」开始创建'
            }
          />
        ) : (
          <Table<FaultDisposalListItem>
            rowKey="id"
            dataSource={data.list}
            columns={columns}
            loading={loading}
            pagination={false}
            size="middle"
            scroll={{ x: 1620 }}
          />
        )}

        <div style={{ marginTop: 14, display: 'flex', justifyContent: 'flex-end' }}>
          <Pagination
            current={page}
            pageSize={pageSize}
            total={data.total}
            showSizeChanger
            showQuickJumper
            showTotal={(t) => `共 ${t} 条`}
            pageSizeOptions={['10', '20', '50']}
            onChange={(p, ps) => {
              setPage(p);
              setPageSize(ps);
            }}
          />
        </div>
      </div>
    </PageContainer>
  );
};

export default FaultDisposalListPage;
