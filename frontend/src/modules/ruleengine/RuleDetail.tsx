import React, { useEffect, useState } from 'react';
import { Button, Card, Descriptions, Form, Input, Select, Space, Tag, message } from 'antd';
import { PageContainer } from '@ant-design/pro-components';
import { history, useParams } from '@umijs/max';
import { getRule, saveRule } from '@/platform/services/rules';

const ALGORITHMS = [
  { value: 'count_window', label: '计数类 - 窗口计数' },
  { value: 'delta', label: '变化类 - 增量检测' },
  { value: 'slope', label: '趋势类 - 斜率' },
  { value: 'state_match', label: '状态类 - 状态匹配' },
  { value: 'threshold', label: '阈值类 - 上下限' },
  { value: 'stat_3sigma', label: '统计类 - 3-Sigma' },
  { value: 'multi_calc', label: '多参数类 - 复合计算' },
];

const RuleDetail: React.FC = () => {
  const params = useParams<{ id: string }>();
  const isNew = !params.id || params.id === 'new';
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (isNew) return;
    (async () => {
      setLoading(true);
      try {
        const r = await getRule(params.id!);
        form.setFieldsValue(r);
      } catch (e: any) {
        message.error(e?.message ?? '加载失败');
      } finally {
        setLoading(false);
      }
    })();
  }, [params.id, isNew, form]);

  const onSubmit = async () => {
    const values = await form.validateFields();
    try {
      await saveRule({ id: isNew ? undefined : params.id, ...values });
      message.success('保存成功');
      history.push('/rules');
    } catch (e: any) {
      message.error(e?.message ?? '保存失败');
    }
  };

  return (
    <PageContainer header={{ title: isNew ? '新建规则' : `规则详情 - ${params.id}` }}>
      <Card loading={loading}>
        <Form form={form} layout="vertical" initialValues={{ algorithm: 'threshold', enabled: true }}>
          <Form.Item label="名称" name="name" rules={[{ required: true }]}>
            <Input maxLength={64} />
          </Form.Item>
          <Form.Item label="算法" name="algorithm" rules={[{ required: true }]}>
            <Select options={ALGORITHMS} />
          </Form.Item>
          <Form.Item label="参数 (JSON)" name="params" rules={[{ required: true }]}>
            <Input.TextArea rows={6} placeholder='{"low": 0, "high": 100}' />
          </Form.Item>
          <Form.Item label="启用" name="enabled" valuePropName="checked">
            <Select
              options={[
                { value: true, label: '启用' },
                { value: false, label: '停用' },
              ]}
            />
          </Form.Item>
          <Space>
            <Button type="primary" onClick={onSubmit}>保存为草稿</Button>
            <Button onClick={() => history.push('/rules')}>返回</Button>
          </Space>
        </Form>
      </Card>
    </PageContainer>
  );
};

export default RuleDetail;
