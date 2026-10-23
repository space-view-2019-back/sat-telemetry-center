/**
 * 星上软件版本统计配置区（对齐 sat-telemetry-eval/.../daily-report/VersionConfigSection.tsx）。
 */

import React, { useCallback, useEffect, useImperativeHandle, useLayoutEffect, useMemo, useState } from 'react';
import {
  Alert,
  Button,
  Input,
  Modal,
  Pagination,
  Popconfirm,
  Select,
  Space,
  Spin,
  Table,
  Tag,
  Typography,
  message,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, PlusOutlined } from '@ant-design/icons';
import { fetchParams } from '@/modules/judge/api';
import type { ParamCatalogItem } from '@/modules/judge/types';
import { fetchVersionItems, saveVersionItems } from '../api';
import type { VersionConfigItem } from '../types';
import './RuleConfigPage.css';

const { Text } = Typography;

/** 用 paraCode 有序列表比较，统计增删条数（类别等字段本区不可改） */
function countVersionDirty(baseline: VersionConfigItem[], draft: VersionConfigItem[]): number {
  const baseSet = new Set(baseline.map((it) => it.paraCode));
  const draftSet = new Set(draft.map((it) => it.paraCode));
  let n = 0;
  for (const code of draftSet) if (!baseSet.has(code)) n += 1;
  for (const code of baseSet) if (!draftSet.has(code)) n += 1;
  return n;
}

/** 甲方模板仅两类：CPU软件 / FPGA */
const CATEGORY_CPU = 'CPU软件';
const CATEGORY_FPGA = 'FPGA';

type CategoryFilter = 'all' | typeof CATEGORY_CPU | typeof CATEGORY_FPGA;

const PICKER_BATCH = 50;
const PICKER_SELECT_W = 72;
const PICKER_CODE_W = 72;
const PICKER_CAT_W = 80;

function inferCategory(name: string): string {
  const n = name || '';
  if (/FPGA/i.test(n)) return CATEGORY_FPGA;
  return CATEGORY_CPU;
}

function defaultSoftwareName(code: string, name: string): string {
  const n = (name || '').trim();
  return n || code;
}

interface VersionConfigSectionProps {
  configId: string;
  styleCode: string;
  parentGUID: string;
  satelliteName?: string;
}

/** 供外层顶部「保存配置」统一落库 */
export type VersionConfigSectionHandle = {
  isDirty: () => boolean;
  save: () => Promise<boolean>;
};

/**
 * 04 星上软件版本统计
 * 弹窗对齐「参数规则管理」近全屏工作区：左栏类别单选 + 右栏搜索表。
 * 添加/移除仅暂存；落库由外层顶部「保存配置」统一触发。
 */
