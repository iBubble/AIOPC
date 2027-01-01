import React, { useCallback, useEffect, useState } from 'react';
import { BarChart3, Coins, Flame, FolderKanban, HardDrive, Layers, RefreshCw } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import { MemberPointsLedgerCard } from './MemberPointsLedgerCard';
import { EMPTY_OVERVIEW, formatBytes, type MemberOverviewData, type ModuleTaskShare } from './types';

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

const MODULE_LABEL_MAP: Record<string, string> = {
  image: '03 图片生成',
  ecommerce: '03 电商套图',
  video: '04 视频生成',
  director: '04 导演台',
  orbit_360: '05 360°商品展示',
  clip: '06 智能剪辑',
  smart_clip: '06 智能剪辑',
  short_ops: '02 短视频运营',
  digital_human: '08 数字人创作',
  music: '09 音乐创作',
  voice: '10 语音实验室',
  upscale: '11 视频高清',
  character_lib: '12 角色资源库',
  analysis: '15 视频分析',
  replica: '16 视频复刻',
  drama: '19 短剧复刻',
  chat: '01 AI 智能助手',
};

interface RawDailyPoint {
  date?: string;
  label?: string;
  points?: number;
  count?: number;
  tasks?: number;
  completed?: number;
}

interface RawModulePoint {
  module?: string;
  label?: string;
  count?: number;
  points?: number;
}

type RawOverviewRes = Partial<MemberOverviewData> & {
  assets?: { total?: number; video?: number; image?: number; audio?: number };
  tasks?: { total?: number; running?: number; completed?: number; failed?: number };
  daily_trend?: RawDailyPoint[];
  module_breakdown?: RawModulePoint[];
};

function normalizeDailyPoints(raw?: RawDailyPoint[]): MemberOverviewData['daily_consumption'] {
  if (!Array.isArray(raw)) return [];
  return raw.map((item) => {
    const rawDate = String(item.date ?? item.label ?? '');
    const shortLabel = item.label || (rawDate.length >= 10 ? rawDate.slice(5) : rawDate);
    const value = Number(item.points ?? item.count ?? item.tasks ?? 0);
    return {
      date: shortLabel || '--',
      label: shortLabel,
      points: Number.isFinite(value) ? value : 0,
      tasks: item.tasks != null ? Number(item.tasks) : undefined,
      completed: item.completed != null ? Number(item.completed) : undefined,
    };
  });
}

function normalizeModuleBreakdown(raw?: RawModulePoint[]): ModuleTaskShare[] {
  if (!Array.isArray(raw)) return [];
  return raw
    .map((item) => {
      const mod = String(item.module ?? 'other');
      const count = Number(item.count ?? item.points ?? 0);
      return {
        module: mod,
        label: item.label || MODULE_LABEL_MAP[mod] || mod,
        count: Number.isFinite(count) ? count : 0,
      };
    })
    .filter((item) => item.count > 0);
}

function normalizeOverview(res: RawOverviewRes): MemberOverviewData {
  const assets = {
    total: Number(res.assets?.total ?? res.assets_count ?? 0),
    video: Number(res.assets?.video ?? 0),
    image: Number(res.assets?.image ?? 0),
    audio: Number(res.assets?.audio ?? 0),
  };
  const tasks = {
    total: Number(res.tasks?.total ?? res.tasks_count ?? 0),
    running: Number(res.tasks?.running ?? 0),
    completed: Number(res.tasks?.completed ?? 0),
    failed: Number(res.tasks?.failed ?? 0),
  };
  const rawDaily = Array.isArray(res.daily_consumption) && res.daily_consumption.length > 0
    ? res.daily_consumption
    : Array.isArray(res.daily_trend)
      ? res.daily_trend
      : [];
  const rawModules = Array.isArray(res.module_breakdown) && res.module_breakdown.length > 0
    ? res.module_breakdown
    : Array.isArray(res.module_distribution)
      ? res.module_distribution
      : [];
  return {
    workspace_id: res.workspace_id,
    tier: res.tier || 'free',
    points_balance: Number(res.points_balance ?? 0),
    points_total_used: Number(res.points_total_used ?? 0),
    storage_used_bytes: Number(res.storage_used_bytes ?? 0),
    storage_quota_bytes: Number(res.storage_quota_bytes ?? 0),
    assets_count: assets.total,
    tasks_count: tasks.total,
    assets,
    tasks,
    chat_sessions: Number(res.chat_sessions ?? 0),
    ecommerce_projects: Number(res.ecommerce_projects ?? 0),
    active_sessions: Number(res.active_sessions ?? 0),
    valid_until: res.valid_until ?? null,
    daily_consumption: normalizeDailyPoints(rawDaily),
    module_distribution: normalizeModuleBreakdown(rawModules),
  };
}

