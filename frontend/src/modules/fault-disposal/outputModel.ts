/**
 * 故障处置配置 - 输出模型（outputModel.ts）
 *
 * 从 OutputPreview.tsx 抽出的纯逻辑（不含 React / DOM 依赖）：
 *   - 故障基础信息展示视图 FaultInfoView / toFaultInfoView；
 *   - YAML 配置对象（buildYamlConfigObject）与 YAML 文本（buildYamlText）；
 *   - Markdown 文本（buildMarkdown）；
 *   - 故障预案卡表格行（collectFaultTableFlowRows 等）。
 *
 * 抽出的目的：OutputPreview（实时预览）与编辑器保存（物化 yaml_text 落库）
 * 共用同一套生成逻辑，避免「预览一份、落库另一份」的双源漂移。
 *
 * 与后端表的对应关系（migrations/015_fault_disposal_init.sql）：
 *   - buildYamlConfigObject 对应 fault_disposal_revision.flow_tree_json 的对外投影；
 *   - buildYamlText         对应 fault_disposal_revision.yaml_text（仅发布版本物化）；
 *   - buildMarkdown         对应 fault_disposal_revision.markdown_text。
 */

import type {
  CommandFlowNode,
  ConditionNode,
  FaultInfo,
  FlowNode,
  JudgeFlowNode,
} from './types';
import {
  collectConditionSignals,
  conditionQuestion,
  countConditionLeaves,
  ensureConditionConfig,
  getConditionChineseDescription,
  getConditionExpression,
  getConditionFullChineseDescription,
  splitCommandDisplayName,
} from './conditionModel';
import {
  FAULT_ROOT_ID,
  commandHasTelemetryMonitor,
  getChildren,
  isCommandNode,
  isJudgeNode,
  judgeDesc,
} from './flowModel';

/* ------------------------------------------------------------------ *
 * 故障基础信息视图（等价 HTML getFaultInfo）
 * ------------------------------------------------------------------ */

export interface FaultInfoView {
  faultType: string;
  faultNo: string;
  faultName: string;
  /** 目标卫星业务编码，对应 b_satellite.satellite_code；未绑定时为空串。 */
  satelliteCode: string;
  faultLevel: string;
  subsystem: string;
  relatedSubsystem: string;
  handling: string;
  usedBefore: string;
  period: string;
  procedure: string;
  handlingRequirements: string;
  riskAnalysis: string;
}

/** FaultInfo（编辑态原始模型）→ FaultInfoView（展示 / 输出态）。 */
export function toFaultInfoView(fault: FaultInfo): FaultInfoView {
  return {
    faultType: fault.faultType === 'E' ? '紧急处置故障（E）' : '一般处置故障（G）',
    faultNo: fault.faultNo,
    faultName: fault.faultName.trim() || '未命名故障',
    satelliteCode: String(fault.satelliteCode || '').trim(),
    faultLevel: fault.faultLevel || '未配置',
    subsystem: fault.subSystem || '未配置',
    relatedSubsystem: fault.relatedSubSystem.trim() || '未配置',
    handling: fault.handlingMethod || '未配置',
    usedBefore: fault.usedBefore || '未知',
    period: fault.occurPhase || '未配置',
    procedure: fault.handlingProcedure || '未配置',
    handlingRequirements: fault.handlingRequirements.trim() || '未配置',
    riskAnalysis: fault.riskAnalysis.trim() || '未配置',
  };
}

/* ------------------------------------------------------------------ *
 * YAML
 * ------------------------------------------------------------------ */

function conditionNodeToConfig(node: ConditionNode | null): Record<string, unknown> {
  if (!node) return { type: 'group', logic: 'AND', children: [] };

  if (node.type === 'condition') {
    const result: Record<string, unknown> = {
      type: 'condition',
      signal_code: String(node.signalCode || ''),
      signal_path: String(node.signalPath || node.signalCode || ''),
      operator: String(node.operator || 'eq'),
    };
    if (node.operator === 'between' || node.operator === 'notBetween') {
      result.min = String(node.min ?? '');
      result.max = String(node.max ?? '');
    } else if (['gt', 'gte', 'lt', 'lte', 'eq'].includes(node.operator)) {
      result.value = String(node.value ?? '');
    }
    return result;
  }

  return {
    type: 'group',
    logic: node.logic === 'OR' ? 'OR' : 'AND',
    children: (node.children || []).map(conditionNodeToConfig),
  };
}

