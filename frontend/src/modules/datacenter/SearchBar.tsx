import React, { useEffect, useState } from 'react';
import { Button, Select, Space, Tag, Tooltip, message } from 'antd';
import { DatePicker } from 'antd';
import dayjs, { type Dayjs } from 'dayjs';
import {
  listSatellites,
  listPackages,
  listParams,
  type SatelliteListItem,
  type PackageListItem,
  type ParamListItem,
} from '@/platform/services/interpretation';

/**
 * 把 DatePicker / 快捷按钮产出的 dayjs 强制解释为「北京时间字面」。
 *
 * 关键：
 *  - antd RangePicker 的 dayjs 值 = 用户在日历上看到的字面数字（如 2026-08-04 15:00）；
 *  - 用户的业务约定是「选 8/4 15:00」=「北京时间 8/4 15:00」，即按 +08:00 解释；
 *  - 不同浏览器时区下，`dayjs('2026-08-04 15:00')` 默认按浏览器本地时区解析，物理毫秒
 *    会差 8h（浏览器在 UTC 时是 UTC 8/4 15:00，浏览器在 +08:00 时是 UTC 8/4 07:00）；
 *  - 这里用 `utcOffset(8, true)` 把字面数字强制按 +08:00 解释，保留字面值但重写
 *    物理毫秒，使后续 .toISOString() / 物理毫秒直传 都能拿到正确结果。
 *
 * 例：无论浏览器时区，传入 dayjs('2026-08-04 15:00') → 物理毫秒 = UTC 8/4 07:00。
 *
 * 入库链路：物理毫秒 UTC 8/4 07:00 → 后端 time.Parse 解析 → 物理毫秒保持不变 →
 *   INSERT SQL 按 BeijingLoc 字面化为 "2026-08-04 15:00:00.000" 写入 TDengine，
 *   与「业务上的北京时间 8/4 15:00」一致。
 */
function asBeijing(d: Dayjs): Dayjs {
  return d.utcOffset(8, true);
}

/**
 * 数据中心三类查询页通用的搜索栏。
 *
 * 设计：
 *  - 顶部控件：选择「目标 ID」—— 卫星（必）/ 遥测包（必） / 遥测参数（必）+ 可选 type 过滤；
 *  - 底部控件：时间范围选择 + 快捷按钮（近 1 天 / 近 3 天 / 近 7 天 / 自定义）；
 *  - 默认时间范围：近 7 天（end = 当天 23:59:59, start = 当天 0 点 - 6 天）；
 *  - 默认 ID：列表拉取成功后默认选第一条；
 *  - 列表加载失败 / 为空时提交按钮禁用，并展示提示；
 *
 * 数据全部走 PG interpretation 只读 API：
 *  - listSatellites()           拉全部卫星
 *  - listPackages({satellite_id})   拉某卫星下的包
 *  - listParams({satellite_id, package_id})  拉某包下的参数
 *
 * 父组件用法：
 *   <SearchBar
 *     kind="frame" | "package" | "param"
 *     onSearch={(params) => void}
 *   />
 *   其中 onSearch 接收 { startTime, endTime, satelliteId, packageId?, paramId?, type? }
 */

export type SearchKind = 'frame' | 'package' | 'param';

export interface SearchParams {
  startTime: Dayjs;
  endTime: Dayjs;
  /** 字符串形式（雪花 ID 保精度） */
  satelliteId?: string;
  packageId?: string;
  paramId?: string;
  /** 仅 package / param 模式 */
  type?: 0 | 1;
}

export interface SearchBarProps {
  kind: SearchKind;
  onSearch: (params: SearchParams) => void;
}

const TYPE_OPTIONS = [
  { value: 0, label: '延时 (type=0)' },
  { value: 1, label: '实时 (type=1)' },
];

/**
 * 计算「近 N 天」时间范围：
 *   end   = 当天 23:59:59.999（endOf('day')，业务上即「今天的最后一刻」）
 *   start = end - (N - 1) 天的 0 点（startOf('day')）
 *
 * 业务约定：
 *   - 快捷键「近 1/3/7 天」=「包含今天在内的最近 N 天」；
 *   - end 固定对齐当天 23:59:59，无论用户何时点击，都能看到今天的数据；
 *   - start 用 startOf('day') 对齐自然日 0 点，配合 SQL BETWEEN 查询更直观。
 *
 * 返回的 dayjs 字面值是浏览器本地时区下的「当天 23:59:59」字面，但 validate() 中会
 * 用 asBeijing() 把字面值强制按 +08:00 解释，并重写物理毫秒 —— 因此无论浏览器
 * 在哪个时区，「近 1 天」拿到的物理毫秒都是「北京时间当天 23:59:59」。
 */
