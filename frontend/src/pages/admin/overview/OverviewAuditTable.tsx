import React, { useState } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import type { AuditLogItem } from '@/types/admin';
import { AdminPagination, formatDateTime } from '../api/coreApi';

interface OverviewAuditTableProps {
  items: AuditLogItem[];
  total: number;
  page: number;
  pageSize: number;
  loading: boolean;
  canViewAudit: boolean;
  onPageChange: (page: number) => void;
  onPageSizeChange?: (size: number) => void;
}

/** 审计日志表格（支持展开查看详细 JSON 快照） */
export const OverviewAuditTable: React.FC<OverviewAuditTableProps> = ({
  items,
  total,
  page,
  pageSize,
  loading,
  canViewAudit,
  onPageChange,
  onPageSizeChange,
}) => {
  const [expandedId, setExpandedId] = useState<string | null>(null);

  return (
    <>
      {canViewAudit && (
        <AdminPagination
          position="top"
          page={page}
          pageSize={pageSize}
          total={total}
          loading={loading}
          onPageChange={onPageChange}
          onPageSizeChange={onPageSizeChange}
        />
      )}
      <div className="overflow-x-auto">
        <table className="w-full min-w-[760px] text-left text-xs">
          <thead className="border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] font-semibold text-[var(--text-muted)]">
            <tr>
              <th className="px-4 py-2.5">时间</th>
              <th className="px-4 py-2.5">操作人 / IP</th>
              <th className="px-4 py-2.5">动作编码</th>
              <th className="px-4 py-2.5">资源对象</th>
              <th className="px-4 py-2.5">变更摘要</th>
              <th className="px-4 py-2.5 text-right">详情</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {items.length === 0 ? (
              <tr>
                <td colSpan={6} className="px-4 py-10 text-center text-[var(--text-muted)]">
                  {loading ? '正在检索审计日志...' : '暂无符合条件的审计日志记录'}
                </td>
              </tr>
            ) : (
              items.map((log) => {
                const expanded = expandedId === log.id;
                const hasDetail = Boolean(log.detail && Object.keys(log.detail).length > 0);
                return (
                  <React.Fragment key={log.id}>
                    <tr className="hover:bg-[var(--bg-hover)] transition-colors">
                      <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[11px] text-[var(--text-secondary)]">
                        {formatDateTime(log.created_at)}
                      </td>
                      <td className="px-4 py-2.5">
                        <div className="font-medium text-[var(--text-primary)]">{log.operator_username || '--'}</div>
                        {log.client_ip && <div className="font-mono text-[10px] text-[var(--text-muted)]">{log.client_ip}</div>}
                      </td>
                      <td className="whitespace-nowrap px-4 py-2.5">
                        <span className="rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
                          {log.action}
                        </span>
                      </td>
                      <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[11px] text-[var(--text-secondary)]">
                        {log.resource_type}
                        {log.resource_id ? ` · ${log.resource_id}` : ''}
                      </td>
                      <td className="px-4 py-2.5 text-[var(--text-primary)]">{log.summary || '--'}</td>
                      <td className="whitespace-nowrap px-4 py-2.5 text-right">
                        {hasDetail ? (
                          <button
                            type="button"
                            onClick={() => setExpandedId(expanded ? null : log.id)}
                            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                          >
                            {expanded ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
                            <span>JSON</span>
                          </button>
                        ) : (
                          <span className="text-[11px] text-[var(--text-muted)]">--</span>
                        )}
                      </td>
                    </tr>
                    {expanded && hasDetail && (
                      <tr className="bg-[var(--bg-input)]">
                        <td colSpan={6} className="px-4 py-3">
                          <pre className="overflow-x-auto rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 font-mono text-[11px] text-[var(--text-secondary)]">
                            {JSON.stringify(log.detail, null, 2)}
                          </pre>
                        </td>
                      </tr>
                    )}
                  </React.Fragment>
                );
              })
            )}
          </tbody>
        </table>
      </div>
      {canViewAudit && (
        <AdminPagination
          page={page}
          pageSize={pageSize}
          total={total}
          loading={loading}
          onPageChange={onPageChange}
          onPageSizeChange={onPageSizeChange}
        />
      )}
    </>
  );
};
