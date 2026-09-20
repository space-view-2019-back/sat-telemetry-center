/**
 * 故障处置配置 - 流程模型 / 竖向布局 / 条件判读融合流程（flowModel.ts）
 *
 * 逐函数移植自参考产物 fault_disposal_flow_config_vertical_plus_v17_yaml_preview.html：
 *   - 节点视觉尺寸（nodeVisualWidth / nodeVisualHeight / 文本折行测量）；
 *   - 竖向自动布局（FLOW_LAYOUT / estimateFlowSubtreeWidth / layoutFlowSubtree / autoLayout）；
 *   - 判读节点「条件判读融合流程」（buildIntegratedJudgeFlow：条件节点 / AND/OR 框 / 连线）；
 *   - 主流程连线（edgePath / realEdgeLabelPoint）。
 *
 * 与 HTML 的差异：坐标不写入节点模型，由 autoLayout 统一推导为
 *   { positions: Map<id,{x,y}>, world } 供渲染层消费。
 */

import type {
  CommandFlowNode,
  ConditionConfig,
  ConditionNode,
  FlowNode,
  JudgeFlowNode,
} from './types';
import {
  conditionQuestion,
  countConditionLeaves,
  collectConditionSignals,
  ensureConditionConfig,
  getConditionChineseDescription,
  getConditionFullChineseDescription,
  simplifyConditionVisualTree,
} from './conditionModel';

/* ------------------------------------------------------------------ *
 * 流程根节点常量
 * ------------------------------------------------------------------ */

/**
 * 故障根节点 id。
 *
 * 流程模型固定为「唯一 fault 根节点 + parentId 挂载子节点」，根节点 id 以常量表达。
 * 定义在纯逻辑层（而非 React 组件层），使判读融合流程、输出模型（YAML / Markdown）
 * 等无 React 依赖的模块可以直接引用。
 */
export const FAULT_ROOT_ID = 'fault_1';

/* ------------------------------------------------------------------ *
 * 节点类型判定
 * ------------------------------------------------------------------ */

export function isFaultNode(node: FlowNode): node is Extract<FlowNode, { type: 'fault' }> {
  return node.type === 'fault';
}
export function isJudgeNode(node: FlowNode): node is JudgeFlowNode {
  return node.type === 'judge';
}
export function isCommandNode(node: FlowNode): node is CommandFlowNode {
  return node.type === 'command';
}

export function getChildren(nodes: FlowNode[], parentId: string): FlowNode[] {
  return nodes.filter((n) => isFlowChild(n) && n.parentId === parentId);
}

function isFlowChild(node: FlowNode): node is JudgeFlowNode | CommandFlowNode {
  return node.type === 'judge' || node.type === 'command';
}

export function getFlowChildren(nodes: FlowNode[], parentId: string): FlowNode[] {
  return getChildren(nodes, parentId);
}

export function hasCommandChild(nodes: FlowNode[], nodeId: string): boolean {
  return nodes.some((n) => isCommandNode(n) && n.parentId === nodeId);
}

/* ------------------------------------------------------------------ *
 * 条件 / 描述
 * ------------------------------------------------------------------ */

export function judgeHasConditions(judge: FlowNode): boolean {
  if (!isJudgeNode(judge)) return false;
  const config = ensureConditionConfig(judge.conditionConfig);
  return countConditionLeaves(config.tree) > 0;
}

export function commandHasTelemetryMonitor(command: FlowNode): boolean {
  if (!isCommandNode(command)) return false;
  const config = ensureConditionConfig(command.monitorConditionConfig);
  return countConditionLeaves(config.tree) > 0;
}

export function buildJudgeDesc(judge: JudgeFlowNode): string {
  return getConditionChineseDescription(judge.conditionConfig);
}

/**
 * 判读描述有效值（等价 HTML 的 syncAutoDescriptions + `node.desc || buildJudgeDesc(node)`）：
 * descAuto 为真时始终由条件树中文描述生成，手动编辑后（descAuto=false）优先使用手填值。
 */