function flowNodeToConfig(node: FlowNode, nodes: FlowNode[]): Record<string, unknown> | null {
  const children = getChildren(nodes, node.id)
    .map((child) => flowNodeToConfig(child, nodes))
    .filter(Boolean);

  if (node.type === 'judge') {
    const config = ensureConditionConfig(node.conditionConfig);
    return {
      id: node.id,
      type: 'judge',
      description: judgeDesc(node),
      condition_configured: countConditionLeaves(config.tree) > 0,
      condition: conditionNodeToConfig(config.tree),
      on_satisfied: children,
    };
  }

  if (node.type === 'command') {
    const parsed = splitCommandDisplayName(node.commandName);
    const monitorConfig = ensureConditionConfig(node.monitorConditionConfig);
    return {
      id: node.id,
      type: 'command',
      // 指令组输出**编码**（b_instruction_group.ins_group_code，库内唯一，供程序化匹配）；
      // 组名另置 command_group_name，仅供人阅读，不参与匹配。
      command_group: String(node.commandGroup || ''),
      command_group_name: String(node.commandGroupName || ''),
      command_code: String(node.commandCode || parsed.code || ''),
      command_name: String(parsed.name || node.commandName || ''),
      command_parameters: String(node.commandParams || ''),
      remarks: String(node.commandRemarks || ''),
      telemetry_monitor_configured: countConditionLeaves(monitorConfig.tree) > 0,
      telemetry_monitor: conditionNodeToConfig(monitorConfig.tree),
      on_satisfied: children,
    };
  }

  return null;
}

export function buildYamlConfigObject(
  info: FaultInfoView,
  nodes: FlowNode[],
): Record<string, unknown> {
  return {
    schema_version: '1.0',
    config_type: 'satellite_fault_disposal_flow',
    fault: {
      fault_type: info.faultType,
      fault_no: info.faultNo,
      fault_name: info.faultName,
      satellite_code: info.satelliteCode,
      fault_level: info.faultLevel,
      responsibility_subsystem: info.subsystem,
      related_subsystem: info.relatedSubsystem,
      handling_method: info.handling,
      used_before: info.usedBefore,
      occurrence_period: info.period,
      procedure: info.procedure,
      handling_requirements: info.handlingRequirements,
      risk_analysis: info.riskAnalysis,
    },
    flow: getChildren(nodes, FAULT_ROOT_ID)
      .filter((n) => n.type === 'judge')
      .map((n) => flowNodeToConfig(n, nodes))
      .filter(Boolean),
  };
}

function yamlScalar(value: unknown): string {
  if (value === null || value === undefined) return 'null';
  if (typeof value === 'boolean') return value ? 'true' : 'false';
  if (typeof value === 'number' && Number.isFinite(value)) return String(value);
  return JSON.stringify(String(value));
}

function yamlKey(value: string): string {
  const key = String(value);
  return /^[A-Za-z_][A-Za-z0-9_-]*$/.test(key) ? key : JSON.stringify(key);
}

export function yamlLines(value: unknown, indent = 0): string[] {
  const space = ' '.repeat(indent);

  if (Array.isArray(value)) {
    if (!value.length) return [`${space}[]`];
    const lines: string[] = [];
    value.forEach((item) => {
      if (item && typeof item === 'object') {
        lines.push(`${space}-`);
        lines.push(...yamlLines(item, indent + 2));
      } else {
        lines.push(`${space}- ${yamlScalar(item)}`);
      }
    });
    return lines;
  }

  if (value && typeof value === 'object') {
    const entries = Object.entries(value as Record<string, unknown>);
    if (!entries.length) return [`${space}{}`];
    const lines: string[] = [];
    entries.forEach(([key, child]) => {
      if (Array.isArray(child)) {
        if (!child.length) {
          lines.push(`${space}${yamlKey(key)}: []`);
        } else {
          lines.push(`${space}${yamlKey(key)}:`);
          lines.push(...yamlLines(child, indent + 2));
        }
        return;
      }
      if (child && typeof child === 'object') {
        if (!Object.keys(child).length) {
          lines.push(`${space}${yamlKey(key)}: {}`);
        } else {
          lines.push(`${space}${yamlKey(key)}:`);
          lines.push(...yamlLines(child, indent + 2));
        }
        return;
      }
      lines.push(`${space}${yamlKey(key)}: ${yamlScalar(child)}`);
    });
    return lines;
  }

  return [`${space}${yamlScalar(value)}`];
}

/** 完整 YAML 文本（含结尾换行），与预览区展示内容完全一致。 */
export function buildYamlText(info: FaultInfoView, nodes: FlowNode[]): string {
  return yamlLines(buildYamlConfigObject(info, nodes)).join('\n') + '\n';
}

/* ------------------------------------------------------------------ *
 * Markdown
 * ------------------------------------------------------------------ */

