import React, { useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  BarChart3,
  Compass,
  Crown,
  LogIn,
  MessageCircle,
  ShieldCheck,
  UserRound,
} from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { OverviewTab } from './OverviewTab';
import { PlansRedeemTab } from './PlansRedeemTab';
import { ProfileTab } from './ProfileTab';
import { SecurityTab } from './SecurityTab';
import { resolveMemberTab, type MemberTabId } from './types';
import { WechatBindTab } from './WechatBindTab';
import { WorkflowGuideCard } from './WorkflowGuideCard';

const MEMBER_TABS: Array<{
  id: MemberTabId;
  label: string;
  icon: React.FC<{ className?: string }>;
}> = [
  { id: 'profile', label: '个人资料', icon: UserRound },
  { id: 'security', label: '账号安全', icon: ShieldCheck },
  { id: 'overview', label: '使用概览', icon: BarChart3 },
  { id: 'plans', label: '套餐与卡密', icon: Crown },
  { id: 'wechat', label: '客服与微信绑定', icon: MessageCircle },
  { id: 'guides', label: '9 大任务引导', icon: Compass },
];

const MemberCenterPage: React.FC = () => {
  const { user, openAuthModal } = useAuth();
  const [searchParams, setSearchParams] = useSearchParams();
  const hasWechatCallback = Boolean(searchParams.get('wechat_bind_state') || searchParams.get('code'));
  const activeTab: MemberTabId = searchParams.get('tab')
    ? resolveMemberTab(searchParams.get('tab'))
    : hasWechatCallback
      ? 'wechat'
      : 'profile';
  const [overviewRefresh, setOverviewRefresh] = useState(0);

  const switchTab = (tab: MemberTabId) => {
    setSearchParams({ tab }, { replace: true });
  };

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="21 · ACCOUNT & MEMBERSHIP"
        title="会员中心"
        subtitle="一站式管理创作者个人资料、12–128 位强密码会话安全、算力用量概览、四档套餐卡密核销与微信开放平台扫码绑定。"
        badge={
          user ? (
            <span className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
              <Crown className="h-3 w-3" />
              {(user.plan_name || 'FREE').toUpperCase()}
              {typeof user.credits === 'number' ? ` · ${user.credits.toLocaleString()} pts` : ''}
            </span>
          ) : (
            <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--status-warn-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-warn)]">
              未登录访客态
            </span>
          )
        }
        actions={
          !user ? (
            <button
              type="button"
              onClick={() => openAuthModal('login')}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <LogIn className="h-3.5 w-3.5" />
              <span>立即登录账号</span>
            </button>
          ) : undefined
        }
      />

      {!user && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-4 py-3 text-xs text-[var(--accent)]">
          <span>当前处于未登录预览状态，登录后可保存个人资料、修改安全密码、核销卡密及绑定微信。</span>
          <button
            type="button"
            onClick={() => openAuthModal('login')}
            className="rounded-lg bg-[var(--accent)] px-3 py-1 font-medium text-[var(--accent-fg)]"
          >
            去登录 / 注册
          </button>
        </div>
      )}

      {/* 完整 5 子 Tab 导航条 */}
      <div
        role="tablist"
        aria-label="会员中心子视图"
        className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3"
      >
        {MEMBER_TABS.map((tab) => {
          const Icon = tab.icon;
          const selected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={selected}
              onClick={() => switchTab(tab.id)}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${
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

      {activeTab === 'profile' && (
        <ProfileTab onGoSecurity={() => switchTab('security')} onGoWechat={() => switchTab('wechat')} />
      )}
      {activeTab === 'security' && <SecurityTab />}
      {activeTab === 'overview' && <OverviewTab refreshSignal={overviewRefresh} />}
      {activeTab === 'plans' && (
        <PlansRedeemTab onRedeemed={() => setOverviewRefresh((n) => n + 1)} />
      )}
      {activeTab === 'wechat' && <WechatBindTab />}
      {activeTab === 'guides' && <WorkflowGuideCard />}

      {activeTab !== 'guides' && <WorkflowGuideCard compact />}
    </div>
  );
};

export default MemberCenterPage;