export function judgeDesc(judge: JudgeFlowNode): string {
  if (judge.descAuto === false && judge.desc) return judge.desc;
  return buildJudgeDesc(judge);
}

export function judgeSignalSummary(judge: JudgeFlowNode): string {
  const config = ensureConditionConfig(judge.conditionConfig);
  const signals = collectConditionSignals(config.tree);
  return signals.length ? signals.join('、') : '暂无';
}

export function commandMonitorFullDesc(command: CommandFlowNode): string {
  const config = ensureConditionConfig(command.monitorConditionConfig);
  return getConditionFullChineseDescription(config);
}

export function nodeTitle(node: FlowNode): string {
  if (node.type === 'fault') return `${node.name || '故障'}（${node.number || ''}）`;
  if (node.type === 'judge') return judgeDesc(node);
  return node.commandName || '指令配置';
}

export function nodeSubtitle(node: FlowNode): string {
  if (node.type === 'fault') return '可新增多个判读分支';
  if (node.type === 'judge') return `参与参数：${judgeSignalSummary(node)}`;
  const config = ensureConditionConfig(node.monitorConditionConfig);
  const signals = collectConditionSignals(config.tree);
  return signals.length ? `遥测监视：${commandMonitorFullDesc(node)}` : '遥测监视：暂无';
}

export function typeLabel(type: FlowNode['type']): string {
  return type === 'fault' ? '故障' : type === 'judge' ? '判读' : '指令配置';
}

export function typeClass(type: FlowNode['type']): string {
  return type;
}

/* ------------------------------------------------------------------ *
 * 节点视觉尺寸
 * ------------------------------------------------------------------ */

export function nodeVisualWidth(node: FlowNode): number {
  return node && node.type === 'command' ? 360 : 220;
}

let measureCtx: CanvasRenderingContext2D | null = null;

function getNodeTextMeasureContext(): CanvasRenderingContext2D | null {
  if (measureCtx) return measureCtx;
  if (typeof document === 'undefined') return null;
  try {
    const canvas = document.createElement('canvas');
    measureCtx = canvas.getContext('2d');
  } catch {
    measureCtx = null;
  }
  return measureCtx;
}

/** 估算文本折行行数（无 canvas 时退化为按字号粗估）。 */
export function measureWrappedLineCount(
  text: string,
  font: string,
  maxWidth: number,
  maxLines = Infinity,
): number {
  const value = String(text || '');
  if (!value) return 1;
  const ctx = getNodeTextMeasureContext();

  let totalLines = 0;
  value.split(/\n/).forEach((paragraph) => {
    let lineWidth = 0;
    let paragraphLines = 1;

    if (ctx) {
      ctx.font = font;
      for (const char of paragraph || ' ') {
        const charWidth = ctx.measureText(char).width;
        if (lineWidth > 0 && lineWidth + charWidth > maxWidth) {
          paragraphLines += 1;
          lineWidth = charWidth;
        } else {
          lineWidth += charWidth;
        }
      }
    } else {
      const px = Number((font.match(/(\d+(?:\.\d+)?)px/) || [])[1] || 12);
      const perLine = Math.max(1, Math.floor(maxWidth / px));
      paragraphLines = Math.max(1, Math.ceil(String(paragraph || ' ').length / perLine));
    }

    totalLines += paragraphLines;
  });

  return Math.max(1, Math.min(maxLines, totalLines));
}

export function nodeVisualHeight(node: FlowNode): number {
  if (!node || node.type !== 'command') return 112;
  const contentWidth = nodeVisualWidth(node) - 24;
  const titleLines = measureWrappedLineCount(
    nodeTitle(node),
    '800 14px "Microsoft YaHei", "PingFang SC", sans-serif',
    contentWidth,
  );
  const subtitleLines = measureWrappedLineCount(
    nodeSubtitle(node),
    '400 12px "Microsoft YaHei", "PingFang SC", sans-serif',
    contentWidth,
  );
  const monitorActionHeight = commandHasTelemetryMonitor(node) ? 48 : 0;
  const estimated =
    22 + 18 + 6 + titleLines * 21 + 5 + subtitleLines * 19 + monitorActionHeight + 12;
  return Math.max(150, Math.ceil(estimated));
}

