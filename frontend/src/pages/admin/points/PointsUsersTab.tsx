import React, { useCallback, useEffect, useState } from 'react';
import { Coins, History, RefreshCw, Search } from 'lucide-react';
import {
  AdminPagination,
  fetchPointsUsers,
  formatDateTime,
  getTierLabel,
  getUserStatusMeta,
  type PointsUserAccount,
} from '../api/coreApi';
import { AdjustPointsModal } from './AdjustPointsModal';

interface PointsUsersTabProps {
  canManagePoints: boolean;
  onViewLedger: (userId: string, username: string) => void;
  onFeedback: (msg: { ok: boolean; text: string }) => void;
}

/** Tab 1：全站用户积分账户余额与调账入口 */
export const PointsUsersTab: React.FC<PointsUsersTabProps> = ({
  canManagePoints,
  onViewLedger,
  onFeedback,
}) => {
  const [items, setItems] = useState<PointsUserAccount[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [q, setQ] = useState('');
  const [loading, setLoading] = useState(true);
  const [adjusting, setAdjusting] = useState<PointsUserAccount | null>(null);
  const [pageSize, setPageSize] = useState(15);

  const loadUsers = useCallback(async (targetPage: number) => {
    setLoading(true);
    try {
      const res = await fetchPointsUsers({ page: targetPage, page_size: pageSize, q: q.trim() || undefined });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      onFeedback({ ok: false, text: err instanceof Error ? err.message : '加载用户积分账户失败' });
    } finally {
      setLoading(false);
    }
  }, [pageSize, q, onFeedback]);

  useEffect(() => {
    void loadUsers(page);
  }, [page, loadUsers]);

  return (
    <div className="space-y-4">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          setPage(1);
          void loadUsers(1);
        }}
        className="studio-card flex flex-wrap items-center gap-2.5 rounded-2xl p-3.5"
      >
        <div className="relative min-w-[220px] flex-1">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="搜索用户名或昵称..." className="studio-input w-full rounded-xl py-1.5 pl-8 pr-3 text-xs" />
        </div>
        <button type="submit" disabled={loading} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]">
          <RefreshCw className={`h-3.5 w-3.5 text-[var(--accent)] ${loading ? 'animate-spin' : ''}`} />
          <span>查询账户</span>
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
          <table className="w-full min-w-[780px] text-left text-xs">
            <thead className="border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] font-semibold text-[var(--text-muted)]">
              <tr>
                <th className="px-4 py-3">用户名 / 昵称</th>
                <th className="px-4 py-3">会员等级</th>
                <th className="px-4 py-3">可用积分余额</th>
                <th className="px-4 py-3">累计消耗</th>
                <th className="px-4 py-3">账号状态</th>
                <th className="px-4 py-3">最近更新时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-10 text-center text-[var(--text-muted)]">
                    {loading ? '正在加载用户积分账户...' : '暂无符合条件的用户积分账户'}
                  </td>
                </tr>
              ) : (
                items.map((acc) => {
                  const statusMeta = getUserStatusMeta(acc.status);
                  return (
                    <tr key={acc.user_id} className="hover:bg-[var(--bg-hover)] transition-colors">
                      <td className="px-4 py-3">
                        <div className="font-semibold text-[var(--text-primary)]">{acc.username}</div>
                        <div className="text-[11px] text-[var(--text-muted)]">{acc.nickname || acc.user_id}</div>
                      </td>
                      <td className="px-4 py-3 text-[var(--text-secondary)]">{getTierLabel(acc.tier)}</td>
                      <td className="px-4 py-3 font-mono text-sm font-semibold text-[var(--accent)]">
                        {(acc.points_balance ?? 0).toLocaleString()} pts
                      </td>
                      <td className="px-4 py-3 font-mono text-[var(--text-secondary)]">
                        {(acc.points_total_used ?? 0).toLocaleString()} pts
                      </td>
                      <td className="px-4 py-3">
                        <span className={`inline-flex rounded-full border px-2 py-0.5 text-[11px] font-medium ${statusMeta.className}`}>
                          {statusMeta.label}
                        </span>
                      </td>
                      <td className="px-4 py-3 font-mono text-[11px] text-[var(--text-muted)]">{formatDateTime(acc.updated_at)}</td>
                      <td className="px-4 py-3 text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1.5">
                          <button type="button" onClick={() => onViewLedger(acc.user_id, acc.username)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                            <History className="h-3 w-3" />
                            <span>流水</span>
                          </button>
                          {canManagePoints && (
                            <button type="button" onClick={() => setAdjusting(acc)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
                              <Coins className="h-3 w-3" />
                              <span>充扣调账</span>
                            </button>
                          )}
                        </div>
                      </td>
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

      <AdjustPointsModal
        account={adjusting}
        onClose={() => setAdjusting(null)}
        onSuccess={(text) => {
          onFeedback({ ok: true, text });
          void loadUsers(page);
        }}
      />
    </div>
  );
};
