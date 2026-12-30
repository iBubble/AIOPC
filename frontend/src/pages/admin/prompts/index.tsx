import React, { useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { BookMarked, Lock, ShieldCheck } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { hasAdminPermission } from '../adminNav';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { PROMPT_ADMIN_TABS, type PromptAdminTab } from './constants';
import { DirectorPacksTab } from './DirectorPacksTab';
import { DirectorScriptsTab } from './DirectorScriptsTab';
import { MasterPromptsTab } from './MasterPromptsTab';
import { PromptCraftTab } from './PromptCraftTab';

/** 后台管理 · 提示词、全局导演包与导演分镜模板治理 */
export const AdminPromptsPage: React.FC = () => {
  const { user } = useAuth();
  const canManage = hasAdminPermission(user, 'admin:prompts:manage');
  const [searchParams, setSearchParams] = useSearchParams();
  const rawTab = searchParams.get('tab') as PromptAdminTab | null;
  const activeTab: PromptAdminTab =
    rawTab && PROMPT_ADMIN_TABS.some((t) => t.id === rawTab) ? rawTab : 'templates';
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  const switchTab = (tab: PromptAdminTab) => {
    setFeedback(null);
    setSearchParams({ tab }, { replace: true });
  };

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="ADMIN · PROMPT ASSETS"
        title="提示词与导演资产管理"
        subtitle="集中维护全平台大师多模态提示词库、全局与工作空间导演包、影视导演分镜模板及表演与运镜技法库。"
        badge={
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            <BookMarked className="h-3 w-3" />4 大提示词资产库
          </span>
        }
        actions={
          <span
            className={`inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs font-medium ${
              canManage ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
            }`}
          >
            {canManage ? <ShieldCheck className="h-3.5 w-3.5" /> : <Lock className="h-3.5 w-3.5" />}
            <span>{canManage ? '可编辑管理' : '仅查看模式（只读）'}</span>
          </span>
        }
      />

      <div role="tablist" aria-label="提示词管理子模块" className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {PROMPT_ADMIN_TABS.map((tab) => {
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

      {activeTab === 'templates' && <MasterPromptsTab canManage={canManage} onFeedback={setFeedback} />}
      {activeTab === 'packs' && <DirectorPacksTab canManage={canManage} onFeedback={setFeedback} />}
      {activeTab === 'director-scripts' && <DirectorScriptsTab canManage={canManage} onFeedback={setFeedback} />}
      {activeTab === 'craft' && <PromptCraftTab canManage={canManage} onFeedback={setFeedback} />}
    </div>
  );
};

export default AdminPromptsPage;
