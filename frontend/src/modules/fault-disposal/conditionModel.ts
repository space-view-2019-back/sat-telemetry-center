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

/** 解析导入指令的固定分组名（展示用）。 */
export const AI_IMPORTED_GROUP = 'AI解析导入';

/**
 * 解析导入指令的固定分组编码。
 *
 * 该分组不是库内记录（解析出的指令尚未同步进 b_instruction），
 * 因此给它一个保留编码，使 FlowNode.commandGroup 始终是「编码」语义，
 * 与库内分组保持一致的引用方式。
 */
export const AI_IMPORTED_GROUP_CODE = 'AI_IMPORTED';

/**
 * 解析导入（DOC / DOCX / 百炼）运行期登记的指令展示名。
 *
 * 原实现内置「指令组A / 指令组B」两个写死分组（含 D3 / D4 / B3 / B4 等假数据），
 * 这些指令并不存在于 b_instruction，已随硬编码清理移除。
 * 指令组与指令统一从目标卫星的 b_instruction_group / b_instruction 读取
 * （见 FaultDisposalContext 的 instructionGroups）。
 *
 * 本数组只承载「AI解析导入」这一类**运行期临时**的指令：解析文档得到的指令
 * 尚未同步进指令库，无法归属到任何库内分组，因此单独成组以便用户在属性面板中选用。
 */
const importedCommands: string[] = [];

/**
 * 登记解析导入的指令展示名（等价于 HTML 的 registerImportedCommandName），
 * 返回其所属分组的**编码**（与 FlowNode.commandGroup 的编码语义保持一致）。
 */
export function registerImportedCommandName(displayName: string): string {
  const name = String(displayName || '未命名指令').trim() || '未命名指令';
  if (!importedCommands.includes(name)) importedCommands.push(name);
  return AI_IMPORTED_GROUP_CODE;
}

/** 读取解析导入的指令展示名副本（供属性面板合并展示）。 */
export function getImportedCommands(): string[] {
  return [...importedCommands];
}

/** 拆分「代号_名称」展示名。 */
export function splitCommandDisplayName(commandName: string): { code: string; name: string } {
  const raw = String(commandName || '').trim();
  const match = raw.match(/^([^_]+)_(.+)$/);
  return match
    ? { code: match[1], name: match[2] }
    : { code: '', name: raw || '未命名指令' };
}

/**
 * 参数下拉的「空目录」占位项。
 *
 * 原实现内置 5 项写死的示例参数（AD001 / TEMP01 …），这些编码并不存在于
 * b_param 中，会让发布校验失败。现已移除：参数一律来自目标卫星的 b_param，
 * 由 FaultDisposalContext 加载后经 parameterCatalog 注入。
 *
 * 该占位项用于「未选卫星」或「参数加载中」：保证 <select> 在空候选集下
 * 仍能取到选中项，避免渲染期访问 undefined.code 抛错。
 */
export const EMPTY_SIGNAL_CHOICE: SignalChoice = {
  code: '',
  path: '— 请先选择目标卫星，暂无可用参数 —',
};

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

/**
 * 新建条件叶子。
 *
 * @param catalog 目标卫星的遥测参数目录。非空时默认选中首个参数，便于快速录入；
 *                为空时参数留空，由用户在属性面板中选择（不再写死示例参数）。
 */
export function makeCondition(
  config: { idSeed: number },
  overrides: Partial<ConditionLeaf> = {},
  catalog: SignalChoice[] = [],
): ConditionLeaf {
  const signal = catalog[0];
  return {
    id: nextConditionId(config),
    type: 'condition',
    signalCode: signal?.code ?? '',
    signalPath: signal?.path ?? '',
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

/**
 * 创建条件配置。
 *
 * @param demo    'default' 单条件；'orAnd' 生成「OR 组 + 嵌套 AND 组」的**结构**示例。
 * @param catalog 目标卫星的遥测参数目录；有值时新条件默认选中首个参数。
 *
 * 注意：原实现内置 AD001 / TEMP01 / VOLT01 等示例参数，这些编码并不存在于 b_param，
 * 会让发布校验失败，现已全部移除 —— 示例只体现条件树的组合结构，参数一律取自 catalog。
 */
export function createConditionConfig(
  demo: 'default' | 'orAnd' = 'default',
  catalog: SignalChoice[] = [],
): ConditionConfig {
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
        makeCondition(config, {}, catalog),
        makeConditionGroup(
          config,
          'AND',
          [makeCondition(config, {}, catalog), makeCondition(config, {}, catalog)],
          true,
        ),
      ],
      false,
    );
    return config;
  }

  config.tree = makeConditionGroup(config, 'AND', [makeCondition(config, {}, catalog)], false);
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

