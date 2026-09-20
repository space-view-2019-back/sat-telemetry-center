/**
 * 故障处置配置 - 条件树纯逻辑（conditionModel.ts）
 *
 * 逐函数移植自参考产物 fault_disposal_flow_config_vertical_plus_v17_yaml_preview.html
 * 的条件系统（约 2443–3260 行）。所有函数保持与 HTML 完全一致的行为与文案，
 * 仅去掉 DOM 依赖，供画布 / 属性面板 / 预览三处共用。
 */

import type {
  ConditionConfig,
  ConditionGroup,
  ConditionLeaf,
  ConditionNode,
  ConditionOperator,
  RawCondition,
} from './types';

/* ------------------------------------------------------------------ *
 * 选项常量
 * ------------------------------------------------------------------ */

export interface SignalChoice {
  code: string;
  path: string;
}

/** 指令组预设（与 HTML 的 commands 常量一致，运行期可追加「AI解析导入」）。 */
export const COMMAND_GROUPS: Record<string, string[]> = {
  指令组A: ['D3_授时模式设置指令', 'D4_授时模式设置指令'],
  指令组B: ['B3_短报文一体机配电控制', 'B4_北斗短报文通信设置'],
};

/** 读取指令组（含解析导入追加的分组）。 */
export function getCommandGroups(): Record<string, string[]> {
  return COMMAND_GROUPS;
}

/** 解析导入的指令名自动登记到「AI解析导入」分组（等价于 HTML 的 registerImportedCommandName）。 */
export function registerImportedCommandName(displayName: string): string {
  const group = 'AI解析导入';
  if (!COMMAND_GROUPS[group]) COMMAND_GROUPS[group] = [];
  const name = String(displayName || '未命名指令').trim() || '未命名指令';
  if (!COMMAND_GROUPS[group].includes(name)) COMMAND_GROUPS[group].push(name);
  return group;
}

/** 拆分「代号_名称」展示名。 */
export function splitCommandDisplayName(commandName: string): { code: string; name: string } {
  const raw = String(commandName || '').trim();
  const match = raw.match(/^([^_]+)_(.+)$/);
  return match
    ? { code: match[1], name: match[2] }
    : { code: '', name: raw || '未命名指令' };
}

/** 遥测参数预设（固定 5 项）。 */
export const conditionSignalOptions: SignalChoice[] = [
  { code: 'AD001', path: 'AD_模拟量遥测包/AD001_星务接口板工作电流' },
  { code: 'AD002', path: 'AD_模拟量遥测包/AD002_CPU板工作电流' },
  { code: 'AD003', path: 'AD_模拟量遥测包/AD003_载荷板工作电流' },
  { code: 'TEMP01', path: '温度遥测包/TEMP01_舱内温度' },
  { code: 'VOLT01', path: '电源遥测包/VOLT01_母线电压' },
];

export const conditionOperatorOptions: { value: ConditionOperator; label: string }[] = [
  { value: 'between', label: '阈值类/在范围内' },
  { value: 'notBetween', label: '阈值类/不在范围内' },
  { value: 'gt', label: '阈值类/大于' },
  { value: 'gte', label: '阈值类/大于等于' },
  { value: 'lt', label: '阈值类/小于' },
  { value: 'lte', label: '阈值类/小于等于' },
  { value: 'eq', label: '阈值类/等于' },
  { value: 'notUpdate', label: '变化类/不更新' },
  { value: 'update', label: '变化类/更新' },
];

const RANGE_OPERATORS: ConditionOperator[] = ['between', 'notBetween'];
const SINGLE_VALUE_OPERATORS: ConditionOperator[] = ['gt', 'gte', 'lt', 'lte', 'eq'];

/* ------------------------------------------------------------------ *
 * 构造
 * ------------------------------------------------------------------ */

export function nextConditionId(config: { idSeed: number }): string {
  return 'cond_' + config.idSeed++;
}

