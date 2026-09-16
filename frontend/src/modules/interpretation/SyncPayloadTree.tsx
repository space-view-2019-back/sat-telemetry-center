import React, { useMemo } from 'react';
import { Tag, Tree, Typography } from 'antd';
import type { DataNode } from 'antd/es/tree';

/**
 * 同步日志请求入参按卫星 → 遥测包 → 遥测参数三级层级渲染的 Tree 组件。
 *
 * 原始数据形状（设计文档 2.1 节）：
 * [
 *   {
 *     "satelliteName": "sat001",
 *     "satelliteCode": "10661",
 *     "source": 0,
 *     "packageList": [
 *       {
 *         "packageCode": "PKG001",
 *         "packageName": "包0001",
 *         "paramList": [
 *           { "paramCode": "PAR001", "paramName": "参数0001", "procId": 77, "procDesc": "0-异常|1-正常" }
 *         ]
 *       }
 *     ]
 *   }
 * ]
 */
export interface SyncParamItem {
  paramCode: string;
  paramName: string;
  procId: number;
  procDesc: string;
}

export interface SyncPackageItem {
  packageCode: string;
  packageName: string;
  paramList: SyncParamItem[];
}

export interface SyncSatelliteItem {
  satelliteName: string;
  satelliteCode: string;
  source: number;
  packageList: SyncPackageItem[];
}

/**
 * 处理方法字典（与设计文档 1.4.3 节一致）。
 */
const procLabels: Record<number, string> = {
  67: '67-补码',
  68: '68-双精度',
  69: '69-曲线',
  70: '70-浮点',
  77: '77-描述',
  82: '82-直读',
  84: '84-温度',
  87: '87-外挂处理',
  88: '88-补码曲线',
};

const sourceLabels: Record<number, string> = {
  0: 'AIT',
};

/**
 * 把字符串 ID 转回 snowflake ID 形态以方便阅读。
 */
function formatId(id: number | string | undefined, fallback: string): string {
  if (id === undefined || id === null) return fallback;
  return String(id);
}

function buildTreeData(satellites: SyncSatelliteItem[]): DataNode[] {
  return satellites.map((sat, satIdx) => {
    const pkgCount = sat.packageList?.length ?? 0;
    const paramCount = sat.packageList?.reduce(
      (acc, p) => acc + (p.paramList?.length ?? 0),
      0,
    );
    const satKey = `sat-${satIdx}-${sat.satelliteCode}`;
    return {
      key: satKey,
      title: (
        <span>
          <Tag color="geekblue" style={{ marginRight: 4 }}>
            卫星
          </Tag>
          <Typography.Text strong>{sat.satelliteName}</Typography.Text>
          <Typography.Text type="secondary" style={{ marginLeft: 6 }}>
            ({sat.satelliteCode})
          </Typography.Text>
          <Tag style={{ marginLeft: 8 }}>
            source={sourceLabels[sat.source] ?? sat.source}
          </Tag>
          <Typography.Text type="secondary" style={{ marginLeft: 6 }}>
            {pkgCount} 包 / {paramCount} 参数
          </Typography.Text>
        </span>
      ),
      children: (sat.packageList || []).map((pkg, pkgIdx) => {
        const pkgKey = `${satKey}-pkg-${pkgIdx}-${pkg.packageCode}`;
        return {
          key: pkgKey,
          title: (
            <span>
              <Tag color="cyan" style={{ marginRight: 4 }}>
                遥测包
              </Tag>
              <Typography.Text strong>{pkg.packageName}</Typography.Text>
              <Typography.Text type="secondary" style={{ marginLeft: 6 }}>
                ({pkg.packageCode})
              </Typography.Text>
              <Typography.Text type="secondary" style={{ marginLeft: 6 }}>
                {pkg.paramList?.length ?? 0} 参数
              </Typography.Text>
            </span>
          ),
          children: (pkg.paramList || []).length === 0
            ? [
                {
                  key: `${pkgKey}-empty`,
                  title: (
                    <Typography.Text type="secondary" italic>
                      （无参数）
                    </Typography.Text>
                  ),
                  disableCheckbox: true,
                  selectable: false,
                },
              ]
            : (pkg.paramList || []).map((p, pIdx) => {
                const pKey = `${pkgKey}-p-${pIdx}-${p.paramCode}`;
                return {
                  key: pKey,
                  title: (
                    <span>
                      <Tag color="purple" style={{ marginRight: 4 }}>
                        参数
                      </Tag>
                      <Typography.Text strong>{p.paramName}</Typography.Text>
                      <Typography.Text
                        type="secondary"
                        style={{ marginLeft: 6 }}
                      >
                        ({p.paramCode})
                      </Typography.Text>
                      <Tag color="blue" style={{ marginLeft: 8 }}>
                        {procLabels[p.procId] ?? `procId=${p.procId}`}
                      </Tag>
                      {p.procDesc ? (
                        <Typography.Text
                          type="secondary"
                          style={{ marginLeft: 6 }}
                        >
                          · {p.procDesc}
                        </Typography.Text>
                      ) : (
                        <Typography.Text
                          type="secondary"
                          style={{ marginLeft: 6 }}
                          italic
                        >
                          · 无处理描述
                        </Typography.Text>
                      )}
                    </span>
                  ),
                };
              }),
        };
      }),
    } as DataNode;
  });
}

