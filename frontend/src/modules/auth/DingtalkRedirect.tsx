import React, { useEffect } from 'react';
import { Result } from 'antd';
import { history } from '@umijs/max';
import { setAuthFromStorage } from '@/app-guard';

// 前端兜底中转页：理论上用户扫码后钉钉 302 回到的是后端
// `/api/v1/auth/dingtalk/redirect`（渲染 HTML 自处理），不会进入本组件。
// 仅当 `redirect_uri` 被错误配置为前端域，或后端中转因故失败时落到这里。
const DingtalkRedirect: React.FC = () => {
  useEffect(() => {
    // 尝试从 localStorage 读取后端中转页写入的 token / user。
    const ok = setAuthFromStorage();
    if (ok) {
      history.push('/home');
    }
  }, []);

  const onRetry = () => {
    history.push('/login');
  };

  return (
    <div style={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
      <Result
        status="info"
        title="钉钉登录中转"
        subTitle={
          <>
            正在确认登录结果。如果长时间停留在此页面，请返回
            <a onClick={onRetry}> 登录页 </a>
            重试。
          </>
        }
      />
    </div>
  );
};

export default DingtalkRedirect;