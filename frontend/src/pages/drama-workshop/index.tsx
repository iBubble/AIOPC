import React, { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { AlertCircle, Download, FolderArchive, History, Loader2, Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { isActiveTaskStatus, useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import {
  deleteDramaProject,
  downloadDramaProjectJson,
  fetchDramaProjectDetail,
  fetchDramaProjects,
} from './api';
import { CharacterBiblePanel } from './CharacterBiblePanel';
import { DecomposeFormPanel } from './DecomposeFormPanel';
import { DirectorThinkingCard } from './DirectorThinkingCard';
import { DramaProjectSidebar } from './DramaProjectSidebar';
import { StoryboardListPanel } from './StoryboardListPanel';
import type { DramaProjectDetail } from './types';

type DramaTabId = 'decompose' | 'projects';

/** 19 短剧复刻工坊：本地/链接导入拆解 + 导演思维 + 角色圣经三视图 + 逐镜分镜 + 工程档案 */
const DramaWorkshopPage: React.FC = () => {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab: DramaTabId = searchParams.get('tab') === 'projects' ? 'projects' : 'decompose';

  const [projects, setProjects] = useState<DramaProjectDetail[]>([]);
  const [activeProject, setActiveProject] = useState<DramaProjectDetail | null>(null);
  const activeProjectIdRef = useRef<string | null>(null);
  const projectsRef = useRef<DramaProjectDetail[]>([]);
  const [loadingList, setLoadingList] = useState(true);
  const [loadingDetail, setLoadingDetail] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  useEffect(() => {
    activeProjectIdRef.current = activeProject?.id ?? null;
  }, [activeProject]);

  useEffect(() => {
    projectsRef.current = projects;
  }, [projects]);

  const hydrateDetail = useCallback(async (proj: DramaProjectDetail) => {
    setLoadingDetail(true);
    try {
      const detail = await fetchDramaProjectDetail(proj.id);
      if (!activeProjectIdRef.current || activeProjectIdRef.current === detail.id) {
        activeProjectIdRef.current = detail.id;
        setActiveProject(detail);
      }
      setProjects((prev) => prev.map((p) => (p.id === detail.id ? detail : p)));
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '拉取短剧拆解详情失败');
    } finally {
      setLoadingDetail(false);
    }
  }, []);

  const loadProjects = useCallback(async () => {
    setLoadingList(true);
    setErrorMsg(null);
    try {
      const list = await fetchDramaProjects();
      projectsRef.current = list;
      setProjects(list);
      if (list.length === 0) {
        activeProjectIdRef.current = null;
        setActiveProject(null);
        return;
      }
      const currentId = activeProjectIdRef.current;
      const matched = currentId ? list.find((p) => p.id === currentId) : undefined;
      const nextTarget = matched ?? list[0];
      activeProjectIdRef.current = nextTarget.id;
      setActiveProject(nextTarget);
      void hydrateDetail(nextTarget);
    } catch (err) {
      projectsRef.current = [];
      activeProjectIdRef.current = null;
      setProjects([]);
      setActiveProject(null);
      setErrorMsg(err instanceof Error ? err.message : '加载短剧工程列表失败，请确认登录状态');
    } finally {
      setLoadingList(false);
    }
  }, [hydrateDetail]);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  useAuthRefresh(loadProjects);

  const activeIsRunning = Boolean(activeProject && isActiveTaskStatus(activeProject.status));
  const hasAnyRunning = activeIsRunning || projects.some((p) => isActiveTaskStatus(p.status));

  const pollActiveDrama = useCallback(async () => {
    if (activeProject && isActiveTaskStatus(activeProject.status)) {
      try {
        const detail = await fetchDramaProjectDetail(activeProject.id);
        setActiveProject((curr) => (curr && curr.id === detail.id ? detail : curr));
        setProjects((prev) => prev.map((p) => (p.id === detail.id ? detail : p)));
        if (!isActiveTaskStatus(detail.status)) {
          void loadProjects();
        }
        return;
      } catch {
        // 轮询出错时等待下一次刷新
      }
    }
    void loadProjects();
  }, [activeProject, loadProjects]);

  useActiveTaskPolling(hasAnyRunning, pollActiveDrama, { intervalMs: 2000 });

  useEffect(() => {
    const sse = subscribeWorkspaceEvents((eventName, raw) => {
      if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
      const ev = raw as { module?: string };
      if (ev.module === 'drama' && (eventName === 'task.completed' || eventName === 'task.failed')) {
        void pollActiveDrama();
      }
    });
    return () => sse.close();
  }, [pollActiveDrama]);

  const switchTab = (tabId: DramaTabId) => {
    setSearchParams({ tab: tabId }, { replace: true });
  };

  const handleSelectProject = async (item: DramaProjectDetail) => {
    activeProjectIdRef.current = item.id;
    setActiveProject(item);
    await hydrateDetail(item);
  };

  const handleProjectCreated = (project: DramaProjectDetail) => {
    activeProjectIdRef.current = project.id;
    setProjects((prev) => [project, ...prev.filter((p) => p.id !== project.id)]);
    setActiveProject(project);
    setErrorMsg(null);
  };

  const handleDeleteProject = async (id: string) => {
    setErrorMsg(null);
    try {
      await deleteDramaProject(id);
      const remaining = projectsRef.current.filter((p) => p.id !== id);
      projectsRef.current = remaining;
      setProjects(remaining);
      if (activeProjectIdRef.current === id) {
        const nextSelected = remaining[0] ?? null;
        activeProjectIdRef.current = nextSelected?.id ?? null;
        setActiveProject(nextSelected);
        if (nextSelected) void hydrateDetail(nextSelected);
      }
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '删除短剧工程失败');
    }
  };

  const handleExportProject = async (item: DramaProjectDetail) => {
    try {
      const full = item.storyboard.length > 0 ? item : await fetchDramaProjectDetail(item.id);
      downloadDramaProjectJson(full);
    } catch {
      downloadDramaProjectJson(item);
    }
  };

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="19 · SHORT DRAMA WORKSHOP"
        title="短剧复刻工坊"
        subtitle="导入本地短剧视频或粘贴短剧链接，按 3–30 秒智能拆解导演思维、角色圣经三视图与逐镜分镜提示词。"
        actions={
          <>
            <button
              type="button"
              onClick={() => navigate('/history-projects')}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
            >
              <History className="h-3.5 w-3.5" />
              <span>历史项目中心</span>
            </button>
            <button
              type="button"
              disabled={!activeProject}
              onClick={() => activeProject && void handleExportProject(activeProject)}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              <Download className="h-3.5 w-3.5" />
              <span>导出当前 JSON</span>
            </button>
          </>
        }
      />

      <div
        role="tablist"
        aria-label="短剧工坊视图"
        className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3"
      >
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'decompose'}
          onClick={() => switchTab('decompose')}
          className={`inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-xs font-medium transition-colors ${
            activeTab === 'decompose'
              ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
              : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
          }`}
        >
          <Sparkles className="h-3.5 w-3.5" />
          <span>短剧智能拆解</span>
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'projects'}
          onClick={() => switchTab('projects')}
          className={`inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-xs font-medium transition-colors ${
            activeTab === 'projects'
              ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
              : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
          }`}
        >
          <FolderArchive className="h-3.5 w-3.5" />
          <span>拆解工程档案（{projects.length}）</span>
        </button>
      </div>

      {errorMsg && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-4 py-2.5 text-xs text-[var(--status-err)]">
          {errorMsg}
        </div>
      )}

      {activeTab === 'decompose' && <DecomposeFormPanel onProjectCreated={handleProjectCreated} />}

      <SplitScrollGrid mode={activeTab === 'projects' ? 'viewport' : 'section'} breakpoint="xl" gap="5">
        <SplitScrollPane className="space-y-5 xl:col-span-9">
          {!activeProject ? (
            <div className="studio-card flex flex-col items-center justify-center rounded-2xl p-12 text-center">
              <Sparkles className="h-8 w-8 text-[var(--accent)]" />
              <h3 className="mt-3 text-sm font-semibold text-[var(--text-primary)]">
                {loadingList ? '正在加载短剧拆解工程...' : '尚未创建短剧拆解工程'}
              </h3>
              <p className="mt-1.5 max-w-md text-xs text-[var(--text-muted)]">
                请在上方上传本地短剧视频或粘贴短剧视频直链，AI 导演将为您实时拆解核心冲突、情绪曲线、角色三视图与逐镜分镜。
              </p>
            </div>
          ) : (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2.5">
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <span className="font-mono text-[11px] font-semibold text-[var(--accent)]">{activeProject.id}</span>
                  <span className="truncate text-sm font-semibold text-[var(--text-primary)]">{activeProject.title}</span>
                  {activeProject.input_type === 'video_url' && (
                    <span className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-medium text-[var(--accent)]">
                      yt-dlp{activeProject.source_meta?.platform ? ` · ${activeProject.source_meta.platform}` : ''}
                      {activeProject.source_meta?.resolution ? ` · ${activeProject.source_meta.resolution}` : ''}
                    </span>
                  )}
                </div>
                <span className="font-mono text-[11px] text-[var(--text-muted)]">
                  单段 {activeProject.target_segment_sec}s · 更新于 {activeProject.created_at}
                </span>
              </div>

              {activeIsRunning ? (
                <div className="studio-card flex flex-col items-center justify-center rounded-2xl p-10 text-center">
                  <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]">
                    <Loader2 className="h-6 w-6 animate-spin" />
                  </div>
                  <h3 className="mt-4 text-sm font-semibold text-[var(--text-primary)]">
                    AI 导演正在逐镜拆解《{activeProject.title}》…
                  </h3>
                  <p className="mt-1.5 max-w-md text-xs leading-relaxed text-[var(--text-secondary)]">
                    正在执行多模态抽帧、ASR 语音转写与 Qwen3.8-27B 导演级深度分析，完成后自动渲染真实导演思维、角色圣经三视图与逐镜分镜。
                  </p>
                  <div className="mt-4 h-1.5 w-64 overflow-hidden rounded-full bg-[var(--bg-input)]">
                    <div className="h-full w-2/3 animate-pulse rounded-full bg-[var(--accent)]" />
                  </div>
                  <span className="mt-2 font-mono text-[11px] text-[var(--text-muted)]">
                    当前状态：{activeProject.status} · 每 2 秒自动同步真实进度
                  </span>
                </div>
              ) : activeProject.status === 'failed' ? (
                <div className="studio-card flex items-start gap-3 rounded-2xl border-[var(--status-err)] bg-[var(--status-err-soft)] p-5 text-xs text-[var(--status-err)]">
                  <AlertCircle className="mt-0.5 h-5 w-5 shrink-0" />
                  <div>
                    <div className="font-semibold">该短剧拆解任务执行失败</div>
                    <p className="mt-1 opacity-90">
                      {activeProject.error_message || '请检查视频文件完整性或链接可达性后重新提交拆解任务。'}
                    </p>
                  </div>
                </div>
              ) : (
                <>
                  <DirectorThinkingCard thinking={activeProject.director_thinking} />
                  <CharacterBiblePanel characters={activeProject.character_bible} projectTitle={activeProject.title} />
                  <StoryboardListPanel project={activeProject} />
                </>
              )}
            </>
          )}
        </SplitScrollPane>

        <SplitScrollPane className="xl:col-span-3">
          <DramaProjectSidebar
            projects={projects}
            selectedId={activeProject?.id ?? ''}
            loadingDetail={loadingDetail}
            onSelect={(p) => void handleSelectProject(p)}
            onExport={(p) => void handleExportProject(p)}
            onDelete={handleDeleteProject}
            onRefresh={() => void loadProjects()}
          />
        </SplitScrollPane>
      </SplitScrollGrid>
    </div>
  );
};

export default DramaWorkshopPage;
