/**
 * 故障处置配置 - 组合根（FaultDisposalConfig.tsx）
 *
 * 布局严格对应参考产物：.app → .left-panel（故障列表 + 基础信息 + 百炼解析）
 * + .right（.right-top 工具栏/画布 + .right-bottom 三预览）。
 * 样式由 styles.ts 的 GLOBAL_CSS 全局注入。
 */

import React from 'react';
import { PageContainer } from '@ant-design/pro-components';
import { FaultDisposalProvider } from './FaultDisposalContext';
import { GLOBAL_CSS } from './styles';
import FaultLibraryPanel from './FaultLibraryPanel';
import FlowCanvas from './FlowCanvas';
import OutputPreview from './OutputPreview';

const PAGE_CSS = `
.fd-page { height: calc(100vh - 118px); min-height: 620px; }
.fd-page .app { height: 100%; }
`;

const Inner: React.FC = () => (
  <>
    <style>{GLOBAL_CSS}</style>
    <style>{PAGE_CSS}</style>
    <div className="fd-page">
      <div className="app">
        <FaultLibraryPanel />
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
