import { create } from 'zustand';
import { fetchConfigItems, saveConfigItems } from './api';
import type { ConfigItem, ConfigItemDetail } from './types';

/**
 * 参数判读规则 — 配置 Store（服务端持久化）
 *
 * 语义（2026-08-05 修正）：配置从空起步，参数规则由用户**逐个添加**。
 * overrides = 当前配置的已添加项：itemGUID → 规则详情（含备注），存在即"参与校验"。
 *
 * 双模兼容（见 plan.md AD-7）：
 * - 有激活配置（activeConfigId 非空）：getEffectiveEnabled = itemGUID ∈ 已添加项；
 * - 无激活配置（如报告页 DailyReport 直入场景）：getEffectiveEnabled 恒为 true，
 *   保持报告页"默认全部展示"的既有行为（DailyReport.tsx 零改动）。
 *
 * DailyReport.tsx 消费的键（selectedStyleCode/selectedParentGUID/selectedParentLabel/
 * overrides/loadOverrides/updateRemark/getEffectiveEnabled/getRemark）签名保持不变。
 */

/** 已添加项集合：itemGUID → 规则详情 */
export type CheckedItemMap = Record<string, ConfigItemDetail>;

interface RuleOverrideState {
  /** 当前激活配置 ID，'' 表示无（报告页兼容模式） */
  activeConfigId: string;
  /** 当前选中型号编码（如 KT_4_B_JD），供报告页共享 */
  selectedStyleCode: string;
  /** 当前选中数据版本（批次 GUID，string），供报告页共享 */
  selectedParentGUID: string;
  /** 当前选中卫星的标签（用于展示） */
  selectedParentLabel: string;
  /** 当前配置的已添加项（存在即参与校验） */
  overrides: CheckedItemMap;
  /** 加载/保存时的基线快照（用于计算 dirty） */
  baseline: CheckedItemMap;
  /** 相对基线的未保存变更条数 */
  dirtyCount: number;
  /** 保存中 */
  saving: boolean;

  setSelectedStyleCode: (styleCode: string) => void;
  setSelectedParent: (parentGUID: string, label: string) => void;
  /**
   * 兼容入口（DailyReport.tsx 调用）：清空配置上下文，进入"全部启用"模式。
   * 配置页请使用 loadConfigItems。
   */
  loadOverrides: (styleCode: string, parentGUID: string) => void;
  /** 加载配置已添加项并设为激活配置 */
  loadConfigItems: (configId: string, styleCode: string, parentGUID: string, label: string) => Promise<void>;
  /** 批量添加规则到配置（来自"添加参数"弹窗），标记 dirty */
  addItems: (items: ConfigItemDetail[]) => void;
  /** 从配置移除规则，标记 dirty */
  removeItem: (itemGUID: string) => void;
  /** 更新备注（该项须已添加），标记 dirty */
  updateRemark: (itemGUID: string, remark: string) => void;
  /** 生效的启用状态（双模，见文件头） */
  getEffectiveEnabled: (itemGUID: string) => boolean;
  /** 获取备注（无则空串） */
  getRemark: (itemGUID: string) => string;
  /** 导出当前已添加项 */
  exportOverrides: () => CheckedItemMap;
  /** 全量覆盖保存已添加项到服务端 */
  saveOverrides: () => Promise<boolean>;
  /** 丢弃未保存变更，回到基线 */
  resetDirty: () => void;
}

/** 计算两组已添加项的差异条数（增删 + 备注变化） */
function computeDirty(base: CheckedItemMap, cur: CheckedItemMap): number {
  const keys = new Set<string>([...Object.keys(base), ...Object.keys(cur)]);
  let n = 0;
  keys.forEach((k) => {
    const b = base[k];
    const c = cur[k];
    if ((b === undefined) !== (c === undefined)) {
      n += 1;
      return;
    }
    if (b && c && (b.remark ?? '') !== (c.remark ?? '')) {
      n += 1;
    }
  });
  return n;
}

export const useRuleOverrideStore = create<RuleOverrideState>((set, get) => ({
  activeConfigId: '',
  selectedStyleCode: '',
  selectedParentGUID: '',
  selectedParentLabel: '',
  overrides: {},
  baseline: {},
  dirtyCount: 0,
  saving: false,

  setSelectedStyleCode: (styleCode) => set({ selectedStyleCode: styleCode }),

  setSelectedParent: (parentGUID, label) =>
    set({ selectedParentGUID: parentGUID, selectedParentLabel: label }),

  loadOverrides: (styleCode, parentGUID) => {
    // 报告页兼容路径：不绑定配置，全部规则视为启用
    set({
      activeConfigId: '',
      selectedStyleCode: styleCode,
      selectedParentGUID: parentGUID,
      overrides: {},
      baseline: {},
      dirtyCount: 0,
    });
  },

  loadConfigItems: async (configId, styleCode, parentGUID, label) => {
    const res = await fetchConfigItems(configId);
    const map: CheckedItemMap = {};
    (res?.items || []).forEach((item) => {
      map[item.itemGUID] = item;
    });
    set({
      activeConfigId: configId,
      selectedStyleCode: styleCode,
      selectedParentGUID: parentGUID,
      selectedParentLabel: label,
      overrides: map,
      baseline: { ...map },
      dirtyCount: 0,
    });
  },

  addItems: (items) => {
    const { overrides, baseline, activeConfigId } = get();
    if (!activeConfigId || items.length === 0) return;
    const next: CheckedItemMap = { ...overrides };
    items.forEach((item) => {
      if (next[item.itemGUID] === undefined) {
        next[item.itemGUID] = item;
      }
    });
    set({ overrides: next, dirtyCount: computeDirty(baseline, next) });
  },

  removeItem: (itemGUID) => {
    const { overrides, baseline, activeConfigId } = get();
    if (!activeConfigId || overrides[itemGUID] === undefined) return;
    const next: CheckedItemMap = { ...overrides };
    delete next[itemGUID];
    set({ overrides: next, dirtyCount: computeDirty(baseline, next) });
  },

  updateRemark: (itemGUID, remark) => {
    const { overrides, baseline, activeConfigId } = get();
    if (!activeConfigId) return;
    // 备注仅作用于已添加项
    if (overrides[itemGUID] === undefined) return;
    const next: CheckedItemMap = {
      ...overrides,
      [itemGUID]: { ...overrides[itemGUID], remark },
    };
    set({ overrides: next, dirtyCount: computeDirty(baseline, next) });
  },

  getEffectiveEnabled: (itemGUID) => {
    const { activeConfigId, overrides } = get();
    if (activeConfigId) {
      return overrides[itemGUID] !== undefined;
    }
    return true;
  },

  getRemark: (itemGUID) => get().overrides[itemGUID]?.remark ?? '',

  exportOverrides: () => get().overrides,

  saveOverrides: async () => {
    const { activeConfigId, overrides, saving } = get();
    if (!activeConfigId || saving) return false;
    const items: ConfigItem[] = Object.entries(overrides).map(([itemGUID, v]) => ({
      itemGUID,
      remark: v?.remark ?? '',
    }));
    set({ saving: true });
    try {
      await saveConfigItems(activeConfigId, items);
      set({ baseline: { ...overrides }, dirtyCount: 0, saving: false });
      return true;
    } catch {
      set({ saving: false });
      return false;
    }
  },

  resetDirty: () => {
    const { baseline } = get();
    set({ overrides: { ...baseline }, dirtyCount: 0 });
  },
}));
