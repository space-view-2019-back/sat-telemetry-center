/**
 * 把后端返回的 ISO 8601 字符串格式化为「北京时间」展示。
 *
 * 入参格式：后端 beijingTime 序列化输出 "2026-08-04T15:30:45.123+08:00"
 * —— 物理毫秒对应 UTC 8/4 07:30，字面带 +08:00 后缀显示为北京时间 15:30。
 *
 * 这里按业务约定直接展示 +08:00 字面时刻，避免 dayjs 二次转换（避免对带
 * +08:00 后缀的字符串再 utcOffset(8) 导致字面 +8h 的错位）。
 *
 * 实现：
 *  - 用 `new Date(s)` 让浏览器按 ISO 字符串里的时区信息正确解析物理毫秒；
 *  - 然后用 `Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai' })` 强制
 *    按 +08:00 字面格式化为人类可读字符串。
 *
 * @param s 后端 beijingTime 序列化的 ISO 字符串（带 +08:00 后缀），或空 / null / undefined
 * @returns 形如 "2026-08-04 15:30:45.123" 的北京时间字符串；空值返回 '—'
 */
export function formatBeijingTime(s?: string | null): string {
  if (!s) return '—';
  // 兼容旧后端可能输出的 Z 后缀（升级前过渡期）：先规范化时区。
  // 由于新后端统一输出 +08:00，理论上不会走到这一支。
  const d = new Date(s);
  if (Number.isNaN(d.getTime())) return '—';
  // 用 zh-CN locale + Asia/Shanghai 时区强制输出 +08:00 字面。
  const date = new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(d);
  // Intl 输出 "2026/08/04 15:30:45" → 规范化分隔符并补毫秒。
  const base = date.replace(/\//g, '-');
  const ms = String(d.getMilliseconds()).padStart(3, '0');
  return `${base}.${ms}`;
}

/**
 * 同 formatBeijingTime，但只输出到秒（无毫秒），用于表格主列更紧凑。
 */
export function formatBeijingTimeSec(s?: string | null): string {
  if (!s) return '—';
  const d = new Date(s);
  if (Number.isNaN(d.getTime())) return '—';
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(d).replace(/\//g, '-');
}
