import React, { useRef, useState } from 'react';
import {
  Alert,
  Button,
  Drawer,
  Modal,
  Space,
  Statistic,
  Tag,
  Tooltip,
  Row,
  Col,
  Empty,
  Tabs,
  Typography,
  message,
} from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  getSyncLogDetail,
  listSyncLogs,
  syncBaseData,
  syncInstructions,
  type SyncLogDetailResp,
  type SyncResultResp,
  type SyncSatelliteInput,
} from '@/platform/services/interpretation';
import SyncPayloadTree from './SyncPayloadTree';
import { reloadAndResetPage } from './tableHelpers';

const statusColor: Record<string, string> = {
  running: 'processing',
  success: 'success',
  partial: 'warning',
  failed: 'error',
};

const statusLabel: Record<string, string> = {
  running: '运行中',
  success: '成功',
  partial: '部分成功',
  failed: '失败',
};

/**
 * 固定模拟数据（与设计文档 2.1 节请求示例一致）。
 *
 * 字段值与文档示例完全相同：
 *   - sat001 / 10661 / source=0
 *   - PKG001 含 2 个参数（PAR001 procId=77、PAR002 procId=82）
 *   - PKG002 不含参数
 *
 * 同时再附加 1 颗卫星 sat002 / 10662 / source=0，含 PKG003（3 个参数），
 * 用于演示「同批次多颗卫星」场景。
 *
 * 多次点击将触发全量同步的「新增/更新/删除」分支，便于观察同步日志统计字段变化。
 */
const MOCK_SATELLITES: SyncSatelliteInput[] = [
  {
    satelliteName: 'sat001',
    satelliteCode: '10661',
    source: 0,
    packageList: [
      {
        packageCode: 'PKG001',
        packageName: '包0001',
        paramList: [
          {
            paramCode: 'PAR001',
            paramName: '参数0001',
            procId: 77,
            procDesc: '0-异常|1-正常',
          },
          {
            paramCode: 'PAR002',
            paramName: '参数0002',
            procId: 82,
            procDesc: '',
          },
        ],
      },
      {
        packageCode: 'PKG002',
        packageName: '包0002',
        paramList: [],
      },
    ],
  },
  {
    satelliteName: 'sat002',
    satelliteCode: '10662',
    source: 0,
    packageList: [
      {
        packageCode: 'PKG003',
        packageName: '包0003',
        paramList: [
          {
            paramCode: 'PAR003',
            paramName: '参数0003',
            procId: 67,
            procDesc: '补码处理',
          },
          {
            paramCode: 'PAR004',
            paramName: '参数0004',
            procId: 70,
            procDesc: '浮点处理',
          },
          {
            paramCode: 'PAR005',
            paramName: '参数0005',
            procId: 84,
            procDesc: '温度',
          },
        ],
      },
    ],
  },
];

/**
 * 生成 ULID 风格 requestId（满足后端幂等存储的 VARCHAR(64)）。
 *
 * 使用时间戳 + 随机数，保证多次点击产生不同的 X-Request-Id，避免触发幂等命中。
 */
function generateRequestId(): string {
  const ts = Date.now().toString(36).padStart(9, '0');
  const rand = Math.random().toString(36).slice(2, 12).padStart(10, '0');
  return `mock_${ts}_${rand}`;
}

/**
 * 固定模拟指令同步数据（参考设计文档《卫星指令数据同步 API 开发文档》）。
 *
 * 与「模拟参数同步」保持同一颗卫星（sat001 / 10661 / source=0），
 * 便于在同步日志列表里对比两类同步（参数同步 vs 指令同步）的统计字段。
 */
const MOCK_INSTRUCTION_SYNC = {
  satelliteName: 'sat001',
  satelliteCode: '10661',
  source: 0,
  insGroups: [
    {
      insGroupName: '姿态控制指令组',
      insGroupCode: 'ATT_CTRL',
      tags: 1,
      instructions: [
        { insName: '姿态归零', insCode: 'ATT_ZERO' },
        { insName: '三轴稳定', insCode: 'ATT_STABLE' },
      ],
    },
    {
      insGroupName: '热控指令组',
      insGroupCode: 'THERM_CTRL',
      tags: 0,
      instructions: [
        { insName: '加热开启', insCode: 'HEAT_ON' },
        { insName: '加热关闭', insCode: 'HEAT_OFF' },
      ],
    },
  ],
};

const SyncLogListPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [detailOpen, setDetailOpen] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detail, setDetail] = useState<SyncLogDetailResp | null>(null);

  // 模拟同步弹窗
  const [mockOpen, setMockOpen] = useState(false);
  const [mockSubmitting, setMockSubmitting] = useState(false);
  const [mockResult, setMockResult] = useState<SyncResultResp | null>(null);
  const [mockRequestId, setMockRequestId] = useState<string>('');

  // 模拟指令同步弹窗
  const [instrMockOpen, setInstrMockOpen] = useState(false);
  const [instrSubmitting, setInstrSubmitting] = useState(false);
  const [instrResult, setInstrResult] = useState<any | null>(null);
  const [instrRequestId, setInstrRequestId] = useState<string>('');

  const onOpenDetail = async (id: string) => {
    setDetailOpen(true);
    setDetailLoading(true);
    setDetail(null);
    try {
      const d = await getSyncLogDetail(id);
      setDetail(d);
    } catch (e: any) {
      // 错误由全局 message 提示
    } finally {
      setDetailLoading(false);
    }
  };

  /**
   * 打开模拟弹窗：每次打开都重新生成 requestId 并清空旧结果。
   */
  const onOpenMock = () => {
    setMockRequestId(generateRequestId());
    setMockResult(null);
    setMockOpen(true);
  };

  /**
   * 提交模拟请求：携带 X-Request-Id 头调用 /api/v1/platform/data/sync。
   * 完成后刷新列表，并将结果展示在弹窗内。
   */
  const onSubmitMock = async () => {
    setMockSubmitting(true);
    try {
      const resp = await syncBaseData(MOCK_SATELLITES, mockRequestId);
      setMockResult(resp);
      message.success(
        `模拟同步完成：${resp.successCount} 成功 / ${resp.failedCount} 失败`,
      );
      // 刷新列表以显示新产生的同步日志，并重置到第 1 页
      reloadAndResetPage(actionRef);
    } catch (e: any) {
      message.error(`模拟同步失败：${e?.message || '未知错误'}`);
    } finally {
      setMockSubmitting(false);
    }
  };

  /** 打开模拟指令同步弹窗：每次打开都重新生成 requestId 并清空旧结果。 */
  const onOpenInstrMock = () => {
    setInstrRequestId(generateRequestId());
    setInstrResult(null);
    setInstrMockOpen(true);
  };

  /**
   * 提交模拟指令同步：携带 X-Request-Id 头调用 /api/v1/platform/satellite/instructions/sync。
   */
  const onSubmitInstrMock = async () => {
    setInstrSubmitting(true);
    try {
      const resp = await syncInstructions(MOCK_INSTRUCTION_SYNC, instrRequestId);
      setInstrResult(resp);
      message.success('模拟指令同步完成');
      reloadAndResetPage(actionRef);
    } catch (e: any) {
      message.error(`模拟指令同步失败：${e?.message || '未知错误'}`);
    } finally {
      setInstrSubmitting(false);
    }
  };

  const columns: ProColumns<any>[] = [
    { title: 'ID', dataIndex: 'id', width: 80, copyable: true },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: {
        running: { text: '运行中', status: 'Processing' },
        success: { text: '成功', status: 'Success' },
        partial: { text: '部分成功', status: 'Warning' },
        failed: { text: '失败', status: 'Error' },
      },
      render: (_, r) => (
        <Tag color={statusColor[r.status] || 'default'}>
          {statusLabel[r.status] || r.status}
        </Tag>
      ),
    },
    { title: '请求 ID', dataIndex: 'requestId', width: 220, ellipsis: true },
    {
      title: '卫星（总数 / 成功 / 失败）',
      width: 200,
      hideInSearch: true,
      render: (_, r) => (
        <span>
          {r.totalSatellites} /{' '}
          <span style={{ color: '#52c41a' }}>{r.syncSatellites}</span> /{' '}
          <span style={{ color: r.failedSatellites > 0 ? '#ff4d4f' : undefined }}>
            {r.failedSatellites}
          </span>
        </span>
      ),
    },
    {
      title: '一类（遥测包 / 指令组）',
      width: 280,
      hideInSearch: true,
      render: (_, r) => {
        const isInstr = r.syncType === 1;
        return (
          <span>
            {isInstr ? '指令组: ' : '遥测包: '}
            {r.totalPackages} /{' '}
            <span style={{ color: '#52c41a' }}>{r.syncPackages}</span>
            {(isInstr ? ` / ${r.failedPackages}` : '')}
          </span>
        );
      },
    },
    {
      title: '二类（遥测参数 / 指令）',
      width: 240,
      hideInSearch: true,
      render: (_, r) => {
        const isInstr = r.syncType === 1;
        return (
          <span>
            {isInstr ? '指令: ' : '遥测参数: '}
            {r.totalParams} /{' '}
            <span style={{ color: '#52c41a' }}>{r.syncParams}</span>
          </span>
        );
      },
    },
    {
      title: '错误信息',
      dataIndex: 'errorMessage',
      ellipsis: true,
      width: 240,
      hideInSearch: true,
      render: (_, r) =>
        r.errorMessage ? (
          <Tooltip title={r.errorMessage}>
            <span style={{ color: '#ff4d4f' }}>{r.errorMessage}</span>
          </Tooltip>
        ) : (
          '—'
        ),
    },
    {
      title: '开始时间',
      dataIndex: 'startAt',
      valueType: 'dateTime',
      width: 170,
      hideInSearch: true,
    },
    {
      title: '结束时间',
      dataIndex: 'endAt',
      valueType: 'dateTime',
      width: 170,
      hideInSearch: true,
    },
    {
      title: '耗时（ms）',
      dataIndex: 'durationMs',
      width: 100,
      hideInSearch: true,
      render: (_, r) => (r.durationMs != null ? r.durationMs : '—'),
    },
    {
      title: '操作',
      valueType: 'option',
      width: 100,
      render: (_, record) => [
        <Button
          key="view"
          type="link"
          size="small"
          onClick={() => onOpenDetail(record.id)}
        >
          详情
        </Button>,
      ],
    },
  ];

  return (
    <PageContainer header={{ title: '卫星同步日志' }}>
      <ProTable<any>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={{
          labelWidth: 'auto',
          defaultCollapsed: false,
        }}
        request={async (params) => {
          const { current, pageSize, status } = params as any;
          const resp = await listSyncLogs({
            status,
            page: current ?? 1,
            page_size: pageSize ?? 20,
          });
          return { data: resp.list, total: resp.total, success: true };
        }}
        pagination={{
          showSizeChanger: true,
          // 不写死 pageSize：让 ProTable 完全由内部 params 驱动，
          // 避免 prop 写死的 pageSize 与用户改的 pageSize 不一致导致请求用旧值。
          showQuickJumper: true,
        }}
        toolBarRender={() => [
          <Tooltip
            key="mock-tip"
            title="向 /api/v1/platform/data/sync 提交固定的 2 颗卫星 + 3 个包 + 5 个参数，用于观察接入接口执行结果与同步日志（同步类型=参数同步）"
          >
            <Button
              key="mock"
              type="primary"
              onClick={onOpenMock}
            >
              模拟参数同步
            </Button>
          </Tooltip>,
          <Tooltip
            key="instr-mock-tip"
            title="向 /api/v1/platform/satellite/instructions/sync 提交固定的 2 个指令组 + 4 条指令，用于观察指令同步与同步日志（同步类型=指令同步）"
          >
            <Button
              key="instr-mock"
              type="primary"
              onClick={onOpenInstrMock}
            >
              模拟指令同步
            </Button>
          </Tooltip>,
        ]}
      />

      {/* 同步日志详情 Drawer */}
      <Drawer
        title="同步日志详情"
        open={detailOpen}
        onClose={() => setDetailOpen(false)}
        width={780}
        loading={detailLoading}
      >
        {detail ? (
          <Space direction="vertical" style={{ width: '100%' }} size="middle">
            <Row gutter={16}>
              <Col span={6}>
                <div>
                  <div
                    style={{
                      color: 'rgba(0,0,0,0.45)',
                      fontSize: 14,
                      marginBottom: 4,
                    }}
                  >
                    日志 ID
                  </div>
                  <Typography.Text
                    copyable={!!detail.id}
                    style={{ fontSize: 22, fontFamily: 'monospace' }}
                    ellipsis={{ tooltip: detail.id }}
                  >
                    {detail.id || '—'}
                  </Typography.Text>
                </div>
              </Col>
              <Col span={6}>
                <Statistic
                  title="状态"
                  value={statusLabel[detail.status] || detail.status}
                />
              </Col>
              <Col span={6}>
                <div>
                  <div
                    style={{
                      color: 'rgba(0,0,0,0.45)',
                      fontSize: 14,
                      marginBottom: 4,
                    }}
                  >
                    请求 ID
                  </div>
                  <Typography.Text
                    copyable={!!detail.requestId}
                    style={{ fontSize: 16, fontFamily: 'monospace' }}
                    ellipsis={{ tooltip: detail.requestId || '—' }}
                  >
                    {detail.requestId || '—'}
                  </Typography.Text>
                </div>
              </Col>
              <Col span={6}>
                <Statistic
                  title="耗时（ms）"
                  value={detail.durationMs ?? '—'}
                />
              </Col>
            </Row>

            <Row gutter={16}>
              <Col span={8}>
                <Statistic
                  title="卫星（成功 / 总数）"
                  value={detail.syncSatellites}
                  suffix={`/ ${detail.totalSatellites}`}
                  valueStyle={{ color: '#52c41a' }}
                />
              </Col>
              <Col span={8}>
                <Statistic
                  title="遥测包（成功 / 总数）"
                  value={detail.syncPackages}
                  suffix={`/ ${detail.totalPackages}`}
                  valueStyle={{ color: '#52c41a' }}
                />
              </Col>
              <Col span={8}>
                <Statistic
                  title="参数（成功 / 总数）"
                  value={detail.syncParams}
                  suffix={`/ ${detail.totalParams}`}
                  valueStyle={{ color: '#52c41a' }}
                />
              </Col>
            </Row>

            {detail.errorMessage && (
              <div>
                <b>错误信息：</b>
                <div
                  style={{
                    color: '#ff4d4f',
                    background: '#fff2f0',
                    border: '1px solid #ffccc7',
                    padding: 8,
                    borderRadius: 4,
                    marginTop: 4,
                  }}
                >
                  {detail.errorMessage}
                </div>
              </div>
            )}

            <Tabs
              defaultActiveKey="tree"
              items={[
                {
                  key: 'tree',
                  label: '入参结构',
                  children: (
                    <div
                      style={{
                        background: '#fafafa',
                        border: '1px solid #f0f0f0',
                        borderRadius: 4,
                        padding: 12,
                        maxHeight: 460,
                        overflow: 'auto',
                      }}
                    >
                      <SyncPayloadTree payload={detail.requestPayload} />
                    </div>
                  ),
                },
                {
                  key: 'payload',
                  label: '请求入参 (JSON)',
                  children: (
                    <pre
                      style={{
                        background: '#f5f5f5',
                        padding: 12,
                        borderRadius: 4,
                        maxHeight: 460,
                        overflow: 'auto',
                        fontSize: 12,
                      }}
                    >
                      {detail.requestPayload
                        ? JSON.stringify(JSON.parse(detail.requestPayload), null, 2)
                        : '（无）'}
                    </pre>
                  ),
                },
                {
                  key: 'result',
                  label: '执行结果 (JSON)',
                  children: detail.resultSummary ? (
                    <pre
                      style={{
                        background: '#f5f5f5',
                        padding: 12,
                        borderRadius: 4,
                        maxHeight: 460,
                        overflow: 'auto',
                        fontSize: 12,
                      }}
                    >
                      {JSON.stringify(JSON.parse(detail.resultSummary), null, 2)}
                    </pre>
                  ) : (
                    <Empty description="暂无结果" />
                  ),
                },
              ]}
            />
          </Space>
        ) : (
          !detailLoading && <Empty description="请选择一条日志查看详情" />
        )}
      </Drawer>

      {/* 模拟同步 Modal */}
      <Modal
        title="模拟卫星基础数据统一接入"
        open={mockOpen}
        onCancel={() => setMockOpen(false)}
        width={780}
        confirmLoading={mockSubmitting}
        okText={mockResult ? '再次提交' : '提交模拟请求'}
        cancelText="关闭"
        onOk={() => {
          if (mockResult) {
            // 已返回过结果：再次提交需重新生成 requestId
            setMockRequestId(generateRequestId());
            setMockResult(null);
          }
          void onSubmitMock();
        }}
      >
        <Space direction="vertical" style={{ width: '100%' }} size="middle">
          <Alert
            type="info"
            showIcon
            message="该弹窗用于触发 /api/v1/platform/data/sync 模拟测试。"
            description={
              <>
                每次提交会：
                <ul style={{ marginBottom: 0, paddingLeft: 18 }}>
                  <li>
                    自动生成新的 <code>X-Request-Id</code>（{mockRequestId}），
                    避免触发后端幂等命中
                  </li>
                  <li>发送 2 颗卫星（含 3 个包、5 个参数）的固定负载</li>
                  <li>写入 PG 基础表 + 补建 TDengine 子表</li>
                  <li>写入一条同步日志，可在上方表格中查看</li>
                </ul>
              </>
            }
          />

          <div>
            <b>本次请求体（参考）：</b>
            <pre
              style={{
                background: '#f5f5f5',
                padding: 12,
                borderRadius: 4,
                maxHeight: 220,
                overflow: 'auto',
                fontSize: 12,
                marginTop: 4,
              }}
            >
              {JSON.stringify(MOCK_SATELLITES, null, 2)}
            </pre>
          </div>

          {mockResult && (
            <div>
              <b>执行结果：</b>
              <Row gutter={12} style={{ marginTop: 8, marginBottom: 8 }}>
                <Col span={6}>
                  <Statistic
                    title="总数 / 成功 / 失败"
                    value={mockResult.successCount}
                    suffix={`/ ${mockResult.totalCount}`}
                    valueStyle={{
                      color: mockResult.failedCount === 0 ? '#52c41a' : '#faad14',
                    }}
                  />
                </Col>
                <Col span={6}>
                  <Statistic
                    title="状态"
                    value={mockResult.status}
                    valueStyle={{
                      color:
                        mockResult.status === 'SUCCESS'
                          ? '#52c41a'
                          : mockResult.status === 'FAILED'
                          ? '#ff4d4f'
                          : '#faad14',
                    }}
                  />
                </Col>
                <Col span={6}>
                  <div>
                    <div
                      style={{
                        color: 'rgba(0,0,0,0.45)',
                        fontSize: 14,
                        marginBottom: 4,
                      }}
                    >
                      日志 ID
                    </div>
                    <Typography.Text
                      copyable={!!mockResult.logId}
                      style={{ fontSize: 22, fontFamily: 'monospace' }}
                      ellipsis={{ tooltip: mockResult.logId }}
                    >
                      {mockResult.logId || '—'}
                    </Typography.Text>
                  </div>
                </Col>
                <Col span={6}>
                  <div>
                    <div
                      style={{
                        color: 'rgba(0,0,0,0.45)',
                        fontSize: 14,
                        marginBottom: 4,
                      }}
                    >
                      请求 ID
                    </div>
                    <Typography.Text
                      copyable={!!mockResult.requestId}
                      style={{ fontSize: 18, fontFamily: 'monospace' }}
                      ellipsis={{ tooltip: mockResult.requestId || '—' }}
                    >
                      {mockResult.requestId || '—'}
                    </Typography.Text>
                  </div>
                </Col>
              </Row>
              {mockResult.results && mockResult.results.length > 0 && (
                <pre
                  style={{
                    background: '#f5f5f5',
                    padding: 12,
                    borderRadius: 4,
                    maxHeight: 260,
                    overflow: 'auto',
                    fontSize: 12,
                  }}
                >
                  {JSON.stringify(mockResult.results, null, 2)}
                </pre>
              )}
            </div>
          )}
        </Space>
      </Modal>

      {/* 模拟指令同步 Modal */}
      <Modal
        title="模拟卫星指令同步"
        open={instrMockOpen}
        onCancel={() => setInstrMockOpen(false)}
        width={780}
        confirmLoading={instrSubmitting}
        okText={instrResult ? '再次提交' : '提交模拟请求'}
        cancelText="关闭"
        onOk={() => {
          if (instrResult) {
            setInstrRequestId(generateRequestId());
            setInstrResult(null);
          }
          void onSubmitInstrMock();
        }}
      >
        <Space direction="vertical" style={{ width: '100%' }} size="middle">
          <Alert
            type="info"
            showIcon
            message="该弹窗用于触发 /api/v1/platform/satellite/instructions/sync 模拟测试。"
            description={
              <>
                每次提交会：
                <ul style={{ marginBottom: 0, paddingLeft: 18 }}>
                  <li>
                    自动生成新的 <code>X-Request-Id</code>（{instrRequestId}），
                    避免触发后端幂等命中
                  </li>
                  <li>发送 1 颗卫星（含 2 个指令组、4 条指令）的固定负载</li>
                  <li>全量写入 PG 指令表（b_instruction_group / b_instruction）</li>
                  <li>
                    写入一条 <b>sync_type=1</b> 的同步日志，可在上方表格中查看
                  </li>
                </ul>
              </>
            }
          />

          <div>
            <b>本次请求体（参考）：</b>
            <pre
              style={{
                background: '#f5f5f5',
                padding: 12,
                borderRadius: 4,
                maxHeight: 220,
                overflow: 'auto',
                fontSize: 12,
                marginTop: 4,
              }}
            >
              {JSON.stringify(MOCK_INSTRUCTION_SYNC, null, 2)}
            </pre>
          </div>

          {instrResult && (
            <div>
              <b>执行结果：</b>
              <Row gutter={12} style={{ marginTop: 8, marginBottom: 8 }}>
                <Col span={6}>
                  <Statistic
                    title="指令组（新增 / 删除）"
                    value={instrResult.data?.group?.insertCount ?? 0}
                    suffix={`/ ${instrResult.data?.group?.deleteCount ?? 0}`}
                    valueStyle={{ color: '#52c41a' }}
                  />
                </Col>
                <Col span={6}>
                  <Statistic
                    title="指令（新增 / 删除）"
                    value={instrResult.data?.instruction?.insertCount ?? 0}
                    suffix={`/ ${instrResult.data?.instruction?.deleteCount ?? 0}`}
                    valueStyle={{ color: '#52c41a' }}
                  />
                </Col>
                <Col span={6}>
                  <div>
                    <div
                      style={{
                        color: 'rgba(0,0,0,0.45)',
                        fontSize: 14,
                        marginBottom: 4,
                      }}
                    >
                      日志 ID
                    </div>
                    <Typography.Text
                      copyable={!!instrResult.logId}
                      style={{ fontSize: 22, fontFamily: 'monospace' }}
                      ellipsis={{ tooltip: instrResult.logId }}
                    >
                      {instrResult.logId || '—'}
                    </Typography.Text>
                  </div>
                </Col>
                <Col span={6}>
                  <div>
                    <div
                      style={{
                        color: 'rgba(0,0,0,0.45)',
                        fontSize: 14,
                        marginBottom: 4,
                      }}
                    >
                      请求 ID
                    </div>
                    <Typography.Text
                      copyable={!!instrResult.requestId}
                      style={{ fontSize: 18, fontFamily: 'monospace' }}
                      ellipsis={{ tooltip: instrResult.requestId || '—' }}
                    >
                      {instrResult.requestId || '—'}
                    </Typography.Text>
                  </div>
                </Col>
              </Row>
            </div>
          )}
        </Space>
      </Modal>
    </PageContainer>
  );
};

export default SyncLogListPage;
