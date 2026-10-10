import React, { useEffect, useMemo, useState } from 'react';
import {
  Alert,
  App,
  Button,
  Cascader,
  Input,
  Select,
  Space,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import { PageContainer } from '@ant-design/pro-components';
import {
  flattenSatelliteTree,
  getSatelliteTree,
  listSatellites,
  type ParamListItem,
  type PackageListItem,
  type SatelliteListItem,
} from '@/platform/services/interpretation';

/**
 * 可视化判读规则设计器（共享组件）
 *
 * 设计参考：md/可视化判读规则设计器_大众版.html。
 *
 * 本组件定位：
 *   - 「业务人员友好」：像填写表单一样组合条件，不写表达式；
 *   - 「数据真实」：参数下拉从 PG 真实卫星/包/参数列表拉取，不写死 TEMP001；
 *   - 「前端检查 + 后端发布」：本地只做结构 + 范围校验，发布动作交给后端
 *     完成白名单 / 固定槽位 / Checksum / Expr 编译。
 *
 * 与 HTML 原稿差异：
 *   - 参数来源：HTML 写死 6 个示例参数；这里改为拉取真实遥测参数列表；
 *   - 卫星选择：HTML 没有，本页新增「目标卫星」下拉，让用户聚焦某颗卫星的参数集；
 *   - 缺少 procId 等元数据时，type / unit 显示 "-"，不影响规则构建。
 *
 * 两种使用方式：
 *   1. 独立页面：菜单「卫星基础信息 → 遥测参数判读」直接渲染整个设计器；
 *   2. 弹窗：被 `JudgeRuleListPage` 的 Modal 嵌入作为「新增/编辑规则」内容。
 */

// =============================================================
// 样式 token（与 HTML 稿一致的核心视觉变量）
// =============================================================

const C = {
  bg: '#f4f7fb',
  panel: '#ffffff',
  line: '#dfe5ee',
  lineStrong: '#c9d3e1',
  text: '#1f2937',
  muted: '#667085',
  primary: '#2563eb',
  primaryDark: '#1d4ed8',
  primarySoft: '#eff6ff',
  green: '#15803d',
  greenSoft: '#f0fdf4',
  orange: '#b54708',
  orangeSoft: '#fffaeb',
  red: '#b42318',
  redSoft: '#fef3f2',
  purple: '#7e22ce',
  purpleSoft: '#faf5ff',
  shadow: '0 12px 32px rgba(15, 23, 42, .08)',
};

// 注入全局样式（与 HTML 同款变量）。放在文件顶部一次性写一次即可。
const GLOBAL_STYLE_ID = 'rule-designer-global-style';
const GLOBAL_CSS = `
  :where(.rd-page) .rd-panel { background: ${C.panel}; border: 1px solid ${C.line}; border-radius: 16px; box-shadow: ${C.shadow}; overflow: hidden; }
  :where(.rd-page) .rd-panel-header { min-height: 58px; padding: 15px 18px; border-bottom: 1px solid ${C.line}; display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  :where(.rd-page) .rd-panel-header h2 { margin: 0; font-size: 17px; }
  :where(.rd-page) .rd-panel-body { padding: 18px; }
  :where(.rd-page) .rd-step { display: flex; align-items: center; gap: 11px; padding: 13px 15px; border: 1px solid ${C.line}; border-radius: 13px; background: rgba(255,255,255,.82); }
  :where(.rd-page) .rd-step-num { width: 30px; height: 30px; border-radius: 50%; display: grid; place-items: center; background: ${C.primarySoft}; color: ${C.primaryDark}; font-weight: 800; flex: 0 0 auto; }
  :where(.rd-page) .rd-step strong { display: block; font-size: 14px; }
  :where(.rd-page) .rd-step span { color: ${C.muted}; font-size: 12px; }
  :where(.rd-page) .rd-steps-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; margin-bottom: 18px; }
  :where(.rd-page) .rd-basic-grid { display: grid; grid-template-columns: 1.1fr 1.6fr; gap: 14px; }
  :where(.rd-page) .rd-field label { display: block; margin-bottom: 7px; font-size: 13px; font-weight: 700; }
  :where(.rd-page) .rd-pill { display: inline-flex; align-items: center; gap: 6px; border-radius: 999px; padding: 6px 10px; background: ${C.primarySoft}; color: ${C.primaryDark}; border: 1px solid #bfdbfe; font-size: 12px; white-space: nowrap; }
  :where(.rd-page) .rd-workspace { display: grid; grid-template-columns: minmax(0, 1fr) 390px; gap: 18px; margin-top: 18px; align-items: start; }
  :where(.rd-page) .rd-canvas { padding: 18px; background: linear-gradient(#f8fafc 1px, transparent 1px), linear-gradient(90deg, #f8fafc 1px, transparent 1px), #fbfdff; background-size: 24px 24px; min-height: 480px; }
  :where(.rd-page) .rd-group { position: relative; border: 1px solid #cbd5e1; border-radius: 14px; background: rgba(255,255,255,.96); padding: 14px; margin-bottom: 12px; }
  :where(.rd-page) .rd-group.root { border-width: 2px; border-color: #bfdbfe; box-shadow: 0 8px 24px rgba(37,99,235,.08); }
  :where(.rd-page) .rd-group.nested { margin: 12px 0 0 28px; border-left: 4px solid #c4b5fd; background: #fdfcff; }
  :where(.rd-page) .rd-group-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
  :where(.rd-page) .rd-group-title { display: flex; align-items: center; gap: 9px; min-width: 0; }
  :where(.rd-page) .rd-group-icon { width: 30px; height: 30px; border-radius: 9px; display: grid; place-items: center; background: ${C.purpleSoft}; color: ${C.purple}; font-weight: 900; }
  :where(.rd-page) .rd-connector { display: inline-flex; border: 1px solid ${C.lineStrong}; border-radius: 10px; overflow: hidden; background: white; }
  :where(.rd-page) .rd-connector button { border: 0; border-radius: 0; padding: 7px 10px; font-size: 12px; color: ${C.muted}; }
  :where(.rd-page) .rd-connector button.active { background: ${C.primary}; color: white; }
  :where(.rd-page) .rd-cond-row { position: relative; display: grid; grid-template-columns: 34px minmax(200px, 1fr) auto minmax(240px, 1.4fr) 32px; gap: 9px; align-items: center; border: 1px solid ${C.line}; border-radius: 12px; background: white; padding: 10px; margin-bottom: 10px; }
  :where(.rd-page) .rd-cond-index { width: 30px; height: 30px; border-radius: 50%; display: grid; place-items: center; background: #f1f5f9; color: #475569; font-size: 12px; font-weight: 800; }
  :where(.rd-page) .rd-empty { border: 1px dashed #cbd5e1; border-radius: 11px; padding: 22px; text-align: center; color: ${C.muted}; font-size: 13px; }
  :where(.rd-page) .rd-add-row { display: flex; gap: 8px; margin-top: 12px; flex-wrap: wrap; }
  :where(.rd-page) .rd-preview-card { margin-bottom: 14px; padding: 14px; border: 1px solid ${C.line}; border-radius: 13px; background: #fff; }
  :where(.rd-page) .rd-preview-card h3 { margin: 0 0 9px; font-size: 14px; }
  :where(.rd-page) .rd-status { border-radius: 11px; padding: 11px 12px; font-size: 13px; line-height: 1.55; }
  :where(.rd-page) .rd-status.neutral { border: 1px solid ${C.line}; background: #f8fafc; color: ${C.muted}; }
  :where(.rd-page) .rd-status.ok { border: 1px solid #bbf7d0; background: ${C.greenSoft}; color: ${C.green}; }
  :where(.rd-page) .rd-status.error { border: 1px solid #fecaca; background: ${C.redSoft}; color: ${C.red}; }
  :where(.rd-page) .rd-sentence { line-height: 1.85; color: #334155; font-size: 14px; padding-left: 0; }
  :where(.rd-page) .rd-sentence .logic { display: inline-block; margin: 0 4px; padding: 1px 7px; border-radius: 999px; background: ${C.primarySoft}; color: ${C.primaryDark}; font-weight: 700; }
  :where(.rd-page) .rd-sentence .param { color: #0f766e; font-weight: 700; }
  :where(.rd-page) .rd-sentence .op { color: ${C.purple}; font-weight: 700; }
  /* 句子列表：每个条件 / 嵌套组独占一行 */
  :where(.rd-page) .rd-sentence-list { list-style: none; margin: 0; padding: 0; }
  :where(.rd-page) .rd-sentence-item { padding: 5px 0 5px 20px; position: relative; line-height: 1.7; color: #334155; font-size: 14px; }
  :where(.rd-page) .rd-sentence-item::before { content: '•'; position: absolute; left: 2px; top: 7px; color: ${C.primary}; font-weight: 700; }
  :where(.rd-page) .rd-sentence-list .rd-sentence-list .rd-sentence-item::before { content: '◦'; color: ${C.purple}; }
  /* 嵌套组子项：不显示项目符号（已用括号标记） */
  :where(.rd-page) .rd-sentence-item.is-nested { padding-left: 4px; }
  :where(.rd-page) .rd-sentence-item.is-nested::before { content: ''; }
  /* 连接词行：「并且/或者」药丸独占一行夹在上下条件之间 */
  :where(.rd-page) .rd-sentence-joiner { list-style: none; padding: 2px 0 2px 20px; }
  :where(.rd-page) .rd-sentence-joiner .logic { font-size: 11px; padding: 1px 9px; }
  /* 嵌套组括号：左右括号独立成行，组内列表缩进悬挂 */
  :where(.rd-page) .rd-sentence-paren { display: block; }
  :where(.rd-page) .rd-sentence-paren-mark { display: block; color: ${C.purple}; font-weight: 700; font-size: 15px; line-height: 1.4; padding: 2px 0; }
  :where(.rd-page) .rd-sentence-list-nested { padding-left: 24px !important; }
  :where(.rd-page) .rd-footer-note { margin-top: 16px; padding: 12px 14px; border: 1px solid #fedf89; background: ${C.orangeSoft}; color: ${C.orange}; border-radius: 11px; font-size: 12px; line-height: 1.6; }
  :where(.rd-page) .rd-template-strip { display: flex; gap: 8px; flex-wrap: wrap; }
  :where(.rd-page) .rd-hint { font-size: 12px; color: ${C.muted}; line-height: 1.55; }
  @media (max-width: 1120px) {
    :where(.rd-page) .rd-workspace { grid-template-columns: 1fr; }
    :where(.rd-page) .rd-basic-grid { grid-template-columns: 1fr 1fr; }
  }
`;

function ensureGlobalStyle(): void {
  if (typeof document === 'undefined') return;
  if (document.getElementById(GLOBAL_STYLE_ID)) return;
  const el = document.createElement('style');
  el.id = GLOBAL_STYLE_ID;
  el.textContent = GLOBAL_CSS;
  document.head.appendChild(el);
}

// =============================================================
// 规则树类型（与 services/judgeRule.ts JudgeRuleNode 同构）
// =============================================================

type Connector = 'all' | 'any';
// 算子联合类型：与后端 rule.CompareOperator 一一对应（11 种）。
type Operator =
  | 'mod_add'
  | 'in_range'
  | 'out_of_range'
  | 'gte'
  | 'lte'
  | 'in_values'
  | 'not_in_values'
  | 'increasing'
  | 'decreasing'
  | 'update'
  | 'skip_update';

interface OperatorParams {
  v01?: string;
  v02?: string;
  v03?: string;
}

interface Condition {
  id: string;
  type: 'condition';
  leftCode: string;
  operator: Operator;
  params: OperatorParams;
}

interface Group {
  id: string;
  type: 'group';
  connector: Connector;
  children: Array<Condition | Group>;
}

type Node = Condition | Group;

// 父类 → 子算子（用于 Cascader 二级菜单）。
const OPERATOR_GROUPS: Array<{
  parent: string;
  children: Array<{ value: Operator; label: string }>;
}> = [
  {
    parent: '计数类',
    children: [
      { value: 'mod_add', label: '模加（mod_add）' },
    ],
  },
  {
    parent: '阈值类',
    children: [
      { value: 'in_range', label: '范围内（in_range）' },
      { value: 'out_of_range', label: '范围外（out_of_range）' },
      { value: 'gte', label: '大于等于（gte）' },
      { value: 'lte', label: '小于等于（lte）' },
    ],
  },
  {
    parent: '状态类',
    children: [
      { value: 'in_values', label: '给定值命中（in_values）' },
      { value: 'not_in_values', label: '给定值未命中（not_in_values）' },
    ],
  },
  {
    parent: '趋势类',
    children: [
      { value: 'increasing', label: '递增（increasing）' },
      { value: 'decreasing', label: '递减（decreasing）' },
    ],
  },
  {
    parent: '更新类',
    children: [
      { value: 'update', label: '更新（update）' },
      { value: 'skip_update', label: '不更新（skip_update）' },
    ],
  },
];

// 算子 → 入参定义（v01/v02/v03 label & placeholder）。
const PARAM_SPEC: Record<
  Operator,
  Array<{ key: 'v01' | 'v02' | 'v03'; label: string; placeholder: string }>
> = {
  mod_add: [
    { key: 'v01', label: '步长', placeholder: '步长 (v01)' },
    { key: 'v02', label: '范围下限', placeholder: '下限 (v02)' },
    { key: 'v03', label: '范围上限', placeholder: '上限 (v03)' },
  ],
  in_range: [
    { key: 'v01', label: '范围下限', placeholder: '下限 (v01)' },
    { key: 'v02', label: '范围上限', placeholder: '上限 (v02)' },
  ],
  out_of_range: [
    { key: 'v01', label: '范围下限', placeholder: '下限 (v01)' },
    { key: 'v02', label: '范围上限', placeholder: '上限 (v02)' },
  ],
  gte: [{ key: 'v01', label: '设定值', placeholder: '设定值 (v01)' }],
  lte: [{ key: 'v01', label: '设定值', placeholder: '设定值 (v01)' }],
  in_values: [
    { key: 'v01', label: '设定值', placeholder: '输入或粘贴多个值，按回车 / 逗号分隔' },
  ],
  not_in_values: [
    { key: 'v01', label: '设定值', placeholder: '输入或粘贴多个值，按回车 / 逗号分隔' },
  ],
  increasing: [],
  decreasing: [],
  update: [],
  skip_update: [],
};

// 算子中文标签（用于自然语言描述）。
const OPERATOR_LABEL: Record<Operator, string> = {
  mod_add: '模加',
  in_range: '在范围内',
  out_of_range: '在范围外',
  gte: '≥',
  lte: '≤',
  in_values: '属于',
  not_in_values: '不属于',
  increasing: '递增',
  decreasing: '递减',
  update: '更新',
  skip_update: '不更新',
};

function findOperatorParent(op: Operator): string {
  const g = OPERATOR_GROUPS.find((x) => x.children.some((c) => c.value === op));
  return g ? g.parent : '';
}

// =============================================================
// 工具
// =============================================================

let nextId = 1;
function uid(prefix: string): string {
  return `${prefix}_${nextId++}`;
}

function makeCondition(overrides: Partial<Condition> = {}): Condition {
  const op = (overrides.operator ?? 'gte') as Operator;
  // 按算子预设默认 v0x（避免初次添加全是空字符串）。
  const defaults: OperatorParams = {};
  const spec = PARAM_SPEC[op] || [];
  if (spec.length >= 1) defaults.v01 = '';
  if (spec.length >= 2) defaults.v02 = '';
  if (spec.length >= 3) defaults.v03 = '';
  return {
    id: uid('condition'),
    type: 'condition',
    leftCode: '',
    operator: op,
    params: { ...defaults, ...(overrides.params || {}) },
    ...overrides,
  };
}

function makeGroup(connector: Connector = 'all', children: Node[] = []): Group {
  return { id: uid('group'), type: 'group', connector, children };
}

function findNode(root: Node, id: string): Node | null {
  if (root.id === id) return root;
  if (root.type === 'group') {
    for (const c of root.children) {
      const f = findNode(c, id);
      if (f) return f;
    }
  }
  return null;
}

function deleteNode(root: Node, id: string): boolean {
  if (root.type !== 'group') return false;
  const idx = root.children.findIndex((c) => c.id === id);
  if (idx >= 0) {
    root.children.splice(idx, 1);
    return true;
  }
  for (const c of root.children) {
    if (c.type === 'group' && deleteNode(c, id)) return true;
  }
  return false;
}

// =============================================================
// 自然语言描述（按 2026-08 算子重写）
function opLabel(op: Operator): string {
  return OPERATOR_LABEL[op] ?? op;
}
function paramLabel(code: string, paramsByCode: Record<string, ParamListItem>): string {
  const p = paramsByCode[code];
  return p ? `${p.paraName}（${code}）` : code;
}

function naturalNode(node: Node, paramsByCode: Record<string, ParamListItem>): React.ReactNode {
  // 渲染一个 condition（保留参数/运算符/值的内联展示，无换行）
  const renderCondition = (c: Condition) => {
    const left = (
      <span className="param">
        {paramLabel(c.leftCode, paramsByCode)}
      </span>
    );
    const op = <span className="op">{opLabel(c.operator)}</span>;
    const ps = PARAM_SPEC[c.operator] || [];
    // 把每个 v0x 渲染成 [label, value] 形式。
    const renderParam = (key: 'v01' | 'v02' | 'v03') => {
      const def = ps.find((p) => p.key === key);
      const v = (c.params[key] ?? '').trim();
      return (
        <span key={key} className="param-value">
          {def?.label ?? key} = <code>{v || '?'}</code>
        </span>
      );
    };
    if (c.operator === 'in_range' || c.operator === 'out_of_range') {
      return (
        <span>
          {left} {op} [{c.params.v01 ?? ''}, {c.params.v02 ?? ''}]
        </span>
      );
    }
    if (c.operator === 'mod_add') {
      return (
        <span>
          {left} {op} 步长={c.params.v01 ?? ''}, 范围=[{c.params.v02 ?? ''}, {c.params.v03 ?? ''}]
        </span>
      );
    }
    if (c.operator === 'gte' || c.operator === 'lte') {
      return (
        <span>
          {left} {op} {c.params.v01 ?? ''}
        </span>
      );
    }
    if (c.operator === 'in_values' || c.operator === 'not_in_values') {
      return (
        <span>
          {left} {op} [{c.params.v01 ?? ''}]
        </span>
      );
    }
    // increasing/decreasing/update/skip_update：无入参。
    return <span>{left} {op}</span>;
  };

  // 渲染一个 group：
  // - depth === 0（顶层）：用 <ul> 列表呈现；每行一个条件，连接词「并且/或者」独占一行夹在中间；
  // - depth > 0（嵌套）：用「(<ul>...</ul>)」包裹，整组作为一个整体；左括号「(」与右括号「)」独立成行，
  //   组内的每个条件仍独占一行，便于视觉识别嵌套层级。
  const renderGroup = (g: Group, depth: number): React.ReactNode => {
    const joiner =
      g.connector === 'all' ? (
        <span className="logic">并且</span>
      ) : (
        <span className="logic">或者</span>
      );

    const innerItems: React.ReactNode[] = [];
    g.children.forEach((c, i) => {
      const node =
        c.type === 'condition' ? renderCondition(c) : renderGroup(c, depth + 1);
      if (i > 0) {
        innerItems.push(
          <li key={`${g.id}-inner-joiner-${i}`} className="rd-sentence-joiner">
            {joiner}
          </li>,
        );
      }
      innerItems.push(
        <li key={c.id} className={`rd-sentence-item ${depth > 0 ? 'is-nested' : ''}`}>
          {node}
        </li>,
      );
    });

    // 嵌套组：用括号包裹，左右括号独立成行
    if (depth > 0) {
      return (
        <span className="rd-sentence-paren">
          <span className="rd-sentence-paren-mark">(</span>
          <ul className="rd-sentence-list rd-sentence-list-nested">{innerItems}</ul>
          <span className="rd-sentence-paren-mark rd-sentence-paren-close">)</span>
        </span>
      );
    }

    // 顶层 group
    return <ul className="rd-sentence-list">{innerItems}</ul>;
  };

  if (node.type === 'condition') {
    return renderCondition(node);
  }
  return renderGroup(node, 0);
}

// =============================================================
// 校验
// =============================================================

export function validateTree(node: Node, paramsByCode: Record<string, ParamListItem>, errors: string[] = []): string[] {
  if (node.type === 'group') {
    if (!node.children.length) errors.push('存在空的条件组。');
    node.children.forEach((c) => validateTree(c, paramsByCode, errors));
    return errors;
  }
  if (!node.leftCode || !paramsByCode[node.leftCode]) {
    errors.push(`存在未选择参数的条件。`);
  }
  // 按算子校验 params。
  const ps = PARAM_SPEC[node.operator] || [];
  for (const def of ps) {
    const v = (node.params[def.key] ?? '').trim();
    if (v === '') {
      errors.push(`${paramLabel(node.leftCode, paramsByCode)} 的 ${def.label} 不能为空。`);
    } else if (node.operator === 'in_values' || node.operator === 'not_in_values') {
      // 状态类：至少含一个数值。
      const parts = v.split(',').map((x) => x.trim()).filter((x) => x !== '');
      if (parts.length === 0) {
        errors.push(`${paramLabel(node.leftCode, paramsByCode)} 的 ${def.label} 不能为空。`);
      }
    } else if (node.operator === 'mod_add' && def.key === 'v01') {
      // 步长必须 > 0
      const n = Number(v);
      if (!Number.isNaN(n) && n <= 0) {
        errors.push(`${paramLabel(node.leftCode, paramsByCode)} 的步长必须 > 0。`);
      }
    } else {
      const n = Number(v);
      if (Number.isNaN(n)) {
        errors.push(`${paramLabel(node.leftCode, paramsByCode)} 的 ${def.label} 必须是数值。`);
      }
    }
  }
  // 范围类 / mod_add：下限不能大于上限。
  if (
    (node.operator === 'in_range' ||
      node.operator === 'out_of_range' ||
      node.operator === 'mod_add') &&
    node.params.v01 &&
    node.params.v02
  ) {
    const v01 = Number(node.params.v01);
    const v02 = Number(node.params.v02);
    const v03 = node.operator === 'mod_add' ? Number(node.params.v03 ?? 0) : 0;
    if (node.operator === 'mod_add') {
      if (!Number.isNaN(v02) && !Number.isNaN(v03) && v02 > v03) {
        errors.push(`${paramLabel(node.leftCode, paramsByCode)} 的范围下限不能大于上限。`);
      }
    } else {
      if (!Number.isNaN(v01) && !Number.isNaN(v02) && v01 > v02) {
        errors.push(`${paramLabel(node.leftCode, paramsByCode)} 的范围下限不能大于上限。`);
      }
    }
  }
  return errors;
}

// =============================================================
// 组件
// =============================================================

export type RuleDesignerMode = 'page' | 'modal';

export interface RuleDesignerProps {
  /**
   * 渲染模式：
   *   - 'page'（默认）：独立页面，包含「0. 选择目标卫星」「1. 规则基本信息」面板与 PageContainer 外壳；
   *   - 'modal'：嵌入弹窗，跳过「0./1.」面板与 PageContainer（由弹窗外壳提供），从「2. 组合业务条件」开始渲染。
   * 这样可以与 HTML 原稿一致 —— 独立页面与弹窗共享同一份条件树 / 试运行代码，但外壳结构互不干扰。
   */
  mode?: RuleDesignerMode;
  /**
   * 初始规则树（编辑/复制场景下由父组件注入）。未传时使用默认「任一满足 + 一个空条件」。
   */
  initialRuleTree?: any;
  /**
   * 初始基本信息（编辑/复制场景下父组件注入）。未传时使用默认值。
   */
  initialBasicInfo?: {
    ruleCode: string;
    ruleName: string;
  };
  /**
   * 初始卫星业务编码（编辑场景父组件注入；用于回显当前规则绑定的卫星）。
   */
  initialSatelliteCode?: string;
  /**
   * 初始卫星主键 ID（编辑场景父组件注入）。
   *
   * 初始化顺序约定：**参数信息必须先于规则信息就位**（父组件负责保证：
   * 先 GET /platform/satellites/{id}/tree，再 GET /judge/rules/{id}）。
   * 因此父组件会把预加载好的「包 → 参数」一并注入，本组件挂载时 Cascader
   * options 已是完整集合，规则树的 leftCode 能一次性正确回显，
   * 不再需要「参数就绪后再重建一次 ruleTree」的回显校正。
   *
   * 未注入（新增 / 复制 / 切换卫星）时，本组件自行按 satelliteCode 反查 id 再拉树。
   */
  initialSatelliteId?: string;
  /** 父组件预加载的遥测包列表（与 initialSatelliteId 配套）。 */
  initialPackages?: PackageListItem[];
  /** 父组件预加载的遥测参数列表（与 initialSatelliteId 配套）。 */
  initialParams?: ParamListItem[];
  /**
   * 父组件预加载好的卫星列表。
   *
   * 给了就不再自己请求 /platform/satellites —— 弹窗场景下父组件、BasicFields、
   * 本组件三方各拉一次会打 3 次同一个接口，统一由父组件拉一次后分发。
   */
  initialSatellites?: SatelliteListItem[];
  /**
   * 卫星业务编码变化回调（弹窗场景使用，让父组件 BasicFields 同步显示）。
   * 父组件拿到 satelliteCode 后，会在提交时随 CreateRuleReq / UpdateRuleReq 一起发到后端。
   */
  onSatelliteCodeChange?: (satelliteCode: string) => void;
  onTreeChange?: (
    ruleTree: any,
    basicInfo: {
      ruleCode: string;
      ruleName: string;
    },
  ) => void;
}

const RuleDesigner: React.FC<RuleDesignerProps> = ({
  mode = 'page',
  initialRuleTree,
  initialBasicInfo,
  initialSatelliteCode,
  initialSatelliteId,
  initialPackages,
  initialParams,
  initialSatellites,
  onSatelliteCodeChange,
  onTreeChange,
}) => {
  // 用 App context 里的 message（能吃到动态主题），避免 antd 静态方法告警。
  const { message } = App.useApp();
  useEffect(() => {
    ensureGlobalStyle();
  }, []);

  // 数据源：卫星 → 遥测包 → 遥测参数
  const [satellites, setSatellites] = useState<SatelliteListItem[]>([]);
  // 编辑场景下初值直接取父组件预加载的数据：参数先于规则就位，首帧即可完成回显。
  const [packages, setPackages] = useState<PackageListItem[]>(initialPackages ?? []);
  const [params, setParams] = useState<ParamListItem[]>(initialParams ?? []);
  const [selectedSatelliteId, setSelectedSatelliteId] = useState<string | undefined>(
    initialSatelliteId || undefined,
  );
  // 选中卫星的 business code：用于回传给父组件，最终写进 CreateRuleReq.satelliteCode。
  const [selectedSatelliteCode, setSelectedSatelliteCode] = useState<string>(
    initialSatelliteCode ?? '',
  );
  const [dataLoading, setDataLoading] = useState(false);

  useEffect(() => {
    // 父组件已预加载卫星列表（弹窗场景）：直接复用，不再打一次 /platform/satellites。
    if (initialSatellites && initialSatellites.length > 0) {
      setSatellites(initialSatellites);
      const wantCode = (initialSatelliteCode ?? '').trim();
      if (wantCode && !selectedSatelliteId) {
        const hit = initialSatellites.find((s) => s.satelliteCode === wantCode);
        if (hit) {
          setSelectedSatelliteId(hit.id);
          setSelectedSatelliteCode(hit.satelliteCode);
        }
      }
      return;
    }
    setDataLoading(true);
    listSatellites({ page: 1, page_size: 500 })
      .then((resp) => {
        const list = resp.list || [];
        setSatellites(list);
        // 编辑回显：若父组件注入了 initialSatelliteCode，则反查 id 选中。
        // 否则选中第一颗卫星（与原行为保持一致）。
        const wantCode = (initialSatelliteCode ?? '').trim();
        if (wantCode) {
          const hit = list.find((s) => s.satelliteCode === wantCode);
          if (hit) {
            setSelectedSatelliteId(hit.id);
            setSelectedSatelliteCode(hit.satelliteCode);
            return;
          }
          // 父组件明确指定了卫星但反查不到（极端：卫星已被删除/同步未完成）。
          // 不再盲目回退到「第一颗卫星」——否则会把内部参数树、规则回显都搞错，
          // 也可能让 BasicFields 与父组件 editorSatelliteCode 状态不一致。
          // 保留 selectedSatelliteId 为空，由后续参数加载 effect 走空值分支。
          return;
        }
        // 无外部 code 注入时（page 模式新增/复制场景），保留原行为：自动选第一颗。
        if (list.length > 0 && !selectedSatelliteId) {
          setSelectedSatelliteId(list[0].id);
          setSelectedSatelliteCode(list[0].satelliteCode);
        }
      })
      .finally(() => setDataLoading(false));
    // 依赖 initialSatelliteCode：当父组件异步注入或切换卫星时能再次尝试反查。
    // selectedSatelliteId 仅用于「无外部 code 时的首次默认选中」守卫，避免无限循环。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialSatelliteCode, initialSatellites]);

  useEffect(() => {
    if (!selectedSatelliteId) {
      setPackages([]);
      setParams([]);
      return;
    }
    // 编辑场景：父组件已按「先参数树、后规则详情」的顺序预加载过同一颗卫星的参数，
    // 这里直接复用，不再重复请求 /platform/satellites/{id}/tree。
    // 只有 initialSatelliteId 与当前 selectedSatelliteId 完全一致时才命中
    // （用户在弹窗内切换卫星后两者必然不同，走下面的正常拉取分支）。
    // 用 String() 归一比较：卫星 ID 是雪花 ID，后端各接口可能给 string / number，
    // 直接 === 会因类型不同（"137…" vs 137…）误判为「换了卫星」而重复拉一次树。
    if (
      initialSatelliteId &&
      String(selectedSatelliteId) === String(initialSatelliteId) &&
      initialPackages &&
      initialParams
    ) {
      setPackages(initialPackages);
      setParams(initialParams);
      return;
    }
    setDataLoading(true);
    // 一次拿到整棵「包→参数」树（替代旧的 listPackages + 逐包 listParams 的 N+1 调用）。
    getSatelliteTree(selectedSatelliteId)
      .then((tree) => {
        const flat = flattenSatelliteTree(tree);
        setPackages(flat.packages);
        setParams(flat.params);
      })
      .catch((err: any) => {
        message.error(err?.message ?? '加载卫星参数树失败');
        setPackages([]);
        setParams([]);
      })
      .finally(() => setDataLoading(false));
  }, [selectedSatelliteId, initialSatelliteId, initialPackages, initialParams]);

  // 把所有遥测参数聚合成左侧可用集合（按 code 索引）
  const paramsByCode = useMemo(() => {
    const map: Record<string, ParamListItem> = {};
    params.forEach((p) => {
      map[p.paraCode] = p;
    });
    return map;
  }, [params]);

  // 把参数按包分组，供 Cascader 二级菜单使用：
  //   - 第一层：遥测包（label = packageName（packageCode））
  //   - 第二层：遥测参数（label = paraName（paraCode），按 paraCode 升序）
  // Cascader 的 value 取 paraCode（扁平字符串），与 Condition.leftCode 类型保持兼容。
  const cascaderOptions = useMemo(() => {
    const code2Package = new Map<string, string>();
    params.forEach((p) => code2Package.set(p.paraCode, p.packageId));
    const groups = new Map<string, PackageListItem & { params: ParamListItem[] }>();
    packages.forEach((p) => {
      groups.set(p.id, { ...p, params: [] });
    });
    // 未绑定到任何包（或包被删）的参数归入 "__others__" 兜底组，避免丢失。
    let others: ParamListItem[] = [];
    params.forEach((p) => {
      const g = groups.get(p.packageId);
      if (g) g.params.push(p);
      else others.push(p);
    });
    if (others.length > 0) {
      groups.set('__others__', {
        id: '__others__',
        satelliteId: '',
        satelliteCode: '',
        packageName: '未分组参数',
        packageCode: 'OTHERS',
        source: 0,
        paramCount: others.length,
        createAt: '',
        updateAt: '',
        params: others,
      });
    }
    return Array.from(groups.values())
      .map((g) => ({
        ...g,
        params: [...g.params].sort((a, b) =>
          a.paraCode < b.paraCode ? -1 : a.paraCode > b.paraCode ? 1 : 0,
        ),
      }))
      .map((g) => ({
        value: g.id,
        label: `${g.packageName}（${g.packageCode}）`,
        children: g.params.map((p) => ({
          value: p.paraCode,
          label: `${p.paraName}（${p.paraCode}）`,
        })),
      }));
    // code2Package 仅作为类型提示保留；Cascader 实际只关心 paraCode。
    void code2Package;
  }, [packages, params]);

  // 给定 paraCode，查找其在 Cascader 中的父 packageId（用于回显）。
  // 注意：cascaderOptions 里的二级 value 形如 `${pkgId}/${paraCode}` 不会发生，
  // 这里直接通过 packageId 字段匹配；找不到时回退到 "__others__"。
  function findPkgIdByCode(code: string): string {
    if (!code) return '';
    const hit = cascaderOptions.find((g: any) =>
      (g.children || []).some((ch: any) => ch.value === code),
    );
    return hit ? String(hit.value) : '__others__';
  }

  // Cascader 自定义搜索：递归匹配 label 中的子串（中英文都能命中）。
  const cascaderFilter = (inputValue: string, path: Array<{ label: string }>): boolean =>
    path.some((node) => (node.label || '').toLowerCase().includes((inputValue || '').toLowerCase()));

  // 规则树：编辑/复制场景下由父组件注入；独立页面场景使用默认「任一满足 + 一个空条件」。
  // 重要约束：
  //   - 后端 Validator 要求 GROUP 至少 1 个子节点（empty children → 400），
  //     所以默认不能是空 group，会让"保存草稿"直接被后端拒。
  //   - 弹窗场景（mode=modal）下，由父组件 JudgeRuleListPage 通过 treeResetVersion 触发重建，
  //     重建时 initialRuleTree = undefined，走默认分支。
  //   - 上面 autoFillFirstCode=false 保证：默认占位条件的 leftCode **不会**自动
  //     被新卫星的第一个参数填充，避免"切换卫星 → 条件结构被偷换"造成的视觉困惑。
  //   - 用户看到的就是"主条件组 + 1 个 leftCode 为空的条件 + 提示文案"，
  //     需要主动选择参数；提交时若 leftCode 仍空，后端 Validate 会拦下。
  const [ruleTree, setRuleTree] = useState<Node>(() => {
    if (initialRuleTree) return JSON.parse(JSON.stringify(initialRuleTree));
    return makeGroup('any', [makeCondition({ leftCode: '' })]);
  });

  // 回显校正标志（兜底）：编辑/复制场景下若参数列表仍是异步加载的，
  // 挂载时 ruleTree 已注入但 Cascader 的 options 还未就绪，
  // findPkgIdByCode 会回退到 "__others__"（不在 options 内）导致
  // 参数「未勾选」、设定值「未填入」的假象。
  // 因此在参数首次就绪后，用 initialRuleTree 重建一次 ruleTree，
  // 使 Cascader 能正确匹配并回显；仅校正一次，避免覆盖用户后续编辑。
  // 正常路径下父组件已预加载参数（见 initialSatelliteId 注释），这里相当于空转。
  const echoCorrectedRef = React.useRef<boolean>(false);
  useEffect(() => {
    if (echoCorrectedRef.current) return;
    if (!initialRuleTree) return;
    if (!params || params.length === 0) return;
    echoCorrectedRef.current = true;
    setRuleTree(JSON.parse(JSON.stringify(initialRuleTree)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [params]);

  // 基础字段：同理支持注入；未传时使用 HTML 原稿默认值。
  const [ruleCode, setRuleCode] = useState(initialBasicInfo?.ruleCode ?? 'RULE_TEMP_ALARM_001');
  const [ruleName, setRuleName] = useState(initialBasicInfo?.ruleName ?? '温度与状态组合判读');

  // 第一个参数 code（用于参数加载完成后自动填充首个条件的 leftCode）
  const firstCode = useMemo(() => Object.keys(paramsByCode)[0] ?? '', [paramsByCode]);

  // 当参数列表首次就绪时（拉到了第一条），自动填充首个条件的 leftCode。
  // 关键限制：
  //   - 仅独立页面模式（mode=page）且 initialRuleTree 未注入时生效；
  //   - 弹窗模式（mode=modal）下禁用此自动填充，因为弹窗里切换卫星时
  //     `treeResetVersion` 会让本组件用空 ruleTree 重挂载；如果这里再把
  //     新卫星的第一个参数塞回 leftCode，会把条件结构悄悄改成
  //     "新卫星首参 + 默认算子"，造成「切换卫星后判读条件被偷换」，
  //     这正是用户报"目标卫星切换后组合业务条件闪烁/不清楚"的根因。
  //   - 弹窗场景下用户需要主动从参数列表挑选参数。
  const autoFillFirstCode = mode === 'page' && !initialRuleTree;
  useEffect(() => {
    if (!autoFillFirstCode) return;
    if (!firstCode) return;
    if (ruleTree.type !== 'group') return;
    const root = ruleTree;
    if (
      root.children.length === 1 &&
      root.children[0].type === 'condition' &&
      !root.children[0].leftCode
    ) {
      const next: Node = JSON.parse(JSON.stringify(root));
      if (next.type !== 'group') return;
      const firstChild = next.children[0];
      if (firstChild.type !== 'condition') return;
      // 不可变更新第一个条件的 leftCode，避免直接 mutate tree
      const newChildren: Array<Condition | Group> = [
        { ...firstChild, leftCode: firstCode },
        ...next.children.slice(1),
      ];
      const nextRoot: Node = { ...next, children: newChildren };
      setRuleTree(nextRoot);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [firstCode, autoFillFirstCode]);

  const refreshTree = (mut: (root: Node) => void) => {
    const next: Node = JSON.parse(JSON.stringify(ruleTree));
    // 防御：脏数据（保存过的历史 tree 可能在某些 group 上缺 children 字段），
    // mutate 之前把所有 group.children 归一为数组，避免 push 报 undefined。
    const normalize = (n: Node) => {
      if (n.type === 'group' && !Array.isArray(n.children)) n.children = [];
      if (n.type === 'group' && Array.isArray(n.children)) n.children.forEach(normalize);
    };
    normalize(next);
    mut(next);
    setRuleTree(next);
    // 把最新规则树同步给父组件（弹窗场景使用）；未提供回调时静默。
    onTreeChange?.(next, {
      ruleCode,
      ruleName,
    });
  };

  // 暴露基础字段变更通知：弹窗场景下，RuleDesigner 内部的 2 个基础字段（ruleCode / ruleName）
  // 变化时，主动同步给父组件，让父组件拿到最新值。
  React.useEffect(() => {
    onTreeChange?.(ruleTree, {
      ruleCode,
      ruleName,
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ruleTree, ruleCode, ruleName]);

  const onTemplate = (kind: 'threshold' | 'all' | 'mixed') => {
    if (kind === 'threshold') {
      const first = Object.keys(paramsByCode)[0] ?? '';
      setRuleTree(makeGroup('all', [makeCondition({ leftCode: first, operator: 'gte', params: { v01: '80' } })]));
    } else if (kind === 'all') {
      const codes = Object.keys(paramsByCode);
      const a = codes[0] ?? '';
      const b = codes[1] ?? a;
      setRuleTree(
        makeGroup('all', [
          makeCondition({ leftCode: a, operator: 'gte', params: { v01: '80' } }),
          makeCondition({ leftCode: b, operator: 'in_values', params: { v01: '1' } }),
        ]),
      );
    } else {
      const codes = Object.keys(paramsByCode);
      const a = codes[0] ?? '';
      const b = codes[1] ?? a;
      const c = codes[2] ?? b;
      setRuleTree(
        makeGroup('any', [
          makeCondition({ leftCode: a, operator: 'in_values', params: { v01: '10' } }),
          makeGroup('all', [
            makeCondition({ leftCode: b, operator: 'in_values', params: { v01: '1' } }),
            makeCondition({ leftCode: c, operator: 'in_values', params: { v01: '2' } }),
          ]),
        ]),
      );
    }
  };

  // 渲染一组条件
  const renderGroup = (g: Group, isRoot: boolean, root: Node): React.ReactNode => {
    // 防御：后端回显的草稿/发布树可能在某条路径上缺 group.children。
    if (!g) return null;
    const childList = Array.isArray(g.children) ? g.children : [];
    const content =
      childList.length === 0 ? (
        <div className="rd-empty">这个条件组还是空的，请添加一个条件。</div>
      ) : (
        childList.map((c, idx) =>
          c.type === 'group' ? (
            <React.Fragment key={c.id || `c-${idx}`}>{renderGroup(c, false, root)}</React.Fragment>
          ) : (
            <React.Fragment key={c.id || `c-${idx}`}>{renderCondition(c, idx + 1)}</React.Fragment>
          ),
        )
      );

    return (
      <section className={`rd-group ${isRoot ? 'root' : 'nested'}`} key={g.id}>
        <div className="rd-group-head">
          <div className="rd-group-title">
            <span className="rd-group-icon">{isRoot ? '主' : '组'}</span>
            <div>
              <strong>{isRoot ? '主条件组' : '嵌套条件组'}</strong>
              <div className="rd-hint">组内条件需要如何组合？</div>
            </div>
            <div className="rd-connector">
              <button
                className={g.connector === 'all' ? 'active' : ''}
                onClick={() =>
                  refreshTree((r) => {
                    const t = findNode(r, g.id) as Group | null;
                    if (t) t.connector = 'all';
                  })
                }
              >
                全部满足
              </button>
              <button
                className={g.connector === 'any' ? 'active' : ''}
                onClick={() =>
                  refreshTree((r) => {
                    const t = findNode(r, g.id) as Group | null;
                    if (t) t.connector = 'any';
                  })
                }
              >
                任一满足
              </button>
            </div>
          </div>
          <div style={{ display: 'flex', gap: 7, flexWrap: 'wrap' }}>
            {!isRoot && (
              <Button
                size="small"
                style={{ borderColor: '#fecaca', color: C.red, background: C.redSoft }}
                onClick={() =>
                  refreshTree((r) => {
                    deleteNode(r, g.id);
                  })
                }
              >
                删除此组
              </Button>
            )}
          </div>
        </div>
        <div>{content}</div>
        <div className="rd-add-row">
          <Button
            size="small"
            style={{ borderColor: '#bfdbfe', background: C.primarySoft, color: C.primaryDark }}
              onClick={() =>
                refreshTree((r) => {
                  const t = findNode(r, g.id) as Group | null;
                  if (t) {
                    // 防御：脏数据（后端旧版存了 children=null）会被
                    // renderGroup 渲染期归一化，但 setState 时仍按原引用改，
                    // 因此这里再保一次，避免 push 报 undefined。
                    if (!Array.isArray(t.children)) t.children = [];
                    t.children.push(makeCondition({ leftCode: Object.keys(paramsByCode)[0] ?? '' }));
                  }
                })
              }
          >
            ＋ 添加条件
          </Button>
          <Button
            size="small"
            onClick={() =>
              refreshTree((r) => {
                const t = findNode(r, g.id) as Group | null;
                if (t) {
                  if (!Array.isArray(t.children)) t.children = [];
                  t.children.push(
                    makeGroup('all', [
                      makeCondition({ leftCode: Object.keys(paramsByCode)[0] ?? '' }),
                      makeCondition({ leftCode: Object.keys(paramsByCode)[1] ?? '', operator: 'in_values', params: { v01: '1' } }),
                    ]),
                  );
                }
              })
            }
          >
            ＋ 添加条件组
          </Button>
        </div>
      </section>
    );
  };

  const renderCondition = (c: Condition, index: number): React.ReactNode => {
    const paramSpecs = PARAM_SPEC[c.operator] || [];
    return (
      <div className="rd-cond-row" key={c.id}>
        <div className="rd-cond-index">{index}</div>
        {/* 参数选择（按包分组，二级 Cascader） */}
        <Cascader
          value={c.leftCode ? [findPkgIdByCode(c.leftCode), c.leftCode] : []}
          onChange={(vs) => {
            const v = Array.isArray(vs) && vs.length > 0 ? String(vs[vs.length - 1]) : '';
            refreshTree((r) => {
              const t = findNode(r, c.id) as Condition | null;
              if (t) t.leftCode = v;
            });
          }}
          placeholder="选择参数"
          showSearch={{ filter: cascaderFilter }}
          options={cascaderOptions}
          style={{ width: '100%' }}
          changeOnSelect={false}
        />
        {/* 算子：二级 Cascader（父类 → 具体算子） */}
        <Cascader
          value={[findOperatorParent(c.operator), c.operator]}
          onChange={(vs) => {
            const v = Array.isArray(vs) && vs.length > 0 ? String(vs[vs.length - 1]) : '';
            if (!v) return;
            refreshTree((r) => {
              const t = findNode(r, c.id) as Condition | null;
              if (!t) return;
              t.operator = v as Operator;
              // 切换算子时按新算子重置 params 键集合（保留用户已填的键的值）。
              const newSpec = PARAM_SPEC[v as Operator] || [];
              const next: OperatorParams = {};
              newSpec.forEach((d) => {
                const old = (t.params as any)[d.key];
                if (typeof old === 'string') next[d.key] = old;
                else next[d.key] = '';
              });
              t.params = next;
            });
          }}
          placeholder="选择算子"
          options={OPERATOR_GROUPS.map((g) => ({
            value: g.parent,
            label: g.parent,
            children: g.children.map((c) => ({ value: c.value, label: c.label })),
          }))}
          style={{ minWidth: 180 }}
          changeOnSelect={false}
        />
        {/* 右值区：按算子动态渲染对应 v0x 输入框；无入参算子显示提示 */}
        <div style={{ minWidth: 220, display: 'flex', flexWrap: 'wrap', gap: 6 }}>
          {paramSpecs.length === 0 ? (
            <span style={{ color: C.muted, fontSize: 12, alignSelf: 'center' }}>
              该算子无需入参
            </span>
          ) : (
            paramSpecs.map((def) => {
              const isValueList =
                c.operator === 'in_values' || c.operator === 'not_in_values';
              if (isValueList) {
                // 状态类：可输入 + 可多选的下拉框；输入或粘贴后程序按英文逗号拼接写入 v01。
                const currentList = String(c.params[def.key] ?? '')
                  .split(',')
                  .map((x) => x.trim())
                  .filter((x) => x !== '');
                return (
                  <Select
                    key={def.key}
                    mode="tags"
                    style={{ minWidth: 240, flex: 1 }}
                    placeholder={def.placeholder}
                    // 把 addonBefore 文案作为外置 label 渲染（Cascader 同款做法）。
                    value={currentList}
                    tokenSeparators={[',', '，', ' ', '\n']}
                    onChange={(vals) => {
                      const list = (vals as string[])
                        .map((x) => String(x).trim())
                        .filter((x) => x !== '');
                      const joined = list.join(',');
                      refreshTree((r) => {
                        const t = findNode(r, c.id) as Condition | null;
                        if (!t) return;
                        (t.params as any)[def.key] = joined;
                      });
                    }}
                    // 不允许从下拉里选已有 option（状态类没有枚举源）；只允许手动输入 tag。
                    options={[]}
                  />
                );
              }
              return (
                <Input
                  key={def.key}
                  value={c.params[def.key] ?? ''}
                  onChange={(e) =>
                    refreshTree((r) => {
                      const t = findNode(r, c.id) as Condition | null;
                      if (!t) return;
                      (t.params as any)[def.key] = e.target.value;
                    })
                  }
                  placeholder={def.placeholder}
                  addonBefore={def.label}
                  style={{ width: 180 }}
                />
              );
            })
          )}
        </div>
        <Button
          size="small"
          style={{
            width: 32,
            height: 32,
            padding: 0,
            borderColor: '#fecaca',
            color: C.red,
            background: C.redSoft,
            fontWeight: 700,
            fontSize: 14,
            lineHeight: 1,
          }}
          onClick={() =>
            refreshTree((r) => {
              deleteNode(r, c.id);
            })
          }
          title="删除条件"
        >
          ×
        </Button>
      </div>
    );
  };

  // 发布 JSON 预览：按需求精简 —— 只保留业务核心字段（不含 priority/missingDataPolicy/slots，
  // 也不含可读源码表达式 / 固定槽位执行表达式）。
  // 发布 JSON 与后端 judge_rule_revision.rule_tree_json 完全一致：
  // 即 def.RuleTree（不带 ruleCode / ruleName / engineType 外层包装）。
  // 这样「复制当前 JSON」→「从剪贴板导入 JSON」可形成完整闭环。
  const payloadPreview = useMemo(
    () => JSON.stringify(ruleTree, null, 2),
    [ruleTree],
  );

  // 复制当前 JSON：把 payloadPreview 写到剪贴板。不可用时通过 textarea + execCommand 兜底。
  const onCopyJson = async () => {
    const text = payloadPreview;
    try {
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      const cb = (navigator as any).clipboard;
      if (cb && typeof cb.writeText === 'function') {
        await cb.writeText(text);
        message.success('已复制当前 JSON 到剪贴板');
        return;
      }
    } catch {
      /* 走兜底 */
    }
    // 兜底：临时 textarea + execCommand('copy')，兼容旧浏览器 / 非 HTTPS 环境
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try {
      const ok = document.execCommand('copy');
      message.success(ok ? '已复制当前 JSON 到剪贴板' : '复制失败，请手动复制');
    } catch {
      message.error('当前浏览器不支持自动复制，请手动复制');
    } finally {
      document.body.removeChild(ta);
    }
  };

  // 从剪贴板导入 JSON：解析后回填基本信息与规则树。
  // 业务约束（必须遵守，不能改）：
  //   1. 规则编码（ruleCode）是稳定身份，**只读**，永远不允许被 JSON 覆盖；
  //      弹窗模式下由「1. 规则基本信息」的 BasicFields 表单维护。
  //   2. 规则名称（ruleName）可同步：JSON 里有则同步到内部 state 与父组件（弹窗的 BasicFields）。
  //   3. 规则树（ruleTree）必须**完全覆盖**当前条件树：
  //      - 不在原 tree 上做"追加"；
  //      - 不会保留任何默认空条件；
  //      - 子节点 id 必须重新生成，避免 React key 碰撞；
  //      - 这是「覆盖原 JSON 并根据 JSON 初始化组合条件」的真正含义。
  //   4. 解析/类型校验失败 → 报错并整体返回 false，不动现有 tree（防误删）。
  //   5. 设置完 state 后主动调一次 onTreeChange，让弹窗父组件 latestTreeRef 同步到最新 tree。
  const regenerateIds = (n: any): any => {
    if (!n || typeof n !== 'object') return n;
    const next: any = { ...n };
    if (typeof next.type !== 'string') return next;
    const tLower = next.type.toLowerCase();
    if (tLower === 'group') {
      next.id = uid('group');
      next.type = 'group';
      // 兼容后端结构：group.children → top-level children。
      // 后端 group.connector 也归一为小写，并把 connector 提到顶层（与前端 Group 类型一致）。
      if (next.group && typeof next.group === 'object') {
        if (typeof next.group.connector === 'string') {
          next.connector = next.group.connector.toLowerCase();
        }
        if (Array.isArray(next.group.children)) {
          next.children = next.group.children.map(regenerateIds);
        }
      }
      // 顶层 children 兜底
      if (Array.isArray(next.children)) {
        next.children = next.children.map(regenerateIds);
      } else {
        next.children = [];
      }
      // 删除冗余的 group 字段（前端结构不使用）
      delete next.group;
    } else if (tLower === 'condition') {
      next.id = uid('condition');
      next.type = 'condition';
      // 后端 condition 嵌套在 condition 字段下，前端条件树扁平化（直接挂在节点上）。
      const c: any = next.condition && typeof next.condition === 'object' ? next.condition : {};
      // 算子统一小写（与后端 CompareOperator 一致）。
      if (typeof c.operator === 'string') {
        next.operator = c.operator.toLowerCase();
      }
      // 左操作数：仅取 parameterCode（accessType 已删除）。
      if (c.left && typeof c.left === 'object') {
        next.leftCode = c.left.parameterCode || '';
      }
      // 入参：把 c.params 原样透传；缺失键补空串，便于 UI 后续按算子补全。
      const spec = PARAM_SPEC[next.operator as Operator] || [];
      const incomingParams = (c.params && typeof c.params === 'object') ? c.params : {};
      const merged: OperatorParams = {};
      spec.forEach((d) => {
        const v = (incomingParams as any)[d.key];
        merged[d.key] = v !== undefined && v !== null ? String(v) : '';
      });
      next.params = merged;
      // 删除冗余的 condition 字段（前端结构不使用嵌套）
      delete next.condition;
    }
    return next;
  };

  const normalizeImportedTree = (raw: any): any => {
    // 规则树合法形态：根节点 type 必须为 'group' / 'condition'（前端小写）
    // 或 'GROUP' / 'CONDITION'（后端大写，从外部工具复制的场景）。
    // 这里大小写不敏感，统一识别。
    if (!raw || typeof raw !== 'object') return null;
    if (typeof raw.type !== 'string') return null;
    const t = raw.type.toLowerCase();
    if (t === 'group' || t === 'condition') return raw;
    return null;
  };

  const applyImportedJson = (parsed: any): boolean => {
    // 1) 规则编码：业务规则——只读，不允许任何来源覆盖。
    //    不论 JSON 是否提供 ruleCode，都不动内部 state，也不下发给父组件。

    // 2) 规则名称：JSON 提供则同步（用于 BasicFields 弹窗面板回填）；
    //    未提供则保留当前 ruleName，不强行写空。
    const nextRuleName = typeof parsed.ruleName === 'string' ? parsed.ruleName : ruleName;
    if (nextRuleName !== ruleName) setRuleName(nextRuleName);

    // 3) 规则树：必须「完全覆盖」原内容。
    //
    // 兼容两种 JSON 形态：
    //   A. 包装结构：{ ruleCode?, ruleName?, ruleTree: {...} } —— CreateRuleReq / UpdateRuleReq 格式；
    //   B. 纯 tree：{ id, type:'group'|'condition', ... } —— 即 payloadPreview / 后端 RuleTree 的格式。
    // 页面「复制当前 JSON」按钮复制的是 B 形态（前端 ruleTree 的 JSON.stringify 输出），
    // 所以这里必须同时识别 B，否则用户复制 + 导入会走到「没传 ruleTree」分支被误清空。
    let rawTree: any = null;
    if ('ruleTree' in parsed && parsed.ruleTree && typeof parsed.ruleTree === 'object') {
      rawTree = parsed.ruleTree;
    } else if (
      parsed &&
      typeof parsed === 'object' &&
      typeof parsed.type === 'string' &&
      (parsed.type.toLowerCase() === 'group' || parsed.type.toLowerCase() === 'condition')
    ) {
      // 纯 tree：parsed 本身就是规则树。
      rawTree = parsed;
    }

    if (rawTree) {
      const normalized = normalizeImportedTree(rawTree);
      if (!normalized) {
        message.error('ruleTree 字段格式不正确：根节点必须是 group 或 condition');
        return false;
      }
      const cloned = regenerateIds(JSON.parse(JSON.stringify(normalized)));
      setRuleTree(cloned);
      // 主动同步给父组件（弹窗模式下后续保存依赖 latestTreeRef）。
      // 注意：basicInfo.ruleCode 透传当前内部值，但父组件应只读处理。
      onTreeChange?.(cloned, { ruleCode, ruleName: nextRuleName });
      message.success('已从 JSON 覆盖并按 JSON 初始化组合条件');
      return true;
    }

    // 没传 ruleTree 且解析不到纯 tree：清空为默认空条件组，并明确告知用户。
    const empty = makeGroup('any', [makeCondition({ leftCode: '' })]);
    setRuleTree(empty);
    onTreeChange?.(empty, { ruleCode, ruleName: nextRuleName });
    message.warning('JSON 中未包含 ruleTree（也没有可识别的规则树），已清空原有条件，请重新组合');
    return true;
  };

  const parseAndApplyImportedJson = (raw: string) => {
    let parsed: any;
    try {
      parsed = JSON.parse(raw);
    } catch (e: any) {
      message.error(`JSON 解析失败：${e?.message || '未知错误'}`);
      return false;
    }
    if (!parsed || typeof parsed !== 'object') {
      message.error('JSON 根节点必须是对象');
      return false;
    }
    return applyImportedJson(parsed);
  };

  const onImportFromClipboard = async () => {
    try {
      // 优先走剪贴板 API（带权限校验 + try/catch）
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      const cb = (navigator as any).clipboard;
      if (cb && typeof cb.readText === 'function') {
        const text: string = await cb.readText();
        if (!text) {
          message.warning('剪贴板为空');
          return;
        }
        parseAndApplyImportedJson(text);
        return;
      }
    } catch {
      // 权限拒绝 / API 不可用 → 走兜底 textarea
    }
    // 兜底：弹出 textarea 让用户手动粘贴
    const text = window.prompt(
      '当前浏览器禁止直接读取剪贴板，请手动粘贴 JSON 内容：',
    );
    if (text) parseAndApplyImportedJson(text);
  };

return (
    <div className="rd-page" style={{ padding: 4 }}>
      {/* 目标卫星选择：聚焦参数集 — 仅独立页面模式显示（弹窗模式由外层处理） */}
        {mode === 'page' && (
          <section className="rd-panel" style={{ marginBottom: 18 }}>
            <div className="rd-panel-header">
              <h2>0. 选择目标卫星（用于加载参数集）</h2>
              <span className="rd-pill">{params.length} 个参数可选</span>
            </div>
            <div className="rd-panel-body">
              <Space wrap>
                <span style={{ color: C.muted }}>目标卫星：</span>
                <Select
                  value={selectedSatelliteId}
                  onChange={(v) => {
                    setSelectedSatelliteId(v);
                    const hit = satellites.find((s) => s.id === v);
                    const code = hit?.satelliteCode ?? '';
                    setSelectedSatelliteCode(code);
                    onSatelliteCodeChange?.(code);
                  }}
                  placeholder="选择卫星"
                  loading={dataLoading}
                  style={{ width: 360 }}
                  options={satellites.map((s) => ({
                    value: s.id,
                    label: `${s.satelliteName}（${s.satelliteCode}）`,
                  }))}
                  showSearch
                  optionFilterProp="label"
                />
                <Typography.Text type="secondary">
                  {packages.length} 个包 · 当前已加载 {params.length} 个参数
                </Typography.Text>
              </Space>
              {satellites.length === 0 && !dataLoading && (
                <Alert
                  style={{ marginTop: 12 }}
                  type="warning"
                  showIcon
                  message="PG 中尚无卫星基础数据"
                  description="请先在「判读中心 → 卫星同步日志」执行模拟同步。"
                />
              )}
            </div>
          </section>
        )}

        {/* 1. 规则基本信息 — 仅独立页面模式显示，弹窗模式由外层 BasicFields 处理 */}
        {mode === 'page' && (
          <section className="rd-panel">
            <div className="rd-panel-header">
              <h2>1. 规则基本信息</h2>
              <div className="rd-template-strip">
                <Button size="small" onClick={() => onTemplate('threshold')}>单参数阈值</Button>
                <Button size="small" onClick={() => onTemplate('all')}>全部满足</Button>
                <Button size="small" onClick={() => onTemplate('mixed')}>组合条件示例</Button>
              </div>
            </div>
            <div className="rd-panel-body rd-basic-grid">
              <div className="rd-field">
                <label>规则编码</label>
                <Input value={ruleCode} onChange={(e) => setRuleCode(e.target.value)} />
              </div>
              <div className="rd-field">
                <label>规则名称</label>
                <Input value={ruleName} onChange={(e) => setRuleName(e.target.value)} />
              </div>
            </div>
          </section>
        )}

        {/* 工作区：左侧条件树 + 右侧检查与试运行 */}
        <section className="rd-workspace">
          <section className="rd-panel">
            <div className="rd-panel-header">
              <div>
                <h2>2. 组合业务条件</h2>
                <div className="rd-hint">每个条件都是一句业务判断；条件组用于表达「全部满足」或「任一满足」。</div>
              </div>
              <span className="rd-pill">无需编写表达式</span>
            </div>
            <div className="rd-canvas">
              {Object.keys(paramsByCode).length === 0 ? (
                <div className="rd-empty">尚未加载参数。请先在上方选择目标卫星。</div>
              ) : (
                renderGroup(ruleTree as Group, true, ruleTree)
              )}
            </div>
            {!firstCode && (
              <div className="rd-hint" style={{ padding: '0 18px 18px' }}>
                <Tooltip title="从 PG 拉取当前选中卫星的遥测包与参数">
                  <Tag color="blue">参数说明</Tag>
                </Tooltip>
                参数列表为空时，仅能构建空模板；请等待数据加载完成。
              </div>
            )}
          </section>

          <aside className="rd-panel">
            <div className="rd-panel-header">
              <h2>3. 检查与导入</h2>
            </div>
            <div className="rd-panel-body">
              <div className="rd-preview-card">
                <h3>判读条件</h3>
                <div className="rd-sentence">{naturalNode(ruleTree, paramsByCode) || '尚未添加条件。'}</div>
              </div>
              <div style={{ border: `1px solid ${C.line}`, borderRadius: 12, overflow: 'hidden', background: '#fff' }}>
                <div
                  style={{
                    padding: '12px 13px',
                    fontWeight: 700,
                    fontSize: 13,
                    background: '#f8fafc',
                    borderBottom: `1px solid ${C.line}`,
                  }}
                >
                  发布 JSON
                </div>
                <div style={{ padding: 12, display: 'grid', gap: 12 }}>
                    <pre
                      style={{
                        margin: 0,
                        borderRadius: 10,
                        background: '#0f172a',
                        color: '#e2e8f0',
                        padding: 12,
                        overflow: 'auto',
                        whiteSpace: 'pre-wrap',
                        font: '12px/1.6 SFMono-Regular, Consolas, monospace',
                        maxHeight: 240,
                      }}
                    >
                      {payloadPreview}
                    </pre>
                  <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                    <Button size="small" onClick={onImportFromClipboard}>
                      从剪贴板导入 JSON
                    </Button>
                    <Button size="small" onClick={onCopyJson}>
                      复制当前 JSON
                    </Button>
                  </div>
                </div>
              </div>

            </div>
          </aside>
      </section>
    </div>
  );
};
export default RuleDesigner;



/**
 * 独立页面外壳：菜单「卫星基础信息 → 遥测参数判读」直接进入设计器时，
 * 用 ProLayout 的 PageContainer 包裹；弹窗场景下直接使用 <RuleDesigner />。
 */
const RuleDesignerPage: React.FC = () => (
  <PageContainer
    header={{
      title: '遥测参数判读',
      subTitle: '像填写表单一样组合条件，无需编写表达式。',
    }}
  >
    <RuleDesigner mode="page" />
  </PageContainer>
);

export { RuleDesignerPage };