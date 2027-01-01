import React from 'react';
import { History, Settings, Terminal } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useAuth } from '@/contexts/AuthContext';
import type { VersionInfo } from '@/pages/system-center/types';
import { hasAdminPermission } from '../adminNav';

interface VersionChangelogTabProps {
  versionInfo: VersionInfo;
}

/** 后台系统中心 · 运行环境与版本演进日志只读视图 */
export const VersionChangelogTab: React.FC<VersionChangelogTabProps> = ({ versionInfo }) => {
  const navigate = useNavigate();
  const { user, bootstrap } = useAuth();
  const canViewSettings = hasAdminPermission(user, 'admin:settings:view');

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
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
            ].map(([label, val]) => (
              <div key={label} className="rounded-xl bg-[var(--bg-elevated)] p-3">
                <dt className="text-[11px] text-[var(--text-muted)]">{label}</dt>
                <dd className="mt-1 font-mono font-semibold text-[var(--text-primary)]">{val}</dd>
              </div>
            ))}
          </dl>
        </div>

        <div className="studio-card space-y-3 rounded-2xl p-5 text-xs">
          <div className="font-semibold text-[var(--text-primary)]">当前平台品牌配置摘要</div>
          <div className="space-y-1.5 rounded-xl bg-[var(--bg-elevated)] p-3 text-[var(--text-secondary)]">
            <div>品牌名称：<strong className="text-[var(--text-primary)]">{bootstrap.brand_name}</strong></div>
            <div>品牌副标：{bootstrap.brand_subtitle}</div>
            <div className="truncate">版权声明：{bootstrap.copyright_text}</div>
          </div>
          {canViewSettings && (
            <button
              type="button"
              onClick={() => navigate('/admin/settings')}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
            >
              <Settings className="h-3.5 w-3.5 text-[var(--accent)]" />
              <span>前往「系统设置」修改品牌白标</span>
            </button>
          )}
        </div>
      </SplitScrollPane>

      <SplitScrollPane className="lg:col-span-7">
        <section className="studio-card rounded-2xl p-5">
        <div className="flex items-center gap-2 border-b border-[var(--border-subtle)] pb-3 text-sm font-semibold text-[var(--text-primary)]">
          <History className="h-4 w-4 text-[var(--accent)]" />
          <span>版本演进日志（Changelog）</span>
        </div>
        <div className="mt-4 space-y-3">
          {(versionInfo.changelog ?? []).map((entry) => (
            <div key={entry.version} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4">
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
        </section>
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
