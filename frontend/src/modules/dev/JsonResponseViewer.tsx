import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

const LINE_H = 22;
const OVERSCAN = 24;

export type ResponsePayload =
  | { kind: 'empty' }
  | { kind: 'json'; data: unknown }
  | { kind: 'text'; text: string };

type FlatRow = {
  id: string;
  depth: number;
  /** 可折叠节点 path；有值则可点击折叠 */
  foldPath?: string;
  expanded?: boolean;
  keyName?: string;
  /** 行主体展示 */
  body: string;
  bodyKind: 'brace' | 'string' | 'number' | 'keyword' | 'summary' | 'index';
  comma?: boolean;
  /** 折叠按钮旁的括号提示 */
  foldHint?: string;
};

function isPlainObject(v: unknown): v is Record<string, unknown> {
  return v !== null && typeof v === 'object' && !Array.isArray(v);
}

function childPath(parent: string, key: string | number): string {
  if (parent === '') return String(key);
  return typeof key === 'number' ? `${parent}[${key}]` : `${parent}.${key}`;
}

function formatPrimitive(v: unknown): { text: string; kind: FlatRow['bodyKind'] } {
  if (v === null) return { text: 'null', kind: 'keyword' };
  if (typeof v === 'boolean') return { text: String(v), kind: 'keyword' };
  if (typeof v === 'number') {
    if (Number.isFinite(v)) return { text: String(v), kind: 'number' };
    return { text: JSON.stringify(v), kind: 'number' };
  }
  if (typeof v === 'string') {
    const shown = v.length > 240 ? `${v.slice(0, 240)}…` : v;
    return { text: JSON.stringify(shown), kind: 'string' };
  }
  return { text: JSON.stringify(v), kind: 'string' };
}

function containerMeta(v: unknown): { open: string; close: string; count: number; label: string } {
  if (Array.isArray(v)) {
    return { open: '[', close: ']', count: v.length, label: `Array(${v.length})` };
  }
  const keys = Object.keys(v as object);
  return { open: '{', close: '}', count: keys.length, label: `Object(${keys.length})` };
}

/** 展开到指定深度；maxDepth=1 仅根，Infinity 全部展开 */
function buildExpanded(data: unknown, maxDepth: number): Set<string> {
  const out = new Set<string>();
  const walk = (v: unknown, path: string, depth: number) => {
    if (v === null || typeof v !== 'object') return;
    if (depth >= maxDepth) return;
    out.add(path);
    if (Array.isArray(v)) {
      v.forEach((item, i) => walk(item, childPath(path, i), depth + 1));
    } else {
      for (const k of Object.keys(v as object)) {
        walk((v as Record<string, unknown>)[k], childPath(path, k), depth + 1);
      }
    }
  };
  walk(data, '', 0);
  return out;
}

function expandAllPaths(data: unknown): Set<string> {
  return buildExpanded(data, Number.POSITIVE_INFINITY);
}

