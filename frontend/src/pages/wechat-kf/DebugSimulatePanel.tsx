import React, { useState } from 'react';
import { CheckCircle2, GitBranch, Play, XCircle } from 'lucide-react';
import { api } from '@/lib/api';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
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

/** 联调测试中栏：客服消息模拟（POST /api/v1/kf/debug/simulate） */
export const DebugSimulatePanel: React.FC<DebugSimulatePanelProps> = ({ activeModel, onNotice }) => {
  const [simUserId, setSimUserId] = useState('wm_test_creator_01');
  const [simInput, setSimInput] = useState('请问一下企业版报价和专票开具流程');
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<(KfDebugSimulateResult & { resolved: ResolvedSource; ok: boolean }) | null>(null);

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
        ok: true,
        resolved,
        latency_ms: res.latency_ms ?? Math.round(performance.now() - start),
        trace: res.trace?.length ? res.trace : buildTrace(resolved, activeModel, res.matched_rule_id),
      });
    } catch (err) {
      const msg = err instanceof Error ? err.message : '消息模拟联调失败';
      setResult({ ok: false, resolved: 'fallback', reply: msg, latency_ms: Math.round(performance.now() - start) });
      onNotice({ tone: 'err', text: msg });
    } finally {
      setLoading(false);
    }
  };

  return (
    <section className="studio-card space-y-4 rounded-2xl border-[var(--accent-border)] p-5 lg:col-span-4">
      <div className="flex items-start gap-2">
        <GitBranch className="mt-0.5 h-4 w-4 shrink-0 text-[var(--accent)]" />
        <div>
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">客服消息模拟</h3>
          <p className="text-[11px] text-[var(--text-muted)]">
            经过话术与模型决策链路展示计划回复；不等待实际延迟、不发送微信
          </p>
        </div>
      </div>

      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3">
        <input type="text" value={simUserId} onChange={(e) => setSimUserId(e.target.value)} placeholder="模拟客户 External User ID" className="studio-input w-full rounded-xl px-3 py-1.5 font-mono text-xs" />
        <div>
          <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">模拟客户输入</label>
          <textarea rows={3} value={simInput} onChange={(e) => setSimInput(e.target.value)} placeholder="输入客户可能发送的问题，验证话术命中与模型回复..." className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed" />
        </div>
        <button type="submit" disabled={loading || !simInput.trim()} className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
          <Play className="h-3.5 w-3.5" />
          <span>{loading ? '正在运行链路...' : '发送模拟消息'}</span>
          <PointsCostBadge pricingKey="kf_ai_reply" variant="on-accent" />
        </button>
      </form>

      {result && (
        <div className={`space-y-3 rounded-xl border p-3.5 ${result.ok ? 'border-[var(--border-subtle)] bg-[var(--bg-elevated)]' : 'border-[var(--status-err)] bg-[var(--status-err-soft)]'}`}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className={`rounded-full px-2.5 py-0.5 text-[11px] font-medium ${result.ok ? HIT_SOURCE_LABEL[result.resolved].cls : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
                {result.ok ? HIT_SOURCE_LABEL[result.resolved].label : '测试失败'}
              </span>
              {result.handoff_suggested && (
                <span className="rounded-full bg-[var(--status-warn-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-warn)]">
                  建议转人工{result.handoff_rule?.title ? ` · ${result.handoff_rule.title}` : ''}
                </span>
              )}
            </div>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">{result.latency_ms ?? 0} ms</span>
          </div>
          {result.trace && (
            <div className="space-y-1.5">
              {result.trace.map((step) => (
                <div key={step.stage} className="flex items-start gap-2 rounded-lg bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px]">
                  {step.matched ? <CheckCircle2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--status-ok)]" /> : <XCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />}
                  <div>
                    <div className="font-medium text-[var(--text-primary)]">{step.stage}</div>
                    <div className="text-[10px] text-[var(--text-secondary)]">{step.detail}</div>
                  </div>
                </div>
              ))}
            </div>
          )}
          <div className="rounded-lg border border-[var(--accent-border)] bg-[var(--bg-surface)] p-3">
            <div className="mb-1 text-[11px] font-semibold text-[var(--accent)]">{result.ok ? '智能客服返回' : '错误详情'}</div>
            <p className="whitespace-pre-wrap text-xs leading-relaxed text-[var(--text-primary)]">{result.reply}</p>
          </div>
        </div>
      )}
    </section>
  );
};
