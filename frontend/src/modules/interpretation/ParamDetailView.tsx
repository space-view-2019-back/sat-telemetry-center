import React, { useEffect, useMemo, useState } from 'react';
import { Alert, Empty, Input, Spin, Table, Tag, Tooltip, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import type {
  SatelliteTreePackageNode,
  SatelliteTreeParamNode,
  SatelliteTreeResp,
} from '@/platform/services/interpretation';

// 处理方法字典（与设计文档 1.4.3 节一致）。
const procLabels: Record<number, string> = {
  67: '67-补码',
  68: '68-双精度',
  69: '69-曲线',
  70: '70-浮点',
  77: '77-描述',
  82: '82-直读',
  84: '84-温度',
  87: '87-外挂处理',
  88: '88-补码曲线',
};

const sourceLabels: Record<number, string> = {
  0: 'AIT',
};

const paramTypeLabels: Record<number, string> = {
  0: '未分类',
  1: '数值类',
  2: '状态类（二元状态）',
  3: '状态类（多元状态）',
  4: '状态类（健康状态）',
  5: '状态类（无描述状态）',
  6: '内存类',
  7: '时间类',
  8: '计数类（常规计数）',
  9: '计数类（错误计数）',
  10: '系统类',
  11: '无用类',
};

/**
 * 把过滤后的 params 列表投影成表格行（行 key = param.id 字符串，snowflake 精度无损）。
 * 实际只是一层包装，让 antd Table 直接吃 SatelliteTreeParamNode。
 */
type ParamRow = SatelliteTreeParamNode & { rowKey: string };
type PackageRow = SatelliteTreePackageNode & { rowKey: string };

/** 简易高亮组件：把匹配到的子串加黄底（仅展示用，匹配靠搜索框的 case-insensitive substring 逻辑）。 */
const Highlight: React.FC<{ text: string; kw: string }> = React.memo(({ text, kw }) => {
  if (!kw) return <>{text}</>;
  const lower = text.toLowerCase();
  const k = kw.toLowerCase();
  const idx = lower.indexOf(k);
  if (idx < 0) return <>{text}</>;
  return (
    <>
      {text.slice(0, idx)}
      <mark style={{ background: '#ffe58f', padding: 0 }}>{text.slice(idx, idx + k.length)}</mark>
      {text.slice(idx + k.length)}
    </>
  );
});
Highlight.displayName = 'Highlight';

export interface ParamDetailViewProps {
  tree: SatelliteTreeResp | null;
  loading?: boolean;
  /** 加载失败时的错误信息。 */
  error?: string | null;
}

const ParamDetailView: React.FC<ParamDetailViewProps> = ({ tree, loading, error }) => {
  // 包搜索关键字（左侧过滤）
  const [pkgKw, setPkgKw] = useState('');
  // 参数搜索关键字（右侧过滤）
  const [paramKw, setParamKw] = useState('');
  // 当前选中的包 ID（默认第一个）
  const [selectedPkgId, setSelectedPkgId] = useState<string | null>(null);

  // 树变化时重置选中和搜索框
  useEffect(() => {
    setPkgKw('');
    setParamKw('');
    if (tree && tree.packages.length > 0) {
      setSelectedPkgId(String(tree.packages[0].id));
    } else {
      setSelectedPkgId(null);
    }
  }, [tree]);

  // 左侧：包列表（按 pkgKw 过滤 + 展示匹配数）
  const filteredPackages = useMemo<PackageRow[]>(() => {
    if (!tree) return [];
    const k = pkgKw.trim().toLowerCase();
    const rows: PackageRow[] = [];
    for (const p of tree.packages) {
      // 包内匹配参数也算「这个包命中」（右侧搜索时高亮这些包）
      const pkgHit =
        !k ||
        p.packageName.toLowerCase().includes(k) ||
        p.packageCode.toLowerCase().includes(k) ||
        p.params.some(
          (pm) =>
            pm.paraName.toLowerCase().includes(k) ||
            pm.paraCode.toLowerCase().includes(k),
        );
      if (pkgHit) {
        rows.push({ ...p, rowKey: String(p.id) });
      }
    }
    return rows;
  }, [tree, pkgKw]);

  // 当前选中的包对象（来自原始 tree，未过滤）
  const currentPkg = useMemo<SatelliteTreePackageNode | null>(() => {
    if (!tree || !selectedPkgId) return null;
    return tree.packages.find((p) => String(p.id) === selectedPkgId) ?? null;
  }, [tree, selectedPkgId]);

  // 右侧：参数列表（按 paramKw 过滤当前包）
  const filteredParams = useMemo<ParamRow[]>(() => {
    if (!currentPkg) return [];
    const k = paramKw.trim().toLowerCase();
    const rows: ParamRow[] = [];
    for (const p of currentPkg.params) {
      if (
        !k ||
        p.paraName.toLowerCase().includes(k) ||
        p.paraCode.toLowerCase().includes(k) ||
        (p.procDesc && p.procDesc.toLowerCase().includes(k))
      ) {
        rows.push({ ...p, rowKey: String(p.id) });
      }
    }
    return rows;
  }, [currentPkg, paramKw]);

  // 命中统计（顶栏提示用户「在哪个范围命中多少条」）
  const pkgHitCount = pkgKw.trim() ? filteredPackages.length : (tree?.packages.length ?? 0);
  const paramHitCount = paramKw.trim() ? filteredParams.length : (currentPkg?.params.length ?? 0);

  // ===== 列定义 =====
  const pkgColumns: ColumnsType<PackageRow> = useMemo(
    () => [
      {
        title: '包',
        dataIndex: 'packageName',
        key: 'packageName',
        ellipsis: true,
        render: (_, r) => (
          <div style={{ minWidth: 0 }}>
            <Typography.Text strong ellipsis>
              <Highlight text={r.packageName} kw={pkgKw} />
            </Typography.Text>
            <div>
              <Typography.Text type="secondary" style={{ fontSize: 12 }} copyable>
                <Highlight text={r.packageCode} kw={pkgKw} />
              </Typography.Text>
            </div>
          </div>
        ),
      },
      {
        title: '参数',
        dataIndex: 'paramCount',
        key: 'paramCount',
        width: 64,
        align: 'right',
        render: (n: number) => <Tag color="purple">{n}</Tag>,
      },
    ],
    [pkgKw],
  );

  const paramColumns: ColumnsType<ParamRow> = useMemo(
    () => [
      {
        title: '参数',
        dataIndex: 'paraName',
        key: 'paraName',
        width: 220,
        ellipsis: { showTitle: false },
        render: (_, r) => (
          <Tooltip title={r.paraName} placement="topLeft">
            <Typography.Text strong>
              <Highlight text={r.paraName} kw={paramKw} />
            </Typography.Text>
          </Tooltip>
        ),
      },
      {
        title: '参数编码',
        dataIndex: 'paraCode',
        key: 'paraCode',
        width: 180,
        ellipsis: { showTitle: false },
        render: (code: string) => (
          <Tooltip title={code} placement="topLeft">
            <Typography.Text code copyable={{ tooltips: ['复制编码', '已复制'] }} style={{ fontSize: 12 }}>
              <Highlight text={code} kw={paramKw} />
            </Typography.Text>
          </Tooltip>
        ),
      },
      {
        title: '处理方法',
        dataIndex: 'procId',
        key: 'procId',
        width: 110,
        render: (pid: number) => (
          <Tag color="blue">{procLabels[pid] ?? `procId=${pid}`}</Tag>
        ),
      },
      {
        title: '分类',
        dataIndex: 'paraType',
        key: 'paraType',
        width: 130,
        render: (t: number) =>
          t > 0 ? (
            <Tag color="cyan">{paramTypeLabels[t] ?? `类型${t}`}</Tag>
          ) : (
            <Typography.Text type="secondary">未分类</Typography.Text>
          ),
      },
      {
        title: '处理描述',
        dataIndex: 'procDesc',
        key: 'procDesc',
        // 不设 width：作为弹性列，吸收右栏剩余空间；超长省略号 + Tooltip
        ellipsis: { showTitle: false },
        render: (d: string) =>
          d ? (
            <Tooltip title={d} placement="topLeft">
              <Typography.Text type="secondary">
                <Highlight text={d} kw={paramKw} />
              </Typography.Text>
            </Tooltip>
          ) : (
            <Typography.Text type="secondary" italic>
              无处理描述
            </Typography.Text>
          ),
      },
    ],
    [paramKw],
  );

  // ===== 渲染 =====
  if (loading) {
    return (
      <div style={{ textAlign: 'center', padding: 32 }}>
        <Spin tip="加载中..." />
      </div>
    );
  }
  if (error) {
    return <Alert type="error" message="加载失败" description={error} />;
  }
  if (!tree) {
    return <Empty description="暂无数据" />;
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: 600 }}>
      {/* 顶部信息条：卫星 + 命中统计 */}
      <div
        style={{
          padding: '8px 12px',
          background: '#fafafa',
          border: '1px solid #f0f0f0',
          borderRadius: 4,
          marginBottom: 8,
          display: 'flex',
          alignItems: 'center',
          gap: 12,
          flexWrap: 'wrap',
        }}
      >
        <Tag color="geekblue">卫星</Tag>
        <Typography.Text strong>{tree.satelliteName}</Typography.Text>
        <Typography.Text type="secondary" copyable style={{ fontFamily: 'monospace' }}>
          ({tree.satelliteCode})
        </Typography.Text>
        <Tag>source={sourceLabels[tree.source] ?? tree.source}</Tag>
        <span style={{ flex: 1 }} />
        {pkgKw && (
          <Typography.Text type="secondary">
            包命中 <b style={{ color: '#1677ff' }}>{pkgHitCount}</b> /{' '}
            {tree.packages.length}
          </Typography.Text>
        )}
        {paramKw && currentPkg && (
          <Typography.Text type="secondary">
            参数命中 <b style={{ color: '#1677ff' }}>{paramHitCount}</b> /{' '}
            {currentPkg.params.length}
          </Typography.Text>
        )}
      </div>

      {/* 左右两栏 */}
      <div style={{ display: 'flex', flex: 1, minHeight: 0, gap: 8 }}>
        {/* 左：包列表 */}
        <div
          style={{
            width: 280,
            flexShrink: 0,
            display: 'flex',
            flexDirection: 'column',
            border: '1px solid #f0f0f0',
            borderRadius: 4,
            background: '#fff',
          }}
        >
          <div style={{ padding: 8, borderBottom: '1px solid #f0f0f0' }}>
            <Input.Search
              allowClear
              placeholder="搜索包名/包编码/参数"
              value={pkgKw}
              onChange={(e) => setPkgKw(e.target.value)}
              size="small"
            />
          </div>
          <div style={{ flex: 1, overflow: 'auto' }}>
            <Table<PackageRow>
              size="small"
              columns={pkgColumns}
              dataSource={filteredPackages}
              rowKey="rowKey"
              pagination={false}
              showHeader={false}
              scroll={{ y: 'calc(100% - 80px)' }}
              onRow={(record) => ({
                onClick: () => setSelectedPkgId(record.rowKey),
                style: {
                  cursor: 'pointer',
                  background:
                    record.rowKey === selectedPkgId ? '#e6f4ff' : undefined,
                },
              })}
              locale={{
                emptyText: pkgKw ? '没有匹配的包' : '暂无包',
              }}
            />
          </div>
        </div>

        {/* 右：参数列表 */}
        <div
          style={{
            flex: 1,
            minWidth: 0,
            display: 'flex',
            flexDirection: 'column',
            border: '1px solid #f0f0f0',
            borderRadius: 4,
            background: '#fff',
          }}
        >
          <div
            style={{
              padding: 8,
              borderBottom: '1px solid #f0f0f0',
              display: 'flex',
              alignItems: 'center',
              gap: 8,
            }}
          >
            {currentPkg ? (
              <>
                <Tag color="cyan">遥测包</Tag>
                <Typography.Text strong>{currentPkg.packageName}</Typography.Text>
                <Typography.Text type="secondary" copyable style={{ fontFamily: 'monospace' }}>
                  ({currentPkg.packageCode})
                </Typography.Text>
                <Tag color="purple">{currentPkg.params.length} 参数</Tag>
              </>
            ) : (
              <Typography.Text type="secondary">请选择左侧包</Typography.Text>
            )}
            <span style={{ flex: 1 }} />
            <Input.Search
              allowClear
              placeholder="搜索参数名/编码/描述"
              value={paramKw}
              onChange={(e) => setParamKw(e.target.value)}
              size="small"
              style={{ width: 220 }}
              disabled={!currentPkg}
            />
          </div>
          <div style={{ flex: 1, overflow: 'auto' }}>
            <Table<ParamRow>
              size="small"
              columns={paramColumns}
              dataSource={filteredParams}
              rowKey="rowKey"
              pagination={false}
              tableLayout="fixed"
              locale={{
                emptyText: !currentPkg
                  ? '请选择左侧包查看参数'
                  : paramKw
                    ? '当前包内没有匹配参数'
                    : '当前包暂无参数',
              }}
            />
          </div>
        </div>
      </div>
    </div>
  );
};

export default ParamDetailView;
