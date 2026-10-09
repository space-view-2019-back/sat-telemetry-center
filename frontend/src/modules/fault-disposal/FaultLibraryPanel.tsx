/**
 * 左侧故障列表 + 百炼智能解析（FaultLibraryPanel.tsx）
 *
 * 移植参考产物左栏：
 *   - 故障列表（查询 / 等级筛选 / 导入 DOC-DOCX / 清空 / 详情弹窗 / 载入当前故障配置）；
 *   - 故障基础信息表单（BasicInfoForm）；
 *   - 百炼智能解析与回填（解析表格并回填当前配置）。
 *
 * 与 HTML 的差异：解析请求走同源后端代理（/analyze/*），不直接在浏览器携带密钥调用。
 */

import React, { useEffect, useMemo, useRef, useState } from 'react';
import { message } from 'antd';
import type { FaultLibraryEntry, RawFault, RawPayload, RawStep } from './types';
import { useFaultDisposal } from './FaultDisposalContext';
import BasicInfoForm from './BasicInfoForm';

const BAILIAN_SETTINGS_KEY = 'faultFlowBailianSettingsV16';
const ANALYZE_TABLE_ENDPOINT = '/analyze/table';
const ANALYZE_DOCUMENT_ENDPOINT = '/analyze/document';
const ANALYZE_TEST_ENDPOINT = '/analyze/test';

/* ------------------------------------------------------------------ *
 * 归一化
 * ------------------------------------------------------------------ */

function normalizeFaultLibraryEntry(
  raw: RawPayload['faults'] extends Array<infer T> ? T : never,
  index: number,
  sourceFileName = '',
): FaultLibraryEntry {
  const container = (raw && typeof raw === 'object' ? raw : {}) as {
    fault?: RawFault;
    flow?: RawStep[];
    steps?: RawStep[];
  };
  const fault: RawFault =
    container.fault && typeof container.fault === 'object'
      ? container.fault
      : (container as RawFault);
  const flow = Array.isArray(container.flow)
    ? container.flow
    : Array.isArray(container.steps)
    ? container.steps
    : [];

  return {
    id: `fault_library_${Date.now()}_${index}_${Math.random().toString(36).slice(2, 8)}`,
    sourceFileName,
    fault: {
      faultNo: String(fault.faultNo || fault.number || '').trim(),
      faultName: String(fault.faultName || fault.name || `未命名故障 ${index + 1}`).trim(),
      responsibilitySubsystem: String(fault.responsibilitySubsystem || fault.subsystem || '').trim(),
      faultLevel: String(fault.faultLevel || '').trim(),
      relatedSubsystem: String(fault.relatedSubsystem || '').trim(),
      handlingMethod: String(fault.handlingMethod || fault.handling || '').trim(),
      usedBefore: String(fault.usedBefore || '').trim(),
      determination: String(fault.determination || fault.faultDetermination || '').trim(),
      determinationLogic: String(fault.determinationLogic || 'AND').toUpperCase() === 'OR' ? 'OR' : 'AND',
      determinationConditions: Array.isArray(fault.determinationConditions)
        ? fault.determinationConditions
        : [],
      occurrencePeriod: String(fault.occurrencePeriod || fault.period || '').trim(),
      procedure: String(fault.procedure || '').trim(),
      handlingRequirements: String(fault.handlingRequirements || '').trim(),
      riskAnalysis: String(fault.riskAnalysis || fault.riskAnalysisDescription || '').trim(),
    },
    flow: flow.filter((step) => step && typeof step === 'object'),
  };
}

interface NormalizedLibrary {
  chapterFound: boolean;
  chapterTitle: string;
  documentTitle: string;
  warnings: string[];
  faults: FaultLibraryEntry[];
}

function normalizeFaultLibraryPayload(parsed: RawPayload, sourceFileName = ''): NormalizedLibrary {
  if (!parsed || typeof parsed !== 'object') {
    throw new Error('文档解析结果必须是 JSON 对象');
  }
  const rawFaults: Array<{ fault?: RawFault; flow?: RawStep[] } | RawFault> = Array.isArray(
    parsed.faults,
  )
    ? parsed.faults
    : parsed.fault
    ? [parsed]
    : [];

  const faults = rawFaults.map((item, index) =>
    normalizeFaultLibraryEntry(item as never, index, sourceFileName),
  );

  const explicitChapterFound = parsed.chapterFound;
  const chapterFound = explicitChapterFound === false ? false : faults.length > 0;

  return {
    chapterFound,
    chapterTitle: String(parsed.chapterTitle || '卫星在轨故障预案').trim(),
    documentTitle: String(parsed.documentTitle || '').trim(),
    warnings: Array.isArray(parsed.warnings) ? parsed.warnings.map((w) => String(w)) : [],
    faults,
  };
}

