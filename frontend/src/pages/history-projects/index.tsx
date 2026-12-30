import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { RefreshCw, Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { downloadHistoryExport } from './exportUtils';
import { HistoryToolbar } from './HistoryToolbar';
import { ReportDetailPanel } from './ReportDetailPanel';
import { ReportListPanel } from './ReportListPanel';
import type { HistoryReportItem, HistoryReportType } from './types';

function extractReportList(data: unknown): HistoryReportItem[] {
  if (Array.isArray(data)) return data as HistoryReportItem[];
  if (data && typeof data === 'object' && Array.isArray((data as { items?: unknown }).items)) {
    return (data as { items: HistoryReportItem[] }).items;
  }
  return [];
}

const HistoryProjectsPage: React.FC = () => {
  const navigate = useNavigate();
  const [reports, setReports] = useState<HistoryReportItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [filterType, setFilterType] = useState<HistoryReportType>('all');
  const [keyword, setKeyword] = useState('');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [checkedIds, setCheckedIds] = useState<Set<string>>(new Set());
  const [exporting, setExporting] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [notice, setNotice] = useState<{ tone: 'ok' | 'warn' | 'err'; text: string } | null>(null);

  const fetchReportDetail = useCallback(async (id: string) => {
    setDetailLoading(true);
    try {
      const [detail, lineage] = await Promise.all([
        api.get<HistoryReportItem>(`/api/v1/history/reports/${encodeURIComponent(id)}`),
        api
          .get<{ lineage_edges?: HistoryReportItem['lineage_edges']; lineage_nodes?: HistoryReportItem['lineage_nodes'] }>(
            `/api/v1/history/reports/${encodeURIComponent(id)}/lineage`,
          )
          .catch(() => null),
      ]);
      if (detail?.id) {
        setReports((prev) =>
          prev.map((item) =>
            item.id === detail.id
              ? {
                  ...item,
                  ...detail,
                  lineage_edges: lineage?.lineage_edges ?? detail.lineage_edges,
                  lineage_nodes: lineage?.lineage_nodes ?? detail.lineage_nodes,
                }
              : item,
          ),
        );
      }
    } catch (err) {
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '拉取历史报告详情失败' });
    } finally {
      setDetailLoading(false);
    }
  }, []);

  const loadReports = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/history/reports', {
        query: { report_type: filterType === 'all' ? undefined : filterType, q: keyword.trim() || undefined },
      });
      const list = extractReportList(res);
      setReports(list);
      let nextSelected: string | null = null;
      setSelectedId((prev) => {
        nextSelected = prev && list.some((r) => r.id === prev) ? prev : list[0]?.id ?? null;
        return nextSelected;
      });
      if (nextSelected) {
        void fetchReportDetail(nextSelected);
      }
    } catch (err) {
      setReports([]);
      setSelectedId(null);
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '加载历史项目报告列表失败，请确认登录状态' });
    } finally {
      setLoading(false);
    }
  }, [fetchReportDetail, filterType, keyword]);

  useEffect(() => {
    const timer = window.setTimeout(() => void loadReports(), 150);
    return () => window.clearTimeout(timer);
  }, [loadReports]);

  useAuthRefresh(() => void loadReports());

  const filteredReports = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return reports.filter((r) => {
      if (filterType !== 'all' && r.report_type !== filterType) return false;
      return !q || `${r.title} ${r.summary ?? ''} ${r.id}`.toLowerCase().includes(q);
    });
  }, [reports, filterType, keyword]);

  const selectedReport = useMemo(
    () => filteredReports.find((r) => r.id === selectedId) ?? reports.find((r) => r.id === selectedId) ?? null,
    [filteredReports, reports, selectedId],
  );

  const handleSelectReport = async (report: HistoryReportItem) => {
    setSelectedId(report.id);
    await fetchReportDetail(report.id);
  };

  const toggleCheck = (id: string) =>
    setCheckedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  const handleSelectAll = () => {
    const visible = filteredReports.map((r) => r.id);
    const allChecked = visible.length > 0 && visible.every((id) => checkedIds.has(id));
    setCheckedIds(allChecked ? new Set() : new Set(visible));
  };

  const handleInvert = () =>
    setCheckedIds((prev) => new Set(filteredReports.filter((r) => !prev.has(r.id)).map((r) => r.id)));

  const handleExport = async (format: 'md' | 'jsonl' | 'memory', explicitIds?: string[]) => {
    const ids = explicitIds ?? (checkedIds.size > 0 ? Array.from(checkedIds) : filteredReports.map((r) => r.id));
    if (ids.length === 0) return setNotice({ tone: 'warn', text: '当前没有可导出的报告条目。' });
    setExporting(true);
    try {
      const res = await downloadHistoryExport(format, ids);
      setNotice({ tone: res.ok ? 'ok' : 'err', text: res.message });
    } finally {
      setExporting(false);
    }
  };

  const handleDelete = async (id: string) => {
    setDeleting(true);
    try {
      await api.delete(`/api/v1/history/reports/${encodeURIComponent(id)}`);
      let nextSelected: string | null = null;
      setReports((prev) => {
        const next = prev.filter((item) => item.id !== id);
        setSelectedId((cur) => {
          nextSelected = cur === id ? next[0]?.id ?? null : cur;
          return nextSelected;
        });
        return next;
      });
      if (nextSelected && nextSelected !== selectedId) {
        void fetchReportDetail(nextSelected);
      }
      setCheckedIds((prev) => {
        const next = new Set(prev);
        next.delete(id);
        return next;
      });
      setNotice({ tone: 'ok', text: '历史报告已永久删除。' });
    } catch (err) {
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '删除失败，请稍后重试。' });
    } finally {
      setDeleting(false);
    }
  };

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="17 · HISTORY & MEMORY EXPORT"
        title="历史项目"
        subtitle="统一归档与检索短剧拆解、视频分析与提示词提取报告，支持结构化还原查阅、单条记忆导出与智能体 JSONL 打包。"
        badge={
          <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--status-ok-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-ok)]">
            已同步 {reports.length} 条归档
          </span>
        }
        actions={
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => navigate('/showcase')}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] hover:opacity-90"
            >
              <Sparkles className="h-3.5 w-3.5" />
              <span>v2.0 成品展厅</span>
            </button>
            <button
              type="button"
              onClick={() => void loadReports()}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              <span>刷新归档</span>
            </button>
          </div>
        }
      />

      {notice && (
        <div
          className={`flex items-center justify-between rounded-xl border border-[var(--border-subtle)] px-4 py-2.5 text-xs ${
            notice.tone === 'ok'
              ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
              : notice.tone === 'warn'
                ? 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
                : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
          }`}
        >
          <span>{notice.text}</span>
          <button type="button" onClick={() => setNotice(null)} className="ml-4 underline">
            关闭
          </button>
        </div>
      )}

      <HistoryToolbar
        filterType={filterType}
        keyword={keyword}
        checkedCount={checkedIds.size}
        totalCount={filteredReports.length}
        exporting={exporting}
        onFilterChange={setFilterType}
        onKeywordChange={setKeyword}
        onSelectAll={handleSelectAll}
        onInvertSelection={handleInvert}
        onExportMd={() => void handleExport('md')}
        onExportJsonl={() => void handleExport('jsonl')}
      />

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <section className="lg:col-span-5">
          <ReportListPanel
            reports={filteredReports}
            loading={loading}
            selectedId={selectedId}
            checkedIds={checkedIds}
            onSelect={(r) => void handleSelectReport(r)}
            onToggleCheck={toggleCheck}
          />
        </section>
        <section className="lg:col-span-7">
          <ReportDetailPanel
            report={selectedReport}
            loadingDetail={detailLoading}
            exporting={exporting}
            deleting={deleting}
            onExportSingleMd={(r) => void handleExport('md', [r.id])}
            onExportSingleMemory={(r) => void handleExport('memory', [r.id])}
            onDelete={handleDelete}
          />
        </section>
      </div>
    </div>
  );
};

export default HistoryProjectsPage;
