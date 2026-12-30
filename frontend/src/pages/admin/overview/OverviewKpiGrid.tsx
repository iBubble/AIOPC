import React from 'react';
import { Activity, Coins, Cpu, FolderKanban, Loader2, Power, Users } from 'lucide-react';
import { formatBytes, type AdminOverviewData } from '../api/coreApi';

interface OverviewKpiGridProps {
  data: AdminOverviewData | null;
  loading: boolean;
  canManagePoints?: boolean;
  togglingBilling?: boolean;
  onToggleBilling?: () => void;
}

/** 总览页核心 KPI 五联卡：用户、任务、素材存储、积分计费与 NPU 算力概览 */
export const OverviewKpiGrid: React.FC<OverviewKpiGridProps> = ({
  data,
  loading,
  canManagePoints = false,
  togglingBilling = false,
  onToggleBilling,
}) => {
  const npuCount = data?.npu_count ?? 6;
  const srvorOnline = data?.srvor_online;
  const billingEnabled = Boolean(data?.points_billing_enabled);

  const cards = [
    {
      key: 'users',
      label: '平台用户总览',
      value: loading && !data ? '--' : (data?.users_total ?? 0).toLocaleString(),
      sub: `启用账号 ${(data?.users_active ?? 0).toLocaleString()} 人`,
      icon: Users,
      badge: '用户规模',
      badgeClass: 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]',
    },
    {
      key: 'tasks',
      label: '全站异步任务',
      value: loading && !data ? '--' : (data?.tasks_total ?? 0).toLocaleString(),
      sub: `运行 ${data?.tasks_running ?? 0} · 成功 ${data?.tasks_completed ?? 0} · 失败 ${data?.tasks_failed ?? 0}`,
      icon: Activity,
      badge: (data?.tasks_running ?? 0) > 0 ? '队列运行中' : '队列空闲',
      badgeClass:
        (data?.tasks_running ?? 0) > 0
          ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
          : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]',
    },
    {
      key: 'assets',
      label: '媒体资产与存储',
      value: loading && !data ? '--' : (data?.assets_total ?? 0).toLocaleString(),
      sub: `总占用 ${formatBytes(data?.storage_used_bytes)}`,
      icon: FolderKanban,
      badge: '统一素材库',
      badgeClass: 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]',
    },
    {
      key: 'points',
      label: '全站积分总余额',
      value: loading && !data ? '--' : (data?.points_total_balance ?? 0).toLocaleString(),
      sub: `今日累计消耗 ${(data?.points_consumed_today ?? 0).toLocaleString()} pts`,
      icon: Coins,
      badge: billingEnabled ? '计费已开启' : '计费已关闭',
      badgeClass: billingEnabled
        ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
        : 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]',
    },
    {
      key: 'compute',
      label: 'SRVOR 算力底座',
      value: `${npuCount} × NPU`,
      sub: srvorOnline === undefined ? '正在探测本机算力底座' : srvorOnline ? '本机全模态引擎在线' : '本机推理节点离线或待机',
      icon: Cpu,
      badge: srvorOnline ? '算力在线' : '离线/待检',
      badgeClass: srvorOnline
        ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
        : 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]',
    },
  ];

  return (
    <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-5">
      {cards.map((card) => {
        const Icon = card.icon;
        return (
          <div key={card.key} className="studio-card rounded-2xl p-4 flex flex-col justify-between gap-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 text-xs font-medium text-[var(--text-secondary)]">
                <span className="flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--accent)]">
                  <Icon className="h-3.5 w-3.5" />
                </span>
                <span>{card.label}</span>
              </div>
              {card.key === 'points' && canManagePoints && onToggleBilling ? (
                <button
                  type="button"
                  role="switch"
                  aria-checked={billingEnabled}
                  disabled={togglingBilling || (loading && !data)}
                  onClick={onToggleBilling}
                  title={billingEnabled ? '点击关闭全站积分计费（切换为限免模式）' : '点击开启全站积分计费'}
                  className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[10px] font-semibold transition-all cursor-pointer disabled:opacity-50 ${
                    billingEnabled
                      ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)] hover:brightness-95'
                      : 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)] hover:brightness-95'
                  }`}
                >
                  {togglingBilling ? (
                    <Loader2 className="h-3 w-3 animate-spin" />
                  ) : (
                    <Power className="h-3 w-3" />
                  )}
                  <span>{billingEnabled ? '计费已开启 · 关闭' : '计费已关闭 · 开启'}</span>
                </button>
              ) : (
                <span className={`rounded-full border px-2 py-0.5 text-[10px] font-medium ${card.badgeClass}`}>
                  {card.badge}
                </span>
              )}
            </div>

            <div>
              <div className="font-mono text-2xl font-semibold tracking-tight text-[var(--text-primary)]">
                {card.value}
              </div>
              <div className="mt-1 truncate text-xs text-[var(--text-muted)]" title={card.sub}>
                {card.sub}
              </div>
            </div>
          </div>
        );
      })}
    </div>
  );
};
