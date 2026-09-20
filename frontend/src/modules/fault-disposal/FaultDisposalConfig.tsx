/**
 * 故障处置配置 - 组合根（FaultDisposalConfig.tsx）
 *
 * 布局对应参考产物：.app → .left-panel（故障列表 + 基础信息 + 百炼解析）
 * + .right（.right-top 工具栏/画布 + .right-bottom 三预览）。
 *
 * 当前按需求隐藏左栏（故障列表、故障基础信息、百炼智能解析与回填），
 * 右栏画布/预览独占整宽；左栏组件仍保留在 FaultLibraryPanel.tsx 以便后续恢复。
 * 样式由 styles.ts 的 GLOBAL_CSS 全局注入。
 */

import React from 'react';
import { PageContainer } from '@ant-design/pro-components';
import { FaultDisposalProvider } from './FaultDisposalContext';
import { GLOBAL_CSS } from './styles';
import FlowCanvas from './FlowCanvas';
import OutputPreview from './OutputPreview';

const PAGE_CSS = `
.fd-page { height: calc(100vh - 118px); min-height: 620px; }
.fd-page .app { height: 100%; grid-template-columns: minmax(0, 1fr); }
`;

const Inner: React.FC = () => (
  <>
    <style>{GLOBAL_CSS}</style>
    <style>{PAGE_CSS}</style>
    <div className="fd-page">
      <div className="app">
        <main className="right">
          <FlowCanvas />
          <OutputPreview />
        </main>
      </div>
    </div>
  </>
);

const FaultDisposalConfig: React.FC = () => (
  <PageContainer header={{ title: false }} style={{ padding: 0, background: 'transparent' }}>
    <FaultDisposalProvider>
      <Inner />
    </FaultDisposalProvider>
  </PageContainer>
);

export default FaultDisposalConfig;
