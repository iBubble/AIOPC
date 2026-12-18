import React, { useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Database, Lock, ShieldCheck } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { hasAdminPermission } from '../adminNav';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { CharactersTab } from './CharactersTab';
import { ASSETS_ADMIN_TABS, type AssetsAdminTab } from './constants';
import { MediaAuditTab } from './MediaAuditTab';
import { MotionsTab } from './MotionsTab';
import { TalkingTemplatesTab } from './TalkingTemplatesTab';
import { VoicesAvatarsTab } from './VoicesAvatarsTab';

/** 后台管理 · 各类全站素材与资产库治理 */
export const AdminAssetsPage: React.FC = () => {
  const { user } = useAuth();
  const canManage = hasAdminPermission(user, 'admin:assets:manage');
  const [searchParams, setSearchParams] = useSearchParams();
  const rawTab = searchParams.get('tab') as AssetsAdminTab | null;
  const activeTab: AssetsAdminTab =
    rawTab && ASSETS_ADMIN_TABS.some((t) => t.id === rawTab) ? rawTab : 'media';
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  const switchTab = (tab: AssetsAdminTab) => {
    setFeedback(null);
    setSearchParams({ tab }, { replace: true });
  };

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="ADMIN · MEDIA & ASSETS"
        title="各类素材与公共资产库"
        subtitle="跨工作空间审查媒体资产与引用清理，集中治理角色姿态服饰、动作白模审核、共享音色、公共主播与口播动效模板。"
        badge={
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            <Database className="h-3 w-3" />5 大资产治理区
          </span>
        }
        actions={
          <span
            className={`inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs font-medium ${
              canManage ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
            }`}
          >
            {canManage ? <ShieldCheck className="h-3.5 w-3.5" /> : <Lock className="h-3.5 w-3.5" />}
            <span>{canManage ? '可编辑治理' : '仅查看模式（只读）'}</span>
          </span>
        }
      />

      <div role="tablist" aria-label="素材库管理子模块" className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {ASSETS_ADMIN_TABS.map((tab) => {
          const active = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => switchTab(tab.id)}
              className={`inline-flex items-center gap-2 rounded-xl border px-3.5 py-2 text-xs font-medium transition-colors ${
                active
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <span>{tab.label}</span>
              <span className="hidden font-mono text-[10px] opacity-75 md:inline">{tab.hint}</span>
            </button>
          );
        })}
      </div>

      <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

      {activeTab === 'media' && <MediaAuditTab canManage={canManage} onFeedback={setFeedback} />}
      {activeTab === 'characters' && <CharactersTab canManage={canManage} onFeedback={setFeedback} />}
      {activeTab === 'motions' && <MotionsTab canManage={canManage} onFeedback={setFeedback} />}
      {activeTab === 'voices-avatars' && <VoicesAvatarsTab canManage={canManage} onFeedback={setFeedback} />}
      {activeTab === 'talking' && <TalkingTemplatesTab canManage={canManage} onFeedback={setFeedback} />}
    </div>
  );
};

export default AdminAssetsPage;
