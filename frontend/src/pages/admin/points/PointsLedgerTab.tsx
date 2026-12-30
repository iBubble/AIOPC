import React, { useCallback, useEffect, useState } from 'react';
import { RefreshCw, Search, X } from 'lucide-react';
import {
  AdminPagination,
  fetchPointsLedger,
  formatDateTime,
  getLedgerTypeMeta,
  LEDGER_TYPE_OPTIONS,
  type PointsLedgerItem,
} from '../api/coreApi';

interface PointsLedgerTabProps {
  filterUser?: { userId: string; username: string } | null;
  onClearUserFilter: () => void;
  onFeedback: (msg: { ok: boolean; text: string }) => void;
}

/** Tab 2：全站积分变动流水账本 */
export const PointsLedgerTab: React.FC<PointsLedgerTabProps> = ({
  filterUser,
  onClearUserFilter,
  onFeedback,
}) => {
  const [items, setItems] = useState<PointsLedgerItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [q, setQ] = useState('');
  const [changeType, setChangeType] = useState('');
  const [loading, setLoading] = useState(true);
  const [pageSize, setPageSize] = useState(15);

  const loadLedger = useCallback(async (targetPage: number) => {
    setLoading(true);
    try {
      const res = await fetchPointsLedger({
        page: targetPage,
        page_size: pageSize,
        user_id: filterUser?.userId || undefined,
        change_type: changeType || undefined,
        q: q.trim() || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      onFeedback({ ok: false, text: err instanceof Error ? err.message : '加载积分流水账本失败' });
    } finally {
      setLoading(false);
    }
  }, [pageSize, filterUser?.userId, changeType, q, onFeedback]);

  useEffect(() => {
    void loadLedger(page);
  }, [page, loadLedger]);

  return (
    <div className="space-y-4">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          setPage(1);
          void loadLedger(1);
        }}
        className="studio-card flex flex-wrap items-center gap-2.5 rounded-2xl p-3.5"
      >
        <div className="relative min-w-[200px] flex-1">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="搜索用户名、原因或关联单号..." className="studio-input w-full rounded-xl py-1.5 pl-8 pr-3 text-xs" />
        </div>
        <select value={changeType} onChange={(e) => { setChangeType(e.target.value); setPage(1); }} className="studio-input rounded-xl px-3 py-1.5 text-xs">
          {LEDGER_TYPE_OPTIONS.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
        </select>
        {filterUser && (
          <span className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-medium text-[var(--accent)]">
            <span>限定用户：{filterUser.username}</span>
            <button type="button" onClick={() => { onClearUserFilter(); setPage(1); }} aria-label="清除用户筛选">
              <X className="h-3.5 w-3.5" />
            </button>
          </span>
        )}
        <button type="submit" disabled={loading} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-1.5 text-xs font-medium text-[var(--text-primary)]">
          <RefreshCw className={`h-3.5 w-3.5 text-[var(--accent)] ${loading ? 'animate-spin' : ''}`} />
          <span>查询流水</span>
        </button>
      </form>

      <div className="studio-card rounded-2xl overflow-hidden">
        <AdminPagination
          position="top"
          page={page}
          pageSize={pageSize}
          total={total}
          loading={loading}
          onPageChange={setPage}
          onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
        />
        <div className="overflow-x-auto">
          <table className="w-full min-w-[820px] text-left text-xs">
            <thead className="border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] font-semibold text-[var(--text-muted)]">
              <tr>
                <th className="px-4 py-3">流水时间</th>
                <th className="px-4 py-3">用户</th>
                <th className="px-4 py-3">变动类型</th>
                <th className="px-4 py-3">积分变动</th>
                <th className="px-4 py-3">变动后余额</th>
                <th className="px-4 py-3">关联对象</th>
                <th className="px-4 py-3">变动原因</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-10 text-center text-[var(--text-muted)]">
                    {loading ? '正在加载积分账本...' : '暂无符合条件的积分流水记录'}
                  </td>
                </tr>
              ) : (
                items.map((item) => {
                  const typeMeta = getLedgerTypeMeta(item.change_type);
                  const positive = item.delta >= 0;
                  return (
                    <tr key={item.id} className="hover:bg-[var(--bg-hover)] transition-colors">
                      <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[11px] text-[var(--text-secondary)]">
                        {formatDateTime(item.created_at)}
                      </td>
                      <td className="px-4 py-2.5 font-medium text-[var(--text-primary)]">
                        {item.username || item.user_id}
                      </td>
                      <td className="px-4 py-2.5 whitespace-nowrap">
                        <span className={`inline-flex rounded-full border px-2 py-0.5 text-[11px] font-medium ${typeMeta.className}`}>
                          {typeMeta.label}
                        </span>
                      </td>
                      <td className={`px-4 py-2.5 font-mono font-semibold whitespace-nowrap ${positive ? 'text-[var(--status-ok)]' : 'text-[var(--status-err)]'}`}>
                        {positive ? `+${item.delta.toLocaleString()}` : item.delta.toLocaleString()}
                      </td>
                      <td className="px-4 py-2.5 font-mono font-medium text-[var(--text-primary)]">
                        {item.balance_after.toLocaleString()} pts
                      </td>
                      <td className="px-4 py-2.5 font-mono text-[11px] text-[var(--text-muted)]">
                        {item.ref_type ? `${item.ref_type}:${item.ref_id || '--'}` : '--'}
                      </td>
                      <td className="px-4 py-2.5 text-[var(--text-secondary)]">{item.reason || '--'}</td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
        <AdminPagination
          page={page}
          pageSize={pageSize}
          total={total}
          loading={loading}
          onPageChange={setPage}
          onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
        />
      </div>
    </div>
  );
};