export interface NodePosition {
  x: number;
  y: number;
}

export function realNodeCenterX(node: FlowNode, pos: NodePosition): number {
  return pos.x + nodeVisualWidth(node) / 2;
}

function topPointOfRealNode(node: FlowNode, pos: NodePosition): NodePosition {
  return { x: realNodeCenterX(node, pos), y: pos.y - 2 };
}

function bottomPointOfRealNode(node: FlowNode, pos: NodePosition): NodePosition {
  return { x: realNodeCenterX(node, pos), y: pos.y + nodeVisualHeight(node) };
}

/* ------------------------------------------------------------------ *
 * 连线
 * ------------------------------------------------------------------ */

export function edgePath(from: FlowNode, fromPos: NodePosition, to: FlowNode, toPos: NodePosition): string {
  const fromX = realNodeCenterX(from, fromPos);
  const fromY = fromPos.y + nodeVisualHeight(from);
  const toX = realNodeCenterX(to, toPos);
  const toY = toPos.y - 2;

  if (from.type === 'fault' && to.type === 'judge') {
    const busY = fromY + 58;
    return `M ${fromX} ${fromY} L ${fromX} ${busY} L ${toX} ${busY} L ${toX} ${toY}`;
  }

  if (Math.abs(fromX - toX) < 4) {
    return `M ${fromX} ${fromY} L ${toX} ${toY}`;
  }

  const midY = fromY + Math.max(50, (toY - fromY) / 2);
  return `M ${fromX} ${fromY} L ${fromX} ${midY} L ${toX} ${midY} L ${toX} ${toY}`;
}

export function realEdgeLabelPoint(
  from: FlowNode,
  fromPos: NodePosition,
  to: FlowNode,
  toPos: NodePosition,
): NodePosition {
  const fromX = realNodeCenterX(from, fromPos);
  const fromY = fromPos.y + nodeVisualHeight(from);
  const toX = realNodeCenterX(to, toPos);
  const toY = toPos.y - 2;

  if (Math.abs(fromX - toX) < 4) {
    return { x: fromX + 12, y: (fromY + toY) / 2 - 2 };
  }

  const midY = fromY + Math.max(50, (toY - fromY) / 2);
  return { x: (fromX + toX) / 2, y: midY - 8 };
}

export function buildIntegratedEdgePoints(from: NodePosition, to: NodePosition): NodePosition[] {
  const sameX = Math.abs(from.x - to.x) < 6;
  if (sameX) return [from, to];

  if (to.y >= from.y) {
    const midY = from.y + Math.max(30, Math.min(82, Math.abs(to.y - from.y) / 2));
    return [from, { x: from.x, y: midY }, { x: to.x, y: midY }, to];
  }

  const midX = from.x + (to.x > from.x ? 54 : -54);
  return [from, { x: midX, y: from.y }, { x: midX, y: to.y }, to];
}

export function integratedEdgePath(from: NodePosition, to: NodePosition, points?: NodePosition[] | null): string {
  const route = points && points.length ? points : buildIntegratedEdgePoints(from, to);
  return route.map((point, index) => `${index === 0 ? 'M' : 'L'} ${point.x} ${point.y}`).join(' ');
}

export function integratedEdgeLabelPoint(points: NodePosition[]): NodePosition {
  let bestStart = points[0];
  let bestEnd = points[points.length - 1];
  let bestLength = -1;

  for (let index = 0; index < points.length - 1; index++) {
    const start = points[index];
    const end = points[index + 1];
    const length = Math.abs(end.x - start.x) + Math.abs(end.y - start.y);
    if (length > bestLength) {
      bestLength = length;
      bestStart = start;
      bestEnd = end;
    }
  }

  const horizontal = Math.abs(bestEnd.x - bestStart.x) >= Math.abs(bestEnd.y - bestStart.y);
  return {
    x: (bestStart.x + bestEnd.x) / 2 + (horizontal ? 0 : 10),
    y: (bestStart.y + bestEnd.y) / 2 + (horizontal ? -8 : -2),
  };
}

