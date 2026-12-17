import React, { useCallback, useEffect, useState } from 'react';
import { AlertTriangle, CheckCircle2, Film, Play, Plus, RefreshCw, Scissors, Sliders, Trash2 } from 'lucide-react';
import { isActiveTaskStatus, useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { formatFrameTimecode } from './constants';
import { ReviewEditorModal } from './ReviewEditorModal';
import type { ClipCandidate, ClipProject } from './types';

interface TaskCenterTabProps {
  projects: ClipProject[];
  loading?: boolean;
  loadError?: string | null;
  selectedProjectId: string | null;
  onSelectProject: (id: string) => void;
  onRefreshProjects: () => void;
  onCreateProject: () => void;
  onDeleteProject: (projectId: string) => Promise<void>;
  onProjectRendered: (projectId: string) => void;
}

const STATUS_BADGE: Record<ClipProject['status'], { label: string; color: string; bg: string }> = {
  draft: { label: '草稿', color: 'var(--text-secondary)', bg: 'var(--bg-elevated)' },
  analyzing: { label: 'ASR/高光分析中', color: 'var(--accent)', bg: 'var(--accent-soft)' },
  reviewing: { label: '待审片精修', color: 'var(--status-warn)', bg: 'var(--status-warn-soft)' },
  rendering: { label: '动效渲染中', color: 'var(--accent)', bg: 'var(--accent-soft)' },
  completed: { label: '已交付成片', color: 'var(--status-ok)', bg: 'var(--status-ok-soft)' },
  failed: { label: '处理异常', color: 'var(--status-err)', bg: 'var(--status-err-soft)' },
};

export const TaskCenterTab: React.FC<TaskCenterTabProps> = ({
  projects,
  loading = false,
  loadError = null,
  selectedProjectId,
  onSelectProject,
  onRefreshProjects,
  onCreateProject,
  onDeleteProject,
  onProjectRendered,
}) => {
  const activeProject = projects.find((p) => p.id === selectedProjectId) ?? projects[0] ?? null;
  const [candidates, setCandidates] = useState<ClipCandidate[]>([]);
  const [editingCandidate, setEditingCandidate] = useState<ClipCandidate | null>(null);
  const [loadingCands, setLoadingCands] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const loadCandidates = useCallback(async (projectId: string) => {
    setLoadingCands(true);
    try {
      const res = await api.get<{ items?: ClipCandidate[] } | ClipCandidate[]>(
        `/api/v1/clips/projects/${encodeURIComponent(projectId)}/candidates`,
      );
      const list = Array.isArray(res) ? res : res.items ?? [];
      setCandidates(list);
    } catch (err) {
      setCandidates([]);
      setStatusMsg({ ok: false, text: err instanceof Error ? err.message : '加载候选切片失败，请刷新重试。' });
    } finally {
      setLoadingCands(false);
    }
  }, []);

  useEffect(() => {
    if (activeProject) {
      setStatusMsg(null);
      void loadCandidates(activeProject.id);
    } else {
      setCandidates([]);
    }
  }, [activeProject?.id, loadCandidates]);

  useAuthRefresh(() => {
    if (activeProject) void loadCandidates(activeProject.id);
  });

  useActiveTaskPolling(
    Boolean(activeProject && isActiveTaskStatus(activeProject.status)),
    () => {
      if (activeProject) return loadCandidates(activeProject.id);
    },
    { intervalMs: 2500 },
  );

  const handleManualAdd = async () => {
    if (!activeProject) return;
    setStatusMsg(null);
    const payload = {
      title: `手动标注候选切片 #${candidates.length + 1}`,
      start_frame: 0,
      end_frame: 300,
      fps: 30,
      framing_mode: 'keep_full',
    };
    try {
      const created = await api.post<ClipCandidate>(
        `/api/v1/clips/projects/${encodeURIComponent(activeProject.id)}/candidates`,
        payload,
      );
      setCandidates((prev) => [created, ...prev]);
      setStatusMsg({ ok: true, text: '已创建候选切片，点击即可进入审片编辑器微调入出点。' });
    } catch (err) {
      setStatusMsg({ ok: false, text: err instanceof Error ? err.message : '手动创建候选切片失败。' });
    }
  };

  const handleRenderProject = async (projectId: string) => {
    setStatusMsg({ ok: true, text: '正在提交包装渲染任务...' });
    try {
      await api.post(`/api/v1/clips/projects/${encodeURIComponent(projectId)}/render`, {});
      setStatusMsg({ ok: true, text: '已提交动效渲染队列，渲染完成后将在「成品中心」提供 MP4 播放与导出。' });
      onProjectRendered(projectId);
    } catch (err) {
      setStatusMsg({ ok: false, text: err instanceof Error ? err.message : '提交包装渲染失败，请检查工程状态后重试。' });
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <aside className="space-y-3 lg:col-span-4">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">剪辑工程列表（{projects.length}）</h2>
          <button type="button" onClick={onRefreshProjects} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
            <RefreshCw className="h-3 w-3" />刷新
          </button>
        </div>
        {loadError && (
          <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
            {loadError}
          </div>
        )}
        {loading && projects.length === 0 ? (
          <div className="studio-card rounded-xl p-5 text-center text-xs text-[var(--text-muted)]">正在加载剪辑工程...</div>
        ) : projects.length === 0 ? (
          <div className="studio-card space-y-3 rounded-xl p-5 text-center">
            <p className="text-xs text-[var(--text-muted)]">当前工作空间还没有剪辑工程</p>
            <button
              type="button"
              onClick={onCreateProject}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>新建剪辑工程</span>
            </button>
          </div>
        ) : (
          <div className="space-y-2.5">
            {projects.map((p) => {
              const st = STATUS_BADGE[p.status] ?? STATUS_BADGE.draft;
              const selected = activeProject?.id === p.id;
              const confirming = confirmDeleteId === p.id;
              return (
                <div
                  key={p.id}
                  className={`studio-card rounded-xl p-3.5 transition-colors ${selected ? 'border-[var(--accent)] bg-[var(--accent-soft)]' : 'hover:border-[var(--border-strong)]'}`}
                >
                  <button
                    type="button"
                    onClick={() => onSelectProject(p.id)}
                    className="w-full text-left"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="rounded-full px-2 py-0.5 text-[10px] font-medium" style={{ color: st.color, backgroundColor: st.bg }}>{st.label}</span>
                      <span className="font-mono text-[10px] text-[var(--text-muted)]">{p.aspect_ratio} · {p.resolution}</span>
                    </div>
                    <div className="mt-2 truncate text-xs font-semibold text-[var(--text-primary)]">{p.name}</div>
                    <div className="mt-1 flex items-center justify-between text-[11px] text-[var(--text-muted)]">
                      <span>{p.source_assets?.length ?? 0} 路素材</span>
                      <span>{p.created_at}</span>
                    </div>
                  </button>
                  <div className="mt-2 flex items-center justify-end gap-1.5 border-t border-[var(--border-subtle)] pt-2">
                    {confirming ? (
                      <>
                        <button
                          type="button"
                          disabled={deletingId === p.id}
                          onClick={async () => {
                            setDeletingId(p.id);
                            try {
                              await onDeleteProject(p.id);
                              setStatusMsg({ ok: true, text: `已删除剪辑工程「${p.name}」` });
                            } catch (err) {
                              setStatusMsg({ ok: false, text: err instanceof Error ? err.message : '删除剪辑工程失败' });
                            } finally {
                              setDeletingId(null);
                              setConfirmDeleteId(null);
                            }
                          }}
                          className="rounded-md bg-[var(--status-err)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                        >
                          {deletingId === p.id ? '删除中...' : '确认删除'}
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDeleteId(null)}
                          className="rounded-md border border-[var(--border-subtle)] px-2 py-0.5 text-[10px] text-[var(--text-secondary)]"
                        >
                          取消
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmDeleteId(p.id)}
                        className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[10px] text-[var(--text-muted)] hover:text-[var(--status-err)]"
                      >
                        <Trash2 className="h-3 w-3" />
                        <span>删除工程</span>
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </aside>

      <section className="space-y-4 lg:col-span-8">
        {activeProject ? (
          <>
            <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
              <div>
                <h3 className="text-sm font-semibold text-[var(--text-primary)]">{activeProject.name}</h3>
                <p className="mt-0.5 text-xs text-[var(--text-secondary)]">点击任意候选切片进入深度审片编辑器（前后 20s 试听 / 30fps 帧微调 / 字幕纠错 / 多机位校准）</p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <button type="button" onClick={() => void handleManualAdd()} className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)]">
                  <Plus className="h-3.5 w-3.5" />手动标候选
                </button>
                <button type="button" onClick={() => void handleRenderProject(activeProject.id)} className="inline-flex items-center gap-1 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)]">
                  <Play className="h-3.5 w-3.5" />整工程包装渲染
                </button>
              </div>
            </div>
            {statusMsg && (
              <div
                className={`rounded-xl px-3.5 py-2 text-xs ${
                  statusMsg.ok
                    ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
                }`}
              >
                {statusMsg.text}
              </div>
            )}
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              {loadingCands ? (
                <div className="studio-card col-span-full rounded-2xl p-6 text-center text-xs text-[var(--text-muted)]">正在加载高光候选切片...</div>
              ) : candidates.length === 0 ? (
                <div className="studio-card col-span-full space-y-2 rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">
                  <p>当前工程尚无高光候选切片（等待 AI 分析完成，或点击上方「手动标候选」新建切片）。</p>
                </div>
              ) : (
                candidates.map((cand) => (
                  <div key={cand.id} className="studio-card flex flex-col justify-between rounded-2xl p-4">
                    <div>
                      <div className="flex items-center justify-between gap-2">
                        <span className="inline-flex items-center gap-1 font-mono text-[11px] text-[var(--accent)]">
                          <Scissors className="h-3.5 w-3.5" />
                          {formatFrameTimecode(cand.start_frame, cand.fps)} → {formatFrameTimecode(cand.end_frame, cand.fps)}
                        </span>
                        <span className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${cand.approval_status === 'approved' ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : cand.approval_status === 'rejected' ? 'bg-[var(--status-err-soft)] text-[var(--status-err)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                          {cand.approval_status === 'approved' ? '已批准' : cand.approval_status === 'rejected' ? '已驳回' : '待审片'}
                        </span>
                      </div>
                      <h4 className="mt-2 text-xs font-semibold text-[var(--text-primary)]">{cand.title}</h4>
                      <div className="mt-2 flex flex-wrap items-center gap-2 text-[11px] text-[var(--text-secondary)]">
                        <span className="inline-flex items-center gap-1"><CheckCircle2 className="h-3 w-3 text-[var(--status-ok)]" />语义完整度 {Math.round(cand.semantic_score * 100)}%</span>
                        <span className="inline-flex items-center gap-1"><Film className="h-3 w-3" />{cand.subtitle_cues?.length ?? 0} 句字幕</span>
                      </div>
                      {cand.risk_flags?.length > 0 && (
                        <div className="mt-2 flex items-start gap-1.5 rounded-lg bg-[var(--status-warn-soft)] px-2.5 py-1.5 text-[11px] text-[var(--status-warn)]">
                          <AlertTriangle className="mt-0.5 h-3 w-3 shrink-0" />
                          <span>{cand.risk_flags.join('；')}</span>
                        </div>
                      )}
                    </div>
                    <button type="button" onClick={() => setEditingCandidate(cand)} className="mt-3.5 inline-flex w-full items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] py-2 text-xs font-semibold text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] transition-colors">
                      <Sliders className="h-3.5 w-3.5" />进入帧级审片编辑器
                    </button>
                  </div>
                ))
              )}
            </div>
          </>
        ) : (
          <div className="studio-card flex flex-col items-center justify-center gap-3 rounded-2xl p-10 text-center">
            <Scissors className="h-8 w-8 text-[var(--accent)]" />
            <div className="text-sm font-semibold text-[var(--text-primary)]">暂无剪辑工程</div>
            <p className="max-w-md text-xs text-[var(--text-muted)]">
              上传视频素材并创建智能剪辑工程后，可在此处对 AI 生成的高光候选进行 30fps 帧级审片精修与整工程渲染。
            </p>
            <button
              type="button"
              onClick={onCreateProject}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)]"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>新建剪辑工程</span>
            </button>
          </div>
        )}
      </section>

      {activeProject && editingCandidate && (
        <ReviewEditorModal
          project={activeProject}
          candidate={editingCandidate}
          onClose={() => setEditingCandidate(null)}
          onUpdated={(next) => {
            setCandidates((prev) => prev.map((c) => (c.id === next.id ? next : c)));
            setEditingCandidate(next);
          }}
          onReload={() => {
            void loadCandidates(activeProject.id);
            onRefreshProjects();
          }}
          onTriggerRender={(pid) => {
            void handleRenderProject(pid);
            setEditingCandidate(null);
          }}
        />
      )}
    </div>
  );
};
