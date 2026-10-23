import type { ParamRuleItem } from './types';

/**
 * 判读算法 → 规则内容展示映射（tasks/plan.md AD-4）
 * 后端返回原始 values（VALUE01=参数代号，VALUE02~20=算法参数），此处纯展示转换。
 */
export function formatRuleContent(item: ParamRuleItem): string {
  const v = item.values;
  const unit = item.paraUnit ? ` ${item.paraUnit}` : '';

  switch (item.algorithmName) {
    case '区间范围':
      return `${v.VALUE02 ?? '-'} ~ ${v.VALUE03 ?? '-'}${unit}`;
    case '变化量':
      return `变化量 ${v.VALUE02 ?? '-'} ~ ${v.VALUE03 ?? '-'}${unit}`;
    case '模加类型':
      return `模加 ${v.VALUE02 ?? '-'}，值域 [${v.VALUE03 ?? '-'}, ${v.VALUE04 ?? '-'}]`;
    case '状态': {
      const expected = Object.entries(v)
        .filter(([key]) => key !== 'VALUE01')
        .map(([, val]) => val)
        .join('、');
      return expected ? `期望: ${expected}` : '状态检查';
    }
    default: {
      const paramCount = Object.keys(v).filter((key) => key !== 'VALUE01').length;
      return `${item.algorithmName || '未知算法'}（${paramCount}个参数）`;
    }
  }
}

/** 超时时间展示：12000 → 12s，500 → 500ms */
export function formatTimeout(timeout: string): string {
  const ms = Number(timeout);
  if (!ms || Number.isNaN(ms)) return '-';
  return ms >= 1000 ? `${ms / 1000}s` : `${ms}ms`;
}
