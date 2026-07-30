import React, { useEffect, useState } from 'react';
import { Button, Popconfirm, Space, Tag, message } from 'antd';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import type { ProColumns } from '@ant-design/pro-components';
import { history } from '@umijs/max';
import { archiveRule, listRules, publishRule } from '@/platform/services/rules';

const statusMap: Record<API.Rule['status'], { color: string; text: string }> = {
  draft: { color: 'default', text: '草稿' },
  checked: { color: 'blue', text: '已校验' },
  published: { color: 'green', text: '已发布' },
  archived: { color: 'red', text: '已归档' },
};

const RuleList: React.FC = () => {
  const [data, setData] = useState<API.Rule[]>([]);
  const [total, setTotal] = useState(0);
  const [params, setParams] = useState<{ current: number; pageSize: number; keyword?: string; status?: API.Rule['status'] }>({
    current: 1, pageSize: 10,
  });

  const load = async () => {
    try {
      const res = await listRules({
        page: params.current,
        pageSize: params.pageSize,
        keyword: params.keyword,
        status: params.status,
      });
      setData(res.list);
      setTotal(res.total);
    } catch (e: any) {
      message.error(e?.message ?? '加载失败');
    }
  };

  useEffect(() => { load(); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [params.current, params.pageSize]);

  const columns: ProColumns<API.Rule>[] = [
    { title: 'ID', dataIndex: 'id' },
    { title: '名称', dataIndex: 'name' },
    { title: '算法', dataIndex: 'algorithm' },
    {
      title: '状态', dataIndex: 'status',
      render: (_, r) => <Tag color={statusMap[r.status]?.color}>{statusMap[r.status]?.text ?? r.status}</Tag>,
    },
    { title: '更新时间', dataIndex: 'updatedAt', valueType: 'dateTime' },
    {
      title: '操作',
      valueType: 'option',
      render: (_, r) => [
        <a key="view" onClick={() => history.push(`/rules/${r.id}`)}>查看</a>,
        <a key="edit">编辑</a>,
        <a key="pub" onClick={async () => { await publishRule(r.id); message.success('已发布'); load(); }}>发布</a>,
        <Popconfirm
          key="arc"
          title="确认归档？"
          onConfirm={async () => { await archiveRule(r.id); message.success('已归档'); load(); }}
        >
          <a>归档</a>
        </Popconfirm>,
      ],
    },
  ];

  return (
    <PageContainer header={{ title: '规则引擎' }}>
      <ProTable<API.Rule>
        rowKey="id"
        columns={columns}
        dataSource={data}
        search={{
          labelWidth: 'auto',
          onSearch: (values: any) => setParams({ ...params, current: 1, ...values }),
        }}
        pagination={{
          current: params.current,
          pageSize: params.pageSize,
          total,
          onChange: (current, pageSize) => setParams({ ...params, current, pageSize }),
        }}
        toolBarRender={() => [
          <Button key="new" type="primary" onClick={() => history.push('/rules/new')}>
            新建规则
          </Button>,
        ]}
      />
    </PageContainer>
  );
};

export default RuleList;
