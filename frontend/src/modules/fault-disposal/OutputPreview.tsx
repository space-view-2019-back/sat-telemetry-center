/**
 * 底部三预览（OutputPreview.tsx）
 *
 * 逐函数移植参考产物的 YAML / Markdown / 故障预案卡表格预览与复制下载行为，
 * 全部由中央流程模型实时生成。
 */

import React, { useCallback, useMemo } from 'react';
import { message } from 'antd';
import type {
  CommandFlowNode,
  ConditionNode,
  FlowNode,
  JudgeFlowNode,
  OutputMode,
} from './types';
import {
  collectConditionSignals,
  conditionQuestion,
  ensureConditionConfig,
  getConditionExpression,
  getConditionChineseDescription,
  getConditionFullChineseDescription,
  countConditionLeaves,
  splitCommandDisplayName,
} from './conditionModel';
import {
  commandHasTelemetryMonitor,
  getChildren,
  isCommandNode,
  isJudgeNode,
  judgeDesc,
} from './flowModel';
import { useFaultDisposal, FAULT_ROOT_ID } from './FaultDisposalContext';

/* ------------------------------------------------------------------ *
 * 故障基础信息视图（等价 HTML getFaultInfo）
 * ------------------------------------------------------------------ */

interface FaultInfoView {
  faultType: string;
  faultNo: string;
  faultName: string;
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

function useFaultInfoView(): FaultInfoView {
  const { fault } = useFaultDisposal();
  return useMemo(
    () => ({
      faultType: fault.faultType === 'E' ? '紧急处置故障（E）' : '一般处置故障（G）',
      faultNo: fault.faultNo,
      faultName: fault.faultName.trim() || '未命名故障',
      faultLevel: fault.faultLevel || '未配置',
      subsystem: fault.subSystem || '未配置',
      relatedSubsystem: fault.relatedSubSystem.trim() || '未配置',
      handling: fault.handlingMethod || '未配置',
      usedBefore: fault.usedBefore || '未知',
      period: fault.occurPhase || '未配置',
      procedure: fault.handlingProcedure || '未配置',
      handlingRequirements: fault.handlingRequirements.trim() || '未配置',
      riskAnalysis: fault.riskAnalysis.trim() || '未配置',
    }),
    [fault],
  );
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
      command_group: String(node.commandGroup || ''),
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

function buildYamlConfigObject(info: FaultInfoView, nodes: FlowNode[]): Record<string, unknown> {
  return {
    schema_version: '1.0',
    config_type: 'satellite_fault_disposal_flow',
    fault: {
      fault_type: info.faultType,
      fault_no: info.faultNo,
      fault_name: info.faultName,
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

function yamlLines(value: unknown, indent = 0): string[] {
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

function appendFlowMarkdown(lines: string[], node: FlowNode, depth: number, nodes: FlowNode[]): void {
  if (node.type === 'command') {
    appendCommandMarkdown(lines, node, depth, nodes);
    return;
  }
  if (node.type === 'judge') {
    appendJudgeMarkdown(lines, node, depth, nodes);
  }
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
  lines.push(`${prefix}- 指令配置 ${depth + 1}：${cmd.commandGroup}/${cmd.commandName}`);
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

function buildMarkdown(info: FaultInfoView, nodes: FlowNode[]): string {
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

interface TableRow {
  type: 'judge' | 'command';
  text?: string;
  code?: string;
  name?: string;
  params?: string;
  telemetry?: string;
  remarks?: string;
  depth: number;
}

function topLevelJudgeDescriptions(nodes: FlowNode[]): string[] {
  return getChildren(nodes, FAULT_ROOT_ID)
    .filter((n) => n.type === 'judge')
    .map((n) => judgeDesc(n as JudgeFlowNode))
    .filter(Boolean);
}

function collectCommandNodesInFlowOrder(nodes: FlowNode[]): CommandFlowNode[] {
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

function buildProcedurePreviewText(info: FaultInfoView, nodes: FlowNode[]): string {
  const commandNames = collectCommandNodesInFlowOrder(nodes).map(
    (command) => splitCommandDisplayName(command.commandName).name,
  );
  const sequence = commandNames.length
    ? `；流程指令：${commandNames.join(' → ')}`
    : '；尚未配置处置指令';
  return `${info.procedure}${sequence}`;
}

function collectFaultTableFlowRows(nodes: FlowNode[]): TableRow[] {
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

function faultTableText(value: unknown): React.ReactNode {
  const text = String(value ?? '').trim() || '—';
  const parts = text.split('\n');
  return parts.map((line, i) => (
    <React.Fragment key={i}>
      {i > 0 && <br />}
      {line}
    </React.Fragment>
  ));
}

interface TableInfo extends FaultInfoView {
  determinationText: string;
  procedureText: string;
}

const FaultCardPreview: React.FC<{ info: TableInfo; rows: TableRow[] }> = ({ info, rows }) => {
  const sectionRowspan = 1 + Math.max(1, rows.length);

  return (
    <>
      <div className="fault-card-sheet">
        <h2 className="fault-card-heading">
          故障编号 {faultTableText(info.faultNo)}：{faultTableText(info.faultName)}
        </h2>
        <div className="fault-card-subheading">故障预案卡</div>

        <table className="fault-card-table" aria-label="故障预案卡表格预览">
          <colgroup>
            <col style={{ width: '16%' }} />
            <col style={{ width: '14%' }} />
            <col style={{ width: '19%' }} />
            <col style={{ width: '16%' }} />
            <col style={{ width: '24%' }} />
            <col style={{ width: '11%' }} />
          </colgroup>
          <tbody>
            <tr>
              <th>故障编号</th>
              <td colSpan={2}>{faultTableText(info.faultNo)}</td>
              <th>故障名称</th>
              <td colSpan={2}>{faultTableText(info.faultName)}</td>
            </tr>
            <tr>
              <th>责任分系统</th>
              <td colSpan={2}>{faultTableText(info.subsystem)}</td>
              <th>故障等级</th>
              <td colSpan={2} className="center">
                {faultTableText(info.faultLevel)}
              </td>
            </tr>
            <tr>
              <th>相关分系统</th>
              <td colSpan={2}>{faultTableText(info.relatedSubsystem)}</td>
              <th>是否发生使用过</th>
              <td colSpan={2} className="center">
                {faultTableText(info.usedBefore)}
              </td>
            </tr>
            <tr>
              <th>处理方式</th>
              <td colSpan={2}>{faultTableText(info.handling)}</td>
              <th>发生时段</th>
              <td colSpan={2}>{faultTableText(info.period)}</td>
            </tr>
            <tr>
              <th>故障判定</th>
              <td colSpan={5}>{faultTableText(info.determinationText)}</td>
            </tr>
            <tr>
              <th>处理程序</th>
              <td colSpan={5}>{faultTableText(info.procedureText)}</td>
            </tr>
            <tr>
              <th className="section-label" rowSpan={sectionRowspan}>
                遥控指令和遥测参数变化
              </th>
              <th>指令代号</th>
              <th>指令名称</th>
              <th>指令参数</th>
              <th>遥测判断</th>
              <th>备注</th>
            </tr>
            {rows.length ? (
              rows.map((row, index) =>
                row.type === 'judge' ? (
                  <tr className="flow-judge-row" key={`row-${index}`}>
                    <td colSpan={5}>{faultTableText(row.text)}</td>
                  </tr>
                ) : (
                  <tr key={`row-${index}`}>
                    <td className="command-code">{faultTableText(row.code)}</td>
                    <td className="center">{faultTableText(row.name)}</td>
                    <td className="center">{faultTableText(row.params)}</td>
                    <td className="telemetry-cell">{faultTableText(row.telemetry)}</td>
                    <td>{faultTableText(row.remarks)}</td>
                  </tr>
                ),
              )
            ) : (
              <tr className="empty-flow-row">
                <td colSpan={5}>暂无指令配置</td>
              </tr>
            )}
            <tr>
              <th>处理要求与注意事项</th>
              <td colSpan={5}>{faultTableText(info.handlingRequirements)}</td>
            </tr>
            <tr>
              <th>风险分析说明</th>
              <td colSpan={5}>{faultTableText(info.riskAnalysis)}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <div className="fault-table-tip">表格内容会随左侧故障信息、判读条件和指令配置实时更新。</div>
    </>
  );
};

/* ------------------------------------------------------------------ *
 * 复制 / 下载
 * ------------------------------------------------------------------ */

async function copyText(text: string, label: string): Promise<void> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
    } else {
      const ta = document.createElement('textarea');
      ta.value = text;
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      ta.remove();
    }
    message.success(`${label} 已复制`);
  } catch {
    message.error('复制失败，请手动复制');
  }
}

function downloadText(text: string, filename: string, mime: string, label: string): void {
  const blob = new Blob([text], { type: `${mime};charset=utf-8` });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
  message.success(`${label} 已下载`);
}

/* ------------------------------------------------------------------ *
 * 组件
 * ------------------------------------------------------------------ */

const TABS: { key: OutputMode; label: string; id: string }[] = [
  { key: 'markdown', label: 'Markdown', id: 'btnModeMarkdown' },
  { key: 'yaml', label: 'YAML 配置', id: 'btnModeYaml' },
  { key: 'table', label: '故障表格预览', id: 'btnModeTable' },
];

const OutputPreview: React.FC = () => {
  const { nodes, outputMode, setOutputMode } = useFaultDisposal();
  const info = useFaultInfoView();

  const markdown = useMemo(() => buildMarkdown(info, nodes), [info, nodes]);
  const yaml = useMemo(
    () => yamlLines(buildYamlConfigObject(info, nodes)).join('\n') + '\n',
    [info, nodes],
  );
  const flowRows = useMemo(() => collectFaultTableFlowRows(nodes), [nodes]);
  const judgement = useMemo(
    () => topLevelJudgeDescriptions(nodes).join('；') || '未配置故障判定条件',
    [nodes],
  );

  const tableInfo = useMemo<FaultInfoView & { determinationText: string; procedureText: string }>(
    () => ({
      ...info,
      determinationText: judgement,
      procedureText: buildProcedurePreviewText(info, nodes),
    }),
    [info, judgement, nodes],
  );

  const safeName = `${info.faultNo}_${info.faultName}`.replace(/[\\/:*?"<>|]+/g, '_');

  const handleCopy = useCallback(() => {
    if (outputMode === 'yaml') void copyText(yaml, 'YAML');
    else if (outputMode === 'markdown') void copyText(markdown, 'Markdown');
    else void copyText(flowRows.map((r) => r.text || `${r.code} ${r.name}`).join('\n'), '表格文本');
  }, [outputMode, yaml, markdown, flowRows]);

  const handleDownload = useCallback(() => {
    if (outputMode === 'yaml') {
      downloadText(yaml, `${safeName}_故障处置流程.yaml`, 'application/yaml', 'YAML');
    } else if (outputMode === 'markdown') {
      downloadText(markdown, `${safeName}_故障处置流程.md`, 'text/markdown', 'Markdown');
    } else {
      downloadText(
        flowRows
          .map((r) =>
            r.type === 'judge'
              ? `[判读] ${r.text}`
              : `[指令] ${r.code}\t${r.name}\t${r.params}\t${r.telemetry}\t${r.remarks}`,
          )
          .join('\n'),
        `${safeName}_故障处置流程表格.txt`,
        'text/plain',
        '表格',
      );
    }
  }, [outputMode, yaml, markdown, flowRows, safeName]);

  const title =
    outputMode === 'table'
      ? '根据故障信息与处置流程生成的故障预案卡'
      : outputMode === 'yaml'
      ? '根据故障处置流程配置生成的 YAML'
      : '根据故障处置流程图生成的 Markdown';

  return (
    <section className="right-bottom">
      <div className="markdown-header">
        <div className="output-header-left">
          <h3 id="outputPanelTitle">{title}</h3>
          <div className="output-mode-tabs" aria-label="输出预览模式">
            {TABS.map((tab) => (
              <button
                key={tab.key}
                id={tab.id}
                className={`output-mode-btn${outputMode === tab.key ? ' active' : ''}`}
                type="button"
                onClick={() => setOutputMode(tab.key)}
              >
                {tab.label}
              </button>
            ))}
          </div>
        </div>
        <div
          className="markdown-tools"
          id="markdownTools"
          style={{ display: outputMode === 'yaml' ? 'none' : 'flex' }}
        >
          <button className="btn small" id="btnCopyMd" type="button" onClick={handleCopy}>
            {outputMode === 'table' ? '复制表格' : '复制 Markdown'}
          </button>
          <button className="btn small primary" id="btnDownloadMd" type="button" onClick={handleDownload}>
            {outputMode === 'table' ? '下载表格' : '下载 Markdown'}
          </button>
        </div>
        <div
          className="markdown-tools"
          id="yamlTools"
          style={{ display: outputMode === 'yaml' ? 'flex' : 'none' }}
        >
          <button className="btn small" id="btnCopyYaml" type="button" onClick={handleCopy}>
            复制 YAML
          </button>
          <button className="btn small primary" id="btnDownloadYaml" type="button" onClick={handleDownload}>
            下载 YAML
          </button>
        </div>
      </div>

      <div
        id="markdownView"
        className={`output-view markdown-view${outputMode === 'markdown' ? ' active' : ''}`}
      >
        <textarea id="markdownOutput" readOnly spellCheck={false} value={markdown} />
      </div>

      <div id="yamlView" className={`output-view yaml-view${outputMode === 'yaml' ? ' active' : ''}`}>
        <textarea id="yamlOutput" readOnly spellCheck={false} value={yaml} />
      </div>

      <div
        id="tablePreviewView"
        className={`output-view${outputMode === 'table' ? ' active' : ''}`}
      >
        <div id="faultTablePreview" className="fault-table-preview">
          <FaultCardPreview info={tableInfo} rows={flowRows} />
        </div>
      </div>
    </section>
  );
};

export default OutputPreview;
