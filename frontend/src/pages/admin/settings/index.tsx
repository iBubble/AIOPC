import React, { useCallback, useEffect, useState } from 'react';
import { Loader2, Lock, RefreshCw, Save } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { hasAdminPermission } from '@/pages/admin/adminNav';
import { fetchSystemSettings, updateSystemSettings, type SystemSettingsPayload } from '../api/coreApi';
import { BrandingSettingsCard } from './BrandingSettingsCard';
import { NavSwitchesMatrixCard } from './NavSwitchesMatrixCard';
import { PolicySecurityCard } from './PolicySecurityCard';
import { EMPTY_SYSTEM_SETTINGS, normalizeSystemSettings } from './settingsDefaults';

/** 后台系统设置与前台导航显隐控制页面 */
export const AdminSettingsPage: React.FC = () => {
  const { user, refreshBootstrap } = useAuth();
  const canManage = hasAdminPermission(user, 'admin:settings:manage');

  const [draft, setDraft] = useState<SystemSettingsPayload>(EMPTY_SYSTEM_SETTINGS);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  const loadSettings = useCallback(async () => {
    setLoading(true);
    try {
      const res = await fetchSystemSettings();
      setDraft(normalizeSystemSettings(res));
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '加载系统设置失败' });
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadSettings();
  }, [loadSettings]);

  const handleSave = async () => {
    if (!canManage) return;
    setSaving(true);
    setFeedback(null);
    try {
      const updated = await updateSystemSettings({
        branding: draft.branding,
        registration_policy: draft.registration_policy,
        rate_limits: draft.rate_limits,
        security_policy: draft.security_policy,
        nav_switches: draft.nav_switches,
      });
      setDraft(normalizeSystemSettings(updated));
      await refreshBootstrap();
      setFeedback({ ok: true, text: '系统设置已保存，品牌文案、注册策略与前台导航模块显隐已即时生效。' });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '保存系统设置失败' });
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="ADMIN · SYSTEM SETTINGS"
        title="系统设置"
        subtitle="集中治理平台白标品牌、开放注册、密码与限流安全策略，以及创作者工作台 21 个导航模块的显隐开关。"
        badge={
          !canManage ? (
            <span className="inline-flex items-center gap-1 rounded-md border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-warn)]">
              <Lock className="h-3 w-3" />
              <span>只读查看模式</span>
            </span>
          ) : undefined
        }
        actions={
          <div className="flex items-center gap-2">
            <button type="button" disabled={loading} onClick={() => void loadSettings()} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]">
              <RefreshCw className={`h-3.5 w-3.5 text-[var(--accent)] ${loading ? 'animate-spin' : ''}`} />
              <span>重新读取</span>
            </button>
            {canManage && (
              <button type="button" disabled={saving || loading} onClick={() => void handleSave()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
                {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
                <span>{saving ? '保存并同步中...' : '保存全部设置并生效'}</span>
              </button>
            )}
          </div>
        }
      />

      {feedback && (
        <div className={`rounded-xl border px-4 py-2.5 text-xs ${feedback.ok ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
          {feedback.text}
        </div>
      )}

      <BrandingSettingsCard branding={draft.branding} canManage={canManage} onChange={(branding) => setDraft((p) => ({ ...p, branding }))} />
      <PolicySecurityCard
        registration={draft.registration_policy}
        security={draft.security_policy}
        rateLimits={draft.rate_limits}
        canManage={canManage}
        onChangeRegistration={(registration_policy) => setDraft((p) => ({ ...p, registration_policy }))}
        onChangeSecurity={(security_policy) => setDraft((p) => ({ ...p, security_policy }))}
        onChangeRateLimits={(rate_limits) => setDraft((p) => ({ ...p, rate_limits }))}
      />
      <NavSwitchesMatrixCard navSwitches={draft.nav_switches} canManage={canManage} onChange={(nav_switches) => setDraft((p) => ({ ...p, nav_switches }))} />
    </div>
  );
};

export default AdminSettingsPage;