function appendConditionMarkdown(lines: string[], node: ConditionNode, depth: number): void {
  const prefix = '  '.repeat(depth);
  if (node.type === 'condition') {
    lines.push(`${prefix}- ${conditionQuestion(node)}`);
    lines.push(`${prefix}  - 参数路径：${node.signalPath || node.signalCode}`);
    return;
  }
  lines.push(`${prefix}- ${node.logic === 'AND' ? '且 AND' : '或 OR'} 条件组`);
  node.children.forEach((child) => appendConditionMarkdown(lines, child, depth + 1));
}

function appendJudgeMarkdown(
  lines: string[],
  judge: JudgeFlowNode,
  depth: number,
  nodes: FlowNode[],
): void {
  const prefix = '  '.repeat(depth);
  const config = ensureConditionConfig(judge.conditionConfig);
  lines.push(`${prefix}- 判读分支：${judgeDesc(judge)}`);
  lines.push(`${prefix}  - 判读表达式：${getConditionExpression(config)}`);
  lines.push(
    `${prefix}  - 参与参数：${collectConditionSignals(config.tree).join('、') || '暂无'}`,
  );
  lines.push(`${prefix}  - 条件明细：`);
  appendConditionMarkdown(lines, config.tree, depth + 2);
  const nextList = getChildren(nodes, judge.id);
  if (nextList.length) {
    nextList.forEach((next) => appendFlowMarkdown(lines, next, depth + 1, nodes));
  } else {
    lines.push('');
  }
}

function appendCommandMarkdown(
  lines: string[],
  cmd: CommandFlowNode,
  depth: number,
  nodes: FlowNode[],
): void {
  const prefix = '  '.repeat(depth);
  const config = ensureConditionConfig(cmd.monitorConditionConfig);
  lines.push(
    `${prefix}- 指令配置 ${depth + 1}：${cmd.commandGroupName || cmd.commandGroup}/${cmd.commandName}`,
  );
  lines.push(`${prefix}  - 遥测监视描述：${getConditionChineseDescription(config)}`);
  lines.push(`${prefix}  - 遥测监视表达式：${getConditionExpression(config)}`);
  lines.push(
    `${prefix}  - 参与监视参数：${collectConditionSignals(config.tree).join('、') || '暂无'}`,
  );
  lines.push(`${prefix}  - 遥测监视条件明细：`);
  appendConditionMarkdown(lines, config.tree, depth + 2);
  const nextList = getChildren(nodes, cmd.id);
  if (nextList.length) {
    nextList.forEach((next) => appendFlowMarkdown(lines, next, depth + 1, nodes));
  } else {
    lines.push('');
  }
}

function appendFlowMarkdown(lines: string[], node: FlowNode, depth: number, nodes: FlowNode[]): void {
  if (node.type === 'command') {
    appendCommandMarkdown(lines, node, depth, nodes);
    return;
  }
  if (node.type === 'judge') {
    appendJudgeMarkdown(lines, node, depth, nodes);
  }
}

export function buildMarkdown(info: FaultInfoView, nodes: FlowNode[]): string {
  const lines: string[] = [];
  lines.push(`# 故障处置流程：${info.faultName}`);
  lines.push('');
  lines.push('## 一、故障基础信息');
  lines.push('');
  lines.push('| 字段 | 内容 |');
  lines.push('| --- | --- |');
  lines.push(`| 故障类型 | ${info.faultType} |`);
  lines.push(`| 故障编号 | ${info.faultNo} |`);
  lines.push(`| 故障名称 | ${info.faultName} |`);
  lines.push(`| 目标卫星 | ${info.satelliteCode || '未绑定'} |`);
  lines.push(`| 故障等级 | ${info.faultLevel} |`);
  lines.push(`| 责任分系统 | ${info.subsystem} |`);
  lines.push(`| 相关分系统 | ${info.relatedSubsystem} |`);
  lines.push(`| 处理方式 | ${info.handling} |`);
  lines.push(`| 是否发生使用过 | ${info.usedBefore} |`);
  lines.push(`| 发生时段 | ${info.period} |`);
  lines.push(`| 处理程序 | ${info.procedure} |`);
  lines.push(`| 处理要求与注意事项 | ${info.handlingRequirements} |`);
  lines.push(`| 风险分析说明 | ${info.riskAnalysis} |`);
  lines.push('');
  lines.push('## 二、故障处置流程配置');
  lines.push('');
  lines.push(`### 故障节点：${info.faultName}（${info.faultNo}）`);
  lines.push('');
  lines.push('> 流程规则：故障 → 判读分支 → 指令配置。');
  lines.push('');

  const judges = getChildren(nodes, FAULT_ROOT_ID).filter((n) => n.type === 'judge') as JudgeFlowNode[];
  if (!judges.length) {
    lines.push('- 暂无判读分支。');
  } else {
    judges.forEach((judge, idx) => {
      lines.push(`#### 判读分支 ${idx + 1}`);
      lines.push('');
      const config = ensureConditionConfig(judge.conditionConfig);
      lines.push(`- 判读描述：${judgeDesc(judge)}`);
      lines.push(`- 判读表达式：${getConditionExpression(config)}`);
      lines.push(
        `- 参与参数：${collectConditionSignals(config.tree).join('、') || '暂无'}`,
      );
      lines.push('- 条件明细：');
      appendConditionMarkdown(lines, config.tree, 1);
      lines.push('');
      const child = getChildren(nodes, judge.id)[0];
      if (child) {
        appendFlowMarkdown(lines, child, 0, nodes);
      } else {
        lines.push('- 后续流程：暂无');
        lines.push('');
      }
    });
  }

  return lines.join('\n');
}