export interface IntegratedEdge {
  from: NodePosition;
  to: NodePosition;
  points: NodePosition[];
  label: string;
  labelX: number;
  labelY: number;
  arrow: boolean;
}

function makeIntegratedEdge(
  from: NodePosition,
  to: NodePosition,
  label = '',
  options: { points?: NodePosition[]; labelX?: number; labelY?: number; arrow?: boolean } = {},
): IntegratedEdge {
  const points = options.points || buildIntegratedEdgePoints(from, to);
  const labelPoint = integratedEdgeLabelPoint(points);
  return {
    from,
    to,
    points,
    label,
    labelX: options.labelX ?? labelPoint.x,
    labelY: options.labelY ?? labelPoint.y,
    arrow: options.arrow !== false,
  };
}

/* ------------------------------------------------------------------ *
 * 判读节点「条件判读融合流程」
 * ------------------------------------------------------------------ */

export interface IntegratedNode {
  id: string;
  judgeId: string;
  conditionId: string;
  kind: 'condition-step' | 'empty-condition' | 'empty-next';
  typeLabel: string;
  title: string;
  subtitle: string;
  x: number;
  y: number;
  w: number;
  h: number;
  focus: boolean;
}

export interface IntegratedFrame {
  type: 'and' | 'or';
  x: number;
  y: number;
  w: number;
  h: number;
  label: string;
}

interface FlowMeasure {
  kind: 'condition' | 'and' | 'or' | 'empty';
  node: ConditionNode | null;
  children?: FlowMeasure[];
  width: number;
  height: number;
}

const INTEGRATED_CONSTANTS = {
  CONDITION_W: 252,
  CONDITION_H: 72,
  GAP_X: 50,
  GAP_Y: 58,
  AND_PAD_X: 34,
  AND_PAD_TOP: 52,
  AND_PAD_BOTTOM: 36,
  OR_PAD_X: 34,
  OR_PAD_TOP: 52,
  OR_PAD_BOTTOM: 44,
  TOP_OFFSET: 176,
};

function measureIntegratedTree(node: ConditionNode): FlowMeasure {
  const c = INTEGRATED_CONSTANTS;

  if (node.type === 'condition') {
    return { kind: 'condition', node, width: c.CONDITION_W, height: c.CONDITION_H };
  }

  const children = (node.children || []).map(measureIntegratedTree).filter(Boolean) as FlowMeasure[];
  if (!children.length) {
    return { kind: 'empty', node, width: c.CONDITION_W, height: c.CONDITION_H };
  }

  if (node.logic === 'OR') {
    const totalWidth =
      children.reduce((sum, item) => sum + item.width, 0) + c.GAP_X * Math.max(0, children.length - 1);
    const maxChildHeight = Math.max(...children.map((item) => item.height));
    return {
      kind: 'or',
      node,
      children,
      width: Math.max(c.CONDITION_W + c.OR_PAD_X * 2, totalWidth + c.OR_PAD_X * 2),
      height: c.OR_PAD_TOP + maxChildHeight + c.OR_PAD_BOTTOM,
    };
  }

  return {
    kind: 'and',
    node,
    children,
    width: Math.max(
      c.CONDITION_W + c.AND_PAD_X * 2,
      Math.max(...children.map((item) => item.width)) + c.AND_PAD_X * 2,
    ),
    height:
      c.AND_PAD_TOP +
      children.reduce((sum, item) => sum + item.height, 0) +
      c.GAP_Y * Math.max(0, children.length - 1) +
      c.AND_PAD_BOTTOM,
  };
}

export function integratedJudgeFlowMetrics(judge: JudgeFlowNode): {
  config: ConditionConfig;
  rootLayout: FlowMeasure;
  flowWidth: number;
  height: number;
} {
  const config = ensureConditionConfig(judge.conditionConfig);
  const visualTree = (simplifyConditionVisualTree(config.tree) ||
    config.tree) as ConditionNode;
  const rootLayout = measureIntegratedTree(visualTree);
  const flowWidth = Math.max(320, rootLayout.width + 80);
  const height = INTEGRATED_CONSTANTS.TOP_OFFSET + rootLayout.height;
  return { config, rootLayout, flowWidth, height };
}

