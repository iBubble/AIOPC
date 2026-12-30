import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Edit3, Globe, Lock, Plus, Search, Trash2, User, Users } from 'lucide-react';
import { BatchConfirmModal } from '@/components/common/BatchConfirmModal';
import { BatchFloatingBar, type BatchFloatingAction } from '@/components/common/BatchFloatingBar';
import { BatchSelectCheckbox, BatchSelectionToolbar } from '@/components/common/BatchSelectionToolbar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { useBatchSelection } from '@/hooks/useBatchSelection';
import type { AdminCharacterItem } from '@/types/adminResources';
import {
  batchAdminCharacters,
  createAdminCharacter,
  deleteAdminCharacter,
  listAdminCharacters,
  updateAdminCharacter,
} from '../api/assetsCatalogsApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage, normalizeMediaSrc } from '../shared/formatUtils';
import { CHARACTER_KIND_OPTIONS } from './constants';
import { CharacterFormModal } from './CharacterFormModal';
import { ReferenceGalleryAdminPanel } from './ReferenceGalleryAdminPanel';

interface CharactersTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

/** Tab 2：角色姿态、服饰与人像库管理（含 4,070 参考图库检索与敏感开关控制） */
export const CharactersTab: React.FC<CharactersTabProps> = ({ canManage, onFeedback }) => {
  const [subView, setSubView] = useState<'catalog' | 'gallery4070'>('gallery4070');
  const [kind, setKind] = useState('all');
  const [scope, setScope] = useState('all');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(18);
  const [items, setItems] = useState<AdminCharacterItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AdminCharacterItem | null>(null);
  const [failedIds, setFailedIds] = useState<Record<string, boolean>>({});
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
  const [batchBusy, setBatchBusy] = useState(false);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAdminCharacters({ kind, scope, q: keyword, page, page_size: pageSize });
      setItems(res.items);
      setTotal(res.total);
      setFailedIds({});
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载角色资源库失败') });
    } finally {
      setLoading(false);
    }
  }, [kind, scope, keyword, page, pageSize, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const orderedIds = useMemo(() => items.map((x) => x.id), [items]);
  const selection = useBatchSelection(orderedIds, `${kind}:${scope}:${keyword}:${page}:${pageSize}`);
  const selectedItems = useMemo(() => items.filter((x) => selection.selectedIds.has(x.id)), [items, selection.selectedIds]);

  const runBatchAction = async (action: 'delete' | 'set_public' | 'set_private') => {
    if (selection.selectedCount === 0 || batchBusy) return;
    setBatchBusy(true);
    try {
      const res = await batchAdminCharacters(selection.selectedList, action);
      const count = Number(res?.affected_count ?? 0);
      const label = action === 'delete' ? '删除' : action === 'set_public' ? '设为公开' : '设为私有';
      onFeedback({ type: 'ok', text: `已批量${label} ${count} 项角色资产。` });
      setConfirmDeleteOpen(false);
      selection.clearSelection();
      await loadData();
    } catch (err) {
      setConfirmDeleteOpen(false);
      onFeedback({ type: 'err', text: extractErrorMessage(err, '批量操作角色资产失败') });
    } finally {
      setBatchBusy(false);
    }
  };

  const handleSave = async (payload: Partial<AdminCharacterItem>, editingId?: string) => {
    if (editingId) {
      await updateAdminCharacter(editingId, payload);
      onFeedback({ type: 'ok', text: `角色资产「${payload.name}」已更新。` });
    } else {
      await createAdminCharacter(payload);
      onFeedback({ type: 'ok', text: `角色资产「${payload.name}」已新增。` });
    }
    await loadData();
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteAdminCharacter(id);
      onFeedback({ type: 'ok', text: '角色资产已删除。' });
      await loadData();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '删除角色资产失败') });
    }
  };

  const floatingActions: BatchFloatingAction[] = canManage
    ? [
        { id: 'pub', label: '批量设为公开', icon: <Globe className="h-3.5 w-3.5" />, tone: 'success', onClick: () => void runBatchAction('set_public') },
        { id: 'priv', label: '批量设为私有', icon: <Lock className="h-3.5 w-3.5" />, tone: 'secondary', onClick: () => void runBatchAction('set_private') },
        { id: 'del', label: '批量删除', icon: <Trash2 className="h-3.5 w-3.5" />, tone: 'danger', onClick: () => setConfirmDeleteOpen(true) },
      ]
    : [];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" onClick={() => setSubView('gallery4070')} className={`rounded-xl border px-3.5 py-1.5 text-xs font-medium ${subView === 'gallery4070' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
          4,070 扩容参考图库 & 敏感分类控制
        </button>
        <button type="button" onClick={() => setSubView('catalog')} className={`rounded-xl border px-3.5 py-1.5 text-xs font-medium ${subView === 'catalog' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
          数据库角色资产（character_catalog）
        </button>
      </div>

      {subView === 'gallery4070' ? (
        <ReferenceGalleryAdminPanel canManage={canManage} onFeedback={onFeedback} />
      ) : (
        <>
      <div className="studio-card space-y-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-1.5">
            {CHARACTER_KIND_OPTIONS.map((opt) => (
              <button
                key={opt.value}
                type="button"
                onClick={() => { setKind(opt.value); setPage(1); }}
                className={`rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors ${
                  kind === opt.value
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <select value={scope} onChange={(e) => { setScope(e.target.value); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
              <option value="all">全部范围</option>
              <option value="public">仅公开资产</option>
              <option value="private">仅私有资产</option>
            </select>
            <div className="relative">
              <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
              <input value={keyword} onChange={(e) => { setKeyword(e.target.value); setPage(1); }} placeholder="搜索名称、编号或描述..." className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs" />
            </div>
            {canManage && (
              <button type="button" onClick={() => { setEditing(null); setModalOpen(true); }} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
                <Plus className="h-3.5 w-3.5" /><span>新建资产</span>
              </button>
            )}
          </div>
        </div>

        {canManage && (
          <BatchSelectionToolbar
            totalCount={items.length}
            selectedCount={selection.selectedCount}
            allSelected={selection.allCurrentSelected}
            someSelected={selection.someCurrentSelected}
            onToggleAll={selection.toggleAllCurrent}
            onInvert={selection.invertCurrent}
            onClear={selection.clearSelection}
          />
        )}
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
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载角色资源库...</div>
      ) : items.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的角色姿态服饰资产。</div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
          {items.map((item) => {
            const img = normalizeMediaSrc(item.image_url || item.image_path);
            const checked = selection.isSelected(item.id);
            return (
              <article
                key={item.id}
                className={`studio-card flex flex-col justify-between overflow-hidden rounded-2xl transition-colors ${
                  checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : ''
                }`}
              >
                <div>
                  <div className="relative flex h-40 items-center justify-center bg-[var(--bg-input)]">
                    {img && !failedIds[item.id] ? (
                      <img
                        src={img}
                        alt={item.name}
                        loading="lazy"
                        onError={() => setFailedIds((prev) => ({ ...prev, [item.id]: true }))}
                        className="h-full w-full object-cover"
                      />
                    ) : (
                      <Users className="h-10 w-10 text-[var(--text-muted)]" />
                    )}
                    {canManage && (
                      <BatchSelectCheckbox
                        checked={checked}
                        label={`选择角色资产 ${item.name}`}
                        onToggle={(shiftKey) => selection.toggleItem(item.id, shiftKey)}
                        className="absolute top-2 left-2 z-10"
                      />
                    )}
                    <span className={`absolute top-2 rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)] ${canManage ? 'left-10' : 'left-2'}`}>
                      {item.kind}
                    </span>
                    <span className={`absolute top-2 right-2 inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium ${item.is_public ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--bg-surface)] text-[var(--text-secondary)]'}`}>
                      {item.is_public ? <Globe className="h-2.5 w-2.5" /> : <User className="h-2.5 w-2.5" />}
                      {item.is_public ? '公开' : '私有'}
                    </span>
                  </div>
                  <div className="space-y-1.5 p-3.5">
                    <div className="flex items-center justify-between gap-2">
                      <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{item.name}</h3>
                      {item.code && <span className="font-mono text-[10px] text-[var(--text-muted)]">{item.code}</span>}
                    </div>
                    <div className="flex flex-wrap gap-1 text-[10px] text-[var(--text-secondary)]">
                      {[item.category, item.view_angle, item.color_tone, item.region, item.hairstyle, item.gender].filter(Boolean).map((tag) => (
                        <span key={tag} className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5">{tag}</span>
                      ))}
                    </div>
                    {item.prompt_zh && <p className="line-clamp-2 text-xs text-[var(--text-muted)]">{item.prompt_zh}</p>}
                  </div>
                </div>
                {canManage && (
                  <div className="flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] px-3.5 py-2.5">
                    <button type="button" onClick={() => { setEditing(item); setModalOpen(true); }} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]">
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
      {canManage && (
        <>
          <BatchFloatingBar
            selectedCount={selection.selectedCount}
            summaryText="角色姿态服饰"
            actions={floatingActions}
            onClear={selection.clearSelection}
            busy={batchBusy}
          />
          <BatchConfirmModal
            open={confirmDeleteOpen}
            tone="danger"
            title={`确认批量删除 ${selection.selectedCount} 项角色资产？`}
            description="删除后记录将从数据库移除，公开库用户将无法继续引用。"
            itemLabels={selectedItems.map((it) => `${it.name} (${it.kind})`)}
            confirmLabel="确认批量删除"
            loading={batchBusy}
            onConfirm={() => void runBatchAction('delete')}
            onClose={() => setConfirmDeleteOpen(false)}
          />
        </>
      )}
      <CharacterFormModal open={modalOpen} editing={editing} onClose={() => setModalOpen(false)} onSubmit={handleSave} />
        </>
      )}
    </div>
  );
};
