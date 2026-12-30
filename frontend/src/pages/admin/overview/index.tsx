import React, { useCallback, useEffect, useState } from 'react';
import { RefreshCw, ShieldCheck } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { hasAdminPermission } from '@/pages/admin/adminNav';
import { fetchAdminOverview, updatePointsPricing, type AdminOverviewData } from '../api/coreApi';
import { OverviewAuditSection } from './OverviewAuditSection';
import { OverviewKpiGrid } from './OverviewKpiGrid';
import { OverviewTrendCard } from './OverviewTrendCard';

/** 后台管理总览与审计页面 */
export const AdminOverviewPage: React.FC = () => {
  const { user, refreshBootstrap } = useAuth();
  const canViewAudit = hasAdminPermission(user, 'admin:audit:view');
  const canManagePoints = hasAdminPermission(user, 'admin:points:manage');

  const [overview, setOverview] = useState<AdminOverviewData | null>(null);
  const [loading, setLoading] = useState(true);
  const [togglingBilling, setTogglingBilling] = useState(false);
  const [error, setError] = useState('');
  const [feedback, setFeedback] = useState('');

  const loadOverview = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const data = await fetchAdminOverview();
      setOverview(data);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载平台总览指标失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadOverview();
  }, [loadOverview]);

  const handleToggleBilling = useCallback(async () => {
    if (!overview || !canManagePoints || togglingBilling) return;
    const nextEnabled = !overview.points_billing_enabled;
    setTogglingBilling(true);
    setError('');
    setFeedback('');
    try {
      const res = await updatePointsPricing({ billing_enabled: nextEnabled, rules: [] });
      const actual = Boolean(res.billing_enabled);
      setOverview((prev) => (prev ? { ...prev, points_billing_enabled: actual } : prev));
      await refreshBootstrap();
      setFeedback(actual ? '已开启全站积分自动计费模式' : '已关闭全站积分计费（前台切换为限免展示）');
      void loadOverview();
    } catch (err) {
      setError(err instanceof Error ? err.message : '切换全站积分计费开关失败');
    } finally {
      setTogglingBilling(false);
    }
  }, [overview, canManagePoints, togglingBilling, refreshBootstrap, loadOverview]);

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="ADMIN · OVERVIEW & AUDIT"
        title="总览与审计"
        subtitle="实时观测平台用户规模、异步任务队列健康度、存储与积分账本总览，并检索全量后台审计日志。"
        badge={
          <span className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            <ShieldCheck className="h-3 w-3" />
            <span>admin:overview:view</span>
          </span>
        }
        actions={
          <button
            type="button"
            disabled={loading}
            onClick={() => void loadOverview()}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50 transition-colors"
          >
            <RefreshCw className={`h-3.5 w-3.5 text-[var(--accent)] ${loading ? 'animate-spin' : ''}`} />
            <span>刷新总览</span>
          </button>
        }
      />

      {error && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-4 py-2.5 text-xs text-[var(--status-err)]">
          {error}
        </div>
      )}

      {feedback && (
        <div className="rounded-xl border border-[var(--status-ok)] bg-[var(--status-ok-soft)] px-4 py-2.5 text-xs text-[var(--status-ok)]">
          {feedback}
        </div>
      )}

      <OverviewKpiGrid
        data={overview}
        loading={loading}
        canManagePoints={canManagePoints}
        togglingBilling={togglingBilling}
        onToggleBilling={() => void handleToggleBilling()}
      />
      <OverviewTrendCard stats={overview?.daily_stats} loading={loading} />
      <OverviewAuditSection canViewAudit={canViewAudit} recentAudits={overview?.recent_audits} />
    </div>
  );
};

export default AdminOverviewPage;
