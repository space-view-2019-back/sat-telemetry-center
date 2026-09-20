/**
 * 节点属性面板（PropertyPanel.tsx）
 *
 * 移植参考产物的 renderFaultProperties / renderJudgeProperties / renderCommandProperties：
 * 面板浮于画布之上，按选中节点类型渲染故障 / 判读 / 指令三种配置。
 */

import React from 'react';
import type {
  CommandFlowNode,
  ConditionConfig,
  JudgeFlowNode,
  FlowNode,
} from './types';
import {
  COMMAND_GROUPS,
  collectConditionSignalDetails,
  collectConditionSignals,
  createConditionConfig,
  ensureConditionConfig,
  getCommandGroups,
  getConditionExpression,
  splitCommandDisplayName,
} from './conditionModel';
import { buildJudgeDesc, hasCommandChild, judgeDesc, nodeTitle } from './flowModel';
import { useFaultDisposal, FAULT_ROOT_ID } from './FaultDisposalContext';
import ConditionTreeEditor from './ConditionTreeEditor';

/* 让「AI解析导入」等运行时新增分组也能被读取。 */
void COMMAND_GROUPS;

const optionTags = (options: string[], selected?: string) =>
  options.map((opt) => (
    <option key={opt} value={opt} selected={opt === selected}>
      {opt}
    </option>
  ));

