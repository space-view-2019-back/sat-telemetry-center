import { create } from 'zustand';
import { createAuthSlice, AuthState } from './auth';
import { createRuleSlice, RuleState } from './rule';

export type StoreState = AuthState & RuleState;

export const useStore = create<StoreState>()((...a) => ({
  ...createAuthSlice(...a),
  ...createRuleSlice(...a),
}));
