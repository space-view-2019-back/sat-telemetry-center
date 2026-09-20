/**
 * 故障处置配置 - 编辑器（FaultDisposalConfig.tsx）
 *
 * 路由：`/fault-disposal/:id`
 *   - id = 'new' → 空白模板（示例故障 + 示例流程），用于新增；
 *   - 其它       → 按 id 从 service 回显（含流程节点与两棵条件树）。
 *
 * 为什么编辑器是独立路由页而不是弹窗：
 *   画布内含 position:fixed 浮层（.monitor-flow-popover z-index 40、
 *   .fault-library-modal z-index 80）与 Ctrl+滚轮缩放（FlowCanvas 内 passive:false
 *   的 wheel 监听）；antd Modal / Drawer 的 z-index 为 1000 且 body 独立滚动，
 *   会压住浮层并抢走滚轮事件。同时画布高度按 calc(100vh - 118px) 设计，
 *   塞进弹窗需整套重算。因此「列表页 → 独立编辑页」是成本最低且无冲突的方案。
 *
 * 布局（PAGE_CSS 覆盖全局 .app/.right）：
 *   .fd-page（纵向 flex）
 *     ├─ .fd-editor-bar  页面操作条：返回列表 / 故障名 / 状态 / 保存草稿 / 保存并发布
 *     └─ .app            .right（FlowCanvas + OutputPreview）
 *
 * 左栏（故障库、故障基础信息、百炼智能解析）当前仍按需求隐藏，
 * 组件保留在 FaultLibraryPanel.tsx；后续可恢复为编辑器内的抽屉。
 */

import React, { useEffect, useState } from 'react';
import { PageContainer } from '@ant-design/pro-components';
import { Button, message, Select, Space, Spin, Tag } from 'antd';
import { history, useParams } from '@umijs/max';
import {
  DEFAULT_FAULT,
  FaultDisposalProvider,
  createInitialNodes,
  useFaultDisposal,
} from './FaultDisposalContext';
import {
  getFaultDisposal,
  saveFaultDisposal,
  type FaultDisposalStatus,
} from './service';
import type { FaultInfo, FlowNode } from './types';
import { GLOBAL_CSS } from './styles';
import FlowCanvas from './FlowCanvas';
import OutputPreview from './OutputPreview';

const PAGE_CSS = `
.fd-page {
  height: calc(100vh - 118px);
  min-height: 620px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.fd-page .app {
  flex: 1;
  min-height: 0;
  height: auto;
  grid-template-columns: minmax(0, 1fr);
}
.fd-editor-bar {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  background: #fff;
  border: 1px solid var(--border, #dfe5ee);
  border-radius: 14px;
  box-shadow: var(--shadow, 0 10px 30px rgba(15, 23, 42, 0.10));
}
.fd-editor-bar .fd-editor-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.fd-editor-bar .fd-editor-name {
  font-weight: 700;
  font-size: 15px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.fd-editor-bar .fd-editor-version {
  color: #64748b;
  font-size: 12px;
}
`;

const STATUS_TEXT: Record<FaultDisposalStatus, { color: string; text: string }> = {
  PUBLISHED: { color: 'green', text: '已发布' },
  DRAFT: { color: 'orange', text: '草稿' },
  DISABLED: { color: 'default', text: '已停用' },
};

/* ------------------------------------------------------------------ *
 * 编辑器操作条 + 画布（必须是 Provider 的子树，才能消费 useFaultDisposal）
 * ------------------------------------------------------------------ */

interface EditorBodyProps {
  disposalId: string | null;
  status: FaultDisposalStatus;
  revisionNo: number;
  onSaved: (result: { id: string; status: FaultDisposalStatus; revisionNo: number }) => void;
}