export interface SyncPayloadTreeProps {
  /** 后端返回的 requestPayload（JSON 字符串）。可能为 null / ''。 */
  payload: string | null | undefined;
}

/**
 * 解析后端存储的请求入参并按卫星 → 遥测包 → 遥测参数三级渲染为 Tree。
 */
const SyncPayloadTree: React.FC<SyncPayloadTreeProps> = ({ payload }) => {
  type TotalInfo = { sat: number; pkg: number; param: number };
  const memo = useMemo<{
    treeData: DataNode[];
    error: string | null;
    total: TotalInfo | null;
  }>(() => {
    if (!payload) {
      return { treeData: [], error: null, total: null };
    }
    let parsed: any;
    try {
      parsed = JSON.parse(payload);
    } catch (e: any) {
      return { treeData: [], error: e?.message || '入参解析失败', total: null };
    }
    if (!Array.isArray(parsed)) {
      return { treeData: [], error: '入参不是数组', total: null };
    }
    const sats = parsed as SyncSatelliteItem[];
    let pkgN = 0;
    let paramN = 0;
    sats.forEach((s) => {
      pkgN += s.packageList?.length ?? 0;
      s.packageList?.forEach((p) => {
        paramN += p.paramList?.length ?? 0;
      });
    });
    return {
      treeData: buildTreeData(sats),
      error: null,
      total: { sat: sats.length, pkg: pkgN, param: paramN },
    };
  }, [payload]);

  const treeData = memo.treeData;
  const error = memo.error;
  const total = memo.total;

  if (!payload) {
    return <span style={{ color: 'rgba(0,0,0,0.45)' }}>（无）</span>;
  }
  if (error) {
    return (
      <span style={{ color: '#ff4d4f' }}>入参解析失败：{error}</span>
    );
  }

  return (
    <div>
      <div
        style={{
          marginBottom: 8,
          color: 'rgba(0,0,0,0.65)',
          fontSize: 13,
        }}
      >
        合计：
        <Tag color="geekblue" style={{ marginLeft: 4 }}>
          {total?.sat} 卫星
        </Tag>
        <Tag color="cyan">{total?.pkg} 遥测包</Tag>
        <Tag color="purple">{total?.param} 参数</Tag>
      </div>
      <Tree
        treeData={treeData}
        defaultExpandAll
        selectable={false}
        showLine={{ showLeafIcon: false }}
        blockNode
      />
    </div>
  );
};

export default SyncPayloadTree;

// 内部引用的 formatId 防止未使用告警
export const __formatId = formatId;
