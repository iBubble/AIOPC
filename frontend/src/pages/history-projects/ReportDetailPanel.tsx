import React, { useEffect, useState } from 'react';
import { Check, Copy, Download, FileText, Trash2 } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import { LineageGraphPanel } from './LineageGraphPanel';
import { formatDateTime, formatDuration, REPORT_TYPE_META, type HistoryReportItem } from './types';
import { ReportPayloadView } from './ReportPayloadView';

interface ReportDetailPanelProps {
  report: HistoryReportItem | null;
  loadingDetail: boolean;
  exporting: boolean;
  deleting: boolean;
  onExportSingleMd: (report: HistoryReportItem) => void;
  onExportSingleMemory: (report: HistoryReportItem) => void;
  onDelete: (id: string) => Promise<void>;
}

export const ReportDetailPanel: React.FC<ReportDetailPanelProps> = ({
  report,
  loadingDetail,
  exporting,
  deleting,
  onExportSingleMd,
  onExportSingleMemory,
  onDelete,
}) => {
  const [copiedJson, setCopiedJson] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  useEffect(() => {
    setConfirmDelete(false);
    setCopiedJson(false);
  }, [report?.id]);

  if (!report) {
    return (
      <div className="studio-card flex min-h-[420px] flex-col items-center justify-center rounded-2xl p-8 text-center">
        <FileText className="h-10 w-10 text-[var(--text-muted)]" />
        <p className="mt-3 text-sm font-medium text-[var(--text-primary)]">报告还原查阅面板</p>
        <p className="mt-1 max-w-sm text-xs text-[var(--text-muted)]">
          从左侧选择任意历史项目报告，即可还原导演思维、角色圣经、逐镜分镜或分析摘要，并支持单条记忆导出。
        </p>
      </div>
    );
  }

  const payload = report.report_payload ?? {};
  const meta = REPORT_TYPE_META[report.report_type] ?? { label: report.report_type, tone: 'accent' as const };

  const handleCopyJson = async () => {
    if (await copyTextToClipboard(JSON.stringify(payload, null, 2))) {
      setCopiedJson(true);
      window.setTimeout(() => setCopiedJson(false), 1800);
    }
  };

  return (
    <div className="studio-card space-y-5 rounded-2xl p-5">
      <div className="flex flex-col gap-3 border-b border-[var(--border-subtle)] pb-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">
              {meta.label}
            </span>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">{report.id}</span>
            {loadingDetail && (
              <span className="text-[11px] text-[var(--text-muted)]">正在同步最新详情...</span>
            )}
          </div>
          <h2 className="mt-2 text-base font-semibold text-[var(--text-primary)]">{report.title}</h2>
          <p className="mt-1 text-xs text-[var(--text-muted)]">
            时长 {formatDuration(report.duration_sec)} · 分辨率 {report.resolution || '--'} · 归档于{' '}
            {formatDateTime(report.created_at)}
          </p>
        </div>

        <div className="flex shrink-0 flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={exporting}
            onClick={() => onExportSingleMemory(report)}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-60"
          >
            <Download className="h-3.5 w-3.5" />
            <span>导出单条记忆 JSON</span>
          </button>
          <button
            type="button"
            disabled={exporting}
            onClick={() => onExportSingleMd(report)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] transition-colors hover:opacity-90 disabled:opacity-60"
          >
            <Download className="h-3.5 w-3.5" />
            <span>Markdown</span>
          </button>
          <button
            type="button"
            onClick={handleCopyJson}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
          >
            {copiedJson ? <Check className="h-3.5 w-3.5 text-[var(--status-ok)]" /> : <Copy className="h-3.5 w-3.5" />}
            <span>{copiedJson ? '已复制 JSON' : '复制 JSON'}</span>
          </button>
          <button
            type="button"
            onClick={() => setConfirmDelete((prev) => !prev)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--status-err)] hover:bg-[var(--status-err-soft)]"
          >
            <Trash2 className="h-3.5 w-3.5" />
            <span>删除</span>
          </button>
        </div>
      </div>

      {confirmDelete && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-4 py-3 text-xs">
          <span className="font-medium text-[var(--status-err)]">
            安全删除二次确认：删除后该历史报告与记忆归档将不可恢复，确认删除「{report.title}」？
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setConfirmDelete(false)}
              className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1 text-xs text-[var(--text-secondary)]"
            >
              取消
            </button>
            <button
              type="button"
              disabled={deleting}
              onClick={() => void onDelete(report.id)}
              className="rounded-lg bg-[var(--status-err)] px-3 py-1 text-xs font-medium text-[var(--accent-fg)] disabled:opacity-60"
            >
              {deleting ? '删除中...' : '确认永久删除'}
            </button>
          </div>
        </div>
      )}

      <LineageGraphPanel
        edges={report.lineage_edges ?? (payload.lineage_edges as HistoryReportItem['lineage_edges']) ?? []}
        nodes={report.lineage_nodes ?? (payload.lineage_nodes as HistoryReportItem['lineage_nodes']) ?? []}
        refId={report.ref_id}
      />

      <ReportPayloadView summary={report.summary} payload={payload} />
    </div>
  );
};
