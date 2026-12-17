import React, { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowRight, CheckCircle2, Clock, Eye, Film, Import, Loader2, Wand2 } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { MotionCreateModal } from './MotionCreateModals';
import { MotionReviewModal } from './MotionReviewModal';
import { OpenDatasetsPanel } from './OpenDatasetsPanel';
import {
  normalizeMotionTemplates,
  normalizeOpenDatasets,
  type MotionTemplateItem,
  type OpenDatasetItem,
} from './types';

/** 12 角色资源库 - 视频模板库（白模提取、导入、人工验收与开源动作数据集许可） */
export const MotionTemplateView: React.FC = () => {
  const navigate = useNavigate();
  const [templates, setTemplates] = useState<MotionTemplateItem[]>([]);
  const [datasets, setDatasets] = useState<OpenDatasetItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [createMode, setCreateMode] = useState<'from-video' | 'import' | null>(null);
  const [reviewTarget, setReviewTarget] = useState<MotionTemplateItem | null>(null);
  const [deleteErr, setDeleteErr] = useState<string | null>(null);

  const handleDeleteTemplate = async (tpl: MotionTemplateItem) => {
    setDeleteErr(null);
    try {
      await api.delete(`/api/v1/motion-templates/${encodeURIComponent(tpl.id)}`);
      setTemplates((prev) => prev.filter((x) => x.id !== tpl.id));
    } catch (err) {
      setDeleteErr(err instanceof Error ? err.message : '删除白模模板失败');
    }
  };

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      const [tplRes, dsRes] = await Promise.all([
        api.get<unknown>('/api/v1/motion-templates').catch(() => []),
        api.get<unknown>('/api/v1/motion-templates/open-datasets').catch(() => []),
      ]);
      setTemplates(normalizeMotionTemplates(tplRes));
      setDatasets(normalizeOpenDatasets(dsRes));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  useAuthRefresh(() => void loadAll());

  return (
    <div className="space-y-5">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div>
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">人体白模与动作视频模板库</h2>
          <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
            支持从彩色原片按 512/768 长边与 5s/8s 窗口提取白模，或直接导入已有白模并执行人工验收。
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" onClick={() => setCreateMode('from-video')} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
            <Wand2 className="h-3.5 w-3.5" /> 从彩色原片制白模
          </button>
          <button type="button" onClick={() => setCreateMode('import')} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:bg-[var(--bg-hover)]">
            <Import className="h-3.5 w-3.5" /> 导入已有白模
          </button>
        </div>
      </div>

      {deleteErr && (
        <div className="rounded-xl bg-[var(--status-err-soft)] px-4 py-2 text-xs text-[var(--status-err)]">
          {deleteErr}
        </div>
      )}

      {loading ? (
        <div className="flex items-center justify-center py-14 text-xs text-[var(--text-muted)]">
          <Loader2 className="mr-2 h-4 w-4 animate-spin" /> 加载视频动作模板...
        </div>
      ) : templates.length === 0 ? (
        <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
          暂无白模视频模板，点击上方按钮即可从彩色原片制作或直接导入。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {templates.map((tpl) => {
            const pending = tpl.review_status === 'pending_review';
            const isPrivate =
              Boolean(tpl.workspace_id) &&
              !tpl.is_public &&
              tpl.source_type !== 'preset' &&
              tpl.source_type !== 'builtin' &&
              tpl.source_type !== 'open_dataset';
            const rawThumb = (tpl.thumbnail_url || tpl.thumbnail_path || '').trim();
            const thumbSrc = rawThumb
              ? toThumbnailUrl(/^(https?:\/\/|data:|blob:|\/)/i.test(rawThumb) ? rawThumb : `/${rawThumb}`)
              : '';
            return (
              <div key={tpl.id} className="studio-card flex flex-col justify-between overflow-hidden rounded-2xl p-4 space-y-3">
                <div className="space-y-2">
                  {thumbSrc && (
                    <div className="aspect-video w-full overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
                      <img src={thumbSrc} alt={tpl.name} loading="lazy" className="h-full w-full object-cover" />
                    </div>
                  )}
                  <div className="flex items-center justify-between gap-2">
                    <span
                      className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium"
                      style={{
                        backgroundColor: pending ? 'var(--status-warn-soft)' : 'var(--status-ok-soft)',
                        color: pending ? 'var(--status-warn)' : 'var(--status-ok)',
                      }}
                    >
                      {pending ? <Clock className="h-3 w-3" /> : <CheckCircle2 className="h-3 w-3" />}
                      {pending ? '待人工验收' : '已验收可用'}
                    </span>
                    <span className="font-mono text-[10px] text-[var(--text-muted)]">{tpl.long_side || 512}px · {tpl.window_sec || 5}s</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Film className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                    <h3 className="truncate text-xs font-semibold text-[var(--text-primary)]">{tpl.name}</h3>
                  </div>
                  <div className="flex flex-wrap gap-1.5 font-mono text-[10px] text-[var(--text-muted)]">
                    <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5">{tpl.source_type || 'extracted'}</span>
                    <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5">{tpl.template_type || 'white_model'}</span>
                    {tpl.source_video_asset_id && <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5">含关联原片</span>}
                  </div>
                </div>
                <div className="flex items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2.5">
                  <span className="truncate font-mono text-[10px] text-[var(--text-muted)]">{tpl.id}</span>
                  <div className="flex shrink-0 items-center gap-1.5">
                    {pending ? (
                      <button type="button" onClick={() => setReviewTarget(tpl)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--status-warn)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)]">
                        <Eye className="h-3 w-3" /> 人工验收
                      </button>
                    ) : (
                      <button
                        type="button"
                        onClick={() =>
                          navigate(`/video-replica?tab=white-model&motion=${encodeURIComponent(tpl.id)}`, {
                            state: { motionTemplate: tpl },
                          })
                        }
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] transition-colors"
                      >
                        送入视频复刻 <ArrowRight className="h-3 w-3" />
                      </button>
                    )}
                    {isPrivate && (
                      <InlineDeleteConfirm
                        compact
                        title={`删除私有白模模板「${tpl.name}」`}
                        confirmLabel="删"
                        onConfirm={() => handleDeleteTemplate(tpl)}
                      />
                    )}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}

      <OpenDatasetsPanel datasets={datasets} />
      <MotionCreateModal mode={createMode} onClose={() => setCreateMode(null)} onCreated={() => void loadAll()} />
      <MotionReviewModal
        template={reviewTarget}
        onClose={() => setReviewTarget(null)}
        onApproved={(id) => setTemplates((prev) => prev.map((x) => (x.id === id ? { ...x, review_status: 'approved' } : x)))}
      />
    </div>
  );
};
