import React from 'react';
import { CheckSquare, Database, Download, FileCode2, Search } from 'lucide-react';
import type { HistoryReportType } from './types';

const FILTER_OPTIONS: Array<{ id: HistoryReportType; label: string }> = [
  { id: 'all', label: '全部报告' },
  { id: 'drama_decompose', label: '短剧拆解' },
  { id: 'video_analysis', label: '视频分析' },
  { id: 'video_replica', label: '视频复刻' },
  { id: 'prompt_extract', label: '提示词提取' },
];

interface HistoryToolbarProps {
  filterType: HistoryReportType;
  keyword: string;
  checkedCount: number;
  totalCount: number;
  exporting: boolean;
  onFilterChange: (next: HistoryReportType) => void;
  onKeywordChange: (next: string) => void;
  onSelectAll: () => void;
  onInvertSelection: () => void;
  onExportMd: () => void;
  onExportJsonl: () => void;
}

export const HistoryToolbar: React.FC<HistoryToolbarProps> = ({
  filterType,
  keyword,
  checkedCount,
  totalCount,
  exporting,
  onFilterChange,
  onKeywordChange,
  onSelectAll,
  onInvertSelection,
  onExportMd,
  onExportJsonl,
}) => (
  <div className="studio-card space-y-3 rounded-2xl p-4">
    <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
      <div className="flex flex-wrap items-center gap-1.5">
        {FILTER_OPTIONS.map((opt) => {
          const active = filterType === opt.id;
          return (
            <button
              key={opt.id}
              type="button"
              onClick={() => onFilterChange(opt.id)}
              className={`rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors ${
                active
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              {opt.label}
            </button>
          );
        })}
      </div>

      <div className="relative w-full md:w-72">
        <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
        <input
          type="text"
          value={keyword}
          onChange={(e) => onKeywordChange(e.target.value)}
          placeholder="搜索报告标题、摘要或 ID..."
          className="studio-input w-full rounded-lg py-1.5 pr-3 pl-8 text-xs"
        />
      </div>
    </div>

    <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-3">
      <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--text-secondary)]">
        <button
          type="button"
          onClick={onSelectAll}
          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
        >
          <CheckSquare className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>全选 / 取消</span>
        </button>
        <button
          type="button"
          onClick={onInvertSelection}
          className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          反选
        </button>
        <span className="inline-flex items-center gap-1 font-mono text-[11px] text-[var(--text-muted)]">
          <Database className="h-3.5 w-3.5" />
          已选 {checkedCount} / {totalCount} 条
        </span>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          disabled={exporting}
          onClick={onExportMd}
          className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60"
        >
          <Download className="h-3.5 w-3.5" />
          <span>批量下载阅读版 Markdown (.md)</span>
        </button>
        <button
          type="button"
          disabled={exporting}
          onClick={onExportJsonl}
          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] hover:bg-[var(--bg-hover)] disabled:opacity-60"
        >
          <FileCode2 className="h-3.5 w-3.5" />
          <span>批量下载智能体训练 JSONL (.jsonl)</span>
        </button>
      </div>
    </div>
  </div>
);
