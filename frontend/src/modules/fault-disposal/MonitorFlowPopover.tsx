/**
 * 指令遥测参数判读流程浮层（MonitorFlowPopover.tsx）
 *
 * 移植参考产物的 buildCommandMonitorFlowSvg + showCommandMonitorFlow：
 * 悬停指令节点上的「◉ 遥测判读流程」按钮时，在浮层内展示自适应 SVG 流程图
 * （读取遥测监视参数 → 条件树 → AND / OR 条件组框 → 连线）。
 */

import React from 'react';
import type { CommandFlowNode } from './types';
import {
  conditionDetail,
  conditionQuestion,
  collectConditionSignalDetails,
  ensureConditionConfig,
  getConditionExpression,
  simplifyConditionVisualTree,
} from './conditionModel';
import { measureWrappedLineCount } from './flowModel';

const CONDITION_W = 330;
const GAP_X = 64;
const GAP_Y = 64;
const PAD_X = 38;
const PAD_TOP = 58;
const PAD_BOTTOM = 42;

interface MonitorBlock {
  kind: 'condition' | 'and' | 'or';
  node: any;
  children?: MonitorBlock[];
  width: number;
  height: number;
}

interface MonitorNode {
  x: number;
  y: number;
  w: number;
  h: number;
  cls: string;
  title: string;
  detail: string;
}

interface MonitorFrame {
  x: number;
  y: number;
  w: number;
  h: number;
  type: 'and' | 'or';
  label: string;
}

interface MonitorEdge {
  from: { x: number; y: number };
  to: { x: number; y: number };
  points?: Array<{ x: number; y: number }>;
  arrow?: boolean;
  label?: string;
}

export interface MonitorFlowLayout {
  width: number;
  height: number;
  frames: MonitorFrame[];
  nodes: MonitorNode[];
  edges: MonitorEdge[];
  junctions: Array<{ x: number; y: number }>;
}

function edgePath(
  from: { x: number; y: number },
  to: { x: number; y: number },
  points?: Array<{ x: number; y: number }>,
): string {
  const route =
    points && points.length
      ? points
      : Math.abs(from.x - to.x) < 6
      ? [from, to]
      : [from, { x: from.x, y: from.y + Math.max(28, (to.y - from.y) / 2) }, { x: to.x, y: from.y + Math.max(28, (to.y - from.y) / 2) }, to];
  return route.map((point, index) => `${index ? 'L' : 'M'} ${point.x} ${point.y}`).join(' ');
}

