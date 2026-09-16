import { useEffect, useMemo, useState } from 'react';
import { Modal, Select, Space, message, Alert, Typography, Statistic, Divider } from 'antd';
import dayjs from 'dayjs';
import utc from 'dayjs/plugin/utc';
import {
  listAllSatellites,
  listInstructionGroups,
  listInstructions,
  type SatelliteListItem,
  type InstructionGroupListItem,
  type InstructionListItem,
} from '@/platform/services/interpretation';
import { sendInstructionLog, type InstructionSendReq } from '@/platform/services/datacenter';
import { useAuthModel } from '@/app-guard';

// 统一 dayjs 上下文（与 MockIngestModal 一致），避免 DatePicker 抛 date.isValid。
dayjs.extend(utc);

const { Text, Title } = Typography;

interface Props {
  open: boolean;
  onClose: () => void;
  /** 提交成功后的回调（由父页面重新拉取已落库数据展示） */
  onSubmitted: () => void;
}

/**
 * 自动生成 refWaterId：YW<yyyyMMddHHmmss><3位随机>。
 * 例：YW20260813101604001
 */
function genRefWaterId(): string {
  const stamp = dayjs().utcOffset(8, true).format('YYYYMMDDHHmmss');
  const rand = Math.floor(Math.random() * 1000)
    .toString()
    .padStart(3, '0');
  return `YW${stamp}${rand}`;
}

/**
 * 模拟「遥测指令发送数据」录入弹窗（参考 MockIngestModal 的"模拟遥测数据录入"风格）。
 *
 * 交互：
 *   - 顶部提示 + 三级联动选择（卫星 → 指令组 → 指令）；
 *   - 其余属性（参考流水号 / 发送人 / 发送时间）由前端自动生成；
 *   - 实时预览请求 JSON（按文档 §3 + 三级联动 insGroupCode）；
 *   - 点击「提交发送」后由后端按 §5 流程写入 ins_sengd_logs（PG）。
 */
