/**
 * 故障处置配置 - 全局状态（FaultDisposalContext.tsx）
 *
 * 对齐参考产物的 state：nodes / selectedId / propertyPanelOpen / pan / zoom /
 * outputMode + 左栏故障基础信息 + 故障库。
 * 组件通过 useFaultDisposal() 消费；所有变更走这里，禁止各自维护重复状态。
 */

import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { message } from 'antd';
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
  AI_IMPORTED_GROUP,
  createConditionConfig,
  createConditionConfigFromParsed,
  registerImportedCommandName,
  splitCommandDisplayName,
  type SignalChoice,
} from './conditionModel';
import { FAULT_ROOT_ID } from './flowModel';
import {
  getSatelliteTree,
  listInstructionGroups,
  listInstructions,
  listSatellites,
} from '@/platform/services/interpretation';

export interface LibraryMeta {
  sourceFileName: string;
  documentTitle: string;
  chapterTitle: string;
  chapterFound: boolean | null;
  warnings: string[];
}

/**
 * 目标卫星下拉选项。
 *
 * - `value` 取 b_satellite.satellite_code，写入 FaultInfo.satelliteCode；
 * - `id` 取 b_satellite.id，用于拉取该卫星的「遥测包 → 遥测参数」树。
 */
export interface SatelliteOption {
  value: string;
  label: string;
  id: string;
}

/** 指令（来自 b_instruction）。 */
export interface InstructionOption {
  id: string;
  /** 指令名称（b_instruction.ins_name）。 */
  name: string;
  /** 指令代号（b_instruction.ins_code）。 */
  code: string;
  /** 展示名 `${代号}_${名称}`，与 FlowNode.commandName 的既有格式保持一致。 */
  displayName: string;
}

/** 指令组（来自 b_instruction_group，含其下指令）。 */
export interface InstructionGroupOption {
  id: string;
  /** 指令组名称（b_instruction_group.ins_group_name），写入 FlowNode.commandGroup。 */
  name: string;
  /** 指令组编码（b_instruction_group.ins_group_code）。 */
  code: string;
  instructions: InstructionOption[];
}

interface FaultDisposalContextValue {
  /* 故障基础信息 */
  fault: FaultInfo;
  updateFault: (patch: Partial<FaultInfo>) => void;
  setFaultType: (type: 'E' | 'G') => void;
  setFaultSeq: (seq: string) => void;

  /* 目标卫星 + 遥测参数目录（判读条件参数下拉的数据源） */
  satellites: SatelliteOption[];
  satellitesLoading: boolean;
  /** 当前目标卫星下可选遥测参数（code = para_code，path = 包名/代号_名称）。 */
  parameterCatalog: SignalChoice[];
  parameterLoading: boolean;
  setSatelliteCode: (code: string) => void;

  /* 指令库（指令节点下拉的数据源） */
  instructionGroups: InstructionGroupOption[];
  instructionsLoading: boolean;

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
  // 目标卫星：新增时为空。必须先选择卫星，才能加载该卫星的遥测参数目录供条件树选择。
  satelliteCode: '',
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

/**
 * 初始流程结构（一个判读分支 + 一条指令配置），仅保留**结构**用于新增场景。
 *
 * 注意：判读条件与遥测监视条件都是空条件树，指令组与指令信息也为空。
 * 原实现内置的示例参数（TM02_遥测参数2 / AD001 等）与示例指令并不存在于
 * b_param / b_instruction 中，会让发布校验失败，已随硬编码清理一并移除；
 * 参数由用户在选定目标卫星后从参数目录中选择。
 */
export function createInitialNodes(): FlowNode[] {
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
      commandGroup: '',
      commandGroupName: '',
      commandName: '',
      commandCode: '',
      commandParams: '',
      commandRemarks: '',
      monitorConditionConfig: createConditionConfig(),
    },
  ];
}

const FaultDisposalContext = createContext<FaultDisposalContextValue | null>(null);

export interface FaultDisposalProviderProps {
  children: React.ReactNode;
  /** 初始故障基础信息；缺省为示例数据（新增场景）。 */
  initialFault?: FaultInfo;
  /** 初始流程节点；缺省为示例流程（新增场景）。 */
  initialNodes?: FlowNode[];
}

/**
 * 故障处置配置全局状态 Provider。
 *
 * initialFault / initialNodes 只在**首次挂载**时生效（useState 惰性初值）。
 * 编辑器按路由 id 加载数据时，必须在数据就绪后再挂载本 Provider（或通过 key 强制重挂载），
 * 否则异步回填的初始值会被忽略 —— 见 FaultDisposalConfig.tsx 的 loading 门控。
 */
