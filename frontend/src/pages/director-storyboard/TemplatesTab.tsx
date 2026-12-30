import React, { useMemo, useState } from 'react';
import { Clock, Clapperboard, Search, Send, Sparkles, Eye } from 'lucide-react';
import { DURATION_FILTER_BUCKETS } from './catalogFallbacks';
import { formatTeachingWorkCopyText } from './catalogUtils';
import { CopyActionButton } from './DirectorUiBits';
import { WorkMethodDetailView } from './WorkMethodDetailView';
import type {
  DirectorCatalogData,
  DirectorScript,
  DirectorTeachingWork,
  SegmentKeyframeState,
} from './types';

interface TemplatesTabProps {
  catalog: DirectorCatalogData;
  loading: boolean;
  onUseForNewPlan: (preset: { title: string; brief: string; templateId?: string }) => void;
  onSendToConsole: (script: DirectorScript, keyframes?: Record<string, SegmentKeyframeState>) => void;
  onSendWorkToConsole: (work: DirectorTeachingWork, keyframes?: Record<string, SegmentKeyframeState>) => void;
}

function scriptToTeachingWork(sc: DirectorScript): DirectorTeachingWork {
  const dur = sc.total_duration_sec ?? sc.duration_s ?? 20;
  const segDur = sc.segment_duration_sec ?? sc.segment_duration_s ?? 10;
  return {
    id: sc.id,
    title: sc.title,
    category: sc.category || '商业脚本',
    summary: sc.hook_strategy || '商业分镜脚本模板，支持一键载入 AI 导演台或直接送入全功能导演台。',
    status: '商业分镜模板',
    spec: {
      totalDuration: dur,
      segmentDuration: segDur,
      aspectRatio: sc.aspect_ratio || '9:16',
      model: 'MiniMax H3',
      mode: (sc.h3_mode || 't2va').toUpperCase(),
    },
    creativeThesis: sc.hook_strategy,
    assetBible: sc.asset_bible,
    segments: sc.segments || [],
    customizationTips: ['保留分段节奏与景别切换，将品牌产品与对白替换为你自己的产品卖点即可。'],
    qc: ['每段时长严格控制在 ≤10s', '替换对白与资产圣经中的核心道具外观'],
  };
}

