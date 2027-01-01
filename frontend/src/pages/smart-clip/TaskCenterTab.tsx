import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  CheckCircle2,
  Film,
  Layers,
  Merge,
  Play,
  Plus,
  RefreshCw,
  Scissors,
  Sliders,
} from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { isActiveTaskStatus, useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import type { PaginatedData, TaskRecord } from '@/types/api';
import { formatFrameTimecode } from './constants';
import { ReviewEditorModal } from './ReviewEditorModal';
import {
  clipV2Api,
  FRAMING_OPTIONS_V2,
  normalizeCandidateRanges,
  normalizeMulticamOffsets,
  type ClipCandidateV2,
  type ClipProjectV2,
  type RenderProjectPayload,
} from './typesV2';

interface TaskCenterTabProps {
  projects: ClipProjectV2[];
  loading?: boolean;
  loadError?: string | null;
  selectedProjectId: string | null;
  onSelectProject: (id: string) => void;
  onRefreshProjects: () => void;
  onCreateProject: () => void;
  onDeleteProject: (projectId: string) => Promise<void>;
  onProjectRendered: (projectId: string) => void;
}

const STATUS_BADGE: Record<ClipProjectV2['status'], { label: string; color: string; bg: string }> = {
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
  const [statusFilter, setStatusFilter] = useState<'all' | ClipProjectV2['status']>('all');
  const [projectDetail, setProjectDetail] = useState<ClipProjectV2 | null>(null);
  const [candidates, setCandidates] = useState<ClipCandidateV2[]>([]);
  const [selectedCandIds, setSelectedCandIds] = useState<string[]>([]);
  const [editingCandidate, setEditingCandidate] = useState<ClipCandidateV2 | null>(null);
  const [projectTasks, setProjectTasks] = useState<TaskRecord[]>([]);
  const [renderQuality, setRenderQuality] = useState<'draft' | 'standard' | 'high'>('high');
  const [loadingCands, setLoadingCands] = useState(false);
  const [statusMsg, setStatusMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const filteredProjects = useMemo(
    () => (statusFilter === 'all' ? projects : projects.filter((p) => p.status === statusFilter)),
    [projects, statusFilter],
  );
  const syncOffsets = useMemo(
    () => normalizeMulticamOffsets(projectDetail?.multicam_sync ?? activeProject?.multicam_sync),
    [projectDetail?.multicam_sync, activeProject?.multicam_sync],
  );

  const loadProjectState = useCallback(async (projectId: string) => {
    setLoadingCands(true);
    try {
      const [detailRes, candsRes, tasksRes] = await Promise.all([
        clipV2Api.getProject(projectId).catch(() => null),
        clipV2Api.listCandidates(projectId),
        api.get<PaginatedData<TaskRecord> | TaskRecord[]>('/api/v1/tasks', { query: { module: 'clip', page_size: 20 } }).catch(() => []),
      ]);
      if (detailRes) setProjectDetail(detailRes);
      const list = Array.isArray(candsRes) ? candsRes : candsRes.items ?? [];
      setCandidates(list);
      const taskList = Array.isArray(tasksRes) ? tasksRes : tasksRes.items ?? [];
      setProjectTasks(
        taskList.filter((t) => {
          const snap = (t.params_snapshot ?? {}) as Record<string, unknown>;
          return snap.project_id === projectId;
        }),
      );
    } catch (err) {
      setCandidates([]);
      setStatusMsg({ ok: false, text: err instanceof Error ? err.message : '加载候选切片失败，请刷新重试。' });
    } finally {
      setLoadingCands(false);
    }
  }, []);

  useEffect(() => {
    setSelectedCandIds([]);
    if (activeProject) {
      setStatusMsg(null);
      void loadProjectState(activeProject.id);
    } else {
      setProjectDetail(null);
      setCandidates([]);
      setProjectTasks([]);
    }
  }, [activeProject?.id, loadProjectState]);

  useAuthRefresh(() => {
    if (activeProject) void loadProjectState(activeProject.id);
  });

  useActiveTaskPolling(
    Boolean(activeProject && (isActiveTaskStatus(activeProject.status) || projectTasks.some((t) => isActiveTaskStatus(t.status)))),
    () => (activeProject ? loadProjectState(activeProject.id) : undefined),
    { intervalMs: 2500 },
  );

  const handleManualAdd = async () => {
    if (!activeProject) return;
    setStatusMsg(null);
    try {
      const created = await clipV2Api.createCandidate(activeProject.id, {
        title: `手动标注候选切片 #${candidates.length + 1}`,
        start_frame: 0,
        end_frame: 300,
        fps: 30,
        framing_mode: 'face_track',
      });
      setCandidates((prev) => [created, ...prev]);
      setStatusMsg({ ok: true, text: '已创建候选切片，点击「进入帧级审片工作台」即可微调多区间与字幕。' });
    } catch (err) {
      setStatusMsg({ ok: false, text: err instanceof Error ? err.message : '手动创建候选切片失败。' });
    }
  };

  const handleMergeSelected = async () => {
    if (!activeProject || selectedCandIds.length < 2) return;
    setStatusMsg(null);
    try {
      const merged = await clipV2Api.mergeCandidates(activeProject.id, {
        candidate_ids: selectedCandIds,
        title: `合并切片 (${selectedCandIds.length} 段)`,
      });
      setSelectedCandIds([]);
      await loadProjectState(activeProject.id);
      setStatusMsg({ ok: true, text: `已将 ${selectedCandIds.length} 条候选合并为「${merged.title}」` });
    } catch (err) {
      setStatusMsg({ ok: false, text: err instanceof Error ? err.message : '合并候选切片失败。' });
    }
  };

  const handleQuickApproval = async (cand: ClipCandidateV2, approval: ClipCandidateV2['approval_status']) => {
    try {
      await clipV2Api.patchCandidate(cand.id, { approval_status: approval });
      setCandidates((prev) => prev.map((c) => (c.id === cand.id ? { ...c, approval_status: approval } : c)));
    } catch (err) {
      setStatusMsg({ ok: false, text: err instanceof Error ? err.message : '更新审批状态失败。' });
    }
  };

  const handleRenderProject = async (projectId: string, opts?: RenderProjectPayload) => {
    setStatusMsg({ ok: true, text: opts?.candidate_id ? '正在提交局部精准渲染任务...' : '正在提交整工程高质量渲染任务...' });
    try {
      await clipV2Api.renderProject(projectId, { quality: renderQuality, ...opts });
      setStatusMsg({ ok: true, text: '已提交渲染队列，完成后可在「成品中心」预览与导出剪映/OTIO/洁净版。' });
      onProjectRendered(projectId);
      void loadProjectState(projectId);
    } catch (err) {
      setStatusMsg({ ok: false, text: err instanceof Error ? err.message : '提交渲染失败，请检查工程状态后重试。' });
    }
  };

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane as="aside" className="space-y-3 lg:col-span-4">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">剪辑工程列表（{filteredProjects.length}）</h2>
          <button type="button" onClick={onRefreshProjects} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
            <RefreshCw className="h-3 w-3" />刷新
          </button>
        </div>

        <div className="flex flex-wrap gap-1.5">
          {([
            ['all', '全部'],
            ['analyzing', '分析中'],
            ['reviewing', '待审片'],
            ['rendering', '渲染中'],
            ['completed', '已完成'],
          ] as const).map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => setStatusFilter(key)}
              className={`rounded-lg px-2.5 py-1 text-[11px] font-medium transition-colors ${statusFilter === key ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}
            >
              {label}
            </button>
          ))}
        </div>

        {loadError && (
          <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
            {loadError}
          </div>
        )}
        {loading && projects.length === 0 ? (
          <div className="studio-card rounded-xl p-5 text-center text-xs text-[var(--text-muted)]">正在加载剪辑工程...</div>
        ) : filteredProjects.length === 0 ? (
          <div className="studio-card space-y-3 rounded-xl p-5 text-center">
            <p className="text-xs text-[var(--text-muted)]">暂无符合条件的剪辑工程</p>
            <button type="button" onClick={onCreateProject} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]">
              <Plus className="h-3.5 w-3.5" /><span>新建剪辑工程</span>
            </button>
          </div>
        ) : (
          <div className="space-y-2.5">
            {filteredProjects.map((p) => {
              const st = STATUS_BADGE[p.status] ?? STATUS_BADGE.draft;
              const selected = activeProject?.id === p.id;
              return (
                <div key={p.id} className={`studio-card rounded-xl p-3.5 transition-colors ${selected ? 'border-[var(--accent)] bg-[var(--accent-soft)]' : 'hover:border-[var(--border-strong)]'}`}>
                  <button type="button" onClick={() => onSelectProject(p.id)} className="w-full text-left">
                    <div className="flex items-center justify-between gap-2">
                      <span className="rounded-full px-2 py-0.5 text-[10px] font-medium" style={{ color: st.color, backgroundColor: st.bg }}>{st.label}</span>
                      <span className="font-mono text-[10px] text-[var(--text-muted)]">{p.aspect_ratio} · {p.resolution}</span>
                    </div>
                    <div className="mt-2 truncate text-xs font-semibold text-[var(--text-primary)]">{p.name}</div>
                    <div className="mt-1 flex items-center justify-between text-[11px] text-[var(--text-muted)]">
                      <span>{p.asset_count ?? p.source_assets?.length ?? 0} 路素材 · {p.candidate_count ?? 0} 切片</span>
                      <span>{p.created_at.slice(0, 16).replace('T', ' ')}</span>
                    </div>
                  </button>
                  <GenerationTimingBar
                    startedAt={p.started_at}
                    finishedAt={p.finished_at}
                    activeDurationMs={p.active_duration_ms}
                    generationDurationMs={p.generation_duration_ms}
                    status={p.status === 'rendering' ? 'running' : p.status}
                    variant="compact"
                  />
                  <div className="mt-2 flex items-center justify-end border-t border-[var(--border-subtle)] pt-2">
                    <InlineDeleteConfirm
                      compact
                      label="删除工程"
                      onConfirm={async () => {
                        await onDeleteProject(p.id);
                        setStatusMsg({ ok: true, text: `已删除剪辑工程「${p.name}」` });
                      }}
                    />
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </SplitScrollPane>

      <SplitScrollPane as="section" className="space-y-4 lg:col-span-8">
        {activeProject ? (
          <>
            <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
              <div className="min-w-0">
                <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{activeProject.name}</h3>
                <p className="mt-0.5 text-xs text-[var(--text-secondary)]">支持多区间 `ranges_json` 精修、5 种构图切换、逐词纠错与快照回滚</p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                {selectedCandIds.length >= 2 && (
                  <button type="button" onClick={() => void handleMergeSelected()} className="inline-flex items-center gap-1 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)]">
                    <Merge className="h-3.5 w-3.5" />合并已选 ({selectedCandIds.length})
                  </button>
                )}
                <button type="button" onClick={() => void handleManualAdd()} className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)]">
                  <Plus className="h-3.5 w-3.5" />手动标候选
                </button>
                <select value={renderQuality} onChange={(e) => setRenderQuality(e.target.value as 'draft' | 'standard' | 'high')} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
                  <option value="high">高质量渲染</option>
                  <option value="standard">标准渲染</option>
                  <option value="draft">极速预览</option>
                </select>
                <button
                  type="button"
                  onClick={() =>
                    void handleRenderProject(
                      activeProject.id,
                      selectedCandIds.length > 0 ? { candidate_ids: selectedCandIds } : undefined,
                    )
                  }
                  className="inline-flex items-center gap-1 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)]"
                >
                  <Play className="h-3.5 w-3.5" />
                  <span>{selectedCandIds.length > 0 ? `渲染所选 (${selectedCandIds.length})` : '整工程高质量渲染'}</span>
                  <PointsCostBadge pricingKey="clip" variant="on-accent" />
                </button>
              </div>
            </div>

            {projectTasks.filter((t) => isActiveTaskStatus(t.status)).map((task) => (
              <TaskProgressCard
                key={task.id || task.task_id}
                task={task}
                hideMediaPreview
                onCancel={async (t) => {
                  await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/cancel`);
                  void loadProjectState(activeProject.id);
                }}
                onDelete={async (t) => {
                  const id = t.id || t.task_id || '';
                  if (!id) return;
                  await api.delete(`/api/v1/tasks/${encodeURIComponent(id)}?delete_asset=1`);
                  void loadProjectState(activeProject.id);
                }}
              />
            ))}

            {syncOffsets.length > 0 && (
              <div className="studio-card flex flex-wrap items-center gap-2 rounded-xl px-4 py-2.5 text-xs">
                <span className="inline-flex items-center gap-1 font-semibold text-[var(--text-primary)]">
                  <Activity className="h-3.5 w-3.5 text-[var(--accent)]" />多机位同步偏移：
                </span>
                {syncOffsets.map((tr, i) => (
                  <span key={i} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
                    #{tr.track_index ?? i + 1} {tr.filename || tr.track_name} ({tr.offset_ms > 0 ? `+${tr.offset_ms}` : tr.offset_ms}ms · {Math.round((tr.confidence ?? 0) * 100)}%)
                  </span>
                ))}
              </div>
            )}

            {statusMsg && (
              <div className={`rounded-xl px-3.5 py-2 text-xs ${statusMsg.ok ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : 'border border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
                {statusMsg.text}
              </div>
            )}

            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              {loadingCands ? (
                <div className="studio-card col-span-full rounded-2xl p-6 text-center text-xs text-[var(--text-muted)]">正在加载高光候选切片...</div>
              ) : candidates.length === 0 ? (
                <div className="studio-card col-span-full rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">
                  当前工程尚无高光候选切片（等待 AI 分析完成，或点击上方「手动标候选」新建切片）。
                </div>
              ) : (
                candidates.map((cand) => {
                  const rangeList = normalizeCandidateRanges(cand);
                  const framingLabel = FRAMING_OPTIONS_V2.find((o) => o.id === cand.framing_mode)?.label ?? cand.framing_mode;
                  const checked = selectedCandIds.includes(cand.id);
                  return (
                    <div key={cand.id} className={`studio-card flex flex-col justify-between rounded-2xl p-4 ${checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : ''}`}>
                      <div>
                        <div className="flex items-center justify-between gap-2">
                          <label className="inline-flex cursor-pointer items-center gap-1.5 font-mono text-[11px] text-[var(--accent)]">
                            <input
                              type="checkbox"
                              checked={checked}
                              onChange={(e) => setSelectedCandIds((prev) => (e.target.checked ? [...prev, cand.id] : prev.filter((id) => id !== cand.id)))}
                              className="accent-[var(--accent)]"
                            />
                            <Scissors className="h-3.5 w-3.5" />
                            <span>{formatFrameTimecode(cand.start_frame, cand.fps)} → {formatFrameTimecode(cand.end_frame, cand.fps)}</span>
                          </label>
                          <span className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${cand.approval_status === 'approved' ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : cand.approval_status === 'rejected' ? 'bg-[var(--status-err-soft)] text-[var(--status-err)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                            {cand.approval_status === 'approved' ? '已批准' : cand.approval_status === 'rejected' ? '已驳回' : '待审片'}
                          </span>
                        </div>
                        <h4 className="mt-2 text-xs font-semibold text-[var(--text-primary)]">{cand.title}</h4>
                        <div className="mt-2 flex flex-wrap items-center gap-2 text-[11px] text-[var(--text-secondary)]">
                          <span className="inline-flex items-center gap-1"><CheckCircle2 className="h-3 w-3 text-[var(--status-ok)]" />语义 {Math.round(cand.semantic_score * 100)}%</span>
                          <span className="inline-flex items-center gap-1"><Layers className="h-3 w-3 text-[var(--accent)]" />{rangeList.length} 区间</span>
                          <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px]">{framingLabel}</span>
                          <span className="inline-flex items-center gap-1"><Film className="h-3 w-3" />{cand.subtitle_cues?.length ?? 0} 句</span>
                        </div>
                        {cand.review_notes && (
                          <p className="mt-1.5 truncate text-[11px] text-[var(--text-muted)]" title={cand.review_notes}>批注：{cand.review_notes}</p>
                        )}
                        {cand.risk_flags?.length > 0 && (
                          <div className="mt-2 flex items-start gap-1.5 rounded-lg bg-[var(--status-warn-soft)] px-2.5 py-1.5 text-[11px] text-[var(--status-warn)]">
                            <AlertTriangle className="mt-0.5 h-3 w-3 shrink-0" />
                            <span>{cand.risk_flags.join('；')}</span>
                          </div>
                        )}
                      </div>
                      <div className="mt-3.5 flex flex-wrap items-center gap-1.5">
                        <button type="button" onClick={() => setEditingCandidate(cand)} className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-semibold text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] transition-colors">
                          <Sliders className="h-3.5 w-3.5" />帧级审片工作台
                        </button>
                        <button type="button" onClick={() => void handleRenderProject(activeProject.id, { candidate_id: cand.id, candidate_ids: [cand.id] })} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2 text-xs text-[var(--text-primary)] hover:border-[var(--accent)]">
                          局部渲染
                        </button>
                        <button type="button" onClick={() => void handleQuickApproval(cand, cand.approval_status === 'approved' ? 'pending' : 'approved')} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2 text-xs text-[var(--status-ok)]">
                          {cand.approval_status === 'approved' ? '撤批' : '批准'}
                        </button>
                        <InlineDeleteConfirm
                          compact
                          title="删除候选切片"
                          onConfirm={async () => {
                            await clipV2Api.deleteCandidate(cand.id);
                            setCandidates((prev) => prev.filter((c) => c.id !== cand.id));
                          }}
                        />
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </>
        ) : (
          <div className="studio-card flex flex-col items-center justify-center gap-3 rounded-2xl p-10 text-center">
            <Scissors className="h-8 w-8 text-[var(--accent)]" />
            <div className="text-sm font-semibold text-[var(--text-primary)]">暂无剪辑工程</div>
            <p className="max-w-md text-xs text-[var(--text-muted)]">上传素材并启动分析后，可在此处对 AI 生成的高光候选进行多区间帧级审片与渲染。</p>
            <button type="button" onClick={onCreateProject} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)]">
              <Plus className="h-3.5 w-3.5" /><span>新建剪辑工程</span>
            </button>
          </div>
        )}
      </SplitScrollPane>

      {activeProject && editingCandidate && (
        <ReviewEditorModal
          project={projectDetail ?? activeProject}
          candidate={editingCandidate}
          onClose={() => setEditingCandidate(null)}
          onUpdated={(next) => {
            setCandidates((prev) => prev.map((c) => (c.id === next.id ? next : c)));
            setEditingCandidate(next);
          }}
          onReload={() => {
            void loadProjectState(activeProject.id);
            onRefreshProjects();
          }}
          onTriggerRender={(pid, opts) => {
            void handleRenderProject(pid, opts);
            setEditingCandidate(null);
          }}
        />
      )}
    </SplitScrollGrid>
  );
};