function extractJsonObject(text: string): RawPayload {
  const raw = String(text || '').trim();
  if (!raw) throw new Error('模型返回内容为空');

  const unfenced = raw
    .replace(/^```(?:json)?\s*/i, '')
    .replace(/\s*```$/i, '')
    .trim();

  try {
    return JSON.parse(unfenced) as RawPayload;
  } catch {
    /* 继续尝试截取 */
  }

  const start = unfenced.indexOf('{');
  const end = unfenced.lastIndexOf('}');
  if (start >= 0 && end > start) {
    try {
      return JSON.parse(unfenced.slice(start, end + 1)) as RawPayload;
    } catch (error) {
      throw new Error(`模型返回内容包含 JSON，但解析失败：${(error as Error).message}`);
    }
  }

  throw new Error('模型未返回可解析的 JSON 对象');
}

/* ------------------------------------------------------------------ *
 * 展示工具
 * ------------------------------------------------------------------ */

function conditionListSummary(conditions?: RawStep['conditions']): string {
  if (!Array.isArray(conditions) || !conditions.length) return '空条件';
  return conditions
    .map((item) => {
      const signal = item.signalPath || item.telemetry || item.signalCode || '未命名参数';
      const operator = item.operator || '';
      const value =
        [item.min, item.max].filter((v) => v !== undefined && v !== '').join(' ~ ') ||
        item.value ||
        '';
      return `${signal} ${operator}${value ? ` ${value}` : ''}`.trim();
    })
    .join('；');
}

function countFlowTypes(entry: FaultLibraryEntry): { commands: number; judges: number } {
  const flow = Array.isArray(entry.flow) ? entry.flow : [];
  return {
    commands: flow.filter((s) => String(s.type || '').toLowerCase() === 'command').length,
    judges: flow.filter((s) => String(s.type || '').toLowerCase() === 'judge').length + 1,
  };
}

function librarySearchText(entry: FaultLibraryEntry): string {
  const fault = entry.fault || ({} as RawFault);
  const flowText = (entry.flow || [])
    .map((step) =>
      [
        step.description,
        step.commandCode,
        step.commandName,
        step.commandParams,
        step.remarks,
        JSON.stringify(step.telemetryConditions || []),
        JSON.stringify(step.conditions || []),
      ]
        .filter(Boolean)
        .join(' '),
    )
    .join(' ');

  return [
    fault.faultNo,
    fault.faultName,
    fault.responsibilitySubsystem,
    fault.relatedSubsystem,
    fault.faultLevel,
    fault.handlingMethod,
    fault.determination,
    fault.occurrencePeriod,
    fault.procedure,
    fault.handlingRequirements,
    fault.riskAnalysis,
    flowText,
  ]
    .filter(Boolean)
    .join(' ')
    .toLowerCase();
}

/* ------------------------------------------------------------------ *
 * 默认提示词 / 示例表格（照搬 HTML 文案）
 * ------------------------------------------------------------------ */

const DEFAULT_TABLE_PROMPT = String.raw`你是航天器故障预案表格解析器。请把用户粘贴的中文表格或制表符文本解析为严格 JSON，并用于回填故障处置流程配置页面。

必须遵守：
1. 只输出一个合法 JSON 对象，不要输出 Markdown、代码围栏、解释或多余文字。
2. 不得虚构表格中不存在的故障编号、指令代号、参数、遥测量、阈值或备注；缺失值使用空字符串或空数组。
3. 保留原始处置顺序。独立出现的"继续异常""仍异常""否则"等内容必须输出为 type="judge" 的流程步骤，不能拼到指令名称中。
4. "故障判定"放入 fault.determination；若能识别明确的遥测参数及规则，同时填入 determinationConditions，否则使用空数组。
5. 遥测规则 operator 仅允许：between、notBetween、gt、gte、lt、lte、eq、notUpdate、update。
6. "计数+1、计数加1、正常增加、发生变化"优先映射为 update；"不增加、不更新、无变化"映射为 notUpdate；"状态:某值"映射为 eq。
7. 条件无法可靠结构化时，conditions 或 telemetryConditions 必须为空，不要猜测。
8. 每条指令输出 commandCode、commandName、commandParams、telemetryConditions、remarks。
9. flow 必须是按原表顺序排列的 judge/command 数组。
10. 中文多行文本保留语义，可使用 \n。

JSON 结构必须为：
{
  "fault": {
    "faultNo": "",
    "faultName": "",
    "responsibilitySubsystem": "",
    "faultLevel": "",
    "relatedSubsystem": "",
    "handlingMethod": "",
    "usedBefore": "",
    "determination": "",
    "determinationLogic": "AND",
    "determinationConditions": [
      { "signalCode": "", "signalPath": "", "operator": "update", "min": "", "max": "", "value": "" }
    ],
    "occurrencePeriod": "",
    "procedure": "",
    "handlingRequirements": "",
    "riskAnalysis": ""
  },
  "flow": [
    {
      "type": "command",
      "commandCode": "",
      "commandName": "",
      "commandParams": "",
      "telemetryLogic": "AND",
      "telemetryConditions": [],
      "remarks": ""
    },
    { "type": "judge", "description": "继续异常", "logic": "AND", "conditions": [] }
  ]
}`;

