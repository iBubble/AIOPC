import React, { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Layers, Radio, Server, Sparkles } from 'lucide-react';
import type { ModuleMeta } from '@/routes/modules';
import { PageHeader } from './PageHeader';
import { SplitScrollGrid, SplitScrollPane } from './SplitScrollLayout';
import { AtMentionComposer } from './AtMentionComposer';
import { TaskProgressCard } from './TaskProgressCard';
import type { TaskRecord } from '@/types/api';

interface ModuleWorkspaceShellProps {
  module: ModuleMeta;
  showMentionDemo?: boolean;
  sampleTask?: TaskRecord;
}

/**
 * 21 个独立模块页面复用的专业双主题工作台壳层
 * 提供完整子 Tab 预览、API 契约接入点清单、全驱数字人独立优雅紫通道支持，便于后续零冲突业务填充
 */
export const ModuleWorkspaceShell: React.FC<ModuleWorkspaceShellProps> = ({
  module,
  showMentionDemo = false,
  sampleTask,
}) => {
  const [searchParams, setSearchParams] = useSearchParams();
  const initialTab = searchParams.get('tab') || module.tabs[0]?.id || '';
  const [activeTabId, setActiveTabId] = useState<string>(initialTab);
  const [draftPrompt, setDraftPrompt] = useState<string>('');

  useEffect(() => {
    const fromUrl = searchParams.get('tab');
    if (fromUrl && module.tabs.some((t) => t.id === fromUrl)) {
      setActiveTabId(fromUrl);
    } else if (module.tabs[0]) {
      setActiveTabId(module.tabs[0].id);
    }
  }, [module.slug, module.tabs, searchParams]);

  const activeTab = module.tabs.find((t) => t.id === activeTabId) ?? module.tabs[0];
  const isAvatarAccent = module.accentVariant === 'avatar' || activeTab?.accent === 'avatar';

  const switchTab = (tabId: string) => {
    setActiveTabId(tabId);
    setSearchParams({ tab: tabId }, { replace: true });
  };

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow={module.eyebrow}
        title={module.name}
        subtitle={module.description}
        accentVariant={isAvatarAccent ? 'avatar' : 'default'}
        badge={
          <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
            <span>/{module.slug}</span>
          </span>
        }
      />

      {/* 子 Tab 导航条 */}
      {module.tabs.length > 0 && (
        <div
          role="tablist"
          aria-label={`${module.name}子视图`}
          className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3"
        >
          {module.tabs.map((tab) => {
            const selected = tab.id === activeTab?.id;
            const useAvatarStyle = tab.accent === 'avatar';
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={selected}
                onClick={() => switchTab(tab.id)}
                className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors ${
                  selected
                    ? useAvatarStyle
                      ? 'border-[var(--avatar-border)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                      : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
                }`}
              >
                {useAvatarStyle && <Sparkles className="h-3.5 w-3.5" />}
                <span>{tab.label}</span>
              </button>
            );
          })}
        </div>
      )}

      {/* 双栏工作台主体 */}
      <SplitScrollGrid breakpoint="lg" gap="5">
        {/* 左侧主操作区 */}
        <SplitScrollPane as="section" className="space-y-5 lg:col-span-8">
          <div
            className="studio-card rounded-2xl p-5"
            style={
              isAvatarAccent
                ? { borderColor: 'var(--avatar-border)', backgroundImage: 'linear-gradient(135deg, var(--avatar-surface) 0%, transparent 45%)' }
                : undefined
            }
          >
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Layers
                  className="h-4 w-4"
                  style={{ color: isAvatarAccent ? 'var(--avatar-accent)' : 'var(--accent)' }}
                />
                <h2 className="text-sm font-semibold text-[var(--text-primary)]">
                  {activeTab ? activeTab.label : module.name}
                </h2>
              </div>
              <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--status-ok)]">
                <Radio className="h-3 w-3" />
                <span>双主题壳层就绪</span>
              </span>
            </div>

            <p className="mt-2.5 text-sm leading-relaxed text-[var(--text-secondary)]">
              {activeTab?.description || module.description}
            </p>

            {showMentionDemo && (
              <div className="mt-4">
                <div className="mb-1.5 text-xs font-medium text-[var(--text-secondary)]">
                  创作指令与 @ 资产引用区（按住 F1 支持全局语音回填）
                </div>
                <AtMentionComposer value={draftPrompt} onChange={setDraftPrompt} rows={3} />
              </div>
            )}
          </div>

          {sampleTask && <TaskProgressCard task={sampleTask} />}
        </SplitScrollPane>

        {/* 右侧接口契约与模块信息卡 */}
        <SplitScrollPane as="aside" className="space-y-4 lg:col-span-4">
          <div className="studio-card rounded-2xl p-5">
            <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
              <Server className="h-4 w-4 text-[var(--accent)]" />
              <span>REST / SSE 接口接入点</span>
            </div>
            <ul className="mt-3 space-y-2">
              {module.endpoints.map((ep) => (
                <li
                  key={ep}
                  className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3 py-2 font-mono text-[11px] text-[var(--text-secondary)] break-all"
                >
                  {ep}
                </li>
              ))}
            </ul>
            <p className="mt-3 text-xs leading-relaxed text-[var(--text-muted)]">
              本模块位于独立目录 <code className="font-mono text-[var(--text-primary)]">src/pages/{module.slug}/index.tsx</code>，可零冲突独立接入业务编排与 SSE 任务流。
            </p>
          </div>
        </SplitScrollPane>
      </SplitScrollGrid>
    </div>
  );
};
