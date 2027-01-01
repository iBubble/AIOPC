import React from 'react';
import { CheckSquare, Clock, Film, Monitor, Square } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import {
  formatDateTime,
  formatDuration,
  REPORT_TYPE_META,
  type HistoryReportItem,
} from './types';

interface ReportListPanelProps {
  reports: HistoryReportItem[];
  loading: boolean;
  selectedId: string | null;
  checkedIds: Set<string>;
  onSelect: (report: HistoryReportItem) => void;
  onToggleCheck: (id: string) => void;
}

function getToneClasses(tone: 'accent' | 'ok' | 'avatar' | 'warn'): string {
  if (tone === 'ok') {
    return 'bg-[var(--status-ok-soft)] text-[var(--status-ok)] border-[var(--border-subtle)]';
  }
  if (tone === 'avatar') {
    return 'bg-[var(--avatar-surface)] text-[var(--avatar-accent)] border-[var(--avatar-border)]';
  }
  if (tone === 'warn') {
    return 'bg-[var(--status-warn-soft)] text-[var(--status-warn)] border-[var(--border-subtle)]';
  }
  return 'bg-[var(--accent-soft)] text-[var(--accent)] border-[var(--accent-border)]';
}

export const ReportListPanel: React.FC<ReportListPanelProps> = ({
  reports,
  loading,
  selectedId,
  checkedIds,
  onSelect,
  onToggleCheck,
}) => {
  if (loading) {
    return (
      <div className="space-y-3">
        {[1, 2, 3].map((idx) => (
          <div
            key={idx}
            className="studio-card h-28 animate-pulse rounded-2xl p-4"
            aria-hidden="true"
          >
            <div className="h-3 w-24 rounded bg-[var(--bg-elevated)]" />
            <div className="mt-3 h-4 w-3/4 rounded bg-[var(--bg-elevated)]" />
            <div className="mt-2 h-3 w-full rounded bg-[var(--bg-elevated)]" />
          </div>
        ))}
      </div>
    );
  }

  if (reports.length === 0) {
    return (
      <div className="studio-card flex flex-col items-center justify-center rounded-2xl px-6 py-14 text-center">
        <Film className="h-8 w-8 text-[var(--text-muted)]" />
        <p className="mt-3 text-sm font-medium text-[var(--text-primary)]">暂无匹配的历史项目报告</p>
        <p className="mt-1 text-xs text-[var(--text-muted)]">
          请调整筛选类型或关键词，或在短剧工坊 / 视频分析模块生成新的拆解记录。
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {reports.map((report) => {
        const meta = REPORT_TYPE_META[report.report_type] ?? {
          label: report.report_type,
          tone: 'accent' as const,
        };
        const isSelected = report.id === selectedId;
        const isChecked = checkedIds.has(report.id);

        return (
          <div
            key={report.id}
            role="button"
            tabIndex={0}
            onClick={() => onSelect(report)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                onSelect(report);
              }
            }}
            className={`studio-card group cursor-pointer rounded-2xl p-4 transition-all ${
              isSelected
                ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]'
                : 'hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)]'
            }`}
          >
            <div className="flex items-start gap-3">
              <button
                type="button"
                aria-label={isChecked ? '取消勾选此报告' : '勾选此报告'}
                onClick={(e) => {
                  e.stopPropagation();
                  onToggleCheck(report.id);
                }}
                className="mt-0.5 shrink-0 text-[var(--text-muted)] transition-colors hover:text-[var(--accent)]"
              >
                {isChecked ? (
                  <CheckSquare className="h-4 w-4 text-[var(--accent)]" />
                ) : (
                  <Square className="h-4 w-4" />
                )}
              </button>

              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span
                    className={`inline-flex items-center rounded-md border px-2 py-0.5 text-[11px] font-medium ${getToneClasses(meta.tone)}`}
                  >
                    {meta.label}
                  </span>
                  <span className="font-mono text-[11px] text-[var(--text-muted)]">
                    {formatDateTime(report.created_at)}
                  </span>
                </div>

                <h3 className="mt-2 line-clamp-1 text-sm font-semibold text-[var(--text-primary)]">
                  {report.title}
                </h3>

                {report.summary && (
                  <p className="mt-1.5 line-clamp-2 text-xs leading-relaxed text-[var(--text-secondary)]">
                    {report.summary}
                  </p>
                )}

                <div className="mt-3 flex flex-wrap items-center gap-3 text-[11px] text-[var(--text-muted)]">
                  <span className="inline-flex items-center gap-1 font-mono">
                    <Clock className="h-3 w-3" />
                    {formatDuration(report.duration_sec)}
                  </span>
                  <span className="inline-flex items-center gap-1 font-mono">
                    <Monitor className="h-3 w-3" />
                    {report.resolution || '--'}
                  </span>
                  <span className="truncate font-mono opacity-80">{report.id}</span>
                </div>
                <GenerationTimingBar
                  startedAt={report.started_at}
                  finishedAt={report.finished_at}
                  generationDurationMs={report.generation_duration_ms}
                  variant="compact"
                />
              </div>
            </div>
          </div>
        );
      })}
    </div>
  );
};
