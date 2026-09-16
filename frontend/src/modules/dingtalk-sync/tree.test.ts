import { describe, it, expect } from 'vitest';
import { buildDepartmentTree } from './tree';

describe('buildDepartmentTree', () => {
  it('builds a basic 2-level tree sorted by order_num', () => {
    const flat = [
      { id: '1', ding_dept_id: '100', name: '工程', parent_ding_dept_id: '0', parent_id: null, level: 1, order_num: 0, status: 1 as const, created_at: '', updated_at: '' },
      { id: '2', ding_dept_id: '101', name: '前端', parent_ding_dept_id: '100', parent_id: '1', level: 2, order_num: 1, status: 1 as const, created_at: '', updated_at: '' },
      { id: '3', ding_dept_id: '102', name: '后端', parent_ding_dept_id: '100', parent_id: '1', level: 2, order_num: 0, status: 1 as const, created_at: '', updated_at: '' },
      { id: '4', ding_dept_id: '200', name: '财务', parent_ding_dept_id: '0', parent_id: null, level: 1, order_num: 1, status: 1 as const, created_at: '', updated_at: '' },
    ] as unknown as API.Department[];
    const tree = buildDepartmentTree(flat);
    expect(tree).toHaveLength(2);
    expect(tree[0].name).toBe('工程');
    expect(tree[0].children!.map((c) => c.name)).toEqual(['后端', '前端']);
    expect(tree[1].name).toBe('财务');
  });

  it('promotes orphan nodes to roots when parent_id missing', () => {
    const flat = [
      { id: '10', ding_dept_id: '300', name: '孤儿', parent_ding_dept_id: '999', parent_id: '999', level: 1, order_num: 0, status: 1 as const, created_at: '', updated_at: '' },
    ] as unknown as API.Department[];
    const tree = buildDepartmentTree(flat);
    expect(tree).toHaveLength(1);
    expect(tree[0].name).toBe('孤儿');
  });
});