export function makeCondition(
  config: { idSeed: number },
  overrides: Partial<ConditionLeaf> = {},
): ConditionLeaf {
  const signal = conditionSignalOptions[0];
  return {
    id: nextConditionId(config),
    type: 'condition',
    signalCode: signal.code,
    signalPath: signal.path,
    operator: 'between',
    min: '0.10',
    max: '0.35',
    value: '0.10',
    ...overrides,
  };
}

export function makeConditionGroup(
  config: { idSeed: number },
  logic: 'AND' | 'OR' = 'AND',
  children: ConditionNode[] = [],
  explicit = true,
): ConditionGroup {
  return {
    id: nextConditionId(config),
    type: 'group',
    logic: logic === 'OR' ? 'OR' : 'AND',
    explicit,
    children,
  };
}

/** 创建默认 / 示例条件配置。 */
export function createConditionConfig(demo: 'default' | 'orAnd' = 'default'): ConditionConfig {
  const config: ConditionConfig = {
    idSeed: 1,
    tree: { id: 'g0', type: 'group', logic: 'AND', explicit: false, children: [] },
    activeConditionId: null,
    pendingFocusConditionId: null,
    integratedFocusId: null,
  };

  if (demo === 'orAnd') {
    config.tree = makeConditionGroup(
      config,
      'OR',
      [
        makeCondition(config, {
          signalCode: 'AD001',
          signalPath: 'AD_模拟量遥测包/AD001_星务接口板工作电流',
          operator: 'gt',
          value: '0.35',
        }),
        makeConditionGroup(
          config,
          'AND',
          [
            makeCondition(config, {
              signalCode: 'TEMP01',
              signalPath: '温度遥测包/TEMP01_舱内温度',
              operator: 'gt',
              value: '45',
            }),
            makeCondition(config, {
              signalCode: 'VOLT01',
              signalPath: '电源遥测包/VOLT01_母线电压',
              operator: 'lt',
              value: '24',
            }),
          ],
          true,
        ),
      ],
      false,
    );
    return config;
  }

  config.tree = makeConditionGroup(
    config,
    'AND',
    [
      makeCondition(config, {
        signalCode: 'AD001',
        signalPath: 'AD_模拟量遥测包/AD001_星务接口板工作电流',
        operator: 'between',
        min: '0.10',
        max: '0.35',
      }),
    ],
    false,
  );
  return config;
}

/** 保证条件配置存在且 tree 已规范化。 */
export function ensureConditionConfig(config?: ConditionConfig | null): ConditionConfig {
  const next: ConditionConfig = config
    ? config
    : createConditionConfig();
  if (!next.tree) next.tree = createConditionConfig().tree;
  next.tree = normalizeConditionTree(next.tree, true, next) as ConditionGroup;
  return next;
}

/* ------------------------------------------------------------------ *
 * 参数选择
 * ------------------------------------------------------------------ */

export function getConditionSignalChoices(node?: ConditionLeaf | null): SignalChoice[] {
  const choices: SignalChoice[] = [...conditionSignalOptions];
  const code = String(node?.signalCode || '').trim();
  if (code && !choices.some((item) => item.code === code)) {
    choices.push({ code, path: node?.signalPath || code });
  }
  return choices;
}

export function applyConditionSignal(node: ConditionLeaf, code: string): void {
  const signal =
    getConditionSignalChoices(node).find((item) => item.code === code) ||
    conditionSignalOptions[0];
  node.signalCode = signal.code;
  node.signalPath = signal.path;
}

/* ------------------------------------------------------------------ *
 * 树遍历 / 规范化
 * ------------------------------------------------------------------ */

export function findConditionNode(
  node: ConditionNode | null | undefined,
  id: string,
): ConditionNode | null {
  if (!node || node.id === id) return node || null;
  if (node.type === 'group') {
    for (const child of node.children) {
      const found = findConditionNode(child, id);
      if (found) return found;
    }
  }
  return null;
}

export function findConditionParent(
  node: ConditionNode | null | undefined,
  id: string,
  parent: ConditionGroup | null = null,
): ConditionGroup | null {
  if (!node) return null;
  if (node.id === id) return parent;
  if (node.type === 'group') {
    for (const child of node.children) {
      const found = findConditionParent(child, id, node);
      if (found) return found;
    }
  }
  return null;
}

