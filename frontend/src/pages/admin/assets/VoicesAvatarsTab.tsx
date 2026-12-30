import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Globe, Lock, Mic, Plus, Search, Trash2, UserCheck } from 'lucide-react';
import { BatchConfirmModal } from '@/components/common/BatchConfirmModal';
import { BatchFloatingBar, type BatchFloatingAction } from '@/components/common/BatchFloatingBar';
import { BatchSelectionToolbar } from '@/components/common/BatchSelectionToolbar';
import { useBatchSelection } from '@/hooks/useBatchSelection';
import type { AdminAvatarRoleItem, AdminVoiceProfileItem } from '@/types/adminResources';
import {
  batchAdminAvatars,
  batchAdminVoices,
  createAdminAvatar,
  createAdminVoice,
  deleteAdminAvatar,
  deleteAdminVoice,
  listAdminAvatars,
  listAdminVoices,
  updateAdminAvatar,
  updateAdminVoice,
} from '../api/assetsCatalogsApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage } from '../shared/formatUtils';
import { AvatarRoleModal } from './AvatarRoleModal';
import { AvatarsSection } from './AvatarsSection';
import { VOICE_SOURCE_OPTIONS } from './constants';
import { VoiceFormModal } from './VoiceFormModal';
import { VoicesSection } from './VoicesSection';

interface VoicesAvatarsTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

