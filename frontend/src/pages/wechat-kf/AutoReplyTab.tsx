import React, { useEffect, useState } from 'react';
import { ArrowRight, Layers, Save, ShieldCheck } from 'lucide-react';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import { AutoReplyHandoffPanel, DEFAULT_HANDOFF_RULES } from './AutoReplyHandoffPanel';
import type { KfChannelConfig, KfChannelUpdatePayload, KfHandoffRuleItem } from './types';

interface AutoReplyTabProps {
  config: KfChannelConfig;
  saving: boolean;
  onSave: (patch: KfChannelUpdatePayload) => Promise<void>;
}

const PIPELINE_STEPS = [
  { step: '01', title: '关键词基础话术', desc: '按优先级数值升序匹配（any / all / exact / prefix），命中则立即下发预设文案。' },
  { step: '02', title: 'AI 模型大脑推理', desc: '未命中规则时，携带最近 N 条上下文消息调用系统人设 Prompt 与推理模型生成回复。' },
  { step: '03', title: '兜底话术安全网', desc: '当上游模型超时、异常或置信度不足时，自动下发兜底回复保障客户体验不中断。' },
];

/** 02-5 自动回复：总开关、回复延迟、上下文窗口、兜底话术、建议转人工场景与优先级链路 */
export const AutoReplyTab: React.FC<AutoReplyTabProps> = ({ config, saving, onSave }) => {
  const [enabled, setEnabled] = useState(config.auto_reply_enabled);
  const [delayMs, setDelayMs] = useState(config.reply_delay_ms);
  const [contextWindow, setContextWindow] = useState(config.context_window);
  const [fallbackReply, setFallbackReply] = useState(config.fallback_reply);
  const [handoffRules, setHandoffRules] = useState<KfHandoffRuleItem[]>(DEFAULT_HANDOFF_RULES);

  useEffect(() => {
    setEnabled(config.auto_reply_enabled);
    setDelayMs(config.reply_delay_ms);
    setContextWindow(config.context_window);
    setFallbackReply(config.fallback_reply);
  }, [config.auto_reply_enabled, config.reply_delay_ms, config.context_window, config.fallback_reply]);

  const clampDelay = (v: number) => Math.max(0, Math.min(60000, Number.isNaN(v) ? 0 : v));
  const clampWindow = (v: number) => Math.max(2, Math.min(50, Number.isNaN(v) ? 2 : v));

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    await onSave({
      auto_reply_enabled: enabled,
      reply_delay_ms: clampDelay(delayMs),
      context_window: clampWindow(contextWindow),
      fallback_reply: fallbackReply.trim(),
    });
    api.put('/api/v1/kf/handoff-rules', { items: handoffRules }).catch(() => undefined);
  };

  const handleResetDefault = () => {
    setHandoffRules(DEFAULT_HANDOFF_RULES);
    api.put('/api/v1/kf/handoff-rules', { reset_default: true }).catch(() => undefined);
  };

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane className="lg:col-span-7">
        <form onSubmit={(e) => void handleSubmit(e)} className="studio-card space-y-5 rounded-2xl p-5">
        <div className="flex items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-3">
          <div>
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">自动回复总开关</h3>
            <p className="text-xs text-[var(--text-secondary)]">关闭后系统仅接收并落库客户消息，不再自动下发任何规则或 AI 回复</p>
          </div>
          <button type="button" role="switch" aria-checked={enabled} onClick={() => setEnabled((v) => !v)} className={`relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors ${enabled ? 'bg-[var(--accent)]' : 'bg-[var(--border-strong)]'}`}>
            <span className={`inline-block h-4 w-4 transform rounded-full bg-[var(--accent-fg)] transition-transform ${enabled ? 'translate-x-6' : 'translate-x-1'}`} />
          </button>
        </div>

        <div className="space-y-2">
          <div className="flex items-center justify-between text-xs">
            <label className="font-medium text-[var(--text-secondary)]">回复延迟（0 – 60,000 ms，500ms 步进）</label>
            <span className="font-mono text-[var(--accent)]">{delayMs} ms（{(delayMs / 1000).toFixed(1)}s）</span>
          </div>
          <div className="flex items-center gap-3">
            <input type="range" min={0} max={60000} step={500} value={delayMs} onChange={(e) => setDelayMs(clampDelay(Number(e.target.value)))} className="flex-1 accent-[var(--accent)]" />
            <input type="number" min={0} max={60000} step={500} value={delayMs} onChange={(e) => setDelayMs(clampDelay(Number(e.target.value)))} className="studio-input w-24 rounded-lg px-2.5 py-1 font-mono text-xs" />
          </div>
          <p className="text-[11px] text-[var(--text-muted)]">延迟窗口内同一客户连续发送的多条消息将自动合并防抖处理</p>
        </div>

        <div className="space-y-2">
          <div className="flex items-center justify-between text-xs">
            <label className="font-medium text-[var(--text-secondary)]">携带历史消息数（2 – 50 条）</label>
            <span className="font-mono text-[var(--accent)]">最近 {contextWindow} 条消息</span>
          </div>
          <div className="flex items-center gap-3">
            <input type="range" min={2} max={50} step={1} value={contextWindow} onChange={(e) => setContextWindow(clampWindow(Number(e.target.value)))} className="flex-1 accent-[var(--accent)]" />
            <input type="number" min={2} max={50} value={contextWindow} onChange={(e) => setContextWindow(clampWindow(Number(e.target.value)))} className="studio-input w-24 rounded-lg px-2.5 py-1 font-mono text-xs" />
          </div>
        </div>

        <div>
          <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">模型失败兜底回复</label>
          <textarea rows={3} value={fallbackReply} onChange={(e) => setFallbackReply(e.target.value)} placeholder="这个问题需要工作人员核实，请稍候..." className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed" />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border-subtle)] pt-3">
          <span className="font-mono text-xs text-[var(--text-secondary)]">当前计划延迟：{(delayMs / 1000).toFixed(1)} 秒</span>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            <Save className="h-3.5 w-3.5" /><span>{saving ? '保存中...' : '保存自动化策略'}</span>
          </button>
        </div>
        </form>
      </SplitScrollPane>

      <SplitScrollPane as="aside" className="space-y-4 lg:col-span-5">
        <AutoReplyHandoffPanel rules={handoffRules} onChange={setHandoffRules} onResetDefault={handleResetDefault} />

        <div className="studio-card space-y-3 rounded-2xl p-5">
          <div className="flex items-center gap-2"><Layers className="h-4 w-4 text-[var(--accent)]" /><h3 className="text-sm font-semibold text-[var(--text-primary)]">消息命中优先级链路</h3></div>
          <div className="flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-medium text-[var(--accent)]">
            <span>关键词规则</span><ArrowRight className="h-3.5 w-3.5" /><span>AI 大脑</span><ArrowRight className="h-3.5 w-3.5" /><span>兜底回复</span>
          </div>
          <div className="space-y-2">
            {PIPELINE_STEPS.map((item) => (
              <div key={item.step} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                <div className="flex items-center gap-2"><span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">STEP {item.step}</span><span className="text-xs font-semibold text-[var(--text-primary)]">{item.title}</span></div>
                <p className="mt-1 text-[11px] leading-relaxed text-[var(--text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
          <div className="flex items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-[11px] text-[var(--text-muted)]">
            <ShieldCheck className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--status-ok)]" />
            <span>人工接管保护：已由人工接管的会话仍保持人工接待，直至手动交还 AI。</span>
          </div>
        </div>
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
