import React, { useCallback, useState } from 'react';
import { Coins, Lock, Receipt, Sliders, Ticket } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { hasAdminPermission } from '@/pages/admin/adminNav';
import { PointsCardsTab } from './PointsCardsTab';
import { PointsLedgerTab } from './PointsLedgerTab';
import { PointsPricingTab } from './PointsPricingTab';
import { PointsUsersTab } from './PointsUsersTab';

type PointsTabId = 'users' | 'ledger' | 'pricing' | 'cards';

const TABS: Array<{ id: PointsTabId; label: string; icon: React.FC<{ className?: string }> }> = [
  { id: 'users', label: '用户积分账户', icon: Coins },
  { id: 'ledger', label: '积分流水账本', icon: Receipt },
  { id: 'pricing', label: '计费规则与总开关', icon: Sliders },
  { id: 'cards', label: '卡密批次管理', icon: Ticket },
];

/** 后台积分与卡密管理主页面 */
export const AdminPointsPage: React.FC = () => {
  const { user } = useAuth();
  const canManagePoints = hasAdminPermission(user, 'admin:points:manage');
  const canManageCards = hasAdminPermission(user, 'admin:cards:manage');

  const [activeTab, setActiveTab] = useState<PointsTabId>('users');
  const [ledgerUser, setLedgerUser] = useState<{ userId: string; username: string } | null>(null);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  const handleFeedback = useCallback((msg: { ok: boolean; text: string }) => {
    setFeedback(msg);
  }, []);

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="ADMIN · POINTS & CARDS"
        title="积分与卡密"
        subtitle="集中调控全站积分扣费开关、全站 37 项 AI 功能消耗定价、人工调账流水追溯与会员卡密批次生成作废。"
        badge={
          !canManagePoints && !canManageCards ? (
            <span className="inline-flex items-center gap-1 rounded-md border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-warn)]">
              <Lock className="h-3 w-3" />
              <span>只读查看模式</span>
            </span>
          ) : undefined
        }
      />

      <div role="tablist" aria-label="积分与卡密子模块" className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {TABS.map((tab) => {
          const Icon = tab.icon;
          const selected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={selected}
              onClick={() => {
                setActiveTab(tab.id);
                setFeedback(null);
              }}
              className={`inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-xs font-medium transition-colors ${
                selected
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      {feedback && (
        <div className={`rounded-xl border px-4 py-2.5 text-xs ${feedback.ok ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
          {feedback.text}
        </div>
      )}

      {activeTab === 'users' && (
        <PointsUsersTab
          canManagePoints={canManagePoints}
          onViewLedger={(userId, username) => {
            setLedgerUser({ userId, username });
            setActiveTab('ledger');
          }}
          onFeedback={handleFeedback}
        />
      )}
      {activeTab === 'ledger' && (
        <PointsLedgerTab
          filterUser={ledgerUser}
          onClearUserFilter={() => setLedgerUser(null)}
          onFeedback={handleFeedback}
        />
      )}
      {activeTab === 'pricing' && (
        <PointsPricingTab canManagePoints={canManagePoints} onFeedback={handleFeedback} />
      )}
      {activeTab === 'cards' && (
        <PointsCardsTab canManageCards={canManageCards} onFeedback={handleFeedback} />
      )}
    </div>
  );
};

export default AdminPointsPage;