/** Tab 4：共享音色库与公共数字人主播维护 */
export const VoicesAvatarsTab: React.FC<VoicesAvatarsTabProps> = ({ canManage, onFeedback }) => {
  const [subMode, setSubMode] = useState<'voices' | 'avatars'>('voices');
  const [sourceFilter, setSourceFilter] = useState('all');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(18);
  const [voices, setVoices] = useState<AdminVoiceProfileItem[]>([]);
  const [avatars, setAvatars] = useState<AdminAvatarRoleItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [voiceModalOpen, setVoiceModalOpen] = useState(false);
  const [editingVoice, setEditingVoice] = useState<AdminVoiceProfileItem | null>(null);
  const [avatarModalOpen, setAvatarModalOpen] = useState(false);
  const [editingAvatar, setEditingAvatar] = useState<AdminAvatarRoleItem | null>(null);
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
  const [batchBusy, setBatchBusy] = useState(false);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      if (subMode === 'voices') {
        const res = await listAdminVoices({ source: sourceFilter, q: keyword, page, page_size: pageSize });
        setVoices(res.items);
        setTotal(res.total);
      } else {
        const res = await listAdminAvatars({ q: keyword, page, page_size: pageSize });
        setAvatars(res.items);
        setTotal(res.total);
      }
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载音色与主播资产失败') });
    } finally {
      setLoading(false);
    }
  }, [subMode, sourceFilter, keyword, page, pageSize, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const activeIds = useMemo(
    () => (subMode === 'voices' ? voices.map((v) => v.id) : avatars.map((a) => a.id)),
    [subMode, voices, avatars],
  );
  const selection = useBatchSelection(activeIds, `${subMode}:${sourceFilter}:${keyword}:${page}:${pageSize}`);
  const selectedLabels = useMemo(() => {
    if (subMode === 'voices') {
      return voices.filter((v) => selection.selectedIds.has(v.id)).map((v) => `${v.name} (${v.source})`);
    }
    return avatars.filter((a) => selection.selectedIds.has(a.id)).map((a) => a.name);
  }, [subMode, voices, avatars, selection.selectedIds]);

  const handleBatchVoicesDelete = async () => {
    if (selection.selectedCount === 0 || batchBusy) return;
    setBatchBusy(true);
    try {
      const res = await batchAdminVoices(selection.selectedList, 'delete');
      onFeedback({ type: 'ok', text: `已批量删除 ${Number(res?.affected_count ?? 0)} 条共享音色。` });
      setConfirmDeleteOpen(false);
      selection.clearSelection();
      await loadData();
    } catch (err) {
      setConfirmDeleteOpen(false);
      onFeedback({ type: 'err', text: extractErrorMessage(err, '批量删除共享音色失败') });
    } finally {
      setBatchBusy(false);
    }
  };

  const handleBatchAvatars = async (action: 'delete' | 'set_public' | 'set_private') => {
    if (selection.selectedCount === 0 || batchBusy) return;
    setBatchBusy(true);
    try {
      const res = await batchAdminAvatars(selection.selectedList, action);
      const count = Number(res?.affected_count ?? 0);
      const label = action === 'delete' ? '删除' : action === 'set_public' ? '设为公共主播' : '设为私有主播';
      onFeedback({ type: 'ok', text: `已批量${label} ${count} 项数字人主播。` });
      setConfirmDeleteOpen(false);
      selection.clearSelection();
      await loadData();
    } catch (err) {
      setConfirmDeleteOpen(false);
      onFeedback({ type: 'err', text: extractErrorMessage(err, '批量操作数字人主播失败') });
    } finally {
      setBatchBusy(false);
    }
  };

  const handleSaveVoice = async (payload: Partial<AdminVoiceProfileItem>, editingId?: string) => {
    if (editingId) {
      await updateAdminVoice(editingId, payload);
      onFeedback({ type: 'ok', text: `音色「${payload.name}」已更新。` });
    } else {
      await createAdminVoice(payload);
      onFeedback({ type: 'ok', text: `音色「${payload.name}」已新增。` });
    }
    await loadData();
  };

  const handleSaveAvatar = async (payload: Partial<AdminAvatarRoleItem>, editingId?: string) => {
    if (editingId) {
      await updateAdminAvatar(editingId, payload);
      onFeedback({ type: 'ok', text: `主播形象「${payload.name}」已更新。` });
    } else {
      await createAdminAvatar(payload);
      onFeedback({ type: 'ok', text: `主播形象「${payload.name}」已新增。` });
    }
    await loadData();
  };

  const floatingActions: BatchFloatingAction[] = canManage
    ? subMode === 'voices'
      ? [{ id: 'del-voices', label: '批量删除音色', icon: <Trash2 className="h-3.5 w-3.5" />, tone: 'danger', onClick: () => setConfirmDeleteOpen(true) }]
      : [
          { id: 'pub-avatars', label: '批量设为公开', icon: <Globe className="h-3.5 w-3.5" />, tone: 'success', onClick: () => void handleBatchAvatars('set_public') },
          { id: 'priv-avatars', label: '批量设为私有', icon: <Lock className="h-3.5 w-3.5" />, tone: 'secondary', onClick: () => void handleBatchAvatars('set_private') },
          { id: 'del-avatars', label: '批量删除主播', icon: <Trash2 className="h-3.5 w-3.5" />, tone: 'danger', onClick: () => setConfirmDeleteOpen(true) },
        ]
    : [];

  return (
    <div className="space-y-4">
      <div className="studio-card space-y-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <button type="button" onClick={() => { setSubMode('voices'); setPage(1); }} className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-medium ${subMode === 'voices' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
              <Mic className="h-3.5 w-3.5" /><span>共享音色库 (voice_profiles)</span>
            </button>
            <button type="button" onClick={() => { setSubMode('avatars'); setPage(1); }} className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-medium ${subMode === 'avatars' ? 'border-[var(--avatar-border)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
              <UserCheck className="h-3.5 w-3.5" /><span>公共数字人主播 (avatar_custom_roles)</span>
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {subMode === 'voices' && (
              <select value={sourceFilter} onChange={(e) => { setSourceFilter(e.target.value); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
                {VOICE_SOURCE_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
              </select>
            )}
            <div className="relative">
              <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
              <input value={keyword} onChange={(e) => { setKeyword(e.target.value); setPage(1); }} placeholder="检索名称或特征..." className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs" />
            </div>
            {canManage && (
              <button type="button" onClick={() => { if (subMode === 'voices') { setEditingVoice(null); setVoiceModalOpen(true); } else { setEditingAvatar(null); setAvatarModalOpen(true); } }} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
                <Plus className="h-3.5 w-3.5" /><span>{subMode === 'voices' ? '新增音色' : '新增主播'}</span>
              </button>
            )}
          </div>
        </div>

        {canManage && (
          <BatchSelectionToolbar
            totalCount={activeIds.length}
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
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载资产列表...</div>
      ) : subMode === 'voices' ? (
        <VoicesSection
          voices={voices}
          canManage={canManage}
          selectedIds={selection.selectedIds}
          onToggleSelect={selection.toggleItem}
          onEdit={(v) => { setEditingVoice(v); setVoiceModalOpen(true); }}
          onDelete={async (id) => { await deleteAdminVoice(id); onFeedback({ type: 'ok', text: '音色已删除。' }); await loadData(); }}
        />
      ) : (
        <AvatarsSection
          avatars={avatars}
          canManage={canManage}
          selectedIds={selection.selectedIds}
          onToggleSelect={selection.toggleItem}
          onEdit={(av) => { setEditingAvatar(av); setAvatarModalOpen(true); }}
          onDelete={async (id) => { await deleteAdminAvatar(id); onFeedback({ type: 'ok', text: '主播形象已删除。' }); await loadData(); }}
        />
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
            summaryText={subMode === 'voices' ? '共享音色' : '数字人主播'}
            actions={floatingActions}
            onClear={selection.clearSelection}
            busy={batchBusy}
          />
          <BatchConfirmModal
            open={confirmDeleteOpen}
            tone="danger"
            title={
              subMode === 'voices'
                ? `确认批量删除 ${selection.selectedCount} 项共享音色？`
                : `确认批量删除 ${selection.selectedCount} 项数字人主播？`
            }
            description={
              subMode === 'voices'
                ? '如选中项包含系统预置音色将一并删除，语音实验室与数字人模块将同步移除，操作不可撤销。'
                : '删除后主播形象不可恢复，公共及对应工作空间将同步移除。'
            }
            itemLabels={selectedLabels}
            confirmLabel="确认批量删除"
            loading={batchBusy}
            onConfirm={() => void (subMode === 'voices' ? handleBatchVoicesDelete() : handleBatchAvatars('delete'))}
            onClose={() => setConfirmDeleteOpen(false)}
          />
        </>
      )}
      <VoiceFormModal open={voiceModalOpen} editing={editingVoice} onClose={() => setVoiceModalOpen(false)} onSubmit={handleSaveVoice} />
      <AvatarRoleModal open={avatarModalOpen} editing={editingAvatar} onClose={() => setAvatarModalOpen(false)} onSubmit={handleSaveAvatar} />
    </div>
  );
};
