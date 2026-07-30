import React, { useEffect, useState } from 'react';
import { Alert, Button, Card, Divider, Form, Input, Space, Tabs, Typography, message } from 'antd';
import { history, useModel } from '@umijs/max';
import {
  fetchCaptcha,
  fetchDingTalkLoginURL,
  loginAsGuest,
  loginByDingTalk,
  loginByPassword,
} from '@/platform/services/auth';

const { Title, Text } = Typography;

const Login: React.FC = () => {
  const [loading, setLoading] = useState(false);
  const [captcha, setCaptcha] = useState<{ id: string; image: string } | null>(null);
  const { setAuth } = useModel('useAuthModel', (m: any) => m) ?? { setAuth: () => {} };

  const reloadCaptcha = async () => {
    try {
      const res = await fetchCaptcha();
      setCaptcha({ id: res.captcha_id, image: res.image_base64 });
    } catch {
      // dev 环境未启用验证码时会失败，提示但不阻塞登录
    }
  };

  useEffect(() => {
    reloadCaptcha();
  }, []);

  const onPasswordFinish = async (values: {
    username: string;
    password: string;
    captcha_code?: string;
  }) => {
    try {
      setLoading(true);
      const res = await loginByPassword({
        username: values.username,
        password: values.password,
        captcha_id: captcha?.id,
        captcha_code: values.captcha_code,
      });
      localStorage.setItem('sat_token', res.token);
      setAuth(res.token, res.user);
      message.success('登录成功');
      history.push('/home');
    } catch (e: any) {
      message.error(e?.message ?? '登录失败');
      // 登录失败后自动刷新验证码
      reloadCaptcha();
    } finally {
      setLoading(false);
    }
  };

  const onGuest = async () => {
    try {
      setLoading(true);
      const res = await loginAsGuest();
      localStorage.setItem('sat_token', res.token);
      setAuth(res.token, res.user);
      message.success('已进入游客模式');
      history.push('/home');
    } catch (e: any) {
      message.error(e?.message ?? '游客登录失败');
    } finally {
      setLoading(false);
    }
  };

  const onDingTalk = async () => {
    try {
      setLoading(true);
      const { url } = await fetchDingTalkLoginURL('/home');
      window.location.href = url;
    } catch (e: any) {
      message.error(e?.message ?? '无法启动钉钉登录');
    } finally {
      setLoading(false);
    }
  };

  // 处理钉钉回调：URL 形式 ?code=xxx&state=yyy
  const params = new URLSearchParams(window.location.search);
  const code = params.get('code');
  const state = params.get('state');
  useEffect(() => {
    if (!code) return;
    (async () => {
      try {
        setLoading(true);
        const res = await loginByDingTalk(code, state ?? '');
        localStorage.setItem('sat_token', res.token);
        setAuth(res.token, res.user);
        message.success('登录成功');
        history.push('/home');
      } catch (e: any) {
        message.error(e?.message ?? '钉钉登录失败');
      } finally {
        setLoading(false);
      }
    })();
  }, [code]);

  return (
    <div style={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', background: '#f0f2f5' }}>
      <Card style={{ width: 440 }}>
        <Title level={3} style={{ textAlign: 'center' }}>Sat Telemetry Eval</Title>
        <Text type="secondary" style={{ display: 'block', textAlign: 'center', marginBottom: 16 }}>
          卫星遥测数据评估系统
        </Text>

        <Tabs
          defaultActiveKey="password"
          items={[
            {
              key: 'password',
              label: '账号密码',
              children: (
                <Form layout="vertical" onFinish={onPasswordFinish} disabled={loading}>
                  <Form.Item label="用户名" name="username" rules={[{ required: true, message: '请输入用户名' }]}>
                    <Input autoComplete="username" placeholder="3-50 位字母数字 _ . -" />
                  </Form.Item>
                  <Form.Item label="密码" name="password" rules={[{ required: true, message: '请输入密码' }]}>
                    <Input.Password autoComplete="current-password" placeholder="6-50 位" />
                  </Form.Item>
                  {captcha && (
                    <Form.Item label="图形验证码" name="captcha_code" rules={[{ required: true, message: '请输入验证码' }]}>
                      <Space>
                        <Input style={{ width: 130 }} placeholder="不区分大小写" maxLength={6} />
                        <img
                          src={captcha.image}
                          alt="captcha"
                          style={{ height: 32, cursor: 'pointer', border: '1px solid #d9d9d9', borderRadius: 4 }}
                          onClick={reloadCaptcha}
                          title="点击换一张"
                        />
                      </Space>
                    </Form.Item>
                  )}
                  <Button type="primary" htmlType="submit" block loading={loading}>
                    登录
                  </Button>
                </Form>
              ),
            },
            {
              key: 'dingtalk',
              label: '钉钉',
              children: (
                <>
                  <Alert
                    type="info"
                    showIcon
                    message="使用钉钉账号一键登录"
                    style={{ marginBottom: 12 }}
                  />
                  <Button block onClick={onDingTalk} loading={loading}>
                    前往钉钉登录
                  </Button>
                </>
              ),
            },
            {
              key: 'guest',
              label: '游客',
              children: (
                <Space direction="vertical" style={{ width: '100%' }}>
                  <Text type="secondary">游客模式：可查看公开页面，无写权限。</Text>
                  <Button block loading={loading} onClick={onGuest}>以游客身份进入</Button>
                </Space>
              ),
            },
          ]}
        />
        <Divider plain style={{ marginTop: 0 }}>提示</Divider>
        <Text type="secondary" style={{ fontSize: 12 }}>
          首次使用请联系管理员开通账号。登录失败会自动刷新验证码。
        </Text>
      </Card>
    </div>
  );
};

export default Login;