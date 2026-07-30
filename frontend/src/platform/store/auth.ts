import { StateCreator } from 'zustand';

export interface AuthState {
  token: string | null;
  user: API.CurrentUser | null;
  setAuth: (token: string, user: API.CurrentUser) => void;
  clear: () => void;
}

export const createAuthSlice: StateCreator<AuthState, [], [], AuthState> = (set) => ({
  token: null,
  user: null,
  setAuth: (token, user) => set({ token, user }),
  clear: () => set({ token: null, user: null }),
});