function cloneConditionWithNewIds(config: { idSeed: number }, obj: ConditionNode): ConditionNode {
  const cloned: ConditionNode = JSON.parse(JSON.stringify(obj));
  const refresh = (node: ConditionNode) => {
    node.id = nextConditionId(config);
    if (node.type === 'group') node.children.forEach(refresh);
  };
  refresh(cloned);
  return cloned;
}

export function normalizeConditionTree(
  node: ConditionNode | null | undefined,
  isRoot = true,
  config: { idSeed: number } | null = null,
): ConditionNode {
  if (!node) {
    const tempConfig = config || { idSeed: 1 };
    return makeConditionGroup(tempConfig, 'AND', [], false);
  }
  if (node.type !== 'group') return node;

  if (isRoot) {
    node.explicit = false;
  } else if (node.explicit === undefined) {
    node.explicit = true;
  }

  node.children = (node.children || [])
    .map((child) => normalizeConditionTree(child, false, config))
    .filter(Boolean) as ConditionNode[];

  return node;
}

export function simplifyConditionExpressionTree(node: ConditionNode | null): ConditionNode | null {
  if (!node) return null;
  if (node.type === 'condition') return { ...node };

  let children = (node.children || [])
    .map(simplifyConditionExpressionTree)
    .filter(Boolean) as ConditionNode[];

  const flattened: ConditionNode[] = [];
  children.forEach((child) => {
    if (child.type === 'group' && child.logic === node.logic) {
      flattened.push(...child.children);
    } else {
      flattened.push(child);
    }
  });
  children = flattened;

  if (children.length === 1) return children[0];
  return { ...node, children };
}

export function simplifyConditionVisualTree(node: ConditionNode | null): ConditionNode | null {
  if (!node) return null;
  if (node.type === 'condition') return { ...node };
  const children = (node.children || [])
    .map(simplifyConditionVisualTree)
    .filter(Boolean) as ConditionNode[];
  if (node.explicit === false && children.length === 1) return children[0];
  return { ...node, children };
}

/* ------------------------------------------------------------------ *
 * 编辑操作（就地修改传入的 config，调用方负责克隆）
 * ------------------------------------------------------------------ */

export function addConditionByLogic(
  config: ConditionConfig,
  conditionId: string,
  logic: 'AND' | 'OR',
): void {
  const target = findConditionNode(config.tree, conditionId);
  const parent = findConditionParent(config.tree, conditionId);
  if (!target || target.type !== 'condition' || !parent) return;

  const idx = parent.children.findIndex((child) => child.id === conditionId);
  if (idx < 0) return;

  const nextCondition = makeCondition(config);
  config.pendingFocusConditionId = nextCondition.id;

  if (parent.logic === logic) {
    parent.children.splice(idx + 1, 0, nextCondition);
  } else {
    parent.children[idx] = makeConditionGroup(
      config,
      logic,
      [cloneConditionWithNewIds(config, target), nextCondition],
      true,
    );
  }
}

export function deleteConditionTreeNode(config: ConditionConfig, conditionId: string): void {
  if (!config.tree || config.tree.id === conditionId) return;
  const parent = findConditionParent(config.tree, conditionId);
  if (!parent) return;
  parent.children = (parent.children || []).filter((child) => child.id !== conditionId);
  if (config.activeConditionId === conditionId) config.activeConditionId = null;
  config.tree = normalizeConditionTree(config.tree, true, config) as ConditionGroup;
}

/* ------------------------------------------------------------------ *
 * 文本 / 表达式
 * ------------------------------------------------------------------ */

export function conditionValueText(v?: string): string {
  return v === undefined || v === null || v === '' ? '?' : String(v);
}

export function conditionLogicText(logic: 'AND' | 'OR'): string {
  return logic === 'AND' ? '且' : '或';
}

