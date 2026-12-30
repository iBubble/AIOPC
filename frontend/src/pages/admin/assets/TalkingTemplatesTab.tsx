import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { CheckCircle2, Edit3, Layers, PauseCircle, Plus, Search, Scissors, Trash2 } from 'lucide-react';
import { BatchConfirmModal } from '@/components/common/BatchConfirmModal';
import { BatchFloatingBar, type BatchFloatingAction } from '@/components/common/BatchFloatingBar';
import { BatchSelectCheckbox, BatchSelectionToolbar } from '@/components/common/BatchSelectionToolbar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { useBatchSelection } from '@/hooks/useBatchSelection';
import type { AdminTalkingTemplateItem } from '@/types/adminResources';
import {
  batchAdminTalkingTemplates,
  createAdminTalkingTemplate,
  deleteAdminTalkingTemplate,
  listAdminTalkingTemplates,
  updateAdminTalkingTemplate,
} from '../api/assetsCatalogsApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage } from '../shared/formatUtils';
import { TALKING_CATEGORY_OPTIONS } from './constants';
import { OfficialTalkingOverviewPanel } from './OfficialTalkingOverviewPanel';
import { TalkingTemplateModal } from './TalkingTemplateModal';

interface TalkingTemplatesTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

/** Tab 5：口播动效模板库维护（含 19+ 官方体系总览） */
export const TalkingTemplatesTab: React.FC<TalkingTemplatesTabProps> = ({ canManage, onFeedback }) => {
  const [subView, setSubView] = useState<'official19' | 'db'>('official19');
  const [category, setCategory] = useState('all');
  const [aspectRatio, setAspectRatio] = useState('all');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(18);
  const [items, setItems] = useState<AdminTalkingTemplateItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AdminTalkingTemplateItem | null>(null);
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
  const [batchBusy, setBatchBusy] = useState(false);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAdminTalkingTemplates({ category, aspect_ratio: aspectRatio, q: keyword, page, page_size: pageSize });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载口播动效模板失败') });
    } finally {
      setLoading(false);
    }
  }, [category, aspectRatio, keyword, page, pageSize, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const orderedIds = useMemo(() => items.map((x) => x.id), [items]);
  const selection = useBatchSelection(orderedIds, `${category}:${aspectRatio}:${keyword}:${page}:${pageSize}`);
  const selectedItems = useMemo(() => items.filter((x) => selection.selectedIds.has(x.id)), [items, selection.selectedIds]);

  const runBatchAction = async (action: 'enable' | 'disable' | 'delete') => {
    if (selection.selectedCount === 0 || batchBusy) return;
    setBatchBusy(true);
    try {
      const res = await batchAdminTalkingTemplates(selection.selectedList, action);
      const count = Number(res?.affected_count ?? 0);
      const label = action === 'enable' ? '启用' : action === 'disable' ? '停用' : '删除';
      onFeedback({ type: 'ok', text: `已批量${label} ${count} 项口播动效模板。` });
      setConfirmDeleteOpen(false);
      selection.clearSelection();
      await loadData();
    } catch (err) {
      setConfirmDeleteOpen(false);
      onFeedback({ type: 'err', text: extractErrorMessage(err, '批量操作口播动效模板失败') });
    } finally {
      setBatchBusy(false);
    }
  };

  const handleSave = async (payload: Partial<AdminTalkingTemplateItem>, editingId?: string) => {
    if (editingId) {
      await updateAdminTalkingTemplate(editingId, payload);
      onFeedback({ type: 'ok', text: `口播模板「${payload.name}」已更新。` });
    } else {
      await createAdminTalkingTemplate(payload);
      onFeedback({ type: 'ok', text: `口播模板「${payload.name}」已新增。` });
    }
    await loadData();
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteAdminTalkingTemplate(id);
      onFeedback({ type: 'ok', text: '口播动效模板已删除。' });
      await loadData();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '删除口播动效模板失败') });
    }
  };

  const floatingActions: BatchFloatingAction[] = canManage
    ? [
        { id: 'enable', label: '批量启用', icon: <CheckCircle2 className="h-3.5 w-3.5" />, tone: 'success', onClick: () => void runBatchAction('enable') },
        { id: 'disable', label: '批量停用', icon: <PauseCircle className="h-3.5 w-3.5" />, tone: 'warning', onClick: () => void runBatchAction('disable') },
        { id: 'delete', label: '批量删除', icon: <Trash2 className="h-3.5 w-3.5" />, tone: 'danger', onClick: () => setConfirmDeleteOpen(true) },
      ]
    : [];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" onClick={() => setSubView('official19')} className={`rounded-xl border px-3.5 py-1.5 text-xs font-medium ${subView === 'official19' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
          19+ 口播模板全量体系（含 19 套官方与样片）
        </button>
        <button type="button" onClick={() => setSubView('db')} className={`rounded-xl border px-3.5 py-1.5 text-xs font-medium ${subView === 'db' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
          后台数据库模板配置（talking_templates）
        </button>
      </div>

      {subView === 'official19' ? (
        <OfficialTalkingOverviewPanel canManage={canManage} onFeedback={onFeedback} />
      ) : (
        <>
      <div className="studio-card space-y-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <select value={category} onChange={(e) => { setCategory(e.target.value); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
              {TALKING_CATEGORY_OPTIONS.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
            </select>
            <select value={aspectRatio} onChange={(e) => { setAspectRatio(e.target.value); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
              <option value="all">全部画幅比例</option>
              <option value="16:9">16:9 横屏</option>
              <option value="9:16">9:16 竖屏</option>
              <option value="1:1">1:1 正方</option>
            </select>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="relative">
              <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
              <input value={keyword} onChange={(e) => { setKeyword(e.target.value); setPage(1); }} placeholder="搜索名称、code 或描述..." className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs" />
            </div>
            {canManage && (
              <button type="button" onClick={() => { setEditing(null); setModalOpen(true); }} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
                <Plus className="h-3.5 w-3.5" /><span>新增模板</span>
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
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载口播动效模板...</div>
      ) : items.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的口播动效模板。</div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2 xl:grid-cols-3">
          {items.map((tpl) => {
            const checked = selection.isSelected(tpl.id);
            return (
              <article
                key={tpl.id}
                className={`studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors ${
                  checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : ''
                }`}
              >
                <div className="space-y-2">
                  <div className="flex flex-wrap items-center justify-between gap-1.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      {canManage && (
                        <BatchSelectCheckbox
                          checked={checked}
                          label={`选择口播模板 ${tpl.name}`}
                          onToggle={(shiftKey) => selection.toggleItem(tpl.id, shiftKey)}
                        />
                      )}
                      <span className="inline-flex items-center gap-1 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                        <Layers className="h-3 w-3" />{tpl.category}
                      </span>
                    <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                      {tpl.aspect_ratio}
                    </span>
                    {tpl.supports_rmbg && (
                      <span className="inline-flex items-center gap-0.5 rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 text-[10px] font-medium text-[var(--status-ok)]">
                        <Scissors className="h-2.5 w-2.5" />RMBG 抠像
                      </span>
                    )}
                  </div>
                  <span className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${tpl.enabled !== false ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                    {tpl.enabled !== false ? '已启用' : '已停用'}
                  </span>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{tpl.name}</h3>
                  {tpl.code && <span className="font-mono text-[10px] text-[var(--text-muted)]">{tpl.code}</span>}
                </div>
                <p className="line-clamp-3 text-xs leading-relaxed text-[var(--text-secondary)]">{tpl.description}</p>
              </div>

              {canManage && (
                <div className="mt-3 flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
                  <button type="button" onClick={() => { setEditing(tpl); setModalOpen(true); }} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]">
                    <Edit3 className="h-3.5 w-3.5" /><span>编辑</span>
                  </button>
                  <InlineDeleteConfirm onConfirm={() => handleDelete(tpl.id)} label="删除" />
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
            summaryText="口播动效模板"
            actions={floatingActions}
            onClear={selection.clearSelection}
            busy={batchBusy}
          />
          <BatchConfirmModal
            open={confirmDeleteOpen}
            tone="danger"
            title={`确认批量删除 ${selection.selectedCount} 项口播动效模板？`}
            description="删除后模板配置不可恢复，智能剪辑口播页将同步移除对应选项。"
            itemLabels={selectedItems.map((it) => `${it.name}${it.code ? ` (${it.code})` : ''}`)}
            confirmLabel="确认批量删除"
            loading={batchBusy}
            onConfirm={() => void runBatchAction('delete')}
            onClose={() => setConfirmDeleteOpen(false)}
          />
        </>
      )}
      <TalkingTemplateModal open={modalOpen} editing={editing} onClose={() => setModalOpen(false)} onSubmit={handleSave} />
        </>
      )}
    </div>
  );
};
