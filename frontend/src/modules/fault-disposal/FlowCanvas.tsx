/**
 * 故障处置流程画布（FlowCanvas.tsx）
 *
 * 移植参考产物的画布部分：
 *   - 竖向自动布局（autoLayout）；
 *   - 真实节点（故障 / 判读 / 指令）与「条件判读融合流程」节点 / AND-OR 框 / 连线；
 *   - 节点悬停操作（删除）、节点下方快捷新增（+判 / +令）、新增 3 秒高亮；
 *   - 画布平移（拖拽空白）与 Ctrl + 滚轮缩放；
 *   - 属性面板浮层（PropertyPanel）与指令「遥测判读流程」浮层（MonitorFlowPopover）。
 */

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { message } from 'antd';
import type { CommandFlowNode, FlowNode, JudgeFlowNode } from './types';
import {
  autoLayout,
  buildIntegratedJudgeFlows,
  commandHasTelemetryMonitor,
  edgePath,
  getChildren,
  isCommandNode,
  isJudgeNode,
  judgeHasConditions,
  nodeSubtitle,
  nodeTitle,
  nodeVisualHeight,
  nodeVisualWidth,
  realEdgeLabelPoint,
  typeClass,
  typeLabel,
  integratedEdgePath,
} from './flowModel';
import { useFaultDisposal } from './FaultDisposalContext';
import PropertyPanel from './PropertyPanel';
import MonitorFlowPopover from './MonitorFlowPopover';

