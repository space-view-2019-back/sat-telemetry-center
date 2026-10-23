/**
 * 数据判读报告详情页（对齐 sat-telemetry-eval/.../daily-report/DailyReport.tsx）。
 * 路由适配：/reports/detail/:id；返回列表 /reports/list；CSS 用 dailyReport.css；
 * localStorage 命名空间 reports-*。
 */

import React, { useEffect, useLayoutEffect, useMemo, useState } from 'react';
import { history } from '@umijs/max';
import { useParams } from 'react-router-dom';
import {
  Button,
  Table,
  Typography,
  Badge,
  Input,
  Empty,
  Result,
  Spin,
  Tag,
  Alert,
  Splitter,
  message,
  Tooltip,
} from 'antd';
import { ArrowLeftOutlined, DownloadOutlined, SaveOutlined } from '@ant-design/icons';
import type { ColumnsType } from 'antd/es/table';
import dayjs from 'dayjs';
import {
  fetchReportConfigById,
  fetchReportRun,
  fetchReportRunItems,
  fetchReportRunVersionItems,
  saveReportRun,
} from './api';
import { exportDailyReportDocx } from './exportDocx';
import { formatRuleContent } from './ruleFormat';
import { formatReportWindow } from './reportWindow';
import type {
  ParamRuleItem,
  ReportConfig,
  ReportRun,
  ReportRunItem,
  ReportRunVersionItem,
} from './types';
import './dailyReport.css';

const { Text } = Typography;