function flattenJson(data: unknown, expanded: Set<string>): FlatRow[] {
  const rows: FlatRow[] = [];
  let seq = 0;
  const nextId = () => `r${seq++}`;

  const walk = (v: unknown, path: string, depth: number, keyName: string | undefined, isLast: boolean) => {
    const comma = !isLast;

    if (v === null || typeof v !== 'object') {
      const prim = formatPrimitive(v);
      rows.push({
        id: nextId(),
        depth,
        keyName,
        body: prim.text,
        bodyKind: prim.kind,
        comma,
      });
      return;
    }

    const meta = containerMeta(v);
    const isOpen = expanded.has(path);

    if (!isOpen) {
      rows.push({
        id: nextId(),
        depth,
        keyName,
        foldPath: path,
        expanded: false,
        body: meta.label,
        bodyKind: 'summary',
        foldHint: meta.open + meta.close,
        comma,
      });
      return;
    }

    // 开括号行
    rows.push({
      id: nextId(),
      depth,
      keyName,
      foldPath: path,
      expanded: true,
      body: meta.open,
      bodyKind: 'brace',
      foldHint: meta.label,
    });

    if (Array.isArray(v)) {
      v.forEach((item, i) => {
        walk(item, childPath(path, i), depth + 1, String(i), i === v.length - 1);
      });
    } else {
      const keys = Object.keys(v as object);
      keys.forEach((k, i) => {
        walk((v as Record<string, unknown>)[k], childPath(path, k), depth + 1, k, i === keys.length - 1);
      });
    }

    // 闭括号行
    rows.push({
      id: nextId(),
      depth,
      body: meta.close,
      bodyKind: 'brace',
      comma,
    });
  };

  // 根节点：无 key
  if (data === null || typeof data !== 'object') {
    const prim = formatPrimitive(data);
    rows.push({ id: nextId(), depth: 0, body: prim.text, bodyKind: prim.kind });
    return rows;
  }

  const meta = containerMeta(data);
  const rootOpen = expanded.has('');
  if (!rootOpen) {
    rows.push({
      id: nextId(),
      depth: 0,
      foldPath: '',
      expanded: false,
      body: meta.label,
      bodyKind: 'summary',
      foldHint: meta.open + meta.close,
    });
    return rows;
  }

  rows.push({
    id: nextId(),
    depth: 0,
    foldPath: '',
    expanded: true,
    body: meta.open,
    bodyKind: 'brace',
    foldHint: meta.label,
  });

  if (Array.isArray(data)) {
    data.forEach((item, i) => {
      walk(item, childPath('', i), 1, String(i), i === data.length - 1);
    });
  } else if (isPlainObject(data)) {
    const keys = Object.keys(data);
    keys.forEach((k, i) => {
      walk(data[k], childPath('', k), 1, k, i === keys.length - 1);
    });
  }

  rows.push({
    id: nextId(),
    depth: 0,
    body: meta.close,
    bodyKind: 'brace',
  });

  return rows;
}

function textToRows(text: string): FlatRow[] {
  return text.split('\n').map((line, i) => ({
    id: `t${i}`,
    depth: 0,
    body: line.length ? line : '\u00a0',
    bodyKind: 'string' as const,
  }));
}

export interface JsonResponseViewerProps {
  payload: ResponsePayload;
}

