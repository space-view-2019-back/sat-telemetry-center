// ===== 指令关联判读参数 =====

/** 指令关联判读参数列表项（按 CMD_GUID 分组） */
export interface CommandJudgeItem {
  cmdGUID: string;
  cmdCode: string;
  cmdName: string;
  judgeCodes: string;
  judgeCount: string;
}

/** 判读项详情 */
export interface JudgeItemDetail {
  guid: string;
  algorithmGUID: string;
  algorithmName: string;
  itemDesc: string;
  values: Record<string, string>;
  orderBy: string;
  inheritType: string;
}

/** 判据详情项（单条 B_JUDGE 记录） */
export interface JudgeDetailItem {
  judgeGUID: string;
  judgeCode: string;
  expText: string;
  timeOut: string;
  prenexFlag: string;
  isEftSeq: string;
  items: JudgeItemDetail[];
}

/** 指令关联判读详情（含判据列表） */
export interface CommandJudgeDetailData {
  cmdGUID: string;
  cmdCode: string;
  cmdName: string;
  judges: JudgeDetailItem[];
}

// ===== 常监视判读规则 =====

/** 常监视判读规则列表项 */
export interface MonitorJudgeItem {
  guid: string;
  jugCode: string;
  jugDesc: string;
  algorithmName: string;
  type: 'usu' | 'nocmd';
  judgeClassName: string;
  timeOut: string;
}

// ===== 通用类型 =====

/** 分页响应 */
export interface PaginatedResponse<T> {
  items: T[];
  total: string;
  page: number;
  pageSize: number;
}

/** 算法信息 */
export interface AlgorithmItem {
  algorithmGUID: string;
  algorithmName: string;
  algorithmFun: string;
  algorithmUseType: string;
  algorithmDesc: string;
}

/** 型号信息 */
export interface StyleOption {
  styleGUID: string;
  styleCode: string;
  styleName: string;
}

/** 批次（对应 PARENT_GUID → G_BATH.BATH_GUID） */
export interface DataVersion {
  parentGUID: string;
  label: string;
}

/** 参数包选项 */
export interface ParaClassDTO {
  paraClassGUID: string;
  className: string;
  modifyDesc: string;
}

/** 参数包分组（系统分类 → 参数包列表，树形结构） */
export interface ParaClassGroup {
  sysClassGUID: string;
  sysClassName: string;
  sysClassCode: string;
  children: ParaClassDTO[];
}

/** 指令分类选项 */
export interface CmdClassDTO {
  cmdClassGUID: string;
  className: string;
  otherName: string;
}

/** 指令分类分组（系统分类 → 指令分类列表，树形结构） */
export interface CmdClassGroup {
  sysClassGUID: string;
  sysClassName: string;
  sysClassCode: string;
  children: CmdClassDTO[];
}

/** 版本树节点（G_STYLE → G_BATH → G_SATELLITE 级联选择器） */
export interface VersionTreeNode {
  label: string;
  value: string;
  nodeType: 'bath' | 'satellite';
  isLeaf: boolean;
}

/** 遥测参数目录项（B_PARAM，按 PARA_CODE 去重） */
export interface ParamCatalogItem {
  paraCode: string;
  paraName: string;
  paraUnit: string;
  paraClassGUID: string;
}