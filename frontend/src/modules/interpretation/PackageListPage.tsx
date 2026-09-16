import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Button,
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
  type ParamListItem,
  type SatelliteListItem,
} from '@/platform/services/interpretation';
import { reloadAndResetPage } from './tableHelpers';

const sourceLabel: Record<number, string> = {
  0: 'AIT',
};

// 参数处理方法字典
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

const PackageListPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [detailOpen, setDetailOpen] = useState(false);
  const [detailContent, setDetailContent] = useState<any>(null);

  // 参数详情 Drawer
  const [paramsOpen, setParamsOpen] = useState(false);
  const [paramsLoading, setParamsLoading] = useState(false);
  const [paramsTitle, setParamsTitle] = useState<string>('');
  const [paramsList, setParamsList] = useState<ParamListItem[]>([]);

  // 卫星下拉选项
  const [satelliteOptions, setSatelliteOptions] = useState<SatelliteListItem[]>([]);

  // 加载全部卫星用于下拉；只拉一次（数据量小时也可每次拉）。
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        // 下拉只关心 id / name / code；分页拉足够多即可（这里拉前 200）
        const resp = await listSatellites({ page: 1, page_size: 200 });
        if (!cancelled) setSatelliteOptions(resp.list || []);
      } catch (e) {
        // 忽略错误：下拉为空时 ProTable 会自动降级为文本输入
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  // 外部受控搜索条件 —— 不依赖 ProTable 内部 search 表单
  const [packageKeyword, setPackageKeyword] = useState<string>('');
  const [satelliteIdFilter, setSatelliteIdFilter] = useState<string | undefined>(undefined);

  // 触发 ProTable 立即重载并重置分页到第 1 页
  const reload = () => reloadAndResetPage(actionRef);

  // 构造卫星下拉选项：{value: id, label: name}
  const satelliteSelectOptions = useMemo(() => {
    return satelliteOptions.map((s) => ({
      value: s.id,
      label: `${s.satelliteName} (${s.satelliteCode})`,
    }));
  }, [satelliteOptions]);

  // satelliteId -> satelliteName 映射，用于列表列展示
  const satelliteNameById = useMemo(() => {
    const m: Record<string, string> = {};
    satelliteOptions.forEach((s) => {
      m[s.id] = s.satelliteName;
    });
    return m;
  }, [satelliteOptions]);

  const onOpenDetail = (record: any) => {
    setDetailContent(record);
    setDetailOpen(true);
  };

  const onOpenParams = async (record: any) => {
    setParamsTitle(
      `${record.satelliteCode || ''} / ${record.packageName} (${record.packageCode}) - 参数详情`,
    );
    setParamsOpen(true);
    setParamsLoading(true);
    setParamsList([]);
    try {
      // 通过 package_id 过滤参数列表
      const resp = await listParams({
        package_id: record.id,
        page: 1,
        page_size: 200,
      });
      // 按参数编码递增排序
      const sorted = [...resp.list].sort((a, b) =>
        a.paraCode.localeCompare(b.paraCode),
      );
      setParamsList(sorted);
    } catch (e: any) {
      // 全局 message 已在 request 拦截器处理
    } finally {
      setParamsLoading(false);
    }
  };

  // 跳转到「遥测参数管理」并带上 packageId 作为 query
  const onJumpToParamPage = (packageId: string) => {
    history.push({
      pathname: '/interpretation/params',
      query: { package_id: packageId },
    });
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
      title: '所属卫星',
      dataIndex: 'satelliteId',
      width: 200,
      hideInSearch: true, // 搜索改用外部受控
      // 列表展示用 satelliteName
      render: (_, r) => (
        <Tag color="geekblue">
          {satelliteNameById[r.satelliteId] || r.satelliteCode || r.satelliteId}
        </Tag>
      ),
    },
    { title: '遥测包名称', dataIndex: 'packageName', width: 200, hideInSearch: true },
    { title: '遥测包编码', dataIndex: 'packageCode', width: 160, hideInSearch: true },
    {
      title: '数据来源',
      dataIndex: 'source',
      width: 100,
      valueType: 'select',
      valueEnum: { 0: { text: 'AIT' } },
      render: (_, r) => <Tag>{sourceLabel[r.source] ?? r.source}</Tag>,
    },
    {
      title: '参数数',
      dataIndex: 'paramCount',
      width: 100,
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
      title: '更新时间',
      dataIndex: 'updateAt',
      valueType: 'dateTime',
      width: 170,
      hideInSearch: true,
    },
    {
      title: '操作',
      valueType: 'option',
      width: 180,
      render: (_, record) => [
        <Button
          key="params"
          type="link"
          size="small"
          onClick={() => onOpenParams(record)}
        >
          参数详情
        </Button>,
        <Button
          key="view"
          type="link"
          size="small"
          onClick={() => onOpenDetail(record)}
        >
          包详情
        </Button>,
      ],
    },
  ];

  return (
    <PageContainer header={{ title: '遥测包管理' }}>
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
          placeholder="输入遥测包名称或遥测包编码"
          allowClear
          value={packageKeyword}
          onChange={(e) => {
            setPackageKeyword(e.target.value);
            reload();
          }}
          style={{ width: 280 }}
        />
        <Select
          placeholder="所属卫星"
          allowClear
          value={satelliteIdFilter}
          onChange={(v) => {
            setSatelliteIdFilter(v);
            reload();
          }}
          showSearch
          optionFilterProp="label"
          style={{ width: 220 }}
          options={satelliteSelectOptions}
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
          const resp = await listPackages({
            keyword: packageKeyword,
            satellite_id: satelliteIdFilter,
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

      {/* 遥测包详情 Drawer（白底蓝色主题） */}
      <Drawer
        title={
          <span>
            <Tag color="blue" style={{ marginRight: 8 }}>
              包详情
            </Tag>
            {detailContent?.packageName}
            <Typography.Text
              type="secondary"
              style={{ marginLeft: 6, fontWeight: 'normal' }}
            >
              ({detailContent?.packageCode})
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
              <span style={detailLabelStyle}>所属卫星</span>
              <Tag color="geekblue">
                {satelliteNameById[detailContent.satelliteId] ||
                  detailContent.satelliteCode ||
                  detailContent.satelliteId}
              </Tag>
              <Typography.Text
                type="secondary"
                style={{ marginLeft: 6, fontSize: 12 }}
              >
                (ID: {detailContent.satelliteId})
              </Typography.Text>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>遥测包名称</span>
              <span style={detailValueStyle}>{detailContent.packageName}</span>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>遥测包编码</span>
              <Typography.Text code>
                {detailContent.packageCode}
              </Typography.Text>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>数据来源</span>
              <Tag color="cyan">{sourceLabel[detailContent.source] ?? detailContent.source}</Tag>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>参数数</span>
              <Tag color="purple">{detailContent.paramCount}</Tag>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>创建时间</span>
              <span style={detailValueStyle}>
                {new Date(detailContent.createAt).toLocaleString()}
              </span>
            </div>
            <div style={detailRowStyle}>
              <span style={detailLabelStyle}>更新时间</span>
              <span style={detailValueStyle}>
                {new Date(detailContent.updateAt).toLocaleString()}
              </span>
            </div>

            <div
              style={{
                marginTop: 12,
                paddingTop: 16,
                borderTop: '1px dashed #d9e8ff',
                display: 'flex',
                gap: 8,
              }}
            >
              <Button
                type="primary"
                onClick={() => {
                  // 先关闭当前包详情 Drawer，再打开参数详情 Drawer。
                  // 使用 setTimeout 关闭动画结束后再开，避免两个 Drawer 互相遮挡。
                  setDetailOpen(false);
                  setTimeout(() => onOpenParams(detailContent), 200);
                }}
              >
                查看参数详情
              </Button>
              <Button
                onClick={() => onJumpToParamPage(detailContent.id)}
              >
                跳转到参数管理
              </Button>
            </div>
          </Space>
        )}
      </Drawer>

      {/* 参数详情 Drawer（白底蓝色主题） */}
      <Drawer
        title={
          <span>
            <Tag color="purple" style={{ marginRight: 8 }}>
              参数详情
            </Tag>
            {paramsTitle.split(' - ')[0]}
          </span>
        }
        open={paramsOpen}
        onClose={() => setParamsOpen(false)}
        width={720}
        loading={paramsLoading}
        styles={{
          body: { background: '#fff', padding: 24 },
          header: { background: '#e6f4ff', borderBottom: '1px solid #91caff' },
        }}
        extra={
          detailContent && (
            <Button
              type="link"
              onClick={() => onJumpToParamPage(detailContent.id)}
            >
              跳转到参数管理 →
            </Button>
          )
        }
      >
        {paramsList.length === 0 ? (
          <div
            style={{
              textAlign: 'center',
              color: 'rgba(0,0,0,0.45)',
              padding: 32,
            }}
          >
            该遥测包暂无参数
          </div>
        ) : (
          <div
            style={{
              border: '1px solid #d9e8ff',
              borderRadius: 6,
              overflow: 'hidden',
            }}
          >
            <div
              style={{
                display: 'grid',
                gridTemplateColumns: '120px 1fr 1fr 130px',
                background: '#e6f4ff',
                padding: '8px 12px',
                fontWeight: 600,
                color: '#003a8c',
                fontSize: 13,
              }}
            >
              <div>参数编码</div>
              <div>参数名称</div>
              <div>处理描述</div>
              <div>处理方法</div>
            </div>
            {paramsList.map((p, idx) => (
              <div
                key={p.id}
                style={{
                  display: 'grid',
                  gridTemplateColumns: '120px 1fr 1fr 130px',
                  padding: '8px 12px',
                  borderTop: idx === 0 ? 'none' : '1px solid #f0f5ff',
                  fontSize: 13,
                  alignItems: 'center',
                  background: idx % 2 === 0 ? '#fff' : '#fafcff',
                }}
              >
                <div>
                  <Typography.Text code>{p.paraCode}</Typography.Text>
                </div>
                <div>{p.paraName}</div>
                <div style={{ color: 'rgba(0,0,0,0.65)' }}>
                  {p.procDesc || (
                    <span style={{ color: 'rgba(0,0,0,0.35)', fontStyle: 'italic' }}>
                      无
                    </span>
                  )}
                </div>
                <div>
                  <Tag color="blue">{procLabels[p.procId] ?? `procId=${p.procId}`}</Tag>
                </div>
              </div>
            ))}
          </div>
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
  width: 84,
  color: '#003a8c',
  fontWeight: 600,
  fontSize: 13,
  flexShrink: 0,
};

const detailValueStyle: React.CSSProperties = {
  color: 'rgba(0,0,0,0.85)',
  fontSize: 13,
};

export default PackageListPage;
