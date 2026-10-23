/**
 * 报告配置页（对齐 sat-telemetry-eval/.../daily-report/RuleConfigPage.tsx）。
 * 路由：/reports/config；返回列表 /reports/list。
 * import 相对路径指向 ../api|store|types|ruleFormat；judge/satellite 走 @/modules。
 */

import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Empty,
  Input,
  InputNumber,
  List,
  message,
  Modal,
  Popconfirm,
  Segmented,
  Select,
  Space,
  Spin,
  Switch,
  Table,
  Tag,
  TimePicker,
  Tooltip,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import dayjs from 'dayjs';
import {
  ArrowLeftOutlined,
  DeleteOutlined,
  ExclamationCircleOutlined,
  PlayCircleOutlined,
  PlusOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons';
import { history } from '@umijs/max';
import { fetchParaClasses } from '@/modules/judge/api';
import type { ParaClassGroup } from '@/modules/judge/types';
import {
  createReportConfig,
  deleteReportConfig,
  fetchReportConfigs,
  fetchReportRuns,
  fetchReportTask,
  saveReportTask,
  triggerReportTask,
  updateReportConfig,
} from '../api';
import { listJudgeRulesApi, type RuleListItem } from '@/platform/services/judge';
import { useRuleOverrideStore } from '../store';
import { useSatelliteStore } from '@/modules/satellite/store';
import type { ConfigItemDetail, ParamRuleItem, ReportConfig, ReportRun, ReportTask } from '../types';
import VersionConfigSection from './VersionConfigSection';
import type { VersionConfigSectionHandle } from './VersionConfigSection';
import './RuleConfigPage.css';

const { Text } = Typography;

// ===== 定时任务表达式（日程由报告周期派生，见「定时任务周期派生」helper 区；服务端 cronParser 权威校验，接受 5/6 段） =====
/** 5 段（分 时 日 月 周）或 6 段（秒 分 时 日 月 周）cron 粗校验（权威校验在后端） */
const CRON_SHAPE_REGEX = /^(\S+\s+){4,5}\S+$/;

// ===== 报告周期预设（前端预设 → 天数，服务端权威校验 1~365） =====
const PERIOD_PRESETS = [
  { label: '每天', value: 1 },
  { label: '三天', value: 3 },
  { label: '五天', value: 5 },
  { label: '近一周', value: 7 },
  { label: '一个月', value: 30 },
  { label: '三个月', value: 90 },
];
/** 新建默认周期 = 近一周（与 DB DEFAULT 7 一致，存量数据迁移后同显示） */
const DEFAULT_PERIOD_DAYS = 7;
const CUSTOM_PERIOD = 'custom';

/** 周期天数 → 展示文案（预设还原为中文，其余原样 "N 天"） */
function periodToLabel(days: number): string {
  const hit = PERIOD_PRESETS.find((p) => p.value === days);
  return hit ? hit.label : `${days} 天`;
}

/** 周期天数 → Segmented 模式（命中预设还原，否则自定义） */
function periodModeOf(days: number): number | string {
  return PERIOD_PRESETS.some((p) => p.value === days) ? days : CUSTOM_PERIOD;
}

/** 解析周期天数：预设直接取值；自定义校验范围（无效 → null，调用方提示拦截） */
function resolvePeriodDays(mode: number | string, customDays: number | null): number | null {
  if (mode !== CUSTOM_PERIOD) return Number(mode);
  if (customDays == null || !Number.isInteger(customDays)) return null;
  if (customDays < 1 || customDays > 365) return null;
  return customDays;
}

// ===== 定时任务周期派生（报告周期 → 调度类型 → 6 段含秒 cron；服务端 cronParser 权威校验，兼容存量 5 段回显） =====
// 语义约束核对 robfig/cron v3.0.1 源码：日字段 */N 按每月 1 日起步进（跨月重置）；
// 日+周均受限为 OR、任一为 * 为 AND（月度「日=D 周=*」语义正确）；日 29-31 遇短月整月跳过（cron 不 clamp）
/** 调度类型（由报告周期唯一决定） */
type ScheduleKind = 'daily' | 'every-n-days' | 'weekly' | 'monthly' | 'quarterly' | 'yearly';

/** auto 模式控件状态（time 恒 'HH:mm:ss'；dow 0-6 sun=0；dom 1-31；month 1-12） */
interface ScheduleState {
  time: string;
  dow: number;
  dom: number;
  month: number;
}

/** 默认日程：08:00:00（对齐既有早班惯例）/ 周一 / 1 日 / 1 月 */
const DEFAULT_SCHEDULE: ScheduleState = { time: '08:00:00', dow: 1, dom: 1, month: 1 };

/** 星期数字 → 文案（sun=0 对齐 cron 周字段） */
const DOW_LABELS = ['日', '一', '二', '三', '四', '五', '六'];

/** 周期分档：1→每天 / 7→每周 / 28~79→每月 / 80~359→每季度 / ≥360→每年 / 其余→每N天 */
function scheduleKindOf(periodDays: number): ScheduleKind {
  if (periodDays === 1) return 'daily';
  if (periodDays === 7) return 'weekly';
  if (periodDays >= 28 && periodDays <= 79) return 'monthly';
  if (periodDays >= 80 && periodDays <= 359) return 'quarterly';
  if (periodDays >= 360) return 'yearly';
  return 'every-n-days';
}

/** 派生 6 段含秒 cron（字段序：秒 分 时 日 月 周；秒取 time 第三段，缺失防御补 '00'） */
function buildScheduleCron(kind: ScheduleKind, periodDays: number, s: ScheduleState): string {
  const [hh, mm, ss = '00'] = s.time.split(':');
  switch (kind) {
    case 'daily':
      return `${ss} ${mm} ${hh} * * *`;
    case 'every-n-days':
      return `${ss} ${mm} ${hh} */${periodDays} * *`;
    case 'weekly':
      return `${ss} ${mm} ${hh} * * ${s.dow}`;
    case 'monthly':
      return `${ss} ${mm} ${hh} ${s.dom} * *`;
    case 'quarterly':
      return `${ss} ${mm} ${hh} ${s.dom} 1,4,7,10 *`;
    case 'yearly':
      return `${ss} ${mm} ${hh} ${s.dom} ${s.month} *`;
  }
}

/** 模板匹配解析：接受 5 段（存量，秒位补 0）与 6 段（新格式）；命中返回 state（未用字段填默认），
 *  不匹配 → null（调用方回落自定义模式） */
function parseScheduleCron(expr: string, kind: ScheduleKind, periodDays: number): ScheduleState | null {
  const f = expr.trim().split(/\s+/);
  if (f.length !== 5 && f.length !== 6) return null;
  // 双格式归一化：6 段首字段为秒，5 段无秒字段（补 0）
  const sec = f.length === 6 ? f[0] : '0';
  const [fMin, fHour, fDom, fMonth, fDow] = f.length === 6 ? f.slice(1) : f;
  // 秒/分/时字段须为纯数字（拒步进/列表/范围等非派生公式形态）
  if (!/^\d+$/.test(sec) || !/^\d+$/.test(fMin) || !/^\d+$/.test(fHour)) return null;
  const se = Number(sec);
  const m = Number(fMin);
  const h = Number(fHour);
  if (se > 59 || m > 59 || h > 23) return null;
  const s: ScheduleState = {
    ...DEFAULT_SCHEDULE,
    time: `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}:${String(se).padStart(2, '0')}`,
  };
  // 单值数字字段解析（越界/非数字 → null）
  const intField = (v: string, min: number, max: number): number | null => {
    if (!/^\d+$/.test(v)) return null;
    const n = Number(v);
    return n >= min && n <= max ? n : null;
  };
  switch (kind) {
    case 'daily':
      return fDom === '*' && fMonth === '*' && fDow === '*' ? s : null;
    case 'every-n-days':
      return fDom === `*/${periodDays}` && fMonth === '*' && fDow === '*' ? s : null;
    case 'weekly': {
      if (fDom !== '*' || fMonth !== '*') return null;
      const dow = intField(fDow, 0, 6);
      return dow == null ? null : { ...s, dow };
    }
    case 'monthly': {
      if (fMonth !== '*' || fDow !== '*') return null;
      const dom = intField(fDom, 1, 31);
      return dom == null ? null : { ...s, dom };
    }
    case 'quarterly': {
      if (fMonth !== '1,4,7,10' || fDow !== '*') return null;
      const dom = intField(fDom, 1, 31);
      return dom == null ? null : { ...s, dom };
    }
    case 'yearly': {
      if (fDow !== '*') return null;
      const dom = intField(fDom, 1, 31);
      const month = intField(fMonth, 1, 12);
      return dom == null || month == null ? null : { ...s, dom, month };
    }
  }
}

/** 展示文案：按周期模板还原语义（如「每周一 08:00」），不匹配回退原表达式 */
function scheduleToLabel(expr: string, periodDays: number): string {
  const kind = scheduleKindOf(periodDays);
  const s = parseScheduleCron(expr, kind, periodDays);
  if (!s) return expr;
  switch (kind) {
    case 'daily':
      return `每天 ${s.time}`;
    case 'every-n-days':
      return `每 ${periodDays} 天 ${s.time}`;
    case 'weekly':
      return `每周${DOW_LABELS[s.dow]} ${s.time}`;
    case 'monthly':
      return `每月 ${s.dom} 日 ${s.time}`;
    case 'quarterly':
      return `每季度(1/4/7/10月) ${s.dom} 日 ${s.time}`;
    case 'yearly':
      return `每年 ${s.month} 月 ${s.dom} 日 ${s.time}`;
  }
}

// ===== 参数规则管理弹窗（近全屏工作区：勾选即暂存） =====
// 数据源：GET /api/v1/judge/rules?satelliteId=&page=1&page_size=100000（一次拉齐，无前端分页）
const MANAGE_FETCH_SIZE = 100000;

// 弹窗默认参数包所属分类：遥测判读以星上参数为主，打开即定位"星上"tab 并选中其首包；
// 库中无该分类时自动回退第一个非空分类（左栏仅辅助导航，规则列表不按包过滤）
const MANAGE_DEFAULT_SYS_CLASS = '星上';

/** 新判读规则在配置勾选项里的包归属哨兵（无 B_PARA_CLASS） */
const JUDGE_RULE_PKG = 'judge';

// 弹窗规则表格定宽列（虚拟滚动；对齐 /judge/rules 列表）：
// 勾选 48 + 序号 64 + 规则编码(动态) + 规则名称 200 + 目标卫星 140 + 备注 160 + 操作 60；
// 判读条件列按容器实测宽度吸收剩余空间
const MANAGE_SELECT_COL_W = 48;
/** 除「规则编码」外其余定宽列合计（规则编码宽度运行时按内容测算） */
const MANAGE_FIXED_COLS_EXCEPT_CODE = MANAGE_SELECT_COL_W + 64 + 200 + 140 + 160 + 60;

/** 测量文本像素宽度（与规则编码 <code> 12px 等宽字体对齐） */
let _measureCanvas: HTMLCanvasElement | null = null;
function measureTextPx(text: string, font = '12px ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace'): number {
  if (typeof document === 'undefined') return text.length * 8;
  if (!_measureCanvas) _measureCanvas = document.createElement('canvas');
  const ctx = _measureCanvas.getContext('2d');
  if (!ctx) return text.length * 8;
  ctx.font = font;
  return Math.ceil(ctx.measureText(text).width);
}

/**
 * 从当前配置解析 PG 卫星主键（/api/v1/judge/rules?satelliteId）。
 * 优先 parentGUID 命中 satellites.id；否则按 satelliteCode / satelliteName 反查。
 */
function resolveConfigSatelliteId(
  cfg: ReportConfig,
  satellites: { id: string; satelliteName: string; satelliteCode: string }[],
): string | undefined {
  if (cfg.parentGUID && satellites.some((s) => s.id === cfg.parentGUID)) {
    return cfg.parentGUID;
  }
  if (cfg.styleCode) {
    const byCode = satellites.find((s) => s.satelliteCode && s.satelliteCode === cfg.styleCode);
    if (byCode) return byCode.id;
  }
  if (cfg.satelliteName) {
    const byName = satellites.find((s) => s.satelliteName === cfg.satelliteName);
    if (byName) return byName.id;
  }
  return undefined;
}

/** RuleListItem → ParamRuleItem（勾选主键用 rule.id 作为 itemGUID） */
function judgeRuleToParamRule(r: RuleListItem): ParamRuleItem {
  return {
    itemGUID: r.id,
    paraCode: r.ruleCode,
    paraName: r.ruleName,
    paraUnit: '',
    paraClassGUID: JUDGE_RULE_PKG,
    algorithmGUID: '',
    algorithmName: r.status || '',
    judgeGUID: '',
    judgeCode: r.ruleCode,
    // 复用 cmdCode 承载目标卫星代号，供弹窗「目标卫星」列展示
    cmdCode: r.satelliteCode || '',
    cmdName: '',
    timeout: '',
    isEftSeq: '',
    prenexFlag: '',
    values: {},
    itemDesc: r.readableExpression || '',
    orderBy: String(r.priority ?? ''),
  };
}

/**
 * 02 区「最近」仅展示任务执行成败（非判读正常/异常）。
 * lastStatus=failed 且摘要为「规则判读完成…」表示任务已跑完（仅规则有异常）→ 仍算执行成功。
 */
function isRunExecSuccess(status: string, message?: string): boolean {
  if (status === 'success') return true;
  return status === 'failed' && !!message?.includes('规则判读完成');
}

function recentExecBadge(
  status: string,
  message?: string,
): 'success' | 'error' | 'processing' | 'default' {
  if (status === 'running') return 'processing';
  if (isRunExecSuccess(status, message)) return 'success';
  if (status === 'failed') return 'error';
  return 'default';
}

function recentExecLabel(status: string, message?: string): string {
  if (status === 'running') return '执行中';
  if (!status) return '未运行';
  if (isRunExecSuccess(status, message)) return '执行成功';
  if (status === 'failed') return '执行失败';
  return status;
}

/** ParamRuleItem → ConfigItemDetail（添加进配置时补 remark/exists） */
function toDetail(r: ParamRuleItem): ConfigItemDetail {
  return { ...r, remark: '', exists: true };
}

// ===== 立即执行运行态（本地乐观态驱动 02 区运行面板与左栏状态点；后端状态异步落库） =====
/** 运行阶段：idle=常规 / running=执行中 / success|failed=终态驻留后回落 */
type RunPhase = 'idle' | 'running' | 'success' | 'failed';

/** 轮询任务状态周期（ms） */
const RUN_POLL_INTERVAL = 2000;
/** 轮询次数上限（约 3 分钟），防止任务卡死导致无限轮询 */
const RUN_POLL_MAX = 90;
/** 终态面板驻留时长（ms），随后回落常规态 */
const RUN_RESULT_HOLD_MS = 8000;
/** 新旧运行判定容差（ms）：服务端时钟轻微偏差下不误判终态归属 */
const RUN_CLOCK_TOLERANCE_MS = 5000;

/** 开发态：立即执行轮询日志（控制台查看每次请求原因） */
const RUN_POLL_DEBUG = process.env.NODE_ENV === 'development';

function logRunPoll(phase: string, detail: Record<string, unknown>) {
  if (!RUN_POLL_DEBUG) return;
  console.info(`[DailyReport/立即执行] ${phase}`, detail);
}

/** 解析 RFC3339/ISO 时间戳为 ms，失败返回 NaN */
function parseRunTimeMs(value?: string): number {
  if (!value) return NaN;
  const ms = Date.parse(value);
  return Number.isFinite(ms) ? ms : NaN;
}

/** 运行/任务时间是否不早于本次触发起点（含容差） */
function isRunStartedAfter(timeMs: number, runStartMs: number): boolean {
  return Number.isFinite(timeMs) && timeMs >= runStartMs - RUN_CLOCK_TOLERANCE_MS;
}

/** 秒数 → mm:ss（等宽数字展示） */
function fmtElapsed(totalSec: number): string {
  const m = Math.floor(totalSec / 60);
  const s = totalSec % 60;
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

/** 报告周期选择器（Segmented 预设 + 自定义天数；01 配置信息表单用） */
const PeriodPicker: React.FC<{
  mode: number | string;
  customDays: number | null;
  onModeChange: (mode: number | string) => void;
  onCustomDaysChange: (days: number | null) => void;
}> = ({ mode, customDays, onModeChange, onCustomDaysChange }) => (
  <Space wrap size={6}>
    <Segmented
      options={[
        ...PERIOD_PRESETS.map((p) => ({ label: p.label, value: p.value })),
        { label: '自定义', value: CUSTOM_PERIOD },
      ]}
      value={mode}
      onChange={(val) => onModeChange(typeof val === 'number' ? val : CUSTOM_PERIOD)}
    />
    {mode === CUSTOM_PERIOD && (
      // antd 已弃用 InputNumber addonAfter（v6 迁移指南：改用 Space.Compact），
      // 此处以 Space + 单位文本替代，版本无关且最简
      <Space size={4}>
        <InputNumber
          min={1}
          max={365}
          precision={0}
          placeholder="1~365"
          style={{ width: 110 }}
          value={customDays}
          onChange={(v) => onCustomDaysChange(typeof v === 'number' ? v : null)}
        />
        <Text type="secondary">天</Text>
      </Space>
    )}
  </Space>
);

// ===== 主页面：主页即配置区 —— 左栏配置列表 + 右栏配置卡（01 配置信息 / 02 定时任务 / 03 参数规则摘要） =====
// 参数的浏览 / 添加 / 移除 / 备注全部在「参数规则管理」近全屏弹窗中完成（包单选 + 勾选即暂存 + 保存条统一提交）
const RuleConfigPage: React.FC = () => {
  const {
    overrides,
    baseline,
    dirtyCount,
    loadConfigItems,
    addItems,
    removeItem,
    updateRemark,
    saveOverrides,
    resetDirty,
  } = useRuleOverrideStore();

  // 卫星列表（新建配置 Modal 的数据源；来自 platform/satellites）
  const satellites = useSatelliteStore((s) => s.satellites);
  const satelliteLoading = useSatelliteStore((s) => s.loading);
  const fetchSatellites = useSatelliteStore((s) => s.fetchSatellites);

  // ===== 配置列表 =====
  const [configs, setConfigs] = useState<ReportConfig[]>([]);
  const [configsLoading, setConfigsLoading] = useState(false);
  const [selectedConfigId, setSelectedConfigId] = useState('');
  const selectedConfig = useMemo(
    () => configs.find((c) => c.id === selectedConfigId) || null,
    [configs, selectedConfigId],
  );
  // 切换守卫：目标配置 ID（dirty 时先弹确认）
  const [switchGuardId, setSwitchGuardId] = useState('');

  // ===== 定时任务 =====
  const [task, setTask] = useState<ReportTask | null>(null);
  const [taskSaving, setTaskSaving] = useState(false);
  /** 启用开关本地暂存；点顶部「保存配置」才落库 */
  const [taskEnabled, setTaskEnabled] = useState(false);
  const [triggering, setTriggering] = useState(false);
  const [customCron, setCustomCron] = useState('');
  // ===== 日程控件态（auto=周期驱动派生 cron；custom=自定义表达式逃生通道） =====
  const [schedMode, setSchedMode] = useState<'auto' | 'custom'>('auto');
  const [schedTime, setSchedTime] = useState(DEFAULT_SCHEDULE.time); // 'HH:mm:ss'
  const [schedDow, setSchedDow] = useState(DEFAULT_SCHEDULE.dow); // 0-6（sun=0，对齐 cron 周字段）
  const [schedDom, setSchedDom] = useState(DEFAULT_SCHEDULE.dom); // 1-31
  const [schedMonth, setSchedMonth] = useState(DEFAULT_SCHEDULE.month); // 1-12

  // ===== 立即执行运行态（触发即显 running：乐观状态先行，轮询对齐服务端终态） =====
  const [runPhase, setRunPhase] = useState<RunPhase>('idle');
  const [runElapsed, setRunElapsed] = useState(0); // 已运行秒数（面板/左栏实时展示）
  // 服务端已确认 running（false=「启动中」措辞：点击即动，无需等待轮询确认）
  const [runConfirmed, setRunConfirmed] = useState(false);
  const runStartRef = useRef(0); // 运行起点 ms（手动触发=点击时刻；加载时在途=lastRunAt）
  const runPollRef = useRef<ReturnType<typeof setInterval>>();
  const runSettleRef = useRef<ReturnType<typeof setTimeout>>();
  /** 轮询会话代际：finish 后递增/清零，防止并发 poll 误匹配历史 run */
  const pollSessionRef = useRef(0);
  /** 手动触发前 task 摘要快照（用于识别 task 已回写终态） */
  const triggerBaselineRef = useRef<{ lastRunAt: string; lastStatus: string } | null>(null);
  /** 手动触发 POST 已成功 */
  const triggerAckedRef = useRef(false);

  // ===== 新建配置 Modal =====
  const [createOpen, setCreateOpen] = useState(false);
  const [newName, setNewName] = useState('');
  const [newSatelliteId, setNewSatelliteId] = useState('');
  const [creating, setCreating] = useState(false);
  // 报告周期（新建弹窗仅预设档，对齐原型；自定义仅 01 配置信息表单可用）
  const [newPeriodMode, setNewPeriodMode] = useState<number | string>(DEFAULT_PERIOD_DAYS);
  const [newOwner, setNewOwner] = useState('');
  const [newRemark, setNewRemark] = useState('');

  // ===== 参数包分组（页面级缓存：03 区 chips 标签 + 弹窗左栏导航共用；切换配置重载） =====
  const [paraClasses, setParaClasses] = useState<ParaClassGroup[]>([]);
  const [paraClassesLoading, setParaClassesLoading] = useState(false);

  // ===== 参数规则管理 Modal（近全屏：按卫星一次拉齐 /judge/rules + 勾选暂存） =====
  const [manageOpen, setManageOpen] = useState(false);
  const [manageRules, setManageRules] = useState<ParamRuleItem[]>([]);
  const [manageTotal, setManageTotal] = useState(0);
  const [manageLoading, setManageLoading] = useState(false);
  const [manageKeyword, setManageKeyword] = useState(''); // 生效关键词（回车/点搜索触发）
  const [manageSearchInput, setManageSearchInput] = useState(''); // 搜索框展示值
  // 参数包单选：分类 tab（sysClassGUID）+ 所选包（paraClassGUID，无"全部"档、不可反选清空）
  const [managePkgTab, setManagePkgTab] = useState('');
  const [managePkgGuid, setManagePkgGuid] = useState('');
  // 一键批量添加中
  const [bulkAdding, setBulkAdding] = useState(false);
  // 筛选条件版本号（丢弃过期响应）
  const manageFilterSeqRef = useRef(0);
  // 打开时参数包分组尚未加载完成：记住期望定位的包，加载结束后再解析（避免 chip 定位目标丢失）
  const managePendingPkgRef = useRef('');
  // 表格区域实测宽高（虚拟滚动要求 scroll.x/y 为数字；宽度用于规则名称列吸收剩余空间）
  const [manageTableEl, setManageTableEl] = useState<HTMLDivElement | null>(null);
  const manageTableRef = useCallback((el: HTMLDivElement | null) => setManageTableEl(el), []);
  const [manageTableBodyH, setManageTableBodyH] = useState(360);
  const [manageTableW, setManageTableW] = useState(1200);

  // ===== 初始化：卫星列表 =====
  useEffect(() => {
    fetchSatellites();
    // 仅初始化一次
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // ===== 配置列表加载 =====
  const loadConfigs = useCallback(async (keepSelection = false): Promise<ReportConfig[]> => {
    setConfigsLoading(true);
    try {
      const res = await fetchReportConfigs();
      const list = res?.items || [];
      setConfigs(list);
      if (!keepSelection) {
        setSelectedConfigId((prev) => (list.some((c) => c.id === prev) ? prev : list[0]?.id || ''));
      }
      return list;
    } catch (e) {
      message.error((e as Error).message || '加载配置列表失败');
      return [];
    } finally {
      setConfigsLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadConfigs();
  }, [loadConfigs]);

  // ===== 加载定时任务 + 运行态轮询（running 直至终态的视觉闭环） =====
  /** 停止运行轮询与终态回落定时器 */
  const stopRunTimers = useCallback(() => {
    if (runPollRef.current) {
      clearInterval(runPollRef.current);
      runPollRef.current = undefined;
    }
    if (runSettleRef.current) {
      clearTimeout(runSettleRef.current);
      runSettleRef.current = undefined;
    }
  }, []);

  /** 同步左栏配置列表的任务摘要（非选中项的任务状态行读 cfg.task，不同步会在切换后显示陈旧值） */
  const syncConfigTaskSummary = useCallback((configId: string, t: ReportTask) => {
    setConfigs((prev) =>
      prev.map((c) =>
        c.id === configId
          ? { ...c, task: { cronExpr: t.cronExpr, enabled: t.enabled, lastStatus: t.lastStatus, lastRunAt: t.lastRunAt } }
          : c,
      ),
    );
  }, []);

  /**
   * 进入 running 视觉态并轮询任务状态直至终态。
   * baselineRunId：触发前最新 run id；终态 run.id !== baseline 即视为本次任务完成（避免时钟偏差）。
   * initialActiveRunId：加载时在途 run，直接锁定 id。
   */
  const startRunPolling = useCallback(
    (
      configId: string,
      startAt?: number,
      confirmed = false,
      baselineRunId: string | null = null,
      initialActiveRunId: string | null = null,
    ) => {
      stopRunTimers();
      const sessionId = ++pollSessionRef.current;
      const sessionStartMs = startAt && startAt > 0 ? startAt : Date.now();
      runStartRef.current = sessionStartMs;
      setRunElapsed(0);
      setRunConfirmed(confirmed);
      setRunPhase('running');
      let attempts = 0;
      let finished = false;
      let activeRunId: string | null = initialActiveRunId;
      let sessionConfirmed = confirmed;

      const shouldTrackRun = (run: ReportRun): boolean => {
        if (activeRunId && run.id === activeRunId) return true;
        if (baselineRunId != null && run.id !== baselineRunId) return true;
        return isRunStartedAfter(parseRunTimeMs(run.startedAt), sessionStartMs);
      };

      const shouldAcceptTerminalRun = (run: ReportRun, taskSnap: ReportTask): boolean => {
        if (run.status === 'running') return false;
        if (activeRunId && run.id === activeRunId) return true;
        if (baselineRunId != null && run.id !== baselineRunId) return true;
        if (isRunStartedAfter(parseRunTimeMs(run.startedAt), sessionStartMs)) return true;
        const base = triggerBaselineRef.current;
        if (
          triggerAckedRef.current &&
          base &&
          taskSnap.lastStatus !== 'running' &&
          (taskSnap.lastRunAt !== base.lastRunAt || taskSnap.lastStatus !== base.lastStatus)
        ) {
          return true;
        }
        return false;
      };

      const explainTerminalReject = (run: ReportRun | undefined, taskSnap: ReportTask): string => {
        if (!run) return '尚无运行记录';
        if (run.status === 'running') return `run#${run.id} 仍在 running`;
        if (activeRunId && run.id === activeRunId) return '（不应出现）已锁定 activeRunId';
        const parts: string[] = [];
        if (baselineRunId != null && run.id === baselineRunId) {
          parts.push(`run#${run.id} 与触发前 baseline 相同，等待新 run`);
        }
        if (!isRunStartedAfter(parseRunTimeMs(run.startedAt), sessionStartMs)) {
          parts.push(`startedAt(${run.startedAt}) 早于本次 session 起点`);
        }
        const base = triggerBaselineRef.current;
        if (!triggerAckedRef.current) parts.push('触发 POST 尚未确认');
        else if (!base) parts.push('无 task 快照 baseline');
        else if (taskSnap.lastStatus === 'running') parts.push('task 摘要仍为 running');
        else if (
          taskSnap.lastRunAt === base.lastRunAt &&
          taskSnap.lastStatus === base.lastStatus
        ) {
          parts.push('task 摘要相对触发前未变化');
        }
        return parts.join('；') || '未知原因';
      };

      const finishPolling = (status: string, msg?: string, reason?: string) => {
        if (finished || pollSessionRef.current !== sessionId) return;
        finished = true;
        pollSessionRef.current = 0;
        triggerAckedRef.current = false;
        triggerBaselineRef.current = null;
        stopRunTimers();
        runStartRef.current = 0;
        logRunPoll('停止轮询', {
          sessionId,
          reason: reason || '任务已终态',
          status,
          message: msg,
          attempts,
        });
        const ok = isRunExecSuccess(status, msg);
        setRunPhase(ok ? 'success' : 'failed');
        if (ok) message.success(msg || '任务执行完成');
        else message.error(msg || '任务执行失败');
        runSettleRef.current = setTimeout(() => {
          runSettleRef.current = undefined;
          setRunPhase('idle');
        }, RUN_RESULT_HOLD_MS);
      };

      const pollOnce = async () => {
        if (finished || pollSessionRef.current !== sessionId) return;
        attempts += 1;
        logRunPoll(`第 ${attempts} 次轮询 → 并行请求 task + runs`, {
          sessionId,
          configId,
          原因:
            attempts === 1
              ? '触发后立即拉取一次状态（不等 2s 间隔）'
              : `任务尚未终态，${RUN_POLL_INTERVAL / 1000}s 定时轮询`,
          baselineRunId,
          activeRunId,
          triggerAcked: triggerAckedRef.current,
        });
        try {
          const [t, runsRes] = await Promise.all([
            fetchReportTask(configId),
            fetchReportRuns({ configId, limit: 1 }),
          ]);
          if (finished || pollSessionRef.current !== sessionId) return;
          setTask(t);
          if (t.lastStatus === 'running') {
            sessionConfirmed = true;
            setRunConfirmed(true);
          }

          const latestRun = runsRes?.items?.[0];
          if (latestRun?.status === 'running' && shouldTrackRun(latestRun)) {
            activeRunId = latestRun.id;
            sessionConfirmed = true;
            setRunConfirmed(true);
            logRunPoll('锁定本次 run', {
              sessionId,
              runId: latestRun.id,
              startedAt: latestRun.startedAt,
            });
          }
          if (latestRun && shouldAcceptTerminalRun(latestRun, t)) {
            let finishReason = 'run 记录已终态';
            if (activeRunId && latestRun.id === activeRunId) finishReason = '已锁定的 run 进入终态';
            else if (baselineRunId != null && latestRun.id !== baselineRunId) {
              finishReason = `出现新 run#${latestRun.id}（baseline=#${baselineRunId}）`;
            } else if (isRunStartedAfter(parseRunTimeMs(latestRun.startedAt), sessionStartMs)) {
              finishReason = 'run.startedAt 归属本次 session';
            } else finishReason = 'task 摘要相对触发前已更新';

            const syncedTask: ReportTask = {
              ...t,
              lastStatus: latestRun.status,
              lastMessage: latestRun.message || t.lastMessage,
              lastRunAt: latestRun.finishedAt || latestRun.startedAt || t.lastRunAt,
            };
            setTask(syncedTask);
            syncConfigTaskSummary(configId, syncedTask);
            finishPolling(latestRun.status, latestRun.message || t.lastMessage, finishReason);
            return;
          }

          const isNewTaskRun = isRunStartedAfter(parseRunTimeMs(t.lastRunAt), sessionStartMs);
          if (sessionConfirmed && t.lastStatus !== 'running') {
            syncConfigTaskSummary(configId, t);
            finishPolling(t.lastStatus, t.lastMessage, 'task 摘要已终态（曾确认 running）');
            return;
          }
          if (t.lastStatus !== 'running' && isNewTaskRun) {
            syncConfigTaskSummary(configId, t);
            finishPolling(t.lastStatus, t.lastMessage, 'task.lastRunAt 归属本次 session');
            return;
          }

          logRunPoll('继续等待', {
            sessionId,
            第几次: attempts,
            taskStatus: t.lastStatus,
            taskLastRunAt: t.lastRunAt,
            latestRunId: latestRun?.id,
            latestRunStatus: latestRun?.status,
            未停止原因: explainTerminalReject(latestRun, t),
            下次轮询: `${RUN_POLL_INTERVAL / 1000}s 后`,
          });
        } catch (err) {
          logRunPoll('轮询请求失败（将重试）', {
            sessionId,
            第几次: attempts,
            error: (err as Error).message,
          });
        }
        if (finished || pollSessionRef.current !== sessionId) return;
        if (attempts >= RUN_POLL_MAX) {
          finished = true;
          pollSessionRef.current = 0;
          stopRunTimers();
          runStartRef.current = 0;
          setRunPhase('idle');
          logRunPoll('停止轮询', {
            sessionId,
            reason: `已达上限 ${RUN_POLL_MAX} 次，任务可能仍在运行`,
            attempts,
          });
          message.info('任务仍在运行，已停止自动刷新，可稍后查看最近运行状态');
        }
      };

      logRunPoll('开始轮询会话', {
        sessionId,
        configId,
        sessionStartMs: new Date(sessionStartMs).toISOString(),
        baselineRunId,
        initialActiveRunId,
        confirmed,
        说明: '后端 trigger 仅入队；执行在后台进行，前端需轮询直至 run/task 终态',
      });
      void pollOnce();
      runPollRef.current = setInterval(() => void pollOnce(), RUN_POLL_INTERVAL);
    },
    [stopRunTimers, syncConfigTaskSummary],
  );

  const refreshTask = useCallback(
    async (configId: string, periodDays: number) => {
      try {
        const t = await fetchReportTask(configId);
        setTask(t);
        setTaskEnabled(!!t?.exists && t.enabled);
        // 回显按周期模板匹配：命中 → auto 控件预填；未命中（存量频率预设/手写）→ custom 原样回退（数据零丢失）
        // 切换配置经此统一重置日程态，不跨配置残留
        const parsed = t?.exists ? parseScheduleCron(t.cronExpr, scheduleKindOf(periodDays), periodDays) : null;
        if (t?.exists && parsed) {
          setSchedMode('auto');
          setSchedTime(parsed.time);
          setSchedDow(parsed.dow);
          setSchedDom(parsed.dom);
          setSchedMonth(parsed.month);
          setCustomCron('');
        } else {
          setSchedMode(t?.exists ? 'custom' : 'auto');
          setSchedTime(DEFAULT_SCHEDULE.time);
          setSchedDow(DEFAULT_SCHEDULE.dow);
          setSchedDom(DEFAULT_SCHEDULE.dom);
          setSchedMonth(DEFAULT_SCHEDULE.month);
          setCustomCron(t?.exists ? t.cronExpr : '');
        }
        // 加载时任务已在途：run 记录已终态则只同步摘要，避免 task 仍标 running 时反复重启轮询
        if (t?.exists && t.lastStatus === 'running') {
          let shouldPoll = true;
          let inFlightRun: ReportRun | undefined;
          try {
            const runsRes = await fetchReportRuns({ configId, limit: 1 });
            const latest = runsRes?.items?.[0];
            if (latest && latest.status !== 'running') {
              shouldPoll = false;
              const synced: ReportTask = {
                ...t,
                lastStatus: latest.status,
                lastMessage: latest.message || t.lastMessage,
                lastRunAt: latest.finishedAt || latest.startedAt || t.lastRunAt,
              };
              setTask(synced);
              syncConfigTaskSummary(configId, synced);
            } else if (latest?.status === 'running') {
              inFlightRun = latest;
            }
          } catch {
            // 忽略 runs 查询失败，仍尝试轮询
          }
          if (shouldPoll) {
            const startAt = parseRunTimeMs(t.lastRunAt);
            startRunPolling(
              configId,
              Number.isFinite(startAt) ? startAt : undefined,
              true,
              inFlightRun?.id ?? null,
              inFlightRun?.id ?? null,
            );
          }
        }
      } catch {
        setTask(null);
        setTaskEnabled(false);
      }
    },
    [startRunPolling, syncConfigTaskSummary],
  );

  /** 保存定时任务（供顶部「保存配置」统一调用；okMsg 有值才弹成功提示） */
  const applyTask = useCallback(
    async (cronExpr: string, enabled: boolean, okMsg?: string): Promise<boolean> => {
      if (!selectedConfigId) return false;
      setTaskSaving(true);
      try {
        const t = await saveReportTask(selectedConfigId, { cronExpr, enabled });
        setTask(t);
        setTaskEnabled(t.enabled);
        syncConfigTaskSummary(selectedConfigId, t);
        if (okMsg) message.success(okMsg);
        return true;
      } catch (e) {
        message.error((e as Error).message || '定时任务保存失败');
        return false;
      } finally {
        setTaskSaving(false);
      }
    },
    [selectedConfigId, syncConfigTaskSummary],
  );

  // 切换配置 / 卸载：重置运行态（上一配置的轮询与面板不跨配置残留）
  useEffect(() => {
    pollSessionRef.current = 0;
    triggerAckedRef.current = false;
    triggerBaselineRef.current = null;
    setRunPhase('idle');
    setRunElapsed(0);
    setRunConfirmed(false);
    runStartRef.current = 0;
    return stopRunTimers;
  }, [selectedConfigId, stopRunTimers]);

  // running 期间每秒刷新已运行时长
  useEffect(() => {
    if (runPhase !== 'running') return;
    const tick = () => setRunElapsed(Math.max(0, Math.floor((Date.now() - runStartRef.current) / 1000)));
    tick();
    const id = setInterval(tick, 1000);
    return () => clearInterval(id);
  }, [runPhase]);

  // ===== 配置卡 01：配置信息表单（名称/负责人/说明/报告周期均为暂存；顶部「保存配置」统一落库） =====
  const [cfgFormName, setCfgFormName] = useState('');
  const [cfgFormOwner, setCfgFormOwner] = useState('');
  const [cfgFormRemark, setCfgFormRemark] = useState('');
  const [cfgFormSaving, setCfgFormSaving] = useState(false);
  // 报告周期暂存：periodMode 跟随 Segmented；customDays 仅自定义档
  const [periodMode, setPeriodMode] = useState<number | string>(DEFAULT_PERIOD_DAYS);
  const [customPeriodDays, setCustomPeriodDays] = useState<number | null>(null);

  /** 切换配置时表单 prefill（周期命中预设还原，否则落自定义；卫星只读不入表单） */
  const prefillCfgForm = useCallback((cfg: ReportConfig) => {
    const mode = periodModeOf(cfg.periodDays);
    // 字符串字段经 ?? '' 兜底：后端新旧构建切换期响应可能缺键，避免 undefined 流入保存期 trim 崩溃
    setCfgFormName(cfg.name ?? '');
    setCfgFormOwner(cfg.owner ?? '');
    setCfgFormRemark(cfg.remark ?? '');
    setPeriodMode(mode);
    setCustomPeriodDays(mode === CUSTOM_PERIOD ? cfg.periodDays : null);
  }, []);

  /** 顶部统一保存：配置信息 + 报告周期 + 定时任务 + 参数规则 + 版本统计 */
  const versionSectionRef = useRef<VersionConfigSectionHandle>(null);

  const handleCfgFormSave = useCallback(async () => {
    if (!selectedConfig) return;
    const name = cfgFormName.trim();
    if (!name) {
      message.warning('请输入配置名称');
      return;
    }
    const periodDays = resolvePeriodDays(periodMode, customPeriodDays);
    if (periodDays == null) {
      message.warning('请填写有效的报告周期（1–365 天）');
      return;
    }
    const draftCron =
      schedMode === 'custom'
        ? customCron.trim()
        : buildScheduleCron(scheduleKindOf(periodDays), periodDays, {
            time: schedTime,
            dow: schedDow,
            dom: schedDom,
            month: schedMonth,
          });
    if (schedMode === 'custom' && !CRON_SHAPE_REGEX.test(draftCron)) {
      message.warning('请输入标准 5 段或 6 段 cron 表达式，如 0 0 18 * * *');
      return;
    }
    setCfgFormSaving(true);
    try {
      await updateReportConfig(selectedConfig.id, {
        name,
        owner: cfgFormOwner.trim(),
        remark: cfgFormRemark.trim(),
        periodDays,
      });
      // 已有任务、或本次勾选启用：一并落库 cron / enabled
      if (task?.exists || taskEnabled) {
        const ok = await applyTask(draftCron, taskEnabled);
        if (!ok) {
          message.error('配置信息已更新，但定时任务保存失败');
          void loadConfigs(true);
          return;
        }
      }
      if (dirtyCount > 0) {
        const ok = await saveOverrides();
        if (!ok) {
          message.error('配置信息已更新，但参数规则保存失败');
          void loadConfigs(true);
          return;
        }
      }
      if (versionSectionRef.current?.isDirty()) {
        const ok = await versionSectionRef.current.save();
        if (!ok) {
          message.error('配置信息已更新，但版本统计保存失败');
          void loadConfigs(true);
          return;
        }
      }
      message.success('配置已保存');
      void loadConfigs(true);
    } catch (e) {
      message.error((e as Error).message || '保存失败');
    } finally {
      setCfgFormSaving(false);
    }
  }, [
    selectedConfig,
    cfgFormName,
    cfgFormOwner,
    cfgFormRemark,
    periodMode,
    customPeriodDays,
    schedMode,
    customCron,
    schedTime,
    schedDow,
    schedDom,
    schedMonth,
    task,
    taskEnabled,
    applyTask,
    dirtyCount,
    saveOverrides,
    loadConfigs,
  ]);

  /** 报告周期仅改本地暂存，点顶部「保存配置」才落库 */
  const handlePeriodChange = useCallback((mode: number | string, customDays: number | null) => {
    setPeriodMode(mode);
    setCustomPeriodDays(customDays);
  }, []);

  // ===== 选中配置：加载已添加项 + 任务 + 参数包分组 =====
  const applyConfig = useCallback(
    async (cfg: ReportConfig) => {
      setSelectedConfigId(cfg.id);
      prefillCfgForm(cfg);
      try {
        await loadConfigItems(cfg.id, cfg.styleCode, cfg.parentGUID, cfg.satelliteName);
      } catch (e) {
        message.error((e as Error).message || '加载配置内容失败');
      }
      void refreshTask(cfg.id, cfg.periodDays);
      // 参数包分组（chips 标签 + 弹窗左栏；失败静默降级为仅计数无标签）
      setParaClassesLoading(true);
      fetchParaClasses(cfg.styleCode)
        .then((data) => setParaClasses(data || []))
        .catch(() => setParaClasses([]))
        .finally(() => setParaClassesLoading(false));
    },
    [loadConfigItems, refreshTask, prefillCfgForm],
  );

  // 选中配置变化（列表加载后首次 / 用户点击）
  useEffect(() => {
    if (!selectedConfig) return;
    void applyConfig(selectedConfig);
    // applyConfig 依赖 selectedConfig 身份即可；其余依赖已稳定
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedConfigId, selectedConfig?.id]);

  // ===== 切换守卫（dirty 时确认） =====
  const requestSwitch = useCallback(
    (cfg: ReportConfig) => {
      if (cfg.id === selectedConfigId) return;
      if (dirtyCount > 0) {
        setSwitchGuardId(cfg.id);
        return;
      }
      void applyConfig(cfg);
    },
    [selectedConfigId, dirtyCount, applyConfig],
  );

  const confirmSwitch = useCallback(
    async (save: boolean) => {
      const target = configs.find((c) => c.id === switchGuardId);
      setSwitchGuardId('');
      if (!target) return;
      if (save) {
        const ok = await saveOverrides();
        if (!ok) {
          message.error('保存失败，已取消切换');
          return;
        }
        message.success('配置已保存');
      } else {
        resetDirty();
      }
      void applyConfig(target);
    },
    [configs, switchGuardId, saveOverrides, resetDirty, applyConfig],
  );

  const checkedCount = Object.keys(overrides).length;

  // ===== 03 参数规则：按包计数 / 标签 / chips（实时读 overrides，含暂存） =====
  /** 参数包 GUID → 已添加条数；无包归属（exists=false 回显缺字段）并入兜底档 '0' */
  const pkgCountByGuid = useMemo(() => {
    const m: Record<string, number> = {};
    Object.values(overrides).forEach((it) => {
      const key = it.paraClassGUID && it.paraClassGUID !== '0' ? it.paraClassGUID : '0';
      m[key] = (m[key] || 0) + 1;
    });
    return m;
  }, [overrides]);

  /** 参数包 GUID → 展示名（className_modifyDesc，与 JudgePackageList 展示一致） */
  const pkgLabelMap = useMemo(() => {
    const map: Record<string, string> = {};
    paraClasses.forEach((g) =>
      g.children.forEach((p) => {
        map[p.paraClassGUID] = `${p.className}_${p.modifyDesc}`;
      }),
    );
    return map;
  }, [paraClasses]);

  const pkgChips = useMemo(
    () =>
      Object.entries(pkgCountByGuid).map(([guid, n]) => ({
        guid,
        n,
        label:
          pkgLabelMap[guid] ||
          (guid === JUDGE_RULE_PKG ? '判读规则' : guid === '0' ? '已失效参数' : '未知参数包'),
      })),
    [pkgCountByGuid, pkgLabelMap],
  );

  /** 当前配置对应的 PG 卫星 ID（管理参数弹窗拉 /judge/rules 用） */
  const manageSatelliteId = useMemo(() => {
    if (!selectedConfig) return undefined;
    return resolveConfigSatelliteId(selectedConfig, satellites);
  }, [selectedConfig, satellites]);

  // ===== 参数规则管理 Modal：打开 / 包导航 =====
  /** 打开弹窗并定位参数包：chip 指定包 > 「星上」首包 > 第一个非空分类首包 */
  const openManageModal = useCallback(
    (pkgGuid: string) => {
      setManageKeyword('');
      setManageSearchInput('');
      let tab = '';
      let pkg = '';
      if (pkgGuid && pkgGuid !== '0' && pkgGuid !== JUDGE_RULE_PKG) {
        const g = paraClasses.find((gr) => gr.children.some((p) => p.paraClassGUID === pkgGuid));
        if (g) {
          tab = g.sysClassGUID;
          pkg = pkgGuid;
        }
      }
      if (!pkg) {
        const preferred =
          paraClasses.find((g) => g.sysClassCode === MANAGE_DEFAULT_SYS_CLASS && g.children.length > 0) ||
          paraClasses.find((g) => g.children.length > 0);
        if (preferred) {
          tab = preferred.sysClassGUID;
          pkg = preferred.children[0].paraClassGUID;
        }
      }
      // 未解析成功时记住期望包（chip 定位目标），待参数包加载结束后由下方 effect 兜底解析
      managePendingPkgRef.current = pkg ? '' : pkgGuid;
      setManagePkgTab(tab);
      setManagePkgGuid(pkg);
      setManageOpen(true);
    },
    [paraClasses],
  );

  // 弹窗已打开但打开时参数包尚未加载完成：加载结束后优先解析期望包（chip 定位），否则定位默认首包
  useEffect(() => {
    if (!manageOpen || managePkgGuid || paraClasses.length === 0) return;
    const wanted = managePendingPkgRef.current;
    managePendingPkgRef.current = '';
    if (wanted && wanted !== '0' && wanted !== JUDGE_RULE_PKG) {
      const g = paraClasses.find((gr) => gr.children.some((p) => p.paraClassGUID === wanted));
      if (g) {
        setManagePkgTab(g.sysClassGUID);
        setManagePkgGuid(wanted);
        return;
      }
    }
    const preferred =
      paraClasses.find((g) => g.sysClassCode === MANAGE_DEFAULT_SYS_CLASS && g.children.length > 0) ||
      paraClasses.find((g) => g.children.length > 0);
    if (!preferred) return;
    setManagePkgTab(preferred.sysClassGUID);
    setManagePkgGuid(preferred.children[0].paraClassGUID);
  }, [manageOpen, managePkgGuid, paraClasses]);

  // ===== 弹窗规则列表：按卫星 ID 一次拉齐（page_size=100000，无前端分页） =====
  useEffect(() => {
    if (!manageOpen || !selectedConfig) return;
    if (!manageSatelliteId) {
      manageFilterSeqRef.current++;
      setManageRules([]);
      setManageTotal(0);
      setManageLoading(false);
      return;
    }
    const kw = manageKeyword.trim();
    const seq = ++manageFilterSeqRef.current;
    setManageLoading(true);
    listJudgeRulesApi({
      satelliteId: manageSatelliteId,
      status: 'PUBLISHED',
      page: 1,
      page_size: MANAGE_FETCH_SIZE,
      keyword: kw || undefined,
    })
      .then((data) => {
        if (seq !== manageFilterSeqRef.current) return;
        setManageRules((data?.list || []).map(judgeRuleToParamRule));
        setManageTotal(Number(data?.total || 0));
      })
      .catch(() => {
        if (seq !== manageFilterSeqRef.current) return;
        setManageRules([]);
        setManageTotal(0);
      })
      .finally(() => {
        if (seq === manageFilterSeqRef.current) setManageLoading(false);
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [manageOpen, selectedConfig?.id, manageSatelliteId, manageKeyword]);

  // 表格区域宽高实测：高度扣除表头≈40；宽度用于规则名称列
  useLayoutEffect(() => {
    if (!manageOpen || !manageTableEl) {
      return;
    }
    const measure = () => {
      const el = manageTableEl;
      if (el.clientHeight > 0) {
        setManageTableBodyH(Math.max(200, el.clientHeight - 40));
        setManageTableW(Math.max(800, el.clientWidth));
      } else {
        setManageTableBodyH(Math.max(200, window.innerHeight - 308));
      }
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(manageTableEl);
    return () => ro.disconnect();
  }, [manageOpen, manageTableEl]);

  // ===== 弹窗暂存交互（单一暂存源：store overrides；保存条统一提交） =====
  /** 勾选 / 取消勾选 = 暂存增 / 删 */
  const toggleManageRule = useCallback(
    (row: ParamRuleItem) => {
      if (overrides[row.itemGUID] !== undefined) removeItem(row.itemGUID);
      else addItems([toDetail(row)]);
    },
    [overrides, addItems, removeItem],
  );

  // 表头全选只作用于当前列表中「未保存添加」的行，避免误批量暂存移除 baseline 已有规则；
  // 全量入口是「添加全部匹配」
  const unaddedLoaded = useMemo(
    () => manageRules.filter((r) => baseline[r.itemGUID] === undefined),
    [manageRules, baseline],
  );
  const allStaged = unaddedLoaded.length > 0 && unaddedLoaded.every((r) => overrides[r.itemGUID] !== undefined);
  const someStaged = !allStaged && unaddedLoaded.some((r) => overrides[r.itemGUID] !== undefined);

  const handlePageAll = useCallback(
    (checked: boolean) => {
      if (checked) {
        const toAdd = unaddedLoaded.filter((r) => overrides[r.itemGUID] === undefined).map(toDetail);
        if (toAdd.length > 0) addItems(toAdd);
      } else {
        unaddedLoaded
          .filter((r) => overrides[r.itemGUID] !== undefined)
          .forEach((r) => removeItem(r.itemGUID));
      }
    },
    [unaddedLoaded, overrides, addItems, removeItem],
  );

  // ===== 一键批量添加（用已拉齐列表写入本地暂存；仅点保存才落库） =====
  const handleBulkAdd = useCallback(() => {
    if (!selectedConfig || !manageSatelliteId) return;
    if (manageTotal === 0) {
      message.info('当前筛选条件下没有可添加的规则');
      return;
    }
    const kw = manageKeyword.trim();
    const scope = kw ? `关键词「${kw}」` : '当前卫星已发布规则';

    Modal.confirm({
      title: '批量添加确认',
      icon: <ExclamationCircleOutlined />,
      content: (
        <div>
          将暂存添加「{scope}」中匹配的 <Text strong>{manageTotal}</Text> 条规则（已存在项自动跳过），点保存后生效。
        </div>
      ),
      okText: `暂存 ${manageTotal} 条`,
      cancelText: '取消',
      onOk: async () => {
        setBulkAdding(true);
        try {
          // 列表已按 page_size=10w 一次拉齐，直接用当前表数据暂存即可
          const seen = new Set<string>();
          const toAdd: ConfigItemDetail[] = [];
          for (const r of manageRules) {
            if (seen.has(r.itemGUID) || overrides[r.itemGUID] !== undefined) continue;
            seen.add(r.itemGUID);
            toAdd.push(toDetail(r));
          }
          if (toAdd.length === 0) {
            message.info('匹配规则均已添加，无需重复暂存');
            return;
          }
          addItems(toAdd);
          message.success(`已暂存添加 ${toAdd.length} 条规则，点保存后生效`);
        } catch (e) {
          message.error((e as Error).message || '批量添加失败');
        } finally {
          setBulkAdding(false);
        }
      },
    });
  }, [selectedConfig, manageSatelliteId, manageTotal, manageKeyword, manageRules, overrides, addItems]);

  // ===== 定时任务操作（本地暂存；日程由报告周期草稿派生；顶部「保存配置」统一落库） =====
  const schedPeriodDays =
    resolvePeriodDays(periodMode, customPeriodDays) ?? selectedConfig?.periodDays ?? DEFAULT_PERIOD_DAYS;
  const schedKind = scheduleKindOf(schedPeriodDays);
  /** 当前日程状态派生的 cron（预览 / 保存共用） */
  const currentScheduleCron = buildScheduleCron(schedKind, schedPeriodDays, {
    time: schedTime,
    dow: schedDow,
    dom: schedDom,
    month: schedMonth,
  });

  /** 自定义表达式：仅校验格式，暂存于输入框，保存时落库 */
  const handleApplyCustomCron = useCallback(() => {
    const expr = customCron.trim();
    if (!CRON_SHAPE_REGEX.test(expr)) {
      message.warning('请输入标准 5 段（分 时 日 月 周）或 6 段（秒 分 时 日 月 周）cron 表达式，如 0 0 18 * * *');
      return;
    }
    message.info('表达式已暂存，点顶部「保存配置」后生效');
  }, [customCron]);

  /** 任一日程控件变更 → 仅更新本地态 */
  const applyScheduleChange = useCallback(
    (patch: Partial<ScheduleState>) => {
      const next: ScheduleState = { time: schedTime, dow: schedDow, dom: schedDom, month: schedMonth, ...patch };
      setSchedTime(next.time);
      setSchedDow(next.dow);
      setSchedDom(next.dom);
      setSchedMonth(next.month);
    },
    [schedTime, schedDow, schedDom, schedMonth],
  );

  /** 改用自定义表达式：预填当前派生式便于微调 */
  const enterCustomCronMode = useCallback(() => {
    setCustomCron(currentScheduleCron);
    setSchedMode('custom');
  }, [currentScheduleCron]);

  /** 回到按周期配置：仅切回 auto，不落库 */
  const exitCustomCronMode = useCallback(() => {
    setSchedMode('auto');
  }, []);

  const handleTrigger = useCallback(async () => {
    if (!selectedConfigId) return;
    setTriggering(true);
    triggerAckedRef.current = false;
    triggerBaselineRef.current = null;
    let baselineRunId: string | null = null;
    try {
      logRunPoll('触发前 baseline 查询 → 并行请求 runs + task', {
        configId: selectedConfigId,
        原因: '记录触发前最新 runId 与 task 摘要，用于判断本次执行何时完成',
      });
      const [runsRes, taskSnap] = await Promise.all([
        fetchReportRuns({ configId: selectedConfigId, limit: 1 }),
        fetchReportTask(selectedConfigId),
      ]);
      baselineRunId = runsRes?.items?.[0]?.id ?? null;
      triggerBaselineRef.current = {
        lastRunAt: taskSnap.lastRunAt || '',
        lastStatus: taskSnap.lastStatus || '',
      };
      logRunPoll('baseline 已记录', {
        baselineRunId,
        taskStatus: taskSnap.lastStatus,
        taskLastRunAt: taskSnap.lastRunAt,
      });
    } catch (err) {
      logRunPoll('baseline 查询失败（仍继续触发）', { error: (err as Error).message });
    }
    startRunPolling(selectedConfigId, undefined, false, baselineRunId);
    try {
      logRunPoll('请求 POST task/trigger', {
        configId: selectedConfigId,
        原因: '通知后端异步执行任务；HTTP 200 只表示已入队，不代表判读已完成',
      });
      await triggerReportTask(selectedConfigId);
      triggerAckedRef.current = true;
      logRunPoll('trigger 成功', { 说明: '后续由轮询检测 run/task 终态' });
    } catch (e) {
      const msg = (e as Error).message || '触发失败';
      if (!msg.includes('正在运行')) {
        triggerAckedRef.current = false;
        triggerBaselineRef.current = null;
        pollSessionRef.current = 0;
        stopRunTimers();
        runStartRef.current = 0;
        setRunPhase('idle');
        setRunConfirmed(false);
        message.error(msg);
      } else {
        triggerAckedRef.current = true;
      }
    } finally {
      setTriggering(false);
    }
  }, [selectedConfigId, startRunPolling, stopRunTimers]);

  // ===== 删除配置 =====
  const handleDelete = useCallback(
    async (cfg: ReportConfig) => {
      try {
        await deleteReportConfig(cfg.id);
        message.success(`已删除配置「${cfg.name}」`);
        const list = await loadConfigs(true);
        if (cfg.id === selectedConfigId) {
          const next = list.find((c) => c.id !== cfg.id);
          setSelectedConfigId(next?.id || '');
        }
      } catch (e) {
        message.error((e as Error).message || '删除失败');
      }
    },
    [loadConfigs, selectedConfigId],
  );

  // ===== 新建配置（空配置起步；周期仅预设档，无自定义） =====
  const handleCreate = useCallback(async () => {
    const name = newName.trim();
    if (!name) {
      message.warning('请输入配置名称');
      return;
    }
    const sat = satellites.find((s) => s.id === newSatelliteId);
    if (!sat) {
      message.warning('请选择卫星');
      return;
    }
    const periodDays = resolvePeriodDays(newPeriodMode, null);
    if (periodDays == null) {
      message.warning('请选择报告周期');
      return;
    }
    setCreating(true);
    try {
      const cfg = await createReportConfig({
        name,
        // platform/satellites 接口未返 styleCode；用 satelliteCode 兘底，若后端不需要区分则后续会清理。
        styleCode: sat.satelliteCode || '',
        parentGUID: sat.id,
        satelliteName: sat.satelliteName,
        periodDays,
        owner: newOwner.trim(),
        remark: newRemark.trim(),
      });
      message.success(`已创建配置「${cfg.name}」，请通过「管理参数」弹窗按包勾选需要校验的参数规则`);
      setCreateOpen(false);
      setNewName('');
      setNewSatelliteId('');
      setNewPeriodMode(DEFAULT_PERIOD_DAYS);
      setNewOwner('');
      setNewRemark('');
      const list = await loadConfigs(true);
      const created = list.find((c) => c.id === cfg.id) || cfg;
      void applyConfig(created);
    } catch (e) {
      message.error((e as Error).message || '创建配置失败');
    } finally {
      setCreating(false);
    }
  }, [newName, newSatelliteId, newPeriodMode, newOwner, newRemark, satellites, loadConfigs, applyConfig]);

  // 规则编码列宽：按当前列表最长编码完整展示 + 50（含内边距 /「新增」「移除」Tag 余量）
  const manageRuleCodeColW = useMemo(() => {
    const headerW = measureTextPx('规则编码', '14px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif');
    let maxW = headerW;
    for (const r of manageRules) {
      const w = measureTextPx(r.paraCode || '-');
      if (w > maxW) maxW = w;
    }
    return maxW + 50;
  }, [manageRules]);

  // ===== 弹窗规则表列（对齐 /judge/rules：序号 / 规则编码 / 规则名称 / 目标卫星 / 判读条件） =====
  const manageColumns = useMemo<ColumnsType<ParamRuleItem>>(
    () => [
      {
        title: (
          <Checkbox
            checked={allStaged}
            indeterminate={someStaged}
            disabled={unaddedLoaded.length === 0}
            onChange={(e) => handlePageAll(e.target.checked)}
            title="全选 / 全消当前列表未添加的规则"
          />
        ),
        key: 'ck',
        width: MANAGE_SELECT_COL_W,
        render: (_: unknown, record: ParamRuleItem) => (
          <Checkbox
            checked={overrides[record.itemGUID] !== undefined}
            onClick={(e) => e.stopPropagation()}
            onChange={() => toggleManageRule(record)}
          />
        ),
      },
      {
        title: '序号',
        key: 'index',
        width: 64,
        align: 'center',
        render: (_: unknown, __: ParamRuleItem, index: number) => index + 1,
      },
      {
        title: '规则编码',
        dataIndex: 'paraCode',
        key: 'paraCode',
        width: manageRuleCodeColW,
        render: (text: string, record: ParamRuleItem) => {
          const inDraft = overrides[record.itemGUID] !== undefined;
          const inBase = baseline[record.itemGUID] !== undefined;
          return (
            <Space size={4}>
              <code style={{ color: '#475569', fontSize: 12, whiteSpace: 'nowrap' }}>{text || '-'}</code>
              {inDraft && !inBase && <Tag color="orange">新增</Tag>}
              {!inDraft && inBase && <Tag color="red">移除</Tag>}
            </Space>
          );
        },
      },
      {
        title: '规则名称',
        dataIndex: 'paraName',
        key: 'paraName',
        width: 200,
        ellipsis: true,
        render: (v: string) => <span style={{ fontWeight: 600, fontSize: 14 }}>{v || '-'}</span>,
      },
      {
        title: '目标卫星',
        dataIndex: 'cmdCode',
        key: 'satelliteCode',
        width: 140,
        render: (v: string) =>
          v ? (
            <Tag color="geekblue">{v}</Tag>
          ) : (
            <span style={{ color: '#94a3b8' }}>- 暂未绑定 -</span>
          ),
      },
      {
        title: '判读条件',
        key: 'ruleContent',
        width: Math.max(200, manageTableW - MANAGE_FIXED_COLS_EXCEPT_CODE - manageRuleCodeColW),
        ellipsis: { showTitle: false },
        render: (_: unknown, record: ParamRuleItem) => {
          const text = (record.itemDesc || '').trim();
          const isEmpty = !text;
          return (
            <Tooltip title={isEmpty ? '尚未配置判读条件' : text} placement="topLeft">
              <span style={{ color: isEmpty ? '#94a3b8' : '#475569', fontSize: 13 }}>
                {isEmpty ? '— 尚未配置 —' : text}
              </span>
            </Tooltip>
          );
        },
      },
      {
        title: '备注',
        key: 'remark',
        width: 160,
        render: (_: unknown, record: ParamRuleItem) => {
          const added = overrides[record.itemGUID];
          return added !== undefined ? (
            <Input
              size="small"
              placeholder="备注"
              value={added.remark}
              onChange={(e) => updateRemark(record.itemGUID, e.target.value)}
            />
          ) : (
            <Text type="secondary">—</Text>
          );
        },
      },
      {
        title: '操作',
        key: 'action',
        width: 60,
        render: (_: unknown, record: ParamRuleItem) =>
          overrides[record.itemGUID] !== undefined ? (
            <Button type="link" danger size="small" onClick={() => removeItem(record.itemGUID)}>
              移除
            </Button>
          ) : null,
      },
    ],
    [manageTableW, manageRuleCodeColW, overrides, baseline, unaddedLoaded, allStaged, someStaged, handlePageAll, toggleManageRule, updateRemark, removeItem],
  );

  /** 未保存提示条（主页 03 区 / 参数弹窗；仅「放弃」，保存入口在外层分区标题栏） */
  const savebar = dirtyCount > 0 && (
    <Alert
      className="rule-cfg-savebar"
      type="warning"
      showIcon
      message={`${dirtyCount} 处未保存更改`}
      action={
        <Popconfirm
          title="放弃未保存的更改？"
          description="放弃后回到上次保存状态"
          onConfirm={resetDirty}
          okText="放弃"
          cancelText="取消"
          okButtonProps={{ danger: true }}
        >
          <Button size="small">放弃</Button>
        </Popconfirm>
      }
    />
  );

  return (
    <div className="rule-cfg-page">
      {/* 页面头：紧凑导航条，不抢配置区视觉权重 */}
      <header className="rule-cfg-header">
        <div className="rule-cfg-header-main">
          <button
            type="button"
            className="rule-cfg-back"
            onClick={() => history.push('/reports/list')}
          >
            <ArrowLeftOutlined />
            返回报告列表
          </button>
          <span className="rule-cfg-header-sep" aria-hidden />
          <h1 className="rule-cfg-title">报告配置</h1>
        </div>
        {selectedConfig && (
          <Button
            type="primary"
            loading={cfgFormSaving}
            onClick={() => void handleCfgFormSave()}
          >
            保存配置
          </Button>
        )}
      </header>

      {/* 主体：配置列表（左）+ 配置卡（右） */}
      <div className="rule-cfg-body">
        {/* 左栏：配置列表（配置属性全部集中于右栏配置卡） */}
        <Card
          className="rule-cfg-side-card"
          styles={{ body: { flex: 1, minHeight: 0, overflow: 'auto', padding: 12 } }}
        >
          {/* 区块头：kicker + 等宽计数徽标 */}
          <div className="rule-cfg-side-head">
            <div className="rule-cfg-section-title">配置列表</div>
            <span className="rule-cfg-side-count">{configs.length}</span>
          </div>
          <Button
            block
            type="dashed"
            icon={<PlusOutlined />}
            className="rule-cfg-add-btn"
            onClick={() => setCreateOpen(true)}
          >
            新建配置
          </Button>
          <Spin spinning={configsLoading}>
            {configs.length === 0 && !configsLoading ? (
              <Empty description="暂无配置，请新建" image={Empty.PRESENTED_IMAGE_SIMPLE} />
            ) : (
              <List
                dataSource={configs}
                renderItem={(cfg, index) => {
                  const active = cfg.id === selectedConfigId;
                  // 任务信息：选中项取实时 task（含轮询刷新的终态），其余取列表任务摘要
                  const ti = active && task?.exists ? task : !active ? cfg.task : null;
                  const itemRunning = active && runPhase === 'running';
                  return (
                    <List.Item
                      className={`rule-cfg-item${active ? ' active' : ''}${itemRunning ? ' running' : ''}${ti?.enabled ? ' armed' : ''}`}
                      onClick={() => requestSwitch(cfg)}
                    >
                      <div className="rule-cfg-item-body">
                        <div className="rule-cfg-item-head">
                          {/* 幽灵序号：20px 极细 mono（200 vs 名称 700 极端字重对比），与右栏 01/02/03 编号同源 */}
                          <span className="rule-cfg-item-index">{String(index + 1).padStart(2, '0')}</span>
                          <span className="rule-cfg-item-name" title={cfg.name}>
                            {cfg.name}
                          </span>
                          <Popconfirm
                            title={`删除配置「${cfg.name}」？`}
                            description="将同时删除其已添加规则与定时任务"
                            onConfirm={(e) => {
                              e?.stopPropagation();
                              void handleDelete(cfg);
                            }}
                            onCancel={(e) => e?.stopPropagation()}
                          >
                            <Button
                              className="rule-cfg-item-del"
                              type="text"
                              size="small"
                              danger
                              icon={<DeleteOutlined />}
                              onClick={(e) => e.stopPropagation()}
                            />
                          </Popconfirm>
                        </div>
                        <div className="rule-cfg-item-meta">
                          {cfg.satelliteName || '-'} · {periodToLabel(cfg.periodDays)} ·{' '}
                          {/* 当前配置的计数实时反映暂存影响；mono 加粗数字锚点 */}
                          <span className="rule-cfg-item-count">
                            {cfg.id === selectedConfigId ? checkedCount : cfg.itemCount}
                          </span>{' '}
                          条已添加
                        </div>
                        {/* 任务状态行：运行中实时醒目（雷达提速 + 计时）；常规态显示定时档与最近结果 */}
                        {itemRunning ? (
                          <div className="rule-cfg-item-task running">
                            <span className="rule-cfg-radar running" />
                            <span className="rule-cfg-item-task-strong">{runConfirmed ? '运行中' : '启动中…'}</span>
                            <span className="rule-cfg-item-task-time">{fmtElapsed(runElapsed)}</span>
                          </div>
                        ) : ti && (ti.enabled || ti.lastStatus) ? (
                          <div className={`rule-cfg-item-task${ti.enabled ? ' armed' : ''}`}>
                            {ti.enabled && (
                              <>
                                {/* 在役信号：轨道标记（金环 + 卫星点环绕，动效锁定标记自身不扩散行容器）；
                                    旋转雷达仅保留给 running */}
                                <span className="rule-cfg-mark" />
                                <span className="rule-cfg-item-task-cron">{scheduleToLabel(ti.cronExpr, cfg.periodDays)}</span>
                              </>
                            )}
                            {ti.lastStatus === 'running' ? (
                              <span className="rule-cfg-item-task-status running">● 运行中</span>
                            ) : ti.lastRunAt ? (
                              <span className="rule-cfg-item-task-status">
                                {ti.lastRunAt.replace('T', ' ').slice(0, 16)}
                              </span>
                            ) : null}
                          </div>
                        ) : null}
                      </div>
                    </List.Item>
                  );
                }}
              />
            )}
          </Spin>
        </Card>

        {/* 右栏：配置卡（01 配置信息 / 02 定时任务 / 03 参数规则摘要） */}
        <Card
          className="rule-cfg-detail-card"
          styles={{ body: { flex: 1, minHeight: 0, overflow: 'auto', padding: 16 } }}
        >
          {!selectedConfig ? (
            <div className="rule-cfg-empty-main">
              <div>还没有任何配置</div>
              <div style={{ fontSize: 12 }}>请点击左侧「＋ 新建配置」开始</div>
            </div>
          ) : (
            <>
              {/* ===== 01 配置信息（与参数规则/版本统计一并经顶部「保存配置」落库） ===== */}
              <section className="rule-cfg-sec">
                <div className="rule-cfg-sec-head">
                  <div className="rule-cfg-sec-title">
                    <span className="rule-cfg-sec-no">01</span>配置信息
                  </div>
                </div>
                <div className="rule-cfg-form">
                  <div className="rule-cfg-form-row">
                    <Text type="secondary" className="rule-cfg-form-label">
                      配置名称
                    </Text>
                    <Input
                      value={cfgFormName}
                      maxLength={50}
                      placeholder="如：203星日常判读"
                      onChange={(e) => setCfgFormName(e.target.value)}
                    />
                  </div>
                  <div className="rule-cfg-form-row">
                    <Text type="secondary" className="rule-cfg-form-label">
                      卫星（创建后不可更改）
                    </Text>
                    <Space size={6} wrap>
                      <Tag style={{ marginInlineEnd: 0 }}>{selectedConfig.satelliteName || '未命名卫星'}</Tag>
                      <Text type="secondary" style={{ fontSize: 11 }}>
                        已添加规则绑定该星规则库
                      </Text>
                    </Space>
                  </div>
                  <div className="rule-cfg-form-row">
                    <Text type="secondary" className="rule-cfg-form-label">
                      报告周期
                    </Text>
                    <Space size={6}>
                      <PeriodPicker
                        mode={periodMode}
                        customDays={customPeriodDays}
                        onModeChange={(m) => handlePeriodChange(m, m === CUSTOM_PERIOD ? customPeriodDays : null)}
                        onCustomDaysChange={(d) => handlePeriodChange(CUSTOM_PERIOD, d)}
                      />
                    </Space>
                  </div>
                  <div className="rule-cfg-form-row">
                    <Text type="secondary" className="rule-cfg-form-label">
                      负责人
                    </Text>
                    <Input
                      value={cfgFormOwner}
                      maxLength={32}
                      placeholder="如：张三"
                      onChange={(e) => setCfgFormOwner(e.target.value)}
                    />
                  </div>
                  <div className="rule-cfg-form-row">
                    <Text type="secondary" className="rule-cfg-form-label">
                      配置说明
                    </Text>
                    <Input.TextArea
                      value={cfgFormRemark}
                      maxLength={200}
                      rows={2}
                      placeholder="配置用途、参数范围等（可选）"
                      onChange={(e) => setCfgFormRemark(e.target.value)}
                    />
                  </div>
                </div>
              </section>

              {/* ===== 02 定时任务（本地暂存；立即执行运行态面板：触发 → running → 终态闭环） ===== */}
              <section className="rule-cfg-sec">
                <div className="rule-cfg-sec-head">
                  <div className="rule-cfg-sec-title">
                    <span className="rule-cfg-sec-no">02</span>定时任务
                  </div>
                </div>
                {/* 运行态面板：running=脉冲点+计时+不定长进度条；终态=成败横幅（驻留 8s 后回落） */}
                {runPhase === 'running' && (
                  <div className="rule-cfg-run-panel running">
                    <span className="rule-cfg-run-pulse" />
                    <span className="rule-cfg-run-label">{runConfirmed ? '任务运行中' : '任务启动中…'}</span>
                    <span className="rule-cfg-run-time">{fmtElapsed(runElapsed)}</span>
                    <div className="rule-cfg-run-bar" />
                  </div>
                )}
                {(runPhase === 'success' || runPhase === 'failed') && (
                  <div className={`rule-cfg-run-panel ${runPhase}`}>
                    <span className="rule-cfg-run-label">
                      {runPhase === 'success' ? '✓ 执行成功' : '✕ 执行失败'}
                    </span>
                    {task?.lastMessage && <span className="rule-cfg-run-msg">{task.lastMessage}</span>}
                  </div>
                )}
                <Space direction="vertical" size={8} style={{ width: '100%' }}>
                  <Space size={6}>
                    <Switch
                      checked={taskEnabled}
                      loading={taskSaving}
                      onChange={(checked) => setTaskEnabled(checked)}
                    />
                    <Text>启用定时任务</Text>
                  </Space>
                  {/* 日程由报告周期草稿驱动（01 区）：周期档位决定配置项（时刻/星期/日期） */}
                  <Space size={6}>
                    <Text type="secondary">执行周期：</Text>
                    <Text>{periodToLabel(schedPeriodDays)}</Text>
                  </Space>
                  {schedMode === 'auto' ? (
                    <>
                      <Space size={6} wrap>
                        {schedKind === 'weekly' && (
                          <>
                            <Text type="secondary">每</Text>
                            <Select
                              size="small"
                              style={{ width: 84 }}
                              value={schedDow}
                              onChange={(v) => applyScheduleChange({ dow: v })}
                              options={[1, 2, 3, 4, 5, 6, 0].map((d) => ({ label: `周${DOW_LABELS[d]}`, value: d }))}
                            />
                          </>
                        )}
                        {schedKind === 'yearly' && (
                          <Select
                            size="small"
                            style={{ width: 84 }}
                            value={schedMonth}
                            onChange={(v) => applyScheduleChange({ month: v })}
                            options={Array.from({ length: 12 }, (_, i) => ({ label: `${i + 1} 月`, value: i + 1 }))}
                          />
                        )}
                        {(schedKind === 'monthly' || schedKind === 'quarterly' || schedKind === 'yearly') && (
                          <Select
                            size="small"
                            style={{ width: 84 }}
                            value={schedDom}
                            onChange={(v) => applyScheduleChange({ dom: v })}
                            options={Array.from({ length: 31 }, (_, i) => ({ label: `${i + 1} 日`, value: i + 1 }))}
                          />
                        )}
                        <Text type="secondary">执行时间</Text>
                        <TimePicker
                          size="small"
                          format="HH:mm:ss"
                          allowClear={false}
                          // dayjs 原生可解析 'YYYY-MM-DD HH:mm:ss'，无需 customParseFormat 插件；
                          // 去除 minuteStep：秒级场景下时/分/秒均按默认步进 1 任选
                          value={dayjs(`2000-01-01 ${schedTime}`)}
                          onChange={(_v, ds) => applyScheduleChange({ time: ds as string })}
                        />
                      </Space>
                      {schedKind === 'every-n-days' && (
                        <Text type="secondary" style={{ fontSize: 12 }}>
                          按每月 1 日起步进（如每月 1/4/…/31 日），跨月重新起算
                        </Text>
                      )}
                      {schedKind === 'quarterly' && (
                        <Text type="secondary" style={{ fontSize: 12 }}>
                          于 1/4/7/10 月执行
                        </Text>
                      )}
                      {(schedKind === 'monthly' || schedKind === 'quarterly' || schedKind === 'yearly') && schedDom >= 29 && (
                        <Text type="warning" style={{ fontSize: 12 }}>
                          无 {schedDom} 日的月份（如 2 月）当月不执行
                        </Text>
                      )}
                      <Space size={6}>
                        <Text type="secondary" style={{ fontSize: 12 }}>
                          {currentScheduleCron} · {scheduleToLabel(currentScheduleCron, schedPeriodDays)}
                        </Text>
                        <Button type="link" size="small" style={{ padding: 0 }} onClick={enterCustomCronMode}>
                          改用自定义表达式
                        </Button>
                      </Space>
                    </>
                  ) : (
                    <Space size={6}>
                      <Input
                        size="small"
                        style={{ width: 140 }}
                        placeholder="0 0 18 * * *"
                        value={customCron}
                        onChange={(e) => setCustomCron(e.target.value)}
                        onPressEnter={handleApplyCustomCron}
                      />
                      <Button size="small" onClick={handleApplyCustomCron}>
                        校验
                      </Button>
                      <Button type="link" size="small" style={{ padding: 0 }} onClick={exitCustomCronMode}>
                        回到按周期配置
                      </Button>
                    </Space>
                  )}
                  {task?.exists && (
                    <Text type="secondary" style={{ fontSize: 12 }}>
                      最近：
                      <Badge
                        status={recentExecBadge(task.lastStatus, task.lastMessage)}
                        text={recentExecLabel(task.lastStatus, task.lastMessage)}
                      />
                      {task.lastRunAt ? ` · ${task.lastRunAt.replace('T', ' ').slice(0, 16)}` : ''}
                    </Text>
                  )}
                  <Button
                    size="small"
                    icon={<PlayCircleOutlined />}
                    loading={triggering || runPhase === 'running'}
                    disabled={!task?.exists || runPhase === 'running'}
                    onClick={() => void handleTrigger()}
                  >
                    {runPhase === 'running' ? '执行中…' : '立即执行'}
                  </Button>
                  <Text type="secondary" style={{ fontSize: 11 }}>
                    周期 / 时刻 / 启用均为暂存，点顶部「保存配置」后生效
                  </Text>
                </Space>
              </section>

              {/* ===== 03 参数规则（参数的浏览/添加/移除/备注在弹窗中；此处仅按包摘要 + 保存条） ===== */}
              <section className="rule-cfg-sec">
                <div className="rule-cfg-sec-head">
                  <div className="rule-cfg-sec-title">
                    <span className="rule-cfg-sec-no">03</span>参数规则
                  </div>
                  <Space size={8}>
                    <span className="rule-cfg-mono">
                      已添加 <b>{checkedCount}</b> 条
                    </span>
                    <Button type="primary" onClick={() => openManageModal('')}>
                      管理参数
                    </Button>
                  </Space>
                </div>
                {pkgChips.length === 0 ? (
                  <div className="rule-cfg-empty-box">
                    <div>该配置还没有添加参数规则</div>
                    <Button type="primary" icon={<PlusOutlined />} onClick={() => openManageModal('')}>
                      ＋ 添加参数
                    </Button>
                  </div>
                ) : (
                  <>
                    <div className="rule-cfg-chips">
                      {pkgChips.map((c) => (
                        <button
                          key={c.guid}
                          className="rule-cfg-chip"
                          title="打开参数弹窗并定位到该包"
                          onClick={() => openManageModal(c.guid)}
                        >
                          <span className="rule-cfg-chip-label">{c.label}</span>
                          <span className="rule-cfg-chip-n">{c.n}</span>
                        </button>
                      ))}
                    </div>
                    <Text type="secondary" style={{ fontSize: 11 }}>
                      点击参数包可进入弹窗管理规则；弹窗内改动均为暂存，点顶部「保存配置」统一落库
                    </Text>
                  </>
                )}
                {savebar}
              </section>

              {/* ===== 04 星上软件版本统计（与判读规则分离，按 B_PARAM 代号配置） ===== */}
              <VersionConfigSection
                ref={versionSectionRef}
                configId={selectedConfig.id}
                styleCode={selectedConfig.styleCode}
                parentGUID={selectedConfig.parentGUID}
                satelliteName={selectedConfig.satelliteName}
              />
            </>
          )}
        </Card>
      </div>

      {/* 切换守卫 Modal */}
      <Modal
        title="有未保存的更改"
        open={switchGuardId !== ''}
        onCancel={() => setSwitchGuardId('')}
        footer={[
          <Button key="cancel" onClick={() => setSwitchGuardId('')}>
            取消
          </Button>,
          <Button key="discard" onClick={() => void confirmSwitch(false)}>
            放弃更改并切换
          </Button>,
          <Button key="save" type="primary" onClick={() => void confirmSwitch(true)}>
            保存并切换
          </Button>,
        ]}
      >
        <Text>当前配置有 {dirtyCount} 处未保存的更改，切换前如何处理？</Text>
      </Modal>

      {/* 新建配置 Modal（周期仅预设档，对齐原型） */}
      <Modal
        title="新建配置"
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        onOk={() => void handleCreate()}
        okText="创建"
        confirmLoading={creating}
        destroyOnClose
      >
        <Space direction="vertical" style={{ width: '100%' }} size={12}>
          <div>
            <Text>配置名称</Text>
            <Input
              placeholder="如：203星日常判读"
              value={newName}
              maxLength={50}
              onChange={(e) => setNewName(e.target.value)}
            />
          </div>
          <div>
            <Text>卫星</Text>
            <Select
              style={{ width: '100%' }}
              placeholder="请选择卫星"
              value={newSatelliteId || undefined}
              onChange={(v) => setNewSatelliteId(String(v))}
              loading={satelliteLoading}
              showSearch
              optionFilterProp="label"
              options={satellites.map((s) => ({
                value: s.id,
                label: `${s.satelliteName}（${s.satelliteCode || '-'}）`,
              }))}
            />
          </div>
          <div>
            <Text>报告周期</Text>
            <div>
              <Segmented
                options={PERIOD_PRESETS.map((p) => ({ label: p.label, value: p.value }))}
                value={typeof newPeriodMode === 'number' ? newPeriodMode : DEFAULT_PERIOD_DAYS}
                onChange={(val) => setNewPeriodMode(typeof val === 'number' ? val : DEFAULT_PERIOD_DAYS)}
              />
            </div>
          </div>
          <div>
            <Text>负责人</Text>
            <Input
              placeholder="如：张三"
              value={newOwner}
              maxLength={32}
              onChange={(e) => setNewOwner(e.target.value)}
            />
          </div>
          <div>
            <Text>配置说明</Text>
            <Input.TextArea
              placeholder="配置用途、参数范围等（可选）"
              value={newRemark}
              maxLength={200}
              rows={2}
              onChange={(e) => setNewRemark(e.target.value)}
            />
          </div>
          <Text type="secondary">创建后为空配置，请通过「管理参数」弹窗按包勾选需要校验的参数规则。</Text>
        </Space>
      </Modal>

      {/* 参数规则管理 Modal：左栏包单选浏览；搜索框覆盖全部参数包（勾选即暂存 + 保存条统一提交） */}
      <Modal
        title={
          <Space size={12} align="center">
            <span className="rule-cfg-kicker">Param Workspace</span>
            <span className="rule-cfg-modal-title">参数规则管理</span>
            {selectedConfig && <Tag>{selectedConfig.satelliteName}</Tag>}
            <span className="rule-cfg-modal-hint">按当前配置卫星拉取已发布判读规则 · 勾选即暂存</span>
          </Space>
        }
        open={manageOpen}
        onCancel={() => setManageOpen(false)}
        width="calc(100vw - 32px)"
        centered
        rootClassName="rule-cfg-modal"
        destroyOnHidden
        footer={
          <div className="rule-cfg-modal-foot">
            <span className="rule-cfg-modal-foot-hint">
              勾选 / 取消勾选 / 备注 /「添加全部匹配」均为暂存，关闭后点顶部「保存配置」统一落库
            </span>
            <Button onClick={() => setManageOpen(false)}>关闭</Button>
          </div>
        }
      >
        <div className="rule-cfg-modal-body rule-cfg-modal-body--flat">
          {/* 全宽：按卫星拉 /api/v1/judge/rules（已发布）+ 搜索 / 批量 / 勾选暂存 */}
          <div className="rule-cfg-modal-main">
            <Space className="rule-cfg-modal-toolbar" wrap>
              <Input.Search
                placeholder="搜索规则编码 / 名称（回车生效）"
                allowClear
                style={{ width: 320 }}
                value={manageSearchInput}
                onChange={(e) => setManageSearchInput(e.target.value)}
                onSearch={(value) => setManageKeyword(value)}
              />
              <Button
                type="primary"
                icon={<ThunderboltOutlined />}
                loading={bulkAdding}
                disabled={manageTotal === 0 || !manageSatelliteId}
                onClick={handleBulkAdd}
              >
                添加全部匹配（{manageTotal}）
              </Button>
              <Text type="secondary" className="rule-cfg-mono">
                {!manageSatelliteId
                  ? '无法解析当前配置的卫星 ID'
                  : manageKeyword.trim()
                    ? `匹配 ${manageTotal} 条已发布规则`
                    : `本星已发布规则 ${manageTotal} 条 · 已添加 ${checkedCount} 条`}
              </Text>
            </Space>
            <div className="rule-cfg-modal-table" ref={manageTableRef}>
              <Table
                className="rule-cfg-table"
                virtual
                columns={manageColumns}
                dataSource={manageRules}
                rowKey="itemGUID"
                loading={manageLoading}
                size="small"
                locale={{
                  emptyText: !manageSatelliteId
                    ? '无法解析卫星 ID，请确认配置已绑定 platform 卫星'
                    : manageKeyword.trim()
                      ? '没有匹配的规则'
                      : '该卫星暂无已发布判读规则',
                }}
                onRow={(record) => {
                  const inDraft = overrides[record.itemGUID] !== undefined;
                  const stagedRemove = !inDraft && baseline[record.itemGUID] !== undefined;
                  return {
                    className: inDraft
                      ? 'rule-cfg-row-added'
                      : stagedRemove
                        ? 'rule-cfg-row-changed'
                        : '',
                    style: { cursor: 'pointer' },
                    onClick: (e) => {
                      // 复选框 / 备注输入 / 按钮自行处理，避免与行点击双重触发
                      if ((e.target as HTMLElement).closest('input, .ant-checkbox-wrapper, button, textarea')) {
                        return;
                      }
                      toggleManageRule(record);
                    },
                  };
                }}
                pagination={false}
                scroll={{ x: manageTableW, y: manageTableBodyH }}
              />
            </div>
            {savebar}
          </div>
        </div>
      </Modal>
    </div>
  );
};

export default RuleConfigPage;
