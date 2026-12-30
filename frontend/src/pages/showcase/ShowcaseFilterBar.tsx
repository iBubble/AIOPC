import React from 'react';
import { Film, Image as ImageIcon, Layers, Music2, Search } from 'lucide-react';
import type { ShowcaseKindFilter, ShowcaseWaveKey, ShowcaseWaveSummary } from './types';

interface ShowcaseFilterBarProps {
  waves: Record<string, ShowcaseWaveSummary>;
  activeWave: ShowcaseWaveKey;
  activeKind: ShowcaseKindFilter;
  keyword: string;
  matchedCount: number;
  onWaveChange: (wave: ShowcaseWaveKey) => void;
  onKindChange: (kind: ShowcaseKindFilter) => void;
  onKeywordChange: (val: string) => void;
}

const KIND_OPTIONS: { id: ShowcaseKindFilter; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { id: 'all', label: '全部类型', icon: Layers },
  { id: 'video', label: '视频成片', icon: Film },
  { id: 'image', label: '高清图片', icon: ImageIcon },
  { id: 'audio', label: '音频歌曲', icon: Music2 },
  { id: 'doc', label: '报告/工程包', icon: Layers },
];

export const ShowcaseFilterBar: React.FC<ShowcaseFilterBarProps> = ({
  waves,
  activeWave,
  activeKind,
  keyword,
  matchedCount,
  onWaveChange,
  onKindChange,
  onKeywordChange,
}) => {
  const waveEntries: { key: ShowcaseWaveKey; title: string; summary?: ShowcaseWaveSummary }[] = [
    { key: 'wave_a', title: 'Wave A · 视觉导演与 @ 引用', summary: waves.wave_a },
    { key: 'wave_b', title: 'Wave B · 口播/电商/数字人/图库', summary: waves.wave_b },
    { key: 'wave_c', title: 'Wave C · 智能剪辑 v2/深度/2K', summary: waves.wave_c },
  ];

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        {waveEntries.map(({ key, title, summary }) => {
          const selected = activeWave === key;
          return (
            <button
              key={key}
              type="button"
              onClick={() => onWaveChange(selected ? 'all' : key)}
              className={`flex flex-col items-start rounded-xl border p-4 text-left transition-colors ${
                selected
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] hover:border-[var(--border-strong)]'
              }`}
            >
              <div className="flex w-full items-center justify-between gap-2">
                <span className="text-xs font-semibold text-[var(--accent)]">
                  {summary?.milestone || key.toUpperCase()} · {summary?.version || 'v2.0'}
                </span>
                <span className="rounded-md bg-[var(--status-ok-soft)] px-2 py-0.5 text-[10px] font-medium text-[var(--status-ok)]">
                  {summary?.artifacts_count ?? 0} 项 / {summary?.files_count ?? 0} 文件
                </span>
              </div>
              <div className="mt-1.5 text-sm font-semibold text-[var(--text-primary)]">{title}</div>
              <div className="mt-1 text-[11px] text-[var(--text-muted)]">全本地算力实测通过 · 点击按波次筛选</div>
            </button>
          );
        })}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3">
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => onWaveChange('all')}
            className={`rounded-lg px-2.5 py-1.5 text-xs font-medium transition-colors ${
              activeWave === 'all'
                ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
            }`}
          >
            全部波次
          </button>
          <div className="mx-1 h-4 w-px bg-[var(--border-subtle)]" />
          {KIND_OPTIONS.map(({ id, label, icon: Icon }) => (
            <button
              key={id}
              type="button"
              onClick={() => onKindChange(id)}
              className={`inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs font-medium transition-colors ${
                activeKind === id
                  ? 'border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              <span>{label}</span>
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2.5">
          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input
              type="text"
              value={keyword}
              onChange={(e) => onKeywordChange(e.target.value)}
              placeholder="筛选名称 / 接口 / 文件名..."
              className="w-56 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] py-1.5 pl-8 pr-3 text-xs text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:border-[var(--accent)] focus:outline-none"
            />
          </div>
          <span className="font-mono text-xs text-[var(--text-muted)]">共 {matchedCount} 项</span>
        </div>
      </div>
    </div>
  );
};
