import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { CheckCircle2, Edit3, Film, Search, Trash2, XCircle } from 'lucide-react';
import { BatchConfirmModal } from '@/components/common/BatchConfirmModal';
import { BatchFloatingBar, type BatchFloatingAction } from '@/components/common/BatchFloatingBar';
import { BatchSelectCheckbox, BatchSelectionToolbar } from '@/components/common/BatchSelectionToolbar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { useBatchSelection } from '@/hooks/useBatchSelection';
import type { AdminMotionTemplateItem } from '@/types/adminResources';
import { batchAdminMotions, deleteAdminMotion, listAdminMotions, reviewAdminMotion, updateAdminMotion } from '../api/assetsCatalogsApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage, normalizeMediaSrc } from '../shared/formatUtils';
import { MOTION_REVIEW_OPTIONS } from './constants';
import { MotionEditModal } from './MotionEditModal';

interface MotionsTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

const STATUS_BADGE: Record<string, { label: string; cls: string }> = {
  approved: { label: '已通过', cls: 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' },
  rejected: { label: '已驳回', cls: 'bg-[var(--status-err-soft)] text-[var(--status-err)]' },
  pending_review: { label: '待审核', cls: 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' },
};

/** Tab 3：动作白模库审核与属性管理 */
export const MotionsTab: React.FC<MotionsTabProps> = ({ canManage, onFeedback }) => {
  const [reviewStatus, setReviewStatus] = useState('all');
  const [templateType, setTemplateType] = useState('all');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(16);
  const [items, setItems] = useState<AdminMotionTemplateItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [editing, setEditing] = useState<AdminMotionTemplateItem | null>(null);
  const [confirmMode, setConfirmMode] = useState<'reject' | 'delete' | null>(null);
  const [rejectNote, setRejectNote] = useState('');
  const [batchBusy, setBatchBusy] = useState(false);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAdminMotions({ review_status: reviewStatus, template_type: templateType, q: keyword, page, page_size: pageSize });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载动作白模库失败') });
    } finally {
      setLoading(false);
    }
  }, [reviewStatus, templateType, keyword, page, pageSize, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const orderedIds = useMemo(() => items.map((x) => x.id), [items]);
  const selection = useBatchSelection(orderedIds, `${reviewStatus}:${templateType}:${keyword}:${page}:${pageSize}`);
  const selectedItems = useMemo(() => items.filter((x) => selection.selectedIds.has(x.id)), [items, selection.selectedIds]);

  const runBatchAction = async (action: 'approve' | 'reject' | 'delete', note?: string) => {
    if (selection.selectedCount === 0 || batchBusy) return;
    setBatchBusy(true);
    try {
      const res = await batchAdminMotions(selection.selectedList, action, note);
      const count = Number(res?.affected_count ?? 0);
      const msg =
        action === 'approve'
          ? `已批量审核通过 ${count} 项动作白模。`
          : action === 'reject'
            ? `已批量驳回 ${count} 项动作白模。`
            : `已批量删除 ${count} 项动作白模。`;
      onFeedback({ type: 'ok', text: msg });
      setConfirmMode(null);
      setRejectNote('');
      selection.clearSelection();
      await loadData();
    } catch (err) {
      setConfirmMode(null);
      onFeedback({ type: 'err', text: extractErrorMessage(err, '批量处理动作白模失败') });
    } finally {
      setBatchBusy(false);
    }
  };

  const handleReview = async (item: AdminMotionTemplateItem, nextStatus: 'approved' | 'rejected') => {
    try {
      await reviewAdminMotion(item.id, nextStatus);
      onFeedback({
        type: 'ok',
        text: `动作白模「${item.name}」已标记为${nextStatus === 'approved' ? '审核通过' : '已驳回'}。`,
      });
      await loadData();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '审核状态提交失败') });
    }
  };

  const handleUpdate = async (id: string, payload: Partial<AdminMotionTemplateItem>) => {
    await updateAdminMotion(id, payload);
    onFeedback({ type: 'ok', text: `动作白模「${payload.name}」属性已更新。` });
    await loadData();
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteAdminMotion(id);
      onFeedback({ type: 'ok', text: '动作白模已删除。' });
      await loadData();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '删除动作白模失败') });
    }
  };

  const floatingActions: BatchFloatingAction[] = canManage
    ? [
        { id: 'approve', label: '批量通过', icon: <CheckCircle2 className="h-3.5 w-3.5" />, tone: 'success', onClick: () => void runBatchAction('approve') },
        { id: 'reject', label: '批量驳回', icon: <XCircle className="h-3.5 w-3.5" />, tone: 'warning', onClick: () => { setRejectNote(''); setConfirmMode('reject'); } },
        { id: 'delete', label: '批量删除', icon: <Trash2 className="h-3.5 w-3.5" />, tone: 'danger', onClick: () => setConfirmMode('delete') },
      ]
    : [];

  return (
    <div className="space-y-4">
      <div className="studio-card space-y-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-1.5">
            {MOTION_REVIEW_OPTIONS.map((opt) => (
              <button key={opt.value} type="button" onClick={() => { setReviewStatus(opt.value); setPage(1); }} className={`rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors ${reviewStatus === opt.value ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}>
                {opt.label}
              </button>
            ))}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <select value={templateType} onChange={(e) => { setTemplateType(e.target.value); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
              <option value="all">全部白模类型</option>
              <option value="white_model">white_model</option>
              <option value="depth">depth</option>
            </select>
            <div className="relative">
              <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
              <input value={keyword} onChange={(e) => { setKeyword(e.target.value); setPage(1); }} placeholder="搜索动作模板名称..." className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs" />
            </div>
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
        pageSizeOptions={[12, 16, 24, 36, 50, 100]}
        onChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />

      {loading ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载动作白模库...</div>
      ) : items.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的动作白模模板。</div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2">
          {items.map((item) => {
            const st = STATUS_BADGE[item.review_status] ?? { label: item.review_status, cls: 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]' };
            const thumb = normalizeMediaSrc(item.thumbnail_url || item.preview_url);
            const videoUrl = normalizeMediaSrc(item.video_url);
            const checked = selection.isSelected(item.id);
            return (
              <article
                key={item.id}
                className={`studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors ${
                  checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : ''
                }`}
              >
                <div className="flex gap-3.5">
                  <div className="relative flex h-24 w-28 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
                    {videoUrl ? (
                      <video src={videoUrl} poster={thumb || undefined} muted loop playsInline controls className="h-full w-full object-cover" />
                    ) : thumb ? (
                      <img src={thumb} alt={item.name} className="h-full w-full object-cover" />
                    ) : (
                      <Film className="h-7 w-7 text-[var(--text-muted)]" />
                    )}
                  </div>
                  <div className="min-w-0 flex-1 space-y-1.5">
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${st.cls}`}>{st.label}</span>
                        <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">{item.template_type}</span>
                        <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">{item.long_side}px · {item.window_sec}s</span>
                      </div>
                      {canManage && (
                        <BatchSelectCheckbox
                          checked={checked}
                          label={`选择动作白模 ${item.name}`}
                          onToggle={(shiftKey) => selection.toggleItem(item.id, shiftKey)}
                        />
                      )}
                    </div>
                    <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{item.name}</h3>
                    <div className="text-[11px] text-[var(--text-muted)]">
                      来源：{item.source_type} {item.is_public ? '· 公共库' : `· 空间 ${item.workspace_id || '--'}`}
                    </div>
                    {item.description && <p className="line-clamp-2 text-xs text-[var(--text-secondary)]">{item.description}</p>}
                  </div>
                </div>

                {canManage && (
                  <div className="mt-3 flex flex-wrap items-center justify-end gap-1.5 border-t border-[var(--border-subtle)] pt-3">
                    <button type="button" onClick={() => void handleReview(item, 'approved')} className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-ok)] bg-[var(--status-ok-soft)] px-2.5 py-1 text-xs font-medium text-[var(--status-ok)] hover:opacity-90">
                      <CheckCircle2 className="h-3.5 w-3.5" /><span>通过</span>
                    </button>
                    <button type="button" onClick={() => void handleReview(item, 'rejected')} className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2.5 py-1 text-xs font-medium text-[var(--status-warn)] hover:opacity-90">
                      <XCircle className="h-3.5 w-3.5" /><span>驳回</span>
                    </button>
                    <button type="button" onClick={() => setEditing(item)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]">
                      <Edit3 className="h-3.5 w-3.5" /><span>编辑属性</span>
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
        pageSizeOptions={[12, 16, 24, 36, 50, 100]}
        onChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />
      {canManage && (
        <>
          <BatchFloatingBar
            selectedCount={selection.selectedCount}
            summaryText="动作白模模板"
            actions={floatingActions}
            onClear={selection.clearSelection}
            busy={batchBusy}
          />
          <BatchConfirmModal
            open={confirmMode !== null}
            tone={confirmMode === 'delete' ? 'danger' : 'warning'}
            title={
              confirmMode === 'delete'
                ? `确认批量删除 ${selection.selectedCount} 项动作白模？`
                : `确认批量驳回 ${selection.selectedCount} 项动作白模？`
            }
            description={
              confirmMode === 'delete'
                ? '删除后模板记录不可恢复，前台动作库将同步移除。'
                : '被驳回的白模将不再作为已验收动作推荐给创作者使用。'
            }
            itemLabels={selectedItems.map((it) => `${it.name} (${it.template_type})`)}
            confirmLabel={confirmMode === 'delete' ? '确认批量删除' : '确认批量驳回'}
            loading={batchBusy}
            noteInput={
              confirmMode === 'reject'
                ? { label: '驳回备注（可选）', placeholder: '例如：动作存在重影或主体不完整...', value: rejectNote, onChange: setRejectNote }
                : undefined
            }
            onConfirm={() => void runBatchAction(confirmMode === 'delete' ? 'delete' : 'reject', rejectNote)}
            onClose={() => setConfirmMode(null)}
          />
        </>
      )}
      <MotionEditModal motion={editing} onClose={() => setEditing(null)} onSubmit={handleUpdate} />
    </div>
  );
};
