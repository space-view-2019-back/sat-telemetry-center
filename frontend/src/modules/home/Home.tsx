import React from 'react';
import { Button, Card, Col, Row, Space, Statistic, Typography } from 'antd';
import { PageContainer } from '@ant-design/pro-components';

const { Title, Paragraph } = Typography;

const Home: React.FC = () => {
  return (
    <PageContainer header={{ title: '工作台' }}>
      <Row gutter={16}>
        <Col span={6}>
          <Card>
            <Statistic title="已发布规则" value={0} />
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title="草稿规则" value={0} />
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title="今日评估次数" value={0} />
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title="异常告警" value={0} />
          </Card>
        </Col>
      </Row>
      <Card style={{ marginTop: 16 }}>
        <Title level={4}>快速入口</Title>
        <Paragraph type="secondary">从左侧菜单进入规则引擎、用户管理、异常分析等模块。</Paragraph>
        <Space>
          <Button type="primary" href="/rules">进入规则引擎</Button>
          <Button href="/users">用户管理</Button>
        </Space>
      </Card>
    </PageContainer>
  );
};

export default Home;
