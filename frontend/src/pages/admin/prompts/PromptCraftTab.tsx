import React, { useCallback, useEffect, useState } from 'react';
import { Check, Edit3, Plus, Search } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import type { AdminPromptCraftItem } from '@/types/adminResources';
import {
  batchAdminPromptCraft,
  createAdminPromptCraft,
  deleteAdminPromptCraft,
  listAdminPromptCraft,
  updateAdminPromptCraft,
} from '../api/promptsApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage } from '../shared/formatUtils';
import { CRAFT_DOMAIN_FILTERS } from './constants';
import { PromptCraftModal } from './PromptCraftModal';

interface PromptCraftTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

export const PromptCraftTab: React.FC<PromptCraftTabProps> = ({ canManage, onFeedback }) => {
  const [domain, setDomain] = useState('all');
  const [category, setCategory] = useState('');
  const [enabledFilter, setEnabledFilter] = useState('all');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(18);
  const [items, setItems] = useState<AdminPromptCraftItem[]>([]);
  const [total, setTotal] = useState(0);
  const [domainCounts, setDomainCounts] = useState<Record<string, number>>({});
  const [catsByDom, setCatsByDom] = useState<Record<string, Record<string, number>>>({});
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AdminPromptCraftItem | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAdminPromptCraft({ domain, category, enabled: enabledFilter, q: keyword, page, page_size: pageSize });
      setItems(res.items);
      setTotal(res.total);
      setDomainCounts(res.domain_counts);
      setCatsByDom(res.categories_by_domain);
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载表演与运镜技法库失败') });
    } finally {
      setLoading(false);
    }
  }, [domain, category, enabledFilter, keyword, page, pageSize, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const totalAll = Object.values(domainCounts).reduce((acc, n) => acc + n, 0);
  const domainCats = domain !== 'all' ? Object.keys(catsByDom[domain] ?? {}) : [];

  const handleSave = async (payload: Partial<AdminPromptCraftItem>, editingId?: string) => {
    if (editingId) {
      await updateAdminPromptCraft(editingId, payload);
      onFeedback({ type: 'ok', text: `技法「${payload.title}」已更新。` });
    } else {
      await createAdminPromptCraft(payload);
      onFeedback({ type: 'ok', text: `技法「${payload.title}」已新增入库。` });
    }
    await loadData();
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteAdminPromptCraft(id);
      setSelectedIds((prev) => prev.filter((x) => x !== id));
      onFeedback({ type: 'ok', text: '技法词条已删除。' });
      await loadData();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '删除技法失败') });
    }
  };

  const handleBatch = async (action: 'enable' | 'disable' | 'delete') => {
    if (selectedIds.length === 0) return;
    try {
      const res = await batchAdminPromptCraft(action, selectedIds);
      onFeedback({ type: 'ok', text: `批量操作成功（影响 ${res.affected ?? selectedIds.length} 条）。` });
      setSelectedIds([]);
      await loadData();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '批量操作失败') });
    }
  };

  const toggleSelect = (id: string) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  return (
    <div className="space-y-4">
      <div className="studio-card space-y-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center gap-1.5">
          {CRAFT_DOMAIN_FILTERS.map((d) => {
            const cnt = d.id === 'all' ? totalAll : (domainCounts[d.id] ?? 0);
            return (
              <button
                key={d.id}
                type="button"
                onClick={() => { setDomain(d.id); setCategory(''); setPage(1); }}
                className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium ${
                  domain === d.id ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                }`}
              >
                <span>{d.label}</span>
                <span className="rounded-full bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px]">{cnt}</span>
              </button>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            {domainCats.length > 0 && (
              <select value={category} onChange={(e) => { setCategory(e.target.value); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
                <option value="">全部分类</option>
                {domainCats.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            )}
            <select value={enabledFilter} onChange={(e) => { setEnabledFilter(e.target.value); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
              <option value="all">全部状态</option>
              <option value="true">仅看已启用</option>
              <option value="false">仅看已停用</option>
            </select>
            <div className="relative">
              <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
              <input value={keyword} onChange={(e) => { setKeyword(e.target.value); setPage(1); }} placeholder="检索标题 / 提示词..." className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs" />
            </div>
          </div>

          {canManage && (
            <div className="flex flex-wrap items-center gap-2">
              {selectedIds.length > 0 && (
                <>
                  <button type="button" onClick={() => void handleBatch('enable')} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs">启用 ({selectedIds.length})</button>
                  <button type="button" onClick={() => void handleBatch('disable')} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs">停用</button>
                  <button type="button" onClick={() => void handleBatch('delete')} className="rounded-lg border border-[var(--status-err)] bg-[var(--status-err-soft)] px-2.5 py-1.5 text-xs text-[var(--status-err)]">批量删除</button>
                </>
              )}
              <button type="button" onClick={() => { setEditing(null); setModalOpen(true); }} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]">
                <Plus className="h-3.5 w-3.5" /><span>新增技法</span>
              </button>
            </div>
          )}
        </div>
      </div>

      <AdminPagination position="top" page={page} pageSize={pageSize} total={total} loading={loading} pageSizeOptions={[12, 18, 24, 36, 50]} onChange={setPage} onPageSizeChange={(n) => { setPageSize(n); setPage(1); }} />

      {loading ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载技法库...</div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2 xl:grid-cols-3">
          {items.map((item) => {
            const checked = selectedIds.includes(item.id);
            return (
              <article key={item.id} className={`studio-card flex flex-col justify-between rounded-2xl p-4 ${!item.enabled ? 'opacity-60' : ''}`}>
                <div className="space-y-2">
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-1.5">
                      {canManage && (
                        <button type="button" onClick={() => toggleSelect(item.id)} className={`flex h-4 w-4 items-center justify-center rounded border ${checked ? 'border-[var(--accent)] bg-[var(--accent)] text-[var(--accent-fg)]' : 'border-[var(--border-strong)]'}`}>
                          {checked && <Check className="h-3 w-3" />}
                        </button>
                      )}
                      <span className="rounded bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">{item.domain}</span>
                      <span className="rounded bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">{item.category}</span>
                    </div>
                    <span className={`rounded-full px-2 py-0.5 text-[10px] ${item.enabled ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                      {item.enabled ? '启用' : '停用'}
                    </span>
                  </div>
                  <h3 className="text-sm font-semibold text-[var(--text-primary)]">{item.title}</h3>
                  <p className="line-clamp-3 rounded-xl bg-[var(--bg-elevated)] p-2 text-[11px] text-[var(--text-secondary)]">{item.prompt_zh || item.prompt_en || item.summary}</p>
                </div>
                {canManage && (
                  <div className="mt-3 flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] pt-2.5 text-xs">
                    <button type="button" onClick={() => { setEditing(item); setModalOpen(true); }} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] px-2.5 py-1 hover:border-[var(--accent)]"><Edit3 className="h-3 w-3" />编辑</button>
                    <InlineDeleteConfirm onConfirm={() => void handleDelete(item.id)} />
                  </div>
                )}
              </article>
            );
          })}
        </div>
      )}

      <PromptCraftModal open={modalOpen} editing={editing} onClose={() => setModalOpen(false)} onSubmit={handleSave} />
    </div>
  );
};
