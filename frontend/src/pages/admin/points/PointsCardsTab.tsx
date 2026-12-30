import React, { useCallback, useEffect, useState } from 'react';
import { Plus, RefreshCw, Search } from 'lucide-react';
import { fetchActivationCards, revokeActivationCard, type ActivationCardItem } from '../api/coreApi';
import { CreateCardsBatchModal } from './CreateCardsBatchModal';
import { PointsCardsTable } from './PointsCardsTable';

interface PointsCardsTabProps {
  canManageCards: boolean;
  onFeedback: (msg: { ok: boolean; text: string }) => void;
}

const STATUS_TABS = [
  { value: '', label: '全部状态' },
  { value: 'unused', label: '未使用' },
  { value: 'redeemed', label: '已核销' },
  { value: 'revoked', label: '已作废' },
];

/** Tab 4：卡密批次生成、状态筛选、复制与作废管理 */
export const PointsCardsTab: React.FC<PointsCardsTabProps> = ({ canManageCards, onFeedback }) => {
  const [items, setItems] = useState<ActivationCardItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [status, setStatus] = useState('');
  const [q, setQ] = useState('');
  const [loading, setLoading] = useState(true);
  const [batchOpen, setBatchOpen] = useState(false);
  const [pageSize, setPageSize] = useState(15);

  const loadCards = useCallback(async (targetPage: number) => {
    setLoading(true);
    try {
      const res = await fetchActivationCards({
        page: targetPage,
        page_size: pageSize,
        status: status || undefined,
        q: q.trim() || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      onFeedback({ ok: false, text: err instanceof Error ? err.message : '加载卡密列表失败' });
    } finally {
      setLoading(false);
    }
  }, [pageSize, status, q, onFeedback]);

  useEffect(() => {
    void loadCards(page);
  }, [page, loadCards]);

  const handleRevoke = async (card: ActivationCardItem) => {
    try {
      await revokeActivationCard(card.id);
      onFeedback({ ok: true, text: `卡密 ${card.code} 已作废` });
      await loadCards(page);
    } catch (err) {
      onFeedback({ ok: false, text: err instanceof Error ? err.message : '作废卡密失败' });
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-3.5">
        <div className="flex flex-wrap items-center gap-1.5">
          {STATUS_TABS.map((t) => (
            <button key={t.value} type="button" onClick={() => { setStatus(t.value); setPage(1); }} className={`rounded-lg border px-3 py-1 text-xs font-medium transition-colors ${status === t.value ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}>
              {t.label}
            </button>
          ))}
        </div>

        <form onSubmit={(e) => { e.preventDefault(); setPage(1); void loadCards(1); }} className="flex flex-wrap items-center gap-2">
          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="搜索卡密或核销人..." className="studio-input w-48 rounded-xl py-1.5 pl-8 pr-3 text-xs" />
          </div>
          <button type="submit" disabled={loading} className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)]">
            <RefreshCw className={`h-3.5 w-3.5 text-[var(--accent)] ${loading ? 'animate-spin' : ''}`} /><span>查询</span>
          </button>
          {canManageCards && (
            <button type="button" onClick={() => setBatchOpen(true)} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
              <Plus className="h-3.5 w-3.5" /><span>生成批次卡密</span>
            </button>
          )}
        </form>
      </div>

      <PointsCardsTable
        items={items} total={total} page={page} pageSize={pageSize} loading={loading}
        canManageCards={canManageCards} onPageChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
        onCopyError={(text) => onFeedback({ ok: false, text })} onRevoke={handleRevoke}
      />

      <CreateCardsBatchModal
        open={batchOpen}
        onClose={() => setBatchOpen(false)}
        onCreated={(n) => {
          onFeedback({ ok: true, text: `已批量生成 ${n} 张卡密` });
          void loadCards(1);
        }}
      />
    </div>
  );
};