export function estimateIntegratedJudgeFlowWidth(judge: JudgeFlowNode): number {
  return integratedJudgeFlowMetrics(judge).flowWidth;
}

export function estimateIntegratedJudgeFlowHeight(judge: JudgeFlowNode): number {
  return integratedJudgeFlowMetrics(judge).height;
}

export interface IntegratedJudgeFlow {
  nodes: IntegratedNode[];
  edges: IntegratedEdge[];
  frames: IntegratedFrame[];
  junctions: NodePosition[];
}

export function buildIntegratedJudgeFlow(
  judge: JudgeFlowNode,
  pos: NodePosition,
  nodes: FlowNode[],
): IntegratedJudgeFlow {
  const metrics = integratedJudgeFlowMetrics(judge);
  const c = INTEGRATED_CONSTANTS;

  const out: IntegratedJudgeFlow = { nodes: [], edges: [], frames: [], junctions: [] };

  const centerX = realNodeCenterX(judge, pos);
  const rootTop = pos.y + c.TOP_OFFSET;
  const rootLeft = centerX - metrics.rootLayout.width / 2;

  const pointTop = (item: IntegratedNode): NodePosition => ({
    x: item.x + item.w / 2,
    y: item.y,
  });
  const pointBottom = (item: IntegratedNode): NodePosition => ({
    x: item.x + item.w / 2,
    y: item.y + item.h,
  });

  const renderBlock = (
    layout: FlowMeasure,
    left: number,
    top: number,
  ): { entry: NodePosition; exit: NodePosition; width: number; height: number } => {
    if (layout.kind === 'empty') {
      const item: IntegratedNode = {
        id: `${judge.id}__empty_condition`,
        judgeId: judge.id,
        conditionId: '',
        kind: 'empty-condition',
        typeLabel: '条件判读',
        title: '判读条件为空',
        subtitle: '请配置至少一个参数条件',
        x: left + (layout.width - c.CONDITION_W) / 2,
        y: top,
        w: c.CONDITION_W,
        h: c.CONDITION_H,
        focus: false,
      };
      out.nodes.push(item);
      return {
        entry: pointTop(item),
        exit: pointBottom(item),
        width: layout.width,
        height: layout.height,
      };
    }

    if (layout.kind === 'condition' && layout.node && layout.node.type === 'condition') {
      const leaf = layout.node;
      const item: IntegratedNode = {
        id: `${judge.id}__cond__${leaf.id}`,
        judgeId: judge.id,
        conditionId: leaf.id,
        kind: 'condition-step',
        typeLabel: '条件判读',
        title: conditionQuestion(leaf),
        subtitle: '',
        x: left + (layout.width - c.CONDITION_W) / 2,
        y: top,
        w: c.CONDITION_W,
        h: c.CONDITION_H,
        focus: false,
      };
      out.nodes.push(item);
      return {
        entry: pointTop(item),
        exit: pointBottom(item),
        width: layout.width,
        height: layout.height,
      };
    }

    const isOr = layout.kind === 'or';
    const padTop = isOr ? c.OR_PAD_TOP : c.AND_PAD_TOP;
    const padBottom = isOr ? c.OR_PAD_BOTTOM : c.AND_PAD_BOTTOM;
    const children = layout.children || [];

    out.frames.push({
      type: isOr ? 'or' : 'and',
      x: left,
      y: top,
      w: layout.width,
      h: layout.height,
      label: isOr ? 'OR 条件组：任一条件满足' : 'AND 条件组：全部条件满足',
    });

    const entry: NodePosition = { x: left + layout.width / 2, y: top };
    const exit: NodePosition = { x: left + layout.width / 2, y: top + layout.height };

    if (isOr) {
      const childTop = top + padTop;
      const totalWidth =
        children.reduce((sum, item) => sum + item.width, 0) +
        c.GAP_X * Math.max(0, children.length - 1);
      let childLeft = left + (layout.width - totalWidth) / 2;
      const results: Array<{ entry: NodePosition; exit: NodePosition }> = [];

      children.forEach((child) => {
        const result = renderBlock(child, childLeft, childTop);
        results.push(result);
        childLeft += child.width + c.GAP_X;
      });

      const splitY = childTop - 18;
      const mergeY = top + layout.height - Math.max(18, padBottom / 2);
      const splitPoint: NodePosition = { x: entry.x, y: splitY };
      const mergePoint: NodePosition = { x: exit.x, y: mergeY };

      out.edges.push(
        makeIntegratedEdge(entry, splitPoint, '或', {
          arrow: false,
          labelX: splitPoint.x + 12,
          labelY: (entry.y + splitPoint.y) / 2 - 2,
        }),
      );
      out.junctions.push(splitPoint);

      results.forEach((result) => {
        out.edges.push(
          makeIntegratedEdge(splitPoint, result.entry, '', {
            points: [splitPoint, { x: result.entry.x, y: splitPoint.y }, result.entry],
          }),
        );
        out.edges.push(
          makeIntegratedEdge(result.exit, mergePoint, '', {
            arrow: false,
            points: [result.exit, { x: result.exit.x, y: mergePoint.y }, mergePoint],
          }),
        );
      });

      out.junctions.push(mergePoint);
      out.edges.push(makeIntegratedEdge(mergePoint, exit, '', { arrow: false }));
      return { entry, exit, width: layout.width, height: layout.height };
    }

    let childTop = top + padTop;
    const results: Array<{ entry: NodePosition; exit: NodePosition }> = [];

    children.forEach((child, index) => {
      const childLeft = left + (layout.width - child.width) / 2;
      const result = renderBlock(child, childLeft, childTop);
      results.push(result);

      if (index === 0) {
        out.edges.push(makeIntegratedEdge(entry, result.entry));
      } else {
        out.edges.push(makeIntegratedEdge(results[index - 1].exit, result.entry, '且'));
      }
      childTop += child.height + c.GAP_Y;
    });

    if (results.length) {
      out.edges.push(makeIntegratedEdge(results[results.length - 1].exit, exit, '', { arrow: false }));
    }

    return { entry, exit, width: layout.width, height: layout.height };
  };

  const renderedRoot = renderBlock(metrics.rootLayout, rootLeft, rootTop);
  const hasConditions = countConditionLeaves(metrics.config.tree) > 0;
  out.edges.push(makeIntegratedEdge(bottomPointOfRealNode(judge, pos), renderedRoot.entry));

  const children = getChildren(nodes, judge.id).filter(
    (n) => n.type === 'command' || n.type === 'judge',
  );

  if (children.length === 1) {
    const childPos = positionsForEdge(nodes, children[0].id);
    out.edges.push(
      makeIntegratedEdge(
        renderedRoot.exit,
        childPos ? topPointOfRealNode(children[0], childPos) : renderedRoot.exit,
        hasConditions ? '满足' : '待配置',
      ),
    );
  } else if (children.length > 1) {
    const splitPoint: NodePosition = { x: renderedRoot.exit.x, y: renderedRoot.exit.y + 28 };
    out.edges.push(
      makeIntegratedEdge(renderedRoot.exit, splitPoint, hasConditions ? '满足' : '待配置', {
        arrow: false,
        labelX: splitPoint.x + 12,
        labelY: renderedRoot.exit.y + 18,
      }),
    );
    out.junctions.push(splitPoint);

    children.forEach((child) => {
      const childPos = positionsForEdge(nodes, child.id);
      if (!childPos) return;
      const target = topPointOfRealNode(child, childPos);
      out.edges.push(
        makeIntegratedEdge(splitPoint, target, '', {
          points: [splitPoint, { x: target.x, y: splitPoint.y }, target],
        }),
      );
    });
  } else {
    const emptyNode: IntegratedNode = {
      id: `${judge.id}__empty_next`,
      judgeId: judge.id,
      conditionId: '',
      kind: 'empty-next',
      typeLabel: '后续流程',
      title: '暂无后续指令/判读',
      subtitle: '可点击判读节点下方 + 新增指令配置',
      x: centerX - 118,
      y: rootTop + metrics.rootLayout.height + 54,
      w: 236,
      h: 58,
      focus: false,
    };
    out.nodes.push(emptyNode);
    out.edges.push(makeIntegratedEdge(renderedRoot.exit, pointTop(emptyNode)));
  }

  return out;
}

