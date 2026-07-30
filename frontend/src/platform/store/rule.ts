import { StateCreator } from 'zustand';

export interface RuleState {
  rules: API.Rule[];
  setRules: (rules: API.Rule[]) => void;
  upsertRule: (rule: API.Rule) => void;
}

export const createRuleSlice: StateCreator<RuleState, [], [], RuleState> = (set) => ({
  rules: [],
  setRules: (rules) => set({ rules }),
  upsertRule: (rule) =>
    set((state) => {
      const idx = state.rules.findIndex((r) => r.id === rule.id);
      if (idx === -1) return { rules: [rule, ...state.rules] };
      const next = [...state.rules];
      next[idx] = rule;
      return { rules: next };
    }),
});
