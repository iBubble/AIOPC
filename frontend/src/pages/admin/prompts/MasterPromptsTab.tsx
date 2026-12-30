import React, { useCallback, useEffect, useState } from 'react';
import { Edit3, Music, Plus, Search, Sparkles } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import type { AdminMasterPromptItem } from '@/types/adminResources';
import { createAdminPrompt, deleteAdminPrompt, listAdminPrompts, updateAdminPrompt } from '../api/promptsApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage } from '../shared/formatUtils';
import { MODALITY_FILTERS, formatLoraDisplay } from './constants';
import { PromptFormModal } from './PromptFormModal';

interface MasterPromptsTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

/** Tab 1：大师提示词库管理 */
export const MasterPromptsTab: React.FC<MasterPromptsTabProps> = ({ canManage, onFeedback }) => {
  const [modality, setModality] = useState('all');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(18);
  const [items, setItems] = useState<AdminMasterPromptItem[]>([]);
  const [total, setTotal] = useState(0);
  const [modalityCounts, setModalityCounts] = useState<Record<string, number>>({});
  const [loading, setLoading] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AdminMasterPromptItem | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAdminPrompts({ modality, q: keyword, page, page_size: pageSize });
      setItems(res.items);
      setTotal(res.total);
      setModalityCounts(res.modality_counts);
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载大师提示词失败') });
    } finally {
      setLoading(false);
    }
  }, [modality, keyword, page, pageSize, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const totalAcrossModalities = Object.values(modalityCounts).reduce((acc, n) => acc + n, 0);

  const handleSave = async (payload: Partial<AdminMasterPromptItem>, editingId?: string) => {
    if (editingId) {
      await updateAdminPrompt(editingId, payload);
      onFeedback({ type: 'ok', text: `提示词「${payload.title}」已更新。` });
    } else {
      await createAdminPrompt(payload);
      onFeedback({ type: 'ok', text: `提示词「${payload.title}」已新增入库。` });
    }
    await loadData();
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteAdminPrompt(id);
      onFeedback({ type: 'ok', text: '提示词已删除。' });
      await loadData();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '删除提示词失败') });
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card space-y-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-1.5">
            {MODALITY_FILTERS.map((m) => {
              const active = modality === m.id;
              const count = m.id === 'all' ? totalAcrossModalities : (modalityCounts[m.id] ?? 0);
              return (
                <button
                  key={m.id}
                  type="button"
                  onClick={() => { setModality(m.id); setPage(1); }}
                  className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors ${
                    active
                      ? 'isAvatar' in m && m.isAvatar
                        ? 'border-[var(--avatar-border)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                        : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  <span>{m.label}</span>
                  <span className="rounded-full bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px]">{count}</span>
                </button>
              );
            })}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative">
              <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
              <input
                value={keyword}
                onChange={(e) => { setKeyword(e.target.value); setPage(1); }}
                placeholder="检索标题 / 提示词 / 曲风..."
                className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs"
              />
            </div>
            {canManage && (
              <button
                type="button"
                onClick={() => { setEditing(null); setModalOpen(true); }}
                className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
              >
                <Plus className="h-3.5 w-3.5" /><span>新增提示词</span>
              </button>
            )}
          </div>
        </div>
      </div>

      <AdminPagination
        position="top"
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        pageSizeOptions={[12, 18, 24, 36, 50, 100]}
        onChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />

      {loading ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载大师提示词...</div>
      ) : items.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的提示词模板。</div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2 xl:grid-cols-3">
          {items.map((item) => {
            const loraText = formatLoraDisplay(item.recommended_lora);
            return (
              <article key={item.id} className="studio-card flex flex-col justify-between rounded-2xl p-4">
                <div className="space-y-2">
                  <div className="flex flex-wrap items-center justify-between gap-1.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className={`rounded-md px-2 py-0.5 font-mono text-[10px] font-semibold ${item.modality === 'digital_human' ? 'bg-[var(--avatar-surface)] text-[var(--avatar-accent)]' : 'bg-[var(--accent-soft)] text-[var(--accent)]'}`}>
                        {item.modality}
                      </span>
                      {(item.sub_category || item.category) && (
                        <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">
                          {item.sub_category || item.category}
                        </span>
                      )}
                      {item.duration_preset && (
                        <span className="inline-flex items-center gap-1 rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                          <Music className="h-3 w-3" />{item.duration_preset}
                        </span>
                      )}
                    </div>
                    {loraText && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--status-ok)]">
                        <Sparkles className="h-3 w-3" />{loraText}
                      </span>
                    )}
                  </div>
                  <h3 className="text-sm font-semibold text-[var(--text-primary)]">{item.title}</h3>
                  {(item.style || item.prompt_zh) && (
                    <p className="line-clamp-3 rounded-lg bg-[var(--bg-input)] p-2 text-xs leading-relaxed text-[var(--text-secondary)]">
                      {item.modality === 'music' ? (item.style || item.prompt_zh) : item.prompt_zh}
                    </p>
                  )}
                  {(item.lyrics || item.prompt_en) && (
                    <p className="line-clamp-2 rounded-lg bg-[var(--bg-elevated)] p-2 font-mono text-[11px] text-[var(--text-muted)]">
                      {item.modality === 'music' ? (item.lyrics || item.prompt_en) : item.prompt_en}
                    </p>
                  )}
                </div>

                {canManage && (
                  <div className="mt-3 flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
                    <button
                      type="button"
                      onClick={() => { setEditing(item); setModalOpen(true); }}
                      className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
                    >
                      <Edit3 className="h-3.5 w-3.5" /><span>编辑</span>
                    </button>
                    <InlineDeleteConfirm onConfirm={() => handleDelete(item.id)} label="删除" />
                  </div>
                )}
              </article>
            );
          })}
        </div>
      )}

      <AdminPagination
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        pageSizeOptions={[12, 18, 24, 36, 50, 100]}
        onChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />
      <PromptFormModal open={modalOpen} editing={editing} onClose={() => setModalOpen(false)} onSubmit={handleSave} />
    </div>
  );
};
