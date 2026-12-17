import React, { useEffect, useState } from 'react';
import { useLocation, useSearchParams } from 'react-router-dom';
import { Clapperboard, PersonStanding, Shirt, UserSquare2 } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { CharacterCatalogView } from './CharacterCatalogView';
import { MotionTemplateView } from './MotionTemplateView';
import { normalizeTabFromState, type CharacterLibTab } from './types';

const TABS: {
  id: CharacterLibTab;
  label: string;
  icon: React.ComponentType<{ className?: string }>;
}[] = [
  { id: 'pose', label: '姿态库', icon: PersonStanding },
  { id: 'outfit', label: '服饰库', icon: Shirt },
  { id: 'portrait', label: '人像库', icon: UserSquare2 },
  { id: 'motion', label: '视频模板库', icon: Clapperboard },
];

/** 12 角色资源库模块独立页面入口（姿态/服饰/人像/白模视频模板四子 Tab） */
const CharacterLibPage: React.FC = () => {
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const stateTab = normalizeTabFromState((location.state as { tab?: string } | null)?.tab);
  const queryTab = normalizeTabFromState(searchParams.get('tab') ?? undefined);
  const [activeTab, setActiveTab] = useState<CharacterLibTab>(stateTab ?? queryTab ?? 'pose');

  useEffect(() => {
    const next = normalizeTabFromState((location.state as { tab?: string } | null)?.tab);
    if (next) setActiveTab(next);
  }, [location.state]);

  useEffect(() => {
    const next = normalizeTabFromState(searchParams.get('tab') ?? undefined);
    if (next) setActiveTab(next);
  }, [searchParams]);

  const handleSelectTab = (tab: CharacterLibTab) => {
    setActiveTab(tab);
    setSearchParams({ tab }, { replace: true });
  };

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="12 · CHARACTER & MOTION ASSETS"
        title="角色资源库"
        subtitle="集中管理 5 视角姿态、品类色系服饰、分区发型人像与白模视频动作模板，支持一键送入图片生成与 @ 资产令牌复用。"
      />

      <div
        role="tablist"
        aria-label="角色资源库分类"
        className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3"
      >
        {TABS.map(({ id, label, icon: Icon }) => {
          const selected = activeTab === id;
          return (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={selected}
              onClick={() => handleSelectTab(id)}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${
                selected
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              <span>{label}</span>
            </button>
          );
        })}
      </div>

      {activeTab === 'motion' ? (
        <MotionTemplateView />
      ) : (
        <CharacterCatalogView kind={activeTab} />
      )}
    </div>
  );
};

export default CharacterLibPage;
