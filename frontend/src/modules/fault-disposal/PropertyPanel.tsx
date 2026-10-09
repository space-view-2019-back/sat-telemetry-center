/**
 * 节点属性面板（PropertyPanel.tsx）
 *
 * 移植参考产物的 renderFaultProperties / renderJudgeProperties / renderCommandProperties：
 * 面板浮于画布之上，按选中节点类型渲染故障 / 判读 / 指令三种配置。
 */

import React, { useEffect, useState } from 'react';
import { message } from 'antd';
import type {
  CommandFlowNode,
  ConditionConfig,
  JudgeFlowNode,
  FlowNode,
} from './types';
import {
  AI_IMPORTED_GROUP,
  AI_IMPORTED_GROUP_CODE,
  collectConditionSignalDetails,
  collectConditionSignals,
  createConditionConfig,
  ensureConditionConfig,
  getConditionExpression,
  getImportedCommands,
  splitCommandDisplayName,
} from './conditionModel';
import { buildJudgeDesc, hasCommandChild, judgeDesc, nodeTitle } from './flowModel';
import { useFaultDisposal, FAULT_ROOT_ID } from './FaultDisposalContext';
import ConditionTreeEditor from './ConditionTreeEditor';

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
    parameterCatalog,
    instructionGroups,
    instructionsLoading,
    updateFault,
    setFaultType,
    setFaultSeq,
  } = useFaultDisposal();

  /**
   * 故障编号输入缓冲。
   *
   * 用 draft 而非直接受控：编号是复合值（类型 E/G + 三位流水号），逐字输入时
   * 中间态（如刚敲下 "E"）不合法，若直接校验回写会吞掉字符。
   * 这里允许自由输入，失焦 / 回车时才校验并提交。
   */
  const [faultNoDraft, setFaultNoDraft] = useState<string | null>(null);

  /* 切换选中节点时丢弃未提交的草稿，避免残留到下次打开故障面板。 */
  useEffect(() => {
    setFaultNoDraft(null);
  }, [selectedId]);

  const commitFaultNo = () => {
    if (faultNoDraft === null) return;
    const next = faultNoDraft.trim().toUpperCase();
    setFaultNoDraft(null);

    const matched = next.match(/^([EG])0*(\d{1,3})$/);
    if (!matched) {
      message.warning('故障编号格式为「E」或「G」+ 1~3 位数字，例如 E001、G012');
      return;
    }
    const type = matched[1] as 'E' | 'G';
    const seq = String(Math.max(1, Math.min(999, Number(matched[2]) || 1)));
    // 两个 setter 均基于最新 prev 计算 faultNo，按序调用后编号即为 makeFaultNo(type, seq)。
    setFaultType(type);
    setFaultSeq(seq);
  };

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
        <div className="meta">
          节点标题显示为「故障名称（故障编号）」。两者直接写入故障基础信息，画布与预览会同步更新。
        </div>
        <div className="field">
          <label>故障名称</label>
          <input
            data-fault-bind="faultName"
            placeholder="请输入故障名称"
            value={fault.faultName}
            onChange={(e) => updateFault({ faultName: e.target.value })}
          />
        </div>
        <div className="field">
          <label>故障编号</label>
          <input
            data-fault-bind="faultNo"
            placeholder="例如 E001、G012"
            value={faultNoDraft ?? fault.faultNo}
            onChange={(e) => setFaultNoDraft(e.target.value)}
            onBlur={commitFaultNo}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                commitFaultNo();
              }
            }}
          />
          <div className="condition-expr-desc">
            由「故障类型（E / G）+ 三位流水号」组成，失焦或回车后生效。
          </div>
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
                    conditionConfig: createConditionConfig('default', parameterCatalog),
                  } as Partial<FlowNode>),
              },
              {
                label: 'OR / AND 示例',
                onClick: () =>
                  updateNode(judge.id, {
                    conditionConfig: createConditionConfig('orAnd', parameterCatalog),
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
  /**
   * 指令组下拉的数据源 = 目标卫星的指令库（b_instruction_group）+ 解析导入的临时分组。
   * 原先写死的「指令组A / 指令组B」已移除。
   */
  const importedCommands = getImportedCommands();
  /**
   * 指令组下拉项：value 用 ins_group_code（库内唯一），显示的文本用 ins_group_name。
   *
   * commandGroup 存编码而非组名 —— 组名在 b_instruction_group 上没有唯一约束，
   * 同名组会让「按名称回查」命中错误的分组。
   * 解析导入的临时指令不属于任何库内分组，使用保留编码 AI_IMPORTED_GROUP_CODE。
   */
  const groupOptions = [
    ...instructionGroups.map((group) => ({ code: group.code, name: group.name })),
    ...(importedCommands.length
      ? [{ code: AI_IMPORTED_GROUP_CODE, name: AI_IMPORTED_GROUP }]
      : []),
  ];
  const currentGroup =
    command.commandGroup === AI_IMPORTED_GROUP_CODE
      ? undefined
      : instructionGroups.find((group) => group.code === command.commandGroup);
  const commandList: string[] =
    command.commandGroup === AI_IMPORTED_GROUP_CODE
      ? importedCommands
      : currentGroup?.instructions.map((item) => item.displayName) ?? [];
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
          <label>指令组{instructionsLoading ? '（加载中…）' : ''}</label>
          <select
            data-cmd-bind="commandGroup"
            value={command.commandGroup}
            onChange={(e) => {
              const groupCode = e.target.value;
              const group = instructionGroups.find((item) => item.code === groupCode);
              const isImported = groupCode === AI_IMPORTED_GROUP_CODE;
              // 切换指令组时同步把首条指令带入，避免出现「组已选、指令为空」的中间态。
              const first = isImported ? importedCommands[0] : group?.instructions[0]?.displayName;
              updateNode(command.id, {
                commandGroup: groupCode,
                commandGroupName: isImported ? AI_IMPORTED_GROUP : group?.name ?? '',
                commandName: first ?? '',
                commandCode:
                  group?.instructions[0]?.code ??
                  (first ? splitCommandDisplayName(first).code : ''),
              } as Partial<FlowNode>);
            }}
          >
            {groupOptions.length === 0 && (
              <option value="">— 请先在右上角选择目标卫星 —</option>
            )}
            {groupOptions.map((item) => (
              <option
                key={item.code}
                value={item.code}
                selected={item.code === command.commandGroup}
              >
                {item.name}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label>指令信息</label>
          <select
            data-cmd-bind="commandName"
            value={command.commandName}
            onChange={(e) => {
              const displayName = e.target.value;
              // 优先取指令库里的 ins_code：指令名含下划线时 splitCommandDisplayName 可能误切。
              const matched = instructionGroups
                .flatMap((group) => group.instructions)
                .find((item) => item.displayName === displayName);
              updateNode(command.id, {
                commandName: displayName,
                commandCode: matched ? matched.code : splitCommandDisplayName(displayName).code,
              } as Partial<FlowNode>);
            }}
          >
            {commandList.length === 0 && !command.commandName && (
              <option value="">
                {groupOptions.length ? '— 请先选择指令组 —' : '— 请先在右上角选择目标卫星 —'}
              </option>
            )}
            {optionTags(
              commandList.length
                ? commandList
                : command.commandName
                ? [command.commandName]
                : [],
              command.commandName,
            )}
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
                  monitorConditionConfig: createConditionConfig('default', parameterCatalog),
                } as Partial<FlowNode>),
            },
            {
              label: 'OR / AND 示例',
              onClick: () =>
                updateNode(command.id, {
                  monitorConditionConfig: createConditionConfig('orAnd', parameterCatalog),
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
