import React, { useMemo, useState } from 'react';
import { Empty, Form, Input, InputNumber, Switch, message } from 'antd';
import { SearchOutlined } from '@ant-design/icons';
import axios from 'axios';
import { API_CATALOG, API_CATEGORIES } from './apiCatalog';
import { paramChineseLabel } from './paramLabels';
import type { ApiEndpoint, ApiParamField } from './types';
import JsonResponseViewer, { type ResponsePayload } from './JsonResponseViewer';
import './apiExplorer.css';

const AUTH_LABEL: Record<string, string> = {
  public: '公开',
  jwt: '需登录',
  admin: '需 Admin',
};

function defaultBodyJson(ep: ApiEndpoint): string {
  if (!ep.body?.fields?.length) return '';
  if (ep.body.fields.length === 1 && ep.body.fields[0].name === '(root)') {
    return '[]';
  }
  const obj: Record<string, unknown> = {};
  for (const f of ep.body.fields) {
    if (f.type === 'number') obj[f.name] = 0;
    else if (f.type === 'boolean') obj[f.name] = false;
    else if (f.type === 'array') obj[f.name] = [];
    else if (f.type === 'object') obj[f.name] = {};
    else obj[f.name] = '';
  }
  return JSON.stringify(obj, null, 2);
}

/** 雪花 ID 等超大整数：禁止走 JS Number / InputNumber，否则会丢精度导致 404。 */
function isSnowflakeLikeField(name: string, prefix: string): boolean {
  if (prefix === 'path') return true;
  return /(?:^id$|_id$|Id$|ID$|Guid$|GUID$|runId$|configId$)/.test(name);
}

function ParamInputs({
  fields,
  prefix,
}: {
  fields: ApiParamField[];
  prefix: string;
}) {
  if (!fields.length) return null;
  return (
    <div className="api-exp-params">
      {fields.map((f) => {
        const name = `${prefix}.${f.name}`;
        const asString = isSnowflakeLikeField(f.name, prefix);
        const zh = paramChineseLabel(f.name, f.label, f.description);
        const hint =
          f.description && f.description !== zh ? f.description : null;
        const label = (
          <span className="api-exp-param-label">
            <span className="api-exp-param-zh">{zh}</span>
            {f.required ? <span className="api-exp-req"> *</span> : null}
            <span className="api-exp-param-en">{f.name}</span>
            {hint ? <span className="api-exp-hint">{hint}</span> : null}
            {asString && f.type === 'number' ? (
              <span className="api-exp-hint">（按字符串传，避免精度丢失）</span>
            ) : null}
          </span>
        );
        if (f.type === 'boolean') {
          return (
            <Form.Item key={name} name={name} label={label} valuePropName="checked" initialValue={false}>
              <Switch size="small" />
            </Form.Item>
          );
        }
        if (f.type === 'number' && !asString) {
          return (
            <Form.Item key={name} name={name} label={label}>
              <InputNumber style={{ width: '100%' }} placeholder={f.type} />
            </Form.Item>
          );
        }
        return (
          <Form.Item key={name} name={name} label={label}>
            <Input
              placeholder={asString ? '雪花 ID，原样粘贴' : f.type}
              allowClear
              // 禁止浏览器/输入法把长数字当 number
              inputMode="text"
              autoComplete="off"
            />
          </Form.Item>
        );
      })}
    </div>
  );
}

function MethodPill({ method }: { method: string }) {
  return (
    <span className="api-exp-pill api-exp-method" data-m={method}>
      {method}
    </span>
  );
}

