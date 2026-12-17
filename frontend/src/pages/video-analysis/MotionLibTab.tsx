import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowRight, CheckCircle2, Clock, Plus, Search, ShieldCheck, Trash2, Volume2, XCircle } from 'lucide-react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { approveMotionTemplate, deleteMotionTemplate, fetchMotionTemplates, importMotionTemplate } from './api';
import { MotionImportModal } from './MotionImportModal';
import { MotionReviewModal } from './MotionReviewModal';
import type { ExtractType, MotionTemplateItem, ReviewChecklist, ReviewStatus } from './types';

const STATUS_BADGE: Record<ReviewStatus, { label: string; color: string; bg: string }> = {
  approved: { label: '已通过验收', color: 'var(--status-ok)', bg: 'var(--status-ok-soft)' },
  pending_review: { label: '待质量验收', color: 'var(--status-warn)', bg: 'var(--status-warn-soft)' },
  rejected: { label: '需重新提取', color: 'var(--status-err)', bg: 'var(--status-err-soft)' },
};

export const MotionLibTab: React.FC = () => {
  const navigate = useNavigate();
  const [items, setItems] = useState<MotionTemplateItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [typeFilter, setTypeFilter] = useState<'all' | ExtractType>('all');
  const [statusFilter, setStatusFilter] = useState<'all' | ReviewStatus>('all');
  const [keyword, setKeyword] = useState('');
  const [importOpen, setImportOpen] = useState(false);
  const [reviewItem, setReviewItem] = useState<MotionTemplateItem | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [toast, setToast] = useState<{ ok: boolean; text: string } | null>(null);

  const loadTemplates = useCallback(async () => {
    setLoading(true);
    try {
      const list = await fetchMotionTemplates();
      setItems(list);
    } catch (err) {
      setItems([]);
      setToast({ ok: false, text: err instanceof Error ? err.message : '加载动作素材库失败' });
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadTemplates();
  }, [loadTemplates]);

  useAuthRefresh(() => void loadTemplates());

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return items.filter((item) => {
      if (typeFilter !== 'all' && item.template_type !== typeFilter) return false;
      if (statusFilter !== 'all' && item.review_status !== statusFilter) return false;
      if (q && !`${item.name} ${item.id}`.toLowerCase().includes(q)) return false;
      return true;
    });
  }, [items, keyword, statusFilter, typeFilter]);

  const handleImport = async (payload: Parameters<typeof importMotionTemplate>[0]) => {
    const created = await importMotionTemplate(payload);
    setItems((prev) => [created, ...prev]);
    setToast({ ok: true, text: `已成功导入动作模板「${created.name}」` });
  };

  const handleApprove = async (item: MotionTemplateItem, checklist: ReviewChecklist, note: string) => {
    await approveMotionTemplate(item.id, checklist, note);
    const allOk = checklist.subject_clear && checklist.motion_smooth && checklist.no_ghosting;
    const nextStatus: ReviewStatus = allOk ? 'approved' : 'pending_review';
    setItems((prev) =>
      prev.map((m) => (m.id === item.id ? { ...m, review_status: nextStatus, review_checklist: checklist } : m)),
    );
    setToast({ ok: true, text: `${item.name} 已更新为「${STATUS_BADGE[nextStatus].label}」` });
  };

  const handleDelete = async (item: MotionTemplateItem) => {
    setDeletingId(item.id);
    try {
      await deleteMotionTemplate(item.id);
      setItems((prev) => prev.filter((m) => m.id !== item.id));
      setToast({ ok: true, text: `已删除私有动作模板「${item.name}」` });
    } catch (err) {
      setToast({ ok: false, text: err instanceof Error ? err.message : '删除动作模板失败' });
    } finally {
      setDeletingId(null);
      setConfirmDeleteId(null);
    }
  };

  return (
    <div className="space-y-4">
      {/* 顶部筛选与操作栏 */}
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="检索动作模板名称或 ID..."
              className="studio-input rounded-xl py-1.5 pl-8 pr-3 text-xs w-56"
            />
          </div>

          <select
            value={typeFilter}
            onChange={(e) => setTypeFilter(e.target.value as 'all' | ExtractType)}
            className="studio-input rounded-xl px-3 py-1.5 text-xs"
          >
            <option value="all">全部类型</option>
            <option value="white_model">人体白模</option>
            <option value="depth">时序深度</option>
          </select>

          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value as 'all' | ReviewStatus)}
            className="studio-input rounded-xl px-3 py-1.5 text-xs"
          >
            <option value="all">全部验收状态</option>
            <option value="approved">已通过验收</option>
            <option value="pending_review">待质量验收</option>
            <option value="rejected">需重新提取</option>
          </select>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => setImportOpen(true)}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>导入已有白模</span>
          </button>
        </div>
      </div>

      {toast && (
        <div
          className={`rounded-xl border px-4 py-2 text-xs ${
            toast.ok
              ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--text-primary)]'
              : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
          }`}
        >
          {toast.text}
        </div>
      )}

      {/* 模板卡片网格 */}
      {loading && items.length === 0 ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载动作素材库...</div>
      ) : filtered.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">
          当前筛选下暂无动作模板，可先在「提取深度/白模」生成或点击右上角「导入已有白模」。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {filtered.map((item) => {
            const st = STATUS_BADGE[item.review_status] ?? STATUS_BADGE.pending_review;
            const checklist = item.review_checklist || { subject_clear: false, motion_smooth: false, no_ghosting: false };
            const previewSrc =
              item.preview_url ||
              (item.output_asset_id ? `/api/v1/assets/${encodeURIComponent(item.output_asset_id)}/download?inline=1` : '');
            const isPrivate = Boolean(item.workspace_id);
            return (
              <div key={item.id} className="studio-card flex flex-col justify-between rounded-2xl p-4">
                <div>
                  <div className="relative mb-3 flex aspect-video items-center justify-center overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
                    {previewSrc ? (
                      <video src={previewSrc} controls muted loop playsInline preload="metadata" className="h-full w-full object-cover" />
                    ) : (
                      <div className="flex flex-col items-center gap-1 text-[var(--text-muted)]">
                        <span className="font-mono text-xs font-semibold text-[var(--accent)]">
                          {item.template_type === 'white_model' ? 'WHITE MODEL · 骨架序列' : 'TEMPORAL DEPTH · 深度图'}
                        </span>
                        <span className="text-[11px]">{item.long_side}px · {item.window_sec}s 采样窗</span>
                      </div>
                    )}
                  <span
                    className="absolute left-2.5 top-2.5 inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium"
                    style={{ color: st.color, backgroundColor: st.bg }}
                  >
                    {item.review_status === 'approved' ? (
                      <CheckCircle2 className="h-3 w-3" />
                    ) : item.review_status === 'rejected' ? (
                      <XCircle className="h-3 w-3" />
                    ) : (
                      <Clock className="h-3 w-3" />
                    )}
                    <span>{st.label}</span>
                  </span>
                  {item.has_audio && (
                    <span className="absolute right-2.5 top-2.5 inline-flex items-center gap-1 rounded-full bg-[var(--bg-overlay)] px-2 py-0.5 text-[10px] text-[var(--accent-fg)]">
                      <Volume2 className="h-3 w-3" />
                      <span>含原声</span>
                    </span>
                  )}
                </div>

                <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{item.name}</h3>
                <div className="mt-1 flex flex-wrap items-center gap-2 font-mono text-[11px] text-[var(--text-muted)]">
                  <span>{item.id}</span>
                  <span>· {item.duration_sec ?? item.window_sec}s</span>
                  <span>· {item.created_at}</span>
                </div>

                <div className="mt-2.5 flex flex-wrap gap-1.5 text-[10px]">
                  {[
                    { ok: checklist.subject_clear, label: '主体清晰' },
                    { ok: checklist.motion_smooth, label: '动作连贯' },
                    { ok: checklist.no_ghosting, label: '无重影' },
                  ].map((tag) => (
                    <span
                      key={tag.label}
                      className="rounded-md border px-2 py-0.5"
                      style={{
                        borderColor: tag.ok ? 'var(--status-ok)' : 'var(--border-subtle)',
                        color: tag.ok ? 'var(--status-ok)' : 'var(--text-muted)',
                        backgroundColor: tag.ok ? 'var(--status-ok-soft)' : 'var(--bg-elevated)',
                      }}
                    >
                      {tag.ok ? '✓' : '○'} {tag.label}
                    </span>
                  ))}
                </div>
              </div>

                <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-[var(--border-subtle)] pt-3">
                  <button
                    type="button"
                    onClick={() => setReviewItem(item)}
                    className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
                  >
                    <ShieldCheck className="h-3.5 w-3.5" />
                    <span>质量验收</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => navigate(`/video-replica?tab=white-model&motion=${encodeURIComponent(item.id)}`)}
                    className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                  >
                    <span>送往视频复刻</span>
                    <ArrowRight className="h-3.5 w-3.5" />
                  </button>
                  {isPrivate && (
                    confirmDeleteId === item.id ? (
                      <div className="inline-flex items-center gap-1">
                        <button
                          type="button"
                          disabled={deletingId === item.id}
                          onClick={() => void handleDelete(item)}
                          className="rounded-lg bg-[var(--status-err)] px-2 py-1 text-[11px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                        >
                          {deletingId === item.id ? '删除中' : '确认删除'}
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDeleteId(null)}
                          className="rounded-lg border border-[var(--border-subtle)] px-2 py-1 text-[11px] text-[var(--text-secondary)]"
                        >
                          取消
                        </button>
                      </div>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmDeleteId(item.id)}
                        className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                        aria-label={`删除私有模板 ${item.name}`}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    )
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}

      <MotionImportModal open={importOpen} onClose={() => setImportOpen(false)} onSubmit={handleImport} />
      <MotionReviewModal item={reviewItem} onClose={() => setReviewItem(null)} onApprove={handleApprove} />
    </div>
  );
};
