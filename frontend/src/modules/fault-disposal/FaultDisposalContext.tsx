/**
 * 故障处置配置 - 全局状态（FaultDisposalContext.tsx）
 *
 * 对齐参考产物的 state：nodes / selectedId / propertyPanelOpen / pan / zoom /
 * outputMode + 左栏故障基础信息 + 故障库。
 * 组件通过 useFaultDisposal() 消费；所有变更走这里，禁止各自维护重复状态。
 */

import React, { createContext, useCallback, useContext, useMemo, useRef, useState } from 'react';
import type {
  CommandFlowNode,
  FaultInfo,
  FaultLibraryEntry,
  FlowNode,
  JudgeFlowNode,
  OutputMode,
  RawFault,
  RawStep,
} from './types';
import {
  createConditionConfig,
  createConditionConfigFromParsed,
  createMonitorConditionConfigFromLegacy,
  registerImportedCommandName,
  splitCommandDisplayName,
} from './conditionModel';

export const FAULT_ROOT_ID = 'fault_1';

export interface LibraryMeta {
  sourceFileName: string;
  documentTitle: string;
  chapterTitle: string;
  chapterFound: boolean | null;
  warnings: string[];
}

interface FaultDisposalContextValue {
  /* 故障基础信息 */
  fault: FaultInfo;
  updateFault: (patch: Partial<FaultInfo>) => void;
  setFaultType: (type: 'E' | 'G') => void;
  setFaultSeq: (seq: string) => void;

  /* 流程 */
  nodes: FlowNode[];
  setNodes: (updater: (prev: FlowNode[]) => FlowNode[]) => void;
  updateNode: (id: string, patch: Partial<FlowNode>) => void;
  selectedId: string;
  selectNode: (id: string) => void;
  propertyPanelOpen: boolean;
  openPropertyPanel: (id: string) => void;
  closePropertyPanel: () => void;

  /* 视图 */
  panX: number;
  panY: number;
  zoom: number;
  setPan: (x: number, y: number) => void;
  setZoom: (zoom: number) => void;
  resetView: () => void;

  /* 输出模式 */
  outputMode: OutputMode;
  setOutputMode: (mode: OutputMode) => void;

  /* 故障库 */
  library: FaultLibraryEntry[];
  setLibrary: (entries: FaultLibraryEntry[]) => void;
  libraryMeta: LibraryMeta;
  setLibraryMeta: (patch: Partial<LibraryMeta>) => void;
  clearLibrary: () => void;
  selectedLibraryId: string | null;
  setSelectedLibraryId: (id: string | null) => void;

  /* 故障库 → 当前配置 */
  applyFaultData: (fault: RawFault, flow: RawStep[], topConfig?: TopJudgeConfig) => void;

  /* 快捷操作（返回新建节点 id，供调用方做 3 秒高亮） */
  addJudgeBranch: () => string;
  addCommandChild: (parentId: string) => string;
  addJudgeAfterCommand: (commandId: string) => string;
  deleteNode: (id: string) => void;
}

export interface TopJudgeConfig {
  determination?: string;
  determinationConditions?: RawStep['conditions'];
  determinationLogic?: string;
}

function clampSeq(value: string): string {
  const n = Math.min(999, Math.max(1, Number(String(value).replace(/[^0-9]/g, '') || 1)));
  return String(n);
}

function makeFaultNo(type: 'E' | 'G', seq: string): string {
  return `${type}${clampSeq(seq).padStart(3, '0')}`;
}

export const DEFAULT_FAULT: FaultInfo = {
  faultType: 'E',
  faultSeq: '1',
  faultNo: 'E001',
  faultName: '示例故障',
  faultLevel: 'Ⅰ级',
  subSystem: '综合电子分系统',
  relatedSubSystem: '',
  handlingMethod: '自动处置',
  usedBefore: '否',
  occurPhase: '全时段',
  handlingProcedure: '标准处置程序',
  handlingRequirements:
    '确认上行遥控通道、下行遥测通道正常；处置过程中持续监视关键遥测参数。',
  riskAnalysis: '处置过程无已识别次生风险。',
};