const ApiExplorerPage: React.FC = () => {
  const [category, setCategory] = useState<string>('全部');
  const [keyword, setKeyword] = useState('');
  const [selectedId, setSelectedId] = useState<string>(API_CATALOG[0]?.id ?? '');
  const [form] = Form.useForm();
  const [bodyText, setBodyText] = useState(() =>
    API_CATALOG[0] ? defaultBodyJson(API_CATALOG[0]) : '',
  );
  const [loading, setLoading] = useState(false);
  const [responseMeta, setResponseMeta] = useState<{
    status?: number;
    durationMs?: number;
    ok?: boolean;
  }>({});
  const [responsePayload, setResponsePayload] = useState<ResponsePayload>({ kind: 'empty' });

  const selected = useMemo(
    () => API_CATALOG.find((e) => e.id === selectedId) ?? null,
    [selectedId],
  );

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return API_CATALOG.filter((e) => {
      if (category !== '全部' && e.category !== category) return false;
      if (!kw) return true;
      return (
        e.path.toLowerCase().includes(kw) ||
        e.summary.toLowerCase().includes(kw) ||
        e.id.toLowerCase().includes(kw) ||
        e.method.toLowerCase().includes(kw)
      );
    });
  }, [category, keyword]);

  const categoryCounts = useMemo(() => {
    const map: Record<string, number> = { 全部: API_CATALOG.length };
    for (const c of API_CATEGORIES) {
      map[c] = API_CATALOG.filter((e) => e.category === c).length;
    }
    return map;
  }, []);

  const selectEndpoint = (ep: ApiEndpoint) => {
    setSelectedId(ep.id);
    setResponsePayload({ kind: 'empty' });
    setResponseMeta({});
    form.resetFields();
    setBodyText(defaultBodyJson(ep));
  };

  const copyPath = async () => {
    if (!selected) return;
    try {
      await navigator.clipboard.writeText(selected.path);
      message.success('已复制路径');
    } catch {
      message.error('复制失败');
    }
  };

  const sendRequest = async () => {
    if (!selected) return;
    const values = form.getFieldsValue(true);

    let url = selected.path;
    for (const p of selected.pathParams ?? []) {
      const raw = values[`path.${p.name}`];
      if (raw === undefined || raw === null || raw === '') {
        message.warning(`请填写路径参数：${paramChineseLabel(p.name, p.label, p.description)} (${p.name})`);
        return;
      }
      url = url.replace(`:${p.name}`, encodeURIComponent(String(raw)));
    }

    const params: Record<string, unknown> = {};
    for (const q of selected.query ?? []) {
      const raw = values[`query.${q.name}`];
      if (raw === undefined || raw === null || raw === '') continue;
      params[q.name] = raw;
    }

    let data: unknown = undefined;
    if (selected.body) {
      const text = bodyText.trim();
      if (text) {
        try {
          data = JSON.parse(text);
        } catch {
          message.error('Body JSON 解析失败');
          return;
        }
      }
    }

    const token = localStorage.getItem('sat_token');
    const headers: Record<string, string> = {};
    if (token) headers.Authorization = `Bearer ${token}`;
    if (selected.contentType) headers['Content-Type'] = selected.contentType;

    setLoading(true);
    const started = performance.now();
    try {
      const resp = await axios.request({
        url,
        method: selected.method,
        params,
        data,
        headers,
        validateStatus: () => true,
        timeout: 30000,
      });
      const durationMs = Math.round(performance.now() - started);
      setResponseMeta({ status: resp.status, durationMs, ok: resp.status >= 200 && resp.status < 300 });
      setResponsePayload({ kind: 'json', data: resp.data });
    } catch (err: unknown) {
      const durationMs = Math.round(performance.now() - started);
      setResponseMeta({ status: undefined, durationMs, ok: false });
      const msg = err instanceof Error ? err.message : String(err);
      setResponsePayload({ kind: 'text', text: msg });
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="api-exp-page">
      <header className="api-exp-hero">
        <h1 className="api-exp-title">
          <em>Probe</em>接口
        </h1>
        <div className="api-exp-meta">
          <span className="api-exp-meta-dot" aria-hidden />
          <span className="api-exp-meta-count">{API_CATALOG.length}</span>
          <span>endpoints · local only</span>
        </div>
      </header>

      <div className="api-exp">
        <aside className="api-exp-side">
          <div className="api-exp-search">
            <Input
              allowClear
              prefix={<SearchOutlined style={{ color: 'oklch(0.65 0.01 55)' }} />}
              placeholder="path / 说明 / method"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
            />
          </div>
          <div className="api-exp-cats">
            {['全部', ...API_CATEGORIES].map((c) => (
              <button
                key={c}
                type="button"
                className={`api-exp-cat${category === c ? ' active' : ''}`}
                onClick={() => setCategory(c)}
              >
                <span>{c}</span>
                <span className="api-exp-cat-n">{categoryCounts[c] ?? 0}</span>
              </button>
            ))}
          </div>
          <div className="api-exp-list">
            {filtered.length === 0 ? (
              <div className="api-exp-empty">无匹配接口</div>
            ) : (
              filtered.map((ep) => (
                <button
                  key={ep.id}
                  type="button"
                  className={`api-exp-item${selectedId === ep.id ? ' active' : ''}`}
                  onClick={() => selectEndpoint(ep)}
                >
                  <span className="api-exp-method" data-m={ep.method}>
                    {ep.method}
                  </span>
                  <div className="api-exp-item-main">
                    <div className="api-exp-item-path">{ep.path}</div>
                    <div className="api-exp-item-summary">{ep.summary}</div>
                  </div>
                </button>
              ))
            )}
          </div>
        </aside>

        <section className="api-exp-main">
          {!selected ? (
            <Empty description="选择左侧接口" image={Empty.PRESENTED_IMAGE_SIMPLE} />
          ) : (
            <>
              <div className="api-exp-glyph" data-m={selected.method} aria-hidden>
                {selected.method}
              </div>

              <div className="api-exp-head">
                <div className="api-exp-head-row">
                  <MethodPill method={selected.method} />
                  <span className="api-exp-path">
                    {selected.path}
                    <button type="button" onClick={copyPath}>
                      复制
                    </button>
                  </span>
                  <span className="api-exp-pill">{AUTH_LABEL[selected.auth]}</span>
                  <span className="api-exp-pill">{selected.category}</span>
                </div>
                <p className="api-exp-summary">
                  {selected.summary}
                  <code>{selected.id}</code>
                </p>
              </div>

              <Form form={form} layout="vertical" className="api-exp-form" size="small">
                {(selected.pathParams?.length ?? 0) > 0 && (
                  <>
                    <div className="api-exp-section-title">路径参数</div>
                    <ParamInputs fields={selected.pathParams!} prefix="path" />
                  </>
                )}
                {(selected.query?.length ?? 0) > 0 && (
                  <>
                    <div className="api-exp-section-title">查询参数</div>
                    <ParamInputs fields={selected.query!} prefix="query" />
                  </>
                )}
                {selected.body && (
                  <>
                    <div className="api-exp-section-title">
                      请求体
                      {selected.body.fields?.length ? (
                        <span>
                          {selected.body.fields
                            .map(
                              (f) =>
                                `${paramChineseLabel(f.name, f.label, f.description)}(${f.name})${f.required ? '*' : ''}`,
                            )
                            .join(', ')}
                        </span>
                      ) : null}
                    </div>
                    <Input.TextArea
                      value={bodyText}
                      onChange={(e) => setBodyText(e.target.value)}
                      rows={10}
                      className="api-exp-body"
                      spellCheck={false}
                    />
                  </>
                )}
              </Form>

              <div className="api-exp-actions">
                <button
                  type="button"
                  className="api-exp-send"
                  data-loading={loading ? 'true' : 'false'}
                  disabled={loading}
                  onClick={sendRequest}
                >
                  发送请求
                </button>
                <p className="api-exp-actions-note">
                  自动附带 sat_token；经前端 proxy 转发后端
                </p>
              </div>

              <div className="api-exp-resp">
                <div className="api-exp-section-title">
                  Response
                  {responseMeta.status !== undefined && (
                    <span className="api-exp-resp-status">
                      <span className={`api-exp-status-code ${responseMeta.ok ? 'ok' : 'bad'}`}>
                        {responseMeta.status}
                      </span>
                      <span className="api-exp-status-ms">{responseMeta.durationMs} ms</span>
                    </span>
                  )}
                </div>
                <JsonResponseViewer payload={responsePayload} />
              </div>
            </>
          )}
        </section>
      </div>
    </div>
  );
};

export default ApiExplorerPage;