const JsonResponseViewer: React.FC<JsonResponseViewerProps> = ({ payload }) => {
  const [fullscreen, setFullscreen] = useState(false);
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set(['']));
  const scrollerRef = useRef<HTMLDivElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewH, setViewH] = useState(360);
  const rafRef = useRef(0);
  const pendingTop = useRef(0);
  const rootRef = useRef<HTMLDivElement>(null);

  // 新数据：默认全部展开
  useEffect(() => {
    if (payload.kind === 'json') {
      setExpanded(expandAllPaths(payload.data));
    } else {
      setExpanded(new Set(['']));
    }
    setScrollTop(0);
    if (scrollerRef.current) scrollerRef.current.scrollTop = 0;
  }, [payload]);

  useEffect(() => {
    const el = scrollerRef.current;
    if (!el) return;
    const measure = () => setViewH(el.clientHeight || 360);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [payload.kind, fullscreen]);

  useEffect(() => {
    if (!fullscreen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setFullscreen(false);
    };
    document.addEventListener('keydown', onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      document.removeEventListener('keydown', onKey);
      document.body.style.overflow = prev;
    };
  }, [fullscreen]);

  useEffect(
    () => () => {
      if (rafRef.current) cancelAnimationFrame(rafRef.current);
    },
    [],
  );

  const rows = useMemo(() => {
    if (payload.kind === 'empty') return [];
    if (payload.kind === 'text') return textToRows(payload.text);
    return flattenJson(payload.data, expanded);
  }, [payload, expanded]);

  const toggleFold = useCallback((path: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  }, []);

  const collapseAll = () => setExpanded(new Set());
  const expandAll = () => {
    if (payload.kind !== 'json') return;
    setExpanded(expandAllPaths(payload.data));
  };
  const expandLevel = (depth: number) => {
    if (payload.kind !== 'json') return;
    setExpanded(buildExpanded(payload.data, depth));
  };

  const onScroll = (e: React.UIEvent<HTMLDivElement>) => {
    pendingTop.current = e.currentTarget.scrollTop;
    if (rafRef.current) return;
    rafRef.current = requestAnimationFrame(() => {
      rafRef.current = 0;
      setScrollTop(pendingTop.current);
    });
  };

  if (payload.kind === 'empty') {
    return (
      <div className="api-exp-json" ref={rootRef}>
        <div className="api-exp-resp-body" data-empty="true">
          尚未发送请求
        </div>
      </div>
    );
  }

  const total = rows.length;
  const start = Math.max(0, Math.floor(scrollTop / LINE_H) - OVERSCAN);
  const visible = Math.ceil(viewH / LINE_H) + OVERSCAN * 2;
  const end = Math.min(total, start + visible);
  const offsetY = start * LINE_H;
  const isJson = payload.kind === 'json';

  const panel = (
    <div
      ref={rootRef}
      className={`api-exp-json${fullscreen ? ' is-fullscreen' : ''}`}
    >
      <div className="api-exp-json-bar">
        <span className="api-exp-json-bar-meta">
          {total.toLocaleString()} rows
          {isJson ? ' · JSON' : ' · text'}
        </span>
        <div className="api-exp-json-bar-actions">
          {isJson && (
            <>
              <button type="button" className="api-exp-json-btn" onClick={expandAll}>
                全部展开
              </button>
              <button type="button" className="api-exp-json-btn" onClick={collapseAll}>
                全部折叠
              </button>
              <button type="button" className="api-exp-json-btn" onClick={() => expandLevel(1)}>
                展开 1 层
              </button>
              <button type="button" className="api-exp-json-btn" onClick={() => expandLevel(2)}>
                展开 2 层
              </button>
            </>
          )}
          <button
            type="button"
            className="api-exp-json-btn api-exp-json-btn-primary"
            onClick={() => setFullscreen((v) => !v)}
            title={fullscreen ? '退出全屏 (Esc)' : '全屏'}
          >
            {fullscreen ? '退出全屏' : '全屏'}
          </button>
        </div>
      </div>

      <div
        ref={scrollerRef}
        className="api-exp-resp-body api-exp-resp-virt api-exp-json-scroller"
        data-empty="false"
        onScroll={onScroll}
        role="tree"
        aria-label="响应 JSON"
      >
        <div className="api-exp-resp-virt-spacer" style={{ height: total * LINE_H }}>
          <div
            className="api-exp-resp-virt-window"
            style={{ transform: `translateY(${offsetY}px)` }}
          >
            {rows.slice(start, end).map((row) => {
              const foldable = row.foldPath !== undefined;
              return (
                <div
                  key={row.id}
                  className="api-exp-json-row"
                  style={{ height: LINE_H, paddingLeft: 8 + row.depth * 14 }}
                  role={foldable ? 'treeitem' : undefined}
                  aria-expanded={foldable ? row.expanded : undefined}
                >
                  {foldable ? (
                    <button
                      type="button"
                      className={`api-exp-json-fold${row.expanded ? ' is-open' : ''}`}
                      onClick={() => toggleFold(row.foldPath!)}
                      aria-label={row.expanded ? '折叠' : '展开'}
                    >
                      ▸
                    </button>
                  ) : (
                    <span className="api-exp-json-fold-spacer" />
                  )}
                  {row.keyName !== undefined && (
                    <>
                      <span
                        className={
                          row.bodyKind === 'index' || /^\d+$/.test(row.keyName)
                            ? 'api-exp-json-index'
                            : 'api-exp-json-key'
                        }
                      >
                        {/^\d+$/.test(row.keyName) ? row.keyName : JSON.stringify(row.keyName)}
                      </span>
                      <span className="api-exp-json-colon">: </span>
                    </>
                  )}
                  <span className={`api-exp-json-val is-${row.bodyKind}`} title={row.foldHint}>
                    {row.body}
                  </span>
                  {row.comma ? <span className="api-exp-json-comma">,</span> : null}
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );

  // 挂到 body，避开 ProLayout sider 的 stacking context
  if (fullscreen && typeof document !== 'undefined') {
    return (
      <>
        <div className="api-exp-json api-exp-json-placeholder" aria-hidden />
        {createPortal(panel, document.body)}
      </>
    );
  }

  return panel;
};

export default JsonResponseViewer;
