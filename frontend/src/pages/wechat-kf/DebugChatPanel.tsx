import React, { useState } from 'react';
import { Bot, Clock, Send } from 'lucide-react';
import { api } from '@/lib/api';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import type { KfDebugChatResult, NoticeState } from './types';

interface DebugChatPanelProps {
  activeModel: string;
  onNotice: (n: NoticeState) => void;
  onVerified?: () => void;
}

/** 联调测试左栏：模型直连测试（POST /api/v1/kf/debug/chat） */
export const DebugChatPanel: React.FC<DebugChatPanelProps> = ({ activeModel, onNotice, onVerified }) => {
  const [chatInput, setChatInput] = useState('请说说你的服务范围');
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<(KfDebugChatResult & { ok: boolean }) | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!chatInput.trim()) return;
    setLoading(true);
    const start = performance.now();
    try {
      const res = await api.post<KfDebugChatResult>('/api/v1/kf/debug/chat', {
        message: chatInput.trim(),
        model: activeModel,
      });
      setResult({
        ok: true,
        reply: res.reply || '（模型返回空文本）',
        model: res.model || activeModel,
        latency_ms: res.latency_ms ?? Math.round(performance.now() - start),
        tokens: res.tokens,
      });
      onVerified?.();
    } catch (err) {
      const msg = err instanceof Error ? err.message : '模型直连测试失败';
      setResult({ ok: false, reply: msg, model: activeModel, latency_ms: Math.round(performance.now() - start) });
      onNotice({ tone: 'err', text: msg });
    } finally {
      setLoading(false);
    }
  };

  return (
    <section className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-4">
      <div className="flex items-start justify-between gap-2">
        <div className="flex items-center gap-2">
          <Bot className="h-4 w-4 text-[var(--accent)]" />
          <div>
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">模型直连测试</h3>
            <p className="text-[11px] text-[var(--text-muted)]">只验证模型接口与角色设定，不进入客服话术链路</p>
          </div>
        </div>
        <span className="shrink-0 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
          {activeModel}
        </span>
      </div>

      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3">
        <textarea
          rows={4}
          value={chatInput}
          onChange={(e) => setChatInput(e.target.value)}
          placeholder="输入一条模型测试消息，例如：请说说你的服务范围"
          className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed"
        />
        <button
          type="submit"
          disabled={loading || !chatInput.trim()}
          className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
        >
          <Send className="h-3.5 w-3.5" />
          <span>{loading ? '模型思考中...' : '测试模型连接'}</span>
          <PointsCostBadge pricingKey="kf_ai_reply" variant="on-accent" />
        </button>
      </form>

      {result && (
        <div
          className={`space-y-2 rounded-xl border p-3.5 ${
            result.ok
              ? 'border-[var(--border-subtle)] bg-[var(--bg-elevated)]'
              : 'border-[var(--status-err)] bg-[var(--status-err-soft)]'
          }`}
        >
          <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
            <span className={`font-semibold ${result.ok ? 'text-[var(--status-ok)]' : 'text-[var(--status-err)]'}`}>
              {result.ok ? '模型返回' : '测试失败'}
            </span>
            <span className="inline-flex items-center gap-1 font-mono text-[var(--text-muted)]">
              <Clock className="h-3 w-3" />{result.latency_ms ?? 0} ms
              {result.tokens ? ` · ${result.tokens} tokens` : ''}
            </span>
          </div>
          <p className="whitespace-pre-wrap text-xs leading-relaxed text-[var(--text-primary)]">{result.reply}</p>
        </div>
      )}
    </section>
  );
};
