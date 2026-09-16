import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Button,
  Drawer,
  Input,
  Select,
  Space,
  Spin,
  Table,
  Tabs,
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  applyParamClassification,
  classifySatelliteParams,
  getSatelliteTree,
  listSatellites,
  type ClassifyParamsResp,
  type ClassifyResultItem,
  type SatelliteTreeResp,
} from '@/platform/services/interpretation';
import ParamDetailView from './ParamDetailView';
import { reloadAndResetPage } from './tableHelpers';

const sourceLabel: Record<number, string> = {
  0: 'AIT',
};

// 参数分类中文名映射（与后端 ParamTypeNameToInt 对齐）。
// 前端表格用「中文名」展示，提交时取对应的 int。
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

const SatelliteListPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [detailOpen, setDetailOpen] = useState(false);
  const [detailContent, setDetailContent] = useState<any>(null);

  // 树状图 Drawer
  const [treeOpen, setTreeOpen] = useState(false);
  const [treeLoading, setTreeLoading] = useState(false);
  const [treeError, setTreeError] = useState<string | null>(null);
  const [treeData, setTreeData] = useState<SatelliteTreeResp | null>(null);
  const [treeTitle, setTreeTitle] = useState<string>('');

  // AI 参数归类 Drawer
  const [classifyOpen, setClassifyOpen] = useState(false);
  const [classifyLoading, setClassifyLoading] = useState(false);
  const [classifyError, setClassifyError] = useState<string | null>(null);
  const [classifyData, setClassifyData] = useState<ClassifyParamsResp | null>(null);
  const [classifyTitle, setClassifyTitle] = useState<string>('');
  // 表格内每行「是否勾选使用此分类」的状态；key=paramId。
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([]);
  const [applyLoading, setApplyLoading] = useState(false);

  // 外部受控搜索条件 —— 不依赖 ProTable 内部 search 表单
  const [keyword, setKeyword] = useState<string>('');
  const [sourceFilter, setSourceFilter] = useState<number | undefined>(undefined);

  // 触发 ProTable 立即重载并重置分页到第 1 页
  const reload = () => reloadAndResetPage(actionRef);

  const onOpenDetail = (record: any) => {
    setDetailContent(record);
    setDetailOpen(true);
  };

  const onOpenTree = async (record: any) => {
    setTreeTitle(
      `${record.satelliteName} (${record.satelliteCode}) - 参数详情`,
    );
    setTreeOpen(true);
    setTreeLoading(true);
    setTreeError(null);
    setTreeData(null);
    try {
      const resp = await getSatelliteTree(record.id);
      setTreeData(resp);
    } catch (e: any) {
      const msg = e?.message || '加载失败';
      setTreeError(msg);
      message.error(`加载卫星树失败：${msg}`);
    } finally {
      setTreeLoading(false);
    }
  };

  // Drawer 关闭时清理数据，避免下次打开短暂显示旧内容。
  useEffect(() => {
    if (!treeOpen) {
      setTreeData(null);
      setTreeError(null);
      setTreeLoading(false);
    }
  }, [treeOpen]);

  // AI 参数归类 Drawer 关闭时清理 + 重置选中。
  useEffect(() => {
    if (!classifyOpen) {
      setClassifyData(null);
      setClassifyError(null);
      setClassifyLoading(false);
      setSelectedRowKeys([]);
    }
  }, [classifyOpen]);

  // 打开 AI 归类 Drawer，并立即调用接口拉数据。
  const onOpenClassify = async (record: any) => {
    setClassifyTitle(
      `${record.satelliteName} (${record.satelliteCode}) - 参数归类`,
    );
    setClassifyOpen(true);
    setClassifyLoading(true);
    setClassifyError(null);
    setClassifyData(null);
    setSelectedRowKeys([]);
    try {
      const resp = await classifySatelliteParams(record.id);
      setClassifyData(resp);
      // 默认勾选所有「分类会变化」的行（currentType !== newType）。
      const defaultChecked = resp.results
        .filter((it) => it.currentType !== it.newType)
        .map((it) => it.paramId);
      setSelectedRowKeys(defaultChecked);
    } catch (e: any) {
      const msg = e?.message || 'AI 分类失败';
      setClassifyError(msg);
      message.error(`AI 参数归类失败：${msg}`);
    } finally {
      setClassifyLoading(false);
    }
  };

  // 「使用分类」：把勾选项批量提交到后端更新 para_type。
  const onApplySelected = async () => {
    if (!classifyData) return;
    if (selectedRowKeys.length === 0) {
      message.warning('请至少勾选一条参数');
      return;
    }
    const items = classifyData.results
      .filter((it) => selectedRowKeys.includes(it.paramId))
      .map((it) => ({ paramId: it.paramId, newType: it.newType }));
    if (items.length === 0) return;
    setApplyLoading(true);
    const hide = message.loading(
      `正在更新 ${items.length} 条参数分类...`,
      0,
    );
    try {
      const resp = await applyParamClassification(items);
      hide();
      if (resp.failedCount > 0) {
        message.warning(
          `应用分类完成：成功 ${resp.successCount}，失败 ${resp.failedCount}`,
        );
      } else {
        message.success(`已应用 ${resp.successCount} 条参数分类`);
      }
      // 应用后刷新 ProTable（行数可能不变，但分类列值变了）。
      reload();
      setClassifyOpen(false);
    } catch (e: any) {
      hide();
      const msg = e?.message || '应用分类失败';
      message.error(`应用分类失败：${msg}`);
    } finally {
      setApplyLoading(false);
    }
  };

  const columns: ProColumns<any>[] = [
    { title: 'ID', dataIndex: 'id', width: 100, copyable: true, hideInSearch: true },
    { title: '卫星名称', dataIndex: 'satelliteName', width: 180, hideInSearch: true },
    { title: '卫星编码', dataIndex: 'satelliteCode', width: 160, hideInSearch: true },
    {
      title: '数据来源',
      dataIndex: 'source',
      width: 100,
      valueType: 'select',
      valueEnum: { 0: { text: 'AIT' } },
      render: (_, r) => <Tag>{sourceLabel[r.source] ?? r.source}</Tag>,
    },
    {
      title: '遥测包数',
      dataIndex: 'packageCount',
      width: 100,
      hideInSearch: true,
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
      title: '操作',
      valueType: 'option',
      width: 220,
      render: (_, record) => [
        <Button
          key="classify"
          type="link"
          size="small"
          onClick={() => onOpenClassify(record)}
        >
          参数归类
        </Button>,
        <Button
          key="tree"
          type="link"
          size="small"
          onClick={() => onOpenTree(record)}
        >
          参数详情
        </Button>,
        <Button
          key="view"
          type="link"
          size="small"
          onClick={() => onOpenDetail(record)}
        >
          卫星详情
        </Button>,
      ],
    },
  ];

  // 自定义搜索工具栏（值变化即触发 reload）
  const searchBar = (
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
        placeholder="输入卫星名称或卫星编码"
        allowClear
        value={keyword}
        onChange={(e) => {
          setKeyword(e.target.value);
          reload();
        }}
        style={{ width: 280 }}
      />
      <Select
        placeholder="数据来源"
        allowClear
        value={sourceFilter}
        onChange={(v) => {
          setSourceFilter(v);
          reload();
        }}
        style={{ width: 180 }}
        options={[{ value: 0, label: 'AIT' }]}
      />
      <Tooltip title="基础数据由统一接入接口维护，此处仅查看">
        <Tag color="blue">只读</Tag>
      </Tooltip>
    </div>
  );

  // AI 归类结果表的列定义。
  const classifyColumns: ColumnsType<ClassifyResultItem> = [
    {
      title: '参数 ID',
      dataIndex: 'paramId',
      width: 140,
      render: (v: any) => (
        <Typography.Text copyable style={{ fontFamily: 'monospace' }}>
          {String(v)}
        </Typography.Text>
      ),
    },
    {
      title: '参数名称',
      dataIndex: 'paraName',
      width: 220,
      ellipsis: true,
    },
    {
      title: '参数编码',
      dataIndex: 'paraCode',
      width: 160,
      ellipsis: true,
    },
    {
      title: '当前分类',
      dataIndex: 'currentType',
      width: 160,
      render: (v: any) =>
        v === 0 ? (
          <Tag color="default">未分类</Tag>
        ) : (
          <Tag color="blue">{paramTypeLabels[v] ?? v}</Tag>
        ),
    },
    {
      title: 'AI 建议分类',
      dataIndex: 'newTypeName',
      width: 200,
      render: (_, r) =>
        r.newType === 0 ? (
          <Tag color="default">未分类</Tag>
        ) : (
          <Tag color="purple">{paramTypeLabels[r.newType] ?? r.newTypeName}</Tag>
        ),
    },
  ];

  // 表格上方统计条。
  const classifySummary = useMemo(() => {
    if (!classifyData) return null;
    const total = classifyData.results.length;
    const changed = classifyData.results.filter(
      (it) => it.currentType !== it.newType,
    ).length;
    return (
      <Space size="middle" style={{ marginBottom: 12 }}>
        <Typography.Text type="secondary">卫星：</Typography.Text>
        <Typography.Text strong>
          {classifyData.satelliteName}
        </Typography.Text>
        <Typography.Text type="secondary">参数总数：</Typography.Text>
        <Tag color="cyan">{total}</Tag>
        <Typography.Text type="secondary">需变更：</Typography.Text>
        <Tag color="volcano">{changed}</Tag>
        <Typography.Text type="secondary">已选：</Typography.Text>
        <Tag color="geekblue">{selectedRowKeys.length}</Tag>
      </Space>
    );
  }, [classifyData, selectedRowKeys]);

  return (
    <PageContainer header={{ title: '卫星管理' }}>
      {searchBar}

      <ProTable<any>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={false}
        request={async (params) => {
          const { current, pageSize } = params as any;
          const resp = await listSatellites({
            keyword,
            source: sourceFilter,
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

      {/* 卫星基础信息 Drawer */}
      <Drawer
        title="卫星详情"
        open={detailOpen}
        onClose={() => setDetailOpen(false)}
        width={520}
      >
        {detailContent && (
          <Space direction="vertical" style={{ width: '100%' }} size="middle">
            <div><b>ID：</b>{detailContent.id}</div>
            <div><b>卫星名称：</b>{detailContent.satelliteName}</div>
            <div><b>卫星编码：</b>{detailContent.satelliteCode}</div>
            <div><b>数据来源：</b>{sourceLabel[detailContent.source] ?? detailContent.source}</div>
            <div><b>遥测包数：</b>{detailContent.packageCount}</div>
            <div><b>参数数：</b>{detailContent.paramCount}</div>
            <div><b>创建时间：</b>{new Date(detailContent.createAt).toLocaleString()}</div>
            <div>
              <Button
                type="primary"
                onClick={() => {
                  setDetailOpen(false);
                  onOpenTree(detailContent);
                }}
              >
                查看参数详情
              </Button>
            </div>
          </Space>
        )}
      </Drawer>

      {/* 卫星 → 遥测包 → 遥测参数 三级树 Drawer */}
      <Drawer
        title={treeTitle || '参数详情'}
        open={treeOpen}
        onClose={() => setTreeOpen(false)}
        width={920}
        destroyOnClose
      >
        {treeData && (
          <div style={{ marginBottom: 12 }}>
            <Space size="middle">
              <Typography.Text type="secondary">卫星 ID：</Typography.Text>
              <Typography.Text copyable style={{ fontFamily: 'monospace' }}>
                {treeData.satelliteId}
              </Typography.Text>
              <Tag color="cyan">遥测包 {treeData.packageCount}</Tag>
              <Tag color="purple">参数 {treeData.paramCount}</Tag>
            </Space>
          </div>
        )}
        <Tabs
          defaultActiveKey="tree"
          items={[
            {
              key: 'tree',
              label: '左右栏视图',
              children: (
                <div
                  style={{
                    background: '#fafafa',
                    border: '1px solid #f0f0f0',
                    borderRadius: 4,
                    padding: 12,
                    maxHeight: 640,
                    overflow: 'auto',
                  }}
                >
                  <ParamDetailView
                    tree={treeData}
                    loading={treeLoading}
                    error={treeError}
                  />
                </div>
              ),
            },
          ]}
        />
      </Drawer>

      {/* AI 参数归类 Drawer */}
      <Drawer
        title={classifyTitle || '参数归类'}
        open={classifyOpen}
        onClose={() => setClassifyOpen(false)}
        width={1100}
        destroyOnClose
        extra={
          <Space>
            <Button
              onClick={() => {
                if (!classifyData) return;
                // 全选：所有结果行
                setSelectedRowKeys(classifyData.results.map((it) => it.paramId));
              }}
              disabled={!classifyData || classifyLoading}
            >
              全选
            </Button>
            <Button
              onClick={() => {
                if (!classifyData) return;
                // 反选：在当前 selectedRowKeys 与全量 ID 之间做差集
                const all = classifyData.results.map((it) => it.paramId);
                const cur = new Set(selectedRowKeys.map(String));
                const next = all.filter((id) => !cur.has(String(id)));
                setSelectedRowKeys(next);
              }}
              disabled={!classifyData || classifyLoading}
            >
              反选
            </Button>
            <Button
              onClick={() => {
                if (!classifyData) return;
                // 仅勾选会变化的
                setSelectedRowKeys(
                  classifyData.results
                    .filter((it) => it.currentType !== it.newType)
                    .map((it) => it.paramId),
                );
              }}
              disabled={!classifyData || classifyLoading}
            >
              仅勾选变更
            </Button>
            <Button
              type="primary"
              onClick={onApplySelected}
              loading={applyLoading}
              disabled={!classifyData || classifyLoading || selectedRowKeys.length === 0}
            >
              使用分类（{selectedRowKeys.length}）
            </Button>
          </Space>
        }
      >
        {classifyError && (
          <Alert
            type="error"
            showIcon
            style={{ marginBottom: 12 }}
            message="AI 归类调用失败"
            description={classifyError}
          />
        )}

        {classifyLoading && (
          <div style={{ padding: 40, textAlign: 'center' }}>
            <Spin tip="正在调用 AI 服务进行参数分类..." />
          </div>
        )}

        {!classifyLoading && classifyData && (
          <>
            {classifySummary}
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 12 }}
              message="AI 已根据参数名称、procId、proc_desc 给出建议分类，勾选要应用的条目后点击「使用分类」即可写回数据库。"
            />
            <Table<ClassifyResultItem>
              rowKey="paramId"
              size="small"
              dataSource={classifyData.results}
              columns={classifyColumns}
              pagination={false}
              scroll={{ x: 900, y: 480 }}
              rowSelection={{
                selectedRowKeys,
                onChange: (keys) => setSelectedRowKeys(keys),
              }}
            />
          </>
        )}

        {!classifyLoading && !classifyData && !classifyError && (
          <div style={{ padding: 40, textAlign: 'center', color: 'rgba(0,0,0,0.45)' }}>
            请先在上方表格中点击「参数归类」按钮。
          </div>
        )}
      </Drawer>
    </PageContainer>
  );
};

export default SatelliteListPage;
