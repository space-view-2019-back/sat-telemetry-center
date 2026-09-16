import React, { useMemo, useState } from 'react';
import { Button, Drawer, InputNumber, Radio, Space, Table, Tag, Tooltip, Typography, message } from 'antd';
import type { ColumnsType } from 'antd/es/table';

/**
 * 把 base64 字符串解码为 Uint8Array。
 * 兼容：
 *   - 纯 base64（如 "QUJDRA=="）；
 *   - hex 字符串（"\\x" 前缀或纯 hex），先用 hex 解码。
 *
 * 不可解码时降级为按 UTF-8 编码原字符串。
 */
export function decodeDataToBytes(data: string): Uint8Array {
  if (!data) return new Uint8Array(0);
  // 1) 尝试 hex：\\x 开头
  if (data.startsWith('\\x')) {
    const hex = data.slice(2);
    if (hex.length % 2 === 0) {
      const out = new Uint8Array(hex.length / 2);
      for (let i = 0; i < hex.length; i += 2) {
        out[i / 2] = parseInt(hex.substr(i, 2), 16);
      }
      return out;
    }
  }
  // 2) 尝试纯 hex：必须全是 0-9a-fA-F 且偶数位
  if (/^[0-9a-fA-F]+$/.test(data) && data.length % 2 === 0) {
    const out = new Uint8Array(data.length / 2);
    for (let i = 0; i < data.length; i += 2) {
      out[i / 2] = parseInt(data.substr(i, 2), 16);
    }
    return out;
  }
  // 3) 尝试 base64
  try {
    const bin = atob(data);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  } catch {
    // 4) 降级：按 UTF-8 编码
    const enc = new TextEncoder();
    return enc.encode(data);
  }
}

/** 单字节转成 hex 字符串（2 位）。 */
function toHex1(b: number): string {
  return b.toString(16).padStart(2, '0');
}

/** 单字节转成 8 位二进制字符串。 */
function toBin1(b: number): string {
  return b.toString(2).padStart(8, '0');
}

/** 单字节转成十进制字符串。 */
function toDec1(b: number): string {
  return String(b);
}

/** 单字节转成可打印 ASCII（不可打印字符用 . 替代）。 */
function toAscii1(b: number): string {
  return b >= 0x20 && b <= 0x7e ? String.fromCharCode(b) : '.';
}

export interface HexDetailDrawerProps {
  open: boolean;
  onClose: () => void;
  /** 原始 data 字符串（base64 / hex / \\x） */
  data: string;
  /** 抽屉标题 */
  title?: string;
  /** 抽屉副标题（如 targetTable、insertTime 等元数据） */
  meta?: React.ReactNode;
}

/**
 * 帧数据详情 Drawer：
 *   - 默认按 22 列布局（W0..W21，匹配典型通信协议的「双字 22 列」结构）；
 *   - 顶部 Radio 调整列数：8 / 16 / 22 / 32 / 64 / 128；
 *   - 自定义列数支持（1~1024）；
 *   - 表格每一行展示 22 个字节（可配置），每列命名为 W0..Wn-1；
 *   - 列内同时显示：Hex / Dec / Bin / ASCII 四种视图（默认 Hex）；
 *   - 右上角「复制 Hex」按钮。
 */
