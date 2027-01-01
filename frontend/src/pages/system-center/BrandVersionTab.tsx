import React, { useEffect, useState } from 'react';
import { CheckCircle2, Info, Loader2, Lock, Palette, Save, Terminal } from 'lucide-react';
import { api } from '@/lib/api';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useAuth } from '@/contexts/AuthContext';
import type { VersionInfo } from './types';

interface BrandVersionTabProps {
  versionInfo: VersionInfo;
}

export const BrandVersionTab: React.FC<BrandVersionTabProps> = ({ versionInfo }) => {
  const { user, bootstrap, refreshBootstrap } = useAuth();
  const isAdmin = user?.role === 'admin';

  const [brandName, setBrandName] = useState(bootstrap.brand_name);
  const [brandSubtitle, setBrandSubtitle] = useState(bootstrap.brand_subtitle);
  const [copyrightText, setCopyrightText] = useState(bootstrap.copyright_text);
  const [rateLimitRpm, setRateLimitRpm] = useState(120);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    setBrandName(bootstrap.brand_name);
    setBrandSubtitle(bootstrap.brand_subtitle);
    setCopyrightText(bootstrap.copyright_text);
  }, [bootstrap.brand_name, bootstrap.brand_subtitle, bootstrap.copyright_text]);

  const handleSave = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!isAdmin) return;
    setSaving(true);
    setFeedback(null);
    try {
      await api.put('/api/v1/system/settings', {
        brand_name: brandName.trim(),
        brand_subtitle: brandSubtitle.trim(),
        copyright_text: copyrightText.trim(),
        rate_limits: { rpm: rateLimitRpm },
      });
      await refreshBootstrap();
      setFeedback({ ok: true, text: '品牌与全局配置已保存，全站导航抬头与页脚版权文案已实时生效。' });
    } catch (err) {
      const msg = err instanceof Error ? err.message : '保存失败，请确认管理员登录状态';
      setFeedback({ ok: false, text: msg });
    } finally {
      setSaving(false);
    }
  };

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane className="lg:col-span-7">
        <section className="studio-card rounded-2xl p-5">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-3.5">
          <div className="flex items-center gap-2">
            <Palette className="h-4 w-4 text-[var(--accent)]" />
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">管理员专属 · 动态品牌与版权设置</h2>
          </div>
          <span className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${isAdmin ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
            {isAdmin ? <CheckCircle2 className="h-3 w-3" /> : <Lock className="h-3 w-3" />}
            <span>{isAdmin ? '管理员已授权（可编辑）' : `当前角色：${user?.role || '访客'}（仅只读）`}</span>
          </span>
        </div>

        <form onSubmit={(e) => void handleSave(e)} className="mt-4 space-y-4">
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-[var(--text-secondary)]">平台品牌名称（即时同步侧栏与页头）</span>
            <input
              disabled={!isAdmin}
              value={brandName}
              onChange={(e) => setBrandName(e.target.value)}
              placeholder="例如：OPC工作站"
              className="studio-input w-full rounded-xl px-3.5 py-2 text-xs disabled:opacity-60"
            />
          </label>
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-[var(--text-secondary)]">品牌副标题</span>
            <input
              disabled={!isAdmin}
              value={brandSubtitle}
              onChange={(e) => setBrandSubtitle(e.target.value)}
              placeholder="例如：新媒体 Agent 智能工作台"
              className="studio-input w-full rounded-xl px-3.5 py-2 text-xs disabled:opacity-60"
            />
          </label>
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-[var(--text-secondary)]">全局版权与备案声明文案</span>
            <input
              disabled={!isAdmin}
              value={copyrightText}
              onChange={(e) => setCopyrightText(e.target.value)}
              placeholder="例如：© 2026 OPC工作站 · 全模态 AI 创作平台"
              className="studio-input w-full rounded-xl px-3.5 py-2 text-xs disabled:opacity-60"
            />
          </label>
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-[var(--text-secondary)]">全局单用户限流阈值（次 / 分钟）</span>
            <input
              type="number"
              min={20}
              max={2000}
              disabled={!isAdmin}
              value={rateLimitRpm}
              onChange={(e) => setRateLimitRpm(Number(e.target.value))}
              className="studio-input w-40 rounded-xl px-3.5 py-2 font-mono text-xs disabled:opacity-60"
            />
          </label>

          {!isAdmin && (
            <div className="flex items-start gap-2 rounded-xl bg-[var(--bg-elevated)] p-3 text-xs text-[var(--text-secondary)]">
              <Info className="mt-0.5 h-4 w-4 shrink-0 text-[var(--accent)]" />
              <span>该配置接口受 RBAC 保护（`PUT /api/v1/system/settings` 仅 `admin` 角色可提交），切换至管理员账号后即可免重启动态更新平台品牌。</span>
            </div>
          )}

          {feedback && (
            <div className={`rounded-xl px-3.5 py-2.5 text-xs ${feedback.ok ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
              {feedback.text}
            </div>
          )}

          <button
            type="submit"
            disabled={!isAdmin || saving}
            className="inline-flex items-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:cursor-not-allowed disabled:opacity-50"
          >
            {saving ? <Loader2 className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />}
            <span>{saving ? '保存并同步全站...' : '保存品牌设置并即时生效'}</span>
          </button>
        </form>
        </section>
      </SplitScrollPane>

      <SplitScrollPane as="aside" className="space-y-4 lg:col-span-5">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
            <Terminal className="h-4 w-4 text-[var(--accent)]" />
            <span>运行环境与版本信息</span>
          </div>
          <dl className="mt-3 grid grid-cols-2 gap-2.5 text-xs">
            {[
              ['平台版本', versionInfo.version],
              ['后端运行时', versionInfo.go_version],
              ['部署架构', versionInfo.arch],
              ['宿主机 CPU', `${versionInfo.cpus} 核`],
            ].map(([k, v]) => (
              <div key={k} className="rounded-xl bg-[var(--bg-elevated)] p-3">
                <dt className="text-[11px] text-[var(--text-muted)]">{k}</dt>
                <dd className="mt-1 font-mono font-semibold text-[var(--text-primary)]">{v}</dd>
              </div>
            ))}
          </dl>
        </div>

        <div className="studio-card rounded-2xl p-5">
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">版本演进日志</h3>
          <div className="mt-3 space-y-3">
            {(versionInfo.changelog ?? []).map((entry) => (
              <div key={entry.version} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
                <div className="flex items-center justify-between font-mono text-xs">
                  <span className="font-semibold text-[var(--accent)]">{entry.version}</span>
                  <span className="text-[var(--text-muted)]">{entry.date}</span>
                </div>
                <ul className="mt-2 list-disc space-y-1 pl-4 text-xs leading-relaxed text-[var(--text-secondary)]">
                  {entry.highlights.map((h) => <li key={h}>{h}</li>)}
                </ul>
              </div>
            ))}
          </div>
        </div>
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