export default function MockInstructionSendModal({ open, onClose, onSubmitted }: Props) {
  const { user } = useAuthModel();

  // 三级联动选择状态
  const [starCode, setStarCode] = useState<string>();
  const [insGroupCode, setInsGroupCode] = useState<string>();
  const [insCode, setInsCode] = useState<string>();

  // 三级数据源
  const [satellites, setSatellites] = useState<SatelliteListItem[]>([]);
  const [insGroups, setInsGroups] = useState<InstructionGroupListItem[]>([]);
  const [instructions, setInstructions] = useState<InstructionListItem[]>([]);

  // 自动生成的属性
  const [refWaterId, setRefWaterId] = useState<string>('');
  const [sendTime] = useState<string>(() =>
    dayjs().utcOffset(8, true).format('YYYY-MM-DD HH:mm:ss'),
  );

  const [submitting, setSubmitting] = useState(false);
  const [result, setResult] = useState<
    | { ok: true; resp: { refWaterId: string } }
    | { ok: false; error: string }
    | null
  >(null);

  // 默认发送人：当前登录用户（username / real_name），回退 admin。
  const userName = useMemo(() => {
    return user?.real_name || user?.username || 'admin';
  }, [user]);

  // 打开弹窗：清空状态 + 拉卫星列表 + 自动生成 refWaterId。
  useEffect(() => {
    if (!open) return;
    setResult(null);
    setStarCode(undefined);
    setInsGroupCode(undefined);
    setInsCode(undefined);
    setInsGroups([]);
    setInstructions([]);
    setRefWaterId(genRefWaterId());
    listAllSatellites()
      .then(setSatellites)
      .catch(() => message.error('加载卫星列表失败'));
  }, [open]);

  // 选卫星变化：拉指令组，清空下级。
  useEffect(() => {
    if (!starCode) {
      setInsGroups([]);
      setInstructions([]);
      setInsGroupCode(undefined);
      setInsCode(undefined);
      return;
    }
    const sat = satellites.find((s) => s.satelliteCode === starCode);
    if (!sat) return;
    setInsGroupCode(undefined);
    setInsCode(undefined);
    setInstructions([]);
    listInstructionGroups({ satellite_id: sat.id, page: 1, page_size: 500 })
      .then((r) => setInsGroups(r.list || []))
      .catch(() => message.error('加载指令组失败'));
  }, [starCode, satellites]);

  // 选指令组变化：拉指令，清空指令。
  useEffect(() => {
    if (!starCode || !insGroupCode) {
      setInstructions([]);
      setInsCode(undefined);
      return;
    }
    const sat = satellites.find((s) => s.satelliteCode === starCode);
    const group = insGroups.find((g) => g.insGroupCode === insGroupCode);
    if (!sat || !group) return;
    setInsCode(undefined);
    listInstructions({
      satellite_id: sat.id,
      ins_group_id: group.id,
      page: 1,
      page_size: 500,
    })
      .then((r) => setInstructions(r.list || []))
      .catch(() => message.error('加载指令失败'));
  }, [insGroupCode, starCode, satellites, insGroups]);

  // 实时预览请求 JSON。
  const previewReq = useMemo<InstructionSendReq | null>(() => {
    if (!starCode || !insGroupCode || !insCode) return null;
    return {
      refWaterId,
      starCode,
      insGroupCode,
      userName,
      insCode,
      sendTime,
    };
  }, [starCode, insGroupCode, insCode, refWaterId, userName, sendTime]);

  const canSubmit = !!previewReq && !submitting;

  const onSubmit = async () => {
    if (!previewReq) {
      message.warning('请先完成卫星→指令组→指令三级选择');
      return;
    }
    setSubmitting(true);
    try {
      const resp = await sendInstructionLog(previewReq);
      setResult({ ok: true, resp });
      message.success(`录入成功：refWaterId=${resp.refWaterId}`);
      // 成功后自动滚动到顶部展示回执；不立即关闭，由用户决定是否继续录入。
      onSubmitted();
      // 滚动到顶部，方便连续录入：刷新一次参考流水号。
      setRefWaterId(genRefWaterId());
    } catch (e: any) {
      const msg = e?.response?.data?.message ?? e?.message ?? '录入失败';
      setResult({ ok: false, error: msg });
      message.error(msg);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="模拟遥测指令发送录入（文档 §3）"
      open={open}
      onCancel={onClose}
      width={840}
      okText="提交发送"
      cancelText="关闭"
      confirmLoading={submitting}
      onOk={onSubmit}
      okButtonProps={{ disabled: !canSubmit }}
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="三级联动 + JSON 自动生成"
        description={
          <Space direction="vertical" size={0}>
            <span>
              选择顺序：<Text strong>卫星 → 指令组 → 指令</Text>；其余属性（参考流水号 / 发送人 / 发送时间）自动生成。
            </span>
            <span>
              提交后由后端按 §5 流程解析 starCode / insGroupCode / insCode 后写入{' '}
              <Text code>ins_sengd_logs</Text>（PG）。
            </span>
          </Space>
        }
      />

      {/* ============== 三级联动选择 ============== */}
      <Title level={5} style={{ marginTop: 0 }}>1. 选择目标（卫星 → 指令组 → 指令）</Title>
      <Space direction="vertical" style={{ width: '100%' }} size="middle">
        <Row label="卫星 (starCode)" value={starCode}>
          <Select
            showSearch
            placeholder="选择卫星"
            value={starCode}
            onChange={setStarCode}
            style={{ width: 360 }}
            options={satellites.map((s) => ({
              value: s.satelliteCode,
              label: `${s.satelliteName} (${s.satelliteCode})`,
            }))}
            optionFilterProp="label"
          />
        </Row>

        <Row label="指令组 (insGroupCode)" value={insGroupCode}>
          <Select
            showSearch
            placeholder={starCode ? '选择指令组' : '请先选择卫星'}
            value={insGroupCode}
            onChange={setInsGroupCode}
            disabled={!starCode}
            style={{ width: 360 }}
            options={insGroups.map((g) => ({
              value: g.insGroupCode,
              label: `${g.insGroupName} (${g.insGroupCode})`,
            }))}
            optionFilterProp="label"
            notFoundContent={starCode ? '该卫星暂无指令组' : '请先选择卫星'}
          />
        </Row>

        <Row label="指令 (insCode)" value={insCode}>
          <Select
            showSearch
            placeholder={
              insGroupCode ? '选择指令' : starCode ? '请先选择指令组' : '请先选择卫星'
            }
            value={insCode}
            onChange={setInsCode}
            disabled={!insGroupCode}
            style={{ width: 360 }}
            options={instructions.map((i) => ({
              value: i.insCode,
              label: `${i.insName} (${i.insCode})`,
            }))}
            optionFilterProp="label"
            notFoundContent={insGroupCode ? '该指令组下暂无指令' : '请先选择指令组'}
          />
        </Row>
      </Space>

      <Divider style={{ margin: '16px 0' }} />

      {/* ============== 自动生成的属性 ============== */}
      <Title level={5}>2. 自动生成属性</Title>
      <Space size="large" wrap>
        <Statistic
          title="参考流水号 (refWaterId)"
          value={refWaterId}
          valueStyle={{ fontFamily: 'monospace', fontSize: 14 }}
        />
        <Statistic title="发送人 (userName)" value={userName} valueStyle={{ fontSize: 14 }} />
        <Statistic
          title="发送时间 (sendTime)"
          value={sendTime}
          valueStyle={{ fontFamily: 'monospace', fontSize: 14 }}
        />
      </Space>

      <Divider style={{ margin: '16px 0' }} />

      {/* ============== 请求 JSON预览 ============== */}
      <Title level={5}>3. 请求 JSON 预览</Title>
      <pre
        style={{
          background: '#f5f5f5',
          padding: 12,
          borderRadius: 4,
          margin: 0,
          fontSize: 12,
          minHeight: 120,
        }}
      >
        {previewReq ? JSON.stringify(previewReq, null, 2) : '// 请先完成三级选择（卫星 → 指令组 → 指令）'}
      </pre>

      {result && (
        <Alert
          type={result.ok ? 'success' : 'error'}
          showIcon
          style={{ marginTop: 12 }}
          message={
            result.ok
              ? `成功：refWaterId=${result.resp.refWaterId}`
              : `失败：${result.error}`
          }
        />
      )}
    </Modal>
  );
}

/**
 * 列表式行：左侧标签，右侧选择控件。
 * 与 MockIngestModal 的"目标卫星 / 目标遥测包 / 目标遥测参数"行布局一致。
 */
function Row({
  label,
  value,
  children,
}: {
  label: React.ReactNode;
  value?: string;
  children: React.ReactNode;
}) {
  return (
    <Space size="middle" wrap>
      <Text strong style={{ width: 130 }}>
        {label}
      </Text>
      {children}
      {value && (
        <Text type="secondary" style={{ fontSize: 12 }}>
          已选：<Text code>{value}</Text>
        </Text>
      )}
    </Space>
  );
}