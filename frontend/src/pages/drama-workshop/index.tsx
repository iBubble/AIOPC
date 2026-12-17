import React, { useCallback, useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { AlertCircle, Download, FolderArchive, History, Loader2, Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { isActiveTaskStatus, useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { downloadDramaProjectJson, fetchDramaProjectDetail, fetchDramaProjects } from './api';
import { CharacterBiblePanel } from './CharacterBiblePanel';
import { DecomposeFormPanel } from './DecomposeFormPanel';
import { DirectorThinkingCard } from './DirectorThinkingCard';
import { DramaProjectSidebar } from './DramaProjectSidebar';
import { SAMPLE_DRAMA_PROJECTS } from './sampleData';
import { StoryboardListPanel } from './StoryboardListPanel';
import type { DramaProjectDetail } from './types';

type DramaTabId = 'decompose' | 'projects';

/** 19 短剧复刻工坊：本地/链接导入拆解 + 导演思维 + 角色圣经三视图 + 逐镜分镜 + 工程档案 */
const DramaWorkshopPage: React.FC = () => {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<DramaTabId>(() =>
    searchParams.get('tab') === 'projects' ? 'projects' : 'decompose',
  );

  const [projects, setProjects] = useState<DramaProjectDetail[]>(SAMPLE_DRAMA_PROJECTS);
  const [activeProject, setActiveProject] = useState<DramaProjectDetail>(SAMPLE_DRAMA_PROJECTS[0]);
  const [fallbackMode, setFallbackMode] = useState(true);
  const [loadingDetail, setLoadingDetail] = useState(false);

  useEffect(() => {
    const t = searchParams.get('tab');
    if (t === 'projects' || t === 'decompose') setActiveTab(t);
  }, [searchParams]);

  const hydrateDetail = useCallback(async (proj: DramaProjectDetail) => {
    if (proj.is_demo) return;
    setLoadingDetail(true);
    try {
      const detail = await fetchDramaProjectDetail(proj.id, proj);
      setActiveProject((curr) => (curr.id === detail.project.id ? detail.project : curr));
      setProjects((prev) => prev.map((p) => (p.id === detail.project.id ? detail.project : p)));
    } finally {
      setLoadingDetail(false);
    }
  }, []);

  const loadProjects = useCallback(async () => {
    const res = await fetchDramaProjects();
    if (res.items.length > 0) {
      setProjects(res.items);
      setFallbackMode(res.fallback);
      const first = res.items[0];
      setActiveProject((curr) => {
        const matched = res.items.find((p) => p.id === curr.id && !curr.is_demo);
        const next = matched ?? first;
        if (!next.is_demo) void hydrateDetail(next);
        return next;
      });
    } else if (!res.fallback) {
      setProjects([]);
      setFallbackMode(false);
    }
  }, [hydrateDetail]);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  useAuthRefresh(loadProjects);

  const activeIsRunning = isActiveTaskStatus(activeProject.status);
  const hasAnyRunning = activeIsRunning || projects.some((p) => isActiveTaskStatus(p.status));

  const pollActiveDrama = useCallback(async () => {
    if (!activeProject.is_demo && isActiveTaskStatus(activeProject.status)) {
      const detail = await fetchDramaProjectDetail(activeProject.id, activeProject);
      setActiveProject((curr) => (curr.id === detail.project.id ? detail.project : curr));
      setProjects((prev) => prev.map((p) => (p.id === detail.project.id ? detail.project : p)));
      if (!isActiveTaskStatus(detail.project.status)) {
        void loadProjects();
      }
      return;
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
    setActiveTab(tabId);
    setSearchParams({ tab: tabId }, { replace: true });
  };

  const handleSelectProject = async (item: DramaProjectDetail) => {
    setLoadingDetail(true);
    try {
      const res = await fetchDramaProjectDetail(item.id, item);
      setActiveProject(res.project);
    } finally {
      setLoadingDetail(false);
    }
  };

  const handleProjectCreated = (project: DramaProjectDetail, fallback: boolean) => {
    setProjects((prev) => [project, ...prev.filter((p) => p.id !== project.id)]);
    setActiveProject(project);
    setFallbackMode(fallback);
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
              onClick={() => downloadDramaProjectJson(activeProject)}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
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

      {activeTab === 'decompose' && <DecomposeFormPanel onProjectCreated={handleProjectCreated} />}

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
        <div className="space-y-5 xl:col-span-9">
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2.5">
            <div className="flex items-center gap-2 min-w-0">
              <span className="font-mono text-[11px] font-semibold text-[var(--accent)]">{activeProject.id}</span>
              <span className="truncate text-sm font-semibold text-[var(--text-primary)]">{activeProject.title}</span>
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
                正在执行多模态抽帧、ASR 语音转写与 Qwen3.8-27B 导演级深度分析（约 5–15 秒），完成后自动渲染真实导演思维、角色圣经三视图与逐镜分镜。
              </p>
              <div className="mt-4 h-1.5 w-64 overflow-hidden rounded-full bg-[var(--bg-input)]">
                <div className="h-full w-2/3 animate-pulse rounded-full bg-[var(--accent)]" />
              </div>
              <span className="mt-2 font-mono text-[11px] text-[var(--text-muted)]">
                当前状态：{activeProject.status} · 每 2 秒自动同步真实进度
              </span>
            </div>
          ) : activeProject.status === 'failed' ? (
            <div className="studio-card flex items-center gap-3 rounded-2xl border-[var(--status-err)] bg-[var(--status-err-soft)] p-5 text-xs text-[var(--status-err)]">
              <AlertCircle className="h-5 w-5 shrink-0" />
              <span>该短剧拆解任务执行失败，请检查视频链接可达性或重新提交拆解任务。</span>
            </div>
          ) : (
            <>
              <DirectorThinkingCard thinking={activeProject.director_thinking} />
              <CharacterBiblePanel characters={activeProject.character_bible} />
              <StoryboardListPanel project={activeProject} />
            </>
          )}
        </div>

        <div className="xl:col-span-3">
          <DramaProjectSidebar
            projects={projects}
            selectedId={activeProject.id}
            loadingDetail={loadingDetail}
            fallbackMode={fallbackMode}
            onSelect={handleSelectProject}
            onRefresh={() => void loadProjects()}
          />
        </div>
      </div>
    </div>
  );
};

export default DramaWorkshopPage;