/** 参数短名（取路径最后一段）。 */
export function conditionSignalName(node: ConditionLeaf): string {
  const signal = conditionSignalOptions.find((s) => s.code === node.signalCode);
  const raw = signal ? signal.path : node.signalPath || node.signalCode;
  const parts = String(raw).split('/');
  return parts[parts.length - 1] || node.signalCode;
}

/** 参数完整路径。 */
export function conditionDetail(node: ConditionLeaf): string {
  const signal = conditionSignalOptions.find((s) => s.code === node.signalCode);
  return signal ? signal.path : node.signalPath || node.signalCode;
}

/** 表达式生成。 */
export function conditionNodeToExpr(node: ConditionNode | null): string {
  if (!node) return '';
  if (node.type === 'group') {
    const children = (node.children || []).map(conditionNodeToExpr).filter(Boolean);
    if (!children.length) return '';
    if (children.length === 1) return children[0];
    const joiner = node.logic === 'AND' ? ' && ' : ' || ';
    return '(' + children.join(joiner) + ')';
  }

  const c = node.signalCode;
  switch (node.operator) {
    case 'between':
      return `between(${c},${conditionValueText(node.min)},${conditionValueText(node.max)})`;
    case 'notBetween':
      return `!between(${c},${conditionValueText(node.min)},${conditionValueText(node.max)})`;
    case 'gt':
      return `${c} > ${conditionValueText(node.value)}`;
    case 'gte':
      return `${c} >= ${conditionValueText(node.value)}`;
    case 'lt':
      return `${c} < ${conditionValueText(node.value)}`;
    case 'lte':
      return `${c} <= ${conditionValueText(node.value)}`;
    case 'eq':
      return `${c} == ${conditionValueText(node.value)}`;
    case 'notUpdate':
      return `notUpdate(${c})`;
    case 'update':
      return `isUpdate(${c})`;
    default:
      return `${c}`;
  }
}

/** 中文判读描述（短名）。 */
export function conditionNodeToChineseDesc(node: ConditionNode | null): string {
  if (!node) return '未配置判读条件';

  if (node.type === 'group') {
    const children = (node.children || []).map(conditionNodeToChineseDesc).filter(Boolean);
    if (!children.length) return '未配置判读条件';
    if (children.length === 1) return children[0];
    const joiner = node.logic === 'AND' ? ' 且 ' : ' 或 ';
    return '（' + children.join(joiner) + '）';
  }

  const name = conditionSignalName(node);
  switch (node.operator) {
    case 'between':
      return `${name} 在 ${conditionValueText(node.min)} ~ ${conditionValueText(node.max)} 范围内`;
    case 'notBetween':
      return `${name} 不在 ${conditionValueText(node.min)} ~ ${conditionValueText(node.max)} 范围内`;
    case 'gt':
      return `${name} 大于 ${conditionValueText(node.value)}`;
    case 'gte':
      return `${name} 大于等于 ${conditionValueText(node.value)}`;
    case 'lt':
      return `${name} 小于 ${conditionValueText(node.value)}`;
    case 'lte':
      return `${name} 小于等于 ${conditionValueText(node.value)}`;
    case 'eq':
      return `${name} 等于 ${conditionValueText(node.value)}`;
    case 'notUpdate':
      return `${name} 不更新`;
    case 'update':
      return `${name} 更新`;
    default:
      return `${name} 满足当前条件`;
  }
}

