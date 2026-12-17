import React, { useEffect, useState } from 'react';
import { BarChart3, Coins, Flame, FolderKanban, HardDrive, Layers } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { api } from '@/lib/api';
import { FALLBACK_OVERVIEW, formatBytes, type MemberOverviewData } from './types';

interface OverviewTabProps {
  refreshSignal: number;
}

const DIST_COLORS = [
  'var(--accent)',
  'var(--avatar-accent)',
  'var(--status-ok)',
  'var(--status-warn)',
  'var(--accent-hover)',
];

export const OverviewTab: React.FC<OverviewTabProps> = ({ refreshSignal }) => {
  const { user } = useAuth();
  const [data, setData] = useState<MemberOverviewData>(FALLBACK_OVERVIEW);
  const [loading, setLoading] = useState(true);
  const [isFallback, setIsFallback] = useState(false);

  useEffect(() => {
    let active = true;
    const load = async () => {
      setLoading(true);
      try {
        const res = await api.get<Partial<MemberOverviewData>>('/api/v1/member/overview');
        if (active && res && typeof res.points_balance === 'number') {
          setData({
            ...FALLBACK_OVERVIEW,
            ...res,
            daily_consumption:
              Array.isArray(res.daily_consumption) && res.daily_consumption.length > 0
                ? res.daily_consumption
                : FALLBACK_OVERVIEW.daily_consumption,
            module_distribution:
              Array.isArray(res.module_distribution) && res.module_distribution.length > 0
                ? res.module_distribution
                : FALLBACK_OVERVIEW.module_distribution,
          });
          setIsFallback(false);
        } else if (active) {
          setIsFallback(true);
        }
      } catch {
        if (active) setIsFallback(true);
      } finally {
        if (active) setLoading(false);
      }
    };
    void load();
    return () => {
      active = false;
    };
  }, [refreshSignal, user?.id]);

  const storagePct = Math.min(
    100,
    Math.round(((data.storage_used_bytes || 0) / Math.max(1, data.storage_quota_bytes || 1)) * 100),
  );
  const maxDaily = Math.max(1, ...data.daily_consumption.map((d) => d.points));
  const totalDist = Math.max(1, data.module_distribution.reduce((sum, item) => sum + item.count, 0));

  const chartW = 420;
  const chartH = 160;
  const padX = 24;
  const padTop = 18;
  const plotH = 108;
  const stepX = (chartW - padX * 2) / Math.max(1, data.daily_consumption.length);
  const linePoints = data.daily_consumption
    .map((pt, idx) => {
      const cx = padX + idx * stepX + stepX / 2;
      const cy = padTop + plotH - (pt.points / maxDaily) * plotH;
      return `${cx.toFixed(1)},${cy.toFixed(1)}`;
    })
    .join(' ');

  return (
    <div className="space-y-5">
      {isFallback && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--status-warn-soft)] px-3.5 py-2 text-xs text-[var(--status-warn)]">
          当前为示例用量概览数据；登录并连接后端概览接口后将自动展示您的实时积分与存储统计。
        </div>
      )}

      {/* 顶部 4 项核心统计卡 */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-[var(--text-muted)]">
            <span>剩余算力积分</span>
            <Coins className="h-4 w-4 text-[var(--accent)]" />
          </div>
          <div className="mt-2 font-mono text-2xl font-bold text-[var(--text-primary)]">
            {loading ? '...' : data.points_balance.toLocaleString()}
          </div>
          <div className="mt-1 text-[11px] text-[var(--status-ok)]">当前档位：{data.tier.toUpperCase()}</div>
        </div>

        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-[var(--text-muted)]">
            <span>累计已用积分</span>
            <Flame className="h-4 w-4 text-[var(--status-warn)]" />
          </div>
          <div className="mt-2 font-mono text-2xl font-bold text-[var(--text-primary)]">
            {loading ? '...' : data.points_total_used.toLocaleString()}
          </div>
          <div className="mt-1 text-[11px] text-[var(--text-muted)]">含视频、图像与数字人推理消耗</div>
        </div>

        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-[var(--text-muted)]">
            <span>工作空间存储占用</span>
            <HardDrive className="h-4 w-4 text-[var(--avatar-accent)]" />
          </div>
          <div className="mt-2 font-mono text-lg font-bold text-[var(--text-primary)]">
            {formatBytes(data.storage_used_bytes)}
            <span className="text-xs font-normal text-[var(--text-muted)]">
              {' '}
              / {formatBytes(data.storage_quota_bytes)}
            </span>
          </div>
          <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[var(--bg-input)]">
            <div
              className="h-full rounded-full transition-all"
              style={{
                width: `${storagePct}%`,
                backgroundColor: storagePct > 85 ? 'var(--status-err)' : 'var(--accent)',
              }}
            />
          </div>
        </div>

        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-[var(--text-muted)]">
            <span>素材资产 / 生成任务</span>
            <FolderKanban className="h-4 w-4 text-[var(--status-ok)]" />
          </div>
          <div className="mt-2 font-mono text-2xl font-bold text-[var(--text-primary)]">
            {data.assets_count}
            <span className="mx-1.5 text-sm font-normal text-[var(--text-muted)]">/</span>
            {data.tasks_count}
          </div>
          <div className="mt-1 text-[11px] text-[var(--text-muted)]">已归档素材数 · 累计执行任务数</div>
        </div>
      </div>

      {/* 双主题纯 SVG/CSS 响应式图表区 */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <section className="studio-card rounded-2xl p-5 lg:col-span-7">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-primary)]">
              <BarChart3 className="h-4 w-4 text-[var(--accent)]" />
              <span>近 7 日算力消耗趋势（积分）</span>
            </h3>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">峰值 {maxDaily} pts</span>
          </div>

          <svg viewBox={`0 0 ${chartW} ${chartH}`} className="h-48 w-full" role="img" aria-label="近 7 日算力消耗趋势图">
            {[0, 0.5, 1].map((ratio) => {
              const y = padTop + plotH - ratio * plotH;
              return (
                <line
                  key={ratio}
                  x1={padX}
                  x2={chartW - padX}
                  y1={y}
                  y2={y}
                  stroke="var(--border-subtle)"
                  strokeDasharray="3 3"
                  strokeWidth="1"
                />
              );
            })}
            {data.daily_consumption.map((pt, idx) => {
              const barW = Math.min(26, stepX * 0.48);
              const barH = Math.max(4, (pt.points / maxDaily) * plotH);
              const x = padX + idx * stepX + (stepX - barW) / 2;
              const y = padTop + plotH - barH;
              return (
                <g key={pt.date}>
                  <rect x={x} y={y} width={barW} height={barH} rx="5" fill="var(--accent-soft)" stroke="var(--accent-border)" />
                  <text x={x + barW / 2} y={y - 5} textAnchor="middle" fill="var(--text-muted)" fontSize="9" fontFamily="monospace">
                    {pt.points}
                  </text>
                  <text x={x + barW / 2} y={chartH - 8} textAnchor="middle" fill="var(--text-muted)" fontSize="10" fontFamily="monospace">
                    {pt.date}
                  </text>
                </g>
              );
            })}
            <polyline fill="none" stroke="var(--accent)" strokeWidth="2" points={linePoints} />
          </svg>
        </section>

        <section className="studio-card rounded-2xl p-5 lg:col-span-5">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-primary)]">
              <Layers className="h-4 w-4 text-[var(--avatar-accent)]" />
              <span>各模块任务分布</span>
            </h3>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">共 {totalDist} 次</span>
          </div>

          <div className="space-y-3">
            {data.module_distribution.map((item, idx) => {
              const pct = Math.round((item.count / totalDist) * 100);
              const color = DIST_COLORS[idx % DIST_COLORS.length];
              return (
                <div key={item.module} className="space-y-1">
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-medium text-[var(--text-primary)]">{item.label}</span>
                    <span className="font-mono text-[11px] text-[var(--text-muted)]">
                      {item.count} 次 ({pct}%)
                    </span>
                  </div>
                  <div className="h-2 w-full overflow-hidden rounded-full bg-[var(--bg-input)]">
                    <div
                      className="h-full rounded-full transition-all"
                      style={{ width: `${pct}%`, backgroundColor: color }}
                    />
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      </div>
    </div>
  );
};
