/**
 * 判读中心 → 判读结果查询页
 *
 * 实时显示由 telemetry/param/batch 推送数据后产生的判读结果。
 * 表格字段：触发事件 / 触发参数 / 设备 / 规则 / 状态 / 匹配 / 原因 / 耗时。
 *
 * 自动刷新：每 3s 拉一次（受 TDengine 写入 + Redis 判读全链路延迟约束）。
 */

import React, { useEffect, useMemo, useState } from 'react';
import {
  Button,
  Input,
  Pagination,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  message,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { PageContainer } from '@ant-design/pro-components';
import {
  listEvaluationResultsApi,
  type EvaluationListItem,
  type EvaluationListParams,
} from '@/platform/services/judge';

const STATUS_TAG: Record<string, { color: string; text: string }> = {
  PASS: { color: 'green', text: '通过' },
  FAIL: { color: 'red', text: '未通过' },
  UNKNOWN: { color: 'orange', text: '未知' },
  ERROR: { color: 'volcano', text: '异常' },
};

const POLL_MS = 3000;

const EvaluationListPage: React.FC = () => {
  const [keyword, setKeyword] = useState('');
  const [status, setStatus] = useState<string | undefined>();
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [list, setList] = useState<EvaluationListItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);

  const load = async (override?: Partial<EvaluationListParams>) => {
    setLoading(true);
    try {
      const params: EvaluationListParams = {
        ruleId: keyword.trim() || undefined,
        status: status as EvaluationListParams['status'],
        page,
        page_size: pageSize,
        ...override,
      };
      const resp = await listEvaluationResultsApi(params);
      setList(resp.list);
      setTotal(resp.total);
    } catch (e: any) {
      // 错误显式提示给用户；自动刷新时打 error 级别（会一直显示直到关闭）。
      message.error({
        content: e?.message ?? '判读结果查询失败，请检查后端连接。',
        duration: 4,
      });
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, pageSize, status]);

  useEffect(() => {
    if (!autoRefresh) return;
    const t = setInterval(() => {
      load({ page, page_size: pageSize, status: status as EvaluationListParams['status'] });
    }, POLL_MS);
    return () => clearInterval(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoRefresh, page, pageSize, status]);

  const columns: ColumnsType<EvaluationListItem> = useMemo(
    () => [
      {
        title: '触发时间',
        dataIndex: 'triggerSampleTime',
        key: 'triggerSampleTime',
        width: 180,
        render: (v: string) => (v ? new Date(v).toLocaleString() : '—'),
      },
      {
        title: '触发参数',
        dataIndex: 'triggerParameterCode',
        key: 'triggerParameterCode',
        width: 140,
      },
      {
        title: '设备',
        dataIndex: 'deviceId',
        key: 'deviceId',
        width: 140,
        ellipsis: true,
      },
      {
        title: '事件 ID',
        dataIndex: 'triggerEventId',
        key: 'triggerEventId',
        width: 180,
        ellipsis: true,
      },
      {
        title: '规则 ID',
        dataIndex: 'ruleId',
        key: 'ruleId',
        width: 100,
      },
      {
        title: '版本',
        dataIndex: 'revisionId',
        key: 'revisionId',
        width: 100,
      },
      {
        title: '状态',
        dataIndex: 'evaluationStatus',
        key: 'evaluationStatus',
        width: 90,
        render: (s: string) => {
          const conf = STATUS_TAG[s] || { color: 'default', text: s };
          return <Tag color={conf.color}>{conf.text}</Tag>;
        },
      },
      {
        title: '匹配',
        dataIndex: 'matched',
        key: 'matched',
        width: 80,
        render: (m: boolean | undefined) => (m === undefined ? '—' : m ? '✓' : '✗'),
      },
      {
        title: '原因码',
        dataIndex: 'reasonCode',
        key: 'reasonCode',
        width: 180,
        ellipsis: true,
      },
      {
        title: '说明',
        dataIndex: 'message',
        key: 'message',
        ellipsis: true,
        render: (m: string) =>
          m ? (
            <Tooltip title={m}>
              <span>{m}</span>
            </Tooltip>
          ) : (
            '—'
          ),
      },
      {
        title: '耗时 (μs)',
        dataIndex: 'durationMicroseconds',
        key: 'durationMicroseconds',
        width: 110,
      },
    ],
    [],
  );

  return (
    <PageContainer
      header={{
        title: '判读结果查询',
        subTitle: '数据中心 push 参数数据后，判读中心实时执行产生的结果（每 3 秒自动刷新）',
      }}
    >
      <Space wrap style={{ marginBottom: 12 }}>
        <span>规则 ID：</span>
        <Input
          placeholder="按 ruleId 过滤"
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          style={{ width: 220 }}
          allowClear
        />
        <span>状态：</span>
        <Select
          value={status}
          onChange={(v) => setStatus(v)}
          placeholder="全部"
          allowClear
          style={{ width: 140 }}
          options={[
            { value: 'PASS', label: 'PASS' },
            { value: 'FAIL', label: 'FAIL' },
            { value: 'UNKNOWN', label: 'UNKNOWN' },
            { value: 'ERROR', label: 'ERROR' },
          ]}
        />
        <Button type="primary" onClick={() => load()}>
          查询
        </Button>
        <Button onClick={() => load()}>刷新</Button>
        <Button
          type={autoRefresh ? 'default' : 'primary'}
          onClick={() => setAutoRefresh((v) => !v)}
        >
          {autoRefresh ? '自动刷新：开' : '自动刷新：关'}
        </Button>
        <span style={{ color: '#999' }}>
          实时联动：调用 /api/v1/platform/telemetry/param/batch 推送数据后，约 1 秒内会在这里出现新行。
        </span>
      </Space>

      <Table
        rowKey="id"
        columns={columns}
        dataSource={list}
        loading={loading}
        pagination={false}
        size="middle"
      />
      <div style={{ marginTop: 12, textAlign: 'right' }}>
        <Pagination
          current={page}
          pageSize={pageSize}
          total={total}
          showSizeChanger
          pageSizeOptions={['10', '20', '50', '100']}
          onChange={(p, ps) => {
            setPage(p);
            setPageSize(ps);
          }}
        />
      </div>
    </PageContainer>
  );
};

export default EvaluationListPage;
