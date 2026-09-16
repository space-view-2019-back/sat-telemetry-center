import React, { useEffect, useRef, useState } from 'react';
import { Button, Result, Spin, message } from 'antd';
import { history } from '@umijs/max';
import { loginByDingTalk } from '@/platform/services/auth';
import { setAuth } from '@/app-guard';

/**
 * 钉钉 OAuth 桥接页：路径 /auth/dingtalk/callback
 *
 * 流程：
 *   1. 用户扫码 → 钉钉 302 回到 `?code=xxx&state=yyy`（后端 dev.yaml 中的 redirect 字段）。
 *   2. 本组件在 mount 时解析 URL query，调 /api/v1/auth/dingtalk/callback 换 token。
 *   3. 写 sat_token / sat_user，强制整页跳 /home，确保 ProLayout 重新挂载并加载菜单。
 *
 * 为什么不用 history.push：钉钉回调后整个 window 已经被 302 到新 URL，SPA 内部 history
 * 不一定同步；用 window.location.replace 强制整页跳最稳。
 *
 * 注意：state 用于防 CSRF；后端目前没强校验（dev 环境放过），但已透传给后端。
 */
const DingtalkCallback: React.FC = () => {
  const handled = useRef(false);
  const [errorInfo, setErrorInfo] = useState<string | null>(null);

  useEffect(() => {
    if (handled.current) return;
    handled.current = true;

    const params = new URLSearchParams(window.location.search);
    // 钉钉两种回调都支持：authCode（新流程）/ code（兼容旧流程）
    const code = params.get('authCode') || params.get('code');
    const state = params.get('state') || '';

    if (!code) {
      // 缺 code 不再跳转，让用户看到错误页。
      return;
    }

    (async () => {
      try {
        const res = await loginByDingTalk(code, state);
        setAuth(res.token, res.user);
        // 整页跳：让 BasicLayout 重新 mount，重新读 localStorage、加载菜单。
        window.location.replace('/home');
      } catch (e: any) {
        // 失败时把后端 message 弹出来，便于定位根因（之前是静默跳登录页，看不到原因）。
        const errMsg = e?.message || '钉钉登录失败';
        message.error(errMsg);
        setErrorInfo(errMsg);
      }
    })();
  }, []);

  return (
    <div
      style={{
        minHeight: '100vh',
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        background: '#f0f2f5',
        gap: 16,
      }}
    >
      {errorInfo ? (
        <Result
          status="error"
          title="钉钉登录失败"
          subTitle={errorInfo}
          extra={[
            <Button key="retry" type="primary" onClick={() => history.replace('/login')}>
              返回登录页
            </Button>,
          ]}
        />
      ) : (
        <>
          <Spin size="large" />
          <Result
            status="info"
            title="正在完成钉钉登录…"
            subTitle="请稍候，正在与服务器交换登录凭证。"
            style={{ background: 'transparent', padding: 0 }}
          />
        </>
      )}
    </div>
  );
};

export default DingtalkCallback;