/** 生成指令遥测判读流程布局（等价 HTML buildCommandMonitorFlowSvg 的几何计算）。 */
export function buildMonitorFlow(command: CommandFlowNode): MonitorFlowLayout {
  const config = ensureConditionConfig(command.monitorConditionConfig);
  const visualTree = (simplifyConditionVisualTree(config.tree) || config.tree) as any;

  const conditionHeight = (node: any): number => {
    const titleLines = measureWrappedLineCount(
      conditionQuestion(node),
      '900 14px "Microsoft YaHei", "PingFang SC", sans-serif',
      CONDITION_W - 28,
    );
    const detailLines = measureWrappedLineCount(
      conditionDetail(node),
      '400 11px "Microsoft YaHei", "PingFang SC", sans-serif',
      CONDITION_W - 28,
    );
    return Math.max(108, 30 + titleLines * 20 + detailLines * 16);
  };

  const measure = (node: any): MonitorBlock => {
    if (!node) {
      return { kind: 'condition', node: null, width: CONDITION_W, height: 108 };
    }
    if (node.type === 'condition') {
      return { kind: 'condition', node, width: CONDITION_W, height: conditionHeight(node) };
    }

    const children: MonitorBlock[] = ((node.children || []) as any[]).map((child) =>
      measure(child),
    );
    if (!children.length) {
      return { kind: 'condition', node: null, width: CONDITION_W, height: 108 };
    }

    if (node.logic === 'OR') {
      const width =
        children.reduce((sum: number, child: MonitorBlock) => sum + child.width, 0) +
        GAP_X * Math.max(0, children.length - 1) +
        PAD_X * 2;
      const height =
        PAD_TOP + Math.max(...children.map((c: MonitorBlock) => c.height)) + PAD_BOTTOM;
      return { kind: 'or', node, children, width, height };
    }

    const width = Math.max(...children.map((c: MonitorBlock) => c.width)) + PAD_X * 2;
    const height =
      PAD_TOP +
      children.reduce((sum: number, child: MonitorBlock) => sum + child.height, 0) +
      GAP_Y * Math.max(0, children.length - 1) +
      PAD_BOTTOM;
    return { kind: 'and', node, children, width, height };
  };

  const frames: MonitorFrame[] = [];
  const nodes: MonitorNode[] = [];
  const edges: MonitorEdge[] = [];
  const junctions: Array<{ x: number; y: number }> = [];

  const layout = measure(visualTree);
  const chartWidth = Math.max(420, layout.width + 64);
  const centerX = chartWidth / 2;

  const details = collectConditionSignalDetails(config.tree);
  const readDetail = details.join('；') || '暂无参数';
  const readW = Math.min(Math.max(CONDITION_W, layout.width), chartWidth - 48);
  const readH = Math.max(
    78,
    42 +
      measureWrappedLineCount(
        readDetail,
        '400 11px "Microsoft YaHei", "PingFang SC", sans-serif',
        readW - 28,
      ) *
        16,
  );

  const readNode: MonitorNode = {
    x: centerX,
    y: 24,
    w: readW,
    h: readH,
    cls: '',
    title: '读取遥测监视参数',
    detail: readDetail,
  };
  nodes.push(readNode);

  const topOf = (item: MonitorNode) => ({ x: item.x, y: item.y });
  const bottomOf = (item: MonitorNode) => ({ x: item.x, y: item.y + item.h });

  const renderBlock = (
    block: MonitorBlock,
    left: number,
    top: number,
  ): { entry: { x: number; y: number }; exit: { x: number; y: number } } => {
    if (block.kind === 'condition') {
      const item: MonitorNode = {
        x: left + block.width / 2,
        y: top,
        w: CONDITION_W,
        h: block.height,
        cls: 'decision',
        title: block.node ? conditionQuestion(block.node) : '暂无条件参数',
        detail: block.node ? conditionDetail(block.node) : '',
      };
      nodes.push(item);
      return { entry: topOf(item), exit: bottomOf(item) };
    }

    const isOr = block.kind === 'or';
    frames.push({
      x: left,
      y: top,
      w: block.width,
      h: block.height,
      type: isOr ? 'or' : 'and',
      label: isOr ? 'OR 条件组：任一条件满足' : 'AND 条件组：全部条件满足',
    });

    const entry = { x: left + block.width / 2, y: top };
    const exit = { x: entry.x, y: top + block.height };

    if (isOr) {
      const childTop = top + PAD_TOP;
      const totalWidth =
        (block.children || []).reduce((sum, child) => sum + child.width, 0) +
        GAP_X * Math.max(0, (block.children || []).length - 1);

      let cursor = left + (block.width - totalWidth) / 2;
      const results: Array<{ entry: { x: number; y: number }; exit: { x: number; y: number } }> = [];

      (block.children || []).forEach((child) => {
        const result = renderBlock(child, cursor, childTop);
        results.push(result);
        cursor += child.width + GAP_X;
      });

      const split = { x: entry.x, y: childTop - 20 };
      const merge = { x: exit.x, y: top + block.height - 22 };

      edges.push({ from: entry, to: split, arrow: false, label: '或' });
      junctions.push(split, merge);

      results.forEach((result) => {
        edges.push({
          from: split,
          to: result.entry,
          points: [split, { x: result.entry.x, y: split.y }, result.entry],
        });
        edges.push({
          from: result.exit,
          to: merge,
          arrow: false,
          points: [result.exit, { x: result.exit.x, y: merge.y }, merge],
        });
      });

      edges.push({ from: merge, to: exit, arrow: false });
      return { entry, exit };
    }

    let childTop = top + PAD_TOP;
    const results: Array<{
      entry: { x: number; y: number };
      exit: { x: number; y: number };
    }> = [];

    (block.children || []).forEach((child, index) => {
      const result = renderBlock(child, left + (block.width - child.width) / 2, childTop);
      results.push(result);
      edges.push({
        from: index === 0 ? entry : results[index - 1].exit,
        to: result.entry,
        label: index ? '且' : '',
      });
      childTop += child.height + GAP_Y;
    });

    if (results.length) {
      edges.push({ from: results[results.length - 1].exit, to: exit, arrow: false });
    }

    return { entry, exit };
  };

  const rootTop = readNode.y + readNode.h + 54;
  const rendered = renderBlock(layout, (chartWidth - layout.width) / 2, rootTop);

  edges.push({ from: bottomOf(readNode), to: rendered.entry });

  return {
    width: chartWidth,
    height: rootTop + layout.height + 28,
    frames,
    nodes,
    edges,
    junctions,
  };
}

