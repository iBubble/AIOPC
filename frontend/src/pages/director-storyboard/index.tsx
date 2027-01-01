import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { Award, BookMarked, BookOpen, Clapperboard } from 'lucide-react';
import type { UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import {
  extractBibleTextList,
  mapSegmentsForConsole,
  normalizeDirectorCatalog,
  resolveConsoleModeWithKeyframes,
} from './catalogUtils';
import { DirectorDeskTab } from './DirectorDeskTab';
import { TemplatesTab } from './TemplatesTab';
import type {
  DirectorCatalogData,
  DirectorScript,
  DirectorTabKey,
  DirectorTeachingWork,
  SegmentKeyframeState,
} from './types';
import { WorksMethodTab } from './WorksMethodTab';

function normalizeDirectorTab(raw: string | null): DirectorTabKey {
  if (raw === 'templates' || raw === 'works' || raw === 'method' || raw === 'director-desk') return raw;
  return 'director-desk';
}

/** 07 AI影视导演分镜系统（4 大 Tab 1:1 完整闭环） */
const DirectorStoryboardPage: React.FC = () => {
  const location = useLocation();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<DirectorTabKey>(() => normalizeDirectorTab(searchParams.get('tab')));
  const [selectedScript, setSelectedScript] = useState<DirectorScript | null>(null);
  const [catalog, setCatalog] = useState<DirectorCatalogData>(() => normalizeDirectorCatalog(null, null));
  const [catalogLoading, setCatalogLoading] = useState(true);
  const [deskPreset, setDeskPreset] = useState<{
    title?: string;
    templateId?: string;
    briefDraft?: string;
    attachedMedia?: UploadedMediaSlotItem[];
    nonce?: number;
  } | null>(null);

  useEffect(() => {
    setActiveTab(normalizeDirectorTab(searchParams.get('tab')));
  }, [searchParams]);

  // 接收 18 提示词库技法弹窗「送入导演分镜」等路由 state 并立即清除，防止切 Tab 重入
  useEffect(() => {
    const state = location.state as {
      tab?: DirectorTabKey;
      title?: string;
      brief?: string;
      templateId?: string;
      masterPrompt?: { title?: string; prompt_zh?: string; prompt_en?: string; negative_prompt?: string };
      craftItem?: { title?: string; prompt_zh?: string; prompt_en?: string; negative_prompt?: string };
    } | null;
    if (!state) return;
    const rawPrompt =
      state.brief ||
      state.craftItem?.prompt_zh ||
      state.craftItem?.prompt_en ||
      state.masterPrompt?.prompt_zh ||
      state.masterPrompt?.prompt_en ||
      '';
    const neg = state.craftItem?.negative_prompt || state.masterPrompt?.negative_prompt || '';
    if (rawPrompt || state.title || state.templateId) {
      const briefDraft = neg ? `${rawPrompt}\n[负面约束：${neg}]`.trim() : rawPrompt;
      setDeskPreset({
        title: state.title || state.craftItem?.title || state.masterPrompt?.title,
        templateId: state.templateId,
        briefDraft,
        nonce: Date.now(),
      });
      setActiveTab('director-desk');
    } else if (state.tab) {
      setActiveTab(normalizeDirectorTab(state.tab));
    }
    navigate(location.pathname + location.search, { replace: true, state: null });
  }, [location.pathname, location.search, location.state, navigate]);

  const loadCatalog = useCallback(() => {
    setCatalogLoading(true);
    Promise.all([
      api.get<Record<string, unknown>>('/api/v1/director/templates').catch(() => null),
      api.get<Record<string, unknown>>('/api/v1/director/works').catch(() => null),
    ])
      .then(([tplRes, worksRes]) => {
        setCatalog(normalizeDirectorCatalog(tplRes, worksRes));
      })
      .finally(() => setCatalogLoading(false));
  }, []);

  useEffect(() => {
    loadCatalog();
  }, [loadCatalog]);

  useAuthRefresh(loadCatalog);

  const switchTab = (tab: DirectorTabKey) => {
    setActiveTab(tab);
    setSearchParams({ tab }, { replace: true });
  };

  const handleUseForNewPlan = (preset: {
    title?: string;
    brief?: string;
    templateId?: string;
    attachedMedia?: UploadedMediaSlotItem[];
  }) => {
    setDeskPreset({
      title: preset.title,
      templateId: preset.templateId,
      briefDraft: preset.brief,
      attachedMedia: preset.attachedMedia,
      nonce: Date.now(),
    });
    switchTab('director-desk');
  };

  const handleSendScriptToConsole = (script: DirectorScript, keyframes?: Record<string, SegmentKeyframeState>) => {
    const resolved = resolveConsoleModeWithKeyframes(script.h3_mode, keyframes);
    navigate('/video-gen?tab=director-console', {
      state: {
        tab: 'director-console',
        directorPayload: {
          title: script.title,
          aspectRatio: script.aspect_ratio,
          h3Mode: resolved.h3Mode,
          mode: resolved.mode,
          assetBible: extractBibleTextList(script.asset_bible),
          segments: mapSegmentsForConsole(script.segments || [], keyframes),
        },
      },
    });
  };

  const handleSendWorkToConsole = (work: DirectorTeachingWork, keyframes?: Record<string, SegmentKeyframeState>) => {
    const rawMode = String(work.spec?.mode || work.h3_mode || 't2va').split('→')[0].trim();
    const resolved = resolveConsoleModeWithKeyframes(rawMode, keyframes);
    navigate('/video-gen?tab=director-console', {
      state: {
        tab: 'director-console',
        directorPayload: {
          title: work.title,
          aspectRatio: work.spec?.aspectRatio || work.aspect_ratio || '16:9',
          h3Mode: resolved.h3Mode,
          mode: resolved.mode,
          assetBible: extractBibleTextList(work.assetBible),
          segments: mapSegmentsForConsole(work.segments || [], keyframes),
        },
      },
    });
  };

  const tabs = useMemo(
    () => [
      { id: 'director-desk' as const, label: 'AI 导演台', icon: Clapperboard },
      {
        id: 'templates' as const,
        label: `模板提示词库 (${catalog.referenceTemplates.length}+${catalog.scripts.length})`,
        icon: BookMarked,
      },
      { id: 'works' as const, label: `标杆作品案例 (${catalog.works.length})`, icon: Award },
      {
        id: 'method' as const,
        label: `方法与开源资料 (${catalog.researchSources.length})`,
        icon: BookOpen,
      },
    ],
    [catalog.referenceTemplates.length, catalog.researchSources.length, catalog.scripts.length, catalog.works.length],
  );

  return (
    <div>
      <PageHeader
        eyebrow="07 · DIRECTOR STORYBOARD"
        title="AI 影视导演分镜系统"
        subtitle="对接 9 套导演与广告创意策略、9 套生产母版、15 套毫秒逐镜模板、8 部标杆案例与 49 条合规研究索引；默认本机 Qwen3.8-27B 编排并执行 H3 与段内 0.000 校验。"
      />

      <div className="mb-5 flex flex-wrap gap-2">
        {tabs.map((t) => {
          const Icon = t.icon;
          const active = activeTab === t.id;
          return (
            <button
              key={t.id}
              type="button"
              onClick={() => switchTab(t.id)}
              className={`inline-flex items-center gap-2 rounded-xl border px-4 py-2 text-xs font-medium transition-all ${
                active
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] shadow-sm'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              <span>{t.label}</span>
            </button>
          );
        })}
      </div>

      {activeTab === 'director-desk' && (
        <DirectorDeskTab
          catalog={catalog}
          selectedScript={selectedScript}
          onSelectScript={setSelectedScript}
          onSendToConsole={handleSendScriptToConsole}
          deskPreset={deskPreset}
        />
      )}
      {activeTab === 'templates' && (
        <TemplatesTab
          catalog={catalog}
          loading={catalogLoading}
          onUseForNewPlan={handleUseForNewPlan}
          onSendToConsole={handleSendScriptToConsole}
          onSendWorkToConsole={handleSendWorkToConsole}
        />
      )}
      {(activeTab === 'works' || activeTab === 'method') && (
        <WorksMethodTab
          catalog={catalog}
          view={activeTab}
          onUseForNewPlan={handleUseForNewPlan}
          onSendWorkToConsole={handleSendWorkToConsole}
        />
      )}
    </div>
  );
};

export default DirectorStoryboardPage;