/** 初始流程：与参考产物一致（一个判读分支 + 一条指令配置）。 */
function createInitialNodes(): FlowNode[] {
  return [
    { id: FAULT_ROOT_ID, type: 'fault', name: DEFAULT_FAULT.faultName, number: DEFAULT_FAULT.faultNo },
    {
      id: 'judge_1',
      type: 'judge',
      parentId: FAULT_ROOT_ID,
      conditionConfig: createConditionConfig(),
      desc: '',
      descAuto: true,
    },
    {
      id: 'cmd_1',
      type: 'command',
      parentId: 'judge_1',
      commandGroup: '指令组A',
      commandName: 'D3_授时模式设置指令',
      commandCode: 'D3',
      commandParams: '',
      commandRemarks: '',
      // 参考产物初始值：遥测监视参数 TM02_遥测参数2，在范围内 10~20。
      monitorConditionConfig: createMonitorConditionConfigFromLegacy([
        { telemetry: 'TM02_遥测参数2', formula: '在范围内', value: '10~20' },
      ]),
    },
  ];
}

const FaultDisposalContext = createContext<FaultDisposalContextValue | null>(null);

export const FaultDisposalProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [fault, setFault] = useState<FaultInfo>(DEFAULT_FAULT);
  const [rawNodes, setRawNodes] = useState<FlowNode[]>(() => createInitialNodes());
  const [selectedId, setSelectedId] = useState<string>(FAULT_ROOT_ID);
  const [propertyPanelOpen, setPropertyPanelOpen] = useState(true);
  const [pan, setPanState] = useState({ x: 80, y: 60 });
  const [zoom, setZoomState] = useState(1);
  const [outputMode, setOutputModeState] = useState<OutputMode>('markdown');

  const [library, setLibraryState] = useState<FaultLibraryEntry[]>([]);
  const [libraryMeta, setLibraryMetaState] = useState<LibraryMeta>({
    sourceFileName: '',
    documentTitle: '',
    chapterTitle: '',
    chapterFound: null,
    warnings: [],
  });
  const [selectedLibraryId, setSelectedLibraryId] = useState<string | null>(null);

  const nextIdRef = useRef(100);
  const genId = useCallback((prefix: string) => {
    nextIdRef.current += 1;
    return `${prefix}_${Date.now()}_${nextIdRef.current}`;
  }, []);

  const updateFault = useCallback((patch: Partial<FaultInfo>) => {
    setFault((prev) => ({ ...prev, ...patch }));
  }, []);

  const setFaultType = useCallback((type: 'E' | 'G') => {
    setFault((prev) => ({ ...prev, faultType: type, faultNo: makeFaultNo(type, prev.faultSeq) }));
  }, []);

  const setFaultSeq = useCallback((seq: string) => {
    const next = clampSeq(seq);
    setFault((prev) => ({ ...prev, faultSeq: next, faultNo: makeFaultNo(prev.faultType, next) }));
  }, []);

  const setNodes = useCallback((updater: (prev: FlowNode[]) => FlowNode[]) => {
    setRawNodes((prev) => updater(prev));
  }, []);

  const updateNode = useCallback((id: string, patch: Partial<FlowNode>) => {
    setRawNodes((prev) =>
      prev.map((n) => (n.id === id ? ({ ...n, ...patch } as FlowNode) : n)),
    );
  }, []);

  const selectNode = useCallback((id: string) => {
    setSelectedId(id);
    setPropertyPanelOpen(true);
  }, []);

  const openPropertyPanel = useCallback((id: string) => {
    setSelectedId(id);
    setPropertyPanelOpen(true);
  }, []);

  const closePropertyPanel = useCallback(() => {
    setPropertyPanelOpen(false);
  }, []);

  const setPan = useCallback((x: number, y: number) => setPanState({ x, y }), []);
  const setZoom = useCallback((z: number) => setZoomState(z), []);
  const resetView = useCallback(() => {
    setPanState({ x: 80, y: 60 });
    setZoomState(1);
  }, []);

  const setOutputMode = useCallback((mode: OutputMode) => setOutputModeState(mode), []);

  const setLibrary = useCallback((entries: FaultLibraryEntry[]) => {
    setLibraryState(entries);
  }, []);

  const setLibraryMeta = useCallback((patch: Partial<LibraryMeta>) => {
    setLibraryMetaState((prev) => ({ ...prev, ...patch }));
  }, []);

  const clearLibrary = useCallback(() => {
    setLibraryState([]);
    setSelectedLibraryId(null);
    setLibraryMetaState({
      sourceFileName: '',
      documentTitle: '',
      chapterTitle: '',
      chapterFound: null,
      warnings: [],
    });
  }, []);

  /* ---------------------------------------------------------------- *
   * 故障库 → 当前配置（等价 HTML applyParsedFaultData）
   * ---------------------------------------------------------------- */

  const applyFaultData = useCallback(
    (rawFault: RawFault, flow: RawStep[], topConfig?: TopJudgeConfig) => {
      const typeMatch = String(rawFault.faultNo || rawFault.number || '')
        .trim()
        .toUpperCase()
        .match(/^([EG])\s*0*(\d{1,3})$/);
      const type: 'E' | 'G' = typeMatch ? (typeMatch[1] as 'E' | 'G') : 'E';
      const seq = typeMatch ? String(Math.max(1, Math.min(999, Number(typeMatch[2])))) : '1';

      const usedBeforeRaw = String(rawFault.usedBefore || '').trim();
      const usedBefore = ['否', '是', '未知'].includes(usedBeforeRaw) ? usedBeforeRaw : '未知';

      setFault({
        faultType: type,
        faultSeq: seq,
        faultNo: makeFaultNo(type, seq),
        faultName: String(rawFault.faultName || rawFault.name || '').trim() || '未命名故障',
        faultLevel:
          String(rawFault.faultLevel || '').trim().replace(/^([ⅠⅡⅢⅣ])$/, '$1级') || 'Ⅰ级',
        subSystem: String(rawFault.responsibilitySubsystem || rawFault.subsystem || '').trim(),
        relatedSubSystem: String(rawFault.relatedSubsystem || '').trim(),
        handlingMethod: String(rawFault.handlingMethod || rawFault.handling || '').trim(),
        usedBefore,
        occurPhase: String(rawFault.occurrencePeriod || rawFault.period || '').trim(),
        handlingProcedure: String(rawFault.procedure || '').trim(),
        handlingRequirements: String(rawFault.handlingRequirements || '').trim(),
        riskAnalysis: String(
          rawFault.riskAnalysis || rawFault.riskAnalysisDescription || '',
        ).trim(),
      });

      const nodes: FlowNode[] = [
        {
          id: FAULT_ROOT_ID,
          type: 'fault',
          name: String(rawFault.faultName || rawFault.name || '').trim() || '未命名故障',
          number: makeFaultNo(type, seq),
        },
      ];

      const topJudge: JudgeFlowNode = {
        id: genId('judge'),
        type: 'judge',
        parentId: FAULT_ROOT_ID,
        conditionConfig: createConditionConfigFromParsed(
          topConfig?.determinationConditions || [],
          topConfig?.determinationLogic || 'AND',
        ),
        desc: String(
          topConfig?.determination ||
            rawFault.determination ||
            rawFault.faultDetermination ||
            '未配置故障判定条件',
        ).trim(),
        descAuto: false,
      };
      nodes.push(topJudge);

      let parentId = topJudge.id;
      (flow || []).forEach((step) => {
        if (!step || typeof step !== 'object') return;
        const stepType = String(step.type || '').toLowerCase();

        if (stepType === 'judge') {
          const judge: JudgeFlowNode = {
            id: genId('judge'),
            type: 'judge',
            parentId,
            conditionConfig: createConditionConfigFromParsed(step.conditions, step.logic || 'AND'),
            desc: String(step.description || step.desc || '未配置判读条件').trim(),
            descAuto: false,
          };
          nodes.push(judge);
          parentId = judge.id;
        } else if (stepType === 'command') {
          const commandCode = String(step.commandCode || '').trim();
          const nameOnly = String(step.commandName || '未命名指令').trim() || '未命名指令';
          const displayName = commandCode ? `${commandCode}_${nameOnly}` : nameOnly;
          const group = registerImportedCommandName(displayName);
          const command: CommandFlowNode = {
            id: genId('cmd'),
            type: 'command',
            parentId,
            commandGroup: group,
            commandName: displayName,
            commandCode,
            commandParams: String(step.commandParams || '').trim(),
            commandRemarks: String(step.remarks || '').trim(),
            monitorConditionConfig: createConditionConfigFromParsed(
              step.telemetryConditions,
              step.telemetryLogic || 'AND',
            ),
          };
          nodes.push(command);
          parentId = command.id;
        }
      });

      setRawNodes(nodes);
      setSelectedId(topJudge.id);
      setPropertyPanelOpen(true);
      setPanState({ x: 80, y: 60 });
      setZoomState(1);
    },
    [genId],
  );

  /* ---------------------------------------------------------------- *
   * 快捷操作（等价 HTML addJudgeBranch / addCommandChild / addJudgeAfterCommand / deleteNode）
   * ---------------------------------------------------------------- */

  const addJudgeBranch = useCallback(() => {
    const node: JudgeFlowNode = {
      id: genId('judge'),
      type: 'judge',
      parentId: FAULT_ROOT_ID,
      conditionConfig: createConditionConfig(),
      desc: '',
      descAuto: true,
    };
    setRawNodes((prev) => [...prev, node]);
    setSelectedId(node.id);
    setPropertyPanelOpen(true);
    return node.id;
  }, [genId]);

  const addCommandChild = useCallback(
    (parentId: string) => {
      const node: CommandFlowNode = {
        id: genId('cmd'),
        type: 'command',
        parentId,
        commandGroup: '指令组A',
        commandName: 'D3_授时模式设置指令',
        commandCode: 'D3',
        commandParams: '',
        commandRemarks: '',
        monitorConditionConfig: createConditionConfig(),
      };
      setRawNodes((prev) => {
        const parent = prev.find((n) => n.id === parentId);
        const existingChild = prev.find(
          (n) => (n.type === 'command' || n.type === 'judge') && n.parentId === parentId,
        );
        // 判读 / 指令节点均支持插入：若已有下级流程，则原下级流程自动接到新节点之后。
        if (parent && (parent.type === 'judge' || parent.type === 'command') && existingChild) {
          const rewired = prev.map((n) =>
            n.id === existingChild.id ? ({ ...n, parentId: node.id } as FlowNode) : n,
          );
          return [...rewired, node];
        }
        return [...prev, node];
      });
      setSelectedId(node.id);
      setPropertyPanelOpen(true);
      return node.id;
    },
    [genId],
  );

  const addJudgeAfterCommand = useCallback(
    (commandId: string) => {
      const node: JudgeFlowNode = {
        id: genId('judge'),
        type: 'judge',
        parentId: commandId,
        conditionConfig: createConditionConfig(),
        desc: '',
        descAuto: true,
      };
      setRawNodes((prev) => {
        const children = prev.filter(
          (n) => (n.type === 'command' || n.type === 'judge') && n.parentId === commandId,
        );
        const nextJudge = children.find((n) => n.type === 'judge');
        const nextFlow = children[0];
        // 已有并列判读时直接并列；后面是指令则插入到当前指令与原后续流程之间。
        if (!nextJudge && nextFlow) {
          const rewired = prev.map((n) =>
            n.id === nextFlow.id ? ({ ...n, parentId: node.id } as FlowNode) : n,
          );
          return [...rewired, node];
        }
        return [...prev, node];
      });
      setSelectedId(node.id);
      setPropertyPanelOpen(true);
      return node.id;
    },
    [genId],
  );

  const deleteNode = useCallback(
    (id: string) => {
      setRawNodes((prev) => {
        const node = prev.find((n) => n.id === id);
        if (!node || node.type === 'fault') return prev;

        // 指令节点：只删当前指令，后续流程自动接到上一级。
        if (node.type === 'command') {
          const nextFlow = prev.find(
            (n) => (n.type === 'command' || n.type === 'judge') && n.parentId === id,
          );
          const without = prev.filter((n) => n.id !== id);
          if (!nextFlow) return without;
          return without.map((n) =>
            n.id === nextFlow.id ? ({ ...n, parentId: node.parentId } as FlowNode) : n,
          );
        }

        // 判读节点：删除当前判读及其后续完整流程。
        const toDelete = new Set<string>([id]);
        let changed = true;
        while (changed) {
          changed = false;
          prev.forEach((n) => {
            if (
              isFlowChildNode(n) &&
              n.parentId &&
              toDelete.has(n.parentId) &&
              !toDelete.has(n.id)
            ) {
              toDelete.add(n.id);
              changed = true;
            }
          });
        }
        return prev.filter((n) => !toDelete.has(n.id));
      });
    },
    [],
  );

  /* fault 信息同步进故障根节点 */
  const nodes = useMemo<FlowNode[]>(
    () =>
      rawNodes.map((n) =>
        n.type === 'fault' ? { ...n, name: fault.faultName, number: fault.faultNo } : n,
      ),
    [rawNodes, fault.faultName, fault.faultNo],
  );

  const value = useMemo<FaultDisposalContextValue>(
    () => ({
      fault,
      updateFault,
      setFaultType,
      setFaultSeq,
      nodes,
      setNodes,
      updateNode,
      selectedId,
      selectNode,
      propertyPanelOpen,
      openPropertyPanel,
      closePropertyPanel,
      panX: pan.x,
      panY: pan.y,
      zoom,
      setPan,
      setZoom,
      resetView,
      outputMode,
      setOutputMode,
      library,
      setLibrary,
      libraryMeta,
      setLibraryMeta,
      clearLibrary,
      selectedLibraryId,
      setSelectedLibraryId,
      applyFaultData,
      addJudgeBranch,
      addCommandChild,
      addJudgeAfterCommand,
      deleteNode,
    }),
    [
      fault,
      updateFault,
      setFaultType,
      setFaultSeq,
      nodes,
      setNodes,
      updateNode,
      selectedId,
      selectNode,
      propertyPanelOpen,
      openPropertyPanel,
      closePropertyPanel,
      pan.x,
      pan.y,
      zoom,
      setPan,
      setZoom,
      resetView,
      outputMode,
      setOutputMode,
      library,
      setLibrary,
      libraryMeta,
      setLibraryMeta,
      clearLibrary,
      selectedLibraryId,
      applyFaultData,
      addJudgeBranch,
      addCommandChild,
      addJudgeAfterCommand,
      deleteNode,
    ],
  );

  return (
    <FaultDisposalContext.Provider value={value}>{children}</FaultDisposalContext.Provider>
  );
};

function isFlowChildNode(node: FlowNode): node is JudgeFlowNode | CommandFlowNode {
  return node.type === 'judge' || node.type === 'command';
}

export function useFaultDisposal(): FaultDisposalContextValue {
  const ctx = useContext(FaultDisposalContext);
  if (!ctx) {
    throw new Error('useFaultDisposal 必须在 FaultDisposalProvider 内使用');
  }
  return ctx;
}

export { splitCommandDisplayName };