const DEFAULT_DOCUMENT_PROMPT = String.raw`你是卫星在轨故障预案文档解析器。请读取已上传的 DOC 或 DOCX 文档，只解析标题为"卫星在轨故障预案"的章节，并把该章节中的全部故障转换为紧凑、严格、可解析的 JSON。

必须遵守：
1. 只输出一个合法 JSON 对象，不要输出 Markdown、代码围栏、解释或前后缀文字。
2. 必须先定位"卫星在轨故障预案"章节。目录中的标题不算正文；应读取该章节正文，直到下一个同级或更高级章节开始。
3. 若文档没有该章节，返回 chapterFound=false、faults=[]，并在 warnings 中说明"未找到【卫星在轨故障预案】章节"。不得从其他章节猜测或生成故障。
4. 章节内每一个独立故障必须输出为 faults 数组中的一个对象，保持文档原始顺序，不得遗漏、合并或虚构。
5. 每个故障对象包含 fault 与 flow。表格跨页、合并单元格或换行时，应按语义恢复字段。
6. 独立出现的"继续异常""仍异常""否则""若不满足"等内容必须输出为 type="judge" 的流程步骤。
7. condition operator 仅允许：between、notBetween、gt、gte、lt、lte、eq、notUpdate、update。
8. "计数+1、计数加1、正常增加、发生变化"映射为 update；"不增加、不更新、无变化"映射为 notUpdate；"状态:某值"映射为 eq。
9. 无法可靠结构化的条件必须使用空数组，不得猜测。空判读在页面中会显示黄色预警。
10. 指令代号、指令名称、参数、遥测判断、备注必须分别保存。保留中文原文和执行顺序。
11. 若章节中的故障数量较多，仍须输出全部故障；JSON 尽量紧凑，避免重复说明。
12. 输出必须包含 JSON 关键词并严格符合以下结构：

{
  "chapterFound": true,
  "chapterTitle": "卫星在轨故障预案",
  "documentTitle": "",
  "warnings": [],
  "faults": [
    {
      "fault": {
        "faultNo": "",
        "faultName": "",
        "responsibilitySubsystem": "",
        "faultLevel": "",
        "relatedSubsystem": "",
        "handlingMethod": "",
        "usedBefore": "",
        "determination": "",
        "determinationLogic": "AND",
        "determinationConditions": [],
        "occurrencePeriod": "",
        "procedure": "",
        "handlingRequirements": "",
        "riskAnalysis": ""
      },
      "flow": [
        {
          "type": "command",
          "commandCode": "",
          "commandName": "",
          "commandParams": "",
          "telemetryLogic": "AND",
          "telemetryConditions": [],
          "remarks": ""
        },
        { "type": "judge", "description": "继续异常", "logic": "AND", "conditions": [] }
      ]
    }
  ]
}`;

const DEFAULT_TABLE_INPUT = `故障编号\tE101\t故障名称\t星务无法接收间接指令或数据块
责任分系统\t星载计算机\t故障等级\tⅡ
相关分系统\t测控
处理方式\t地面处理\t是否发生使用过\t否
故障判定\t卫星处于测控弧段时，地面站发送指令或者数据块。测控的遥测中的上注指令计数正常增加，但星务遥测“上注指令接收计数”不增加。
发生时段\t状态建立/正常运行阶段
处理程序\t发送直接指令测控A复位FPGA；
继续异常，发送直接指令星载机复位；
继续异常，当班机为A机，发送星载机主关备开，当班机为B机，发送星载机主开备关。
遥控指令和遥测参数变化\t指令代号\t指令名称\t指令参数\t遥测判断\t备注
\tK19\t测控A复位FPGA\t\tTMG015直接指令执行计数:+1\t
\t继续异常
\tK16\t星载机复位\t\tTMG015：直接指令执行计数加1\t
\t继续异常
\tK16\t星载机复位\t\tTMG015：直接指令执行计数加1\t
\t继续异常
\tK02\t星载机A关B开\t\tTMS546：星载机状态:B机当班\t当班机为A机时发送
\tK01\t星载机A开B关\t\tTMS546：星载机状态:A机当班\t当班机为B机时发送
处理要求与注意事项\t上行遥控通道正常，下行遥测通道正常；
载荷X测控链路畅通；
风险分析\t处置过程无次生风险`;

