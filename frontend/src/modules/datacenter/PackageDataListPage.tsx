import React, { useRef, useState } from 'react';
import { Button, Space, Tag, Tooltip, Typography, message } from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  listPackageData,
  type DiagnoseInfo,
  type PackageDataItem,
  type PackageDataListResp,
} from '@/platform/services/datacenter';
import MockIngestModal from './MockIngestModal';
import SearchBar, { type SearchParams } from './SearchBar';
import EmptyDiagnoseBar from './EmptyDiagnoseBar';
import { HexDetailDrawer } from './HexView';
import { formatBeijingTime } from './formatBeijing';
import {
  reloadAndResetPage,
  useAutoReloadPolling,
} from './tableHelpers';
import AutoRefreshBar from './AutoRefreshBar';

const PackageDataListPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [mockOpen, setMockOpen] = useState(false);
  const [hexOpen, setHexOpen] = useState(false);
  const [hexRecord, setHexRecord] = useState<PackageDataItem | null>(null);

  const [lastQuery, setLastQuery] = useState<SearchParams | null>(null);
  const [lastDiagnose, setLastDiagnose] = useState<DiagnoseInfo | null>(null);

  // 定时刷新控制
  const [autoRefresh, setAutoRefresh] = useState(false);
  const [refreshInterval, setRefreshInterval] = useState(3);
  const [countdown, setCountdown] = useState(0);
  const endTimeRef = useAutoReloadPolling({
    enabled: autoRefresh,
    intervalSec: refreshInterval,
    actionRef,
    setCountdown,
  });

  const reload = () => {
    setLastDiagnose(null);
    reloadAndResetPage(actionRef);
  };

  const columns: ProColumns<PackageDataItem>[] = [
    {
      title: '插入时间',
      dataIndex: 'insertTime',
      width: 180,
      hideInSearch: true,
      // 入库时间统一按北京时间展示（项目时区约定：UTC+8），
      // 不依赖 antd 的 dateTime valueType（其默认按浏览器时区格式化）。
      render: (_, r) => formatBeijingTime(r.insertTime),
    },
    {
      title: '卫星时间',
      dataIndex: 'satelliteTime',
      width: 180,
      hideInSearch: true,
      render: (_, r) => formatBeijingTime(r.satelliteTime),
    },
    {
      title: '类型',
      dataIndex: 'type',
      width: 100,
      hideInSearch: true,
      render: (_, r) => (
        <Tag color={r.type === 1 ? 'green' : 'orange'}>
          {r.type === 1 ? '实时' : '延时'}
        </Tag>
      ),
    },
    {
      title: '数据 (Hex)',
      dataIndex: 'data',
      width: 220,
      ellipsis: true,
      hideInSearch: true,
      render: (_, r) => (
        <Tooltip title="点击查看数据详情">
          <Typography.Text
            code
            style={{
              fontSize: 12,
              cursor: 'pointer',
              color: '#1677ff', // 主色调蓝：明确「可点击」
              textDecoration: 'underline',
              textDecorationStyle: 'dashed',
              textUnderlineOffset: 3,
            }}
            onClick={() => {
              setHexRecord(r);
              setHexOpen(true);
            }}
          >
            {r.data.slice(0, 40) + (r.data.length > 40 ? '…' : '')}
          </Typography.Text>
        </Tooltip>
      ),
    },
    {
      title: '目标子表',
      dataIndex: 'targetTable',
      width: 320,
      ellipsis: true,
      hideInSearch: true,
      render: (_, r) => <Tag color="geekblue">{r.targetTable}</Tag>,
    },
  ];

  return (
    <PageContainer header={{ title: '遥测包数据' }}>
      <SearchBar
        kind="package"
        onSearch={(p) => {
          setLastQuery(p);
          setLastDiagnose(null);
          reload();
        }}
      />

      <AutoRefreshBar
        enabled={autoRefresh}
        intervalSec={refreshInterval}
        countdown={countdown}
        onEnabledChange={setAutoRefresh}
        onIntervalChange={setRefreshInterval}
      />

      {lastDiagnose && <EmptyDiagnoseBar diagnose={lastDiagnose} />}

      <ProTable<PackageDataItem>
        actionRef={actionRef}
        rowKey={(r) => `${r.insertTime}-${r.type}-${r.targetTable}`}
        columns={columns}
        search={false}
        request={async (params) => {
          if (!lastQuery || !lastQuery.satelliteId || !lastQuery.packageId) {
            return { data: [], total: 0, success: true } as any;
          }
          const { current, pageSize } = params as any;
          // 定时刷新开启时，把 endTime 滚动到当前时刻；否则用用户选的 endTime。
          const endTime = endTimeRef.current ?? lastQuery.endTime;
          try {
            const resp: PackageDataListResp = await listPackageData({
              // SearchBar.validate() 已经把 dayjs 强制按 +08:00 字面解释（asBeijing），
              // 这里直接 .toISOString() 直传物理毫秒给后端，不再做二次时区换算。
              startTime: lastQuery.startTime.toISOString(),
              endTime: endTime.toISOString(),
              packageId: lastQuery.packageId,
              type: lastQuery.type,
              page: current ?? 1,
              // 与用户管理（user.ts）保持一致的 snake_case 命名。
              page_size: pageSize ?? 10,
            });
            setLastDiagnose(resp.diagnose ?? null);
            return { data: resp.list, total: resp.total, success: true };
          } catch (e: any) {
            message.error(e?.message || '查询失败');
            return { data: [], total: 0, success: false };
          }
        }}
        pagination={{
          showSizeChanger: true,
          showQuickJumper: true,
        }}
        toolBarRender={() => [
          <Tooltip
            key="mock-tip"
            title="向 /api/v1/platform/telemetry/package/batch 提交 2 条模拟包数据（type=0 和 type=1 各 1 条）"
          >
            <Button key="mock" type="primary" onClick={() => setMockOpen(true)}>
              模拟数据录入
            </Button>
          </Tooltip>,
        ]}
      />

      {/* Hex 数据详情 Drawer */}
      <HexDetailDrawer
        open={hexOpen}
        onClose={() => setHexOpen(false)}
        data={hexRecord?.data ?? ''}
        title={`包数据详情 (type=${hexRecord?.type ?? '?'})`}
        meta={
          hexRecord && (
            <Space wrap>
              <Tag color="geekblue">{hexRecord.targetTable}</Tag>
              <span>插入时间：{formatBeijingTime(hexRecord.insertTime)}</span>
              {hexRecord.satelliteTime && (
                <span>卫星时间：{formatBeijingTime(hexRecord.satelliteTime)}</span>
              )}
            </Space>
          )
        }
      />

      <MockIngestModal
        open={mockOpen}
        kind="package"
        onClose={() => setMockOpen(false)}
        onSuccess={reload}
        description={
          <Space direction="vertical">
            <span>
              默认调用 <code>ingestPackageBatch</code>。弹窗打开时会自动从 PG 拉取真实卫星/包 ID 列表供选择。
            </span>
            <span style={{ color: '#faad14' }}>
              请先在「判读中心 → 卫星同步日志」执行模拟同步，把卫星 + 遥测包接入到 PG。
            </span>
          </Space>
        }
      />
    </PageContainer>
  );
};

export default PackageDataListPage;