/* ------------------------------------------------------------------ *
 * 故障预案卡表格
 * ------------------------------------------------------------------ */

export interface TableRow {
  type: 'judge' | 'command';
  text?: string;
  code?: string;
  name?: string;
  params?: string;
  telemetry?: string;
  remarks?: string;
  depth: number;
}

export function topLevelJudgeDescriptions(nodes: FlowNode[]): string[] {
  return getChildren(nodes, FAULT_ROOT_ID)
    .filter((n) => n.type === 'judge')
    .map((n) => judgeDesc(n as JudgeFlowNode))
    .filter(Boolean);
}

export function collectCommandNodesInFlowOrder(nodes: FlowNode[]): CommandFlowNode[] {
  const commandsInOrder: CommandFlowNode[] = [];
  const visited = new Set<string>();

  const walk = (parentId: string) => {
    getChildren(nodes, parentId).forEach((node) => {
      if (visited.has(node.id)) return;
      visited.add(node.id);
      if (node.type === 'command') commandsInOrder.push(node);
      walk(node.id);
    });
  };

  walk(FAULT_ROOT_ID);
  return commandsInOrder;
}

export function buildProcedurePreviewText(info: FaultInfoView, nodes: FlowNode[]): string {
  const commandNames = collectCommandNodesInFlowOrder(nodes).map(
    (command) => splitCommandDisplayName(command.commandName).name,
  );
  const sequence = commandNames.length
    ? `；流程指令：${commandNames.join(' → ')}`
    : '；尚未配置处置指令';
  return `${info.procedure}${sequence}`;
}

export function collectFaultTableFlowRows(nodes: FlowNode[]): TableRow[] {
  const rows: TableRow[] = [];
  const visited = new Set<string>();
  const topJudges = getChildren(nodes, FAULT_ROOT_ID).filter((n) => n.type === 'judge');

  const walk = (parentId: string, depth = 0) => {
    const children = getChildren(nodes, parentId);

    children.forEach((node, index) => {
      if (visited.has(node.id)) return;
      visited.add(node.id);

      if (isJudgeNode(node)) {
        const isTopJudge = parentId === FAULT_ROOT_ID;
        if (!isTopJudge || topJudges.length > 1) {
          rows.push({
            type: 'judge',
            text: isTopJudge
              ? `判读分支 ${index + 1}：${judgeDesc(node)}`
              : judgeDesc(node),
            depth,
          });
        }
        walk(node.id, depth + 1);
        return;
      }

      if (!isCommandNode(node)) return;

      const parsed = splitCommandDisplayName(node.commandName);
      rows.push({
        type: 'command',
        code: node.commandCode || parsed.code || '—',
        name: parsed.name,
        params: node.commandParams || '—',
        telemetry: commandHasTelemetryMonitor(node)
          ? getConditionFullChineseDescription(ensureConditionConfig(node.monitorConditionConfig))
          : '未配置遥测监视',
        remarks: node.commandRemarks || '—',
        depth,
      });

      walk(node.id, depth + 1);
    });
  };

  walk(FAULT_ROOT_ID, 0);
  return rows;
}

/* ------------------------------------------------------------------ *
 * 流程规模统计（列表页展示用）
 * ------------------------------------------------------------------ */

/** 统计流程中的判读分支数与指令数，对应列表页「判读/指令」列。 */
export function countFlowNodes(nodes: FlowNode[]): { judgeCount: number; commandCount: number } {
  let judgeCount = 0;
  let commandCount = 0;
  nodes.forEach((node) => {
    if (node.type === 'judge') judgeCount += 1;
    else if (node.type === 'command') commandCount += 1;
  });
  return { judgeCount, commandCount };
}
