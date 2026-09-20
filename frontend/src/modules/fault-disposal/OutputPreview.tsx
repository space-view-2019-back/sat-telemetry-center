/**
 * 底部三预览（OutputPreview.tsx）
 *
 * 展示参考产物的 YAML / Markdown / 故障预案卡表格预览与复制下载行为，
 * 全部由中央流程模型实时生成。
 *
 * 生成逻辑已抽取到 outputModel.ts（纯函数，无 React 依赖），以便编辑器保存时
 * 复用同一套实现物化 yaml_text / markdown_text 落库，避免双源漂移。
 */

import React, { useCallback, useMemo } from 'react';
import { message } from 'antd';
import type { OutputMode } from './types';
import {
  buildMarkdown,
  buildProcedurePreviewText,
  buildYamlText,
  collectFaultTableFlowRows,
  toFaultInfoView,
  topLevelJudgeDescriptions,
  type FaultInfoView,
  type TableRow,
} from './outputModel';
import { useFaultDisposal } from './FaultDisposalContext';

/* ------------------------------------------------------------------ *
 * 表格单元格文本（支持换行）
 * ------------------------------------------------------------------ */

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

/* ------------------------------------------------------------------ *
 * 故障预案卡
 * ------------------------------------------------------------------ */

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
  const { nodes, fault, outputMode, setOutputMode } = useFaultDisposal();
  const info = useMemo(() => toFaultInfoView(fault), [fault]);

  const markdown = useMemo(() => buildMarkdown(info, nodes), [info, nodes]);
  const yaml = useMemo(() => buildYamlText(info, nodes), [info, nodes]);
  const flowRows = useMemo(() => collectFaultTableFlowRows(nodes), [nodes]);
  const judgement = useMemo(
    () => topLevelJudgeDescriptions(nodes).join('；') || '未配置故障判定条件',
    [nodes],
  );

  const tableInfo = useMemo<TableInfo>(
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