/** 中文描述（完整路径，用于遥测监视）。 */
export function conditionNodeToFullChineseDesc(node: ConditionNode | null): string {
  if (!node) return '未配置遥测监视条件';
  if (node.type === 'group') {
    const children = (node.children || []).map(conditionNodeToFullChineseDesc).filter(Boolean);
    if (!children.length) return '未配置遥测监视条件';
    if (children.length === 1) return children[0];
    return '(' + children.join(node.logic === 'AND' ? ' 且 ' : ' 或 ') + ')';
  }

  const name = conditionDetail(node) || node.signalPath || node.signalCode;
  switch (node.operator) {
    case 'between':
      return `${name} 在 ${conditionValueText(node.min)} ~ ${conditionValueText(node.max)} 范围内`;
    case 'notBetween':
      return `${name} 不在 ${conditionValueText(node.min)} ~ ${conditionValueText(node.max)} 范围内`;
    case 'gt':
      return `${name} 大于 ${conditionValueText(node.value)}`;
    case 'gte':
      return `${name} 大于等于 ${conditionValueText(node.value)}`;
    case 'lt':
      return `${name} 小于 ${conditionValueText(node.value)}`;
    case 'lte':
      return `${name} 小于等于 ${conditionValueText(node.value)}`;
    case 'eq':
      return `${name} 等于 ${conditionValueText(node.value)}`;
    case 'notUpdate':
      return `${name} 不更新`;
    case 'update':
      return `${name} 更新`;
    default:
      return `${name} 满足当前条件`;
  }
}

/** 陈述式条件文案（画布条件节点标题，不显示「是否 / ？」）。 */
export function conditionQuestion(node: ConditionLeaf): string {
  const c = node.signalCode;
  switch (node.operator) {
    case 'between':
      return `${c} 在 ${node.min} ~ ${node.max} 范围内`;
    case 'notBetween':
      return `${c} 不在 ${node.min} ~ ${node.max} 范围内`;
    case 'gt':
      return `${c} 大于 ${node.value}`;
    case 'gte':
      return `${c} 大于等于 ${node.value}`;
    case 'lt':
      return `${c} 小于 ${node.value}`;
    case 'lte':
      return `${c} 小于等于 ${node.value}`;
    case 'eq':
      return `${c} 等于 ${node.value}`;
    case 'notUpdate':
      return `${c} 不更新`;
    case 'update':
      return `${c} 更新`;
    default:
      return `${c} 满足当前条件`;
  }
}

export function collectConditionSignals(
  node: ConditionNode | null,
  set: Set<string> = new Set(),
): string[] {
  if (!node) return [...set];
  if (node.type === 'condition') {
    set.add(node.signalCode);
  } else {
    node.children.forEach((child) => collectConditionSignals(child, set));
  }
  return [...set];
}

export function collectConditionSignalDetails(
  node: ConditionNode | null,
  set: Set<string> = new Set(),
): string[] {
  if (!node) return [...set];
  if (node.type === 'condition') {
    set.add(conditionDetail(node) || node.signalPath || node.signalCode);
  } else {
    (node.children || []).forEach((child) => collectConditionSignalDetails(child, set));
  }
  return [...set];
}

export function countConditionLeaves(node: ConditionNode | null): number {
  if (!node) return 0;
  if (node.type === 'condition') return 1;
  return (node.children || []).reduce((sum, child) => sum + countConditionLeaves(child), 0);
}

/* ------------------------------------------------------------------ *
 * 配置级快捷读取
 * ------------------------------------------------------------------ */

export function getConditionExpression(config: ConditionConfig): string {
  const cloned = JSON.parse(JSON.stringify(config)) as ConditionConfig;
  cloned.tree = normalizeConditionTree(cloned.tree, true, cloned) as ConditionGroup;
  return conditionNodeToExpr(simplifyConditionExpressionTree(cloned.tree));
}

export function getConditionChineseDescription(config: ConditionConfig): string {
  const cloned = JSON.parse(JSON.stringify(config)) as ConditionConfig;
  cloned.tree = normalizeConditionTree(cloned.tree, true, cloned) as ConditionGroup;
  return conditionNodeToChineseDesc(simplifyConditionExpressionTree(cloned.tree));
}

export function getConditionFullChineseDescription(config: ConditionConfig): string {
  const cloned = JSON.parse(JSON.stringify(config)) as ConditionConfig;
  cloned.tree = normalizeConditionTree(cloned.tree, true, cloned) as ConditionGroup;
  return conditionNodeToFullChineseDesc(simplifyConditionExpressionTree(cloned.tree));
}

/* ------------------------------------------------------------------ *
 * 解析结果 → 条件树
 * ------------------------------------------------------------------ */

