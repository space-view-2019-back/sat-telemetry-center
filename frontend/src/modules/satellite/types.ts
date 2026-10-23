// 卫星级联选择器节点
export interface SatelliteGroupNode {
  label: string;
  value: string;
  /** 卫星叶节点：SATELITE_GUID（日报配置 parentGUID；value 仍为 SERIALNUM） */
  satGUID?: string;
  children?: SatelliteGroupNode[];
}

// 卫星信息
export interface Satellite {
  id: string;
  name: string;
  code: string;
  serialNum: number;
  dbName: string;
}