const VersionConfigSection = React.forwardRef<VersionConfigSectionHandle, VersionConfigSectionProps>(
  function VersionConfigSection({ configId, styleCode, parentGUID, satelliteName }, ref) {
  /** 服务端基线；添加/移除只改 draft，点保存才落库 */
  const [baseline, setBaseline] = useState<VersionConfigItem[]>([]);
  const [items, setItems] = useState<VersionConfigItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const [pickerOpen, setPickerOpen] = useState(false);
  const [pickerCategory, setPickerCategory] = useState<CategoryFilter>('all');
  const [pickerSearchInput, setPickerSearchInput] = useState('');
  const [pickerKeyword, setPickerKeyword] = useState('');
  const [pickerLoading, setPickerLoading] = useState(false);
  const [pickerRows, setPickerRows] = useState<ParamCatalogItem[]>([]);
  const [pickerTotal, setPickerTotal] = useState(0);
  const [pickerPage, setPickerPage] = useState(1);
  const [catTotals, setCatTotals] = useState({ all: 0, cpu: 0, fpga: 0 });

  const [tableEl, setTableEl] = useState<HTMLDivElement | null>(null);
  const tableRef = useCallback((el: HTMLDivElement | null) => setTableEl(el), []);
  const [tableBodyH, setTableBodyH] = useState(360);

  const dirtyCount = useMemo(() => countVersionDirty(baseline, items), [baseline, items]);

  const loadItems = useCallback(async () => {
    setLoading(true);
    try {
      const res = await fetchVersionItems(configId);
      const list = res?.items ?? [];
      setBaseline(list);
      setItems(list);
    } catch (e) {
      message.error((e as Error).message || '加载版本统计项失败');
      setBaseline([]);
      setItems([]);
    } finally {
      setLoading(false);
    }
  }, [configId]);

  useEffect(() => {
    void loadItems();
  }, [loadItems]);

  const handleSave = useCallback(async (): Promise<boolean> => {
    setSaving(true);
    try {
      const payload = items.map((it, idx) => ({ ...it, sortOrder: idx + 1 }));
      await saveVersionItems(configId, payload);
      setBaseline(payload);
      setItems(payload);
      return true;
    } catch (e) {
      message.error((e as Error).message || '版本统计保存失败');
      return false;
    } finally {
      setSaving(false);
    }
  }, [configId, items]);

  useImperativeHandle(
    ref,
    () => ({
      isDirty: () => dirtyCount > 0,
      save: handleSave,
    }),
    [dirtyCount, handleSave],
  );

  const resetDirty = useCallback(() => {
    setItems(baseline);
  }, [baseline]);

  const addedCodes = useMemo(() => new Set(items.map((it) => it.paraCode)), [items]);

  const categoryCounts = useMemo(() => {
    let cpu = 0;
    let fpga = 0;
    for (const it of items) {
      if (it.softwareCategory === CATEGORY_FPGA) fpga += 1;
      else cpu += 1;
    }
    return { all: items.length, cpu, fpga };
  }, [items]);

  const loadCatTotals = useCallback(async () => {
    if (!styleCode || !parentGUID) return;
    const base = { styleCode, parentGUID, page: 1, pageSize: 1, versionOnly: true as const };
    try {
      const [all, cpu, fpga] = await Promise.all([
        fetchParams(base),
        fetchParams({ ...base, softwareCategory: CATEGORY_CPU }),
        fetchParams({ ...base, softwareCategory: CATEGORY_FPGA }),
      ]);
      setCatTotals({
        all: Number(all?.total ?? 0),
        cpu: Number(cpu?.total ?? 0),
        fpga: Number(fpga?.total ?? 0),
      });
    } catch {
      /* 左栏计数失败不阻断主列表 */
    }
  }, [styleCode, parentGUID]);

  const loadPicker = useCallback(
    async (pageOverride?: number) => {
      if (!styleCode || !parentGUID) return;
      const page = pageOverride ?? pickerPage;
      setPickerLoading(true);
      try {
        const res = await fetchParams({
          styleCode,
          parentGUID,
          page,
          pageSize: PICKER_BATCH,
          keyword: pickerKeyword.trim() || undefined,
          versionOnly: true,
          softwareCategory: pickerCategory === 'all' ? undefined : pickerCategory,
        });
        setPickerRows((res?.items as ParamCatalogItem[]) ?? []);
        setPickerTotal(Number(res?.total ?? 0));
      } catch (e) {
        message.error((e as Error).message || '加载版本参数失败');
        setPickerRows([]);
        setPickerTotal(0);
      } finally {
        setPickerLoading(false);
      }
    },
    [styleCode, parentGUID, pickerPage, pickerKeyword, pickerCategory],
  );

  useEffect(() => {
    if (!pickerOpen) return;
    void loadPicker();
  }, [pickerOpen, loadPicker]);

  useLayoutEffect(() => {
    if (!pickerOpen || !tableEl) return;
    const measure = () => {
      const h = tableEl.clientHeight;
      // 扣表头约 39px，给 scroll.y（仅纵向，不设 scroll.x）
      setTableBodyH(Math.max(200, h - 39));
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(tableEl);
    return () => ro.disconnect();
  }, [pickerOpen, tableEl]);

  const openPicker = () => {
    setPickerCategory('all');
    setPickerSearchInput('');
    setPickerKeyword('');
    setPickerPage(1);
    setPickerOpen(true);
    void loadCatTotals();
  };

  const selectPickerCategory = (cat: CategoryFilter) => {
    setPickerCategory(cat);
    setPickerPage(1);
  };

  /** 仅改本地 draft，不调后端 */
  const handleAdd = (row: ParamCatalogItem) => {
    if (addedCodes.has(row.paraCode)) {
      message.info('该参数已添加');
      return;
    }
    if (items.length >= 200) {
      message.warning('版本统计项最多 200 条');
      return;
    }
    setItems((prev) => [
      ...prev,
      {
        paraCode: row.paraCode,
        paraName: row.paraName || '',
        softwareName: defaultSoftwareName(row.paraCode, row.paraName),
        softwareCategory: inferCategory(row.paraName),
        remark: '',
        sortOrder: prev.length + 1,
      },
    ]);
  };

  /** 仅改本地 draft，不调后端 */
  const handleRemove = (paraCode: string) => {
    setItems((prev) => prev.filter((it) => it.paraCode !== paraCode));
  };

  const columns: ColumnsType<VersionConfigItem> = [
    {
      title: '序号',
      width: 56,
      align: 'center',
      render: (_: unknown, __: VersionConfigItem, idx: number) => idx + 1,
    },
    {
      title: '参数代号',
      dataIndex: 'paraCode',
      width: 88,
      render: (v: string) => <span className="rule-cfg-mono">{v}</span>,
    },
    {
      title: '参数名称',
      dataIndex: 'paraName',
      ellipsis: true,
      render: (v: string) => v || <Text type="secondary">-</Text>,
    },
    {
      title: '软件类别',
      dataIndex: 'softwareCategory',
      width: 110,
      render: (v: string) => {
        const cat = v || CATEGORY_CPU;
        return <Tag color={cat === CATEGORY_FPGA ? 'purple' : 'blue'}>{cat}</Tag>;
      },
    },
    {
      title: '',
      width: 48,
      align: 'center',
      render: (_: unknown, row: VersionConfigItem) => (
        <Button
          type="text"
          size="small"
          danger
          icon={<DeleteOutlined />}
          onClick={() => handleRemove(row.paraCode)}
        />
      ),
    },
  ];

  const pickerColumns: ColumnsType<ParamCatalogItem> = [
    {
      title: '参数代号',
      dataIndex: 'paraCode',
      width: PICKER_CODE_W,
      render: (v: string) => <span className="rule-cfg-mono">{v}</span>,
    },
    {
      title: '参数名称',
      dataIndex: 'paraName',
      ellipsis: true,
    },
    {
      title: '软件类别',
      width: PICKER_CAT_W,
      render: (_: unknown, row: ParamCatalogItem) => {
        const cat = inferCategory(row.paraName);
        return <Tag color={cat === CATEGORY_FPGA ? 'purple' : 'blue'}>{cat}</Tag>;
      },
    },
    {
      title: '操作',
      width: PICKER_SELECT_W,
      align: 'center',
      render: (_: unknown, row: ParamCatalogItem) =>
        addedCodes.has(row.paraCode) ? (
          <Button type="link" size="small" danger onClick={() => handleRemove(row.paraCode)}>
            取消
          </Button>
        ) : (
          <Button type="link" size="small" onClick={() => handleAdd(row)}>
            添加
          </Button>
        ),
    },
  ];

  const sideCats: { key: CategoryFilter; label: string; total: number }[] = [
    { key: 'all', label: '全部版本参数', total: catTotals.all },
    { key: CATEGORY_CPU, label: CATEGORY_CPU, total: catTotals.cpu },
    { key: CATEGORY_FPGA, label: CATEGORY_FPGA, total: catTotals.fpga },
  ];

  const catLabel =
    pickerCategory === 'all'
      ? '全部版本参数'
      : pickerCategory === CATEGORY_FPGA
        ? CATEGORY_FPGA
        : CATEGORY_CPU;

  /** 未保存提示：仅「放弃」；保存入口在分区标题栏 / 弹窗页脚 */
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
    <section className="rule-cfg-sec rule-cfg-sec-last">
      <div className="rule-cfg-sec-head">
        <div className="rule-cfg-sec-title">
          <span className="rule-cfg-sec-no">04</span>星上软件版本统计
        </div>
        <Space size={8}>
          <span className="rule-cfg-mono">
            已配置 <b>{items.length}</b> 项
          </span>
          {(loading || saving) && <Spin size="small" />}
          <Button type="primary" icon={<PlusOutlined />} onClick={openPicker}>
            添加版本参数
          </Button>
        </Space>
      </div>

      {items.length === 0 && !loading ? (
        <div className="rule-cfg-empty-box">
          <div>尚未配置星上软件版本统计项</div>
          <Text type="secondary" style={{ fontSize: 12 }}>
            仅两类：CPU软件 / FPGA。从版本参数目录勾选后写入本配置。
          </Text>
          <Button type="primary" icon={<PlusOutlined />} onClick={openPicker}>
            添加版本参数
          </Button>
        </div>
      ) : (
        <>
          <Table
            size="small"
            rowKey="paraCode"
            loading={loading}
            columns={columns}
            dataSource={items}
            pagination={false}
          />
          <Text type="secondary" style={{ fontSize: 11 }}>
            软件类别仅 CPU软件、FPGA；添加 / 移除均为暂存，点顶部「保存配置」统一落库
          </Text>
        </>
      )}

      {savebar}

      <Modal
        title={
          <Space size={12} align="center">
            <span className="rule-cfg-kicker">Version Workspace</span>
            <span className="rule-cfg-modal-title">星上软件版本参数</span>
            {satelliteName ? <Tag>{satelliteName}</Tag> : null}
            <span className="rule-cfg-modal-hint">仅名称含「版本」的遥测参数</span>
          </Space>
        }
        open={pickerOpen}
        onCancel={() => setPickerOpen(false)}
        width={800}
        centered
        rootClassName="rule-cfg-modal"
        destroyOnHidden
        footer={
          <div className="rule-cfg-modal-foot">
            <span className="rule-cfg-modal-foot-hint">
              添加 / 取消均为暂存，关闭后点顶部「保存配置」统一落库；与「03 参数规则」相互独立
            </span>
            <Button onClick={() => setPickerOpen(false)}>关闭</Button>
          </div>
        }
      >
        <div className="rule-cfg-modal-body" style={{ display: 'block', height: 'calc(100vh - 220px)', minHeight: 420 }}>
          <div className="rule-cfg-modal-main" style={{ height: '100%' }}>
            <Space className="rule-cfg-modal-toolbar" wrap>
              <Select
                value={pickerCategory}
                style={{ width: 160 }}
                options={sideCats.map((c) => ({
                  value: c.key,
                  label: `${c.label}（${c.total}）`,
                }))}
                onChange={(v) => selectPickerCategory(v as CategoryFilter)}
              />
              <Input.Search
                placeholder="在当前类别中搜索代号/名称（回车生效）"
                allowClear
                style={{ width: 280 }}
                value={pickerSearchInput}
                onChange={(e) => setPickerSearchInput(e.target.value)}
                onSearch={(value) => {
                  setPickerPage(1);
                  setPickerKeyword(value);
                }}
              />
              <Text type="secondary" className="rule-cfg-mono">
                「{catLabel}」匹配 {pickerTotal} 条 · 已添加{' '}
                {pickerCategory === 'all'
                  ? categoryCounts.all
                  : pickerCategory === CATEGORY_FPGA
                    ? categoryCounts.fpga
                    : categoryCounts.cpu}{' '}
                条
              </Text>
            </Space>
            <div className="rule-cfg-modal-table no-x-scroll" ref={tableRef}>
              <Table
                className="rule-cfg-table"
                size="small"
                rowKey="paraCode"
                loading={pickerLoading}
                columns={pickerColumns}
                dataSource={pickerRows}
                locale={{ emptyText: '该类别下没有匹配的版本参数' }}
                onRow={(record) => ({
                  className: addedCodes.has(record.paraCode) ? 'rule-cfg-row-added' : '',
                })}
                pagination={false}
                scroll={{ y: tableBodyH }}
              />
            </div>
            {savebar}
            <div className="rule-cfg-savebar" style={{ display: 'flex', justifyContent: 'flex-end' }}>
              <Pagination
                current={pickerPage}
                pageSize={PICKER_BATCH}
                total={pickerTotal}
                size="small"
                showSizeChanger={false}
                showTotal={(t) => `共 ${t} 条`}
                onChange={(p) => setPickerPage(p)}
              />
            </div>
          </div>
        </div>
      </Modal>
    </section>
  );
});

export default VersionConfigSection;
