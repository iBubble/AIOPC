import React, { useMemo, useState } from 'react';
import { BookOpen, Compass, ExternalLink, Layers, Search, Sparkles } from 'lucide-react';
import {
  AtMentionComposer,
  type PickedLibraryAsset,
  type UploadedMediaSlotItem,
} from '@/components/common/AtMentionComposer';
import { CopyActionButton } from './DirectorUiBits';
import type { DirectorCatalogData } from './types';

interface MethodResearchViewProps {
  catalog: DirectorCatalogData;
  onUseForNewPlan: (preset: { title?: string; brief?: string; templateId?: string; attachedMedia?: UploadedMediaSlotItem[] }) => void;
}

export const MethodResearchView: React.FC<MethodResearchViewProps> = ({ catalog, onUseForNewPlan }) => {
  const [sourceFilter, setSourceFilter] = useState<'all' | 'featured' | 'github' | 'sites'>('all');
  const [sourceQuery, setSourceQuery] = useState('');
  const [sandboxPrompt, setSandboxPrompt] = useState('');
  const [sandboxMedia, setSandboxMedia] = useState<UploadedMediaSlotItem[]>([]);

  const handleAttachSandboxMedia = (picked: PickedLibraryAsset): UploadedMediaSlotItem => {
    const kind = picked.kind || 'image';
    const created: UploadedMediaSlotItem = {
      kind,
      index: sandboxMedia.filter((m) => m.kind === kind).length,
      id: picked.id,
      assetId: picked.assetId || picked.id,
      label: picked.label,
      thumbnailUrl: picked.thumbnailUrl,
      url: picked.url,
    };
    setSandboxMedia((prev) => [...prev, { ...created, index: prev.filter((m) => m.kind === kind).length }]);
    return created;
  };

  const featuredSources = useMemo(
    () => catalog.researchSources.filter((s) => s.featuredInTemplates),
    [catalog.researchSources],
  );
  const featuredGithub = useMemo(
    () => featuredSources.filter((s) => String(s.resourceType || '').includes('GitHub')),
    [featuredSources],
  );
  const featuredSites = useMemo(
    () => featuredSources.filter((s) => !String(s.resourceType || '').includes('GitHub')),
    [featuredSources],
  );

  const filteredSources = useMemo(() => {
    const q = sourceQuery.trim().toLowerCase();
    return catalog.researchSources.filter((item) => {
      const isGh = String(item.resourceType || '').includes('GitHub');
      if (sourceFilter === 'featured' && !item.featuredInTemplates) return false;
      if (sourceFilter === 'github' && !isGh) return false;
      if (sourceFilter === 'sites' && (isGh || !item.featuredInTemplates)) return false;
      if (!q) return true;
      return `${item.title} ${item.status || ''} ${item.license || ''} ${item.resourceType || ''} ${item.studiedPattern || ''}`
        .toLowerCase()
        .includes(q);
    });
  }, [catalog.researchSources, sourceFilter, sourceQuery]);

  return (
    <div className="space-y-6">
      {/* 1. 核心写作方法 & 5 条导演原则 */}
      <section className="studio-card space-y-4 rounded-2xl p-5">
        <div>
          <div className="font-mono text-[10px] uppercase tracking-wider text-[var(--accent)]">
            DIRECTOR METHODOLOGY · 5 PRINCIPLES
          </div>
          <h2 className="mt-1 text-sm font-semibold text-[var(--text-primary)]">工业级导演分镜写作 5 条核心原则</h2>
          <p className="mt-1 text-xs leading-relaxed text-[var(--text-secondary)]">{catalog.writingMethod}</p>
        </div>
        <div className="grid grid-cols-1 gap-2.5 md:grid-cols-5">
          {catalog.principles.map((p, idx) => (
            <article key={idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
              <span className="font-mono text-xs font-bold text-[var(--accent)]">0{idx + 1}</span>
              <p className="mt-1 leading-relaxed text-[var(--text-primary)]">{p}</p>
            </article>
          ))}
        </div>
      </section>

      {/* 2. 广告创意与镜头策略对照 */}
      <section className="space-y-3">
        <div className="flex items-center gap-2">
          <Compass className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">
            广告创意与镜头策略对照 ({catalog.adProfiles.length} 套)
          </h2>
        </div>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {catalog.adProfiles.map((prof) => (
            <article key={prof.id} className="studio-card flex flex-col justify-between space-y-2.5 rounded-2xl p-4 text-xs">
              <div className="space-y-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                    {prof.category}
                  </span>
                  <span className="font-mono text-[10px] text-[var(--text-muted)]">{prof.id}</span>
                </div>
                <h3 className="text-sm font-semibold text-[var(--text-primary)]">{prof.title}</h3>
                <p className="text-[var(--text-secondary)]">{prof.summary}</p>
                <dl className="space-y-1.5 rounded-xl bg-[var(--bg-elevated)] p-2.5 text-[11px]">
                  <div><dt className="font-semibold text-[var(--text-primary)]">节拍：</dt><dd className="text-[var(--text-secondary)]">{prof.beatStrategy}</dd></div>
                  <div><dt className="font-semibold text-[var(--text-primary)]">镜头：</dt><dd className="text-[var(--text-secondary)]">{prof.shotLanguage}</dd></div>
                  <div><dt className="font-semibold text-[var(--text-primary)]">运镜：</dt><dd className="text-[var(--text-secondary)]">{prof.cameraLanguage}</dd></div>
                  <div><dt className="font-semibold text-[var(--text-primary)]">声音：</dt><dd className="text-[var(--text-secondary)]">{prof.soundEdit}</dd></div>
                  <div><dt className="font-semibold text-[var(--status-warn)]">真值边界：</dt><dd className="text-[var(--text-secondary)]">{prof.claimPolicy}</dd></div>
                </dl>
              </div>
            </article>
          ))}
        </div>
      </section>

      {/* 3. 9 套导演方案写作母版 */}
      <section className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">
            导演方案写作母版 ({catalog.productionTemplates.length} 套)
          </h2>
          <span className="text-xs text-[var(--text-muted)]">复制母版指令或一键带入 AI 导演台开启新方案</span>
        </div>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {catalog.productionTemplates.map((tpl) => (
            <article key={tpl.id} className="studio-card flex flex-col justify-between space-y-3 rounded-2xl p-4 text-xs">
              <div className="space-y-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                    {tpl.category}
                  </span>
                  <span className="font-mono text-[11px] text-[var(--text-muted)]">
                    {tpl.defaultSpec?.totalDuration}s · {tpl.defaultSpec?.aspectRatio}
                  </span>
                </div>
                <h3 className="text-sm font-semibold text-[var(--text-primary)]">{tpl.title}</h3>
                <p className="text-[var(--text-secondary)]">{tpl.summary}</p>
                {tpl.tags?.length > 0 && (
                  <div className="flex flex-wrap gap-1">
                    {tpl.tags.map((tag) => (
                      <span key={tag} className="rounded bg-[var(--bg-elevated)] px-2 py-0.5 text-[10px] text-[var(--text-muted)]">
                        {tag}
                      </span>
                    ))}
                  </div>
                )}
                <details className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
                  <summary className="cursor-pointer font-medium text-[var(--text-primary)]">查看完整模板提示词</summary>
                  <pre className="mt-2 whitespace-pre-wrap font-mono text-[11px] leading-relaxed text-[var(--text-secondary)]">
                    {tpl.masterPrompt}
                  </pre>
                </details>
              </div>
              <div className="flex items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-3">
                <CopyActionButton value={tpl.masterPrompt} label="复制模板" />
                <button
                  type="button"
                  onClick={() => onUseForNewPlan({ templateId: tpl.id, brief: tpl.masterPrompt })}
                  className="inline-flex items-center gap-1 rounded-xl bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                >
                  <Sparkles className="h-3.5 w-3.5" />
                  <span>用于新方案</span>
                </button>
              </div>
            </article>
          ))}
        </div>
      </section>

      {/* 4. 新版 @ 芯片草稿编辑器演练区 */}
      <section className="studio-card space-y-3 rounded-2xl p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">导演提示词草稿演练（新版 @ 资产芯片编辑器）</h2>
            <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
              结合上方导演原则与母版结构，输入 @ 快速引入姿态库、服饰库、人像库、白模/深度视频库与我的素材库，完成后直接送入 AI 导演台。
            </p>
          </div>
          <button
            type="button"
            disabled={!sandboxPrompt.trim()}
            onClick={() => onUseForNewPlan({ brief: sandboxPrompt.trim(), attachedMedia: sandboxMedia })}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            <Sparkles className="h-3.5 w-3.5" />
            <span>用于新方案</span>
          </button>
        </div>
        <AtMentionComposer
          value={sandboxPrompt}
          onChange={(next) => setSandboxPrompt(next)}
          uploadedMedia={sandboxMedia}
          onAttachMedia={handleAttachSandboxMedia}
          placeholder="在此草拟导演提示词或创意需求，键入 @ 即可呼出六大资产库并插入带缩略图的行内原子芯片..."
          rows={3}
          ariaLabel="方法页导演提示词草稿编辑器"
        />
      </section>

      {/* 5. 49 条研究与开源合规索引 */}
      <section className="space-y-4">
        <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
          <div className="flex items-center gap-2">
            <BookOpen className="h-4 w-4 text-[var(--status-ok)]" />
            <div>
              <h2 className="text-sm font-semibold text-[var(--text-primary)]">
                研究与开源合规索引 ({filteredSources.length} / {catalog.researchSources.length} 条)
              </h2>
              <p className="text-[11px] text-[var(--text-muted)]">
                精选参考站点 {featuredSites.length} 项 · GitHub 开源项目 {featuredGithub.length} 项 · 全部标注提炼方法、系统应用与许可边界
              </p>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <div className="flex flex-wrap gap-1">
              {(
                [
                  ['all', `全部 (${catalog.researchSources.length})`],
                  ['featured', `精选入口 (${featuredSources.length})`],
                  ['sites', `参考网站 (${featuredSites.length})`],
                  ['github', `GitHub 项目 (${featuredGithub.length})`],
                ] as const
              ).map(([k, label]) => (
                <button
                  key={k}
                  type="button"
                  onClick={() => setSourceFilter(k)}
                  className={`rounded-full border px-2.5 py-1 text-[11px] font-medium ${
                    sourceFilter === k
                      ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
            <div className="relative w-52">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
              <input
                type="text"
                value={sourceQuery}
                onChange={(e) => setSourceQuery(e.target.value)}
                placeholder="检索名称、许可或方法..."
                className="studio-input w-full rounded-lg py-1.5 pl-8 pr-3 text-xs"
              />
            </div>
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2 xl:grid-cols-3">
          {filteredSources.map((src) => (
            <article key={src.id} className="studio-card flex flex-col justify-between space-y-2 rounded-2xl p-4 text-xs">
              <div className="space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <span className="font-mono text-[10px] text-[var(--accent)]">
                      {src.resourceType || src.type || src.status || '公开资料'}
                    </span>
                    <h3 className="mt-0.5 text-sm font-semibold text-[var(--text-primary)]">{src.title || src.name}</h3>
                  </div>
                  {src.url && (
                    <a
                      href={src.url}
                      target="_blank"
                      rel="noreferrer"
                      aria-label={`打开 ${src.title}`}
                      className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--accent)] hover:border-[var(--accent-border)]"
                    >
                      <ExternalLink className="h-3.5 w-3.5" />
                    </a>
                  )}
                </div>
                {src.license && (
                  <div className="inline-flex items-center gap-1 rounded bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--status-ok)]">
                    <Layers className="h-3 w-3" />
                    <span>{src.license}</span>
                  </div>
                )}
                <dl className="space-y-1 text-[11px]">
                  {src.studiedPattern && (
                    <div>
                      <dt className="inline font-semibold text-[var(--text-primary)]">提炼方法：</dt>
                      <dd className="inline text-[var(--text-secondary)]">{src.studiedPattern}</dd>
                    </div>
                  )}
                  {src.application && (
                    <div>
                      <dt className="inline font-semibold text-[var(--text-primary)]">系统应用：</dt>
                      <dd className="inline text-[var(--text-secondary)]">{src.application}</dd>
                    </div>
                  )}
                  {src.boundary && (
                    <div>
                      <dt className="inline font-semibold text-[var(--status-warn)]">使用边界：</dt>
                      <dd className="inline text-[var(--text-muted)]">{src.boundary}</dd>
                    </div>
                  )}
                </dl>
              </div>
            </article>
          ))}
        </div>
      </section>
    </div>
  );
};
