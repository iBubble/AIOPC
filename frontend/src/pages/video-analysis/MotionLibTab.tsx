import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowRight, CheckCircle2, Clock, Play, Plus, Search, ShieldCheck, Trash2, Volume2, X, XCircle } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { approveMotionTemplate, deleteMotionTemplate, fetchMotionTemplates, importMotionTemplate } from './api';
import { MotionImportModal } from './MotionImportModal';
import { MotionReviewModal } from './MotionReviewModal';
import type { ExtractType, MotionTemplateItem, ReviewChecklist, ReviewStatus } from './types';

function normalizeMediaPath(raw?: string): string {
  const s = (raw || '').trim();
  if (!s) return '';
  return /^(https?:|data:|blob:|\/)/i.test(s) ? s : `/${s}`;
}

function resolveMotionCoverUrl(item: MotionTemplateItem): string {
  const thumb = normalizeMediaPath(item.thumbnail_url);
  if (thumb) return toThumbnailUrl(thumb);
  const preview = normalizeMediaPath(item.preview_url);
  if (preview && /\.(png|jpe?g|webp|svg)(\?|$)/i.test(preview)) {
    return toThumbnailUrl(preview);
  }
  return '';
}

function resolveMotionVideoSrc(item: MotionTemplateItem): string {
  const direct = normalizeMediaPath(item.video_url || item.preview_url || item.source_video_url || item.source_preview_url);
  if (direct && !/\.(png|jpe?g|webp|svg)(\?|$)/i.test(direct)) return direct;
  if (item.output_asset_id) {
    return `/api/v1/assets/${encodeURIComponent(item.output_asset_id)}/download?inline=1`;
  }
  return '';
}