/**
 * 参数下拉候选项（来自目标卫星的 b_param 目录）。
 *
 * 三种情形都要保证返回非空，否则 <select> 取不到选中项会渲染报错：
 *   1. catalog 有值：直接使用，并在末尾补齐「当前值不在目录内」的项
 *      （典型场景：切换卫星后旧参数已不属于新卫星，仍需回显以便用户看到差异）；
 *   2. catalog 为空但有当前值：只返回当前值；
 *   3. catalog 为空且无当前值：返回占位项。
 */
export function getConditionSignalChoices(
  node?: ConditionLeaf | null,
  catalog: SignalChoice[] = [],
): SignalChoice[] {
  const code = String(node?.signalCode || '').trim();

  if (!catalog.length) {
    return code ? [{ code, path: node?.signalPath || code }] : [EMPTY_SIGNAL_CHOICE];
  }

  const choices: SignalChoice[] = [...catalog];
  if (code && !choices.some((item) => item.code === code)) {
    choices.push({ code, path: node?.signalPath || code });
  }
  return choices;
}

/** 选择参数：同时写入 signalCode 与 signalPath（path 由目录反查，找不到时退化为 code）。 */
export function applyConditionSignal(
  node: ConditionLeaf,
  code: string,
  catalog: SignalChoice[] = [],
): void {
  const signal = catalog.find((item) => item.code === code);
  node.signalCode = code;
  node.signalPath = signal ? signal.path : code;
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

/**
 * 参数短名（取路径最后一段）。
 *
 * 条件叶子自身已持久化 signalPath，无需再查参数目录 —— 这样「切换卫星后旧参数
 * 已不在当前目录」以及历史数据也能正确展示。
 */
export function conditionSignalName(node: ConditionLeaf): string {
  const raw = node.signalPath || node.signalCode;
  const parts = String(raw).split('/');
  return parts[parts.length - 1] || node.signalCode;
}

/** 参数完整路径。 */
export function conditionDetail(node: ConditionLeaf): string {
  return node.signalPath || node.signalCode;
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

/**
 * 从「包名/代号_名称」或「代号_名称」形式的展示路径中提取参数代号。
 *
 * 视觉路径由 FaultDisposalContext 组装为 `${packageName}/${paraCode}_${paraName}`；
 * 历史数据可能只有 `${paraCode}_${paraName}`。取最后一段后再按首个下划线切分，
 * 切不出时退化为整段（宁可保留原值，也不丢信息）。
 */
function extractParamCode(rawSignal: string): string {
  const raw = String(rawSignal || '').trim();
  if (!raw) return '';
  const tail = raw.includes('/') ? raw.slice(raw.lastIndexOf('/') + 1) : raw;
  const idx = tail.indexOf('_');
  return idx > 0 ? tail.slice(0, idx) : tail;
}

/**
 * 由旧版 monitors 结构迁移为条件树（解析导入的历史数据兼容用）。
 *
 * 不再内置示例监视条件：monitors 为空时返回空条件树。
 * 原实现在缺省时写入 AD001 等编码，这些编码不在 b_param 中会导致发布校验失败。
 */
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

  const source = Array.isArray(monitors) ? monitors.filter((mon) => mon && mon.telemetry) : [];

  const children = source.map((mon) => {
    const rawSignal = String(mon.telemetry || '');
    const signalCode = extractParamCode(rawSignal) || rawSignal;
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
