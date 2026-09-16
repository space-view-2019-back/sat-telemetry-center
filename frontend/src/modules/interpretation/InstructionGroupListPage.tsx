import React, { useMemo, useState } from 'react';
import { Button, Input, Space, Tag, Tooltip, message } from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { useDebounceFn } from 'ahooks';
import {
  listInstructionGroups,
  type InstructionGroupListItem,
  type InstructionGroupListParams,
} from '@/platform/services/interpretation';

/**
 * 指令组管理（只读）。
 *
 * 列：ID、卫星编码、指令组名称、指令组编码、来源、标签、指令数、创建时间、更新时间。
 * 顶部模糊搜索：卫星编码 / 指令组名称 / 指令组编码。
 */
const InstructionGroupListPage: React.FC = () => {
  const actionRef = React.useRef<ActionType>();
  // 顶部搜索：keyword 走防抖，避免每次按键都打接口
  const [keyword, setKeyword] = useState<string>('');

  const { run: debouncedSetKeyword } = useDebounceFn(
    (v: string) => setKeyword(v),
    { wait: 400 },
  );

  const columns = useMemo<ProColumns<InstructionGroupListItem>[]>(
    () => [
      { title: 'ID', dataIndex: 'id', width: 90, copyable: true },
      { title: '卫星编码', dataIndex: 'satelliteCode', width: 130 },
      { title: '指令组名称', dataIndex: 'insGroupName', width: 160 },
      {
        title: '指令组编码',
        dataIndex: 'insGroupCode',
        width: 160,
        copyable: true,
      },
      {
        title: '来源',
        dataIndex: 'source',
        width: 90,
        hideInSearch: true,
        render: (_, r) => (
          <Tag color={r.source === 1 ? 'blue' : 'default'}>
            {r.source === 1 ? '同步' : '接入'}
          </Tag>
        ),
      },
      {
        title: '标签',
        dataIndex: 'tags',
        width: 90,
        hideInSearch: true,
        render: (_, r) => <Tag>{r.tags}</Tag>,
      },
      {
        title: '指令数',
        dataIndex: 'instructionCount',
        width: 100,
        hideInSearch: true,
        render: (_, r) => (
          <Tag color="green">{r.instructionCount}</Tag>
        ),
      },
      {
        title: '创建时间',
        dataIndex: 'createAt',
        valueType: 'dateTime',
        width: 170,
        hideInSearch: true,
      },
      {
        title: '更新时间',
        dataIndex: 'updateAt',
        valueType: 'dateTime',
        width: 170,
        hideInSearch: true,
      },
    ],
    [],
  );

  return (
    <PageContainer header={{ title: '指令组管理' }}>
      <ProTable<InstructionGroupListItem, InstructionGroupListParams>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={false}
        options={{ reload: true, density: true, setting: true }}
        request={async (params) => {
          const { current, pageSize } = params as any;
          try {
            const resp = await listInstructionGroups({
              keyword,
              page: current ?? 1,
              page_size: pageSize ?? 20,
            });
            return {
              data: resp.list,
              total: resp.total,
              success: true,
            };
          } catch (e: any) {
            message.error(`加载指令组失败：${e?.message || '未知错误'}`);
            return { data: [], total: 0, success: false };
          }
        }}
        pagination={{ showSizeChanger: true, showQuickJumper: true }}
        headerTitle="指令组列表"
        toolBarRender={() => [
          <Space key="search">
            <Input.Search
              allowClear
              placeholder="卫星编码 / 指令组名称 / 编码"
              style={{ width: 280 }}
              defaultValue={keyword}
              onChange={(e) => debouncedSetKeyword(e.target.value)}
              onSearch={(v) => setKeyword(v)}
            />
          </Space>,
          <Tooltip key="tip" title="数据来自 b_instruction_group 表（只读）">
            <Button type="primary" onClick={() => actionRef.current?.reload()}>
              刷新
            </Button>
          </Tooltip>,
        ]}
      />
    </PageContainer>
  );
};

export default InstructionGroupListPage;