const PropertyPanel: React.FC = () => {
  const {
    nodes,
    fault,
    selectedId,
    propertyPanelOpen,
    closePropertyPanel,
    updateNode,
    addJudgeBranch,
    addCommandChild,
    addJudgeAfterCommand,
  } = useFaultDisposal();

  if (!propertyPanelOpen) return null;

  const node: FlowNode | undefined = nodes.find((n) => n.id === selectedId);
  if (!node) {
    return (
      <div className="property-panel" style={{ display: 'block' }}>
        <div className="empty">请选择一个节点进行配置。</div>
      </div>
    );
  }

  const closeBtn = (
    <div className="panel-heading">
      <h3>
        {node.type === 'fault' ? '故障节点' : node.type === 'judge' ? '判读配置' : '指令配置'}
      </h3>
      <button className="icon-btn close-panel" id="closePanel" title="关闭属性配置" onClick={closePropertyPanel}>
        ×
      </button>
    </div>
  );

  /* ---------------- 故障节点 ---------------- */
  if (node.type === 'fault') {
    return (
      <div className="property-panel" style={{ display: 'block' }}>
        {closeBtn}
        <div className="meta">节点名称显示为“名称 + 编号”。故障节点可新增多个判读分支。</div>
        <div className="field">
          <label>节点名称</label>
          <input className="readonly" readOnly value={fault.faultName} />
        </div>
        <div className="field">
          <label>故障编号</label>
          <input className="readonly" readOnly value={fault.faultNo} />
        </div>
        <button className="btn primary" id="propAddJudge" type="button" onClick={addJudgeBranch}>
          新增判读分支
        </button>
      </div>
    );
  }

  /* ---------------- 判读节点 ---------------- */
  if (node.type === 'judge') {
    const judge = node as JudgeFlowNode;
    const config = ensureConditionConfig(judge.conditionConfig);
    const judgeDescValue = judgeDesc(judge);
    const expr = getConditionExpression(config);
    const signals = collectConditionSignals(config.tree);
    const hasChild = hasCommandChild(nodes, judge.id);

    const updateConfig = (next: ConditionConfig) => updateNode(judge.id, { conditionConfig: next } as Partial<FlowNode>);

    return (
      <div className="property-panel judge-condition-wide" style={{ display: 'block' }}>
        {closeBtn}
        <div className="meta">
          判读条件已改为条件树方式：可配置单条件、AND/OR 组合与嵌套条件组；条件判读流程已直接融合到主故障处置流程图中。
        </div>

        <div className="field">
          <label>判读描述</label>
          <textarea
            data-judge-bind="desc"
            placeholder="默认使用条件判读中文描述，可手动编辑"
            value={judgeDescValue}
            onChange={(e) =>
              updateNode(judge.id, { desc: e.target.value, descAuto: false } as Partial<FlowNode>)
            }
          />
          <div className="condition-expr-desc">
            默认值为当前条件配置生成的中文描述；手动编辑后不会被条件变化覆盖。
          </div>
          <div className="condition-btn-line">
            <button
              className="condition-mini-btn"
              type="button"
              data-cond-action="resetJudgeDescAuto"
              onClick={() =>
                updateNode(judge.id, {
                  descAuto: true,
                  desc: buildJudgeDesc(judge),
                } as Partial<FlowNode>)
              }
            >
              恢复中文默认描述
            </button>
          </div>
        </div>

        <div className="judge-condition-section">
          <div className="judge-condition-title">
            <span>条件判读配置</span>
            <span className="badge">AND / OR</span>
          </div>
          <ConditionTreeEditor
            config={config}
            onChange={updateConfig}
            extraButtons={[
              {
                label: '恢复单条件',
                onClick: () =>
                  updateNode(judge.id, {
                    conditionConfig: createConditionConfig(),
                  } as Partial<FlowNode>),
              },
              {
                label: 'OR / AND 示例',
                onClick: () =>
                  updateNode(judge.id, {
                    conditionConfig: createConditionConfig('orAnd'),
                  } as Partial<FlowNode>),
              },
            ]}
          />
        </div>

        <div className="judge-condition-section">
          <div className="judge-condition-title">判读表达式</div>
          <div className="condition-expr-box">{expr}</div>
          <div className="condition-expr-desc">
            参与判读参数：{signals.join('、') || '暂无'}
          </div>
        </div>

        <div className="judge-condition-section">
          <div className="judge-condition-title">条件判读流程</div>
          <div className="condition-expr-desc">
            条件判读流程已融合到主故障处置流程图中：判读节点下方会直接展开条件树，并由条件树结果直接连接后续指令配置。点击主画布中的条件节点可定位并高亮这里的条件卡片。
          </div>
        </div>

        <div className="toolbar-left" style={{ flexWrap: 'wrap' }}>
          <button
            className="btn primary"
            id="propAddCmd"
            type="button"
            onClick={() => addCommandChild(judge.id)}
          >
            {hasChild ? '插入到判读节点之后' : '新增指令配置'}
          </button>
        </div>
      </div>
    );
  }

  /* ---------------- 指令节点 ---------------- */
  const command = node as CommandFlowNode;
  const groups = getCommandGroups();
  const groupNames = Object.keys(groups);
  const commandList = groups[command.commandGroup] || [];
  const config = ensureConditionConfig(command.monitorConditionConfig);
  const expr = getConditionExpression(config);
  const signalDetails = collectConditionSignalDetails(config.tree);
  const hasChild = hasCommandChild(nodes, command.id);
  const parsed = splitCommandDisplayName(command.commandName);

  const updateConfig = (next: ConditionConfig) =>
    updateNode(command.id, { monitorConditionConfig: next } as Partial<FlowNode>);

  return (
    <div className="property-panel judge-condition-wide" style={{ display: 'block' }}>
      {closeBtn}
      <div className="meta">遥测监视采用 AND / OR 条件树；指令代号、参数和备注会同步进入故障表格预览。</div>

      <div className="field-compact">
        <div>
          <label>指令组</label>
          <select
            data-cmd-bind="commandGroup"
            value={command.commandGroup}
            onChange={(e) => {
              const group = e.target.value;
              const first = groups[group]?.[0] || command.commandName;
              updateNode(command.id, {
                commandGroup: group,
                commandName: first,
                commandCode: splitCommandDisplayName(first).code,
              } as Partial<FlowNode>);
            }}
          >
            {optionTags(groupNames, command.commandGroup)}
          </select>
        </div>
        <div>
          <label>指令信息</label>
          <select
            data-cmd-bind="commandName"
            value={command.commandName}
            onChange={(e) => {
              const name = e.target.value;
              updateNode(command.id, {
                commandName: name,
                commandCode: splitCommandDisplayName(name).code,
              } as Partial<FlowNode>);
            }}
          >
            {optionTags(commandList.length ? commandList : [command.commandName], command.commandName)}
          </select>
        </div>
      </div>

      <div className="field-compact">
        <div>
          <label>指令代号</label>
          <input
            data-cmd-bind="commandCode"
            value={command.commandCode ?? ''}
            placeholder="如 K19"
            onChange={(e) =>
              updateNode(command.id, { commandCode: e.target.value } as Partial<FlowNode>)
            }
          />
        </div>
        <div>
          <label>指令参数</label>
          <input
            data-cmd-bind="commandParams"
            value={command.commandParams ?? ''}
            placeholder="可选"
            onChange={(e) =>
              updateNode(command.id, { commandParams: e.target.value } as Partial<FlowNode>)
            }
          />
        </div>
      </div>

      <div className="field">
        <label>备注</label>
        <textarea
          data-cmd-bind="commandRemarks"
          placeholder="例如：仅当当班机为 A 机时发送"
          value={command.commandRemarks ?? ''}
          onChange={(e) =>
            updateNode(command.id, { commandRemarks: e.target.value } as Partial<FlowNode>)
          }
        />
      </div>

      <div className="judge-condition-section">
        <div className="judge-condition-title">
          <span>遥测监视条件配置</span>
          <span className="badge">AND / OR</span>
        </div>
        <ConditionTreeEditor
          config={config}
          onChange={updateConfig}
          extraButtons={[
            {
              label: '恢复单条件',
              onClick: () =>
                updateNode(command.id, {
                  monitorConditionConfig: createConditionConfig(),
                } as Partial<FlowNode>),
            },
            {
              label: 'OR / AND 示例',
              onClick: () =>
                updateNode(command.id, {
                  monitorConditionConfig: createConditionConfig('orAnd'),
                } as Partial<FlowNode>),
            },
          ]}
        />
      </div>

      <div className="judge-condition-section">
        <div className="judge-condition-title">监视表达式</div>
        <div className="condition-expr-box">{expr}</div>
        <div className="condition-expr-desc">
          参与监视参数（完整路径）：{signalDetails.join('；') || '暂无'}
        </div>
      </div>

      <div className="toolbar-left" style={{ flexWrap: 'wrap', marginTop: 12 }}>
        <button
          className="btn primary"
          id="propAddNextCmd"
          type="button"
          onClick={() => addCommandChild(command.id)}
        >
          {hasChild ? '插入到当前指令之后' : '新增下级指令配置'}
        </button>
        <button
          className="btn"
          id="propAddJudgeAfterCmd"
          type="button"
          onClick={() => addJudgeAfterCommand(command.id)}
        >
          新增/插入判读分支
        </button>
      </div>

      <div className="meta" style={{ marginTop: 10 }}>
        当前节点：{nodeTitle(node)}
        {parsed.code ? `（代号 ${parsed.code}）` : ''}
        {' · '}
        {command.commandGroup || '未分组'}
      </div>
    </div>
  );
};

export default PropertyPanel;

/* 兼容：故障根节点 id 常量在本模块外也可能被引用。 */
export { FAULT_ROOT_ID };
