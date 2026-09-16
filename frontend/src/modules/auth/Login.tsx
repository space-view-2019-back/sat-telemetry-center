import React, { useEffect, useState } from 'react';
import { Button, Card, Divider, Form, Input, Modal, Space, Tooltip, Typography, message } from 'antd';
import { DingtalkOutlined, UserAddOutlined } from '@ant-design/icons';
import { history } from '@umijs/max';
import {
  fetchCaptcha,
  fetchDingTalkLoginURL,
  loginAsGuest,
  loginByDingTalk,
  loginByPassword,
} from '@/platform/services/auth';
import {
  readRedirectParam,
  useAuthModel,
} from '@/app-guard';

const { Title, Text } = Typography;

const Login: React.FC = () => {
  const [loading, setLoading] = useState(false);
  const [captcha, setCaptcha] = useState<{ id: string; image: string } | null>(null);
  const [guestConfirmOpen, setGuestConfirmOpen] = useState(false);
  const { setAuth } = useAuthModel();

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
      history.push(readRedirectParam('/home'));
    } catch (e: any) {
      message.error(e?.message ?? '登录失败');
      // 登录失败后自动刷新验证码
      reloadCaptcha();
    } finally {
      setLoading(false);
    }
  };

  const onGuest = async () => {
    setGuestConfirmOpen(false);
    try {
      setLoading(true);
      const res = await loginAsGuest();
      localStorage.setItem('sat_token', res.token);
      setAuth(res.token, res.user);
      message.success('已进入游客模式');
      history.push(readRedirectParam('/home'));
    } catch (e: any) {
      message.error(e?.message ?? '游客登录失败');
    } finally {
      setLoading(false);
    }
  };

  const [qrLoading, setQrLoading] = useState(false);
  const [dingtalkURL, setDingtalkURL] = useState<string | null>(null);

  // 进入登录页时预先拉取钉钉授权 URL；点击钉钉图标即跳转，无需弹 Modal。
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        setQrLoading(true);
        const { url } = await fetchDingTalkLoginURL('/home');
        if (!cancelled) setDingtalkURL(url);
      } catch (e: any) {
        // 未配置钉钉时静默失败，点击图标给提示
      } finally {
        if (!cancelled) setQrLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const onClickDingTalk = () => {
    if (!dingtalkURL) {
      message.error('钉钉登录未配置或暂不可用');
      return;
    }
    // 直接跳转 PC 钉钉授权页（扫码后会在桌面端打开确认）
    window.location.href = dingtalkURL;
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
        history.push(readRedirectParam('/home'));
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

        {/* 其他登录方式：图标按钮 */}
        <Divider plain style={{ marginTop: 24, marginBottom: 12 }}>其他登录方式</Divider>
        <div style={{ display: 'flex', justifyContent: 'center', gap: 32 }}>
          <Tooltip title="钉钉登录">
            <Button
              type="text"
              shape="circle"
              size="large"
              icon={<DingtalkOutlined style={{ fontSize: 28, color: '#0089ff' }} />}
              onClick={onClickDingTalk}
              loading={qrLoading}
              aria-label="钉钉登录"
            />
          </Tooltip>
          <Tooltip title="游客登录">
            <Button
              type="text"
              shape="circle"
              size="large"
              icon={<UserAddOutlined style={{ fontSize: 28, color: '#52c41a' }} />}
              onClick={() => setGuestConfirmOpen(true)}
              aria-label="游客登录"
            />
          </Tooltip>
        </div>

        <Divider plain style={{ marginTop: 16, marginBottom: 0 }}>提示</Divider>
        <Text type="secondary" style={{ fontSize: 12 }}>
          首次使用请联系管理员开通账号。登录失败会自动刷新验证码。
        </Text>
      </Card>

      {/* 游客登录确认 Modal */}
      <Modal
        title="游客登录"
        open={guestConfirmOpen}
        onOk={onGuest}
        onCancel={() => setGuestConfirmOpen(false)}
        okText="确认进入"
        cancelText="取消"
        confirmLoading={loading}
      >
        <p>游客模式仅可查看公开页面，无写权限。</p>
        <p>是否以游客身份进入系统？</p>
      </Modal>
    </div>
  );
};

export default Login;