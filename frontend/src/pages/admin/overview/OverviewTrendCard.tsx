import React from 'react';
import { BarChart3, TrendingUp } from 'lucide-react';
import type { AdminOverviewDailyStat } from '@/types/admin';
import { formatShortDate } from '../api/coreApi';

interface OverviewTrendCardProps {
  stats?: AdminOverviewDailyStat[];
  loading: boolean;
}

/** 最近 7 日平台任务量、积分消耗与新注册趋势卡片 */
export const OverviewTrendCard: React.FC<OverviewTrendCardProps> = ({ stats, loading }) => {
  const list = Array.isArray(stats) ? stats : [];
  const maxTasks = Math.max(1, ...list.map((d) => Number(d.tasks_count || 0)));
  const maxPoints = Math.max(1, ...list.map((d) => Number(d.points_spent || 0)));

  return (
    <section className="studio-card rounded-2xl p-5">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-3.5">
        <div className="flex items-center gap-2">
          <TrendingUp className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">最近 7 日平台运行趋势</h2>
        </div>
        <div className="flex items-center gap-3 text-[11px] text-[var(--text-muted)]">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[var(--accent)]" />
            <span>任务提交量</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[var(--status-ok)]" />
            <span>积分消耗</span>
          </span>
        </div>
      </div>

      {loading && list.length === 0 ? (
        <div className="py-10 text-center text-xs text-[var(--text-muted)]">正在汇总最近 7 日运行趋势...</div>
      ) : list.length === 0 ? (
        <div className="flex flex-col items-center justify-center gap-2 py-10 text-xs text-[var(--text-muted)]">
          <BarChart3 className="h-6 w-6 opacity-40" />
          <span>暂无最近 7 日任务与积分流水数据</span>
        </div>
      ) : (
        <div className="mt-4 space-y-3">
          {list.map((item) => {
            const taskPct = Math.round(((item.tasks_count || 0) / maxTasks) * 100);
            const ptsPct = Math.round(((item.points_spent || 0) / maxPoints) * 100);
            return (
              <div
                key={item.date}
                className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5"
              >
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                  <span className="font-mono font-semibold text-[var(--text-primary)]">
                    {formatShortDate(item.date)}
                    <span className="ml-2 font-normal text-[var(--text-muted)]">{item.date}</span>
                  </span>
                  <div className="flex items-center gap-4 font-mono text-[11px]">
                    <span className="text-[var(--text-secondary)]">
                      任务 <strong className="text-[var(--accent)]">{item.tasks_count ?? 0}</strong>
                    </span>
                    <span className="text-[var(--text-secondary)]">
                      积分 <strong className="text-[var(--status-ok)]">{item.points_spent ?? 0}</strong>
                    </span>
                    {typeof item.new_users === 'number' && (
                      <span className="text-[var(--text-muted)]">新用户 +{item.new_users}</span>
                    )}
                  </div>
                </div>
                <div className="mt-2 grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                  <div className="h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]">
                    <div
                      className="h-full rounded-full bg-[var(--accent)] transition-all"
                      style={{ width: `${Math.max(item.tasks_count > 0 ? 4 : 0, taskPct)}%` }}
                    />
                  </div>
                  <div className="h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]">
                    <div
                      className="h-full rounded-full bg-[var(--status-ok)] transition-all"
                      style={{ width: `${Math.max(item.points_spent > 0 ? 4 : 0, ptsPct)}%` }}
                    />
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
};
