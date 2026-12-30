import React, { useCallback, useEffect, useState } from 'react';
import { Loader2, Power, Save } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import {
  fetchPointsPricing,
  updatePointsPricing,
  type PointsPricingRule,
} from '../api/coreApi';

interface PointsPricingTabProps {
  canManagePoints: boolean;
  onFeedback: (msg: { ok: boolean; text: string }) => void;
}

/** Tab 3：全站积分自动计费总开关与全站 37 项 AI 功能消耗定价表 */
export const PointsPricingTab: React.FC<PointsPricingTabProps> = ({ canManagePoints, onFeedback }) => {
  const { refreshBootstrap } = useAuth();
  const [billingEnabled, setBillingEnabled] = useState(false);
  const [rules, setRules] = useState<PointsPricingRule[]>([]);
  const [catFilter, setCatFilter] = useState<string>('all');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);

  const loadPricing = useCallback(async () => {
    setLoading(true);
    try {
      const res = await fetchPointsPricing();
      setBillingEnabled(Boolean(res.billing_enabled));
      setRules(res.items ?? []);
    } catch (err) {
      onFeedback({ ok: false, text: err instanceof Error ? err.message : '加载计费规则失败' });
    } finally {
      setLoading(false);
    }
  }, [onFeedback]);

  useEffect(() => {
    void loadPricing();
  }, [loadPricing]);

  const updateRule = (moduleKey: string, patch: Partial<PointsPricingRule>) => {
    setRules((prev) => prev.map((r) => (r.module_key === moduleKey ? { ...r, ...patch } : r)));
  };

  const handleSave = async () => {
    if (!canManagePoints) return;
    setSaving(true);
    try {
      const res = await updatePointsPricing({
        billing_enabled: billingEnabled,
        rules: rules.map((r) => ({
          module_key: r.module_key,
          display_name: r.display_name,
          cost_points: Math.max(0, Math.round(r.cost_points)),
          unit_desc: r.unit_desc,
          enabled: r.enabled,
          description: r.description,
        })),
      });
      setBillingEnabled(Boolean(res.billing_enabled));
      if (res.items) setRules(res.items);
      await refreshBootstrap();
      onFeedback({ ok: true, text: `已保存积分计费总开关（${billingEnabled ? '已开启' : '已关闭'}）及 ${rules.length} 项模块定价规则` });
    } catch (err) {
      onFeedback({ ok: false, text: err instanceof Error ? err.message : '保存积分计费规则失败' });
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-5">
      <div className={`studio-card rounded-2xl p-5 border ${billingEnabled ? 'border-[var(--status-ok)]' : 'border-[var(--status-warn)]'}`}>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-start gap-3">
            <div className={`flex h-11 w-11 shrink-0 items-center justify-center rounded-xl border ${billingEnabled ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
              <Power className="h-5 w-5" />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <h2 className="text-sm font-semibold text-[var(--text-primary)]">全站积分自动计费总开关</h2>
                <span className={`rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${billingEnabled ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                  {billingEnabled ? '计费已开启' : '免费模式（未计费）'}
                </span>
              </div>
              <p className="mt-1 text-xs text-[var(--text-secondary)]">
                开启后用户提交创作任务将按下方规则预扣积分，失败或取消自动全额退还；关闭时全站免费无感体验。
              </p>
            </div>
          </div>

          <div className="flex items-center gap-3">
            <label className="inline-flex cursor-pointer items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-primary)]">
              <input type="checkbox" disabled={!canManagePoints} checked={billingEnabled} onChange={(e) => setBillingEnabled(e.target.checked)} className="h-4 w-4 accent-[var(--accent)]" />
              <span>{billingEnabled ? '已启用自动扣费' : '开启自动扣费'}</span>
            </label>
            {canManagePoints && (
              <button type="button" disabled={saving || loading} onClick={() => void handleSave()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
                {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
                <span>{saving ? '保存中...' : '保存开关与定价'}</span>
              </button>
            )}
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {[
          { key: 'all', label: `全部功能 (${rules.length})` },
          { key: 'visual', label: '视觉与视频' },
          { key: 'avatar_audio', label: '数字人与音频' },
          { key: 'clip_ops', label: '剪辑与复刻运营' },
        ].map((item) => (
          <button
            key={item.key}
            type="button"
            onClick={() => setCatFilter(item.key)}
            className={`rounded-xl border px-3 py-1.5 text-xs font-medium transition-colors ${
              catFilter === item.key
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
            }`}
          >
            {item.label}
          </button>
        ))}
      </div>

      <div className="studio-card rounded-2xl overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full min-w-[780px] text-left text-xs">
            <thead className="border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] font-semibold text-[var(--text-muted)]">
              <tr>
                <th className="px-4 py-3">AI 模块</th>
                <th className="px-4 py-3">业务分组</th>
                <th className="px-4 py-3">单次消耗积分</th>
                <th className="px-4 py-3">计费单位</th>
                <th className="px-4 py-3">模块计费开关</th>
                <th className="px-4 py-3">说明</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]">
              {loading && rules.length === 0 ? (
                <tr><td colSpan={6} className="px-4 py-10 text-center text-[var(--text-muted)]">正在加载模块定价规则...</td></tr>
              ) : (
                rules
                  .filter((r) => catFilter === 'all' || r.category === catFilter)
                  .map((r) => (
                  <tr key={r.module_key} className="hover:bg-[var(--bg-hover)]">
                    <td className="px-4 py-2.5">
                      <div className="font-semibold text-[var(--text-primary)]">{r.display_name}</div>
                      <div className="font-mono text-[10px] text-[var(--text-muted)]">{r.module_key}</div>
                    </td>
                    <td className="px-4 py-2.5 font-mono text-[11px] text-[var(--text-secondary)]">{r.category}</td>
                    <td className="px-4 py-2.5">
                      <input type="number" min={0} disabled={!canManagePoints} value={r.cost_points} onChange={(e) => updateRule(r.module_key, { cost_points: Number(e.target.value) })} className="studio-input w-24 rounded-lg px-2.5 py-1 font-mono text-xs disabled:opacity-60" />
                    </td>
                    <td className="px-4 py-2.5 text-[var(--text-secondary)]">{r.unit_desc || '次'}</td>
                    <td className="px-4 py-2.5">
                      <label className="inline-flex cursor-pointer items-center gap-1.5">
                        <input type="checkbox" disabled={!canManagePoints} checked={r.enabled} onChange={(e) => updateRule(r.module_key, { enabled: e.target.checked })} className="h-3.5 w-3.5 accent-[var(--accent)]" />
                        <span className={r.enabled ? 'text-[var(--status-ok)]' : 'text-[var(--text-muted)]'}>{r.enabled ? '计费中' : '免费'}</span>
                      </label>
                    </td>
                    <td className="px-4 py-2.5 text-[var(--text-secondary)]">{r.description || '--'}</td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
};
