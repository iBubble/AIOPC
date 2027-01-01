import React from 'react';
import { Film, HardDrive, Image as ImageIcon, Mic2, Music, Package, Sparkles } from 'lucide-react';
import { formatBytes, type AssetLibTab, type AssetStats } from './types';

interface StatsOverviewCardsProps {
  stats: AssetStats;
  onSelectTab?: (tab: AssetLibTab) => void;
}

/** 13 素材库顶部 5 统计总览卡片与工作空间存储占用条 */
export const StatsOverviewCards: React.FC<StatsOverviewCardsProps> = ({ stats, onSelectTab }) => {
  const quota = Math.max(1, stats.storage_quota_bytes);
  const usedPct = Math.min(100, Math.round((stats.storage_used_bytes / quota) * 100));

  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-5">
        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-[var(--text-secondary)]">视频资产总量</span>
            <Film className="h-4 w-4 text-[var(--accent)]" />
          </div>
          <div className="mt-2 flex items-baseline gap-2.5">
            <span className="font-mono text-2xl font-semibold text-[var(--text-primary)]">{stats.video_count}</span>
            <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-ok)]">
              <Sparkles className="h-3 w-3" /> 含高清 {stats.hd_video_count}
            </span>
          </div>
          <p className="mt-1 text-[11px] text-[var(--text-muted)]">覆盖超分无水印成片、数字人、AI 视频与本地上传</p>
        </div>

        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-[var(--text-secondary)]">图片资产总量</span>
            <ImageIcon className="h-4 w-4 text-[var(--accent)]" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-[var(--text-primary)]">{stats.image_count}</span>
            <span className="text-xs text-[var(--text-muted)]">张</span>
          </div>
          <p className="mt-1 text-[11px] text-[var(--text-muted)]">包含文生图、多图编辑、电商子图与参考素材</p>
        </div>

        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-[var(--text-secondary)]">音频资产总量</span>
            <Music className="h-4 w-4 text-[var(--accent)]" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-[var(--text-primary)]">{stats.audio_count}</span>
            <span className="text-xs text-[var(--text-muted)]">条</span>
          </div>
          <p className="mt-1 text-[11px] text-[var(--text-muted)]">覆盖 AI 音乐成曲、方言合成、变声干声与本地上传</p>
        </div>

        <button
          type="button"
          onClick={() => onSelectTab?.('voices')}
          className="studio-card rounded-2xl p-4 text-left transition-colors hover:border-[var(--accent-border)]"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-[var(--text-secondary)]">音色库总量</span>
            <Mic2 className="h-4 w-4 text-[var(--accent)]" />
          </div>
          <div className="mt-2 flex flex-wrap items-baseline gap-2">
            <span className="font-mono text-2xl font-semibold text-[var(--text-primary)]">{stats.voice_count}</span>
            <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">
              共享 {stats.shared_voice_count} · 预置 {stats.system_voice_count}
            </span>
          </div>
          <p className="mt-1 text-[11px] text-[var(--text-muted)]">共享音色库与系统预置，数字人 / 音乐实时复用</p>
        </button>

        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-[var(--text-secondary)]">电商套图项目与成片</span>
            <Package className="h-4 w-4 text-[var(--accent)]" />
          </div>
          <div className="mt-2 flex items-baseline gap-2.5">
            <span className="font-mono text-2xl font-semibold text-[var(--text-primary)]">
              {stats.ecommerce_project_count}
            </span>
            <span className="text-xs text-[var(--text-secondary)]">
              套项目 · <span className="font-mono font-semibold text-[var(--accent)]">{stats.ecommerce_image_count}</span> 张成片
            </span>
          </div>
          <p className="mt-1 text-[11px] text-[var(--text-muted)]">按项目四分类归档，支持流式结构化 ZIP 打包下载</p>
        </div>
      </div>

      {/* 空间占用条 */}
      <div className="studio-card flex flex-wrap items-center gap-3 rounded-xl px-4 py-2.5">
        <div className="flex items-center gap-1.5 text-xs font-medium text-[var(--text-secondary)]">
          <HardDrive className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>工作空间存储占用</span>
        </div>
        <div className="h-1.5 flex-1 min-w-[160px] overflow-hidden rounded-full bg-[var(--bg-input)]">
          <div
            className="h-full rounded-full transition-[width]"
            style={{
              width: `${usedPct}%`,
              backgroundColor: usedPct >= 85 ? 'var(--status-warn)' : 'var(--accent)',
            }}
          />
        </div>
        <span className="font-mono text-[11px] text-[var(--text-secondary)]">
          {formatBytes(stats.storage_used_bytes)} / {formatBytes(stats.storage_quota_bytes)}（{usedPct}%）
        </span>
      </div>
    </div>
  );
};