/** 容器高度变化时测量表格 body 可用高度（扣表头） */
function useTableBodyHeight(el: HTMLElement | null, headerReserve = 47): number {
  const [h, setH] = useState(200);
  useLayoutEffect(() => {
    if (!el) return undefined;
    const measure = () => setH(Math.max(80, el.clientHeight - headerReserve));
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [el, headerReserve]);
  return h;
}

function statusMeta(status?: string): { text: string; color: string } {
  if (status === 'success') return { text: '已完成', color: 'green' };
  if (status === 'failed') return { text: '异常', color: 'red' };
  return { text: '进行中', color: 'blue' };
}

/** 兼容历史运行摘要/明细文案：失败→异常、成功条数→正常条数 */
function formatJudgeWording(text: unknown): string {
  const s = text == null ? '' : String(text);
  if (!s) return s;
  return s
    .replace(/成功\s*(\d+)\s*条，失败\s*(\d+)\s*条/g, '正常 $1 条，异常 $2 条')
    .replace(/关联判读失败/g, '关联判读异常')
    .replace(/指令关联判读失败/g, '指令关联判读异常')
    .replace(/判读未通过/g, '判读异常')
    .replace(/判读失败/g, '判读异常');
}

function formatEventTime(v?: string): string {
  if (!v) return '-';
  const d = dayjs(v);
  return d.isValid() ? d.format('YYYY-MM-DD HH:mm:ss') : v;
}

interface PanelHeadProps {
  title: string;
  count: number;
  unit?: string;
  extra?: React.ReactNode;
}

const PanelHead: React.FC<PanelHeadProps> = ({ title, count, unit = '条', extra }) => (
  <div className="dr-panel-head">
    <span className="dr-panel-title">{title}</span>
    <span className="dr-panel-count">
      {count}
      <em> {unit}</em>
    </span>
    {extra}
  </div>
);

// ===== 指令关联判读异常 =====
interface CommandStatsSectionProps {
  items: ReportRunItem[];
}

const CommandStatsSection: React.FC<CommandStatsSectionProps> = ({ items }) => {
  const [wrapEl, setWrapEl] = useState<HTMLDivElement | null>(null);
  const bodyH = useTableBodyHeight(wrapEl);

  const failedRows = useMemo(() => {
    return items
      .filter((it) => !it.passed && it.cmdCode)
      .map((it, idx) => ({
        index: idx + 1,
        code: it.cmdCode,
        name: it.cmdName,
        paraCode: it.paraCode,
        paraName: it.paraName,
        eventTime: formatEventTime(it.eventTime),
        failReason: formatJudgeWording(it.message),
      }));
  }, [items]);

  const failedColumns: ColumnsType<(typeof failedRows)[0]> = [
    { title: '#', dataIndex: 'index', key: 'index', width: 44, align: 'center' },
    { title: '指令代号', dataIndex: 'code', key: 'code', width: 96, ellipsis: true },
    { title: '指令名称', dataIndex: 'name', key: 'name', width: 120, ellipsis: true },
    { title: '异常时间', dataIndex: 'eventTime', key: 'eventTime', width: 150, ellipsis: true },
    { title: '参数代号', dataIndex: 'paraCode', key: 'paraCode', width: 88, ellipsis: true },
    {
      title: '异常原因',
      dataIndex: 'failReason',
      key: 'failReason',
      ellipsis: true,
      render: (text: string) => <Text type="danger">{text}</Text>,
    },
  ];

  return (
    <div className="dr-panel">
      <PanelHead title="指令关联判读异常" count={failedRows.length} />
      <div className="dr-panel-body" ref={setWrapEl}>
        {failedRows.length > 0 ? (
          <Table
            className="dr-table"
            columns={failedColumns}
            dataSource={failedRows}
            rowKey={(r) => `${r.code}-${r.paraCode}-${r.index}`}
            pagination={false}
            size="middle"
            scroll={{ y: bodyH }}
          />
        ) : (
          <Empty
            className="dr-empty"
            description="无指令关联判读异常"
            image={Empty.PRESENTED_IMAGE_SIMPLE}
          />
        )}
      </div>
    </div>
  );
};

// ===== 星上软件版本统计 =====
interface VersionStatsSectionProps {
  items: ReportRunVersionItem[];
  loading: boolean;
}

const VersionStatsSection: React.FC<VersionStatsSectionProps> = ({ items, loading }) => {
  const [wrapEl, setWrapEl] = useState<HTMLDivElement | null>(null);
  const bodyH = useTableBodyHeight(wrapEl);

  const rows = useMemo(() => {
    return items.map((it, idx) => ({
      index: idx + 1,
      key: `${it.paraCode}-${it.eventTime || ''}-${idx}`,
      softwareName: it.softwareName || it.paraName || it.paraCode || '-',
      category: it.softwareCategory || 'CPU软件',
      paraCode: it.paraCode,
      actualValue: it.actualValue,
      eventTime: it.eventTime,
      remark: it.remark || '',
    }));
  }, [items]);

  const columns: ColumnsType<(typeof rows)[0]> = [
    { title: '#', dataIndex: 'index', key: 'index', width: 44, align: 'center' },
    { title: '软件名称', dataIndex: 'softwareName', key: 'softwareName', ellipsis: true },
    {
      title: '类别',
      dataIndex: 'category',
      key: 'category',
      width: 88,
      render: (v: string) => (
        <Tag color={v === 'FPGA' ? 'purple' : 'blue'} style={{ margin: 0 }}>
          {v}
        </Tag>
      ),
    },
    { title: '参数代号', dataIndex: 'paraCode', key: 'paraCode', width: 88, ellipsis: true },
    {
      title: '出现时间',
      dataIndex: 'eventTime',
      key: 'eventTime',
      width: 168,
      ellipsis: true,
      render: (v: string | undefined) =>
        v && dayjs(v).isValid() ? (
          <Text className="dr-mono">{dayjs(v).format('YYYY-MM-DD HH:mm:ss')}</Text>
        ) : (
          <Text type="secondary">-</Text>
        ),
    },
    {
      title: '实测版本',
      dataIndex: 'actualValue',
      key: 'actualValue',
      width: 120,
      align: 'center',
      ellipsis: true,
      render: (v: string) =>
        v ? <Text strong className="dr-mono">{v}</Text> : <Text type="secondary">无遥测</Text>,
    },
  ];

  return (
    <div className="dr-panel">
      <PanelHead title="星上软件版本统计" count={rows.length} unit="条" />
      <div className="dr-panel-body" ref={setWrapEl}>
        <Table
          className="dr-table"
          columns={columns}
          dataSource={rows}
          rowKey="key"
          loading={loading}
          pagination={false}
          size="middle"
          scroll={{ y: bodyH }}
          locale={{ emptyText: items.length === 0 ? '未配置版本统计项' : '无匹配项' }}
        />
      </div>
    </div>
  );
};

const REMARK_MAX_LEN = 200;

const remarksStorageKey = (runId: string) => `reports-remarks:${runId}`;

function readRemarkOverrides(runId: string): Record<string, string> {
  try {
    const raw = localStorage.getItem(remarksStorageKey(runId));
    if (!raw) return {};
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
    const out: Record<string, string> = {};
    for (const [k, v] of Object.entries(parsed as Record<string, unknown>)) {
      if (typeof v === 'string') out[k] = v;
    }
    return out;
  } catch {
    return {};
  }
}

function applyRemarkOverrides(
  list: ReportRunItem[],
  overrides: Record<string, string>,
): ReportRunItem[] {
  if (Object.keys(overrides).length === 0) return list;
  return list.map((it) =>
    Object.prototype.hasOwnProperty.call(overrides, it.itemGUID)
      ? { ...it, remark: overrides[it.itemGUID] ?? '' }
      : it,
  );
}

// ===== 重要参数监视结果 =====
interface MonitorParamsSectionProps {
  items: ReportRunItem[];
  run: ReportRun | null;
  loading: boolean;
  onRemarkChange?: (itemGUID: string, remark: string) => void;
}

const MonitorParamsSection: React.FC<MonitorParamsSectionProps> = ({
  items,
  run,
  loading,
  onRemarkChange,
}) => {
  const [wrapEl, setWrapEl] = useState<HTMLDivElement | null>(null);
  const bodyH = useTableBodyHeight(wrapEl);

  const displayParams = useMemo(() => {
    return items.map((rule, idx) => {
      const min = parseFloat(rule.values?.VALUE02 ?? '');
      const max = parseFloat(rule.values?.VALUE03 ?? '');
      const hasRange = rule.algorithmName === '区间范围' && !Number.isNaN(min) && !Number.isNaN(max);
      return {
        index: idx + 1,
        itemGUID: rule.itemGUID,
        code: rule.paraCode,
        name: rule.paraName
          ? rule.paraUnit
            ? `${rule.paraName}（${rule.paraUnit}）`
            : rule.paraName
          : rule.paraCode,
        normalRange: formatRuleContent(rule as ParamRuleItem),
        actualValue: rule.actualValue || '-',
        actualMin: hasRange ? min : null,
        actualMax: hasRange ? max : null,
        isNormal: rule.passed,
        remark: rule.remark || '',
      };
    });
  }, [items]);

  const columns: ColumnsType<(typeof displayParams)[0]> = [
    { title: '#', dataIndex: 'index', key: 'index', width: 44, align: 'center' },
    { title: '参数代号', dataIndex: 'code', key: 'code', width: 96, ellipsis: true },
    { title: '参数名称', dataIndex: 'name', key: 'name', width: 160, ellipsis: true },
    { title: '正常范围', dataIndex: 'normalRange', key: 'normalRange', width: 120, align: 'center', ellipsis: true },
    {
      title: '实测值',
      dataIndex: 'actualValue',
      key: 'actualValue',
      width: 140,
      align: 'center',
      render: (text: string, record) => {
        if (!text || text === '-') return text;
        if (record.actualMin === null || record.actualMax === null) {
          return <span className="dr-mono">{text}</span>;
        }
        const { actualMin: normalMin, actualMax: normalMax } = record;
        // 越界统一标红（偏低/偏高都是异常）；支持负号与 "a ~ b" 实测范围
        const outColor = '#f5222d';
        const getColor = (v: number) => {
          if (normalMin !== null && v < normalMin) return outColor;
          if (normalMax !== null && v > normalMax) return outColor;
          return undefined;
        };
        // formatSeriesRange 输出 "min ~ max"，两端均可为负数
        const match = text.match(/^(-?\d+(?:\.\d+)?)\s*~\s*(-?\d+(?:\.\d+)?)$/);
        if (!match) {
          const v = parseFloat(text);
          if (Number.isNaN(v)) return text;
          const color = getColor(v);
          return (
            <span className="dr-mono" style={color ? { color, fontWeight: 600 } : undefined}>
              {text}
            </span>
          );
        }
        const a = parseFloat(match[1]);
        const b = parseFloat(match[2]);
        if (Number.isNaN(a) || Number.isNaN(b)) return text;
        const colorA = getColor(a);
        const colorB = getColor(b);
        return (
          <span className="dr-mono">
            <span style={colorA ? { color: colorA, fontWeight: 600 } : undefined}>{match[1]}</span>
            {' ~ '}
            <span style={colorB ? { color: colorB, fontWeight: 600 } : undefined}>{match[2]}</span>
          </span>
        );
      },
    },
    {
      title: '状态',
      dataIndex: 'isNormal',
      key: 'isNormal',
      width: 72,
      align: 'center',
      render: (normal: boolean) =>
        normal ? <Badge status="success" text="正常" /> : <Badge status="error" text="异常" />,
    },
    {
      title: '备注',
      dataIndex: 'remark',
      key: 'remark',
      width: 160,
      render: (_: string, record) => (
        <Input
          className="dr-editable-input"
          value={record.remark}
          maxLength={REMARK_MAX_LEN}
          placeholder="填写备注…"
          onChange={(e) => onRemarkChange?.(record.itemGUID, e.target.value)}
        />
      ),
    },
  ];

  return (
    <div className="dr-panel">
      <PanelHead
        title="重要参数监视结果"
        count={displayParams.length}
        unit="条"
        extra={
          run ? (
            <Text type="secondary" className="dr-panel-extra">
              勾选 {run.enabledRules}/{run.totalRules}
              {run.status === 'running' ? ' · 进行中' : ''}
            </Text>
          ) : null
        }
      />
      <div className="dr-panel-body" ref={setWrapEl}>
        <Table
          className="dr-table"
          columns={columns}
          dataSource={displayParams}
          rowKey="itemGUID"
          loading={loading}
          pagination={false}
          size="middle"
          rowClassName={(record) => (record.isNormal ? '' : 'row-abnormal')}
          scroll={{ x: 900, y: bodyH }}
          locale={{ emptyText: '暂无判读明细' }}
        />
      </div>
    </div>
  );
};

// ===== 主报告组件 =====
const DailyReportPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const [run, setRun] = useState<ReportRun | null>(null);
  const [items, setItems] = useState<ReportRunItem[]>([]);
  const [versionItems, setVersionItems] = useState<ReportRunVersionItem[]>([]);
  const [config, setConfig] = useState<ReportConfig | null>(null);
  const [loading, setLoading] = useState(true);
  const [itemsLoading, setItemsLoading] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [notFound, setNotFound] = useState(false);
  const [conclusionText, setConclusionText] = useState('');
  const [conclusionTouched, setConclusionTouched] = useState(false);

  const conclusionStorageKey = (runId: string) => `reports-conclusion:${runId}`;

  const loadRunData = async (runId: string, silent = false) => {
    if (!silent) setLoading(true);
    try {
      const [runData, itemsData, versionData] = await Promise.all([
        fetchReportRun(runId),
        fetchReportRunItems(runId),
        fetchReportRunVersionItems(runId),
      ]);
      if (!runData) {
        setNotFound(true);
        setRun(null);
        setItems([]);
        setVersionItems([]);
        return;
      }
      setRun(runData);
      setItems(applyRemarkOverrides(itemsData?.items || [], readRemarkOverrides(runId)));
      setVersionItems(versionData?.items || []);
      setNotFound(false);
      if (runData.configId) {
        fetchReportConfigById(runData.configId)
          .then((cfg) => setConfig(cfg))
          .catch(() => setConfig(null));
      } else {
        setConfig(null);
      }
    } catch {
      setRun(null);
      setItems([]);
      setVersionItems([]);
      setConfig(null);
      setNotFound(true);
    } finally {
      if (!silent) setLoading(false);
      setItemsLoading(false);
    }
  };

  const handleExportDocx = async () => {
    if (!run) return;
    setExporting(true);
    try {
      await exportDailyReportDocx({
        run,
        items,
        versionItems,
        config,
        conclusion: conclusionText,
      });
      message.success('DOCX 已开始下载');
    } catch (err) {
      message.error(err instanceof Error ? err.message : '导出失败');
    } finally {
      setExporting(false);
    }
  };

  const clearLocalDrafts = (runId: string) => {
    try {
      localStorage.removeItem(conclusionStorageKey(runId));
      localStorage.removeItem(remarksStorageKey(runId));
    } catch {
      // ignore
    }
  };

  const handleSave = async () => {
    if (!run) return;
    if (run.status === 'running') {
      message.warning('报告正在运行中，请完成后再保存');
      return;
    }
    setSaving(true);
    try {
      const res = await saveReportRun(run.id, {
        conclusion: conclusionText,
        itemRemarks: items.map((it) => ({
          itemGUID: it.itemGUID,
          remark: it.remark || '',
        })),
      });
      if (res?.run) {
        setRun(res.run);
      } else {
        setRun((prev) => (prev ? { ...prev, conclusion: conclusionText } : prev));
      }
      clearLocalDrafts(run.id);
      setConclusionTouched(true);
      message.success('报告已保存');
    } catch (err) {
      message.error(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSaving(false);
    }
  };

  useEffect(() => {
    if (!id) {
      setNotFound(true);
      setLoading(false);
      return;
    }
    loadRunData(id);
  }, [id]);

  // ESC 返回报告列表（与页头返回按钮一致）
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      e.preventDefault();
      history.push('/reports/list');
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  useEffect(() => {
    if (!id || run?.status !== 'running') return undefined;
    const timer = window.setInterval(() => {
      setItemsLoading(true);
      loadRunData(id, true);
    }, 3000);
    return () => window.clearInterval(timer);
  }, [id, run?.status]);

  const summary = useMemo(() => {
    const failedCmd = items.filter((it) => !it.passed && it.cmdCode).length;
    const paramNormal = items.filter((it) => it.passed).length;
    const paramAbnormal = items.length - paramNormal;
    const passRate =
      items.length > 0 ? Math.round((paramNormal / items.length) * 1000) / 10 : 100;
    return { failedCmd, paramNormal, paramAbnormal, passRate, total: items.length };
  }, [items]);

  const autoConclusion = useMemo(() => {
    if (!run) return '';
    const sat = run.satelliteName || '卫星';
    if (summary.failedCmd === 0 && summary.paramAbnormal === 0) {
      return `${sat}关联判读异常 0 条，重要参数监视结果 100% 正常。`;
    }
    const failHint =
      summary.failedCmd > 0 ? `关联判读异常 ${summary.failedCmd} 条` : '关联判读异常 0 条';
    const abnormalHint =
      summary.paramAbnormal > 0 ? `，其中 ${summary.paramAbnormal} 项超限` : '';
    return `${sat}${failHint}；参数正常率 ${summary.passRate}%${abnormalHint}。`;
  }, [run, summary]);

  // 首次加载：本地草稿 > 已保存结论 > 自动汇总
  useEffect(() => {
    if (!run?.id) return;
    setConclusionTouched(false);
    try {
      const draft = localStorage.getItem(conclusionStorageKey(run.id));
      if (draft != null && draft !== '') {
        setConclusionText(draft);
        setConclusionTouched(true);
        return;
      }
    } catch {
      // ignore storage errors
    }
    const saved = (run.conclusion || '').trim();
    if (saved) {
      setConclusionText(run.conclusion || '');
      setConclusionTouched(true);
      return;
    }
    setConclusionText(autoConclusion);
  }, [run?.id]);

  // 数据刷新且用户未手改、亦无服务端结论时，跟随自动结论
  useEffect(() => {
    if (!conclusionTouched && !(run?.conclusion || '').trim()) {
      setConclusionText(autoConclusion);
    }
  }, [autoConclusion, conclusionTouched, run?.conclusion]);

  const handleConclusionChange = (value: string) => {
    setConclusionTouched(true);
    setConclusionText(value);
    if (run?.id) {
      try {
        localStorage.setItem(conclusionStorageKey(run.id), value);
      } catch {
        // ignore
      }
    }
  };

  const handleRemarkChange = (itemGUID: string, remark: string) => {
    setItems((prev) =>
      prev.map((it) => (it.itemGUID === itemGUID ? { ...it, remark } : it)),
    );
    if (!run?.id) return;
    try {
      const overrides = readRemarkOverrides(run.id);
      overrides[itemGUID] = remark;
      localStorage.setItem(remarksStorageKey(run.id), JSON.stringify(overrides));
    } catch {
      // ignore
    }
  };

  if (loading) {
    return (
      <div className="dr-page dr-page--center">
        <Spin size="large" />
      </div>
    );
  }

  if (notFound || !run) {
    return (
      <div className="dr-page dr-page--center">
        <Result
          status="404"
          title="报告不存在"
          subTitle={`找不到 ID 为 "${id}" 的报告运行记录`}
          extra={
            <Button type="primary" onClick={() => history.push('/reports/list')}>
              返回列表
            </Button>
          }
        />
      </div>
    );
  }

  const st = statusMeta(run.status);
  const reportTitle = `${run.satelliteName || run.configName || '卫星'}每日数据判读总结报告`;
  const testStage =
    config?.periodDays && config.periodDays > 0
      ? `周期 ${config.periodDays} 天`
      : run.configName || '每日判读';

  return (
    <div className="dr-page">
      {/* 页头：对齐报告配置页单行导航 */}
      <header className="dr-header">
        <div className="dr-header-main">
          <button
            type="button"
            className="dr-back"
            title="按 Esc 返回报告列表"
            onClick={() => history.push('/reports/list')}
          >
            <ArrowLeftOutlined />
            返回报告列表
            <kbd className="dr-back-kbd">Esc</kbd>
          </button>
          <span className="dr-header-sep" aria-hidden />
          <div className="dr-title-block">
            <Tooltip title={reportTitle}>
              <h1 className="dr-title">{reportTitle}</h1>
            </Tooltip>
            <Tag color={st.color}>{st.text}</Tag>
            {[
              testStage,
              config?.owner?.trim() || '',
              config?.periodDays
                ? formatReportWindow(run.startedAt, config.periodDays)
                : '',
            ]
              .filter(Boolean)
              .map((text) => (
                <span key={text} className="dr-meta-item">
                  {text}
                </span>
              ))}
          </div>
        </div>
        <div className="dr-header-actions">
          <Button
            icon={<SaveOutlined />}
            loading={saving}
            disabled={run.status === 'running'}
            onClick={handleSave}
          >
            保存
          </Button>
          <Button
            type="primary"
            icon={<DownloadOutlined />}
            loading={exporting}
            onClick={handleExportDocx}
          >
            导出
          </Button>
        </div>
      </header>

      {run.message && (
        <Alert
          className="dr-alert"
          type={run.status === 'success' ? 'success' : run.status === 'failed' ? 'error' : 'info'}
          message={formatJudgeWording(run.message)}
          banner
          closable
        />
      )}

      <div className="dr-body">
        <Splitter layout="vertical" className="dr-split-v">
          <Splitter.Panel defaultSize="58%" min="32%">
            <MonitorParamsSection
              items={items}
              run={run}
              loading={itemsLoading}
              onRemarkChange={handleRemarkChange}
            />
          </Splitter.Panel>
          <Splitter.Panel min="24%">
            <Splitter layout="horizontal" className="dr-split-h">
              <Splitter.Panel defaultSize="48%" min="28%">
                <VersionStatsSection
                  items={versionItems}
                  loading={itemsLoading}
                />
              </Splitter.Panel>
              <Splitter.Panel min="28%">
                <CommandStatsSection items={items} />
              </Splitter.Panel>
            </Splitter>
          </Splitter.Panel>
        </Splitter>
      </div>

      <footer className="dr-conclusion">
        <div className="dr-conclusion-head">
          <span className="dr-conclusion-title">结论</span>
          <span className="dr-conclusion-hint">可编辑 · 点击保存写入报告</span>
        </div>
        <Input.TextArea
          className="dr-editable-input"
          value={conclusionText}
          onChange={(e) => handleConclusionChange(e.target.value)}
          placeholder="填写测试结论…"
          autoSize={{ minRows: 2, maxRows: 3 }}
        />
      </footer>
    </div>
  );
};

export default DailyReportPage;
