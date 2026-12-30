import React, { useCallback, useEffect, useState } from 'react';
import { Lock, RefreshCw, ScrollText, Search } from 'lucide-react';
import type { AuditLogItem } from '@/types/admin';
import { fetchAuditLogs } from '../api/coreApi';
import { OverviewAuditTable } from './OverviewAuditTable';

interface OverviewAuditSectionProps {
  canViewAudit: boolean;
  recentAudits?: AuditLogItem[];
}

const RESOURCE_OPTIONS = [
  { value: '', label: '全部资源类型' },
  { value: 'user', label: '用户 (user)' },
  { value: 'role', label: '角色权限 (role)' },
  { value: 'points', label: '积分账本 (points)' },
  { value: 'activation_code', label: '会员卡密 (activation_code)' },
  { value: 'settings', label: '系统设置 (settings)' },
  { value: 'model_provider', label: '大模型渠道 (model_provider)' },
  { value: 'prompt', label: '提示词库 (prompt)' },
  { value: 'asset', label: '公共素材 (asset)' },
];

/** 管理后台操作审计日志检索与分页区块 */
export const OverviewAuditSection: React.FC<OverviewAuditSectionProps> = ({ canViewAudit, recentAudits }) => {
  const [items, setItems] = useState<AuditLogItem[]>(recentAudits ?? []);
  const [total, setTotal] = useState(recentAudits?.length ?? 0);
  const [page, setPage] = useState(1);
  const [q, setQ] = useState('');
  const [action, setAction] = useState('');
  const [resourceType, setResourceType] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [pageSize, setPageSize] = useState(15);

  const loadAudits = useCallback(async (targetPage: number) => {
    if (!canViewAudit) return;
    setLoading(true);
    setError('');
    try {
      const res = await fetchAuditLogs({
        page: targetPage,
        page_size: pageSize,
        q: q.trim() || undefined,
        action: action.trim() || undefined,
        resource_type: resourceType || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载审计日志失败');
    } finally {
      setLoading(false);
    }
  }, [canViewAudit, pageSize, q, action, resourceType]);

  useEffect(() => {
    if (canViewAudit) {
      void loadAudits(page);
    } else if (recentAudits) {
      setItems(recentAudits);
      setTotal(recentAudits.length);
    }
  }, [canViewAudit, page, loadAudits, recentAudits]);

  return (
    <section className="studio-card rounded-2xl overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] px-5 py-4">
        <div className="flex items-center gap-2">
          <ScrollText className="h-4 w-4 text-[var(--accent)]" />
          <div>
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">管理操作审计日志</h2>
            <p className="text-[11px] text-[var(--text-muted)]">全量记录管理员敏感配置、权限变更与调账操作</p>
          </div>
        </div>
        {!canViewAudit && (
          <span className="inline-flex items-center gap-1 rounded-full border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--status-warn)]">
            <Lock className="h-3 w-3" />
            <span>缺少 admin:audit:view（仅展示近期摘要）</span>
          </span>
        )}
      </div>

      {canViewAudit && (
        <form
          onSubmit={(ev) => {
            ev.preventDefault();
            setPage(1);
            void loadAudits(1);
          }}
          className="flex flex-wrap items-center gap-2.5 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-5 py-3"
        >
          <div className="relative min-w-[200px] flex-1">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="搜索操作人、摘要或资源 ID..." className="studio-input w-full rounded-xl py-1.5 pl-8 pr-3 text-xs" />
          </div>
          <input value={action} onChange={(e) => setAction(e.target.value)} placeholder="动作过滤，如 user.create" className="studio-input w-44 rounded-xl px-3 py-1.5 text-xs" />
          <select value={resourceType} onChange={(e) => { setResourceType(e.target.value); setPage(1); }} className="studio-input rounded-xl px-3 py-1.5 text-xs">
            {RESOURCE_OPTIONS.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
          </select>
          <button type="submit" disabled={loading} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            <span>查询</span>
          </button>
        </form>
      )}

      {error && (
        <div className="mx-5 mt-3 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2 text-xs text-[var(--status-err)]">
          {error}
        </div>
      )}

      <OverviewAuditTable
        items={items}
        total={total}
        page={page}
        pageSize={pageSize}
        loading={loading}
        canViewAudit={canViewAudit}
        onPageChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />
    </section>
  );
};
