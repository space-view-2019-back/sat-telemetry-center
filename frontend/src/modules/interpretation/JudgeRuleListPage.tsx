import React, { useEffect, useState } from 'react';
import {
  Button,
  Empty,
  Form,
  Input,
  message,
  Modal,
  Pagination,
  Popconfirm,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { PageContainer } from '@ant-design/pro-components';
import {
  deleteJudgeRule,
  duplicateJudgeRule,
  getJudgeRule,
  listJudgeRules,
  listJudgeRuleParamCodes,
  setJudgeRuleStatus,
  publishJudgeRule,
  publishJudgeRuleDirect,
  treeToBackend,
  upsertJudgeRule,
  type JudgeRule,
  type JudgeRuleNode,
  type JudgeRuleStatus,
  type ListJudgeRulesParams,
  type ListJudgeRulesResult,
} from '@/platform/services/judgeRule';
import { listSatellites } from '@/platform/services/interpretation';
import RuleDesigner from './RuleDesignerPage';

/**
 * 遥测参数规则管理（列表 + 弹窗版）
 *
 * 设计参考：md/遥测参数规则管理_列表弹窗版.html
 *
 * 核心流程：
 *   1. 顶部 3 个统计卡片 +「+ 新增参数规则」按钮；
 *   2. 筛选条：关键字（名称/编码/参数）+ 状态 + **参数 code 筛选**；
 *   3. 表格：规则 /判读条件（自然语言摘要）/ 涉及参数数 / 优先级 / 状态 / 更新时间 / 操作；
 *   4. 分页：基于筛选结果；
 *   5. 弹窗：复用 <RuleDesigner /> 组件，新增 / 编辑 / 复制都用它；
 *   6. 行动：编辑、复制、删除、发布。
 *
 * 数据来源：services/judgeRule.ts（基于 localStorage，按用户决策不上后端）。
 */

const STATUS_OPTIONS: { value: JudgeRuleStatus | 'ALL'; label: string }[] = [
  { value: 'ALL', label: '全部状态' },
  { value: 'PUBLISHED', label: '已发布' },
  { value: 'DRAFT', label: '草稿' },
  { value: 'ARCHIVED', label: '已归档' },
];

const STATUS_TAG: Record<JudgeRuleStatus, { color: string; text: string }> = {
  PUBLISHED: { color: 'green', text: '已发布' },
  DRAFT: { color: 'orange', text: '草稿' },
  ARCHIVED: { color: 'default', text: '已归档' },
};

function formatDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/**
 * 简短的「判读条件」摘要，用于表格内「判读条件」列。
 *
 * 优先级：
 *   1) 后端 RuleListItem.readableExpression（已编译/持久化的可读表达式，权威）；
 *   2) 前端根据 ruleTree 现场 walk 出中文摘要（兜底，仅在列表接口未透出
 *      readableExpression 时生效；典型场景：旧版后端兼容期）。
 * 列表接口不返回 ruleTree，因此直接用后端的可读表达式最准。
 */
function summarizeRule(rule: JudgeRule): string {
  if (rule.readableExpression && rule.readableExpression.trim()) {
    return rule.readableExpression;
  }
  if (!rule.ruleTree) return '';
  return summarizeFromTree(rule.ruleTree);
}

function summarizeFromTree(node: JudgeRuleNode): string {
  const opMap: Record<string, string> = {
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
  const visit = (n: JudgeRuleNode): string => {
    if (n.type === 'condition') {
      const op = opMap[n.operator] || n.operator;
      const p = n.params || {};
      if (n.operator === 'in_range' || n.operator === 'out_of_range') {
        return `${n.leftCode} ${op} [${p.v01 ?? ''}, ${p.v02 ?? ''}]`;
      }
      if (n.operator === 'mod_add') {
        return `${n.leftCode} ${op} 步长=${p.v01 ?? ''}, 范围=[${p.v02 ?? ''}, ${p.v03 ?? ''}]`;
      }
      if (n.operator === 'gte' || n.operator === 'lte') {
        return `${n.leftCode} ${op} ${p.v01 ?? ''}`;
      }
      if (n.operator === 'in_values' || n.operator === 'not_in_values') {
        return `${n.leftCode} ${op} [${p.v01 ?? ''}]`;
      }
      // increasing/decreasing/update/skip_update：无入参。
      return `${n.leftCode} ${op}`;
    }
    const joiner = n.connector === 'all' ? ' 并且 ' : ' 或者 ';
    return `(${n.children.map(visit).join(joiner)})`;
  };
  return visit(node);
}

// =============================================================
// 弹窗内嵌的「规则基本信息」表单
// =============================================================

interface EditorState {
  open: boolean;
  mode: 'create' | 'edit' | 'duplicate';
  ruleId?: string;
  initialRule?: JudgeRule | null;
}

interface BasicFieldsProps {
  form: any; // antd FormInstance
  initial: JudgeRule | null;
  /**
   * 弹窗场景下 RuleDesigner 通过 onSatelliteCodeChange 把当前卫星 code 抛过来，
   * BasicFields 同步展示；当 BasicFields 内部用户主动换卫星时，再通过 onSatelliteCodeChange
   * 反向同步给 RuleDesigner 重新加载参数树。
   */
  satelliteCode: string;
  onSatelliteCodeChange: (code: string) => void;
}

/**
 * 业务约束（已与产品确认，不能改）：
 *   - 规则编码（ruleCode）是规则的稳定身份，**始终只读**。
 *   - 新增时由后端自动生成，复制/编辑时沿用原编码，永远不允许用户在 UI 上修改。
 *   - 因此 BasicFields 不再暴露 `ruleCodeReadOnly` 参数，避免被调用方传错。
 *
 * 新增约束（2026-08 与产品对齐）：
 *   - 规则必须绑定一个目标卫星（业务编码），后端按 satelliteCode 反查 satelliteId 落库；
 *   - 编辑模式下允许换卫星，但需 RuleDesigner 重新加载包/参数。
 */
const BasicFields: React.FC<BasicFieldsProps> = ({
  form,
  initial,
  satelliteCode,
  onSatelliteCodeChange,
}) => {
  // 卫星下拉需要 listSatellites 数据；按需懒加载。
  const [satOptions, setSatOptions] = useState<
    Array<{ value: string; label: string }>
  >([]);
  const [satLoading, setSatLoading] = useState(false);
  useEffect(() => {
    let alive = true;
    setSatLoading(true);
    listSatellites({ page: 1, page_size: 500 })
      .then((resp) => {
        if (!alive) return;
        const list = (resp.list || []).map((s) => ({
          value: s.satelliteCode,
          label: `${s.satelliteName}（${s.satelliteCode}）`,
        }));
        setSatOptions(list);
      })
      .catch((e: any) => message.error(e?.message ?? '加载卫星列表失败'))
      .finally(() => alive && setSatLoading(false));
    return () => {
      alive = false;
    };
  }, []);

  // 重构：删除本地 localSatCode（之前的 useState 初值陷阱 + useEffect 同步链条是 bug 温床）。
  // 直接用 props.satelliteCode 作为 Select 的受控 value，并由父组件 JudgeRuleListPage 通过
  // `key={bf-${ruleId}-${satelliteCode}}` 在 satelliteCode 就位时强制重挂载本组件。
  // 这样无论 useState/useEffect 时序如何，Select.value 永远 = props.satelliteCode = 真值。
  //
  // onChange 仍然把新值反向同步给父组件 onSatelliteCodeChange，
  // 父组件会改写 editorSatelliteCode → key 变化 → 本组件重挂载 → useState 全清 → value 显示新值。
  // （修复点 v2：彻底消除 BasicFields 内部的 stale state）

  return (
    <Form
      form={form}
      layout="vertical"
      initialValues={{
        ruleCode: initial?.ruleCode ?? '',
        ruleName: initial?.ruleName ?? '',
        satelliteCode: satelliteCode,
      }}
    >
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: '1.1fr 1.6fr 1.4fr',
          gap: 14,
        }}
      >
        <Form.Item
          label="规则编码"
          name="ruleCode"
          tooltip="规则编码为稳定身份，新增/复制时由系统生成，编辑模式同样不可修改"
        >
          <Input
            // 业务规则：规则编码始终只读，禁止任何来源覆盖（包括 JSON 导入）。
            disabled
            placeholder="保存时由系统自动生成"
          />
        </Form.Item>
        <Form.Item
          label="规则名称"
          name="ruleName"
          rules={[{ required: true, message: '请输入规则名称' }]}
        >
          <Input placeholder="请输入规则名称" />
        </Form.Item>
        <Form.Item
          label="目标卫星"
          // 不写 name=：UI 展示由本地受控 value 决定；hidden Form.Item 承载提交值。
          // 这样绕开 antd Select "options 为空时丢弃 value" 的回显时序问题。
          tooltip="规则绑定的目标卫星，后端按 satelliteCode 反查 satelliteId 落库；切换会重新加载参数列表"
          rules={[{ required: true, message: '请选择目标卫星' }]}
        >
          <Select
            loading={satLoading}
            showSearch
            optionFilterProp="label"
            placeholder="请选择目标卫星"
            value={satelliteCode || undefined}
            options={satOptions}
            onChange={(v) => {
              const code = String(v);
              // 同步给 antd Form 的 hidden satelliteCode 字段：
              // submitEditor 通过 basicForm.validateFields() 拿到 values.satelliteCode，
              // 若不同步会让 Form 字段停留在挂载时刻的值，导致 satelliteCode 落空、
              // 后端 satellite_id 写 NULL。
              // （修复点 v3：补齐 Form 字段同步，兑现注释承诺）
              form.setFieldsValue({ satelliteCode: code });
              onSatelliteCodeChange(code);
            }}
          />
        </Form.Item>
        {/* hidden 字段：把当前 satelliteCode 同步给 antd Form，submitEditor 仍走 values.satelliteCode。
            （修复点 v2：随 BasicFields 重挂载重建，与 props.satelliteCode 永远一致。） */}
        <Form.Item name="satelliteCode" hidden>
          <Input />
        </Form.Item>
      </div>
    </Form>
  );
};