function lastNDays(n: number): [Dayjs, Dayjs] {
  const end = dayjs().endOf('day');
  const start = end.subtract(n - 1, 'day').startOf('day');
  return [start, end];
}

const SearchBar: React.FC<SearchBarProps> = ({ kind, onSearch }) => {
  // 外部受控状态
  const [timeRange, setTimeRange] = useState<[Dayjs, Dayjs] | null>(lastNDays(7));
  const [selectedSatelliteId, setSelectedSatelliteId] = useState<string | undefined>(
    undefined,
  );
  const [selectedPackageId, setSelectedPackageId] = useState<string | undefined>(
    undefined,
  );
  const [selectedParamId, setSelectedParamId] = useState<string | undefined>(
    undefined,
  );
  const [type, setType] = useState<0 | 1 | undefined>(undefined);

  // 拉取状态
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [satellites, setSatellites] = useState<SatelliteListItem[]>([]);
  const [packages, setPackages] = useState<PackageListItem[]>([]);
  const [params, setParams] = useState<ParamListItem[]>([]);

  // 初次挂载时拉全部卫星
  useEffect(() => {
    setLoadError(null);
    setLoading(true);
    listSatellites({ page: 1, page_size: 500 })
      .then((resp) => {
        const list = resp.list || [];
        setSatellites(list);
        if (list.length > 0) {
          setSelectedSatelliteId(list[0].id);
        }
      })
      .catch((e: any) => {
        setLoadError(e?.message || '加载卫星列表失败');
      })
      .finally(() => setLoading(false));
  }, []);

  // 选中卫星变化时，按需拉取包 / 参数
  useEffect(() => {
    if (!selectedSatelliteId) {
      setPackages([]);
      setParams([]);
      setSelectedPackageId(undefined);
      setSelectedParamId(undefined);
      return;
    }
    if (kind === 'frame') return; // frame 不需要包和参数

    setLoading(true);
    listPackages({ satellite_id: selectedSatelliteId, page: 1, page_size: 500 })
      .then((resp) => {
        const list = resp.list || [];
        setPackages(list);
        if (list.length > 0) {
          setSelectedPackageId(list[0].id);
        } else {
          setSelectedPackageId(undefined);
        }
        if (kind === 'package') {
          setParams([]);
          setSelectedParamId(undefined);
        }
      })
      .catch((e: any) => {
        setLoadError(e?.message || '加载遥测包列表失败');
      })
      .finally(() => setLoading(false));
  }, [selectedSatelliteId, kind]);

  // 选中包变化时（仅 param 模式），拉取该包下的参数
  useEffect(() => {
    if (kind !== 'param') return;
    if (!selectedSatelliteId || !selectedPackageId) {
      setParams([]);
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
        setParams(list);
        if (list.length > 0) {
          setSelectedParamId(list[0].id);
        } else {
          setSelectedParamId(undefined);
        }
      })
      .catch((e: any) => {
        setLoadError(e?.message || '加载遥测参数列表失败');
      })
      .finally(() => setLoading(false));
  }, [selectedPackageId, selectedSatelliteId, kind]);

  // 提交校验：所有必选项都必须有值
  const validate = (): SearchParams | null => {
    if (!timeRange) {
      message.warning('请先选择时间范围');
      return null;
    }
    if (!selectedSatelliteId) {
      message.warning('请先选择卫星');
      return null;
    }
    if ((kind === 'package' || kind === 'param') && !selectedPackageId) {
      message.warning('请先选择遥测包');
      return null;
    }
    if (kind === 'param' && !selectedParamId) {
      message.warning('请先选择遥测参数');
      return null;
    }
    // 强制把 DatePicker 的 dayjs 字面值按 +08:00 解释（详见 asBeijing 注释）。
    // 后续父组件会用 dayjsToUTCISOString 直传物理毫秒，时区无关。
    return {
      startTime: asBeijing(timeRange[0]),
      endTime: asBeijing(timeRange[1]),
      satelliteId: selectedSatelliteId,
      packageId: selectedPackageId,
      paramId: selectedParamId,
      type,
    };
  };

  const onClickQuery = () => {
    const params = validate();
    if (params) onSearch(params);
  };

  // 快捷时间按钮：近 1 天 / 近 3 天 / 近 7 天
  //
  // 激活判断：end 必须对齐「当天 23:59:59」，且 start = end - (N-1) 天的 0 点。
  // 不能简单 diff 物理毫秒（endOf('day') 与 dayjs() 之间会差几百毫秒），
  // 因此按 dayjs 字面值的「天偏移」做判定。
  const isQuickRangeActive = (n: number): boolean => {
    if (!timeRange) return false;
    const expectedEnd = dayjs().endOf('day');
    const expectedStart = expectedEnd.subtract(n - 1, 'day').startOf('day');
    return (
      timeRange[0].isSame(expectedStart, 'minute') &&
      timeRange[1].isSame(expectedEnd, 'minute')
    );
  };

  const renderQuickTimeButtons = () => (
    <Space.Compact>
      <Button
        size="small"
        onClick={() => setTimeRange(lastNDays(1))}
        type={isQuickRangeActive(1) ? 'primary' : 'default'}
      >
        近 1 天
      </Button>
      <Button
        size="small"
        onClick={() => setTimeRange(lastNDays(3))}
        type={isQuickRangeActive(3) ? 'primary' : 'default'}
      >
        近 3 天
      </Button>
      <Button
        size="small"
        onClick={() => setTimeRange(lastNDays(7))}
        type={isQuickRangeActive(7) ? 'primary' : 'default'}
      >
        近 7 天
      </Button>
    </Space.Compact>
  );

  return (
    <div
      style={{
        display: 'flex',
        flexDirection: 'column',
        gap: 8,
        padding: '12px 0',
      }}
    >
      {/* ============ 第一行：目标 ID 选择 ============ */}
      <Space wrap>
        <span style={{ color: 'rgba(0,0,0,0.65)' }}>目标卫星：</span>
        <Select
          value={selectedSatelliteId}
          onChange={setSelectedSatelliteId}
          placeholder="选择 satelliteId"
          loading={loading && satellites.length === 0}
          disabled={satellites.length === 0}
          style={{ width: 360 }}
          options={satellites.map((s) => ({
            value: s.id,
            label: `${s.satelliteName} (${s.satelliteCode}) - ID: ${s.id}`,
          }))}
          showSearch
          optionFilterProp="label"
        />
        {(kind === 'package' || kind === 'param') && (
          <>
            <span style={{ color: 'rgba(0,0,0,0.65)' }}>目标遥测包：</span>
            <Select
              value={selectedPackageId}
              onChange={setSelectedPackageId}
              placeholder={
                packages.length === 0 ? '该卫星下暂无遥测包' : '选择 packageId'
              }
              loading={loading && packages.length === 0}
              disabled={packages.length === 0}
              style={{ width: 320 }}
              options={packages.map((p) => ({
                value: p.id,
                label: `${p.packageName} (${p.packageCode}) - ID: ${p.id}`,
              }))}
              showSearch
              optionFilterProp="label"
            />
          </>
        )}
        {kind === 'param' && (
          <>
            <span style={{ color: 'rgba(0,0,0,0.65)' }}>目标遥测参数：</span>
            <Select
              value={selectedParamId}
              onChange={setSelectedParamId}
              placeholder={
                params.length === 0 ? '该包下暂无参数' : '选择 paramId'
              }
              loading={loading && params.length === 0}
              disabled={params.length === 0}
              style={{ width: 360 }}
              options={params.map((p) => ({
                value: p.id,
                label: `${p.paraName} (${p.paraCode}) - ID: ${p.id}`,
              }))}
              showSearch
              optionFilterProp="label"
            />
          </>
        )}
        {(kind === 'package' || kind === 'param') && (
          <>
            <span style={{ color: 'rgba(0,0,0,0.65)' }}>类型：</span>
            <Select
              value={type}
              onChange={(v) => setType(v)}
              placeholder="不选则合并 type=0/1"
              allowClear
              options={TYPE_OPTIONS}
              style={{ width: 200 }}
            />
          </>
        )}
      </Space>

      {/* ============ 第二行：时间范围 + 快捷选择 + 查询按钮 ============ */}
      <Space wrap>
        <span style={{ color: 'rgba(0,0,0,0.65)' }}>时间范围：</span>
        <DatePicker.RangePicker
          showTime
          value={timeRange}
          onChange={(v) => setTimeRange(v as [Dayjs, Dayjs] | null)}
          style={{ width: 460 }}
        />
        {renderQuickTimeButtons()}
        <Button type="primary" onClick={onClickQuery}>
          查询
        </Button>
        {loadError && (
          <Tooltip title={loadError}>
            <Tag color="error">PG 基础数据加载失败</Tag>
          </Tooltip>
        )}
        {!loadError && satellites.length === 0 && !loading && (
          <Tooltip title="请先在「判读中心 → 卫星同步日志」执行模拟同步，把卫星/包/参数接入到 PG">
            <Tag color="warning">PG 中暂无卫星基础数据</Tag>
          </Tooltip>
        )}
      </Space>
    </div>
  );
};

export default SearchBar;
