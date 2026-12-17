import React from 'react';
import { CheckSquare, Search } from 'lucide-react';
import { AUDIO_FILTERS, IMAGE_FILTERS, VIDEO_FILTERS } from './types';

interface AssetFilterToolbarProps {
  tab: 'videos' | 'images' | 'audio';
  sourceFilter: string;
  onSourceChange: (id: string) => void;
  keyword: string;
  onKeywordChange: (kw: string) => void;
  onSelectAll: () => void;
}

/** 视频、图片与音频资产子筛选胶囊、关键词搜索与全选当前工具条 */
export const AssetFilterToolbar: React.FC<AssetFilterToolbarProps> = ({
  tab,
  sourceFilter,
  onSourceChange,
  keyword,
  onKeywordChange,
  onSelectAll,
}) => {
  const subFilters = tab === 'videos' ? VIDEO_FILTERS : tab === 'audio' ? AUDIO_FILTERS : IMAGE_FILTERS;

  return (
    <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-3.5">
      <div className="flex flex-wrap items-center gap-1.5">
        {subFilters.map((f) => (
          <button
            key={f.id}
            type="button"
            onClick={() => onSourceChange(f.id)}
            className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
              sourceFilter === f.id
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
            }`}
          >
            {f.label}
          </button>
        ))}
      </div>
      <div className="flex items-center gap-2">
        <div className="relative w-56">
          <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-[var(--text-muted)]" />
          <input
            value={keyword}
            onChange={(e) => onKeywordChange(e.target.value)}
            placeholder="搜索文件名或资产 ID..."
            className="studio-input w-full rounded-xl py-1.5 pl-8 pr-3 text-xs"
          />
        </div>
        <button
          type="button"
          onClick={onSelectAll}
          className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          <CheckSquare className="h-3.5 w-3.5" /> 全选当前
        </button>
      </div>
    </div>
  );
};
