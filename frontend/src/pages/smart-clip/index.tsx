import React, { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Scissors } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { FALLBACK_TEMPLATES, SAMPLE_PROJECTS, SMART_CLIP_TABS } from './constants';
import { AutoClipTab } from './AutoClipTab';
import { TemplateGalleryTab } from './TemplateGalleryTab';
import { TalkingClipTab } from './TalkingClipTab';
import { TaskCenterTab } from './TaskCenterTab';
import { FinishedExportsTab } from './FinishedExportsTab';
import { AnalyticsTab } from './AnalyticsTab';
import type { ClipProject, SmartClipTabId, TalkingTemplate } from './types';

const TAB_ALIAS: Record<string, SmartClipTabId> = {
  'auto-clip': 'auto-clip',
  templates: 'templates',
  'talking-clip': 'talking-clip',
  'talking-templates': 'talking-clip',
  tasks: 'tasks',
  'review-refine': 'tasks',
  finished: 'finished',
  'export-analytics': 'finished',
  analytics: 'analytics',
};

/** 06 智能剪辑与口播模板完整工作台（6 主 Tab + 帧级审片编辑器 + 剪映/OTIO导出 + 分发复盘） */
const SmartClipPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const resolveTab = (raw: string | null): SmartClipTabId => (raw && TAB_ALIAS[raw]) || 'auto-clip';

  const [activeTab, setActiveTab] = useState<SmartClipTabId>(() => resolveTab(searchParams.get('tab')));
  const [templates, setTemplates] = useState<TalkingTemplate[]>(FALLBACK_TEMPLATES);
  const [selectedTemplateId, setSelectedTemplateId] = useState<string>('glass_star_orbit');
  const [projects, setProjects] = useState<ClipProject[]>(SAMPLE_PROJECTS);
  const [selectedProjectId, setSelectedProjectId] = useState<string | null>(SAMPLE_PROJECTS[0]?.id ?? null);
  const [analyticsProjectId, setAnalyticsProjectId] = useState<string | null>(null);

  useEffect(() => {
    const param = searchParams.get('tab');
    if (param && TAB_ALIAS[param]) {
      setActiveTab(TAB_ALIAS[param]);
    }
  }, [searchParams]);

  const switchTab = (tab: SmartClipTabId) => {
    setActiveTab(tab);
    setSearchParams({ tab }, { replace: true });
  };

  const fetchTemplates = useCallback(async () => {
    try {
      const res = await api.get<{ items?: TalkingTemplate[] } | TalkingTemplate[]>('/api/v1/clips/templates');
      const list = Array.isArray(res) ? res : res.items ?? [];
      if (list.length > 0) {
        setTemplates(list);
      }
    } catch {
      // 后端不可达时优雅回退至与 talking_templates.json 完全对齐的 24 套内置目录
    }
  }, []);

  const fetchProjects = useCallback(async () => {
    try {
      const res = await api.get<{ items?: ClipProject[] } | ClipProject[]>('/api/v1/clips/projects');
      const list = Array.isArray(res) ? res : res.items ?? [];
      if (list.length > 0) {
        setProjects(list);
        setSelectedProjectId((prev) => prev || list[0].id);
      }
    } catch {
      // 离线保持演示工程
    }
  }, []);

  useEffect(() => {
    void fetchTemplates();
    void fetchProjects();
  }, [fetchTemplates, fetchProjects]);

  useAuthRefresh(() => {
    void fetchTemplates();
    void fetchProjects();
  });

  useActiveTaskPolling(projects, fetchProjects, { intervalMs: 2000 });

  useEffect(() => {
    const sse = subscribeWorkspaceEvents(
      (eventName, data) => {
        if (eventName.startsWith('task.') && data && typeof data === 'object') {
          const payload = data as { module?: string };
          if (payload.module === 'clip' || payload.module === 'smart_clip') {
            void fetchProjects();
          }
        }
      },
      { onOpen: () => void fetchProjects() },
    );
    return () => sse.close();
  }, [fetchProjects]);

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="06 · SMART EDITING & MOTION"
        title="智能剪辑与口播模板工坊"
        subtitle="一站式完成 ≤100 路素材高光自动切片、24+ 口播动效包装、30fps 帧级审片精修、剪映草稿 ZIP / .otio 导出与多平台分发复盘。"
        badge={
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            <Scissors className="h-3 w-3" />{templates.length} 套口播模板就绪
          </span>
        }
      />

      <div role="tablist" aria-label="智能剪辑功能切换" className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {SMART_CLIP_TABS.map((t) => {
          const active = activeTab === t.id;
          return (
            <button
              key={t.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => switchTab(t.id)}
              className={`inline-flex items-center gap-2 rounded-xl border px-3.5 py-2 text-xs font-medium transition-colors ${
                active
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <span>{t.label}</span>
              <span className="hidden font-mono text-[10px] opacity-75 md:inline">{t.hint}</span>
            </button>
          );
        })}
      </div>

      {activeTab === 'auto-clip' && (
        <AutoClipTab
          templates={templates}
          onProjectCreated={(proj) => {
            setProjects((prev) => [proj, ...prev.filter((p) => p.id !== proj.id)]);
            setSelectedProjectId(proj.id);
            switchTab('tasks');
          }}
        />
      )}

      {activeTab === 'templates' && (
        <TemplateGalleryTab
          templates={templates}
          selectedTemplateId={selectedTemplateId}
          onUseTemplate={(tpl) => {
            setSelectedTemplateId(tpl.id);
            switchTab('talking-clip');
          }}
        />
      )}

      {activeTab === 'talking-clip' && (
        <TalkingClipTab
          templates={templates}
          selectedTemplateId={selectedTemplateId}
          onSelectTemplate={setSelectedTemplateId}
          onRendered={() => void fetchProjects()}
          onGoFinished={() => switchTab('finished')}
        />
      )}

      {activeTab === 'tasks' && (
        <TaskCenterTab
          projects={projects}
          selectedProjectId={selectedProjectId}
          onSelectProject={setSelectedProjectId}
          onRefreshProjects={() => void fetchProjects()}
          onProjectRendered={(pid) => {
            setProjects((prev) => prev.map((p) => (p.id === pid ? { ...p, status: 'completed' } : p)));
            switchTab('finished');
          }}
        />
      )}

      {activeTab === 'finished' && (
        <FinishedExportsTab
          projects={projects}
          onGoAnalytics={(pid) => {
            setAnalyticsProjectId(pid);
            switchTab('analytics');
          }}
        />
      )}

      {activeTab === 'analytics' && (
        <AnalyticsTab
          projects={projects}
          prefillProjectId={analyticsProjectId}
          onJumpProject={(pid) => {
            setSelectedProjectId(pid);
            switchTab('tasks');
          }}
        />
      )}
    </div>
  );
};

export default SmartClipPage;
