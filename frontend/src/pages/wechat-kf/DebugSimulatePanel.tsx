import React, { useState } from 'react';
import { CheckCircle2, GitBranch, Play, XCircle } from 'lucide-react';
import { api } from '@/lib/api';
import { FALLBACK_RULES, isGracefulFallbackError } from './demoData';
import type { KfDebugSimulateResult, KfDebugTraceStep, NoticeState } from './types';

interface DebugSimulatePanelProps {
  activeModel: string;
  onNotice: (n: NoticeState) => void;
}

type ResolvedSource = 'rule_reply' | 'ai_agent' | 'fallback';

const HIT_SOURCE_LABEL: Record<ResolvedSource, { label: string; cls: string }> = {
  rule_reply: { label: '命中关键词规则', cls: 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' },
  ai_agent: { label: '命中 AI 模型大脑', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  fallback: { label: '触发兜底回复', cls: 'bg-[var(--status-err-soft)] text-[var(--status-err)]' },
};

function resolveHitSource(res: KfDebugSimulateResult): ResolvedSource {
  const raw = (res.hit_source || res.db_source || res.source || '').toLowerCase();
  if (raw.includes('rule')) return 'rule_reply';
  if (raw.includes('ai')) return 'ai_agent';
  return 'fallback';
}

function buildTrace(src: ResolvedSource, activeModel: string, matchedRuleId?: string): KfDebugTraceStep[] {
  return [
    {
      stage: '1. 关键词规则引擎',
      matched: src === 'rule_reply',
      detail: src === 'rule_reply' ? `命中规则 ${matchedRuleId || '（基础话术）'}，短路返回预设文案` : '未命中已启用关键词规则',
    },
    {
      stage: '2. AI 模型大脑',
      matched: src === 'ai_agent',
      detail: src === 'rule_reply' ? '已被高优先级规则短路跳过' : src === 'ai_agent' ? `由 ${activeModel} 推理生成回复` : '模型未响应或已降级',
    },
    {
      stage: '3. 兜底回复策略',
      matched: src === 'fallback',
      detail: src === 'fallback' ? '触发安全网兜底话术回复' : '未触发',
    },
  ];
}

/** 联调测试右侧台：客服消息全链路模拟联调（POST /api/v1/kf/debug/simulate） */
export const DebugSimulatePanel: React.FC<DebugSimulatePanelProps> = ({ activeModel, onNotice }) => {
  const [simUserId, setSimUserId] = useState('wm_test_creator_01');
  const [simInput, setSimInput] = useState('请问一下企业版报价和专票开具流程');
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<KfDebugSimulateResult & { resolved: ResolvedSource } | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!simInput.trim()) return;
    setLoading(true);
    const start = performance.now();
    try {
      const res = await api.post<KfDebugSimulateResult>('/api/v1/kf/debug/simulate', {
        external_user_id: simUserId.trim() || 'wm_test_user',
        message: simInput.trim(),
        persist: false,
      });
      const resolved = resolveHitSource(res);
      setResult({
        ...res,
        resolved,
        latency_ms: res.latency_ms ?? Math.round(performance.now() - start),
        trace: res.trace?.length ? res.trace : buildTrace(resolved, activeModel, res.matched_rule_id),
      });
    } catch (err) {
      const latency = Math.round(performance.now() - start);
      if (isGracefulFallbackError(err)) {
        const matchedRule = FALLBACK_RULES.find((r) => r.enabled && r.keywords.some((k) => simInput.includes(k)));
        const resolved: ResolvedSource = matchedRule ? 'rule_reply' : 'ai_agent';
        setResult({
          resolved,
          hit_source: resolved,
          matched_rule_id: matchedRule?.id,
          reply: matchedRule ? matchedRule.reply_text : `【模拟 AI 大脑回复】已收到关于「${simInput.trim()}」的咨询，将由 ${activeModel} 按人设 Prompt 生成专业解答。`,
          latency_ms: latency,
          trace: buildTrace(resolved, activeModel, matchedRule?.id),
        });
        onNotice({ tone: 'warn', text: '模拟联调接口暂未联机，已按本地示例规则执行全链路沙箱推演。' });
      } else {
        onNotice({ tone: 'err', text: err instanceof Error ? err.message : '消息模拟联调失败' });
      }
    } finally {
      setLoading(false);
    }
  };

  return (
    <section className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-6">
      <div className="flex items-center gap-2">
        <GitBranch className="h-4 w-4 text-[var(--accent)]" />
        <h3 className="text-sm font-semibold text-[var(--text-primary)]">客服消息模拟联调（全命中链路）</h3>
      </div>

      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3">
        <input type="text" value={simUserId} onChange={(e) => setSimUserId(e.target.value)} placeholder="模拟客户 External User ID" className="studio-input w-full rounded-xl px-3 py-1.5 font-mono text-xs" />
        <textarea rows={3} value={simInput} onChange={(e) => setSimInput(e.target.value)} placeholder="模拟客户发送微信消息，完整测试：关键词规则 -> AI 大脑 -> 兜底策略..." className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed" />
        <button type="submit" disabled={loading} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
          <Play className="h-3.5 w-3.5" /><span>{loading ? '链路模拟中...' : '运行全链路模拟'}</span>
        </button>
      </form>

      {result && (
        <div className="space-y-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className={`rounded-full px-2.5 py-0.5 text-[11px] font-medium ${HIT_SOURCE_LABEL[result.resolved].cls}`}>
              {HIT_SOURCE_LABEL[result.resolved].label}
            </span>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">耗时 {result.latency_ms ?? 0} ms</span>
          </div>
          {result.trace && (
            <div className="space-y-1.5">
              {result.trace.map((step) => (
                <div key={step.stage} className="flex items-start gap-2 rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-xs">
                  {step.matched ? <CheckCircle2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--status-ok)]" /> : <XCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />}
                  <div>
                    <div className="font-medium text-[var(--text-primary)]">{step.stage}</div>
                    <div className="text-[11px] text-[var(--text-secondary)]">{step.detail}</div>
                  </div>
                </div>
              ))}
            </div>
          )}
          <div className="rounded-lg border border-[var(--accent-border)] bg-[var(--bg-surface)] p-3">
            <div className="mb-1 text-[11px] font-semibold text-[var(--accent)]">最终下发回复</div>
            <p className="whitespace-pre-wrap text-xs leading-relaxed text-[var(--text-primary)]">{result.reply}</p>
          </div>
        </div>
      )}
    </section>
  );
};
