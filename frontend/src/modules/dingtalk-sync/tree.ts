export interface DepartmentNode extends API.Department {
  children?: DepartmentNode[];
}

/**
 * 把扁平部门列表构建为树：
 *  - parent_id 为 null/undefined 的视为根节点；
 *  - 同层按 order_num 升序，name 升序作为兜底。
 *
 * 注意：Department.id / parent_id 是 string 形式（雪花 ID 以 ,string 序列化以避免 JS 精度丢失），
 * 因此 Map key 一律用 string 化后的 id。
 */
export function buildDepartmentTree(list: API.Department[]): DepartmentNode[] {
  const byId = new Map<string, DepartmentNode>();
  list.forEach((d) => {
    byId.set(String(d.id), { ...d, children: [] });
  });
  const roots: DepartmentNode[] = [];
  byId.forEach((node) => {
    if (node.parent_id == null || node.parent_id === '') {
      roots.push(node);
      return;
    }
    const parent = byId.get(String(node.parent_id));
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