export function normalizeLogic(value: unknown): 'AND' | 'OR' {
  return String(value || '').toUpperCase() === 'OR' ? 'OR' : 'AND';
}

export function normalizeConditionOperator(value: unknown): ConditionOperator {
  const allowed = new Set<string>([
    'between',
    'notBetween',
    'gt',
    'gte',
    'lt',
    'lte',
    'eq',
    'notUpdate',
    'update',
  ]);
  const raw = String(value || '').trim();
  return (allowed.has(raw) ? raw : 'eq') as ConditionOperator;
}

function parsedConditionToNode(config: { idSeed: number }, raw: RawCondition = {}): ConditionLeaf {
  const signalPath = String(
    raw.signalPath || raw.telemetry || raw.parameter || raw.signalCode || '未命名参数',
  ).trim();
  const signalCode = String(
    raw.signalCode || signalPath.split(/[：:_/\s]/)[0] || 'PARAM',
  ).trim();

  return makeCondition(config, {
    signalCode: signalCode || 'PARAM',
    signalPath: signalPath || signalCode || '未命名参数',
    operator: normalizeConditionOperator(raw.operator),
    min: String(raw.min ?? ''),
    max: String(raw.max ?? ''),
    value: String(raw.value ?? ''),
  });
}

/** 由解析出的 conditions 数组构建条件树。 */
export function createConditionConfigFromParsed(
  conditions: RawCondition[] | undefined,
  logic: unknown = 'AND',
): ConditionConfig {
  const config: ConditionConfig = {
    idSeed: 1,
    tree: { id: 'g0', type: 'group', logic: 'AND', explicit: false, children: [] },
    activeConditionId: null,
    pendingFocusConditionId: null,
    integratedFocusId: null,
  };

  const source = Array.isArray(conditions) ? conditions : [];
  const children = source
    .filter((item) => item && typeof item === 'object')
    .map((item) => parsedConditionToNode(config, item));

  config.tree = makeConditionGroup(config, normalizeLogic(logic), children, false);
  return config;
}

/** 由旧版 monitors 结构迁移为条件树（指令节点缺省监视条件时使用）。 */
export function createMonitorConditionConfigFromLegacy(
  monitors: Array<{ telemetry?: string; formula?: string; value?: string }> = [],
): ConditionConfig {
  const config: ConditionConfig = {
    idSeed: 1,
    tree: { id: 'g0', type: 'group', logic: 'AND', explicit: false, children: [] },
    activeConditionId: null,
    pendingFocusConditionId: null,
    integratedFocusId: null,
  };

  const source =
    Array.isArray(monitors) && monitors.length
      ? monitors
      : [
          {
            telemetry: conditionSignalOptions[0].path,
            formula: '在范围内',
            value: '0.10~0.35',
          },
        ];

  const children = source.map((mon) => {
    const rawSignal = String(mon.telemetry || conditionSignalOptions[0].path);
    const signalCode = rawSignal.split('_')[0] || conditionSignalOptions[0].code;
    const formula = String(mon.formula || '');
    let operator: ConditionOperator = 'between';
    if (formula === '不在范围内') operator = 'notBetween';
    else if (formula === '大于') operator = 'gt';
    else if (formula === '小于') operator = 'lt';
    else if (formula === '等于') operator = 'eq';
    else if (formula === '不更新') operator = 'notUpdate';
    else if (formula === '更新' || formula === '上升' || formula === '下降') operator = 'update';

    const parts = String(mon.value || '')
      .replace(/[[\]（）()]/g, '')
      .split(/[~～,，\s]+/)
      .map((item) => item.trim())
      .filter(Boolean);
    const min = parts[0] || '0.10';
    const max = parts[1] || parts[0] || '0.35';

    return makeCondition(config, {
      signalCode,
      signalPath: rawSignal,
      operator,
      min,
      max,
      value: String(mon.value || '0.10'),
    });
  });

  config.tree = makeConditionGroup(config, 'AND', children, false);
  return config;
}

export { RANGE_OPERATORS, SINGLE_VALUE_OPERATORS };
