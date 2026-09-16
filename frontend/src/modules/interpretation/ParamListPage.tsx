import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Button,
  Cascader,
  Drawer,
  Input,
  Select,
  Space,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { history } from '@umijs/max';
import {
  listPackages,
  listParams,
  listSatellites,
  type PackageListItem,
  type SatelliteListItem,
} from '@/platform/services/interpretation';
import { reloadAndResetPage } from './tableHelpers';

// 处理方法字典（与设计文档一致）。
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

const paramTypeLabels: Record<number, string> = {
  0: '未分类',
  1: '数值类',
  2: '二元状态',
  3: '多元状态',
  4: '健康状态',
  5: '无描述状态',
  6: '内存类',
  7: '时间类',
  8: '常规计数',
  9: '错误计数',
  10: '系统类',
  11: '无用类',
};

// 参数分类 tag 颜色（与 paramTypeLabels 编号一一对应）。
// 颜色选型参考 antd Tag 预设色板，按「类目语义」分组，便于人眼快速识别：
//   - 灰色 = 未分类 / 无用类（无业务价值）
//   - 蓝色 = 数值类（最常见的核心数据）
//   - 绿色 = 状态类（健康/正常相关）
//   - 黄色 = 状态类（需关注：多元 / 健康）
//   - 橙色 = 状态类（异常相关：错误计数）
//   - 紫色 = 系统类 / 内存类
//   - 青色 = 时间类 / 常规计数
const paramTypeColors: Record<number, string> = {
  0: 'default',  // 未分类
  1: 'blue',     // 数值类
  2: 'green',    // 二元状态
  3: 'lime',     // 多元状态
  4: 'gold',     // 健康状态
  5: 'warning',  // 无描述状态
  6: 'purple',   // 内存类
  7: 'cyan',     // 时间类
  8: 'geekblue', // 常规计数
  9: 'volcano',  // 错误计数
  10: 'magenta', // 系统类
  11: 'default', // 无用类
};

// Cascader 的扁平化选项类型
interface PackageCascaderOption {
  value: string;
  label: string;
  children?: PackageCascaderOption[];
}

const ParamListPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [detailOpen, setDetailOpen] = useState(false);
  const [detailContent, setDetailContent] = useState<any>(null);

  // 卫星 / 包数据，用于下拉 + 名称映射 + 二级联动
  const [satelliteOptions, setSatelliteOptions] = useState<SatelliteListItem[]>([]);
  const [packageOptions, setPackageOptions] = useState<PackageListItem[]>([]);

  // 外部受控搜索条件
  const [paramKeyword, setParamKeyword] = useState<string>('');
  const [cascaderValue, setCascaderValue] = useState<[string, string] | undefined>(undefined);
  const [paraTypeFilter, setParaTypeFilter] = useState<number | undefined>(undefined);
  const [procIdFilter, setProcIdFilter] = useState<number | undefined>(undefined);
  // cascaderValue 解构： [satelliteId, packageId]
  const satelliteIdFilter = cascaderValue?.[0];
  const packageIdFilter = cascaderValue?.[1];

  // URL ?package_id=xxx 锁定
  const [locationSearch, setLocationSearch] = useState<string>(
    typeof window !== 'undefined' ? window.location.search : '',
  );
  useEffect(() => {
    if (typeof window === 'undefined') return;
    const sync = () => setLocationSearch(window.location.search);
    window.addEventListener('popstate', sync);
    const wrap = (orig: any) => function (this: unknown, ...args: any[]) {
      const r = orig.apply(this, args);
      window.dispatchEvent(new Event('locationchange'));
      return r;
    } as any;
    const h: any = (window as any).history;
    if (h && !h.__patched) {
      h.pushState = wrap(h.pushState);
      h.replaceState = wrap(h.replaceState);
      h.__patched = true;
    }
    window.addEventListener('locationchange', sync);
    return () => {
      window.removeEventListener('popstate', sync);
      window.removeEventListener('locationchange', sync);
    };
  }, []);

  const lockedPackageId = useMemo<string | undefined>(() => {
    if (!locationSearch) return undefined;
    const params = new URLSearchParams(locationSearch);
    const v = params.get('package_id');
    return v && v.trim() !== '' ? v : undefined;
  }, [locationSearch]);

  // 立即触发 ProTable 重新加载并重置分页到第 1 页
  const reload = () => reloadAndResetPage(actionRef);

  // 加载卫星列表（用于下拉 / 名称映射 / 联动第一级）
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const resp = await listSatellites({ page: 1, page_size: 500 });
        if (!cancelled) setSatelliteOptions(resp.list || []);
      } catch (e) {
        // ignore
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  // 加载包列表（用于名称映射 / 联动第二级）
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        // page_size 加大以支持更多包
        const resp = await listPackages({ page: 1, page_size: 1000 });
        if (!cancelled) setPackageOptions(resp.list || []);
      } catch (e) {
        // ignore
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  // satelliteId -> satelliteName 映射
  const satelliteNameById = useMemo(() => {
    const m: Record<string, string> = {};
    satelliteOptions.forEach((s) => {
      m[s.id] = s.satelliteName;
    });
    return m;
  }, [satelliteOptions]);

  // packageId -> packageName 映射
  const packageNameById = useMemo(() => {
    const m: Record<string, string> = {};
    packageOptions.forEach((p) => {
      m[p.id] = p.packageName;
    });
    return m;
  }, [packageOptions]);

  // Cascader 选项：按 satelliteId 分组 packages
  const cascaderOptions: PackageCascaderOption[] = useMemo(() => {
    const map: Record<string, PackageCascaderOption> = {};
    satelliteOptions.forEach((s) => {
      map[s.id] = {
        value: s.id,
        label: `${s.satelliteName} (${s.satelliteCode})`,
        children: [],
      };
    });
    packageOptions.forEach((p) => {
      const node = map[p.satelliteId];
      if (!node) return;
      if (!node.children) node.children = [];
      node.children!.push({
        value: p.id,
        label: `${p.packageName} (${p.packageCode})`,
      });
    });
    return Object.values(map);
  }, [satelliteOptions, packageOptions]);

  // 当 URL 携带 package_id 时，自动选中对应 cascader 项
  useEffect(() => {
    if (lockedPackageId && packageOptions.length > 0 && !cascaderValue) {
      const pkg = packageOptions.find((p) => p.id === lockedPackageId);
      if (pkg) {
        setCascaderValue([pkg.satelliteId, pkg.id]);
      }
    }
  }, [lockedPackageId, packageOptions, cascaderValue]);

  // 参数分类 / 处理方法 搜索选项
  const paraTypeOptions = useMemo(
    () => Object.entries(paramTypeLabels).map(([v, l]) => ({ value: Number(v), label: l })),
    [],
  );
  const procIdOptions = useMemo(
    () => Object.entries(procLabels).map(([v, l]) => ({ value: Number(v), label: l })),
    [],
  );

  const clearPackageFilter = () => {
    history.replace({ pathname: '/interpretation/params', query: {} });
    setCascaderValue(undefined);
    reload();
  };

  const columns: ProColumns<any>[] = [
    {
      title: 'ID',
      dataIndex: 'id',
      width: 180, // 容纳 19 位雪花 ID
      copyable: true,
      hideInSearch: true,
    },
    {
      // 移到第 2 列：所属卫星（显示名称）
      title: '所属卫星',
      dataIndex: 'satelliteId',
      width: 200,
      hideInSearch: true,
      render: (_, r) => (
        <Tag color="geekblue">
          {satelliteNameById[r.satelliteId] || r.satelliteId}
        </Tag>
      ),
    },
    {
      // 移到第 3 列：所属遥测包（显示名称）
      title: '所属遥测包',
      dataIndex: 'packageId',
      width: 200,
      hideInSearch: true,
      render: (_, r) => (
        <Tag color="cyan">
          {packageNameById[r.packageId] || r.packageId}
        </Tag>
      ),
    },
    {
      title: '参数名称',
      dataIndex: 'paraName',
      width: 200,
      hideInSearch: true,
    },
    {
      title: '参数编码',
      dataIndex: 'paraCode',
      width: 160,
      hideInSearch: true,
    },
    {
      title: '参数分类',
      dataIndex: 'paraType',
      width: 120,
      render: (_, r) => {
        const color = paramTypeColors[r.paraType] ?? 'default';
        return (
          <Tag color={color}>{paramTypeLabels[r.paraType] ?? r.paraType}</Tag>
        );
      },
    },
    {
      title: '处理方法',
      dataIndex: 'procId',
      width: 130,
      render: (_, r) => (
        <Tag color="blue">{procLabels[r.procId] ?? r.procId}</Tag>
      ),
    },
    {
      title: '处理描述',
      dataIndex: 'procDesc',
      ellipsis: true,
      width: 240,
      hideInSearch: true,
    },
    {
      title: '创建时间',
      dataIndex: 'createAt',
      valueType: 'dateTime',
      width: 170,
      hideInSearch: true,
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
          onClick={() => {
            setDetailContent(record);
            setDetailOpen(true);
          }}
        >
          详情
        </Button>,
      ],
    },
  ];

  return (
    <PageContainer header={{ title: '遥测参数管理' }}>
      {/* URL 锁定提示 */}
      {lockedPackageId && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message={
            <span>
              当前按所属遥测包过滤：<Typography.Text code copyable>{lockedPackageId}</Typography.Text>
            </span>
          }
          description="该过滤来自 URL 参数，可点击右侧按钮清除。"
          action={
            <Button size="small" onClick={clearPackageFilter}>
              清除过滤
            </Button>
          }
        />
      )}

      {/* 自定义搜索工具栏（值变化即立即查询） */}
      <div
        style={{
          display: 'flex',
          gap: 12,
          alignItems: 'center',
          padding: '12px 0',
          flexWrap: 'wrap',
        }}
      >
        <Input
          placeholder="输入参数名称或参数编码"
          allowClear
          value={paramKeyword}
          onChange={(e) => {
            setParamKeyword(e.target.value);
            reload();
          }}
          style={{ width: 280 }}
        />
        <Cascader
          placeholder="选择卫星 / 遥测包"
          allowClear
          value={cascaderValue}
          onChange={(v) => {
            // v 为 [satelliteId, packageId] 或 undefined
            if (Array.isArray(v) && v.length === 2) {
              setCascaderValue([v[0], v[1]]);
            } else {
              setCascaderValue(undefined);
            }
            reload();
          }}
          options={cascaderOptions}
          showCheckedStrategy="SHOW_CHILD"
          style={{ width: 320 }}
        />
        <Select
          placeholder="参数分类"
          allowClear
          value={paraTypeFilter}
          onChange={(v) => {
            setParaTypeFilter(v);
            reload();
          }}
          style={{ width: 160 }}
          options={paraTypeOptions}
        />
        <Select
          placeholder="处理方法"
          allowClear
          value={procIdFilter}
          onChange={(v) => {
            setProcIdFilter(v);
            reload();
          }}
          style={{ width: 180 }}
          options={procIdOptions}
        />
        <Tooltip title="基础数据由统一接入接口维护，此处仅查看">
          <Tag color="blue">只读</Tag>
        </Tooltip>
      </div>

      <ProTable<any>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={false}
        request={async (params) => {
          const { current, pageSize } = params as any;
          // 优先级：cascader 选择 > URL 锁定
          const effectivePackageId =
            packageIdFilter ||
            (cascaderValue ? packageIdFilter : undefined) ||
            lockedPackageId;
          const resp = await listParams({
            keyword: paramKeyword,
            package_id: effectivePackageId,
            satellite_id: satelliteIdFilter,
            para_type: paraTypeFilter,
            proc_id: procIdFilter,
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
      />

      {/* 参数详情 Drawer（白底蓝色主题） */}
      <Drawer
        title={
          <span>
            <Tag color="purple" style={{ marginRight: 8 }}>
              参数详情
            </Tag>
            {detailContent?.paraName}
            <Typography.Text
              type="secondary"
              style={{ marginLeft: 6, fontWeight: 'normal' }}
            >
              ({detailContent?.paraCode})
            </Typography.Text>
          </span>
        }
        open={detailOpen}
        onClose={() => setDetailOpen(false)}
        width={560}
        styles={{
          body: { background: '#fff', padding: 24 },
          header: { background: '#e6f4ff', borderBottom: '1px solid #91caff' },
        }}
      >
        {detailContent && (
          <Space direction="vertical" style={{ width: '100%' }} size={14}>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>ID</span>
              <Typography.Text copyable style={{ fontFamily: 'monospace' }}>
                {detailContent.id}
              </Typography.Text>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>参数名称</span>
              <span style={detailValueStyle}>{detailContent.paraName}</span>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>参数编码</span>
              <Typography.Text code>{detailContent.paraCode}</Typography.Text>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>参数分类</span>
              <Tag color={paramTypeColors[detailContent.paraType] ?? 'cyan'}>
                {paramTypeLabels[detailContent.paraType] ?? detailContent.paraType}
              </Tag>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>处理方法</span>
              <Tag color="blue">
                {procLabels[detailContent.procId] ?? detailContent.procId}
              </Tag>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>处理描述</span>
              <span style={detailValueStyle}>
                {detailContent.procDesc || (
                  <span style={{ color: 'rgba(0,0,0,0.35)', fontStyle: 'italic' }}>
                    无
                  </span>
                )}
              </span>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>所属卫星</span>
              <Tag color="geekblue">
                {satelliteNameById[detailContent.satelliteId] || detailContent.satelliteId}
              </Tag>
              <Typography.Text
                type="secondary"
                style={{ marginLeft: 6, fontSize: 12 }}
              >
                (ID: {detailContent.satelliteId})
              </Typography.Text>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>所属遥测包</span>
              <Tag color="cyan">
                {packageNameById[detailContent.packageId] || detailContent.packageId}
              </Tag>
              <Typography.Text
                type="secondary"
                style={{ marginLeft: 6, fontSize: 12 }}
              >
                (ID: {detailContent.packageId})
              </Typography.Text>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>创建时间</span>
              <span style={detailValueStyle}>
                {new Date(detailContent.createAt).toLocaleString()}
              </span>
            </div>
          </Space>
        )}
      </Drawer>
    </PageContainer>
  );
};

const detailRowStyle: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  gap: 12,
  paddingBottom: 6,
  borderBottom: '1px dashed #f0f5ff',
};

const detailLabelStyle: React.CSSProperties = {
  width: 110,
  color: '#003a8c',
  fontWeight: 600,
  fontSize: 13,
  flexShrink: 0,
};

const detailValueStyle: React.CSSProperties = {
  color: 'rgba(0,0,0,0.85)',
  fontSize: 13,
};

export default ParamListPage;