function resolveMotionChecklist(item: MotionTemplateItem): ReviewChecklist {
  const raw = item.review_checklist || {};
  const isApproved = item.review_status === 'approved' || item.approved === true || item.is_public === true;
  if (isApproved) {
    return {
      subject_clear: raw.subject_clear !== false,
      motion_smooth: raw.motion_smooth !== false,
      no_ghosting: raw.no_ghosting !== false,
    };
  }
  return {
    subject_clear: Boolean(raw.subject_clear),
    motion_smooth: Boolean(raw.motion_smooth),
    no_ghosting: Boolean(raw.no_ghosting),
  };
}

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
  const [playItem, setPlayItem] = useState<MotionTemplateItem | null>(null);
  const [brokenCovers, setBrokenCovers] = useState<Record<string, boolean>>({});
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [toast, setToast] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    if (!playItem) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setPlayItem(null);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [playItem]);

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
            const effectiveStatus: ReviewStatus =
              item.review_status || (item.approved || item.is_public ? 'approved' : 'pending_review');
            const st = STATUS_BADGE[effectiveStatus] ?? STATUS_BADGE.pending_review;
            const checklist = resolveMotionChecklist(item);
            const coverSrc = resolveMotionCoverUrl(item);
            const videoSrc = resolveMotionVideoSrc(item);
            const showCover = Boolean(coverSrc) && !brokenCovers[item.id];
            const isPrivate = item.is_public !== true && Boolean(item.workspace_id);
            return (
              <div key={item.id} className="studio-card flex flex-col justify-between rounded-2xl p-4">
                <div>
                  <div
                    role={videoSrc ? 'button' : undefined}
                    tabIndex={videoSrc ? 0 : undefined}
                    onClick={() => videoSrc && setPlayItem(item)}
                    onKeyDown={(e) => {
                      if (videoSrc && (e.key === 'Enter' || e.key === ' ')) {
                        e.preventDefault();
                        setPlayItem(item);
                      }
                    }}
                    className={`group relative mb-3 flex aspect-video items-center justify-center overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] ${
                      videoSrc ? 'cursor-pointer' : ''
                    }`}
                  >
                    {showCover ? (
                      <img
                        src={coverSrc}
                        alt={item.name}
                        loading="lazy"
                        className="h-full w-full object-cover transition-transform duration-200 group-hover:scale-[1.02]"
                        onError={() => setBrokenCovers((prev) => ({ ...prev, [item.id]: true }))}
                      />
                    ) : videoSrc ? (
                      <video
                        src={`${videoSrc}#t=0.1`}
                        muted
                        playsInline
                        preload="metadata"
                        className="h-full w-full object-cover"
                      />
                    ) : (
                      <div className="flex flex-col items-center gap-1 text-[var(--text-muted)]">
                        <span className="font-mono text-xs font-semibold text-[var(--accent)]">
                          {item.template_type === 'white_model' ? 'WHITE MODEL · 骨架序列' : 'TEMPORAL DEPTH · 深度图'}
                        </span>
                        <span className="text-[11px]">{item.long_side}px · {item.window_sec}s 采样窗</span>
                      </div>
                    )}
                    {videoSrc && (
                      <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-[var(--bg-overlay)] opacity-0 transition-opacity group-hover:opacity-100">
                        <span className="inline-flex items-center gap-1.5 rounded-full bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)]">
                          <Play className="h-3.5 w-3.5 fill-current" />
                          <span>点击播放预览</span>
                        </span>
                      </div>
                    )}
                  <span
                    className="absolute left-2.5 top-2.5 inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium"
                    style={{ color: st.color, backgroundColor: st.bg }}
                  >
                    {effectiveStatus === 'approved' ? (
                      <CheckCircle2 className="h-3 w-3" />
                    ) : effectiveStatus === 'rejected' ? (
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
                        aria-label={`删除 ${item.name}`}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    )
                  )}
                </div>
                <GenerationTimingBar
                  startedAt={item.started_at}
                  finishedAt={item.finished_at}
                  generationDurationMs={item.generation_duration_ms}
                  variant="compact"
                />
              </div>
            );
          })}
        </div>
      )}

      <MotionImportModal open={importOpen} onClose={() => setImportOpen(false)} onSubmit={handleImport} />
      <MotionReviewModal item={reviewItem} onClose={() => setReviewItem(null)} onApprove={handleApprove} />

      {playItem && (
        <div
          onClick={() => setPlayItem(null)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="studio-card w-full max-w-2xl overflow-hidden rounded-2xl shadow-[var(--shadow-popover)]"
          >
            <div className="flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-5 py-3.5">
              <div className="min-w-0">
                <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{playItem.name}</h3>
                <p className="mt-0.5 font-mono text-[11px] text-[var(--text-muted)]">
                  {playItem.template_type === 'white_model' ? '人体白模' : '时序深度'} · {playItem.long_side}px · {playItem.duration_sec ?? playItem.window_sec}s
                </p>
              </div>
              <button
                type="button"
                onClick={() => setPlayItem(null)}
                className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                aria-label="关闭预览弹窗"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="p-4">
              {resolveMotionVideoSrc(playItem) ? (
                <video
                  src={resolveMotionVideoSrc(playItem)}
                  poster={normalizeMediaPath(playItem.thumbnail_url) || undefined}
                  controls
                  autoPlay
                  loop
                  playsInline
                  className="max-h-[65vh] w-full rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] object-contain"
                />
              ) : (
                <div className="py-10 text-center text-xs text-[var(--text-muted)]">当前模板暂无可播放视频流</div>
              )}
              <div className="mt-4 flex justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setPlayItem(null)}
                  className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 text-xs font-medium text-[var(--text-secondary)]"
                >
                  关闭
                </button>
                <button
                  type="button"
                  onClick={() => {
                    const targetId = playItem.id;
                    setPlayItem(null);
                    navigate(`/video-replica?tab=white-model&motion=${encodeURIComponent(targetId)}`);
                  }}
                  className="inline-flex items-center gap-1 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                >
                  <span>送往视频复刻</span>
                  <ArrowRight className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