const EditorBody: React.FC<EditorBodyProps> = ({ disposalId, status, revisionNo, onSaved }) => {
  const {
    fault,
    nodes,
    satellites,
    satellitesLoading,
    parameterCatalog,
    parameterLoading,
    setSatelliteCode,
  } = useFaultDisposal();
  const [saving, setSaving] = useState<'DRAFT' | 'PUBLISHED' | null>(null);

  const handleSave = async (target: 'DRAFT' | 'PUBLISHED') => {
    setSaving(target);
    try {
      // yaml_text / markdown_text 由 service 内部按当前模型生成（仅发布版本物化，
      // 与 OutputPreview 的预览内容同源，避免双写漂移）。
      const detail = await saveFaultDisposal({
        id: disposalId ?? undefined,
        fault,
        nodes,
        status: target,
        satelliteCode: fault.satelliteCode,
      });
      message.success(target === 'PUBLISHED' ? '已保存并发布' : '草稿已保存');
      onSaved({ id: detail.id, status: detail.status, revisionNo: detail.revisionNo });
    } catch (e: any) {
      message.error(e?.message ?? '保存失败');
    } finally {
      setSaving(null);
    }
  };

  return (
    <>
      <div className="fd-editor-bar">
        <div className="fd-editor-left">
          <Button onClick={() => history.push('/fault-disposal')}>← 返回列表</Button>
          <span className="fd-editor-name" title={fault.faultName}>
            {fault.faultNo} {fault.faultName || '未命名故障'}
          </span>
          <Tag color={STATUS_TEXT[status].color}>{STATUS_TEXT[status].text}</Tag>
          {revisionNo > 0 && <span className="fd-editor-version">v{revisionNo}</span>}
        </div>
        <Space size={8}>
          <span style={{ color: '#64748b', fontSize: 13, whiteSpace: 'nowrap' }}>目标卫星</span>
          <Select
            style={{ width: 230 }}
            placeholder="请选择目标卫星"
            value={fault.satelliteCode || undefined}
            options={satellites.map((item) => ({ value: item.value, label: item.label }))}
            loading={satellitesLoading}
            showSearch
            optionFilterProp="label"
            onChange={(value) => setSatelliteCode(String(value || ''))}
          />
          {/* 参数目录状态：判读条件的参数下拉完全依赖目标卫星的 b_param */}
          <span style={{ color: '#94a3b8', fontSize: 12, whiteSpace: 'nowrap' }}>
            {!fault.satelliteCode
              ? '未绑定卫星，无法选择判读参数'
              : parameterLoading
              ? '参数加载中…'
              : `可选参数 ${parameterCatalog.length} 个`}
          </span>
          <Button loading={saving === 'DRAFT'} onClick={() => void handleSave('DRAFT')}>
            保存草稿
          </Button>
          <Button
            type="primary"
            loading={saving === 'PUBLISHED'}
            onClick={() => void handleSave('PUBLISHED')}
          >
            保存并发布
          </Button>
        </Space>
      </div>

      <div className="app">
        <main className="right">
          <FlowCanvas />
          <OutputPreview />
        </main>
      </div>
    </>
  );
};

/* ------------------------------------------------------------------ *
 * 页面：路由加载 + Provider 门控
 * ------------------------------------------------------------------ */

interface LoadedState {
  fault: FaultInfo;
  nodes: FlowNode[];
}

const FaultDisposalConfig: React.FC = () => {
  const { id } = useParams<{ id?: string }>();
  const isNew = !id || id === 'new';

  const [loading, setLoading] = useState(true);
  const [initial, setInitial] = useState<LoadedState | null>(null);
  const [disposalId, setDisposalId] = useState<string | null>(null);
  const [status, setStatus] = useState<FaultDisposalStatus>('DRAFT');
  const [revisionNo, setRevisionNo] = useState(0);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    // 先清空已加载数据：保证切换记录时 Provider 完整卸载，
    // 新数据的 initialFault / initialNodes 才会被 useState 惰性初值重新消费。
    setInitial(null);

    if (isNew) {
      setInitial({ fault: DEFAULT_FAULT, nodes: createInitialNodes() });
      setDisposalId(null);
      setStatus('DRAFT');
      setRevisionNo(0);
      setLoading(false);
      return () => {
        alive = false;
      };
    }

    getFaultDisposal(String(id))
      .then((detail) => {
        if (!alive) return;
        if (!detail) {
          message.error('故障处置流程不存在');
          history.push('/fault-disposal');
          return;
        }
        setInitial({ fault: detail.fault, nodes: detail.nodes });
        setDisposalId(detail.id);
        setStatus(detail.status);
        setRevisionNo(detail.revisionNo);
        setLoading(false);
      })
      .catch((e: any) => {
        if (!alive) return;
        message.error(e?.message ?? '加载故障处置流程失败');
        history.push('/fault-disposal');
      });

    return () => {
      alive = false;
    };
  }, [id, isNew]);

  return (
    <PageContainer header={{ title: false }} style={{ padding: 0, background: 'transparent' }}>
      <style>{GLOBAL_CSS}</style>
      <style>{PAGE_CSS}</style>
      {loading || !initial ? (
        <div
          style={{
            height: 'calc(100vh - 118px)',
            minHeight: 320,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
          }}
        >
          <Spin size="large" />
        </div>
      ) : (
        <div className="fd-page">
          {/* Provider 仅在数据就绪后挂载：initialFault / initialNodes 只在首次挂载生效，
              切换记录时 loading 会把 Provider 卸载，回显值因此总能重建。 */}
          <FaultDisposalProvider initialFault={initial.fault} initialNodes={initial.nodes}>
            <EditorBody
              disposalId={disposalId}
              status={status}
              revisionNo={revisionNo}
              onSaved={({ id: savedId, status: savedStatus, revisionNo: savedRevisionNo }) => {
                setDisposalId(savedId);
                setStatus(savedStatus);
                setRevisionNo(savedRevisionNo);
              }}
            />
          </FaultDisposalProvider>
        </div>
      )}
    </PageContainer>
  );
};

export default FaultDisposalConfig;