export const FaultDisposalProvider: React.FC<FaultDisposalProviderProps> = ({
  children,
  initialFault,
  initialNodes,
}) => {
  const [fault, setFault] = useState<FaultInfo>(() => initialFault ?? DEFAULT_FAULT);
  const [rawNodes, setRawNodes] = useState<FlowNode[]>(() => initialNodes ?? createInitialNodes());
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

  /* 目标卫星 + 遥测参数目录 */
  const [satellites, setSatellites] = useState<SatelliteOption[]>([]);
  const [satellitesLoading, setSatellitesLoading] = useState(false);
  const [parameterCatalog, setParameterCatalog] = useState<SignalChoice[]>([]);
  const [parameterLoading, setParameterLoading] = useState(false);

  /* 指令库 */
  const [instructionGroups, setInstructionGroups] = useState<InstructionGroupOption[]>([]);
  const [instructionsLoading, setInstructionsLoading] = useState(false);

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

  const setSatelliteCode = useCallback((code: string) => {
    setFault((prev) => ({ ...prev, satelliteCode: String(code || '') }));
  }, []);

  /* 目标卫星列表：供编辑器顶部选择，决定后续加载哪颗卫星的参数目录。 */
  useEffect(() => {
    let alive = true;
    setSatellitesLoading(true);
    listSatellites({ page: 1, page_size: 500 })
      .then((resp) => {
        if (!alive) return;
        setSatellites(
          (resp.list || []).map((item) => ({
            value: item.satelliteCode,
            label: `${item.satelliteName}（${item.satelliteCode}）`,
            id: String(item.id),
          })),
        );
      })
      .catch((e: any) => {
        if (alive) message.error(e?.message ?? '加载卫星列表失败');
      })
      .finally(() => {
        if (alive) setSatellitesLoading(false);
      });
    return () => {
      alive = false;
    };
  }, []);

  /**
   * 按目标卫星加载遥测参数目录（b_param）。
   *
   * 这是判读条件「参数下拉」的唯一数据源，取代了原先写死的 5 项示例参数。
   * 过滤规则与后端白名单一致：para_type = 11（无用类）不参与判读；
   * 同一卫星下不同遥测包可能存在同名 para_code，按 code 去重保留首条。
   */
  useEffect(() => {
    const code = String(fault.satelliteCode || '').trim();
    const target = code ? satellites.find((item) => item.value === code) : undefined;
    if (!target) {
      setParameterCatalog([]);
      return () => undefined;
    }

    let alive = true;
    setParameterLoading(true);
    getSatelliteTree(target.id)
      .then((tree) => {
        if (!alive) return;
        const choices: SignalChoice[] = [];
        const seen = new Set<string>();
        (tree.packages || []).forEach((pkg) => {
          (pkg.params || []).forEach((param) => {
            if (param.paraType === 11) return;
            const paramCode = String(param.paraCode || '');
            if (!paramCode || seen.has(paramCode)) return;
            seen.add(paramCode);
            choices.push({
              code: paramCode,
              path: `${pkg.packageName}/${paramCode}_${param.paraName}`,
            });
          });
        });
        setParameterCatalog(choices);
      })
      .catch((e: any) => {
        if (!alive) return;
        setParameterCatalog([]);
        message.error(e?.message ?? '加载卫星遥测参数失败');
      })
      .finally(() => {
        if (alive) setParameterLoading(false);
      });

    return () => {
      alive = false;
    };
  }, [fault.satelliteCode, satellites]);

  /**
   * 按目标卫星加载指令组与指令（b_instruction_group / b_instruction）。
   *
   * 两个接口都一次性拉全量，再在前端按 ins_group_id 分组：一颗卫星的指令通常在
   * 数百条以内，一次加载可避免「每次切换指令组都发请求」，交互更顺畅。
   * 取代了原先写死的指令组A / 指令组B（D3 / D4 / B3 / B4 等假数据）。
   */
  useEffect(() => {
    const code = String(fault.satelliteCode || '').trim();
    const target = code ? satellites.find((item) => item.value === code) : undefined;
    if (!target) {
      setInstructionGroups([]);
      return () => undefined;
    }

    let alive = true;
    setInstructionsLoading(true);
    Promise.all([
      listInstructionGroups({ satellite_id: target.id, page: 1, page_size: 500 }),
      listInstructions({ satellite_id: target.id, page: 1, page_size: 2000 }),
    ])
      .then(([groupResp, instructionResp]) => {
        if (!alive) return;
        const allInstructions = instructionResp.list || [];
        setInstructionGroups(
          (groupResp.list || []).map((group) => ({
            id: String(group.id),
            name: group.insGroupName,
            code: group.insGroupCode,
            instructions: allInstructions
              .filter((item) => String(item.insGroupId) === String(group.id))
              .map((item) => ({
                id: String(item.id),
                name: item.insName,
                code: item.insCode,
                displayName: `${item.insCode}_${item.insName}`,
              })),
          })),
        );
      })
      .catch((e: any) => {
        if (!alive) return;
        setInstructionGroups([]);
        message.error(e?.message ?? '加载卫星指令库失败');
      })
      .finally(() => {
        if (alive) setInstructionsLoading(false);
      });

    return () => {
      alive = false;
    };
  }, [fault.satelliteCode, satellites]);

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

      // 保留目标卫星绑定（satelliteCode 属于流程归属，不随故障库导入而变化），
      // 否则从故障库载入数据会把已选卫星清空、连带参数目录失效。
      setFault((prev) => ({
        ...prev,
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
      }));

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
          const groupCode = registerImportedCommandName(displayName);
          const command: CommandFlowNode = {
            id: genId('cmd'),
            type: 'command',
            parentId,
            commandGroup: groupCode,
            commandGroupName: AI_IMPORTED_GROUP,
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
      satellites,
      satellitesLoading,
      parameterCatalog,
      parameterLoading,
      setSatelliteCode,
      instructionGroups,
      instructionsLoading,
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
      satellites,
      satellitesLoading,
      parameterCatalog,
      parameterLoading,
      setSatelliteCode,
      instructionGroups,
      instructionsLoading,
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

export { FAULT_ROOT_ID, splitCommandDisplayName };