/*
 * 边缘连线需要目标节点坐标；布局完成后由 buildIntegratedJudgeFlows 注入，
 * 用模块级缓存避免层层传参（每次布局刷新前由 setLayoutPositions 重置）。
 */
let currentPositions = new Map<string, NodePosition>();

export function setLayoutPositions(positions: Map<string, NodePosition>): void {
  currentPositions = positions;
}

function positionsForEdge(_nodes: FlowNode[], nodeId: string): NodePosition | null {
  return currentPositions.get(nodeId) || null;
}

export function buildIntegratedJudgeFlows(
  nodes: FlowNode[],
  positions: Map<string, NodePosition>,
): IntegratedJudgeFlow {
  setLayoutPositions(positions);
  const output: IntegratedJudgeFlow = { nodes: [], edges: [], frames: [], junctions: [] };
  nodes
    .filter((node): node is JudgeFlowNode => node.type === 'judge')
    .forEach((judge) => {
      const pos = positions.get(judge.id);
      if (!pos) return;
      const flow = buildIntegratedJudgeFlow(judge, pos, nodes);
      output.nodes.push(...flow.nodes);
      output.edges.push(...flow.edges);
      output.frames.push(...flow.frames);
      output.junctions.push(...flow.junctions);
    });
  return output;
}

