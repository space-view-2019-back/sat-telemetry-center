import type { ActionType } from '@ant-design/pro-components';

/**
 * ProTable 通用分页工具
 *
 * 背景：ProTable 的 actionRef.reload() 会保留当前页码（current）。
 * 当外部受控搜索条件变化时，如果不重置 current，可能停留在超出范围的页码，
 * 导致后端返回空 → 表格看起来「分页坏了」。
 *
 * 解决：每次外部条件变化时，调用本方法重置到第 1 页再 reload。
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
