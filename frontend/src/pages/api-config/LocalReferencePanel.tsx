import React, { useEffect, useState } from 'react';
import { Check, Code2, Copy, Globe, KeyRound, Terminal } from 'lucide-react';
import { api } from '@/lib/api';
import { copyTextToClipboard } from '@/lib/clipboard';
import { FALLBACK_LOCAL_REFERENCE, type LocalReferenceData } from './types';

export const LocalReferencePanel: React.FC = () => {
  const [data, setData] = useState<LocalReferenceData>(FALLBACK_LOCAL_REFERENCE);
  const [loading, setLoading] = useState(true);
  const [lang, setLang] = useState<'curl' | 'python'>('curl');
  const [copiedId, setCopiedId] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    const loadRef = async () => {
      setLoading(true);
      try {
        const res = await api.get<Partial<LocalReferenceData>>('/api/v1/providers/local-reference');
        if (active && res && (res.public_base || Array.isArray(res.endpoints))) {
          const base = res.public_base || FALLBACK_LOCAL_REFERENCE.public_base;
          setData({
            public_base: base,
            auth_scheme: res.auth_header || res.auth_scheme || 'Authorization: Bearer <YOUR_JWT_TOKEN>',
            sse_query: res.sse_query,
            endpoints:
              Array.isArray(res.endpoints) && res.endpoints.length > 0
                ? res.endpoints
                : FALLBACK_LOCAL_REFERENCE.endpoints,
          });
        }
      } catch {
        // 保留回退文档
      } finally {
        if (active) setLoading(false);
      }
    };
    void loadRef();
    return () => {
      active = false;
    };
  }, []);

  const baseClean = data.public_base.replace(/\/+$/, '');

  const resolveEndpointUrl = (url: string) =>
    url.startsWith('http://') || url.startsWith('https://') ? url : `${baseClean}${url}`;

  const curlSnippet = `curl -X POST "${baseClean}/api/v1/images/generate" \\
  -H "Authorization: Bearer \${OPC_API_TOKEN}" \\
  -H "Content-Type: application/json" \\
  -d '{
    "prompt": "极简洞石台面护肤精华主视觉，商业棚拍8K",
    "aspect_ratio": "1:1",
    "steps": 9
  }'`;

  const pythonSnippet = `import os, requests

BASE_URL = "${baseClean}"
TOKEN = os.environ["OPC_API_TOKEN"]

resp = requests.post(
    f"{BASE_URL}/api/v1/director/generate",
    headers={"Authorization": f"Bearer {TOKEN}"},
    json={
        "title": "新品咖啡机 15 秒商业广告",
        "aspect_ratio": "9:16",
        "total_duration_sec": 15,
    },
    timeout=60,
)
resp.raise_for_status()
print(resp.json()["data"])`;

  const copyText = async (id: string, text: string) => {
    if (await copyTextToClipboard(text)) {
      setCopiedId(id);
      window.setTimeout(() => setCopiedId(null), 1600);
    }
  };

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
              <Globe className="h-4 w-4 text-[var(--accent)]" />
              平台公网 Base URL
            </span>
            <button
              type="button"
              onClick={() => void copyText('base', baseClean)}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)]"
            >
              {copiedId === 'base' ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
              <span>{copiedId === 'base' ? '已复制' : '复制地址'}</span>
            </button>
          </div>
          <div className="mt-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3.5 py-2.5 font-mono text-xs text-[var(--text-primary)] break-all">
            {baseClean}
          </div>
          <p className="mt-2 text-xs text-[var(--text-muted)]">
            统一响应包装格式为 <code className="font-mono text-[var(--text-secondary)]">{'{ code: 0, data, message }'}</code>。
          </p>
        </div>

        <div className="studio-card rounded-2xl p-5">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            <KeyRound className="h-4 w-4 text-[var(--accent)]" />
            <span>Bearer Token 鉴权方式</span>
          </div>
          <div className="mt-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3.5 py-2.5 font-mono text-xs text-[var(--text-primary)]">
            {data.auth_scheme || 'Authorization: Bearer <YOUR_JWT_TOKEN>'}
          </div>
          <p className="mt-2 text-xs text-[var(--text-muted)]">
            SSE 推流端点（如 <code className="font-mono">/api/v1/events/stream</code>）同时支持通过查询参数 <code className="font-mono">?token=&lt;JWT&gt;</code> 传递令牌。
          </p>
        </div>
      </div>

      <section className="studio-card rounded-2xl p-5">
        <div className="mb-3 flex items-center justify-between">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            <Terminal className="h-4 w-4 text-[var(--accent)]" />
            <span>核心开放端点清单 ({data.endpoints.length})</span>
          </div>
          {loading && <span className="text-[11px] text-[var(--text-muted)]">同步接口参考中...</span>}
        </div>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {data.endpoints.map((ep, idx) => {
            const fullUrl = resolveEndpointUrl(ep.url);
            const copyKey = `ep-${idx}`;
            return (
              <div
                key={`${ep.method}-${ep.url}-${idx}`}
                className="flex flex-col justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5"
              >
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-1.5 min-w-0">
                      {ep.module && (
                        <span className="shrink-0 rounded bg-[var(--bg-input)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)]">
                          {ep.module}
                        </span>
                      )}
                      <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{ep.name}</span>
                    </div>
                    <span className="rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                      {ep.method}
                    </span>
                  </div>
                  {ep.description && (
                    <p className="mt-1 text-[11px] text-[var(--text-muted)]">{ep.description}</p>
                  )}
                </div>
                <div className="mt-2.5 flex items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-1.5">
                  <code className="truncate font-mono text-[11px] text-[var(--text-secondary)]">
                    {fullUrl}
                  </code>
                  <button
                    type="button"
                    onClick={() => void copyText(copyKey, ep.curl || fullUrl)}
                    className="shrink-0 text-[var(--text-muted)] hover:text-[var(--accent)]"
                    aria-label={ep.curl ? `复制 ${ep.name} cURL` : `复制 ${ep.name} 地址`}
                  >
                    {copiedId === copyKey ? (
                      <Check className="h-3.5 w-3.5 text-[var(--status-ok)]" />
                    ) : (
                      <Copy className="h-3.5 w-3.5" />
                    )}
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      </section>

      <section className="studio-card rounded-2xl p-5">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-3">
          <div className="flex items-center gap-2">
            <Code2 className="h-4 w-4 text-[var(--accent)]" />
            <span className="text-xs font-semibold text-[var(--text-primary)]">快速调用示例</span>
            <div className="ml-2 inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5">
              {(['curl', 'python'] as const).map((tab) => (
                <button
                  key={tab}
                  type="button"
                  onClick={() => setLang(tab)}
                  className={`rounded-md px-2.5 py-1 font-mono text-[11px] font-medium ${
                    lang === tab
                      ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                      : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  {tab === 'curl' ? 'cURL' : 'Python'}
                </button>
              ))}
            </div>
          </div>

          <button
            type="button"
            onClick={() => void copyText('snippet', lang === 'curl' ? curlSnippet : pythonSnippet)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
          >
            {copiedId === 'snippet' ? (
              <Check className="h-3.5 w-3.5 text-[var(--status-ok)]" />
            ) : (
              <Copy className="h-3.5 w-3.5" />
            )}
            <span>{copiedId === 'snippet' ? '已复制代码' : '一键复制示例'}</span>
          </button>
        </div>

        <pre className="mt-3 overflow-x-auto rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-4 font-mono text-xs leading-relaxed text-[var(--text-secondary)]">
          {lang === 'curl' ? curlSnippet : pythonSnippet}
        </pre>
      </section>
    </div>
  );
};
