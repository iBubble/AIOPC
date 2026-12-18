import React, { useEffect, useState } from 'react';
import { ArrowRight, GitBranch, Loader2, Lock, Save, Server, ShieldCheck, UserCheck } from 'lucide-react';
import type { LlmPolicyConfig } from '@/types/adminSettings';
import { ROUTE_MODE_OPTIONS } from './constants';

interface RoutingPolicyCardProps {
  policy: LlmPolicyConfig;
  canManage: boolean;
  onSave: (next: LlmPolicyConfig) => Promise<void>;
}

/** 三级模型路由优先级说明与全局策略开关卡片 */
export const RoutingPolicyCard: React.FC<RoutingPolicyCardProps> = ({ policy, canManage, onSave }) => {
  const [form, setForm] = useState<LlmPolicyConfig>(policy);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setForm(policy);
  }, [policy]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!canManage || saving) return;
    setSaving(true);
    try {
      await onSave(form);
    } finally {
      setSaving(false);
    }
  };

  return (
    <section className="studio-card rounded-2xl p-5">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-3.5">
        <div className="flex items-center gap-2">
          <GitBranch className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">三级模型路由优先级与覆盖策略</h2>
        </div>
        <span
          className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${
            canManage ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
          }`}
        >
          {canManage ? <ShieldCheck className="h-3 w-3" /> : <Lock className="h-3 w-3" />}
          <span>{canManage ? '具备模型策略管理权限' : '仅查看模式（只读）'}</span>
        </span>
      </div>

      {/* 三级优先级图示条 */}
      <div className="mt-4 grid grid-cols-1 gap-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 md:grid-cols-5 md:items-center">
        <div className="rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--accent)]">
            <UserCheck className="h-3.5 w-3.5" />
            <span>① 用户私有覆盖</span>
          </div>
          <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">工作空间自配外部 API（受总开关控制）</p>
        </div>
        <div className="hidden justify-center text-[var(--text-muted)] md:flex">
          <ArrowRight className="h-4 w-4" />
        </div>
        <div className="rounded-lg border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 py-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            <GitBranch className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span>② 后台全局默认</span>
          </div>
          <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">平台级默认渠道池（按优先级自动选用）</p>
        </div>
        <div className="hidden justify-center text-[var(--text-muted)] md:flex">
          <ArrowRight className="h-4 w-4" />
        </div>
        <div className="rounded-lg border border-[var(--status-ok)] bg-[var(--status-ok-soft)] px-3 py-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--status-ok)]">
            <Server className="h-3.5 w-3.5" />
            <span>③ 本机 SRVOR 底座</span>
          </div>
          <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">8×昇腾 910B4-1 本地全模态零延迟兜底</p>
        </div>
      </div>

      <form onSubmit={(e) => void handleSubmit(e)} className="mt-4 grid grid-cols-1 gap-4 lg:grid-cols-12 lg:items-end">
        <label className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 lg:col-span-4">
          <div className="min-w-0">
            <div className="text-xs font-semibold text-[var(--text-primary)]">允许普通用户自定义外部 API 覆盖</div>
            <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">关闭后工作空间「API 接入」将锁定或隐藏</div>
          </div>
          <input
            type="checkbox"
            disabled={!canManage}
            checked={Boolean(form.allow_user_override)}
            onChange={(e) => setForm((prev) => ({ ...prev, allow_user_override: e.target.checked }))}
            className="h-4 w-4 shrink-0 accent-[var(--accent)]"
          />
        </label>

        <div className="lg:col-span-4">
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">默认路由模式</label>
          <select
            disabled={!canManage}
            value={form.default_route_mode || 'user_first'}
            onChange={(e) => setForm((prev) => ({ ...prev, default_route_mode: e.target.value }))}
            className="studio-input w-full rounded-xl px-3 py-2 text-xs disabled:opacity-60"
          >
            {ROUTE_MODE_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </div>

        <label className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 lg:col-span-2">
          <div className="min-w-0">
            <div className="text-xs font-semibold text-[var(--text-primary)]">故障回落 SRVOR</div>
            <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">外部失败自动兜底</div>
          </div>
          <input
            type="checkbox"
            disabled={!canManage}
            checked={form.fallback_to_srvor !== false}
            onChange={(e) => setForm((prev) => ({ ...prev, fallback_to_srvor: e.target.checked }))}
            className="h-4 w-4 shrink-0 accent-[var(--accent)]"
          />
        </label>

        <div className="flex justify-end lg:col-span-2">
          <button
            type="submit"
            disabled={!canManage || saving}
            className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:cursor-not-allowed disabled:opacity-50"
          >
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : '保存策略'}</span>
          </button>
        </div>
      </form>
    </section>
  );
};