/* ------------------------------------------------------------------ *
 * 竖向自动布局
 * ------------------------------------------------------------------ */

export const FLOW_LAYOUT = {
  nodeWidth: 220,
  commandWidth: 360,
  branchGapX: 120,
  faultToChildGapY: 78,
  commandToChildGapY: 78,
  judgeFlowBottomGapY: 84,
  canvasPadding: 280,
};

function estimateOwnFlowWidth(node: FlowNode): number {
  if (node.type === 'judge') {
    return Math.max(nodeVisualWidth(node), estimateIntegratedJudgeFlowWidth(node));
  }
  return nodeVisualWidth(node);
}

function estimateFlowSubtreeWidth(node: FlowNode, nodes: FlowNode[], cache: Map<string, number>): number {
  const cached = cache.get(node.id);
  if (cached !== undefined) return cached;

  const ownWidth = estimateOwnFlowWidth(node);
  const children = getFlowChildren(nodes, node.id);
  if (!children.length) {
    cache.set(node.id, ownWidth);
    return ownWidth;
  }

  const childWidths = children.map((child) => estimateFlowSubtreeWidth(child, nodes, cache));
  const childrenWidth =
    childWidths.reduce((sum, width) => sum + width, 0) +
    FLOW_LAYOUT.branchGapX * Math.max(0, childWidths.length - 1);
  const width = Math.max(ownWidth, childrenWidth);
  cache.set(node.id, width);
  return width;
}

function childStartY(node: FlowNode, positions: Map<string, NodePosition>): number {
  const pos = positions.get(node.id);
  const y = pos ? pos.y : 0;
  if (node.type === 'fault') return y + nodeVisualHeight(node) + FLOW_LAYOUT.faultToChildGapY;
  if (node.type === 'judge') {
    return y + estimateIntegratedJudgeFlowHeight(node) + FLOW_LAYOUT.judgeFlowBottomGapY;
  }
  return y + nodeVisualHeight(node) + FLOW_LAYOUT.commandToChildGapY;
}