export const OverviewTab: React.FC<OverviewTabProps> = ({ refreshSignal }) => {
  const { user, openAuthModal } = useAuth();
  const [data, setData] = useState<MemberOverviewData>(EMPTY_OVERVIEW);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!user) {
      setData(EMPTY_OVERVIEW);
      setErrorMsg(null);
      setLoading(false);
      return;
    }
    setLoading(true);
    setErrorMsg(null);
    try {
      const res = await api.get<RawOverviewRes>('/api/v1/member/overview');
      if (res && typeof res === 'object') {
        setData(normalizeOverview(res));
      } else {
        setData(EMPTY_OVERVIEW);
      }
    } catch (err) {
      setData(EMPTY_OVERVIEW);
      setErrorMsg(err instanceof Error ? err.message : '加载用量概览失败，请稍后重试。');
    } finally {
      setLoading(false);
    }
  }, [user]);

  useEffect(() => {
    void load();
  }, [load, refreshSignal]);

  const storagePct =
    data.storage_quota_bytes > 0
      ? Math.min(100, Math.round((data.storage_used_bytes / data.storage_quota_bytes) * 100))
      : 0;
  const isTaskTrend = !data.daily_consumption.some((d) => d.points > 0) && data.daily_consumption.some((d) => d.tasks !== undefined);
  const maxDaily = Math.max(1, ...data.daily_consumption.map((d) => d.points));
  const peakDaily = data.daily_consumption.reduce((m, d) => Math.max(m, d.points), 0);
  const distributionItems: ModuleTaskShare[] =
    data.module_distribution.length > 0
      ? data.module_distribution
      : [
          { module: 'video', label: '视频素材', count: data.assets.video },
          { module: 'image', label: '图片素材', count: data.assets.image },
          { module: 'audio', label: '音频素材', count: data.assets.audio },
          { module: 'chat', label: 'AI 助手会话', count: data.chat_sessions },
          { module: 'ecommerce', label: '电商套图项目', count: data.ecommerce_projects },
        ].filter((item) => item.count > 0);
  const totalDist = distributionItems.reduce((sum, item) => sum + item.count, 0);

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
      {!user && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs text-[var(--text-secondary)]">
          <span>请先登录账号以查看您工作空间的实时积分、存储占用与任务执行统计。</span>
          <button
            type="button"
            onClick={() => openAuthModal('login')}
            className="rounded-lg bg-[var(--accent)] px-3 py-1 font-medium text-[var(--accent-fg)]"
          >
            立即登录
          </button>
        </div>
      )}

      {errorMsg && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2.5 text-xs text-[var(--status-err)]">
          <span>获取真实用量概览失败：{errorMsg}</span>
          <button
            type="button"
            onClick={() => void load()}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-err)] px-2.5 py-1 font-medium"
          >
            <RefreshCw className="h-3 w-3" />
            <span>重试</span>
          </button>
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
      <SplitScrollGrid mode="section" maxSectionHeight={560} breakpoint="lg" gap="5">
        <SplitScrollPane className="lg:col-span-7">
          <section className="studio-card rounded-2xl p-5">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-primary)]">
              <BarChart3 className="h-4 w-4 text-[var(--accent)]" />
              <span>
                {data.daily_consumption.length > 0
                  ? isTaskTrend
                    ? '近 7 日任务活跃趋势（次）'
                    : '近 7 日算力消耗趋势（积分）'
                  : '实时任务执行状态汇总'}
              </span>
            </h3>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">
              {data.daily_consumption.length > 0
                ? `峰值 ${peakDaily} ${isTaskTrend ? '次' : 'pts'}`
                : `活跃会话 ${data.active_sessions} 个`}
            </span>
          </div>

          {data.daily_consumption.length > 0 ? (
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
          ) : (
            <div className="space-y-3">
              <div className="grid grid-cols-3 gap-3">
                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-center">
                  <div className="text-[11px] text-[var(--text-muted)]">运行/排队中</div>
                  <div className="mt-1 font-mono text-lg font-bold text-[var(--accent)]">{data.tasks.running}</div>
                </div>
                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-center">
                  <div className="text-[11px] text-[var(--text-muted)]">已完成任务</div>
                  <div className="mt-1 font-mono text-lg font-bold text-[var(--status-ok)]">{data.tasks.completed}</div>
                </div>
                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-center">
                  <div className="text-[11px] text-[var(--text-muted)]">失败任务</div>
                  <div className="mt-1 font-mono text-lg font-bold text-[var(--status-err)]">{data.tasks.failed}</div>
                </div>
              </div>
              <p className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-input)] px-3.5 py-3 text-center text-xs text-[var(--text-muted)]">
                暂无按日汇总的积分流水数据，发起创作任务后将自动累计真实统计。
              </p>
            </div>
          )}
          </section>
        </SplitScrollPane>

        <SplitScrollPane className="lg:col-span-5">
          <section className="studio-card rounded-2xl p-5">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-primary)]">
              <Layers className="h-4 w-4 text-[var(--avatar-accent)]" />
              <span>{data.module_distribution.length > 0 ? '各模块任务分布' : '工作空间资产与业务构成'}</span>
            </h3>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">共 {totalDist} 项</span>
          </div>

          {distributionItems.length > 0 ? (
            <div className="space-y-3">
              {distributionItems.map((item, idx) => {
                const pct = totalDist > 0 ? Math.round((item.count / totalDist) * 100) : 0;
                const color = DIST_COLORS[idx % DIST_COLORS.length];
                return (
                  <div key={item.module} className="space-y-1">
                    <div className="flex items-center justify-between text-xs">
                      <span className="font-medium text-[var(--text-primary)]">{item.label}</span>
                      <span className="font-mono text-[11px] text-[var(--text-muted)]">
                        {item.count} 项 ({pct}%)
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
          ) : (
            <div className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-input)] px-4 py-8 text-center text-xs text-[var(--text-muted)]">
              当前工作空间暂无已归档素材或会话记录（全部为 0）。
            </div>
          )}
          </section>
        </SplitScrollPane>
      </SplitScrollGrid>

      <MemberPointsLedgerCard refreshSignal={refreshSignal} enabled={Boolean(user)} />
    </div>
  );
};