const FlowCanvas: React.FC = () => {
  const {
    nodes,
    selectedId,
    selectNode,
    openPropertyPanel,
    closePropertyPanel,
    propertyPanelOpen,
    updateNode,
    panX,
    panY,
    zoom,
    setPan,
    setZoom,
    resetView,
    addJudgeBranch,
    addCommandChild,
    addJudgeAfterCommand,
    deleteNode,
  } = useFaultDisposal();

  const [highlightId, setHighlightId] = useState<string | null>(null);
  const highlightTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const [monitor, setMonitor] = useState<{
    command: CommandFlowNode;
    style: React.CSSProperties;
  } | null>(null);
  const monitorHideTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const wrapRef = useRef<HTMLDivElement>(null);
  const draggingRef = useRef(false);
  const lastMouseRef = useRef({ x: 0, y: 0 });
  const panRef = useRef({ x: panX, y: panY });
  const zoomRef = useRef(zoom);
  panRef.current = { x: panX, y: panY };
  zoomRef.current = zoom;

  /**
   * 画布可用宽度：扣除属性面板遮挡宽度（面板浮于画布右侧），
   * 用于自动布局时把流程居中到可见区域。
   */
  const [viewportWidth, setViewportWidth] = useState(0);
  const effectiveWidth = viewportWidth > 0 && propertyPanelOpen ? viewportWidth - 374 : viewportWidth;

  const { positions, world } = useMemo(
    () => autoLayout(nodes, effectiveWidth),
    [nodes, effectiveWidth],
  );
  const integrated = useMemo(() => buildIntegratedJudgeFlows(nodes, positions), [nodes, positions]);

  const nodeById = useMemo(() => {
    const map = new Map<string, FlowNode>();
    nodes.forEach((n) => map.set(n.id, n));
    return map;
  }, [nodes]);

  const flashHighlight = useCallback((id: string) => {
    setHighlightId(id);
    if (highlightTimer.current) clearTimeout(highlightTimer.current);
    highlightTimer.current = setTimeout(() => setHighlightId(null), 3000);
  }, []);

  useEffect(() => {
    return () => {
      if (highlightTimer.current) clearTimeout(highlightTimer.current);
      if (monitorHideTimer.current) clearTimeout(monitorHideTimer.current);
    };
  }, []);

  /* 监听画布尺寸：用于自动布局时把流程居中到可见区域。 */
  useEffect(() => {
    const el = wrapRef.current;
    if (!el) return;
    const update = () => setViewportWidth(el.clientWidth);
    update();
    if (typeof ResizeObserver === 'undefined') {
      window.addEventListener('resize', update);
      return () => window.removeEventListener('resize', update);
    }
    const observer = new ResizeObserver(update);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  /* ---------------- 画布拖拽 / 缩放 ---------------- */
  const onMouseDown = (e: React.MouseEvent) => {
    if ((e.target as HTMLElement).closest('.node')) return;
    if ((e.target as HTMLElement).closest('.integrated-flow-node')) return;
    if ((e.target as HTMLElement).closest('.property-panel')) return;
    draggingRef.current = true;
    lastMouseRef.current = { x: e.clientX, y: e.clientY };
    wrapRef.current?.classList.add('dragging');
  };

  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (!draggingRef.current) return;
      setPan(
        panRef.current.x + (e.clientX - lastMouseRef.current.x),
        panRef.current.y + (e.clientY - lastMouseRef.current.y),
      );
      lastMouseRef.current = { x: e.clientX, y: e.clientY };
    };
    const onUp = () => {
      draggingRef.current = false;
      wrapRef.current?.classList.remove('dragging');
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
  }, [setPan]);

  useEffect(() => {
    const el = wrapRef.current;
    if (!el) return;
    const handler = (e: WheelEvent) => {
      if (!e.ctrlKey) return;
      e.preventDefault();
      const rect = el.getBoundingClientRect();
      const mouseX = e.clientX - rect.left;
      const mouseY = e.clientY - rect.top;
      const before = {
        x: (mouseX - panRef.current.x) / zoomRef.current,
        y: (mouseY - panRef.current.y) / zoomRef.current,
      };
      const delta = e.deltaY < 0 ? 1.08 : 0.92;
      const next = Math.min(2.2, Math.max(0.35, zoomRef.current * delta));
      setZoom(next);
      setPan(mouseX - before.x * next, mouseY - before.y * next);
    };
    el.addEventListener('wheel', handler, { passive: false });
    return () => el.removeEventListener('wheel', handler);
  }, [setPan, setZoom]);

  /* ---------------- 键盘 + 快捷键 ---------------- */
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      const tag = (document.activeElement?.tagName || '').toLowerCase();
      const isTyping =
        ['input', 'textarea', 'select'].includes(tag) ||
        Boolean((document.activeElement as HTMLElement | null)?.isContentEditable);
      if (isTyping) return;
      if (e.key === '+' || e.key === '=') {
        const selected = nodes.find((n) => n.id === selectedId);
        if (!selected) return;
        e.preventDefault();
        if (selected.type === 'fault') {
          flashHighlight(addJudgeBranch());
        } else {
          flashHighlight(addCommandChild(selected.id));
        }
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, [nodes, selectedId, addJudgeBranch, addCommandChild, flashHighlight]);

  /* ---------------- 指令遥测判读流程浮层 ---------------- */
  const showMonitorFlow = useCallback((commandId: string, anchor: HTMLElement) => {
    const command = nodes.find((n) => n.id === commandId);
    if (!command || !isCommandNode(command) || !commandHasTelemetryMonitor(command)) return;
    if (monitorHideTimer.current) clearTimeout(monitorHideTimer.current);

    const defaultWidth = 520;
    const defaultHeight = 420;
    const rect = anchor.getBoundingClientRect();
    const vw = window.innerWidth;
    const vh = window.innerHeight;

    const width = Math.min(Math.max(420, defaultWidth), Math.max(360, vw - 28));
    let left = rect.right + 12;
    if (left + width > vw - 14) left = rect.left - width - 12;
    left = Math.max(14, Math.min(left, vw - width - 14));

    const maxHeight = Math.min(Math.max(280, vh - 28), Math.max(280, defaultHeight));
    let top = rect.top - 24;
    top = Math.max(14, Math.min(top, vh - maxHeight - 14));

    setMonitor({ command, style: { left, top, width, maxHeight } });
  }, [nodes]);

  const scheduleHideMonitor = useCallback(() => {
    if (monitorHideTimer.current) clearTimeout(monitorHideTimer.current);
    monitorHideTimer.current = setTimeout(() => setMonitor(null), 180);
  }, []);

  /* ---------------- 渲染 ---------------- */
  const worldStyle: React.CSSProperties = {
    width: world.width,
    height: world.height,
    transform: `translate(${panX}px, ${panY}px) scale(${zoom})`,
  };

  const realPaths = nodes
    .filter((n) => n.type !== 'fault')
    .map((n) => {
      const parentId = (n as JudgeFlowNode).parentId;
      const parent = nodeById.get(parentId);
      const p = positions.get(parentId);
      const c = positions.get(n.id);
      if (!parent || !p || !c) return null;
      // 判读之后的连线由条件判读融合流程接管。
      if (parent.type === 'judge') return null;
      const d = edgePath(parent, p, n, c);
      const label =
        parent.type === 'command' && n.type === 'command'
          ? realEdgeLabelPoint(parent, p, n, c)
          : null;
      return (
        <g key={`real-edge-${n.id}`}>
          <path
            d={d}
            fill="none"
            stroke="#64748b"
            strokeWidth={2.2}
            strokeLinecap="round"
            strokeLinejoin="round"
            markerEnd="url(#arrow)"
          />
          {label ? (
            <text className="integrated-flow-edge-text" x={label.x} y={label.y}>
              满足
            </text>
          ) : null}
        </g>
      );
    });

  const renderQuickAddButtons = (node: FlowNode) => {
    if (node.type === 'command') {
      const hasChild = getChildren(nodes, node.id).some((c) => c.type === 'command');
      return (
        <>
          <button
            className="node-add-btn"
            type="button"
            title={hasChild ? '插入到当前指令之后' : '新增下级指令配置'}
            onClick={(e) => {
              e.stopPropagation();
              flashHighlight(addCommandChild(node.id));
            }}
          >
            +令
          </button>
          <button
            className="node-add-btn judge-add"
            type="button"
            title="新增/插入判读分支"
            onClick={(e) => {
              e.stopPropagation();
              flashHighlight(addJudgeAfterCommand(node.id));
            }}
          >
            +判
          </button>
        </>
      );
    }

    const label = node.type === 'fault' ? '+判' : '+令';
    const extraClass = node.type === 'fault' ? ' judge-add' : '';
    const title =
      node.type === 'fault'
        ? '新增判读分支'
        : getChildren(nodes, node.id).some((c) => c.type === 'command')
        ? '插入到判读节点之后'
        : '新增指令配置';
    return (
      <button
        className={`node-add-btn${extraClass}`}
        type="button"
        title={title}
        onClick={(e) => {
          e.stopPropagation();
          if (node.type === 'fault') flashHighlight(addJudgeBranch());
          else flashHighlight(addCommandChild(node.id));
        }}
      >
        {label}
      </button>
    );
  };

  return (
    <section className="right-top">
      <div className="toolbar">
        <div className="toolbar-left">
          <span className="title">故障处置流程配置</span>
          <span id="zoomTag" className="zoom-tag">
            {Math.round(zoom * 100)}%
          </span>
        </div>
        <div className="toolbar-right">
          <button
            className="btn small"
            id="btnAddBranch"
            type="button"
            onClick={() => flashHighlight(addJudgeBranch())}
          >
            新增判读分支
          </button>
          <button
            className="btn small"
            id="btnAddNextCommand"
            type="button"
            onClick={() => {
              const selected = nodes.find((n) => n.id === selectedId);
              if (selected && (selected.type === 'judge' || selected.type === 'command')) {
                flashHighlight(addCommandChild(selected.id));
              }
            }}
          >
            新增/插入下级指令
          </button>
          <button
            className="btn small"
            id="btnLayout"
            type="button"
            onClick={() => message.success('已自动布局')}
          >
            自动布局
          </button>
          <button className="btn small" id="btnResetView" type="button" onClick={resetView}>
            重置视图
          </button>
        </div>
      </div>

      <div className="status-line">
        画布操作：按住鼠标拖拽画布；Ctrl + 鼠标滚轮缩放；点击节点编辑属性。
      </div>

      <div
        id="canvasWrap"
        className="canvas-wrap"
        ref={wrapRef}
        onMouseDown={onMouseDown}
        onClick={(e) => {
          if (e.target === wrapRef.current) {
            closePropertyPanel();
          }
        }}
      >
        <div id="world" className="world" style={worldStyle}>
          <svg
            id="edges"
            className="edges"
            width={world.width}
            height={world.height}
            style={{ width: world.width, height: world.height }}
          >
            <defs>
              <marker
                id="arrow"
                markerWidth="8"
                markerHeight="8"
                refX="7"
                refY="3"
                orient="auto"
                markerUnits="strokeWidth"
              >
                <path d="M0,0 L0,6 L7,3 z" fill="#64748b" />
              </marker>
            </defs>

            {integrated.frames.map((frame, index) => (
              <g key={`frame-${index}`}>
                <rect
                  className={`integrated-flow-frame ${frame.type === 'or' ? 'or' : 'and'}`}
                  x={frame.x}
                  y={frame.y}
                  width={frame.w}
                  height={frame.h}
                  rx={14}
                  ry={14}
                />
                <text
                  className={`integrated-flow-frame-text ${frame.type === 'or' ? 'or' : 'and'}`}
                  x={frame.x + 14}
                  y={frame.y + 26}
                >
                  {frame.label}
                </text>
              </g>
            ))}

            {realPaths}

            {integrated.edges.map((edge, index) => (
              <g key={`integrated-edge-${index}`}>
                <path
                  d={integratedEdgePath(edge.from, edge.to, edge.points)}
                  className={`integrated-flow-edge ${edge.arrow === false ? 'no-arrow' : ''}`}
                />
                {edge.label ? (
                  <text className="integrated-flow-edge-text" x={edge.labelX} y={edge.labelY}>
                    {edge.label}
                  </text>
                ) : null}
              </g>
            ))}

            {integrated.junctions.map((point, index) => (
              <circle
                key={`junction-${index}`}
                className="integrated-flow-junction"
                cx={point.x}
                cy={point.y}
                r={4}
              />
            ))}
          </svg>

          <div id="nodes">
            {nodes.map((node) => {
              const pos = positions.get(node.id) || { x: 0, y: 0 };
              const isFault = node.type === 'fault';
              const cls = [
                'node',
                typeClass(node.type),
                node.type === 'judge' && !judgeHasConditions(node) ? 'condition-empty-warning' : '',
                node.id === selectedId ? 'selected' : '',
                highlightId === node.id ? 'new-highlight' : '',
              ]
                .filter(Boolean)
                .join(' ');
              const subtitle = nodeSubtitle(node);

              return (
                <div
                  key={node.id}
                  className={cls}
                  data-id={node.id}
                  title="节点已锁定：点击编辑，不能拖拽移动"
                  style={{
                    left: pos.x,
                    top: pos.y,
                    width: nodeVisualWidth(node),
                    height: nodeVisualHeight(node),
                  }}
                  onClick={(e) => {
                    e.stopPropagation();
                    openPropertyPanel(node.id);
                  }}
                >
                  <div className="node-actions">
                    {!isFault && (
                      <button
                        className="icon-btn"
                        type="button"
                        title="删除节点"
                        onClick={(e) => {
                          e.stopPropagation();
                          deleteNode(node.id);
                        }}
                      >
                        ×
                      </button>
                    )}
                  </div>
                  <div className="node-type">{typeLabel(node.type)}</div>
                  <div className="node-title">{nodeTitle(node)}</div>
                  <div className="node-subtitle" title={subtitle}>
                    {subtitle}
                  </div>
                  {node.type === 'command' && commandHasTelemetryMonitor(node) && (
                    <button
                      className="command-monitor-flow-btn"
                      type="button"
                      title="悬停查看遥测参数判读流程"
                      onMouseEnter={(e) => showMonitorFlow(node.id, e.currentTarget)}
                      onMouseLeave={scheduleHideMonitor}
                      onFocus={(e) => showMonitorFlow(node.id, e.currentTarget)}
                      onBlur={scheduleHideMonitor}
                      onClick={(e) => {
                        e.preventDefault();
                        e.stopPropagation();
                        showMonitorFlow(node.id, e.currentTarget);
                      }}
                    >
                      ◉ 遥测判读流程
                    </button>
                  )}
                  <div className="node-quick-add">{renderQuickAddButtons(node)}</div>
                </div>
              );
            })}

            {integrated.nodes.map((item) => (
              <div
                key={item.id}
                className={`integrated-flow-node ${item.kind}${item.focus ? ' focus-highlight' : ''}`}
                data-judge-id={item.judgeId}
                data-condition-id={item.conditionId || ''}
                style={{ left: item.x, top: item.y, width: item.w, height: item.h }}
                onClick={(e) => {
                  e.stopPropagation();
                  const judge = nodes.find((n) => n.id === item.judgeId);
                  if (!judge || !isJudgeNode(judge)) return;
                  if (item.conditionId) {
                    updateNode(judge.id, {
                      conditionConfig: { ...judge.conditionConfig, activeConditionId: item.conditionId },
                    } as Partial<FlowNode>);
                  }
                  selectNode(judge.id);
                  if (item.conditionId) {
                    window.setTimeout(() => {
                      const card = document.getElementById(`condition-card-${item.conditionId}`);
                      if (card) {
                        card.classList.add('highlight');
                        card.scrollIntoView({ behavior: 'smooth', block: 'center', inline: 'nearest' });
                      }
                    }, 60);
                  }
                }}
              >
                <div className="integrated-node-type">{item.typeLabel}</div>
                <div className="integrated-node-title">{item.title}</div>
                {item.subtitle ? (
                  <div className="integrated-node-subtitle">{item.subtitle}</div>
                ) : null}
              </div>
            ))}
          </div>
        </div>

        <PropertyPanel />
      </div>

      {monitor && (
        <MonitorFlowPopover
          command={monitor.command}
          style={{ position: 'fixed', ...monitor.style }}
          onMouseEnter={() => {
            if (monitorHideTimer.current) clearTimeout(monitorHideTimer.current);
          }}
          onMouseLeave={scheduleHideMonitor}
        />
      )}
    </section>
  );
};

export default FlowCanvas;
