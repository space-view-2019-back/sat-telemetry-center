import React, { useMemo, useState } from 'react';
import { Button, Input, Space, Tooltip, message } from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { useDebounceFn } from 'ahooks';
import {
  listInstructions,
  type InstructionListItem,
  type InstructionListParams,
} from '@/platform/services/interpretation';

/**
 * 指令管理（只读）。
 *
 * 列：ID、卫星编码、指令组、指令名称、指令编码、创建时间、更新时间。
 * 顶部搜索：指令组编码过滤 + 指令名称/编码模糊搜索。
 */
const InstructionListPage: React.FC = () => {
  const actionRef = React.useRef<ActionType>();
  const [keyword, setKeyword] = useState<string>('');
  const [insGroupCode, setInsGroupCode] = useState<string>('');

  const { run: debouncedSetKeyword } = useDebounceFn(
    (v: string) => setKeyword(v),
    { wait: 400 },
  );

  const columns = useMemo<ProColumns<InstructionListItem>[]>(
    () => [
      { title: 'ID', dataIndex: 'id', width: 90, copyable: true },
      { title: '卫星编码', dataIndex: 'satelliteCode', width: 130 },
      { title: '指令组', dataIndex: 'insGroupName', width: 160 },
      { title: '指令组编码', dataIndex: 'insGroupCode', width: 160, copyable: true },
      { title: '指令名称', dataIndex: 'insName', width: 160 },
      {
        title: '指令编码',
        dataIndex: 'insCode',
        width: 180,
        copyable: true,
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
    <PageContainer header={{ title: '指令管理' }}>
      <ProTable<InstructionListItem, InstructionListParams>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={false}
        options={{ reload: true, density: true, setting: true }}
        request={async (params) => {
          const { current, pageSize } = params as any;
          try {
            const resp = await listInstructions({
              keyword,
              ins_group_id: undefined,
              satellite_id: undefined,
              page: current ?? 1,
              page_size: pageSize ?? 20,
            });
            return {
              data: resp.list,
              total: resp.total,
              success: true,
            };
          } catch (e: any) {
            message.error(`加载指令失败：${e?.message || '未知错误'}`);
            return { data: [], total: 0, success: false };
          }
        }}
        pagination={{ showSizeChanger: true, showQuickJumper: true }}
        headerTitle="指令列表"
        toolBarRender={() => [
          <Space key="search">
            <Input
              allowClear
              placeholder="指令组编码过滤"
              style={{ width: 200 }}
              value={insGroupCode}
              onChange={(e) => setInsGroupCode(e.target.value)}
              onPressEnter={() => actionRef.current?.reload()}
            />
            <Input.Search
              allowClear
              placeholder="指令名称 / 编码"
              style={{ width: 240 }}
              defaultValue={keyword}
              onChange={(e) => debouncedSetKeyword(e.target.value)}
              onSearch={(v) => {
                setKeyword(v);
                actionRef.current?.reload();
              }}
            />
          </Space>,
          <Tooltip key="tip" title="数据来自 b_instruction 表（只读）">
            <Button
              type="primary"
              onClick={() => actionRef.current?.reload()}
            >
              刷新
            </Button>
          </Tooltip>,
        ]}
      />
    </PageContainer>
  );
};

export default InstructionListPage;
