import React, { useEffect, useState } from 'react';
import { Alert, Modal, Select, Space, Spin, Statistic, Typography, message } from 'antd';
import dayjs from 'dayjs';
import utc from 'dayjs/plugin/utc';
import {
  ingestFrameBatch,
  ingestPackageBatch,
  ingestParamBatch,
  type BatchResponse,
} from '@/platform/services/interpretation';
import {
  listSatellites,
  listPackages,
  listParams,
  type SatelliteListItem,
  type PackageListItem,
  type ParamListItem,
} from '@/platform/services/interpretation';

// 启用 utc 插件，让 dayjs 支持 utcOffset() 自定义时区格式化。
dayjs.extend(utc);

/**
 * 数据中心三页通用的「模拟遥测数据录入」弹窗。
 *
 * 关键流程（按用户要求）：
 *   1. 弹窗打开时，先从 PG 基础数据接口（interpretation 模块只读 API）拉取
 *      卫星 / 遥测包 / 遥测参数的真实 ID 列表；
 *   2. 用户在弹窗内的 Select 控件中选择目标 ID（默认值 = 列表第一条）；
 *   3. 提交时，使用「当前北京时间向前偏移」生成 5 条模拟数据
 *      （insertTime 递增、data 用 mock 值），并通过 ingestXxxBatch 写入
 *      对应 TDengine 子表。
 *
 * 时区约定：
 *   - 模拟数据的 insertTime / satelliteTime 全部使用北京时间（UTC+8）；
 *   - 输出格式为带 +08:00 时区后缀的 ISO 8601（如 "2026-08-04T15:30:45.123+08:00"）；
 *   - 后端 time.Parse 会按绝对时刻处理，对时区无依赖（写入的 UTC 时刻不变）。
 *
 * 设计原则：
 *   - 不硬编码 satelliteId / packageId / paramId；所有 ID 必须来自 PG；
 *   - 拉取失败或空列表时禁用提交按钮，避免写入失败；
 *   - 不跨模块调用其他模块的私有组件，仅复用 interpretation 暴露的只读 API。
 */

type Kind = 'frame' | 'package' | 'param';

export interface MockIngestModalProps {
  open: boolean;
  kind: Kind;
  /** 自定义标题（覆盖默认标题） */
  title?: string;
  /** 自定义提示说明 */
  description?: React.ReactNode;
  /** 关闭弹窗 */
  onClose: () => void;
  /** 录入成功后回调（用于刷新列表） */
  onSuccess?: () => void;
}

/** 生成 ULID 风格 requestId，避免幂等命中。 */
function generateRequestId(): string {
  const ts = Date.now().toString(36).padStart(9, '0');
  const rand = Math.random().toString(36).slice(2, 12).padStart(10, '0');
  return `mock_dc_${ts}_${rand}`;
}

/** 把 ASCII 字符串转成 16 进制字符串（与后端 data 字段的 hex 契约一致）。 */
function asciiToHex(s: string): string {
  let out = '';
  for (let i = 0; i < s.length; i++) {
    out += s.charCodeAt(i).toString(16).padStart(2, '0');
  }
  return out;
}

/** 生成 n 字节的 16 进制字符串（模拟大体积帧数据，默认 1024 字节 = 2048 个 hex 字符）。 */
function hexBytes(n: number): string {
  const out: string[] = [];
  for (let i = 0; i < n; i++) {
    out.push((i & 0xff).toString(16).padStart(2, '0'));
  }
  return out.join('');
}

/**
 * 生成北京时间（UTC+8）ISO 8601 字符串，用于模拟数据 insertTime。
 *
 * 关键：
 *   - `Date.now()` 返回的是「自 UTC 1970-01-01 起的毫秒数」，与时区无关，是绝对时刻。
 *   - 必须先按 UTC 解析这个时刻，再用 `.utcOffset(8)` 把它「显示」为北京时间。
 *     如果直接 `.utcOffset(8)` 而不带 `.utc()`，dayjs 会把绝对时刻当作本地时区
 *     的字面值再 +8 小时，导致不同时区机器上生成的字符串不一致。
 *
 * 例：浏览器在 UTC 机器上，`Date.now()` = 2026-08-04T07:30:45.123Z，
 *     输出 "2026-08-04T15:30:45.123+08:00"（同一绝对时刻的 +08:00 表示）。
 *
 * 后端 `time.Parse(RFC3339Nano)` 会按绝对时刻处理，再 `InsertTime.UTC().Format(...)`
 * 写入 TDengine，物理时刻不变；前端表格再按 +08:00 展示。
 */
