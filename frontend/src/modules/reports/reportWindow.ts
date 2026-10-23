import dayjs from 'dayjs';

/**
 * 判读数据窗口：与后端 reportWindow 一致，
 * 以任务开始时刻为终点，向前推 periodDays 个 24h。
 * 注意：startedAt/finishedAt 是任务执行时刻，不是判读时段。
 */
export function resolveReportWindow(
  startedAt?: string,
  periodDays?: number,
): { start: dayjs.Dayjs; end: dayjs.Dayjs } | null {
  if (!startedAt) return null;
  const end = dayjs(startedAt);
  if (!end.isValid()) return null;
  const days = periodDays && periodDays > 0 ? periodDays : 1;
  return { start: end.subtract(days, 'day'), end };
}

/** 格式化判读时段，如 2025-08-20 16:29~2026-08-20 16:29 */
export function formatReportWindow(
  startedAt?: string,
  periodDays?: number,
  pattern = 'YYYY-MM-DD HH:mm',
): string {
  const w = resolveReportWindow(startedAt, periodDays);
  if (!w) return '-';
  return `${w.start.format(pattern)}~${w.end.format(pattern)}`;
}
