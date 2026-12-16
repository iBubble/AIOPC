import React, { useState } from 'react';
import { Bot, Clock, Send } from 'lucide-react';
import { api } from '@/lib/api';
import { isGracefulFallbackError } from './demoData';
import type { KfDebugChatResult, NoticeState } from './types';

interface DebugChatPanelProps {
  activeModel: string;
  onNotice: (n: NoticeState) => void;
}

/** 联调测试左侧台：模型直连测试（POST /api/v1/kf/debug/chat） */
export const DebugChatPanel: React.FC<DebugChatPanelProps> = ({ activeModel, onNotice }) => {
  const [chatInput, setChatInput] = useState('你好，请问你们的短视频运营和企业微信客服是如何收费的？');
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<KfDebugChatResult | null>(null);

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
        reply: res.reply || '（模型返回空文本）',
        model: res.model || activeModel,
        latency_ms: res.latency_ms ?? Math.round(performance.now() - start),
        tokens: res.tokens,
      });
    } catch (err) {
      const latency = Math.round(performance.now() - start);
      if (isGracefulFallbackError(err)) {
        setResult({
          reply: `【本地联调回退响应】当前所选模型为 ${activeModel}。后端 /api/v1/kf/debug/chat 联机后将实时透传 SRVOR 或外部客服模型推理结果。`,
          model: activeModel,
          latency_ms: latency,
        });
        onNotice({ tone: 'warn', text: '模型直连调试接口暂未联机，已输出本地模拟回执。' });
      } else {
        onNotice({ tone: 'err', text: err instanceof Error ? err.message : '模型直连测试失败' });
      }
    } finally {
      setLoading(false);
    }
  };

  return (
    <section className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-6">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <Bot className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">模型直连测试</h3>
        </div>
        <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
          {activeModel}
        </span>
      </div>

      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3">
        <textarea
          rows={4}
          value={chatInput}
          onChange={(e) => setChatInput(e.target.value)}
          placeholder="直接向当前配置的客服 LLM 发送测试消息，跳过关键词规则，验证人设 Prompt 与模型连通性..."
          className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed"
        />
        <button
          type="submit"
          disabled={loading}
          className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
        >
          <Send className="h-3.5 w-3.5" />
          <span>{loading ? '请求模型中...' : '发送直连测试'}</span>
        </button>
      </form>

      {result && (
        <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4">
          <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-muted)]">
            <span className="font-mono">模型：{result.model}</span>
            <span className="inline-flex items-center gap-1 font-mono text-[var(--status-ok)]">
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