function isoNow(baseTs: number, offsetSeconds: number): string {
  return dayjs(baseTs - offsetSeconds * 1000)
    .utc() // 先把 baseTs 当作 UTC 绝对时刻
    .utcOffset(8) // 再按 +08:00 显示
    .format('YYYY-MM-DDTHH:mm:ss.SSS+08:00');
}

const KIND_LABEL: Record<Kind, string> = {
  frame: '帧数据',
  package: '遥测包数据',
  param: '遥测参数数据',
};

const ENDPOINT: Record<Kind, string> = {
  frame: '/api/v1/platform/telemetry/frame/batch',
  package: '/api/v1/platform/telemetry/package/batch',
  param: '/api/v1/platform/telemetry/param/batch',
};

const MockIngestModal: React.FC<MockIngestModalProps> = (props) => {
  const { open, kind, title, description, onClose, onSuccess } = props;

  const [submitting, setSubmitting] = useState(false);
  const [result, setResult] = useState<BatchResponse | null>(null);
  const [requestId, setRequestId] = useState<string>('');

  // 拉取真实 ID 列表（PG 基础数据）
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [satellites, setSatellites] = useState<SatelliteListItem[]>([]);
  const [packages, setPackages] = useState<PackageListItem[]>([]);
  // 用户选中的 ID
  const [selectedSatelliteId, setSelectedSatelliteId] = useState<string | undefined>(
    undefined,
  );
  const [selectedPackageId, setSelectedPackageId] = useState<string | undefined>(
    undefined,
  );
  const [selectedParamId, setSelectedParamId] = useState<string | undefined>(
    undefined,
  );
  // 用于「按卫星选包」「按包选参数」的二级选择
  const [filteredPackages, setFilteredPackages] = useState<PackageListItem[]>([]);
  const [filteredParams, setFilteredParams] = useState<ParamListItem[]>([]);

  // 每次打开重新生成 requestId + 清空结果
  useEffect(() => {
    if (open) {
      setRequestId(generateRequestId());
      setResult(null);
    }
  }, [open]);

  // 打开时只拉「卫星」列表，并默认选中第一颗。
  // 遥测包 / 遥测参数所需的二级、三级列表，由下方「切换卫星 / 切换包」的
  // effect 在选中项变化时自动拉取，从而保证三级联动始终基于「当前选中」的上级。
  useEffect(() => {
    if (!open) return;
    setLoadError(null);
    setResult(null);
    setSelectedSatelliteId(undefined);
    setSelectedPackageId(undefined);
    setSelectedParamId(undefined);
    setPackages([]);
    setFilteredPackages([]);
    setFilteredParams([]);

    setLoading(true);
    listSatellites({ page: 1, page_size: 200 })
      .then((resp) => {
        setSatellites(resp.list || []);
        if (resp.list && resp.list.length > 0) {
          setSelectedSatelliteId(resp.list[0].id);
        }
      })
      .catch((e: any) => {
        setLoadError(e?.message || '加载卫星列表失败');
      })
      .finally(() => setLoading(false));
  }, [open, kind]);

  // 选卫星变化时，重新拉取该卫星下的「遥测包」列表（而非依赖初始旧列表本地过滤），
  // 这样切换卫星后二级/三级联动才能拿到正确的包与参数。
  // package 模式：直接以拉回的包列表作为可选项；
  // param  模式：拉回的包列表用于二级选择，并默认选中第一个包（触发下方参数 effect）。
  useEffect(() => {
    if (kind !== 'package' && kind !== 'param') return;
    if (!selectedSatelliteId) {
      setPackages([]);
      setFilteredPackages([]);
      setSelectedPackageId(undefined);
      return;
    }
    setLoading(true);
    listPackages({ satellite_id: selectedSatelliteId, page: 1, page_size: 500 })
      .then((resp) => {
        const list = resp.list || [];
        setPackages(list);
        setFilteredPackages(list);
        if (kind === 'package') {
          setSelectedPackageId(list.length > 0 ? list[0].id : undefined);
        } else {
          // param 模式：选第一颗包，交由下方 effect 拉参数
          setSelectedPackageId(list.length > 0 ? list[0].id : undefined);
        }
      })
      .catch((e: any) => {
        setLoadError(e?.message || '加载遥测包列表失败');
      })
      .finally(() => setLoading(false));
  }, [selectedSatelliteId, kind]);

  // 选包变化时，重新拉取该包下的「遥测参数」列表（三级联动末端）。
  useEffect(() => {
    if (kind !== 'param') return;
    if (!selectedSatelliteId || !selectedPackageId) {
      setFilteredParams([]);
      setSelectedParamId(undefined);
      return;
    }
    setLoading(true);
    listParams({
      satellite_id: selectedSatelliteId,
      package_id: selectedPackageId,
      page: 1,
      page_size: 500,
    })
      .then((resp) => {
        const list = resp.list || [];
        setFilteredParams(list);
        if (list.length > 0) {
          setSelectedParamId(list[0].id);
        } else {
          setSelectedParamId(undefined);
        }
      })
      .catch((e: any) => {
        setLoadError(e?.message || '加载遥测参数失败');
      })
      .finally(() => setLoading(false));
  }, [selectedPackageId, selectedSatelliteId, kind]);

  // =============================================================
  // 构造 5 条模拟数据
  // =============================================================
  //
  // 入库链路：只传业务编码（satelliteCode / packageCode / paraCode）+ source，
  // 由后端在 PG 中查对应的雪花 ID 后再写入 TDengine 子表 —— 这样前端不再依赖
  // 雪花 ID，避开了 JS number >2^53 精度丢失的问题。
  //
  // 这里通过 selectedXxxId 在已加载的 satellites / filteredPackages / filteredParams
  // 列表中查到对应的完整对象（含 code / source），再拼装 payload。
  const buildMockData = (): any[] | null => {
    const baseTs = Date.now();
    if (kind === 'frame') {
      const sat = satellites.find((s) => s.id === selectedSatelliteId);
      if (!sat) return null;
      const fake = hexBytes(1024);
      return [0, 1, 2, 3, 4].map((i) => ({
        satelliteCode: sat.satelliteCode, // 业务编码
        source: sat.source,                // 来源（AIT = 0）
        insertTime: isoNow(baseTs, 60 - i * 10), // 60s → 20s 前
        satelliteTime: isoNow(baseTs, 60 - i * 10),
        seq: i + 1,
        data: fake,
      }));
    }
    if (kind === 'package') {
      const pkg = filteredPackages.find((p) => p.id === selectedPackageId);
      if (!pkg) return null;
      const fake = asciiToHex('PKG_MOCK_DATA_');
      // 5 条数据，type 交替 0/1（type=0 延时 / type=1 实时）
      return [0, 1, 2, 3, 4].map((i) => ({
        satelliteCode: pkg.satelliteCode,
        packageCode: pkg.packageCode,
        source: pkg.source,
        type: (i % 2) as 0 | 1,
        insertTime: isoNow(baseTs, 60 - i * 10),
        satelliteTime: isoNow(baseTs, 60 - i * 10),
        data: fake,
      }));
    }
    // param
    const param = filteredParams.find((p) => p.id === selectedParamId);
    if (!param) return null;
    // 5 条数据，type 交替 0/1（type=0 延时 / type=1 实时），与 package 一致。
    // 保证弹窗里能看到两类数据都正常写入到 t_param_data_0 / t_param_data_1 子表。
    // satelliteCode 需要从所属包回查，因为 ParamListItem 中只携带 satelliteId
    // 而不携带 satelliteCode；这里通过 filteredPackages 查 satelliteCode。
    const pkg = filteredPackages.find((p) => p.id === param.packageId);
    const satelliteCode = pkg?.satelliteCode ?? '';
    if (!satelliteCode) return null;
    return [0, 1, 2, 3, 4].map((i) => ({
      satelliteCode,
      paraCode: param.paraCode,
      source: param.source,
      type: (i % 2) as 0 | 1,
      insertTime: isoNow(baseTs, 60 - i * 10),
      satelliteTime: isoNow(baseTs, 60 - i * 10),
      data: 10.0 + i * 0.5,
    }));
  };

  const onSubmit = async () => {
    const data = buildMockData();
    if (!data) {
      message.error('请先选择目标 ID');
      return;
    }
    setSubmitting(true);
    try {
      let resp: BatchResponse;
      if (kind === 'frame') {
        resp = await ingestFrameBatch(data, requestId);
      } else if (kind === 'package') {
        resp = await ingestPackageBatch(data, requestId);
      } else {
        resp = await ingestParamBatch(data, requestId);
      }
      setResult(resp);
      const okMsg = `模拟录入完成：${resp.successCount} 成功 / ${resp.failedCount} 失败`;
      if (resp.failedCount === 0) {
        message.success(okMsg);
      } else {
        message.warning(okMsg);
      }
      onSuccess?.();
    } catch (e: any) {
      message.error(`模拟录入失败：${e?.message || '未知错误'}`);
    } finally {
      setSubmitting(false);
    }
  };

  // 禁用提交：拉取中 / 加载失败 / 未选 ID / 5 条数据构造失败 / 已提交过
  const payload = buildMockData();
  const submitDisabled =
    submitting ||
    loading ||
    !!loadError ||
    payload === null ||
    payload.length === 0 ||
    result !== null;

  // 渲染选择器
  const renderSelectors = () => {
    if (loading) {
      return (
        <div style={{ padding: 16, textAlign: 'center' }}>
          <Spin tip="正在从 PG 加载真实 ID 列表…" />
        </div>
      );
    }
    if (loadError) {
      return (
        <Alert
          type="error"
          showIcon
          message="加载 PG 基础数据失败"
          description={loadError}
        />
      );
    }
    if (satellites.length === 0) {
      return (
        <Alert
          type="warning"
          showIcon
          message="PG 中尚无卫星基础数据"
          description="请先在「判读中心 → 卫星同步日志」执行模拟同步，把卫星/包/参数接入到 PG。"
        />
      );
    }

    return (
      <Space direction="vertical" style={{ width: '100%' }} size="small">
        <Space wrap>
          <span style={{ width: 90, color: 'rgba(0,0,0,0.65)' }}>目标卫星：</span>
          <Select
            value={selectedSatelliteId}
            onChange={setSelectedSatelliteId}
            style={{ width: 360 }}
            placeholder="选择 satelliteId"
            options={satellites.map((s) => ({
              value: s.id,
              label: `${s.satelliteName} (${s.satelliteCode}) - ID: ${s.id}`,
            }))}
            showSearch
            optionFilterProp="label"
          />
        </Space>

        {(kind === 'package' || kind === 'param') && (
          <Space wrap>
            <span style={{ width: 90, color: 'rgba(0,0,0,0.65)' }}>目标遥测包：</span>
            <Select
              value={selectedPackageId}
              onChange={setSelectedPackageId}
              style={{ width: 360 }}
              placeholder={
                filteredPackages.length === 0
                  ? '该卫星下暂无遥测包'
                  : '选择 packageId'
              }
              disabled={filteredPackages.length === 0}
              options={filteredPackages.map((p) => ({
                value: p.id,
                label: `${p.packageName} (${p.packageCode}) - ID: ${p.id}`,
              }))}
              showSearch
              optionFilterProp="label"
            />
          </Space>
        )}

        {kind === 'param' && (
          <Space wrap>
            <span style={{ width: 90, color: 'rgba(0,0,0,0.65)' }}>目标遥测参数：</span>
            <Select
              value={selectedParamId}
              onChange={setSelectedParamId}
              style={{ width: 360 }}
              placeholder={
                filteredParams.length === 0
                  ? '该包下暂无参数'
                  : '选择 paramId'
              }
              disabled={filteredParams.length === 0}
              options={filteredParams.map((p) => ({
                value: p.id,
                label: `${p.paraName} (${p.paraCode}) - ID: ${p.id}`,
              }))}
              showSearch
              optionFilterProp="label"
            />
          </Space>
        )}
      </Space>
    );
  };

  return (
    <Modal
      title={title || `模拟${KIND_LABEL[kind]}录入`}
      open={open}
      onCancel={onClose}
      width={800}
      confirmLoading={submitting}
      okText={result ? '已提交' : '提交模拟请求'}
      cancelText="关闭"
      okButtonProps={{ disabled: submitDisabled }}
      onOk={() => {
        if (result) return; // 已提交过：不再允许再次提交
        void onSubmit();
      }}
    >
      <Space direction="vertical" style={{ width: '100%' }} size="middle">
        <Alert
          type="info"
          showIcon
          message={`调用 ${ENDPOINT[kind]} 写入 ${KIND_LABEL[kind]}（基于真实 PG 业务编码 + source 生成 5 条模拟数据，由后端查 ID 后入库）`}
          description={
            description ?? (
              <>
                每次提交会：
                <ul style={{ marginBottom: 0, paddingLeft: 18 }}>
                  <li>
                    从 PG <code>b_satellite / b_package / b_param</code> 读取真实存在的 ID 列表
                  </li>
                  <li>
                    使用上方 Select 选中的目标，自动取对应的
                    <code> satelliteCode / packageCode / paraCode</code> + <code>source</code>
                  </li>
                  <li>
                    基于「当前北京时间 - 60s ~ -20s」生成 5 条递增 insertTime 的模拟数据
                    （输出 ISO 8601 带 +08:00 后缀）
                  </li>
                  <li>
                    遥测包 / 遥测参数模式会同时覆盖 type=0（延时）与 type=1（实时）两类子表
                  </li>
                  <li>
                    后端按 code + source 在 PG 中查到卫星/包/参数 ID，再写入对应的
                    TDengine 子表（t_frame_data / t_package_data / t_param_data）
                  </li>
                </ul>
              </>
            )
          }
        />

        {renderSelectors()}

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
            {payload ? JSON.stringify(payload, null, 2) : '（请先选择目标 ID）'}
          </pre>
        </div>

        {result && (
          <div>
            <b>执行结果：</b>
            <Space size="middle" style={{ marginTop: 8, marginBottom: 8 }} wrap>
              <Statistic
                title="总数 / 成功 / 失败"
                value={result.successCount}
                suffix={`/ ${result.totalCount}`}
                valueStyle={{
                  color: result.failedCount === 0 ? '#52c41a' : '#faad14',
                }}
              />
              <Statistic
                title="状态"
                value={result.status || '-'}
                valueStyle={{
                  color:
                    result.status === 'SUCCESS'
                      ? '#52c41a'
                      : result.status === 'FAILED'
                      ? '#ff4d4f'
                      : '#faad14',
                }}
              />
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
                  copyable={!!result.requestId}
                  style={{ fontSize: 16, fontFamily: 'monospace' }}
                  ellipsis={{ tooltip: result.requestId || '-' }}
                >
                  {result.requestId || '-'}
                </Typography.Text>
              </div>
            </Space>
            {result.results && result.results.length > 0 && (
              <pre
                style={{
                  background: '#f5f5f5',
                  padding: 12,
                  borderRadius: 4,
                  maxHeight: 240,
                  overflow: 'auto',
                  fontSize: 12,
                }}
              >
                {JSON.stringify(result.results, null, 2)}
              </pre>
            )}
          </div>
        )}
      </Space>
    </Modal>
  );
};

export default MockIngestModal;
