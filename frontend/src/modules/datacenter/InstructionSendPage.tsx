import { useEffect, useRef, useState } from 'react';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import { Button, Card, Space, Tag, Typography, message, Select, DatePicker } from 'antd';
import { SendOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import dayjs from 'dayjs';
import utc from 'dayjs/plugin/utc';
import MockInstructionSendModal from './MockInstructionSendModal';
import {
  listInstructionSendLogs,
  type InstructionSendLogItem,
} from '@/platform/services/datacenter';
import { listAllSatellites, type SatelliteListItem } from '@/platform/services/interpretation';

// 与弹窗共享同一 dayjs 上下文：RangePicker 在某些 dayjs 实例下会抛
// `date.isValid is not a function`，统一插件后避免原型缺失。
dayjs.extend(utc);

const { Title, Paragraph, Text } = Typography;
const { RangePicker } = DatePicker;

/**
 * 卫星数据接收 / 遥测指令发送数据
 *
 * 严格对齐 md/发送指令日志录入.md：
 *  - 「模拟发送指令」按钮打开弹窗，按文档 §3 提交单条记录；
 *  - 后端按 §5 流程解析并写入 ins_sengd_logs（PG 业务事务数据，send_time 时序入库）；
 *  - 页面表格查询已落库数据（刷新不丢失），筛选条件与文档 §5.2 的 starCode 字段对齐。
 */
export default function InstructionSendPage() {
  const actionRef = useRef<ActionType>();
  const [modalOpen, setModalOpen] = useState(false);
  const [satellites, setSatellites] = useState<SatelliteListItem[]>([]);
  const [starCode, setStarCode] = useState<string>();
  // 默认近 7 天：end=当天 23:59:59.999，start=当天 0 点 - 6 天。
  const [range, setRange] = useState<[dayjs.Dayjs, dayjs.Dayjs]>(() => [
    dayjs().utcOffset(8, true).startOf('day').subtract(6, 'day'),
    dayjs().utcOffset(8, true).endOf('day'),
  ]);

  useEffect(() => {
    listAllSatellites()
      .then(setSatellites)
      .catch(() => message.error('加载卫星列表失败'));
  }, []);

  const handleSubmitted = () => {
    actionRef.current?.reload();
  };

  const columns: ProColumns<InstructionSendLogItem>[] = [
    // 自增序号：ProTable 内置 valueType='index' 按当前页连续编号（1, 2, 3 ...）。
    { title: '序号', valueType: 'index', width: 70, search: false },
    {
      title: '卫星编码 (starCode)',
      dataIndex: 'starCode',
      width: 150,
      render: (_, r) => <Tag color="cyan">{r.starCode}</Tag>,
    },
    {
      title: '指令编码 (insCode)',
      dataIndex: 'insCode',
      width: 160,
      render: (_, r) => <Tag color="purple">{r.insCode}</Tag>,
    },
    { title: '指令名称', dataIndex: 'insName', width: 160, render: (_, r) => <Tag color="geekblue">{r.insName}</Tag> },
    { title: '参考流水号 (refWaterId)', dataIndex: 'refWaterId', width: 160, search: false, ellipsis: true },
    { title: '发送人 (userName)', dataIndex: 'sendUser', width: 110, search: false },
    { title: '发送时间 (sendTime)', dataIndex: 'sendTime', width: 200, search: false },
    { title: '入库时间', dataIndex: 'createAt', width: 200, search: false },
  ];

  return (
    <PageContainer header={{ title: '遥测指令发送数据', subTitle: '已落库 PostgreSQL (ins_sengd_logs)' }}>
      <Card style={{ marginBottom: 16 }}>
        <Paragraph type="secondary" style={{ marginBottom: 8 }}>
          本页模拟向遥测链路发送卫星指令并登记发送结果，参考文档
          <Text code>md/发送指令日志录入.md</Text>。
          提交后明细持久化至 <Text code>ins_sengd_logs</Text>（PG 业务事务数据，send_time 时序入库）。
        </Paragraph>
        <Space wrap>
          <Select
            allowClear
            placeholder="筛选 starCode"
            style={{ width: 240 }}
            value={starCode}
            onChange={setStarCode}
            options={satellites.map((s) => ({
              value: s.satelliteCode,
              label: `${s.satelliteName}(${s.satelliteCode})`,
            }))}
          />
          <RangePicker
            showTime
            value={range as any}
            onChange={(v) => setRange(v as any)}
          />
        </Space>
      </Card>

      <ProTable<InstructionSendLogItem>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={false}
        options={{ reload: true, density: true, setting: true }}
        pagination={{ defaultPageSize: 10, showSizeChanger: true, showQuickJumper: true }}
        headerTitle={<Title level={5} style={{ margin: 0 }}>指令发送日志（PostgreSQL）</Title>}
        request={async (params) => {
          const [start, end] = range ?? [];
          // 默认近 7 天已保证 start/end 非空；starCode 仍可作为可选筛选。
          const resp = await listInstructionSendLogs({
            starCode,
            start: start?.toISOString(),
            end: end?.toISOString(),
            page: params.current,
            pageSize: params.pageSize,
          }).catch(() => ({ list: [], total: 0, page: 1, pageSize: 10 }));
          return { data: resp.list, success: true, total: resp.total };
        }}
        toolBarRender={() => [
          <Button key="add" type="primary" icon={<SendOutlined />} onClick={() => setModalOpen(true)}>
            模拟发送指令
          </Button>,
        ]}
        locale={{ emptyText: '近 7 天内暂无指令发送日志，可调整时间范围或点击右上角"模拟发送指令"录入' }}
      />

      <MockInstructionSendModal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        onSubmitted={handleSubmitted}
      />
    </PageContainer>
  );
}