interface MonitorFlowPopoverProps {
  command: CommandFlowNode;
  style: React.CSSProperties;
  onMouseEnter?: () => void;
  onMouseLeave?: () => void;
}

const MonitorFlowPopover: React.FC<MonitorFlowPopoverProps> = ({
  command,
  style,
  onMouseEnter,
  onMouseLeave,
}) => {
  const flow = buildMonitorFlow(command);
  const expression = getConditionExpression(ensureConditionConfig(command.monitorConditionConfig));

  return (
    <div
      className="monitor-flow-popover show"
      role="dialog"
      aria-hidden="false"
      style={style}
      onMouseEnter={onMouseEnter}
      onMouseLeave={onMouseLeave}
    >
      <div className="monitor-flow-popover-header">
        <div>
          <div className="monitor-flow-popover-title">
            {command.commandName || '指令配置'} · 遥测参数判读流程
          </div>
          <div className="monitor-flow-popover-expression">{expression}</div>
        </div>
        <span className="badge">自适应预览</span>
      </div>
      <div className="monitor-flow-scroll">
        <svg
          className="monitor-flow-svg"
          width={flow.width}
          height={flow.height}
          viewBox={`0 0 ${flow.width} ${flow.height}`}
          aria-label="指令遥测参数判读流程图"
        >
          <defs>
            <marker
              id="commandMonitorArrow"
              markerWidth="10"
              markerHeight="10"
              refX="9"
              refY="3"
              orient="auto"
              markerUnits="strokeWidth"
            >
              <path d="M0,0 L0,6 L9,3 z" fill="#64748b" />
            </marker>
          </defs>

          {flow.frames.map((frame, index) => (
            <g key={`frame-${index}`}>
              <rect
                x={frame.x}
                y={frame.y}
                width={frame.w}
                height={frame.h}
                rx={14}
                className={frame.type === 'or' ? 'judge-flow-or-frame' : 'judge-flow-and-frame'}
              />
              <text
                x={frame.x + 16}
                y={frame.y + 28}
                className={frame.type === 'or' ? 'judge-flow-or-text' : 'judge-flow-and-text'}
              >
                {frame.label}
              </text>
            </g>
          ))}

          {flow.edges.map((edge, index) => {
            const route = edge.points || [edge.from, edge.to];
            const middle = route[Math.floor((route.length - 1) / 2)];
            return (
              <g key={`edge-${index}`}>
                <path
                  d={edgePath(edge.from, edge.to, edge.points)}
                  className={'judge-flow-edge' + (edge.arrow === false ? ' no-arrow' : '')}
                  style={{ markerEnd: edge.arrow === false ? 'none' : 'url(#commandMonitorArrow)' }}
                />
                {edge.label ? (
                  <text x={middle.x + 10} y={middle.y - 8} className="judge-flow-edge-text">
                    {edge.label}
                  </text>
                ) : null}
              </g>
            );
          })}

          {flow.junctions.map((point, index) => (
            <circle
              key={`junction-${index}`}
              cx={point.x}
              cy={point.y}
              r={4}
              className="judge-flow-junction"
            />
          ))}

          {flow.nodes.map((node, index) => {
            const x = node.x - node.w / 2;
            return (
              <g key={`node-${index}`}>
                <rect
                  x={x}
                  y={node.y}
                  width={node.w}
                  height={node.h}
                  rx={11}
                  className={`judge-flow-node-rect ${node.cls || ''}`}
                />
                <foreignObject x={x} y={node.y} width={node.w} height={node.h}>
                  <div className="monitor-svg-node-content">
                    <div className="monitor-svg-node-title">{node.title}</div>
                    {node.detail ? <div className="monitor-svg-node-detail">{node.detail}</div> : null}
                  </div>
                </foreignObject>
              </g>
            );
          })}
        </svg>
      </div>
      <div className="monitor-flow-help">
        仅展示遥测参数读取与条件判读流程；流程较大时可在浮层内滚动查看。
      </div>
    </div>
  );
};

export default MonitorFlowPopover;
