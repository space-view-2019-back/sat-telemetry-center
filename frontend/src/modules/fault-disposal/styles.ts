/**
 * 故障处置配置 - 全局样式（styles.ts）
 *
 * 完整 CSS 从参考 HTML 的 <style> 区块提取，原样保留所有 class 名称与设计令牌。
 * 子组件统一复用本文件导出的 GLOBAL_CSS（className 与 HTML 保持一致）。
 */

export const GLOBAL_CSS = `
    :root {
      --bg: #f5f7fb;
      --panel: #ffffff;
      --border: #d9e1ee;
      --text: #1f2937;
      --muted: #6b7280;
      --primary: #2563eb;
      --primary-dark: #1d4ed8;
      --soft-blue: #eff6ff;
      --soft-orange: #fff7ed;
      --soft-green: #ecfdf5;
      --soft-purple: #f5f3ff;
      --danger: #dc2626;
      --shadow: 0 10px 30px rgba(15, 23, 42, 0.10);
      --radius: 14px;
    }

    * { box-sizing: border-box; }

    .fd-page {
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
      color: var(--text);
    }

    .app {
      display: grid;
      grid-template-columns: 390px 1fr;
      height: 100vh;
      gap: 12px;
      padding: 12px;
    }

    .left-panel,
    .right-top,
    .right-bottom {
      background: var(--panel);
      border: 1px solid var(--border);
      border-radius: var(--radius);
      box-shadow: var(--shadow);
      min-height: 0;
    }

    .left-panel {
      overflow: auto;
    }

    .left-panel {
      overflow: auto;
      padding: 16px;
    }


    .fault-library-panel {
      border: 1px solid #c7d2fe;
      border-radius: 14px;
      background: linear-gradient(180deg, #f8faff 0%, #ffffff 100%);
      padding: 12px;
    }

    .fault-library-heading {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: 10px;
      margin-bottom: 10px;
    }

    .fault-library-heading h2 {
      margin: 0;
      font-size: 17px;
    }

    .fault-library-source {
      margin-top: 4px;
      color: #64748b;
      font-size: 11px;
      line-height: 1.45;
      word-break: break-all;
    }

    .fault-library-query {
      display: grid;
      grid-template-columns: 1fr 96px;
      gap: 7px;
      margin-bottom: 8px;
    }

    .fault-library-actions {
      display: flex;
      flex-wrap: wrap;
      gap: 7px;
      margin-bottom: 8px;
    }

    .fault-file-cleanup {
      display: flex;
      align-items: flex-start;
      gap: 7px;
      padding: 0;
      color: #64748b;
      font-size: 11px;
      font-weight: 600;
      line-height: 1.45;
      cursor: pointer;
    }

    .fault-file-cleanup input {
      width: auto;
      margin-top: 2px;
    }

    .fault-library-status {
      margin: 9px 0;
      padding: 8px 9px;
      border: 1px solid #dbe3ef;
      border-radius: 9px;
      background: #f8fafc;
      color: #64748b;
      font-size: 11px;
      line-height: 1.5;
      overflow-wrap: anywhere;
    }

    .fault-library-status.loading {
      border-color: #93c5fd;
      background: #eff6ff;
      color: #1d4ed8;
    }

    .fault-library-status.success {
      border-color: #86efac;
      background: #ecfdf5;
      color: #047857;
    }

    .fault-library-status.warning {
      border-color: #fcd34d;
      background: #fffbeb;
      color: #92400e;
    }

    .fault-library-status.error {
      border-color: #fecaca;
      background: #fff1f2;
      color: #b91c1c;
    }

    .fault-library-list {
      max-height: 340px;
      overflow: auto;
      display: grid;
      gap: 7px;
      padding-right: 2px;
    }

    .fault-library-item {
      width: 100%;
      border: 1px solid #dbe3ef;
      border-radius: 11px;
      background: #ffffff;
      padding: 9px 10px;
      text-align: left;
      cursor: pointer;
      transition: border-color 0.15s, box-shadow 0.15s, transform 0.1s;
    }

    .fault-library-item:hover {
      border-color: #93c5fd;
      box-shadow: 0 6px 16px rgba(37, 99, 235, 0.11);
    }

    .fault-library-item:active {
      transform: translateY(1px);
    }

    .fault-library-item-top {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: 8px;
    }

    .fault-library-item-title {
      color: #1f2937;
      font-size: 12px;
      font-weight: 900;
      line-height: 1.45;
      word-break: break-word;
    }

    .fault-library-item-no {
      flex: 0 0 auto;
      color: #2563eb;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 11px;
      font-weight: 900;
    }

    .fault-library-item-meta {
      margin-top: 5px;
      display: flex;
      flex-wrap: wrap;
      gap: 4px 8px;
      color: #64748b;
      font-size: 10px;
      line-height: 1.4;
    }

    .fault-library-empty {
      padding: 22px 10px;
      border: 1px dashed #cbd5e1;
      border-radius: 10px;
      color: #94a3b8;
      text-align: center;
      font-size: 11px;
    }

    .fault-library-modal {
      position: fixed;
      inset: 0;
      z-index: 80;
      display: none;
      align-items: center;
      justify-content: center;
      padding: 20px;
    }

    .fault-library-modal.show {
      display: flex;
    }

    .fault-library-modal-backdrop {
      position: absolute;
      inset: 0;
      background: rgba(15, 23, 42, 0.5);
      backdrop-filter: blur(2px);
    }

    .fault-library-dialog {
      position: relative;
      z-index: 1;
      width: min(920px, calc(100vw - 32px));
      max-height: calc(100vh - 32px);
      display: flex;
      flex-direction: column;
      overflow: hidden;
      border: 1px solid #cbd5e1;
      border-radius: 17px;
      background: #ffffff;
      box-shadow: 0 28px 72px rgba(15, 23, 42, 0.3);
    }

    .fault-library-dialog-header {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: 12px;
      padding: 14px 16px;
      border-bottom: 1px solid var(--border);
      background: #f8fafc;
    }

    .fault-library-dialog-header h2 {
      margin: 3px 0 0;
      font-size: 18px;
    }

    .fault-library-dialog-kicker {
      color: #2563eb;
      font-size: 11px;
      font-weight: 900;
    }

    .fault-library-close {
      width: 30px;
      height: 30px;
      font-size: 17px;
    }

    .fault-library-detail {
      flex: 1;
      min-height: 0;
      overflow: auto;
      padding: 16px;
    }

    .fault-detail-grid {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 8px;
      margin-bottom: 14px;
    }

    .fault-detail-field {
      border: 1px solid #e2e8f0;
      border-radius: 10px;
      background: #f8fafc;
      padding: 9px 10px;
    }

    .fault-detail-field.wide {
      grid-column: 1 / -1;
    }

    .fault-detail-label {
      color: #64748b;
      font-size: 10px;
      font-weight: 800;
      margin-bottom: 4px;
    }

    .fault-detail-value {
      color: #1f2937;
      font-size: 12px;
      line-height: 1.6;
      white-space: pre-wrap;
      word-break: break-word;
    }

    .fault-detail-flow-title {
      margin: 16px 0 8px;
      font-size: 14px;
    }

    .fault-detail-flow {
      width: 100%;
      border-collapse: collapse;
      table-layout: fixed;
      font-size: 11px;
      line-height: 1.5;
    }

    .fault-detail-flow th,
    .fault-detail-flow td {
      border: 1px solid #cbd5e1;
      padding: 7px 8px;
      vertical-align: top;
      overflow-wrap: anywhere;
      white-space: pre-wrap;
    }

    .fault-detail-flow th {
      background: #f1f5f9;
      text-align: center;
      font-weight: 900;
    }

    .fault-detail-flow .judge-row td {
      background: #fffbeb;
    }

    .fault-library-dialog-footer {
      display: flex;
      justify-content: flex-end;
      gap: 8px;
      padding: 12px 16px;
      border-top: 1px solid var(--border);
      background: #ffffff;
    }

    @media (max-width: 720px) {
      .fault-library-query {
        grid-template-columns: 1fr;
      }

      .fault-detail-grid {
        grid-template-columns: 1fr;
      }

      .fault-detail-field.wide {
        grid-column: auto;
      }
    }


    .right {
      min-width: 0;
      min-height: 0;
      display: grid;
      grid-template-rows: minmax(360px, 1.35fr) minmax(220px, 0.85fr);
      gap: 12px;
    }

    .section-title {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 12px;
      margin-bottom: 14px;
    }

    .section-title h2,
    .section-title h3 {
      margin: 0;
      font-size: 18px;
      letter-spacing: 0.5px;
    }

    .hint {
      margin: 4px 0 14px;
      color: var(--muted);
      font-size: 12px;
      line-height: 1.7;
    }

    .form-row {
      display: grid;
      grid-template-columns: 92px 1fr;
      gap: 10px;
      align-items: start;
      margin-bottom: 12px;
    }

    label {
      padding-top: 8px;
      color: #374151;
      font-size: 13px;
      font-weight: 600;
    }

    input,
    select,
    textarea,
    button {
      font-family: inherit;
    }

    input,
    select,
    textarea {
      width: 100%;
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 8px 10px;
      font-size: 13px;
      color: var(--text);
      background: #fff;
      outline: none;
      transition: border-color 0.15s, box-shadow 0.15s;
    }

    input:focus,
    select:focus,
    textarea:focus {
      border-color: #93c5fd;
      box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.10);
    }

    textarea {
      min-height: 70px;
      resize: vertical;
      line-height: 1.55;
    }

    .inline {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 8px;
    }

    .readonly {
      background: #f8fafc;
      color: #475569;
      cursor: not-allowed;
    }

    .divider {
      height: 1px;
      background: var(--border);
      margin: 18px 0;
    }

    .ai-import-panel {
      border: 1px solid #bfdbfe;
      border-radius: 14px;
      background: #f8fbff;
      overflow: hidden;
    }

    .ai-import-panel > summary {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 10px;
      padding: 12px 13px;
      cursor: pointer;
      color: #1e3a8a;
      font-size: 14px;
      font-weight: 900;
      list-style: none;
      user-select: none;
    }

    .ai-import-panel > summary::-webkit-details-marker { display: none; }
    .ai-import-panel > summary::before {
      content: "▸";
      margin-right: 7px;
      transition: transform 0.15s;
    }
    .ai-import-panel[open] > summary::before { transform: rotate(90deg); }
    .ai-import-panel > summary > span:first-child { flex: 1; }

    .ai-import-body {
      padding: 0 13px 13px;
      border-top: 1px solid #dbeafe;
      background: #ffffff;
    }

    .api-security-tip {
      margin: 10px 0 12px;
      padding: 9px 10px;
      border: 1px solid #fde68a;
      border-radius: 10px;
      background: #fffbeb;
      color: #92400e;
      font-size: 11px;
      line-height: 1.6;
    }

    .api-key-row {
      display: grid;
      grid-template-columns: 1fr auto;
      gap: 7px;
    }

    .ai-prompt-textarea,
    .ai-table-textarea {
      min-height: 260px;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 11px;
    }

    .ai-table-textarea { white-space: pre; }

    .ai-action-row {
      display: flex;
      flex-wrap: wrap;
      gap: 7px;
      margin-top: 10px;
    }

    .ai-api-status {
      margin-top: 10px;
      padding: 9px 10px;
      border: 1px solid #dbe3ef;
      border-radius: 10px;
      background: #f8fafc;
      color: #475569;
      font-size: 11px;
      line-height: 1.55;
      overflow-wrap: anywhere;
    }

    .ai-api-status.loading {
      border-color: #93c5fd;
      background: #eff6ff;
      color: #1d4ed8;
    }

    .ai-api-status.success {
      border-color: #86efac;
      background: #ecfdf5;
      color: #047857;
    }

    .ai-api-status.error {
      border-color: #fecaca;
      background: #fff1f2;
      color: #b91c1c;
    }

    .ai-result-details {
      margin-top: 10px;
      border: 1px solid var(--border);
      border-radius: 10px;
      background: #f8fafc;
      overflow: hidden;
    }

    .ai-result-details > summary {
      padding: 8px 10px;
      cursor: pointer;
      color: #475569;
      font-size: 11px;
      font-weight: 800;
    }

    #bailianResultPreview {
      min-height: 200px;
      border: 0;
      border-top: 1px solid var(--border);
      border-radius: 0;
      background: #0f172a;
      color: #e5e7eb;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 11px;
    }


    .btn {
      border: 1px solid var(--border);
      background: #fff;
      color: #1f2937;
      border-radius: 10px;
      padding: 8px 12px;
      font-size: 13px;
      cursor: pointer;
      transition: transform 0.1s, border-color 0.15s, background 0.15s;
      white-space: nowrap;
    }

    .btn:hover {
      background: #f8fafc;
      border-color: #b6c3d6;
    }

    .btn:active {
      transform: translateY(1px);
    }

    .btn.primary {
      background: var(--primary);
      border-color: var(--primary);
      color: #fff;
    }

    .btn.primary:hover {
      background: var(--primary-dark);
    }

    .btn.danger {
      background: #fff1f2;
      border-color: #fecdd3;
      color: var(--danger);
    }

    .btn.small {
      padding: 6px 9px;
      font-size: 12px;
    }

    .toolbar {
      height: 54px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 12px;
      border-bottom: 1px solid var(--border);
      padding: 10px 12px;
    }

    .toolbar-left,
    .toolbar-right {
      display: flex;
      align-items: center;
      gap: 8px;
      min-width: 0;
    }

    .toolbar .title {
      font-weight: 700;
      font-size: 15px;
      white-space: nowrap;
    }

    .zoom-tag {
      min-width: 66px;
      text-align: center;
      color: #475569;
      background: #f8fafc;
      border: 1px solid var(--border);
      border-radius: 999px;
      padding: 5px 9px;
      font-size: 12px;
    }

    .right-top {
      position: relative;
      overflow: hidden;
      display: flex;
      flex-direction: column;
    }

    .canvas-wrap {
      position: relative;
      flex: 1;
      min-height: 0;
      overflow: hidden;
      background:
        linear-gradient(rgba(148, 163, 184, 0.15) 1px, transparent 1px),
        linear-gradient(90deg, rgba(148, 163, 184, 0.15) 1px, transparent 1px),
        #fbfdff;
      background-size: 24px 24px;
      cursor: grab;
      user-select: none;
    }

    .canvas-wrap.dragging { cursor: grabbing; }

    .world {
      position: absolute;
      width: 3000px;
      height: 2200px;
      left: 0;
      top: 0;
      transform-origin: 0 0;
    }

    .edges {
      position: absolute;
      left: 0;
      top: 0;
      width: 3000px;
      height: 2200px;
      overflow: visible;
      pointer-events: none;
      z-index: 1;
    }

    .node {
      position: absolute;
      z-index: 5;
      width: 220px;
      min-height: 86px;
      border: 2px solid #cbd5e1;
      border-radius: 14px;
      background: #fff;
      box-shadow: 0 10px 20px rgba(15, 23, 42, 0.12);
      padding: 11px 12px;
      cursor: pointer;
      user-select: none;
      transition: border-color 0.15s, box-shadow 0.15s, transform 0.15s;
    }

    .node:hover {
      box-shadow: 0 14px 26px rgba(15, 23, 42, 0.16);
    }

    .node.selected {
      border-color: var(--primary);
      box-shadow: 0 0 0 4px rgba(37, 99, 235, 0.15), 0 14px 26px rgba(15, 23, 42, 0.16);
    }

    .node.new-highlight {
      border-color: #f59e0b;
      box-shadow:
        0 0 0 6px rgba(245, 158, 11, 0.24),
        0 0 28px rgba(245, 158, 11, 0.42),
        0 14px 26px rgba(15, 23, 42, 0.16);
      animation: newNodePulse 1s ease-in-out infinite;
    }

    @keyframes newNodePulse {
      0%, 100% {
        transform: scale(1);
      }
      50% {
        transform: scale(1.035);
      }
    }


    .node.fault { background: var(--soft-orange); }
    .node.judge { background: var(--soft-blue); }
    .node.judge.condition-empty-warning {
      background: #fef3c7;
      border-color: #f59e0b;
    }
    .node.command { background: var(--soft-green); }

    /* 主流程画布中的条件判读融合节点 */
    .integrated-flow-node {
      position: absolute;
      z-index: 4;
      border: 2px solid #cbd5e1;
      border-radius: 14px;
      background: #ffffff;
      box-shadow: 0 8px 18px rgba(15, 23, 42, 0.10);
      padding: 9px 11px;
      cursor: pointer;
      user-select: none;
      overflow: hidden;
      transition: border-color 0.15s, box-shadow 0.15s, transform 0.15s;
    }

    .integrated-flow-node:hover {
      border-color: #93c5fd;
      box-shadow: 0 12px 24px rgba(15, 23, 42, 0.15);
    }

    .integrated-flow-node.read {
      background: #f8fafc;
      border-style: dashed;
    }

    .integrated-flow-node.condition-step {
      background: #eff6ff;
      border-color: #bfdbfe;
    }

    .integrated-flow-node.result {
      background: #f5f3ff;
      border-color: #c4b5fd;
    }

    .integrated-flow-node.empty-next {
      background: #fff7ed;
      border-color: #fed7aa;
    }

    .integrated-flow-node.empty-condition {
      background: #fef3c7;
      border-color: #f59e0b;
    }

    .integrated-flow-node.focus-highlight {
      border-color: #ef4444;
      background: #fff1f2;
      box-shadow:
        0 0 0 4px rgba(239, 68, 68, 0.18),
        0 0 24px rgba(239, 68, 68, 0.30),
        0 12px 24px rgba(15, 23, 42, 0.14);
      animation: integratedConditionPulse 1.05s ease-in-out infinite;
    }

    @keyframes integratedConditionPulse {
      0%, 100% { transform: scale(1); }
      50% { transform: scale(1.025); }
    }

    .integrated-node-type {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      color: #334155;
      font-size: 11px;
      font-weight: 900;
      margin-bottom: 4px;
    }

    .integrated-node-type::before {
      content: "";
      width: 7px;
      height: 7px;
      border-radius: 999px;
      background: currentColor;
      display: inline-block;
    }

    .integrated-node-title {
      color: #1f2937;
      font-size: 13px;
      font-weight: 900;
      line-height: 1.35;
      word-break: break-word;
    }

    .integrated-node-subtitle {
      margin-top: 4px;
      color: #64748b;
      font-size: 11px;
      line-height: 1.35;
      display: -webkit-box;
      -webkit-line-clamp: 2;
      -webkit-box-orient: vertical;
      overflow: hidden;
    }

    .integrated-flow-frame {
      fill: rgba(37, 99, 235, 0.045);
      stroke: rgba(37, 99, 235, 0.45);
      stroke-width: 1.5;
      stroke-dasharray: 7 5;
    }

    .integrated-flow-frame.or {
      fill: rgba(245, 158, 11, 0.06);
      stroke: rgba(245, 158, 11, 0.58);
    }

    .integrated-flow-frame-text {
      fill: #2563eb;
      font-size: 13px;
      font-weight: 900;
    }

    .integrated-flow-frame-text.or {
      fill: #d97706;
    }

    .integrated-flow-edge {
      fill: none;
      stroke: #64748b;
      stroke-width: 2.1;
      stroke-linecap: round;
      stroke-linejoin: round;
      marker-end: url(#arrow);
    }

    .integrated-flow-edge.no-arrow {
      marker-end: none;
    }

    .integrated-flow-junction {
      fill: #ffffff;
      stroke: #64748b;
      stroke-width: 2;
    }

    .integrated-flow-edge-text {
      fill: #334155;
      font-size: 12px;
      font-weight: 900;
      paint-order: stroke;
      stroke: #ffffff;
      stroke-width: 3px;
      stroke-linejoin: round;
    }

    .node-type {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      font-size: 12px;
      font-weight: 700;
      color: #334155;
      margin-bottom: 6px;
    }

    .node-type::before {
      content: "";
      width: 8px;
      height: 8px;
      border-radius: 999px;
      background: currentColor;
      display: inline-block;
    }

    .node-title {
      font-size: 14px;
      font-weight: 800;
      line-height: 1.45;
      word-break: break-word;
    }

    .node.judge .node-title {
      display: -webkit-box;
      -webkit-line-clamp: 3;
      -webkit-box-orient: vertical;
      overflow: hidden;
    }

    .node-subtitle {
      margin-top: 5px;
      color: #475569;
      font-size: 12px;
      line-height: 1.45;
      display: -webkit-box;
      -webkit-line-clamp: 2;
      -webkit-box-orient: vertical;
      overflow: hidden;
    }

    .node-actions {
      position: absolute;
      right: 7px;
      top: 6px;
      display: flex;
      gap: 4px;
      opacity: 0;
      transition: opacity 0.15s;
    }

    .node:hover .node-actions { opacity: 1; }

    .node-quick-add {
      position: absolute;
      left: 50%;
      bottom: -18px;
      transform: translateX(-50%);
      z-index: 8;
      opacity: 1;
      pointer-events: auto;
      display: flex;
      gap: 6px;
      align-items: center;
      justify-content: center;
    }

    .node-add-btn {
      min-width: 32px;
      height: 32px;
      border-radius: 999px;
      border: 2px solid #ffffff;
      background: var(--primary);
      color: #ffffff;
      box-shadow: 0 8px 18px rgba(37, 99, 235, 0.28);
      font-size: 13px;
      font-weight: 800;
      line-height: 1;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      transition: transform 0.12s, background 0.15s, box-shadow 0.15s;
      padding: 0 10px;
    }

    .node-add-btn.only-plus {
      width: 32px;
      min-width: 32px;
      padding: 0;
      font-size: 24px;
    }

    .node-add-btn.judge-add {
      background: #7c3aed;
      box-shadow: 0 8px 18px rgba(124, 58, 237, 0.28);
    }

    .node-add-btn:hover {
      background: var(--primary-dark);
      transform: scale(1.06);
      box-shadow: 0 10px 22px rgba(37, 99, 235, 0.34);
    }

    .node-add-btn.judge-add:hover {
      background: #6d28d9;
      box-shadow: 0 10px 22px rgba(124, 58, 237, 0.34);
    }

    .node-add-btn:disabled {
      background: #94a3b8;
      cursor: not-allowed;
      box-shadow: none;
      transform: none;
    }

    .icon-btn {
      border: 1px solid rgba(148, 163, 184, 0.7);
      background: rgba(255,255,255,0.85);
      border-radius: 8px;
      width: 24px;
      height: 24px;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      font-size: 13px;
      line-height: 1;
    }

    .property-panel {
      position: absolute;
      right: 14px;
      top: 68px;
      bottom: 14px;
      width: 360px;
      max-width: calc(100% - 28px);
      background: rgba(255,255,255,0.96);
      border: 1px solid var(--border);
      border-radius: 16px;
      box-shadow: var(--shadow);
      overflow: auto;
      padding: 14px;
      z-index: 3;
    }

    .property-panel h3 {
      margin: 0 0 6px;
      font-size: 16px;
    }

    .panel-heading {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 10px;
      margin-bottom: 6px;
    }

    .panel-heading h3 {
      margin: 0;
      font-size: 16px;
    }

    .close-panel {
      width: 28px;
      height: 28px;
      font-size: 16px;
      border-radius: 9px;
    }


    .property-panel .meta {
      color: var(--muted);
      font-size: 12px;
      margin-bottom: 12px;
    }

    .field {
      margin-bottom: 12px;
    }

    .field label {
      display: block;
      padding: 0 0 6px;
    }

    .field-compact {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 8px;
      margin-bottom: 12px;
    }

    .monitor-card {
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 10px;
      margin-bottom: 10px;
      background: #f8fafc;
    }

    .monitor-card-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      margin-bottom: 8px;
      gap: 8px;
    }

    .monitor-card-title {
      font-size: 12px;
      font-weight: 800;
      color: #334155;
    }

    .empty {
      padding: 28px;
      color: var(--muted);
      text-align: center;
      line-height: 1.8;
    }

    .right-bottom {
      min-height: 0;
      display: flex;
      flex-direction: column;
      overflow: hidden;
    }

    .markdown-header {
      height: 54px;
      border-bottom: 1px solid var(--border);
      padding: 10px 12px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 10px;
    }

    .markdown-header h3 {
      margin: 0;
      font-size: 15px;
    }

    .markdown-tools {
      display: flex;
      align-items: center;
      gap: 8px;
    }

    #markdownOutput {
      flex: 1;
      min-height: 0;
      border: 0;
      border-radius: 0 0 var(--radius) var(--radius);
      padding: 14px;
      background: #0f172a;
      color: #e5e7eb;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace;
      line-height: 1.65;
      font-size: 13px;
      resize: none;
      outline: none;
    }

    .toast {
      position: fixed;
      right: 18px;
      bottom: 18px;
      background: #111827;
      color: #fff;
      border-radius: 999px;
      padding: 10px 14px;
      box-shadow: var(--shadow);
      opacity: 0;
      transform: translateY(8px);
      transition: opacity 0.2s, transform 0.2s;
      pointer-events: none;
      z-index: 10;
      font-size: 13px;
    }

    .toast.show {
      opacity: 1;
      transform: translateY(0);
    }

    .badge {
      display: inline-flex;
      align-items: center;
      border-radius: 999px;
      background: #eef2ff;
      color: #3730a3;
      padding: 4px 8px;
      font-size: 12px;
      font-weight: 700;
    }

    .status-line {
      color: var(--muted);
      font-size: 12px;
      padding: 0 12px 10px;
    }


    /* 判读条件树与流程图：逻辑来自 v19，视觉风格使用当前故障流程配置的浅色系统 */
    .property-panel.judge-condition-wide {
      width: min(560px, calc(100% - 28px));
    }

    .judge-condition-section {
      border: 1px solid var(--border);
      background: #ffffff;
      border-radius: 14px;
      padding: 12px;
      margin-bottom: 12px;
    }

    .judge-condition-title {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      margin-bottom: 8px;
      font-size: 13px;
      font-weight: 900;
      color: #334155;
    }

    .condition-editor {
      display: grid;
      gap: 10px;
      max-height: 360px;
      overflow: auto;
      padding-right: 2px;
    }

    .condition-group {
      position: relative;
      border: 1px solid var(--group-border, #93c5fd);
      background: var(--group-bg, #eff6ff);
      border-radius: 13px;
      padding: 10px;
      transition: background 0.15s, border-color 0.15s;
    }

    .condition-group-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      margin-bottom: 10px;
    }

    .condition-logic-pill {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      border: 1px solid var(--group-border, #93c5fd);
      background: rgba(255,255,255,0.72);
      color: var(--group-accent, var(--primary));
      border-radius: 999px;
      padding: 4px 8px;
      font-size: 12px;
      font-weight: 900;
      white-space: nowrap;
    }

    .condition-logic-pill select {
      width: auto;
      min-height: 28px;
      padding: 3px 8px;
      font-size: 12px;
      border-radius: 999px;
      color: var(--group-accent, var(--primary));
      font-weight: 800;
      background: #fff;
    }

    .condition-group-children {
      display: flex;
      flex-direction: column;
      gap: 10px;
    }

    .condition-connector {
      display: grid;
      grid-template-columns: 1fr auto 1fr;
      align-items: center;
      gap: 8px;
      color: var(--group-accent, var(--primary));
      font-weight: 900;
      font-size: 12px;
      margin: -2px 0;
    }

    .condition-connector::before,
    .condition-connector::after {
      content: "";
      height: 1px;
      background: var(--group-border, #93c5fd);
    }

    .condition-card {
      background: #f8fafc;
      border: 1px dashed #b6c3d6;
      border-radius: 12px;
      padding: 10px;
      transition: border-color 0.18s, box-shadow 0.18s, background 0.18s;
    }

    .condition-card.highlight {
      border-color: #ef4444;
      background: #fff1f2;
      box-shadow:
        0 0 0 3px rgba(239, 68, 68, 0.16),
        0 0 26px rgba(239, 68, 68, 0.28);
      animation: conditionCardPulse 1.05s ease-in-out infinite;
    }

    @keyframes conditionCardPulse {
      0%, 100% {
        box-shadow:
          0 0 0 3px rgba(239, 68, 68, 0.14),
          0 0 18px rgba(239, 68, 68, 0.22);
      }
      50% {
        box-shadow:
          0 0 0 4px rgba(239, 68, 68, 0.28),
          0 0 32px rgba(239, 68, 68, 0.36);
      }
    }

    .condition-field-stack {
      display: grid;
      gap: 8px;
    }

    .condition-value-row {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 8px;
    }

    .condition-inline-label {
      display: grid;
      grid-template-columns: 58px 1fr;
      align-items: center;
      gap: 6px;
      color: var(--muted);
      font-weight: 800;
      font-size: 12px;
    }

    .condition-inline-label span::before {
      content: "* ";
      color: var(--danger);
    }

    .condition-btn-line {
      display: flex;
      flex-wrap: wrap;
      gap: 7px;
      margin-top: 9px;
    }

    .condition-mini-btn {
      border: 1px solid var(--border);
      background: #fff;
      color: #1f2937;
      border-radius: 9px;
      padding: 5px 9px;
      font-size: 12px;
      font-weight: 800;
      cursor: pointer;
      transition: background 0.15s, border-color 0.15s, transform 0.1s;
    }

    .condition-mini-btn:hover {
      background: #f8fafc;
      border-color: #b6c3d6;
    }

    .condition-mini-btn:active {
      transform: translateY(1px);
    }

    .condition-mini-btn.primary {
      background: var(--primary);
      border-color: var(--primary);
      color: #fff;
    }

    .condition-mini-btn.danger {
      background: #fff1f2;
      border-color: #fecdd3;
      color: var(--danger);
    }

    .condition-empty-tip {
      padding: 18px;
      color: var(--muted);
      text-align: center;
      border: 1px dashed var(--border);
      border-radius: 12px;
      background: #fff;
      line-height: 1.7;
    }

    .condition-expr-box {
      min-height: 72px;
      padding: 10px;
      border: 1px solid #cbd5e1;
      background: #0f172a;
      color: #e5e7eb;
      border-radius: 12px;
      overflow: auto;
      line-height: 1.65;
      word-break: break-word;
      white-space: pre-wrap;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace;
      font-size: 12px;
    }

    .condition-expr-desc {
      margin-top: 8px;
      color: var(--muted);
      font-size: 12px;
      line-height: 1.65;
    }

    .condition-flow-canvas {
      position: relative;
      height: 380px;
      border: 1px solid var(--border);
      border-radius: 14px;
      overflow: hidden;
      background:
        linear-gradient(rgba(148, 163, 184, 0.15) 1px, transparent 1px),
        linear-gradient(90deg, rgba(148, 163, 184, 0.15) 1px, transparent 1px),
        #fbfdff;
      background-size: 24px 24px;
    }

    .condition-flow-toolbar {
      position: absolute;
      top: 8px;
      right: 8px;
      z-index: 2;
      display: flex;
      gap: 6px;
    }

    .condition-flow-toolbar .condition-mini-btn {
      background: rgba(255,255,255,0.92);
      padding: 5px 8px;
    }

    .condition-flow-svg {
      display: block;
      width: 100%;
      height: 100%;
      cursor: grab;
      user-select: none;
      touch-action: none;
    }

    .condition-flow-svg.dragging {
      cursor: grabbing;
    }

    .condition-flow-hint {
      position: absolute;
      left: 10px;
      bottom: 8px;
      z-index: 2;
      padding: 5px 8px;
      border: 1px solid var(--border);
      background: rgba(255,255,255,0.92);
      color: var(--muted);
      border-radius: 999px;
      font-size: 11px;
      pointer-events: none;
    }

    .judge-flow-and-frame {
      fill: rgba(37, 99, 235, 0.045);
      stroke: rgba(37, 99, 235, 0.55);
      stroke-width: 1.4;
      stroke-dasharray: 6 4;
    }

    .judge-flow-or-frame {
      fill: rgba(245, 158, 11, 0.07);
      stroke: rgba(245, 158, 11, 0.68);
      stroke-width: 1.5;
      stroke-dasharray: 6 4;
    }

    .judge-flow-and-text {
      fill: #2563eb;
      font-size: 13px;
      font-weight: 900;
    }

    .judge-flow-or-text {
      fill: #d97706;
      font-size: 13px;
      font-weight: 900;
    }

    .judge-flow-node-rect {
      fill: #ffffff;
      stroke: #94a3b8;
      stroke-width: 1.4;
    }

    .judge-flow-node-rect.start {
      fill: #ecfdf5;
      stroke: #10b981;
    }

    .judge-flow-node-rect.decision {
      fill: #eff6ff;
      stroke: #2563eb;
    }

    .judge-flow-node-rect.warning {
      fill: #fef3c7;
      stroke: #f59e0b;
      stroke-width: 2;
    }

    .judge-flow-condition-node {
      cursor: pointer;
      pointer-events: all;
    }

    .judge-flow-condition-node:hover .judge-flow-node-rect {
      stroke: #f59e0b;
      stroke-width: 2.4;
    }

    .judge-flow-condition-node.focus-highlight .judge-flow-node-rect {
      stroke: #ef4444;
      stroke-width: 3;
      filter: drop-shadow(0 0 12px rgba(239, 68, 68, 0.65));
    }

    .judge-flow-node-text {
      fill: #1f2937;
      font-size: 15px;
      font-weight: 900;
    }

    .judge-flow-node-small {
      fill: #64748b;
      font-size: 12px;
      font-weight: 600;
    }

    .judge-flow-edge {
      fill: none;
      stroke: #64748b;
      stroke-width: 1.7;
      stroke-linecap: round;
      stroke-linejoin: round;
      marker-end: url(#judgeConditionArrow);
    }

    .judge-flow-edge.no-arrow {
      marker-end: none;
    }

    .judge-flow-junction {
      fill: #ffffff;
      stroke: #64748b;
      stroke-width: 1.7;
    }

    .judge-flow-edge-text {
      fill: #475569;
      font-size: 12px;
      font-weight: 900;
      paint-order: stroke;
      stroke: #ffffff;
      stroke-width: 4px;
      stroke-linejoin: round;
    }


    /* v11：指令节点完整展示遥测监视信息 */
    .node.command {
      padding-bottom: 48px;
    }

    .node.command .node-subtitle {
      display: block;
      overflow: visible;
      -webkit-line-clamp: unset;
      -webkit-box-orient: initial;
      white-space: normal;
      overflow-wrap: anywhere;
      word-break: break-word;
      color: #334155;
      line-height: 1.55;
    }

    .command-monitor-flow-btn {
      position: absolute;
      left: 12px;
      bottom: 12px;
      z-index: 7;
      display: inline-flex;
      align-items: center;
      gap: 6px;
      min-height: 28px;
      padding: 5px 10px;
      border: 1px solid #86efac;
      border-radius: 999px;
      background: rgba(255,255,255,0.92);
      color: #047857;
      font-size: 11px;
      font-weight: 900;
      cursor: help;
      box-shadow: 0 5px 12px rgba(16, 185, 129, 0.12);
    }

    .command-monitor-flow-btn:hover,
    .command-monitor-flow-btn:focus-visible {
      border-color: #10b981;
      background: #ecfdf5;
      outline: none;
      box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.14);
    }

    .condition-selected-detail {
      margin-top: -3px;
      padding: 7px 9px;
      border: 1px solid #dbeafe;
      border-radius: 9px;
      background: #f8fbff;
      color: #475569;
      font-size: 11px;
      line-height: 1.55;
      word-break: break-all;
      white-space: normal;
    }

    /* v12：指令遥测参数判读流程，自适应内容尺寸 */
    .monitor-flow-popover {
      position: fixed;
      z-index: 40;
      display: none;
      min-width: 360px;
      max-width: calc(100vw - 28px);
      max-height: calc(100vh - 28px);
      border: 1px solid #bfdbfe;
      border-radius: 16px;
      background: rgba(255,255,255,0.98);
      box-shadow: 0 24px 64px rgba(15, 23, 42, 0.24);
      overflow: hidden;
    }

    .monitor-flow-popover.show {
      display: flex;
      flex-direction: column;
    }

    .monitor-flow-popover-header {
      flex: 0 0 auto;
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: 12px;
      padding: 12px 14px;
      border-bottom: 1px solid var(--border);
      background: #f8fafc;
    }

    .monitor-flow-popover-title {
      font-size: 14px;
      font-weight: 900;
      color: #1f2937;
    }

    .monitor-flow-popover-expression {
      margin-top: 4px;
      color: #64748b;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 11px;
      line-height: 1.45;
      overflow-wrap: anywhere;
    }

    .monitor-flow-scroll {
      flex: 1 1 auto;
      min-height: 0;
      overflow: auto;
      padding: 12px;
      display: flex;
      align-items: flex-start;
      justify-content: center;
      background:
        linear-gradient(rgba(148, 163, 184, 0.12) 1px, transparent 1px),
        linear-gradient(90deg, rgba(148, 163, 184, 0.12) 1px, transparent 1px),
        #fbfdff;
      background-size: 20px 20px;
    }

    .monitor-flow-svg {
      display: block;
      flex: 0 0 auto;
      max-width: none;
    }

    .monitor-svg-node-content {
      width: 100%;
      height: 100%;
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      padding: 8px 12px;
      text-align: center;
      color: #1f2937;
      line-height: 1.38;
      overflow: hidden;
    }

    .monitor-svg-node-title {
      width: 100%;
      font-size: 14px;
      font-weight: 900;
      overflow-wrap: anywhere;
      white-space: normal;
    }

    .monitor-svg-node-detail {
      width: 100%;
      margin-top: 5px;
      color: #64748b;
      font-size: 11px;
      overflow-wrap: anywhere;
      white-space: normal;
    }

    .monitor-flow-help {
      flex: 0 0 auto;
      padding: 8px 14px;
      border-top: 1px solid var(--border);
      color: #64748b;
      background: #fff;
      font-size: 11px;
    }

    /* v17：Markdown / YAML / 故障表格三预览模式 */
    .output-header-left {
      min-width: 0;
      display: flex;
      align-items: center;
      gap: 12px;
      flex-wrap: wrap;
    }

    .output-mode-tabs {
      display: inline-flex;
      align-items: center;
      padding: 3px;
      border: 1px solid var(--border);
      border-radius: 10px;
      background: #f8fafc;
    }

    .output-mode-btn {
      border: 0;
      border-radius: 7px;
      padding: 5px 10px;
      background: transparent;
      color: #64748b;
      font-size: 12px;
      font-weight: 800;
      cursor: pointer;
    }

    .output-mode-btn.active {
      background: #fff;
      color: var(--primary);
      box-shadow: 0 2px 7px rgba(15, 23, 42, 0.10);
    }

    .output-view {
      display: none;
      flex: 1;
      min-height: 0;
      overflow: hidden;
    }

    .output-view.active {
      display: flex;
    }

    .markdown-view #markdownOutput,
    .yaml-view #yamlOutput {
      width: 100%;
      height: 100%;
    }

    #yamlOutput {
      flex: 1;
      min-height: 0;
      border: 0;
      border-radius: 0 0 var(--radius) var(--radius);
      padding: 14px;
      background: #0f172a;
      color: #e5e7eb;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace;
      line-height: 1.65;
      font-size: 13px;
      resize: none;
      outline: none;
      tab-size: 2;
    }

    .fault-table-preview {
      width: 100%;
      height: 100%;
      overflow: auto;
      padding: 18px;
      background: #eef2f7;
    }

    .fault-card-sheet {
      width: min(1120px, 100%);
      min-width: 880px;
      margin: 0 auto;
      padding: 24px 28px 32px;
      background: #fff;
      border: 1px solid #cbd5e1;
      box-shadow: 0 10px 30px rgba(15, 23, 42, 0.10);
    }

    .fault-card-heading {
      margin: 0 0 12px;
      text-align: center;
      color: #111827;
      font-family: "SimSun", "Songti SC", serif;
      font-size: 21px;
      font-weight: 700;
      letter-spacing: 1px;
    }

    .fault-card-subheading {
      margin: 0 0 16px;
      text-align: center;
      color: #111827;
      font-family: "SimSun", "Songti SC", serif;
      font-size: 15px;
      font-weight: 700;
    }

    .fault-card-table {
      width: 100%;
      border-collapse: collapse;
      table-layout: fixed;
      color: #111827;
      font-family: "SimSun", "Songti SC", serif;
      font-size: 14px;
      line-height: 1.55;
    }

    .fault-card-table th,
    .fault-card-table td {
      border: 1px solid #4b5563;
      padding: 8px 10px;
      vertical-align: middle;
      overflow-wrap: anywhere;
      white-space: pre-wrap;
    }

    .fault-card-table th {
      background: #f8fafc;
      text-align: center;
      font-weight: 700;
    }

    .fault-card-table td {
      background: #fff;
    }

    .fault-card-table .center {
      text-align: center;
    }

    .fault-card-table .section-label {
      text-align: center;
      font-weight: 700;
      line-height: 1.75;
    }

    .fault-card-table .flow-judge-row td {
      background: #f8fafc;
      text-align: center;
      font-weight: 700;
    }

    .fault-card-table .empty-flow-row td {
      color: #64748b;
      text-align: center;
      padding: 20px;
    }

    .fault-card-table .command-code {
      text-align: center;
      font-weight: 700;
    }

    .fault-card-table .telemetry-cell {
      font-size: 13px;
      line-height: 1.6;
    }

    .fault-table-tip {
      margin: 10px auto 0;
      width: min(1120px, 100%);
      min-width: 880px;
      color: #64748b;
      font-size: 12px;
      text-align: right;
    }

    @media (max-width: 980px) {
      body { overflow: auto; height: auto; }
      .app {
        grid-template-columns: 1fr;
        height: auto;
        min-height: 100vh;
      }
      .right {
        grid-template-rows: 560px 420px;
      }
      .left-panel {
        max-height: none;
      }
      .property-panel {
        position: absolute;
        width: min(360px, calc(100% - 28px));
      }
    }
`;