export const TemplatesTab: React.FC<TemplatesTabProps> = ({
  catalog,
  loading,
  onUseForNewPlan,
  onSendToConsole,
  onSendWorkToConsole,
}) => {
  const [durBucket, setDurBucket] = useState<'all' | number>('all');
  const [category, setCategory] = useState('全部');
  const [ratio, setRatio] = useState<'ALL' | '9:16' | '16:9'>('ALL');
  const [query, setQuery] = useState('');
  const [openedWork, setOpenedWork] = useState<DirectorTeachingWork | null>(null);

  const refTemplates = catalog.referenceTemplates;
  const scripts = catalog.scripts;

  const filteredRefs = useMemo(() => {
    const q = query.trim().toLowerCase();
    return refTemplates.filter((item) => {
      const dur = item.spec?.totalDuration ?? item.bucket_sec ?? 0;
      if (durBucket !== 'all' && dur !== durBucket) return false;
      if (!q) return true;
      return `${item.title} ${item.category} ${item.summary} ${(item.tags ?? []).join(' ')}`.toLowerCase().includes(q);
    });
  }, [refTemplates, durBucket, query]);

  const scriptCategories = useMemo(() => {
    const set = new Set<string>(['全部']);
    scripts.forEach((s) => {
      if (s.category) set.add(s.category);
    });
    return Array.from(set);
  }, [scripts]);

  const filteredScripts = useMemo(() => {
    const q = query.trim().toLowerCase();
    return scripts.filter((t) => {
      const dur = t.total_duration_sec ?? t.duration_s ?? 0;
      if (durBucket !== 'all' && dur !== durBucket) return false;
      if (category !== '全部' && t.category !== category) return false;
      if (ratio !== 'ALL' && t.aspect_ratio !== ratio) return false;
      if (!q) return true;
      return `${t.title} ${t.category ?? ''} ${t.hook_strategy ?? ''} ${t.h3_mode}`.toLowerCase().includes(q);
    });
  }, [scripts, durBucket, category, ratio, query]);

  if (openedWork) {
    return (
      <WorkMethodDetailView
        key={openedWork.id}
        work={openedWork}
        researchSources={catalog.researchSources}
        backLabel="返回模板提示词库"
        onBack={() => setOpenedWork(null)}
        onUseForNewPlan={(w) => {
          setOpenedWork(null);
          onUseForNewPlan({
            title: `${w.title} · 改写方案`,
            brief: `参考模板《${w.title}》结构（${w.summary}），请改写为我的专属视频脚本：`,
          });
        }}
        onSendToConsole={(w, kfs) => onSendWorkToConsole(w, kfs)}
      />
    );
  }

  return (
    <div className="space-y-5">
      <div className="studio-card space-y-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="按总时长筛选模板">
            <button
              type="button"
              onClick={() => setDurBucket('all')}
              className={`inline-flex items-center gap-1 rounded-full border px-3 py-1 text-xs font-medium ${
                durBucket === 'all'
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              <Clock className="h-3 w-3" />
              <span>全部时长 ({refTemplates.length + scripts.length})</span>
            </button>
            {DURATION_FILTER_BUCKETS.map((sec) => {
              const cnt =
                refTemplates.filter((r) => (r.spec?.totalDuration ?? r.bucket_sec) === sec).length +
                scripts.filter((s) => (s.total_duration_sec ?? s.duration_s) === sec).length;
              return (
                <button
                  key={sec}
                  type="button"
                  onClick={() => setDurBucket(sec)}
                  className={`rounded-full border px-3 py-1 font-mono text-xs font-medium ${
                    durBucket === sec
                      ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                  }`}
                >
                  {sec} 秒 ({cnt})
                </button>
              );
            })}
          </div>
          <div className="relative w-56">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="搜索模板标题、标签或钩子..."
              className="studio-input w-full rounded-lg py-1.5 pl-8 pr-3 text-xs"
            />
          </div>
        </div>
        <p className="text-[11px] text-[var(--text-muted)]">{catalog.localDirectorNote}</p>
      </div>

      {/* 15 套原厂毫秒逐镜参考模板 */}
      <section className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">
            原厂毫秒逐镜参考模板 ({filteredRefs.length} / {refTemplates.length})
          </h2>
          <span className="text-[11px] text-[var(--text-muted)]">8 / 10 / 15 秒为单段；20 秒 2×10s，30 秒 3×10s</span>
        </div>

        {loading && refTemplates.length === 0 ? (
          <div className="studio-card rounded-2xl py-12 text-center text-xs text-[var(--text-muted)]">正在加载模板...</div>
        ) : filteredRefs.length === 0 ? (
          <div className="studio-card rounded-2xl py-10 text-center text-xs text-[var(--text-muted)]">当前筛选条件下无匹配逐镜模板</div>
        ) : (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
            {filteredRefs.map((tpl) => {
              const total = tpl.spec?.totalDuration ?? tpl.bucket_sec ?? 0;
              const tplRatio = tpl.spec?.aspectRatio ?? tpl.aspect_ratio ?? '9:16';
              const copyPayload = formatTeachingWorkCopyText(tpl, catalog.researchSources);
              return (
                <article
                  key={tpl.id}
                  className="studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors hover:border-[var(--accent-border)]"
                >
                  <div className="space-y-2.5">
                    <div className="flex items-center justify-between gap-2">
                      <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                        {tpl.category}
                      </span>
                      <span className="font-mono text-[11px] text-[var(--text-muted)]">
                        {total}s · {tpl.segments.length} 段 · {tplRatio}
                      </span>
                    </div>
                    <h3 className="text-sm font-semibold text-[var(--text-primary)]">{tpl.title}</h3>
                    <p className="line-clamp-2 text-xs leading-relaxed text-[var(--text-secondary)]">{tpl.summary}</p>
                    {tpl.tags && tpl.tags.length > 0 && (
                      <div className="flex flex-wrap gap-1">
                        {tpl.tags.slice(0, 4).map((tag) => (
                          <span key={tag} className="rounded bg-[var(--bg-elevated)] px-2 py-0.5 text-[10px] text-[var(--text-muted)]">
                            {tag}
                          </span>
                        ))}
                      </div>
                    )}
                    <div className="space-y-1 rounded-xl bg-[var(--bg-elevated)] p-2.5 text-[11px] text-[var(--text-secondary)]">
                      {tpl.segments.map((s, idx) => (
                        <div key={s.id || idx} className="flex items-baseline gap-2">
                          <span className="shrink-0 font-mono text-[10px] text-[var(--accent)]">{s.editRange || `SEG-0${idx + 1}`}</span>
                          <span className="line-clamp-1">{s.purpose}</span>
                        </div>
                      ))}
                    </div>
                    {tpl.local_split_note && (
                      <p className="text-[10px] text-[var(--status-warn)]">{tpl.local_split_note}</p>
                    )}
                  </div>

                  <div className="mt-4 space-y-2 border-t border-[var(--border-subtle)] pt-3">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => setOpenedWork(tpl)}
                        className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1.5 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)]"
                      >
                        <Eye className="h-3 w-3 text-[var(--accent)]" />
                        <span>查看整套模板</span>
                      </button>
                      <CopyActionButton value={copyPayload} label="复制整套" />
                      <button
                        type="button"
                        onClick={() =>
                          onUseForNewPlan({
                            title: `${tpl.title} · 改写`,
                            brief: `参考《${tpl.title}》结构（${tpl.summary}），请改写为我的专属脚本：`,
                          })
                        }
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-[11px] font-medium text-[var(--accent)] hover:opacity-90"
                      >
                        <Sparkles className="h-3 w-3" />
                        <span>用于新方案</span>
                      </button>
                    </div>
                    <button
                      type="button"
                      onClick={() => onSendWorkToConsole(tpl)}
                      className="flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                    >
                      <Send className="h-3.5 w-3.5" />
                      <span>整套送入导演台 · {tpl.segments.length} 段</span>
                    </button>
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </section>

      {/* 32 套商业分镜脚本库 */}
      <section className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">
            商业分镜脚本库 ({filteredScripts.length} / {scripts.length})
          </h2>
          <div className="flex flex-wrap items-center gap-2">
            <div className="flex flex-wrap items-center gap-1">
              {scriptCategories.map((cat) => (
                <button
                  key={cat}
                  type="button"
                  onClick={() => setCategory(cat)}
                  className={`rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${
                    category === cat
                      ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                  }`}
                >
                  {cat}
                </button>
              ))}
            </div>
            <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5">
              {(['ALL', '9:16', '16:9'] as const).map((r) => (
                <button
                  key={r}
                  type="button"
                  onClick={() => setRatio(r)}
                  className={`rounded-md px-2 py-0.5 font-mono text-[10px] font-medium ${
                    ratio === r ? 'bg-[var(--bg-surface)] text-[var(--accent)] shadow-sm' : 'text-[var(--text-muted)]'
                  }`}
                >
                  {r === 'ALL' ? '全画幅' : r}
                </button>
              ))}
            </div>
          </div>
        </div>

        {filteredScripts.length === 0 ? (
          <div className="studio-card rounded-2xl py-10 text-center text-xs text-[var(--text-muted)]">
            暂无匹配的商业脚本（请调整时长、分类或画幅筛选条件）
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
            {filteredScripts.map((tpl) => {
              const total = tpl.total_duration_sec ?? tpl.duration_s ?? 0;
              const tw = scriptToTeachingWork(tpl);
              const copyText = formatTeachingWorkCopyText(tw, catalog.researchSources);
              return (
                <div
                  key={tpl.id}
                  className="studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors hover:border-[var(--accent-border)]"
                >
                  <div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                        {tpl.category || '商业脚本'}
                      </span>
                      <span className="font-mono text-[11px] text-[var(--text-muted)]">
                        {total}s · {tpl.aspect_ratio} · {tpl.h3_mode}
                      </span>
                    </div>
                    <h3 className="mt-2 text-sm font-semibold text-[var(--text-primary)]">{tpl.title}</h3>
                    {tpl.hook_strategy && (
                      <p className="mt-1.5 line-clamp-2 text-xs leading-relaxed text-[var(--text-secondary)]">
                        {tpl.hook_strategy}
                      </p>
                    )}
                    <div className="mt-2.5 flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
                      <Clapperboard className="h-3.5 w-3.5 text-[var(--accent)]" />
                      <span>共 {tpl.segments?.length ?? 0} 段分镜（每段 ≤10s）</span>
                    </div>
                  </div>
                  <div className="mt-4 space-y-2 border-t border-[var(--border-subtle)] pt-3">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => setOpenedWork(tw)}
                        className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1.5 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)]"
                      >
                        <Eye className="h-3 w-3 text-[var(--accent)]" />
                        <span>查看整套模板</span>
                      </button>
                      <CopyActionButton value={copyText} label="复制整套" />
                      <button
                        type="button"
                        onClick={() =>
                          onUseForNewPlan({
                            title: `${tpl.title} · 新方案`,
                            brief: `参考商业脚本《${tpl.title}》（${tpl.hook_strategy || ''}），请为我的产品/故事生成新分镜：`,
                          })
                        }
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-[11px] font-medium text-[var(--accent)]"
                      >
                        <Sparkles className="h-3 w-3" />
                        <span>用于新方案</span>
                      </button>
                    </div>
                    <button
                      type="button"
                      onClick={() => onSendToConsole(tpl)}
                      className="flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                    >
                      <Send className="h-3.5 w-3.5" />
                      <span>整套送入导演台 · {tpl.segments?.length ?? 0} 段</span>
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
};