export const HexDetailDrawer: React.FC<HexDetailDrawerProps> = ({
  open,
  onClose,
  data,
  title = '数据详情',
  meta,
}) => {
  const PRESETS = [8, 16, 22, 32, 64, 128];
  const [cols, setCols] = useState<number>(22);
  const [customCols, setCustomCols] = useState<number | null>(null);
  const [view, setView] = useState<'hex' | 'dec' | 'bin' | 'ascii'>('hex');
  const effectiveCols = customCols ?? cols;
  const bytes = useMemo(() => decodeDataToBytes(data), [data]);

  // 行数：每行 effectiveCols 个字节
  const rowCount = Math.ceil(bytes.length / effectiveCols);

  // 构造 AntD Table 数据：每行是一个 { W0, W1, ..., Wn-1, _idx } 记录
  const tableData = useMemo(() => {
    const out: Array<Record<string, number | string | null>> = [];
    for (let r = 0; r < rowCount; r++) {
      const row: Record<string, number | string | null> = { _idx: r * effectiveCols };
      for (let c = 0; c < effectiveCols; c++) {
        const i = r * effectiveCols + c;
        if (i < bytes.length) {
          row[`W${c}`] = bytes[i];
        } else {
          row[`W${c}`] = null; // 表格用 — 显示
        }
      }
      out.push(row);
    }
    return out;
  }, [bytes, effectiveCols, rowCount]);

  // AntD 列定义
  const tableColumns = useMemo<ColumnsType<Record<string, number | string | null>>>(() => {
    const cols: ColumnsType<Record<string, number | string | null>> = [
      {
        title: (
          <span style={{ color: '#999', fontFamily: 'monospace' }}>Offset</span>
        ),
        dataIndex: '_idx',
        width: 80,
        fixed: 'left',
        render: (v: any) => (
          <span style={{ fontFamily: 'monospace', color: '#999' }}>
            {v.toString(16).padStart(4, '0').toUpperCase()}
          </span>
        ),
      },
    ];
    for (let c = 0; c < effectiveCols; c++) {
      const key = `W${c}`;
      cols.push({
        title: <span style={{ color: '#1677ff' }}>{key}</span>,
        dataIndex: key,
        width: 50,
        align: 'center',
        render: (b: any) => {
          if (b == null) {
            return <span style={{ color: '#ccc' }}>—</span>;
          }
          const v = b as number;
          let display = '';
          let tip = '';
          switch (view) {
            case 'hex':
              display = toHex1(v);
              tip = `0x${toHex1(v)}  ${v}  ${toBin1(v)}  '${toAscii1(v)}'`;
              break;
            case 'dec':
              display = toDec1(v);
              tip = `${v}  0x${toHex1(v)}  ${toBin1(v)}  '${toAscii1(v)}'`;
              break;
            case 'bin':
              display = toBin1(v);
              tip = `0b${toBin1(v)}  ${v}  0x${toHex1(v)}  '${toAscii1(v)}'`;
              break;
            case 'ascii':
              display = toAscii1(v);
              tip = `'${toAscii1(v)}'  ${v}  0x${toHex1(v)}  ${toBin1(v)}`;
              break;
          }
          return (
            <Tooltip title={tip} placement="top">
              <span
                style={{
                  fontFamily:
                    'ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, monospace',
                  fontSize: 11,
                  fontWeight: 500,
                  letterSpacing: 0.2,
                }}
              >
                {display}
              </span>
            </Tooltip>
          );
        },
      });
    }
    return cols;
  }, [effectiveCols, view]);

  const onCopy = async () => {
    let text = '';
    switch (view) {
      case 'hex':
        text = Array.from(bytes).map((b) => toHex1(b)).join('');
        break;
      case 'dec':
        text = Array.from(bytes).map((b) => toDec1(b)).join(' ');
        break;
      case 'bin':
        text = Array.from(bytes).map((b) => toBin1(b)).join(' ');
        break;
      case 'ascii':
        text = Array.from(bytes).map((b) => toAscii1(b)).join('');
        break;
    }
    try {
      await navigator.clipboard.writeText(text);
      message.success(`已复制 ${bytes.length} 字节（${view} 视图）`);
    } catch {
      message.error('复制失败：浏览器不支持剪贴板 API');
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={title}
      width={Math.max(720, 120 + effectiveCols * 50 + 80)}
      destroyOnClose
      extra={
        <Button type="primary" onClick={onCopy}>
          复制当前视图
        </Button>
      }
    >
      <Space direction="vertical" style={{ width: '100%' }} size="middle">
        {meta && <div>{meta}</div>}

        <Space wrap size="middle">
          <span style={{ color: 'rgba(0,0,0,0.65)' }}>每行列数（W）：</span>
          <Radio.Group
            value={customCols == null ? cols : 'custom'}
            onChange={(e) => {
              const v = e.target.value;
              if (v === 'custom') {
                setCustomCols(effectiveCols);
              } else {
                setCols(v as number);
                setCustomCols(null);
              }
            }}
          >
            {PRESETS.map((n) => (
              <Radio.Button key={n} value={n}>
                {n}
              </Radio.Button>
            ))}
            <Radio.Button value="custom">自定义</Radio.Button>
          </Radio.Group>
          {customCols != null && (
            <InputNumber
              min={1}
              max={1024}
              value={customCols}
              onChange={(v) => setCustomCols(typeof v === 'number' ? v : null)}
              style={{ width: 100 }}
            />
          )}

          <span style={{ color: 'rgba(0,0,0,0.65)' }}>单元格视图：</span>
          <Radio.Group
            value={view}
            onChange={(e) => setView(e.target.value)}
          >
            <Radio.Button value="hex">Hex</Radio.Button>
            <Radio.Button value="dec">Dec</Radio.Button>
            <Radio.Button value="bin">Bin</Radio.Button>
            <Radio.Button value="ascii">ASCII</Radio.Button>
          </Radio.Group>

          <Typography.Text type="secondary">
            总字节数：<b>{bytes.length}</b>
            {' · '}
            行数：<b>{rowCount}</b>
            {' · '}
            实际每行：<b>{effectiveCols}</b> 列
          </Typography.Text>
        </Space>

        {bytes.length === 0 ? (
          <div style={{ color: '#999', padding: 24, textAlign: 'center' }}>（数据为空）</div>
        ) : (
          <div
            style={{
              background: '#fafafa',
              border: '1px solid #f0f0f0',
              borderRadius: 4,
              padding: 8,
              overflow: 'auto',
              maxHeight: 520,
            }}
          >
            <Table
              dataSource={tableData}
              columns={tableColumns}
              size="small"
              pagination={false}
              bordered
              rowKey="_idx"
              scroll={{ x: 'max-content' }}
            />
          </div>
        )}

        <div style={{ color: 'rgba(0,0,0,0.45)', fontSize: 12 }}>
          <Tag color="blue">提示</Tag>
          鼠标悬停单元格可查看其它进制（Hex / Dec / Bin / ASCII）。W 数字表示字节序号。
        </div>
      </Space>
    </Drawer>
  );
};

export default HexDetailDrawer;
