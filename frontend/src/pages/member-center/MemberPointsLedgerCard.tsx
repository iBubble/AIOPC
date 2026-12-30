import React, { useCallback, useEffect, useState } from 'react';
import { Receipt, RefreshCw } from 'lucide-react';
import { api } from '@/lib/api';
import { PaginationBar } from '@/components/common/PaginationBar';
import { formatDateTime, getLedgerTypeMeta, LEDGER_TYPE_OPTIONS } from '@/pages/admin/api/coreFormat';
import type { PaginatedData } from '@/types/api';

interface MemberLedgerItem {
  id: string;
  change_type: string;
  delta: number;
  balance_after: number;
  ref_type?: string;
  ref_id?: string;
  reason: string;
  created_at: string;
}

interface MemberPointsLedgerCardProps {
  refreshSignal?: number;
  enabled: boolean;
}

/** 会员中心 · 我的个人积分收支明细表 */
export const MemberPointsLedgerCard: React.FC<MemberPointsLedgerCardProps> = ({
  refreshSignal = 0,
  enabled,
}) => {
  const [items, setItems] = useState<MemberLedgerItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [changeType, setChangeType] = useState('');
  const [loading, setLoading] = useState(false);

  const loadLedger = useCallback(async () => {
    if (!enabled) {
      setItems([]);
      setTotal(0);
      return;
    }
    setLoading(true);
    try {
      const res = await api.get<PaginatedData<MemberLedgerItem>>('/api/v1/member/points-ledger', {
        query: {
          page,
          page_size: pageSize,
          change_type: changeType || undefined,
        },
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch {
      // 静默保持现状
    } finally {
      setLoading(false);
    }
  }, [enabled, page, pageSize, changeType]);

  useEffect(() => {
    void loadLedger();
  }, [loadLedger, refreshSignal]);

  return (
    <section className="studio-card rounded-2xl overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-5 py-3.5">
        <div className="flex items-center gap-2">
          <Receipt className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">我的积分收支明细</h3>
          <span className="font-mono text-[11px] text-[var(--text-muted)]">共 {total} 条</span>
        </div>
        <div className="flex items-center gap-2">
          <select
            value={changeType}
            onChange={(e) => {
              setChangeType(e.target.value);
              setPage(1);
            }}
            className="studio-input rounded-lg px-2.5 py-1 text-xs"
          >
            {LEDGER_TYPE_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
          <button
            type="button"
            disabled={loading || !enabled}
            onClick={() => void loadLedger()}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />
            <span>刷新</span>
          </button>
        </div>
      </div>

      {total > 0 && (
        <PaginationBar
          page={page}
          pageSize={pageSize}
          total={total}
          loading={loading}
          variant="inline"
          position="top"
          pageSizeOptions={[10, 20, 50, 100]}
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      )}

      <div className="overflow-x-auto">
        <table className="w-full min-w-[680px] text-left text-xs">
          <thead className="border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] font-semibold text-[var(--text-muted)]">
            <tr>
              <th className="px-4 py-2.5">时间</th>
              <th className="px-4 py-2.5">变动类型</th>
              <th className="px-4 py-2.5">积分变动</th>
              <th className="px-4 py-2.5">变动后余额</th>
              <th className="px-4 py-2.5">明细说明</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {items.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-[var(--text-muted)]">
                  {!enabled ? '登录后可查看积分收支流水' : loading ? '加载中...' : '暂无积分变动流水'}
                </td>
              </tr>
            ) : (
              items.map((item) => {
                const meta = getLedgerTypeMeta(item.change_type);
                const pos = item.delta >= 0;
                return (
                  <tr key={item.id} className="hover:bg-[var(--bg-hover)]">
                    <td className="whitespace-nowrap px-4 py-2 font-mono text-[11px] text-[var(--text-muted)]">
                      {formatDateTime(item.created_at)}
                    </td>
                    <td className="px-4 py-2 whitespace-nowrap">
                      <span className={`inline-flex rounded-full border px-2 py-0.5 text-[10px] font-medium ${meta.className}`}>
                        {meta.label}
                      </span>
                    </td>
                    <td className={`px-4 py-2 font-mono font-semibold whitespace-nowrap ${pos ? 'text-[var(--status-ok)]' : 'text-[var(--status-err)]'}`}>
                      {pos ? `+${item.delta.toLocaleString()}` : item.delta.toLocaleString()}
                    </td>
                    <td className="px-4 py-2 font-mono text-[var(--text-primary)] whitespace-nowrap">
                      {item.balance_after.toLocaleString()} 分
                    </td>
                    <td className="px-4 py-2 text-[var(--text-secondary)]">{item.reason || '--'}</td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      {total > 0 && (
        <PaginationBar
          page={page}
          pageSize={pageSize}
          total={total}
          loading={loading}
          variant="inline"
          position="bottom"
          pageSizeOptions={[10, 20, 50, 100]}
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      )}
    </section>
  );
};
