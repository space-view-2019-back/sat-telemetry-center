import { useEffect, useRef } from 'react';
import dayjs from 'dayjs';
import type { ActionType } from '@ant-design/pro-components';
import type { Dayjs } from 'dayjs';

/**
 * 触发 ProTable 立即重载并重置到第 1 页。
 *
 * 与 interpretation/tableHelpers.ts 中的实现等价；这里独立保留一份，
 * 避免数据中心模块反向依赖判读中心模块（规则 11）。
 */
export function reloadAndResetPage(
  actionRef: React.MutableRefObject<ActionType | undefined>,
): void {
  if (!actionRef.current) return;
  // 重置分页到第 1 页（保留当前 pageSize）
  try {
    // setPageInfo 是 ProTable ActionType 提供的 API
    (actionRef.current as any).setPageInfo?.({ current: 1 });
  } catch (_) {
    // ignore：早期版本可能没有 setPageInfo
  }
  actionRef.current.reload?.();
}

/**
 * 定时刷新 hook：开启时按 intervalSec 周期性触发 ProTable 重载。
 *
 * 行为：
 *  - enabled=false：不启动 timer；
 *  - enabled=true：每秒触发一次回调（倒计时），到点时调用 actionRef.reload()，
 *    并把 endTime 滚动到当前时刻（用 ref 暴露给 request 闭包使用）；
 *  - intervalSec 变化：清掉旧 timer，按新间隔重启；
 *  - 组件卸载：清理 timer，避免泄漏。
 *
 * 设计要点：
 *  - 不在定时回调里直接 setState，会导致 request 闭包里的入参过期。
 *    这里只把"当前时刻"写进 endTimeRef，由 request 闭包在每次执行时读取。
 *  - 倒计时文字通过 setCountdown 反馈，避免每次 tick 都触发父组件重渲染。
 *
 * @param params 自动刷新控制参数 + 关联的 ProTable actionRef
 * @returns endTimeRef：request 闭包读取的「动态 endTime」
 */
export interface UseAutoReloadPollingParams {
  enabled: boolean;
  intervalSec: number;
  actionRef: React.MutableRefObject<ActionType | undefined>;
  /** 把"下次倒计时秒数"反馈到 UI（如 AutoRefreshBar 展示）。可选。 */
  setCountdown?: (n: number) => void;
}

export function useAutoReloadPolling(
  params: UseAutoReloadPollingParams,
): React.MutableRefObject<Dayjs | null> {
  const { enabled, intervalSec, actionRef, setCountdown } = params;
  // 动态 endTime：定时刷新开启时，每次 tick 写 now()；request 闭包读取。
  // 使用 ref 而非 state：避免定时器触发父组件 re-render 把 ProTable request 闭包刷掉。
  const endTimeRef = useRef<Dayjs | null>(null);

  useEffect(() => {
    if (!enabled) {
      setCountdown?.(0);
      endTimeRef.current = null;
      return;
    }

    let remaining = intervalSec;
    setCountdown?.(remaining);

    const tick = setInterval(() => {
      remaining -= 1;
      if (remaining <= 0) {
        // 到点：刷新 + 重置倒计时 + 滚动 endTime 到 now
        // 仅当 actionRef 已挂载才触发（避免首次挂载前 race）
        if (actionRef.current) {
          actionRef.current.reload?.();
        }
        // 把 endTime 滚动到当前物理时刻；
        // ListPage 用 .toISOString() 直传物理毫秒给后端，后端 SQL 按 BeijingLoc 字面比对，
        // 物理时刻绝对正确。
        endTimeRef.current = dayjs();
        remaining = intervalSec;
      }
      setCountdown?.(remaining);
    }, 1000);

    return () => {
      clearInterval(tick);
      endTimeRef.current = null;
      setCountdown?.(0);
    };
  }, [enabled, intervalSec, actionRef, setCountdown]);

  return endTimeRef;
}
