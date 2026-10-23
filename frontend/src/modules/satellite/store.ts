import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { listAllSatellites } from '@/platform/services/interpretation';

// localStorage 缓存 key
const CACHE_KEY_GROUPS = 'ait_satellite_groups';

function readCache<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key);
    return raw ? JSON.parse(raw) : fallback;
  } catch {
    return fallback;
  }
}

function writeCache(key: string, value: unknown): void {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // localStorage 满或不可用，静默忽略
  }
}

interface SatelliteState {
  satellites: { id: string; satelliteName: string; satelliteCode: string }[];
  satelliteNameMap: Record<string, string>;
  loading: boolean;
  error: string | null;
  fetchSatellites: () => Promise<void>;
}

/** 从平铺卫星列表构建 ID -> 名称映射。 */
const buildSatelliteNameMap = (
  rows: { id: string; satelliteName: string }[],
): Record<string, string> => {
  const map: Record<string, string> = {};
  for (const r of rows) {
    if (r.id) map[r.id] = r.satelliteName;
  }
  return map;
};

// 从 localStorage 恢复初始值
const cachedSatellites = readCache<
  { id: string; satelliteName: string; satelliteCode: string }[]
>(CACHE_KEY_GROUPS, []);
const cachedNameMap = cachedSatellites.length > 0 ? buildSatelliteNameMap(cachedSatellites) : {};

export const useSatelliteStore = create<SatelliteState>()(
  devtools(
    (set) => ({
      satellites: cachedSatellites,
      satelliteNameMap: cachedNameMap,
      loading: false,
      error: null,
      fetchSatellites: async () => {
        set({ loading: true, error: null });
        try {
          // 报告配置页：改用 platform/satellites 拉取卫星。
          const rows = await listAllSatellites();
          const simplified = rows
            .filter((r) => r.id && r.satelliteName)
            .map((r) => ({
              id: r.id,
              satelliteName: r.satelliteName,
              satelliteCode: r.satelliteCode,
            }));
          const nameMap = buildSatelliteNameMap(simplified);
          set({ satellites: simplified, satelliteNameMap: nameMap, loading: false });
          writeCache(CACHE_KEY_GROUPS, simplified);
        } catch (error) {
          const message = error instanceof Error ? error.message : '加载卫星数据失败';
          set({ loading: false, error: message });
        }
      },
    }),
    { name: 'SatelliteStore' },
  ),
);