// =============================================================
// 列表页组件
// =============================================================

const JudgeRuleListPage: React.FC = () => {
  // 筛选 + 分页
  const [keyword, setKeyword] = useState('');
  const [statusFilter, setStatusFilter] = useState<JudgeRuleStatus | 'ALL'>('ALL');
  const [paramCodes, setParamCodes] = useState<string[]>([]);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);

  // 列表数据
  const [data, setData] = useState<ListJudgeRulesResult>({
    list: [],
    total: 0,
    page: 1,
    page_size: 10,
    stats: { total: 0, published: 0, draft: 0, parameterCodes: 0 },
  });
  const [loading, setLoading] = useState(false);

  // 参数 code 候选（来自规则树去重）
  const [paramCodeOptions, setParamCodeOptions] = useState<string[]>([]);

  const reload = async (override?: Partial<ListJudgeRulesParams>) => {
    setLoading(true);
    try {
      // 多参数筛选：当前后端仅支持按单个 code 过滤，多选时取第一个以保持简单语义。
      // 后续可扩展为「依赖任一选中 code」（OR）。
      const paramCode = paramCodes[0];
      const params: ListJudgeRulesParams = {
        keyword: keyword.trim() || undefined,
        status: statusFilter === 'ALL' ? undefined : statusFilter,
        paramCode: paramCode || undefined,
        page,
        page_size: pageSize,
        ...override,
      };
      const result = await listJudgeRules(params);
      setData(result);
    } catch (e: any) {
      message.error(e?.message ?? '加载规则列表失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, pageSize]);

  useEffect(() => {
    listJudgeRuleParamCodes()
      .then(setParamCodeOptions)
      .catch((e) => message.error(e?.message ?? '加载参数编码列表失败'));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 弹窗状态
  const [editor, setEditor] = useState<EditorState>({ open: false, mode: 'create' });
  const [basicForm] = Form.useForm();

  // 弹窗内 RuleDesigner 通过 onTreeChange 把最新 ruleTree 抛到这里
  const latestTreeRef = React.useRef<JudgeRuleNode | null>(null);

  // 当前弹窗选中的目标卫星业务编码（BasicFields 与 RuleDesigner 共享同一份）。
  // 父组件拥有真值：BasicFields 用它回显，RuleDesigner 用它反查 id 拉参数树；
  // 双方任一侧变更都会通过回调写到这里。
  const [editorSatelliteCode, setEditorSatelliteCode] = useState<string>('');

  // 切换卫星后清空业务条件组的版本号：每次 +1，RuleDesigner 的 key 与 initialRuleTree
  // 会随 version 变化重建内部 ruleTree 为空占位组。
  // 设计要点：
  //   - 切换卫星会清空原条件树，因为不同卫星下的遥测参数集不一样，原条件的 leftCode
  //     可能在新卫星下已不存在；保留会导致发布校验失败。
  //   - 保留 editor.initialRule 中的 ruleCode / ruleName / satelliteCode，仅重置
  //     RuleDesigner 的本地 ruleTree。
  const [treeResetVersion, setTreeResetVersion] = useState(0);

  // 切换卫星的统一入口：BasicFields / RuleDesigner 任一侧触发都走这里。
  // 不仅写 editorSatelliteCode，还清空 latestTreeRef 并 bump treeResetVersion。
  // 这样 RuleDesigner 会被强制用空 tree 重新挂载，业务条件组归零。
  const onSatelliteCodeChange = (c: string) => {
    setEditorSatelliteCode(c);
    latestTreeRef.current = null;
    setTreeResetVersion((v) => v + 1);
  };

  // 弹窗打开 / 切换编辑目标时，根据 editor.initialRule.satelliteCode 回填。
  useEffect(() => {
    if (!editor.open) {
      setEditorSatelliteCode('');
      return;
    }
    setEditorSatelliteCode(editor.initialRule?.satelliteCode ?? '');
  }, [editor.open, editor.initialRule]);

  const openEditor = async (state: EditorState) => {
    let initial: JudgeRule | null = null;
    if (state.ruleId) {
      try {
        initial = await getJudgeRule(state.ruleId);
      } catch (e: any) {
        message.error(e?.message ?? '加载规则详情失败');
        return;
      }
      if (!initial) {
        message.error('规则不存在');
        return;
      }
      // 回显失败的明确信号：rule 字段拿到了，但 ruleTree 是 null。
      // 这意味着后端 200 但 draftRuleTree 字段缺失/损坏 —— 真正的回显失败。
      // 给用户一个选择：「以空白模板打开」进入弹窗用默认空条件组重新编辑。
      if (!initial.ruleTree) {
        Modal.confirm({
          title: '规则条件树回显失败',
          content:
            '后端未返回有效的条件树（可能后端服务版本不一致或数据损坏）。是否以空白模板打开编辑器重新编辑该规则？',
          okText: '以空白模板打开',
          cancelText: '取消',
          onOk: () => {
            basicForm.resetFields();
            basicForm.setFieldsValue({
              ruleCode: initial?.ruleCode ?? '',
              ruleName: initial?.ruleName ?? '',
              satelliteCode: initial?.satelliteCode ?? '',
            });
            // initialRule 为 null → RuleDesigner 走默认空占位组；
            // editor.ruleId 保留以便后续 submitEditor 走 updateJudgeRuleApi
            // （后端 UpdateRule 不会改 rule_code，因此保留原始编码）。
            setEditor({ ...state, initialRule: null });
          },
        });
        return;
      }
    }
    basicForm.resetFields();
    basicForm.setFieldsValue({
      ruleCode: initial?.ruleCode ?? '',
      ruleName: initial?.ruleName ?? '',
      satelliteCode: initial?.satelliteCode ?? '',
    });
    // 注：不再手动设置 latestTreeRef.current。RuleDesigner 通过 initialRuleTree 注入内部 state，
    // 并在挂载时通过 onTreeChange 回调把当前 tree 同步到 ref —— 后续用户编辑会持续同步最新值。
    setEditor({ ...state, initialRule: initial });
  };

  const closeEditor = () => {
    setEditor({ open: false, mode: 'create' });
    latestTreeRef.current = null;
  };

  const submitEditor = async (status: JudgeRuleStatus) => {
    try {
      const values = await basicForm.validateFields();
      const tree = latestTreeRef.current;
      if (!tree) {
        message.error('规则树为空');
        return;
      }
      // 编码生成规则：
      //   - 新增：留空，后端在 CreateRule 时按 RULE_<unix-nano> 自动生成；
      //   - 复制：后端 duplicateJudgeRule 内部自动追加 _COPY[_N] 后缀；
      //   - 编辑：保留原编码（编码是规则的稳定身份，不应随意变更）。
      const id = editor.mode === 'edit' ? editor.ruleId : undefined;
      const finalRuleCode = editor.mode === 'edit' ? values.ruleCode.trim() : '';
      // 目标卫星编码（BasicFields 的 satelliteCode 字段）：
      //   - 编辑：表单值优先；
      //   - 新增/复制：fallback 到 editorSatelliteCode（防止 BasicFields 异步加载）。
      // 后端会按 satelliteCode 反查 satellite_id；空字符串时 satellite_id 保持 NULL。
      const satelliteCode = (values.satelliteCode ?? editorSatelliteCode ?? '').trim();
      // 发布（一站式）：调用后端 POST /api/v1/judge/rules/publish，
      // 服务端先校验，校验通过后直接保存（新增或覆盖草稿）并发布，前端不再额外调用其他发布接口。
      if (status === 'PUBLISHED') {
        try {
          const result = await publishJudgeRuleDirect({
            ruleId: id ? String(id) : undefined,
            ruleCode: finalRuleCode,
            ruleName: values.ruleName.trim(),
            ruleTree: treeToBackend(tree) as any,
            scope: [],
            satelliteCode,
          });
          if (!result.valid) {
            const errText = (result.errors || []).join('\n');
            message.error({
              content: `规则校验未通过，无法发布：\n${errText}`,
              duration: 6,
            });
            return;
          }
          message.success('规则已发布');
          closeEditor();
          reload();
          return;
        } catch (e: any) {
          message.error(e?.message ?? '规则发布失败');
          return;
        }
      }
      await upsertJudgeRule({
        id,
        ruleCode: finalRuleCode,
        ruleName: values.ruleName.trim(),
        ruleTree: tree,
        status,
        satelliteCode,
      });
      message.success('草稿已保存');
      closeEditor();
      reload();
    } catch (e: any) {
      if (e?.errorFields) return; // antd 表单校验
      message.error(e?.message ?? '保存失败');
    }
  };

  const onDelete = async (record: JudgeRule) => {
    const ok = await deleteJudgeRule(record.id);
    if (ok) {
      message.success('规则已删除');
      reload();
    } else {
      message.error('删除失败：规则不存在');
    }
  };

  const onDuplicate = async (record: JudgeRule) => {
    const dup = await duplicateJudgeRule(record.id);
    if (dup) {
      message.success('已复制为草稿规则');
      reload();
    } else {
      message.error('复制失败：规则不存在');
    }
  };

  const onPublishToggle = async (record: JudgeRule) => {
    if (record.status === 'PUBLISHED') {
      message.info('该规则已是发布状态');
      return;
    }
    const updated = await setJudgeRuleStatus(record.id, 'PUBLISHED');
    if (updated) {
      message.success('规则已发布');
      reload();
    } else {
      message.error('发布失败：规则不存在');
    }
  };

  // 弹窗头部「检查规则」按钮已移除：发布规则时由 submitEditor 内自动调
  // /api/v1/judge/rules/publish 进行服务端校验，校验通过后再调 :id/publish 发布，失败即阻断。

  const onSearch = () => {
    setPage(1);
    reload({ page: 1 });
  };

  const onResetFilter = () => {
    setKeyword('');
    setStatusFilter('ALL');
    setParamCodes([]);
    setPage(1);
    setTimeout(() => reload({ page: 1 }), 0);
  };

  const columns: ColumnsType<JudgeRule> = [
    {
      // 纯前端自增序号：随分页计算，第 1 页从 1 开始，翻页后延续。
      title: '序号',
      key: 'index',
      width: 64,
      align: 'center',
      render: (_v, _r, index) => (page - 1) * pageSize + index + 1,
    },
    {
      title: '规则编码',
      dataIndex: 'ruleCode',
      key: 'ruleCode',
      width: 180,
      render: (v: string) => <code style={{ color: '#475569', fontSize: 12 }}>{v}</code>,
    },
    {
      title: '规则名称',
      dataIndex: 'ruleName',
      key: 'ruleName',
      width: 200,
      render: (v: string) => <span style={{ fontWeight: 600, fontSize: 14 }}>{v}</span>,
    },
    {
      title: '目标卫星',
      dataIndex: 'satelliteCode',
      key: 'satelliteCode',
      width: 140,
      render: (v: string) =>
        v ? (
          <Tag color="geekblue">{v}</Tag>
        ) : (
          <span style={{ color: '#94a3b8' }}>- 暂未绑定 -</span>
        ),
    },
    {
      title: '判读条件',
      key: 'summary',
      ellipsis: { showTitle: true },
      render: (_, r) => {
        const text = summarizeRule(r);
        const isEmpty = !text || text.trim() === '';
        return (
          <Tooltip title={isEmpty ? '尚未配置判读条件' : text} placement="topLeft">
            <span style={{ color: isEmpty ? '#94a3b8' : '#475569', fontSize: 13 }}>
              {isEmpty ? '— 尚未配置 —' : text}
            </span>
          </Tooltip>
        );
      },
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 110,
      render: (s: JudgeRuleStatus) => (
        <Tag color={STATUS_TAG[s].color}>{STATUS_TAG[s].text}</Tag>
      ),
    },
    {
      title: '更新时间',
      dataIndex: 'updatedAt',
      width: 180,
      render: (v: string) => formatDate(v),
    },
    {
      title: '操作',
      key: 'actions',
      width: 240,
      render: (_, r) => (
        <Space size={4} wrap>
          <Button
            size="small"
            type="link"
            onClick={() => openEditor({ open: true, mode: 'edit', ruleId: r.id })}
          >
            编辑
          </Button>
          <Button size="small" type="link" onClick={() => onDuplicate(r)}>
            复制
          </Button>
          {r.status === 'DRAFT' && (
            <Button size="small" type="link" onClick={() => onPublishToggle(r)}>
              发布
            </Button>
          )}
          <Popconfirm
            title={`确认删除「${r.ruleName}」？该操作不可恢复。`}
            okText="删除"
            okType="danger"
            cancelText="取消"
            onConfirm={() => onDelete(r)}
          >
            <Button size="small" type="link" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  const editorTitle =
    editor.mode === 'create'
      ? '新增遥测参数规则'
      : editor.mode === 'duplicate'
        ? '复制遥测参数规则'
        : `编辑遥测参数规则${editor.initialRule ? `（${editor.initialRule.ruleName}）` : ''}`;

  return (
    <PageContainer
      header={{
        title: '参数规则管理',
        subTitle:
          '集中查看、筛选和维护判读中心规则；新增或编辑时打开可视化规则设计器。',
      }}
      extra={[
        <Button
          key="create"
          type="primary"
          onClick={() => openEditor({ open: true, mode: 'create' })}
        >
          ＋ 新增参数规则
        </Button>,
      ]}
    >
      {/* 顶部统计卡片 */}
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
          gap: 14,
          marginBottom: 18,
        }}
      >
        <StatCard label="规则总数" value={data.stats.total} />
        <StatCard
          label="已发布"
          value={data.stats.published}
          color="#15803d"
          bg="#f0fdf4"
        />
        <StatCard
          label="草稿"
          value={data.stats.draft}
          color="#b54708"
          bg="#fffaeb"
        />
      </div>

      {/* 筛选条 */}
      <div
        style={{
          background: '#fff',
          border: '1px solid #dfe5ee',
          borderRadius: 16,
          boxShadow: '0 12px 32px rgba(15, 23, 42, .08)',
          padding: 18,
        }}
      >
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'minmax(260px, 1fr) 180px 220px auto',
            gap: 10,
            alignItems: 'center',
          }}
        >
          <Input
            allowClear
            placeholder="搜索规则名称、编码或参数 code"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onPressEnter={onSearch}
          />
          <Select
            value={statusFilter}
            onChange={setStatusFilter}
            options={STATUS_OPTIONS}
          />
          <Select
            mode="multiple"
            allowClear
            placeholder="按参数 code 筛选（多选）"
            value={paramCodes}
            onChange={setParamCodes}
            options={paramCodeOptions.map((c) => ({ value: c, label: c }))}
            maxTagCount={3}
          />
          <Space>
            <Button type="primary" onClick={onSearch}>
              查询
            </Button>
            <Button onClick={onResetFilter}>重置筛选</Button>
          </Space>
        </div>
        <Typography.Text
          type="secondary"
          style={{ fontSize: 12, display: 'block', marginTop: 10 }}
        >
          共 {data.stats.total} 条规则；当前筛选命中 {data.total} 条
        </Typography.Text>
      </div>

      {/* 表格 + 分页 */}
      <div
        style={{
          background: '#fff',
          border: '1px solid #dfe5ee',
          borderRadius: 16,
          boxShadow: '0 12px 32px rgba(15, 23, 42, .08)',
          padding: 18,
          marginTop: 18,
        }}
      >
        {data.list.length === 0 && !loading ? (
          <Empty
            description={
              keyword || statusFilter !== 'ALL' || paramCodes.length
                ? '没有找到匹配的规则'
                : '还没有任何规则，点击「新增参数规则」开始创建'
            }
          />
        ) : (
          <Table<JudgeRule>
            rowKey="id"
            dataSource={data.list}
            columns={columns}
            loading={loading}
            pagination={false}
            size="middle"
          />
        )}

        <div
          style={{
            marginTop: 14,
            display: 'flex',
            justifyContent: 'flex-end',
          }}
        >
          <Pagination
            current={page}
            pageSize={pageSize}
            total={data.total}
            showSizeChanger
            showQuickJumper
            showTotal={(t) => `共 ${t} 条`}
            pageSizeOptions={['10', '20', '50']}
            onChange={(p, ps) => {
              setPage(p);
              setPageSize(ps);
            }}
          />
        </div>
      </div>

      {/* 弹窗编辑器：复用 <RuleDesigner />，把 ruleTree 通过 onTreeChange 同步到 ref。
           外壳样式对齐 md/遥测参数规则管理_列表弹窗版.html 的 .modal-shell：
             - 宽度  min(1500px, calc(100vw - 32px))
             - 高度  calc(100vh - 32px)（贴近顶部 16px）
             - 自定义圆角 18px + 1px 半透明白边 + 大阴影
             - 自定义遮罩底色 + backdrop-filter 模糊
           头部结构对齐 HTML 的 .modal-header：h2 + p副标题 + 右侧按钮区。 */}
      <Modal
        open={editor.open}
        width="min(1500px, calc(100vw - 32px))"
        centered={false}
        style={{
          top: 16,
          paddingBottom: 0,
          // 覆盖 antd Modal 默认容器样式
          maxWidth: 'none',
        }}
        maskStyle={{
          background: 'rgba(15,23,42,.52)',
          backdropFilter: 'blur(5px)',
        }}
        styles={{
          // 外壳（.ant-modal-content）：HTML .modal-shell 高度
          content: {
            padding: 0,
            background: 'var(--bg, #f4f7fb)',
            border: '1px solid rgba(255,255,255,.55)',
            borderRadius: 18,
            boxShadow: '0 30px 80px rgba(15,23,42,.3)',
            overflow: 'hidden',
            height: 'calc(100vh - 32px)',
          },
          header: {
            padding: '14px 18px',
            borderBottom: '1px solid var(--line, #dfe5ee)',
            background: 'rgba(255,255,255,.96)',
            margin: 0,
          },
          // body：减去 56px 标题栏高度 = 实际滚动区，与 HTML .modal-scroll 对齐
          body: {
            padding: 0,
            height: 'calc(100vh - 32px - 56px)',
          },
        }}
        destroyOnClose
        maskClosable={false}
        onCancel={closeEditor}
        footer={null}
        title={
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 16 }}>
            <div>
              <h2 style={{ margin: '0 0 5px', fontSize: 19 }}>{editorTitle}</h2>
              <p style={{ margin: 0, color: '#667085', fontSize: 12 }}>
                {editor.mode === 'edit' && editor.initialRule
                  ? `正在编辑：${editor.initialRule.ruleName}（${editor.initialRule.ruleCode}）`
                  : '填写基本信息，并通过条件组组合判读逻辑。'}
              </p>
            </div>
            <Space>
              <Button onClick={closeEditor}>关闭</Button>
              <Button onClick={() => submitEditor('DRAFT')}>保存草稿</Button>
              <Button type="primary" onClick={() => submitEditor('PUBLISHED')}>
                发布规则
              </Button>
            </Space>
          </div>
        }
      >
        <div
          style={{
            height: '100%',
            overflow: 'auto',
            padding: 18,
          }}
        >
          <div style={{ maxWidth: 1440, margin: '0 auto' }}>
            <div
              style={{
                background: '#fff',
                border: '1px solid #dfe5ee',
                borderRadius: 16,
                boxShadow: '0 12px 32px rgba(15, 23, 42, .08)',
                padding: 18,
                marginBottom: 18,
              }}
            >
              <h2 style={{ margin: '0 0 14px', fontSize: 17 }}>1. 规则基本信息</h2>
              {/* 关键：BasicFields 的 key 必须跟随 editorSatelliteCode（Select.value 的真值）。
                  这样在 editorSatelliteCode 从 '' 就位为 'SAT_001' 时，BasicFields 会被强制重挂载，
                  新的 Select 实例以 props.satelliteCode='SAT_001' 创建，即使 options 加载异步也能
                  正确回显（options 加载完后 antd 会自动匹配 label）。
                  ruleId 也纳入 key，避免编辑不同规则时复用旧组件实例。 */}
              <BasicFields
                key={`bf-${editor.ruleId ?? 'new'}-${editorSatelliteCode || 'none'}`}
                form={basicForm}
                initial={editor.initialRule ?? null}
                satelliteCode={editorSatelliteCode}
                onSatelliteCodeChange={onSatelliteCodeChange}
              />
            </div>

            {/* RuleDesigner（mode='modal'）：内部已跳过「0. 选卫星」「1. 基本信息」「步骤指示器」面板，
                直接渲染「3. 检查与导入」workspace + 高级信息。 */}
            <RuleDesigner
              key={`${editor.ruleId ? `${editor.ruleId}-${editor.initialRule?.updatedAt ?? 'loading'}` : (editor.mode === 'create' ? 'new' : 'dup')}-${editorSatelliteCode || 'none'}-v${treeResetVersion}`}
              mode="modal"
              initialRuleTree={treeResetVersion > 0 ? undefined : editor.initialRule?.ruleTree}
              initialBasicInfo={
                editor.initialRule
                  ? {
                      ruleCode: editor.initialRule.ruleCode,
                      ruleName: editor.initialRule.ruleName,
                    }
                  : undefined
              }
              initialSatelliteCode={editorSatelliteCode}
              onSatelliteCodeChange={(c) => {
                setEditorSatelliteCode(c);
                // 同步给 BasicFields（让表单值与下拉同步）
                basicForm.setFieldsValue({ satelliteCode: c });
                // 用户从 RuleDesigner 侧切换卫星时同样清空业务条件组。
                latestTreeRef.current = null;
                setTreeResetVersion((v) => v + 1);
              }}
              onTreeChange={(tree) => {
                latestTreeRef.current = tree as JudgeRuleNode;
              }}
            />
          </div>
          </div>
      </Modal>
    </PageContainer>
  );
};

// =============================================================
// 统计卡片（与 HTML 稿同款视觉）
// =============================================================

const StatCard: React.FC<{
  label: string;
  value: number;
  color?: string;
  bg?: string;
}> = ({ label, value, color }) => (
  <div
    style={{
      padding: '17px 18px',
      border: '1px solid #dfe5ee',
      borderRadius: 14,
      background: 'rgba(255,255,255,.9)',
      boxShadow: '0 8px 24px rgba(15,23,42,.05)',
      color: color,
    }}
  >
    <span style={{ color: '#667085', fontSize: 13 }}>{label}</span>
    <strong
      style={{
        display: 'block',
        marginTop: 8,
        fontSize: 27,
        lineHeight: 1,
        color,
      }}
    >
      {value}
    </strong>
  </div>
);

export default JudgeRuleListPage;