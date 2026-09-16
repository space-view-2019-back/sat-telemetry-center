import React from 'react';
import { InputNumber, Space, Switch, Tooltip, Typography } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';

/**
 * 定时刷新开关条：
 *  - Switch：开启 / 关闭自动刷新；
 *  - InputNumber：刷新间隔（秒），范围 1~3600，默认 3；
 *  - 状态文字：开启时展示「下次刷新倒计时」与「每 N 秒」提示。
 *
 * 设计为受控组件：父组件拿到 enabled / intervalSec 后，自行决定
 * 是否开 setInterval 调用 actionRef.reload()。本组件只负责 UI 与状态收集。
 *
 * 使用：
 *   const [enabled, setEnabled] = useState(false);
 *   const [intervalSec, setIntervalSec] = useState(5);
 *   <AutoRefreshBar
 *     enabled={enabled}
 *     intervalSec={intervalSec}
 *     onEnabledChange={setEnabled}
 *     onIntervalChange={setIntervalSec}
 *   />
 */
export interface AutoRefreshBarProps {
  enabled: boolean;
  intervalSec: number;
  /** 距下次刷新的秒数；0 表示未启用或下次即将刷新。 */
  countdown?: number;
  onEnabledChange: (v: boolean) => void;
  onIntervalChange: (v: number) => void;
}

const AutoRefreshBar: React.FC<AutoRefreshBarProps> = ({
  enabled,
  intervalSec,
  countdown = 0,
  onEnabledChange,
  onIntervalChange,
}) => {
  return (
    <div
      style={{
        display: 'flex',
        alignItems: 'center',
        gap: 12,
        padding: '6px 12px',
        marginBottom: 4,
        background: enabled ? '#f0f8ff' : 'transparent',
        border: enabled ? '1px solid #91caff' : '1px dashed #d9d9d9',
        borderRadius: 4,
        transition: 'all 0.2s',
      }}
    >
      <Space size={6} align="center">
        <ReloadOutlined
          spin={enabled}
          style={{ color: enabled ? '#1677ff' : '#999' }}
        />
        <Typography.Text strong>定时刷新：</Typography.Text>
        <Switch
          checked={enabled}
          onChange={onEnabledChange}
          checkedChildren="开启"
          unCheckedChildren="关闭"
        />
      </Space>

      <Space size={4} align="center">
        <span style={{ color: 'rgba(0,0,0,0.65)' }}>间隔</span>
        <InputNumber
          min={1}
          max={3600}
          step={1}
          value={intervalSec}
          onChange={(v) => {
            const n = typeof v === 'number' ? v : Number(v);
            if (Number.isFinite(n) && n >= 1 && n <= 3600) {
              onIntervalChange(Math.floor(n));
            }
          }}
          disabled={!enabled}
          style={{ width: 90 }}
          addonAfter="秒"
        />
      </Space>

      <Tooltip
        title={
          enabled
            ? `每 ${intervalSec} 秒自动重新拉取列表；endTime 自动滚动到当前时刻，便于查看最新数据。`
            : '关闭状态：不会自动刷新。开启后请确保时间范围「endTime」为相对时间（如「近 1 天」），否则刷新不会更新到新数据。'
        }
      >
        <Typography.Text
          type={enabled ? 'success' : 'secondary'}
          style={{ fontSize: 12 }}
        >
          {enabled
            ? `已开启 · 每 ${intervalSec} 秒刷新一次 · 下次刷新 ${countdown}s · endTime 同步滚动到当前时刻`
            : '关闭 · 开启后将以当前时间为 endTime 自动滚动'}
        </Typography.Text>
      </Tooltip>
    </div>
  );
};

export default AutoRefreshBar;