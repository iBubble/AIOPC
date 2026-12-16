import React, { useCallback, useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { Download, FolderArchive, History, Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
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

  const loadProjects = useCallback(async () => {
    const res = await fetchDramaProjects();
    setProjects(res.items);
    setFallbackMode(res.fallback);
    if (res.items[0]) setActiveProject(res.items[0]);
  }, []);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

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

          <DirectorThinkingCard thinking={activeProject.director_thinking} />
          <CharacterBiblePanel characters={activeProject.character_bible} />
          <StoryboardListPanel project={activeProject} />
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
