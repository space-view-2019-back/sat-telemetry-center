/**
 * 条件树编辑器（ConditionTreeEditor.tsx）
 *
 * 逐节点移植参考产物的 renderConditionTreeNode + attachJudgeConditionEvents，
 * 供判读节点与指令遥测监视共用。
 *
 * 受控组件：props.config 为条件树配置；任意改动克隆后通过 onChange 回传。
 */

import React, { useRef, useState } from 'react';
import { Select } from 'antd';
import type {
  ConditionConfig,
  ConditionGroup,
  ConditionLeaf,
  ConditionNode,
  ConditionOperator,
} from './types';
import {
  conditionLogicText,
  conditionOperatorOptions,
  addConditionByLogic,
  applyConditionSignal,
  deleteConditionTreeNode,
  ensureConditionConfig,
  findConditionNode,
  getConditionSignalChoices,
  makeCondition,
  makeConditionGroup,
  normalizeConditionTree,
  countConditionLeaves,
} from './conditionModel';
import { useFaultDisposal } from './FaultDisposalContext';

const LOCAL_CSS = `
.condition-tree-editor .condition-new {
  animation: condNewFlash 3s ease-out;
}
@keyframes condNewFlash {
  0% { box-shadow: 0 0 0 2px var(--primary, #2563eb); }
  60% { box-shadow: 0 0 0 2px rgba(37, 99, 235, 0.4); }
  100% { box-shadow: 0 0 0 0 rgba(37, 99, 235, 0); }
}
`;

const RANGE_OPERATORS = ['between', 'notBetween'];
const SINGLE_VALUE_OPERATORS = ['gt', 'gte', 'lt', 'lte', 'eq'];

/** 条件分组配色（与 HTML 的 getConditionGroupTheme 一致）。 */
function groupThemeStyle(logic: 'AND' | 'OR', depth: number): React.CSSProperties {
  const isOr = logic === 'OR';
  const rgb = isOr ? [245, 158, 11] : [37, 99, 235];
  const accent = isOr ? '#d97706' : '#2563eb';
  const bgAlpha = Math.max(0.045, (isOr ? 0.16 : 0.12) - depth * 0.02);
  const borderAlpha = Math.max(0.22, (isOr ? 0.62 : 0.55) - depth * 0.08);
  return {
    background: `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${bgAlpha})`,
    border: `1px solid rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${borderAlpha})`,
    ['--group-bg' as string]: `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${bgAlpha})`,
    ['--group-border' as string]: `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${borderAlpha})`,
    ['--group-accent' as string]: accent,
  };
}

export interface ConditionTreeEditorProps {
  config: ConditionConfig;
  onChange: (next: ConditionConfig) => void;
  /** 变更后需要整体重排（由父组件触发自动布局 / 画布刷新）。 */
  onStructuralChange?: () => void;
  /** 点击条件卡片 / 字段时记录待高亮的条件 id。 */
  onFocusCondition?: (id: string | null) => void;
  /** 额外的底部按钮（恢复单条件 / OR-AND 示例 / 恢复中文默认描述）。 */
  extraButtons?: Array<{ label: string; onClick: () => void }>;
  /** 子组件内部标记新增高亮时使用的 id 集合。 */
  flashIds?: string[];
}

