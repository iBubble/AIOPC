import React, { useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { Award, BookMarked, BookOpen, Clapperboard } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { DirectorDeskTab } from './DirectorDeskTab';
import { TemplatesTab } from './TemplatesTab';
import { WorksMethodTab } from './WorksMethodTab';
import type { DirectorScript } from './types';

type TabKey = 'director-desk' | 'templates' | 'works' | 'method';

function normalizeDirectorTab(raw: string | null): TabKey {
  if (raw === 'templates' || raw === 'works' || raw === 'method' || raw === 'director-desk') return raw;
  return 'director-desk';
}

/** 07 AI影视导演分镜系统 */
const DirectorStoryboardPage: React.FC = () => {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<TabKey>(() => normalizeDirectorTab(searchParams.get('tab')));
  const [selectedScript, setSelectedScript] = useState<DirectorScript | null>(null);

  useEffect(() => {
    setActiveTab(normalizeDirectorTab(searchParams.get('tab')));
  }, [searchParams]);

  const switchTab = (tab: TabKey) => {
    setActiveTab(tab);
    setSearchParams({ tab }, { replace: true });
  };

  const handleSendToConsole = (script: DirectorScript) => {
    const rawBible = script.asset_bible as unknown;
    const assetBible = Array.isArray(rawBible)
      ? rawBible.map((a: { name?: string; description?: string; prompt_anchor?: string }) => `${a.name ?? ''}：${a.description || a.prompt_anchor || ''}`).filter(Boolean)
      : rawBible && typeof rawBible === 'object'
        ? Object.entries(rawBible as Record<string, unknown>)
            .filter(([, v]) => typeof v === 'string' && v.trim())
            .map(([k, v]) => `${k}：${String(v).trim()}`)
        : [];
    navigate('/video-gen?tab=director-console', {
      state: {
        tab: 'director-console',
        directorPayload: {
          title: script.title,
          aspectRatio: script.aspect_ratio,
          h3Mode: script.h3_mode,
          assetBible,
          segments: script.segments.map((s) => ({
            duration: Math.min(10, Math.max(3, s.duration_s || 8)),
            prompt: s.prompt_en || s.prompt_zh,
            promptZh: s.prompt_zh,
            shot_size: s.shot_size || '中景',
            camera: s.camera_movement || '',
            enabled: true,
          })),
        },
      },
    });
  };

  const handleLoadToDesk = (script: DirectorScript) => {
    setSelectedScript(script);
    switchTab('director-desk');
  };

  const tabs: { id: TabKey; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
    { id: 'director-desk', label: 'AI 导演台', icon: Clapperboard },
    { id: 'templates', label: '模板提示词库 (30+)', icon: BookMarked },
    { id: 'works', label: '标杆作品案例 (8)', icon: Award },
    { id: 'method', label: '方法与开源资料', icon: BookOpen },
  ];

  return (
    <div>
      <PageHeader
        eyebrow="07 · DIRECTOR STORYBOARD"
        title="AI 影视导演分镜系统"
        subtitle="结构化生成黄金钩子、资产圣经与逐镜 MiniMax-H3 双语分镜（严格 ≤10s 分段），支持 30+ 原厂模板与一键送入全功能导演台。"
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
          selectedScript={selectedScript}
          onSelectScript={setSelectedScript}
          onSendToConsole={handleSendToConsole}
        />
      )}
      {activeTab === 'templates' && (
        <TemplatesTab onLoadToDesk={handleLoadToDesk} onSendToConsole={handleSendToConsole} />
      )}
      {activeTab === 'works' && <WorksMethodTab view="works" />}
      {activeTab === 'method' && <WorksMethodTab view="method" />}
    </div>
  );
};

export default DirectorStoryboardPage;