function layoutFlowSubtree(
  node: FlowNode,
  centerX: number,
  topY: number,
  nodes: FlowNode[],
  positions: Map<string, NodePosition>,
  widthCache: Map<string, number>,
): void {
  positions.set(node.id, { x: centerX - nodeVisualWidth(node) / 2, y: topY });

  const children = getFlowChildren(nodes, node.id);
  if (!children.length) return;

  const nextY = childStartY(node, positions);
  const childWidths = children.map((child) => estimateFlowSubtreeWidth(child, nodes, widthCache));

  if (children.length === 1) {
    layoutFlowSubtree(children[0], centerX, nextY, nodes, positions, widthCache);
    return;
  }

  const totalWidth =
    childWidths.reduce((sum, width) => sum + width, 0) +
    FLOW_LAYOUT.branchGapX * (children.length - 1);
  let cursor = centerX - totalWidth / 2;

  children.forEach((child, index) => {
    const branchCenter = cursor + childWidths[index] / 2;
    layoutFlowSubtree(child, branchCenter, nextY, nodes, positions, widthCache);
    cursor += childWidths[index] + FLOW_LAYOUT.branchGapX;
  });
}

export interface FlowLayoutResult {
  positions: Map<string, NodePosition>;
  world: { width: number; height: number };
}

/**
 * 竖向自动布局。
 *
 * @param usableWidth 画布可用宽度（不含属性面板遮挡）。为 0 时退化为参考产物的固定基线：
 *   中心 = max(760, 80 + 总宽/2)。当可见宽度不足时（本项目带侧边栏），
 *   自动把流程居中到可见区域内，避免被属性面板遮挡。
 */
export function autoLayout(nodes: FlowNode[], usableWidth = 0): FlowLayoutResult {
  const positions = new Map<string, NodePosition>();
  const fault = nodes.find((n) => n.type === 'fault');
  if (!fault) return { positions, world: { width: 3000, height: 2200 } };

  const branches = getFlowChildren(nodes, fault.id);
  const widthCache = new Map<string, number>();
  const branchWidths = branches.map((branch) =>
    estimateFlowSubtreeWidth(branch, nodes, widthCache),
  );
  const totalWidth =
    branchWidths.reduce((sum, width) => sum + width, 0) +
    FLOW_LAYOUT.branchGapX * Math.max(0, branchWidths.length - 1);
  const minCenterX = 80 + totalWidth / 2;
  const centerX =
    usableWidth > 0
      ? Math.max(minCenterX, Math.min(760, usableWidth / 2))
      : Math.max(760, minCenterX);

  positions.set(fault.id, { x: centerX - nodeVisualWidth(fault) / 2, y: 50 });

  if (branches.length === 1) {
    layoutFlowSubtree(
      branches[0],
      centerX,
      childStartY(fault, positions),
      nodes,
      positions,
      widthCache,
    );
  } else if (branches.length > 1) {
    let cursor = centerX - totalWidth / 2;
    branches.forEach((branch, index) => {
      const branchCenter = cursor + branchWidths[index] / 2;
      layoutFlowSubtree(
        branch,
        branchCenter,
        childStartY(fault, positions),
        nodes,
        positions,
        widthCache,
      );
      cursor += branchWidths[index] + FLOW_LAYOUT.branchGapX;
    });
  }

  // 世界尺寸自适应
  let maxX = 0;
  let maxY = 0;
  nodes.forEach((node) => {
    const pos = positions.get(node.id);
    if (!pos) return;
    let left = pos.x;
    let right = pos.x + nodeVisualWidth(node);
    let bottom = pos.y + nodeVisualHeight(node);

    if (node.type === 'judge') {
      const width = estimateIntegratedJudgeFlowWidth(node);
      const center = realNodeCenterX(node, pos);
      left = Math.min(left, center - width / 2);
      right = Math.max(right, center + width / 2);
      bottom = Math.max(
        bottom,
        pos.y + estimateIntegratedJudgeFlowHeight(node) + FLOW_LAYOUT.judgeFlowBottomGapY,
      );
    }

    maxX = Math.max(maxX, right);
    maxY = Math.max(maxY, bottom);
  });

  return {
    positions,
    world: {
      width: Math.max(3000, Math.ceil(maxX + FLOW_LAYOUT.canvasPadding)),
      height: Math.max(2200, Math.ceil(maxY + FLOW_LAYOUT.canvasPadding)),
    },
  };
}
