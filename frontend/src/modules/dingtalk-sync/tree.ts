export interface DepartmentNode extends API.Department {
  children?: DepartmentNode[];
}

/**
 * 把扁平部门列表构建为树：
 *  - parent_id 为 null/undefined 的视为根节点；
 *  - 同层按 order_num 升序，name 升序作为兜底。
 */
export function buildDepartmentTree(list: API.Department[]): DepartmentNode[] {
  const byId = new Map<number, DepartmentNode>();
  list.forEach((d) => {
    byId.set(d.id, { ...d, children: [] });
  });
  const roots: DepartmentNode[] = [];
  byId.forEach((node) => {
    if (node.parent_id == null) {
      roots.push(node);
      return;
    }
    const parent = byId.get(node.parent_id);
    if (parent) {
      parent.children!.push(node);
    } else {
      // 父级缺失：升级为根
      roots.push(node);
    }
  });
  const sortRec = (arr: DepartmentNode[]) => {
    arr.sort((a, b) => {
      if (a.order_num !== b.order_num) return a.order_num - b.order_num;
      return a.name.localeCompare(b.name, 'zh-Hans-CN');
    });
    arr.forEach((n) => n.children && sortRec(n.children));
  };
  sortRec(roots);
  return roots;
}

/** 树的扁平化（深度优先，仅取叶子以下节点由调用方处理）。 */
export function flattenTree(nodes: DepartmentNode[]): DepartmentNode[] {
  const out: DepartmentNode[] = [];
  const dfs = (arr: DepartmentNode[]) => {
    arr.forEach((n) => {
      out.push(n);
      if (n.children) dfs(n.children);
    });
  };
  dfs(nodes);
  return out;
}