const ConditionTreeEditor: React.FC<ConditionTreeEditorProps> = ({
  config,
  onChange,
  onStructuralChange,
  onFocusCondition,
  extraButtons,
}) => {
  /**
   * 遥测参数目录来自目标卫星的 b_param（由 FaultDisposalContext 按 satelliteCode 加载）。
   * 组件保持其余逻辑为受控纯函数，仅这一项通过 context 注入，避免从 PropertyPanel
   * 到叶子节点的多层 props 透传。
   */
  const { parameterCatalog, parameterLoading } = useFaultDisposal();

  const [newIds, setNewIds] = useState<Record<string, boolean>>({});
  const timers = useRef<Record<string, ReturnType<typeof setTimeout>>>({});

  const markNew = (id: string | null | undefined) => {
    if (!id) return;
    setNewIds((prev) => ({ ...prev, [id]: true }));
    if (timers.current[id]) clearTimeout(timers.current[id]);
    timers.current[id] = setTimeout(() => {
      setNewIds((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });
    }, 3000);
  };

  /** 克隆 → 变更 → 回传。返回本次新建的 id（用于高亮）。 */
  const produce = (fn: (work: ConditionConfig) => string | null | void): string | null => {
    const work: ConditionConfig = JSON.parse(JSON.stringify(config));
    const newId = fn(work) || null;
    onChange(work);
    return newId;
  };

  const config_ = ensureConditionConfig(JSON.parse(JSON.stringify(config)) as ConditionConfig);
  const totalConditionCount = countConditionLeaves(config_.tree);

  const changeLogic = (groupId: string, logic: 'AND' | 'OR') => {
    produce((work) => {
      const node = findConditionNode(work.tree, groupId);
      if (node && node.type === 'group') node.logic = logic === 'OR' ? 'OR' : 'AND';
    });
    onStructuralChange?.();
  };

  const changeSignal = (leafId: string, code: string) => {
    produce((work) => {
      const node = findConditionNode(work.tree, leafId);
      if (node && node.type === 'condition') applyConditionSignal(node, code, parameterCatalog);
      work.pendingFocusConditionId = leafId;
    });
    onFocusCondition?.(leafId);
    onStructuralChange?.();
  };

  const changeOperator = (leafId: string, op: ConditionOperator) => {
    produce((work) => {
      const node = findConditionNode(work.tree, leafId);
      if (!node || node.type !== 'condition') return;
      node.operator = op;
      if (RANGE_OPERATORS.includes(op)) {
        node.min = node.min || '0.10';
        node.max = node.max || '0.35';
      }
      if (SINGLE_VALUE_OPERATORS.includes(op)) {
        node.value = node.value || '0.10';
      }
      work.pendingFocusConditionId = leafId;
    });
    onFocusCondition?.(leafId);
    onStructuralChange?.();
  };

  const changeMin = (leafId: string, value: string) => {
    produce((work) => {
      const node = findConditionNode(work.tree, leafId);
      if (node && node.type === 'condition') node.min = value;
      work.pendingFocusConditionId = leafId;
    });
    onFocusCondition?.(leafId);
  };

  const changeMax = (leafId: string, value: string) => {
    produce((work) => {
      const node = findConditionNode(work.tree, leafId);
      if (node && node.type === 'condition') node.max = value;
      work.pendingFocusConditionId = leafId;
    });
    onFocusCondition?.(leafId);
  };

  const changeValue = (leafId: string, value: string) => {
    produce((work) => {
      const node = findConditionNode(work.tree, leafId);
      if (node && node.type === 'condition') node.value = value;
      work.pendingFocusConditionId = leafId;
    });
    onFocusCondition?.(leafId);
  };

  const addChildCondition = (groupId: string) => {
    let createdId: string | null = null;
    produce((work) => {
      const target = findConditionNode(work.tree, groupId);
      if (target && target.type === 'group') {
        const created = makeCondition(work, {}, parameterCatalog);
        target.children = target.children || [];
        target.children.push(created);
        work.pendingFocusConditionId = created.id;
        createdId = created.id;
      }
      return createdId;
    });
    markNew(createdId);
    onStructuralChange?.();
  };

  const addChildGroup = (groupId: string, logic: 'AND' | 'OR') => {
    let createdId: string | null = null;
    produce((work) => {
      const target = findConditionNode(work.tree, groupId);
      if (target && target.type === 'group') {
        const created = makeCondition(work, {}, parameterCatalog);
        target.children.push(makeConditionGroup(work, logic, [created], true));
        work.pendingFocusConditionId = created.id;
        createdId = created.id;
      }
      return createdId;
    });
    markNew(createdId);
    onStructuralChange?.();
  };

  const wrapWith = (conditionId: string, logic: 'AND' | 'OR') => {
    let createdId: string | null = null;
    produce((work) => {
      addConditionByLogic(work, conditionId, logic);
      createdId = work.pendingFocusConditionId || null;
      return createdId;
    });
    markNew(createdId);
    onFocusCondition?.(createdId);
    onStructuralChange?.();
  };

  const removeNode = (id: string) => {
    produce((work) => {
      deleteConditionTreeNode(work, id);
    });
    onStructuralChange?.();
  };

  const renderNode = (
    node: ConditionNode,
    parentId: string | null,
    depth: number,
  ): React.ReactNode => {
    if (node.type === 'group') {
      const isRootContainer = !parentId || node.explicit === false;
      const showRootGroupButtons = !(isRootContainer && totalConditionCount === 1);
      const activeId = config.activeConditionId || undefined;

      return (
        <div
          key={node.id}
          className={'condition-group' + (newIds[node.id] ? ' condition-new' : '')}
          data-cond-id={node.id}
          data-depth={depth}
          data-logic={node.logic}
          style={groupThemeStyle(node.logic, depth)}
        >
          <div className="condition-group-header">
            {!isRootContainer && (
              <span className="condition-logic-pill">
                逻辑
                <select
                  data-cond-action="changeLogic"
                  data-cond-id={node.id}
                  value={node.logic}
                  onChange={(e) => changeLogic(node.id, e.target.value as 'AND' | 'OR')}
                >
                  <option value="AND">且 AND</option>
                  <option value="OR">或 OR</option>
                </select>
              </span>
            )}
            <div
              className="condition-btn-line"
              style={{ marginTop: 0, ...(isRootContainer ? { marginLeft: 'auto' } : {}) }}
            >
              <button
                type="button"
                className="condition-mini-btn"
                data-cond-action="addChildCondition"
                data-cond-id={node.id}
                onClick={() => addChildCondition(node.id)}
              >
                + 条件
              </button>
              {showRootGroupButtons && (
                <>
                  <button
                    type="button"
                    className="condition-mini-btn"
                    data-cond-action="addChildGroup"
                    data-cond-id={node.id}
                    data-cond-logic="AND"
                    onClick={() => addChildGroup(node.id, 'AND')}
                  >
                    + 且组
                  </button>
                  <button
                    type="button"
                    className="condition-mini-btn"
                    data-cond-action="addChildGroup"
                    data-cond-id={node.id}
                    data-cond-logic="OR"
                    onClick={() => addChildGroup(node.id, 'OR')}
                  >
                    + 或组
                  </button>
                </>
              )}
              {parentId && (
                <button
                  type="button"
                  className="condition-mini-btn danger"
                  data-cond-action="deleteTreeNode"
                  data-cond-id={node.id}
                  onClick={() => removeNode(node.id)}
                >
                  删除
                </button>
              )}
            </div>
          </div>
          <div className="condition-group-children">
            {node.children.length ? (
              node.children.map((child, idx) => (
                <React.Fragment key={child.id}>
                  {idx > 0 && !isRootContainer && (
                    <div className="condition-connector">{conditionLogicText(node.logic)}</div>
                  )}
                  {renderNode(child, node.id, depth + 1)}
                </React.Fragment>
              ))
            ) : (
              <div className="condition-empty-tip">
                判读条件为空。可保持为空，或点击“+ 条件”配置单参数条件。
              </div>
            )}
          </div>
          {activeId && node.id === activeId && null}
        </div>
      );
    }

    /* ---- 条件叶子 ---- */
    const leaf: ConditionLeaf = node;
    const signalChoices = getConditionSignalChoices(leaf, parameterCatalog);
    const selectedSignal = signalChoices.find((s) => s.code === leaf.signalCode) || signalChoices[0];
    const op = (leaf.operator || 'between') as ConditionOperator;
    const showBetween = RANGE_OPERATORS.includes(op);
    const showSingle = SINGLE_VALUE_OPERATORS.includes(op);
    const highlighted = config.activeConditionId === leaf.id;

    return (
      <div
        key={leaf.id}
        className={
          'condition-card' +
          (highlighted ? ' highlight' : '') +
          (newIds[leaf.id] ? ' condition-new' : '')
        }
        data-cond-id={leaf.id}
        id={`condition-card-${leaf.id}`}
      >
        <div className="condition-field-stack">
          {/* 参数下拉：可搜索（参数可达数百项，原生 select 只能靠键盘前缀匹配）。
              label 为「包名/代号_名称」，因此输入代号或中文名都能命中。 */}
          <Select
            value={selectedSignal.code || undefined}
            title={selectedSignal.path}
            showSearch
            allowClear
            optionFilterProp="label"
            placeholder={
              parameterCatalog.length
                ? '输入代号或名称搜索遥测参数'
                : '请先在右上角选择目标卫星'
            }
            loading={parameterLoading}
            options={signalChoices
              .filter((item) => item.code)
              .map((item) => ({ value: item.code, label: item.path }))}
            onChange={(value) => changeSignal(leaf.id, String(value || ''))}
            notFoundContent={parameterCatalog.length ? '无匹配参数' : '暂无可用参数'}
            size="small"
            style={{ width: '100%' }}
          />
          <div className="condition-selected-detail" title={selectedSignal.path}>
            {selectedSignal.code ? `完整参数：${selectedSignal.path}` : '尚未选择参数'}
          </div>

          <select
            data-cond-action="changeOperator"
            data-cond-id={leaf.id}
            value={op}
            onChange={(e) => changeOperator(leaf.id, e.target.value as ConditionOperator)}
          >
            {conditionOperatorOptions.map((item) => (
              <option key={item.value} value={item.value}>
                {item.label}
              </option>
            ))}
          </select>

          {showBetween && (
            <div className="condition-value-row">
              <label className="condition-inline-label">
                <span>起始值</span>
                <input
                  data-cond-action="changeMin"
                  data-cond-id={leaf.id}
                  value={leaf.min ?? ''}
                  onChange={(e) => changeMin(leaf.id, e.target.value)}
                />
              </label>
              <label className="condition-inline-label">
                <span>结束值</span>
                <input
                  data-cond-action="changeMax"
                  data-cond-id={leaf.id}
                  value={leaf.max ?? ''}
                  onChange={(e) => changeMax(leaf.id, e.target.value)}
                />
              </label>
            </div>
          )}

          {showSingle && (
            <label className="condition-inline-label">
              <span>阈值</span>
              <input
                data-cond-action="changeValue"
                data-cond-id={leaf.id}
                value={leaf.value ?? ''}
                onChange={(e) => changeValue(leaf.id, e.target.value)}
              />
            </label>
          )}
        </div>

        <div className="condition-btn-line">
          <button
            type="button"
            className="condition-mini-btn"
            data-cond-action="wrapWith"
            data-cond-id={leaf.id}
            data-cond-logic="AND"
            onClick={() => wrapWith(leaf.id, 'AND')}
          >
            + 且
          </button>
          <button
            type="button"
            className="condition-mini-btn"
            data-cond-action="wrapWith"
            data-cond-id={leaf.id}
            data-cond-logic="OR"
            onClick={() => wrapWith(leaf.id, 'OR')}
          >
            + 或
          </button>
          <button
            type="button"
            className="condition-mini-btn danger"
            data-cond-action="deleteTreeNode"
            data-cond-id={leaf.id}
            onClick={() => removeNode(leaf.id)}
          >
            删除
          </button>
        </div>
      </div>
    );
  };

  const root = normalizeConditionTree(config_.tree, true, config_) as ConditionGroup;

  return (
    <div className="condition-tree-editor">
      <style>{LOCAL_CSS}</style>
      <div className="condition-editor">
        {renderNode(root, null, 0)}
      </div>
      {extraButtons && extraButtons.length > 0 && (
        <div className="condition-btn-line">
          {extraButtons.map((btn) => (
            <button
              key={btn.label}
              type="button"
              className="condition-mini-btn"
              onClick={btn.onClick}
            >
              {btn.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
};

export default ConditionTreeEditor;
