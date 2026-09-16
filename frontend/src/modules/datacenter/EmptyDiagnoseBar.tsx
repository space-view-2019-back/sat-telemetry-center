import React from 'react';
import { Alert, Space, Statistic, Tag } from 'antd';
import { ClockCircleOutlined, DatabaseOutlined, InfoCircleOutlined } from '@ant-design/icons';
import type { DiagnoseInfo } from '@/platform/services/datacenter';
import { formatBeijingTime } from './formatBeijing';

/**
 * 「数据为空」时的诊断条：在 ProTable 上方展示。
 * 帮用户定位"为什么查不出数据"：
 *   - 子表不存在（说明没做过模拟录入或 ID 不对）
 *   - 子表存在但为空（说明还没写入）
 *   - 子表存在且有数据，但当前时间范围没覆盖（提示扩大时间范围）
 */
const EmptyDiagnoseBar: React.FC<{ diagnose: DiagnoseInfo }> = ({ diagnose }) => {
  const alertType = diagnose.tableExists && (diagnose.totalInTable ?? 0) > 0 ? 'warning' : 'error';

  // 后端返回的 timeRangeUtc 形如 "[2026-08-04T07:30:00Z, 2026-08-04T15:30:00Z]"，
  // 拆分后逐段按北京时间展示，便于用户对照「选的时间范围」与「实际查询的时间范围」。
  const renderedRange = (() => {
    const s = diagnose.timeRangeUtc || '';
    // 用正则匹配 [..., ...] 内部两个 ISO 字符串
    const m = s.match(/\[(.*?),\s*(.*?)\]/);
    if (!m) return s;
    return `[${formatBeijingTime(m[1])}, ${formatBeijingTime(m[2])}]`;
  })();

  return (
    <Alert
      style={{ marginBottom: 12 }}
      type={alertType}
      showIcon
      icon={<InfoCircleOutlined />}
      message="查询无结果 · 诊断信息"
      description={
        <Space direction="vertical" size="small" style={{ width: '100%' }}>
          <div>
            <ClockCircleOutlined /> 实际查询时间范围（北京时间）：
            <code style={{ marginLeft: 6 }}>{renderedRange}</code>
          </div>
          <div>
            <DatabaseOutlined /> 目标子表：
            <code style={{ marginLeft: 6 }}>{diagnose.targetTable}</code>
            <Tag
              color={diagnose.tableExists ? 'green' : 'red'}
              style={{ marginLeft: 8 }}
            >
              {diagnose.tableExists ? '子表存在' : '子表不存在'}
            </Tag>
            {diagnose.tableExists && diagnose.totalInTable !== undefined && (
              <Statistic
                style={{ display: 'inline-block', marginLeft: 16 }}
                title="子表总行数"
                value={diagnose.totalInTable}
                valueStyle={{ fontSize: 14 }}
              />
            )}
          </div>
          <div style={{ color: '#d4380d' }}>{diagnose.hint}</div>
        </Space>
      }
    />
  );
};

export default EmptyDiagnoseBar;