/* ------------------------------------------------------------------ *
 * 详情内容
 * ------------------------------------------------------------------ */

const FaultDetailContent: React.FC<{ entry: FaultLibraryEntry }> = ({ entry }) => {
  const fault = entry.fault || ({} as RawFault);
  const fields: Array<[string, string | undefined, boolean]> = [
    ['故障编号', fault.faultNo, false],
    ['故障名称', fault.faultName, false],
    ['故障等级', fault.faultLevel, false],
    ['责任分系统', fault.responsibilitySubsystem, false],
    ['相关分系统', fault.relatedSubsystem, false],
    ['处理方式', fault.handlingMethod, false],
    ['是否发生使用过', fault.usedBefore, false],
    ['发生时段', fault.occurrencePeriod, false],
    ['故障判定', fault.determination, true],
    ['处理程序', fault.procedure, true],
    ['处理要求与注意事项', fault.handlingRequirements, true],
    ['风险分析', fault.riskAnalysis, true],
  ];

  const flowRows = entry.flow || [];

  return (
    <div className="fault-library-detail">
      <div className="fault-detail-grid">
        {fields.map(([label, value, wide]) => (
          <div className={`fault-detail-field${wide ? ' wide' : ''}`} key={label}>
            <div className="fault-detail-label">{label}</div>
            <div className="fault-detail-value">{value || '未配置'}</div>
          </div>
        ))}
      </div>

      <h3 className="fault-detail-flow-title">处置流程</h3>
      <table className="fault-detail-flow">
        <thead>
          <tr>
            <th style={{ width: 74 }}>类型</th>
            <th>描述 / 指令</th>
            <th>条件 / 遥测判断</th>
            <th>参数 / 备注</th>
          </tr>
        </thead>
        <tbody>
          <tr className="judge-row">
            <td>判读</td>
            <td>{fault.determination || '未配置故障判定'}</td>
            <td>{conditionListSummary(fault.determinationConditions)}</td>
            <td />
          </tr>
          {flowRows.length ? (
            flowRows.map((step, index) => {
              const type = String(step.type || '').toLowerCase();
              if (type === 'judge') {
                return (
                  <tr className="judge-row" key={index}>
                    <td>判读</td>
                    <td>{step.description || step.desc || '未配置判读描述'}</td>
                    <td>{conditionListSummary(step.conditions)}</td>
                    <td />
                  </tr>
                );
              }
              return (
                <tr key={index}>
                  <td>指令</td>
                  <td>
                    {[step.commandCode, step.commandName].filter(Boolean).join('_') || '未命名指令'}
                  </td>
                  <td>{conditionListSummary(step.telemetryConditions)}</td>
                  <td>{[step.commandParams, step.remarks].filter(Boolean).join('\n')}</td>
                </tr>
              );
            })
          ) : (
            <tr>
              <td colSpan={4} style={{ textAlign: 'center', color: '#64748b' }}>
                暂无后续流程
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
};

/* ------------------------------------------------------------------ *
 * 主组件
 * ------------------------------------------------------------------ */

const FaultLibraryPanel: React.FC = () => {
  const {
    library,
    setLibrary,
    libraryMeta,
    setLibraryMeta,
    clearLibrary,
    selectedLibraryId,
    setSelectedLibraryId,
    applyFaultData,
  } = useFaultDisposal();

  const [searchText, setSearchText] = useState('');
  const [levelFilter, setLevelFilter] = useState('');
  const [status, setStatus] = useState<{ msg: string; type: string }>({
    msg: '仅解析标题为“卫星在轨故障预案”的章节；未找到该章节时不会误导入其他内容。',
    type: '',
  });

  const [workspaceId, setWorkspaceId] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [showKey, setShowKey] = useState(false);
  const [model, setModel] = useState('qwen3.7-plus');
  const [documentModel, setDocumentModel] = useState('qwen-doc-turbo');
  const [prompt, setPrompt] = useState(DEFAULT_TABLE_PROMPT);
  const [documentPrompt, setDocumentPrompt] = useState(DEFAULT_DOCUMENT_PROMPT);
  const [tableInput, setTableInput] = useState(DEFAULT_TABLE_INPUT);
  const [deleteUploadedFileAfterParse, setDeleteUploadedFileAfterParse] = useState(true);
  const [bailianStatus, setBailianStatus] = useState<{ msg: string; type: string }>({
    msg: '尚未调用百炼 API。',
    type: '',
  });
  const [lastResult, setLastResult] = useState('');
  const [detailEntry, setDetailEntry] = useState<FaultLibraryEntry | null>(null);

  const fileInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(BAILIAN_SETTINGS_KEY) || '{}');
      if (typeof saved.workspaceId === 'string') setWorkspaceId(saved.workspaceId);
      if (typeof saved.model === 'string') setModel(saved.model);
      if (typeof saved.documentModel === 'string') setDocumentModel(saved.documentModel);
      if (typeof saved.prompt === 'string') setPrompt(saved.prompt);
      if (typeof saved.documentPrompt === 'string') setDocumentPrompt(saved.documentPrompt);
    } catch {
      /* 忽略损坏的设置 */
    }
  }, []);

  const setBailian = (msg: string, type = '') => setBailianStatus({ msg, type });

  const filtered = useMemo(() => {
    const keyword = searchText.trim().toLowerCase();
    const level = levelFilter.trim();
    return library.filter((entry) => {
      const entryLevel = String(entry.fault?.faultLevel || '');
      const levelMatch = !level || entryLevel.includes(level);
      const keywordMatch = !keyword || librarySearchText(entry).includes(keyword);
      return levelMatch && keywordMatch;
    });
  }, [library, searchText, levelFilter]);

  const sourceLabel = libraryMeta.sourceFileName
    ? `${libraryMeta.sourceFileName} · ${
        libraryMeta.chapterFound
          ? `已读取【${libraryMeta.chapterTitle || '卫星在轨故障预案'}】`
          : '未找到目标章节'
      }`
    : '尚未导入故障预案';

  /* ---------------- 解析表格并回填当前配置 ---------------- */
  const handleParseTable = async () => {
    const sourceText = tableInput.trim();
    if (!sourceText) {
      setBailian('请先粘贴待解析的表格数据。', 'error');
      return;
    }
    if (!prompt.trim()) {
      setBailian('默认提示词不能为空。', 'error');
      return;
    }
    if (!apiKey.trim()) {
      setBailian('请填写百炼 API Key（仅在本次请求中使用，不会保存）。', 'error');
      return;
    }

    setBailian('正在调用解析接口，请勿重复点击……', 'loading');
    try {
      const resp = await fetch(ANALYZE_TABLE_ENDPOINT, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ text: sourceText, prompt, apiKey, workspaceId, model }),
      });
      if (!resp.ok) throw new Error(`解析接口返回 HTTP ${resp.status}`);
      const parsed = extractJsonObject(await resp.text());
      setLastResult(JSON.stringify(parsed, null, 2));

      const fault = (parsed.fault || {}) as RawFault;
      const flow: RawStep[] = Array.isArray(parsed.flow)
        ? parsed.flow
        : Array.isArray(parsed.steps)
        ? parsed.steps
        : [];

      applyFaultData(fault, flow, {
        determination: fault.determination,
        determinationConditions: fault.determinationConditions,
        determinationLogic: fault.determinationLogic,
      });

      const judgeCount = flow.filter((s) => String(s.type || '').toLowerCase() === 'judge').length + 1;
      const commandCount = flow.filter((s) => String(s.type || '').toLowerCase() === 'command').length;
      setBailian(
        `解析并回填完成：${judgeCount} 个判读节点、${commandCount} 个指令节点。`,
        'success',
      );
      message.success('百炼解析结果已回填当前配置');
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      setBailian(`${msg}（后端 ${ANALYZE_TABLE_ENDPOINT} 接口待接入）`, 'error');
      message.error(`解析失败：${msg}`);
    }
  };

  /* ---------------- 测试连接 ---------------- */
  const handleTestConnection = async () => {
    if (!apiKey.trim()) {
      setBailian('请先填写百炼 API Key。', 'error');
      return;
    }
    setBailian('正在测试解析接口连接……', 'loading');
    try {
      const resp = await fetch(ANALYZE_TEST_ENDPOINT, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ apiKey, workspaceId, model }),
      });
      if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
      setBailian('解析接口连接成功。', 'success');
      message.success('解析接口连接成功');
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      setBailian(`连接失败：${msg}（后端接口待接入）`, 'error');
      message.error(`连接失败：${msg}`);
    }
  };

  const handleSaveSettings = () => {
    try {
      localStorage.setItem(
        BAILIAN_SETTINGS_KEY,
        JSON.stringify({ workspaceId, model, documentModel, prompt, documentPrompt }),
      );
      message.success('已保存非密钥设置；API Key 未保存');
      setBailian('WorkspaceId、两个模型和两套提示词已保存。API Key 出于安全考虑不会保存。', 'success');
    } catch {
      message.error('保存设置失败');
    }
  };

  /* ---------------- 导入 DOC/DOCX 预案 ---------------- */
  const handleImportFile = async (file: File) => {
    const fileName = String(file.name || '');
    const ext = fileName.toLowerCase().split('.').pop();
    if (!['doc', 'docx'].includes(ext || '')) {
      setStatus({ msg: '仅支持导入 .doc 或 .docx 故障预案文件', type: 'error' });
      return;
    }
    if (!apiKey.trim()) {
      setStatus({ msg: '请先在「百炼智能解析」面板填写 API Key 后再导入。', type: 'error' });
      return;
    }
    if (!documentPrompt.trim()) {
      setBailian('故障预案文档解析提示词不能为空', 'error');
      return;
    }

    setStatus({ msg: `正在上传 ${fileName} 到解析接口……`, type: 'loading' });
    try {
      const formData = new FormData();
      formData.append('file', file, fileName);
      formData.append('prompt', documentPrompt);
      formData.append('apiKey', apiKey);
      formData.append('workspaceId', workspaceId);
      formData.append('model', documentModel);
      formData.append('deleteAfterParse', String(deleteUploadedFileAfterParse));

      const resp = await fetch(ANALYZE_DOCUMENT_ENDPOINT, { method: 'POST', body: formData });
      if (!resp.ok) throw new Error(`解析接口返回 HTTP ${resp.status}`);
      const parsed = extractJsonObject(await resp.text());
      setLastResult(JSON.stringify(parsed, null, 2));

      const payload = normalizeFaultLibraryPayload(parsed, fileName);
      setLibrary(payload.faults);
      setSelectedLibraryId(null);
      setLibraryMeta({
        sourceFileName: fileName,
        documentTitle: payload.documentTitle,
        chapterTitle: payload.chapterTitle,
        chapterFound: payload.chapterFound,
        warnings: payload.warnings,
      });
      setSearchText('');
      setLevelFilter('');

      if (!payload.chapterFound) {
        setStatus({
          msg: payload.warnings.join('；') || '未找到【卫星在轨故障预案】章节',
          type: 'warning',
        });
        return;
      }
      if (!payload.faults.length) {
        setStatus({
          msg: '已找到【卫星在轨故障预案】章节，但未解析到可用故障记录。',
          type: 'warning',
        });
        return;
      }
      const warningSuffix = payload.warnings.length ? `；提示：${payload.warnings.join('；')}` : '';
      setStatus({
        msg: `导入完成：共解析 ${payload.faults.length} 个卫星在轨故障${warningSuffix}`,
        type: 'success',
      });
      message.success(`已导入 ${payload.faults.length} 个故障`);
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      setStatus({ msg: `导入失败：${msg}（后端 ${ANALYZE_DOCUMENT_ENDPOINT} 接口待接入）`, type: 'error' });
      setBailian(`导入失败：${msg}`, 'error');
      message.error(`导入失败：${msg}`);
    } finally {
      if (fileInputRef.current) fileInputRef.current.value = '';
    }
  };

  const openDetail = (entry: FaultLibraryEntry) => {
    setSelectedLibraryId(entry.id);
    setDetailEntry(entry);
  };

  const loadDetail = () => {
    if (!detailEntry) return;
    applyFaultData(detailEntry.fault, detailEntry.flow, {
      determination: detailEntry.fault.determination,
      determinationConditions: detailEntry.fault.determinationConditions,
      determinationLogic: detailEntry.fault.determinationLogic,
    });
    setDetailEntry(null);
    message.success(
      `已载入 ${detailEntry.fault.faultNo || ''} ${detailEntry.fault.faultName || ''}`.trim(),
    );
  };

  const handleClear = () => {
    clearLibrary();
    setSearchText('');
    setLevelFilter('');
    setStatus({
      msg: '仅解析标题为“卫星在轨故障预案”的章节；未找到该章节时不会误导入其他内容。',
      type: '',
    });
    message.success('已清空故障列表');
  };

  return (
    <aside className="left-panel">
      <section className="fault-library-panel">
        <div className="fault-library-heading">
          <div>
            <h2>故障列表</h2>
            <div className="fault-library-source" id="faultLibrarySource">
              {sourceLabel}
            </div>
          </div>
          <span className="badge" id="faultLibraryCount">
            {filtered.length} / {library.length} 项
          </span>
        </div>

        <div className="fault-library-query">
          <input
            id="faultLibrarySearch"
            placeholder="查询编号、名称、分系统或判定内容"
            value={searchText}
            onChange={(e) => setSearchText(e.target.value)}
          />
          <select
            id="faultLibraryLevelFilter"
            aria-label="故障等级筛选"
            value={levelFilter}
            onChange={(e) => setLevelFilter(e.target.value)}
          >
            <option value="">全部等级</option>
            <option value="Ⅰ">Ⅰ级</option>
            <option value="Ⅱ">Ⅱ级</option>
            <option value="Ⅲ">Ⅲ级</option>
            <option value="Ⅳ">Ⅳ级</option>
          </select>
        </div>

        <div className="fault-library-actions">
          <input
            id="faultPlanFileInput"
            ref={fileInputRef}
            type="file"
            accept=".doc,.docx,application/msword,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
            hidden
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file) void handleImportFile(file);
            }}
          />
          <button
            className="btn small primary"
            id="btnImportFaultPlan"
            type="button"
            onClick={() => fileInputRef.current?.click()}
          >
            导入 DOC/DOCX 预案
          </button>
          <button className="btn small" id="btnClearFaultLibrary" type="button" onClick={handleClear}>
            清空列表
          </button>
        </div>

        <label className="fault-file-cleanup">
          <input
            id="deleteUploadedFileAfterParse"
            type="checkbox"
            checked={deleteUploadedFileAfterParse}
            onChange={(e) => setDeleteUploadedFileAfterParse(e.target.checked)}
          />
          解析完成后删除百炼云端临时文件
        </label>

        <div id="faultLibraryStatus" className={`fault-library-status ${status.type}`.trim()}>
          {status.msg}
        </div>

        <div id="faultLibraryList" className="fault-library-list">
          {filtered.length ? (
            filtered.map((entry) => {
              const fault = entry.fault || ({} as RawFault);
              const counts = countFlowTypes(entry);
              const active = entry.id === selectedLibraryId ? ' active' : '';
              return (
                <button
                  key={entry.id}
                  className={`fault-library-item${active}`}
                  type="button"
                  onClick={() => openDetail(entry)}
                >
                  <div className="fault-library-item-top">
                    <div className="fault-library-item-title">{fault.faultName || '未命名故障'}</div>
                    <div className="fault-library-item-no">{fault.faultNo || '无编号'}</div>
                  </div>
                  <div className="fault-library-item-meta">
                    <span>{fault.faultLevel || '未定级'}</span>
                    <span>{fault.responsibilitySubsystem || '未配置分系统'}</span>
                    <span>{counts.judges} 个判读</span>
                    <span>{counts.commands} 条指令</span>
                  </div>
                </button>
              );
            })
          ) : (
            <div className="fault-library-empty">
              {library.length ? '没有符合查询条件的故障' : '暂无故障数据'}
            </div>
          )}
        </div>
      </section>

      <div className="divider" />

      <BasicInfoForm />

      <div className="divider" />

      <details className="ai-import-panel" open>
        <summary>
          <span>百炼智能解析与回填</span>
          <span className="badge">文本 / 文档双解析</span>
        </summary>
        <div className="ai-import-body">
          <p className="hint">
            解析粘贴的故障表格（同源后端代理 {ANALYZE_TABLE_ENDPOINT}）；导入的 DOC/DOCX 预案解析标题为
            “卫星在轨故障预案”的章节并渲染至故障列表。API Key 仅在本次请求中使用，不写入产物、不保存到本地设置。
          </p>
          <div className="api-security-tip">
            安全提示：请不要在可分发的产物中固化真实 API Key；下方默认值仅为占位符。
          </div>

          <div className="field">
            <label htmlFor="bailianWorkspaceId">WorkspaceId / API Host</label>
            <input
              id="bailianWorkspaceId"
              value={workspaceId}
              placeholder="例如 llm-xxxx，或完整 API Host"
              autoComplete="off"
              onChange={(e) => setWorkspaceId(e.target.value)}
            />
          </div>

          <div className="field">
            <label htmlFor="bailianApiKey">DASHSCOPE_API_KEY</label>
            <div className="api-key-row">
              <input
                id="bailianApiKey"
                type={showKey ? 'text' : 'password'}
                value={apiKey}
                placeholder="请输入百炼 API Key"
                autoComplete="new-password"
                onChange={(e) => setApiKey(e.target.value)}
              />
              <button
                className="btn small"
                id="btnToggleApiKey"
                type="button"
                onClick={() => setShowKey((v) => !v)}
              >
                {showKey ? '隐藏' : '显示'}
              </button>
            </div>
          </div>

          <div className="field">
            <label htmlFor="bailianModel">粘贴表格解析模型</label>
            <input
              id="bailianModel"
              value={model}
              onChange={(e) => setModel(e.target.value)}
            />
          </div>

          <div className="field">
            <label htmlFor="bailianDocumentModel">DOC/DOCX 文档解析模型</label>
            <input
              id="bailianDocumentModel"
              value={documentModel}
              onChange={(e) => setDocumentModel(e.target.value)}
            />
          </div>

          <div className="field">
            <label htmlFor="bailianEndpoint">请求地址</label>
            <input id="bailianEndpoint" className="readonly" readOnly value={ANALYZE_TABLE_ENDPOINT} />
          </div>

          <div className="field">
            <label htmlFor="bailianPrompt">默认提示词</label>
            <textarea
              id="bailianPrompt"
              className="ai-prompt-textarea"
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
            />
          </div>

          <div className="field">
            <label htmlFor="bailianDocumentPrompt">故障预案文档解析提示词</label>
            <textarea
              id="bailianDocumentPrompt"
              className="ai-prompt-textarea"
              value={documentPrompt}
              onChange={(e) => setDocumentPrompt(e.target.value)}
            />
          </div>

          <div className="field">
            <label htmlFor="bailianTableInput">待解析表格数据</label>
            <textarea
              id="bailianTableInput"
              className="ai-table-textarea"
              value={tableInput}
              onChange={(e) => setTableInput(e.target.value)}
            />
          </div>

          <div className="ai-action-row">
            <button
              className="btn small"
              id="btnSaveBailianSettings"
              type="button"
              onClick={handleSaveSettings}
            >
              保存非密钥设置
            </button>
            <button className="btn small" id="btnTestBailian" type="button" onClick={handleTestConnection}>
              测试连接
            </button>
            <button className="btn small primary" id="btnParseAndFill" type="button" onClick={handleParseTable}>
              解析并回填
            </button>
          </div>

          <div id="bailianStatus" className={`ai-api-status ${bailianStatus.type}`.trim()}>
            {bailianStatus.msg}
          </div>

          <details className="ai-result-details">
            <summary>查看最近一次解析 JSON</summary>
            <textarea id="bailianResultPreview" readOnly spellCheck={false} value={lastResult} />
          </details>
        </div>
      </details>

      <div
        id="faultLibraryModal"
        className={`fault-library-modal${detailEntry ? ' show' : ''}`}
        aria-hidden={detailEntry ? 'false' : 'true'}
      >
        <div
          className="fault-library-modal-backdrop"
          data-fault-modal-close="true"
          onClick={() => setDetailEntry(null)}
        />
        <section className="fault-library-dialog" role="dialog" aria-modal="true">
          <header className="fault-library-dialog-header">
            <div>
              <div className="fault-library-dialog-kicker">故障预案详情</div>
              <h2 id="faultLibraryModalTitle">
                {detailEntry
                  ? `${detailEntry.fault.faultNo || '无编号'} ${detailEntry.fault.faultName || '未命名故障'}`
                  : '故障详情'}
              </h2>
            </div>
            <button
              className="icon-btn fault-library-close"
              id="btnCloseFaultLibraryModal"
              type="button"
              aria-label="关闭"
              onClick={() => setDetailEntry(null)}
            >
              ×
            </button>
          </header>
          <div id="faultLibraryDetail">
            {detailEntry ? <FaultDetailContent entry={detailEntry} /> : null}
          </div>
          <footer className="fault-library-dialog-footer">
            <button
              className="btn"
              id="btnCloseFaultLibraryModalFooter"
              type="button"
              onClick={() => setDetailEntry(null)}
            >
              关闭
            </button>
            <button
              className="btn primary"
              id="btnLoadFaultFromLibrary"
              type="button"
              onClick={loadDetail}
            >
              载入当前故障配置
            </button>
          </footer>
        </section>
      </div>
    </aside>
  );
};

export default FaultLibraryPanel;
