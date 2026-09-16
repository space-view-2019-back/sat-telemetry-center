/**
 * 判读中心 → 模拟运行页
 *
 * 复用 RuleDesigner 组件，让用户在浏览器内构造条件树并立即试运行。
 * 数据不写 PG / Redis，只走 /api/v1/judge/rules/simulate。
 */

import React, { useEffect, useState } from 'react';
import { Alert, Button, Form, Input, message, Select, Space } from 'antd';
import { PageContainer } from '@ant-design/pro-components';
import { listSatellites, listParams, listPackages, type ParamListItem, type SatelliteListItem } from '@/platform/services/interpretation';
import RuleDesigner from '@/modules/interpretation/RuleDesignerPage';
import { simulateJudgeRuleApi, type RuleNode, type SimulateResp } from '@/platform/services/judge';

const SimulatePage: React.FC = () => {
  const [satellites, setSatellites] = useState<SatelliteListItem[]>([]);
  const [params, setParams] = useState<ParamListItem[]>([]);
  const [selectedSatId, setSelectedSatId] = useState<string | undefined>();
  const [basicForm] = Form.useForm();
  const [latestTree, setLatestTree] = useState<RuleNode | null>(null);
  const [result, setResult] = useState<SimulateResp | null>(null);
  const [running, setRunning] = useState(false);

  useEffect(() => {
    listSatellites({ page: 1, page_size: 500 })
      .then((r) => {
        setSatellites(r.list);
        if (r.list.length) setSelectedSatId(r.list[0].id);
      })
      .catch(() => undefined);
  }, []);

  useEffect(() => {
    if (!selectedSatId) {
      setParams([]);
      return;
    }
    listPackages({ satellite_id: selectedSatId, page: 1, page_size: 500 }).then(async (r) => {
      const all: ParamListItem[] = [];
      await Promise.all(
        r.list.map((p) =>
          listParams({ satellite_id: selectedSatId, package_id: p.id, page: 1, page_size: 500 })
            .then((resp) => all.push(...(resp.list || [])))
            .catch(() => undefined),
        ),
      );
      const seen = new Set<string>();
      const dedup: ParamListItem[] = [];
      all.forEach((p) => {
        if (!seen.has(p.paraCode)) {
          seen.add(p.paraCode);
          dedup.push(p);
        }
      });
      setParams(dedup);
    });
  }, [selectedSatId]);

  const onSimulate = async () => {
    if (!latestTree) {
      message.warning('请先在下方设计器中构建条件');
      return;
    }
    setRunning(true);
    try {
      const values = await basicForm.validateFields();
      const current: Record<string, number> = {};
      const previous: Record<string, number> = {};
      params.forEach((p) => {
        const v = (values as any)[`cur_${p.paraCode}`];
        if (v !== undefined && v !== '') current[p.paraCode] = Number(v);
        const pv = (values as any)[`prev_${p.paraCode}`];
        if (pv !== undefined && pv !== '') previous[p.paraCode] = Number(pv);
      });
      const resp = await simulateJudgeRuleApi({
        ruleCode: values.ruleCode || 'SIMULATE',
        ruleTree: latestTree,
        current,
        previous,
        missingDataPolicy: 'ON_ACCESS',
        scope: [],
      });
      setResult(resp);
    } catch (e: any) {
      if (e?.errorFields) return;
      message.error(e?.message ?? '模拟运行失败');
    } finally {
      setRunning(false);
    }
  };

  return (
    <PageContainer
      header={{
        title: '规则模拟运行',
        subTitle: '不写库、不入 Redis：在浏览器里设计条件、填入当前/上一值，立即执行一次。',
      }}
    >
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <Form form={basicForm} layout="inline" initialValues={{ ruleCode: 'SIMULATE_DEMO' }}>
          <Form.Item label="目标卫星" name="satelliteId" rules={[{ required: true }]}>
            <Select
              value={selectedSatId}
              onChange={setSelectedSatId}
              style={{ width: 280 }}
              options={satellites.map((s) => ({
                value: s.id,
                label: `${s.satelliteName}（${s.satelliteCode}）`,
              }))}
              showSearch
              optionFilterProp="label"
            />
          </Form.Item>
          <Form.Item label="规则编码" name="ruleCode">
            <Input style={{ width: 200 }} />
          </Form.Item>
          <Form.Item>
            <Button type="primary" loading={running} onClick={onSimulate}>
              运行模拟
            </Button>
          </Form.Item>
        </Form>

        {params.length > 0 && (
          <Alert
            type="info"
            showIcon
            message="为下列参数填入当前/上一值（仅必填条件涉及的参数即可）"
            description={
              <Form layout="vertical" form={basicForm} style={{ marginTop: 8 }}>
                <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 12 }}>
                  {params.map((p) => (
                    <div key={p.paraCode} style={{ border: '1px solid #eee', padding: 8, borderRadius: 6 }}>
                      <div style={{ fontWeight: 600 }}>{p.paraName}（{p.paraCode}）</div>
                      <Form.Item label="当前值" name={`cur_${p.paraCode}`} style={{ marginBottom: 4 }}>
                        <Input type="number" placeholder="数值" />
                      </Form.Item>
                      <Form.Item label="上一值" name={`prev_${p.paraCode}`} style={{ marginBottom: 0 }}>
                        <Input type="number" placeholder="数值" />
                      </Form.Item>
                    </div>
                  ))}
                </div>
              </Form>
            }
          />
        )}

        <RuleDesigner
          mode="page"
          onTreeChange={(tree) => setLatestTree(tree)}
        />

        {result && (
          <Alert
            type={
              result.status === 'PASS' ? 'success' :
              result.status === 'FAIL' ? 'error' :
              result.status === 'UNKNOWN' ? 'warning' :
              result.status === 'INVALID' ? 'error' :
              'error'
            }
            showIcon
            message={`模拟结果：${result.status}`}
            description={
              <div>
                <div>matched: {result.matched === undefined ? '—' : String(result.matched)}</div>
                <div>reasonCode: {result.reasonCode}</div>
                {result.message && <div>message: {result.message}</div>}
                <div>slotExpression: <code>{result.slotExpression}</code></div>
                <div>duration: {result.durationMicroseconds} μs</div>
              </div>
            }
          />
        )}
      </Space>
    </PageContainer>
  );
};

export default SimulatePage;
