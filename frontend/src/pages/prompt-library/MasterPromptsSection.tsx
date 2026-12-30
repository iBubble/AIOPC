import React, { useMemo, useState } from 'react';
import { BookOpen, ChevronLeft, ChevronRight, Search } from 'lucide-react';
import { MasterPromptCard } from './MasterPromptCard';
import { MODALITY_META, type MasterPromptItem, type PromptModality } from './types';

interface MasterPromptsSectionProps {
  prompts: MasterPromptItem[];
  loading: boolean;
  onUsePrompt: (item: MasterPromptItem) => void;
}

const PAGE_SIZE = 18;

const MODALITY_TABS: Array<{ id: PromptModality; label: string }> = [
  { id: 'all', label: '全部模态' },
  { id: 't2i', label: MODALITY_META.t2i.label },
  { id: 'i2i', label: MODALITY_META.i2i.label },
  { id: 'video', label: MODALITY_META.video.label },
  { id: 'digital_human', label: MODALITY_META.digital_human.label },
  { id: 'music', label: MODALITY_META.music.label },
];

export const MasterPromptsSection: React.FC<MasterPromptsSectionProps> = ({
  prompts,
  loading,
  onUsePrompt,
}) => {
  const [modality, setModality] = useState<PromptModality>('all');
  const [subCategory, setSubCategory] = useState('');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);

  const counts = useMemo(() => {
    const map: Record<string, number> = { all: prompts.length };
    prompts.forEach((p) => {
      map[p.modality] = (map[p.modality] || 0) + 1;
    });
    return map;
  }, [prompts]);

  const subCategories = useMemo(() => {
    if (modality === 'all') return [];
    const subMap = new Map<string, number>();
    prompts.forEach((p) => {
      if (p.modality !== modality) return;
      const sc = (p.sub_category || p.category || '').trim();
      if (sc) subMap.set(sc, (subMap.get(sc) || 0) + 1);
    });
    return Array.from(subMap.entries());
  }, [prompts, modality]);

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return prompts.filter((item) => {
      if (modality !== 'all' && item.modality !== modality) return false;
      const sc = (item.sub_category || item.category || '').trim();
      if (subCategory && sc !== subCategory) return false;
      if (!q) return true;
      const haystack = `${item.title} ${item.sub_category ?? ''} ${item.category ?? ''} ${item.prompt_zh ?? ''} ${item.prompt_en ?? ''} ${item.style ?? ''} ${item.lyrics ?? ''} ${(item.tags ?? []).join(' ')}`.toLowerCase();
      return haystack.includes(q);
    });
  }, [prompts, modality, subCategory, keyword]);

  const totalPages = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
  const safePage = Math.min(page, totalPages);
  const pagedItems = filtered.slice((safePage - 1) * PAGE_SIZE, safePage * PAGE_SIZE);

  return (
    <section id="master-prompts" className="space-y-4 border-t border-[var(--border-subtle)] pt-6 scroll-mt-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 className="text-base font-semibold text-[var(--text-primary)]">
            {prompts.length}+ 大师提示词库
            <span className="ml-2 font-mono text-xs font-normal text-[var(--text-muted)]">
              ({filtered.length} / {prompts.length})
            </span>
          </h2>
          <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
            覆盖文生图（含东方美学电影/漫剧人设）、图生图、视频生成（含微表情表演/电影级运镜）、数字人与音乐创作全模态。
          </p>
        </div>

        <div className="relative w-full sm:w-72">
          <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
          <input
            type="text"
            value={keyword}
            onChange={(e) => { setKeyword(e.target.value); setPage(1); }}
            placeholder="搜索提示词标题、分类、标签或 LoRA..."
            className="studio-input w-full rounded-lg py-1.5 pr-3 pl-8 text-xs"
          />
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        {MODALITY_TABS.map((tab) => {
          const active = modality === tab.id;
          const isAvatar = tab.id === 'digital_human';
          return (
            <button
              key={tab.id}
              type="button"
              onClick={() => { setModality(tab.id); setSubCategory(''); setPage(1); }}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors ${
                active
                  ? isAvatar
                    ? 'border-[var(--avatar-border)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                    : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <span>{tab.label}</span>
              <span className="font-mono text-[10px] opacity-80">{counts[tab.id] ?? 0}</span>
            </button>
          );
        })}
      </div>

      {subCategories.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => { setSubCategory(''); setPage(1); }}
            className={`rounded-md px-2.5 py-1 text-[11px] ${!subCategory ? 'bg-[var(--accent)] font-medium text-[var(--accent-fg)]' : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}
          >
            全部子类
          </button>
          {subCategories.map(([sc, cnt]) => (
            <button
              key={sc}
              type="button"
              onClick={() => { setSubCategory(sc); setPage(1); }}
              className={`rounded-md px-2.5 py-1 text-[11px] ${subCategory === sc ? 'bg-[var(--accent)] font-medium text-[var(--accent-fg)]' : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}
            >
              {sc} ({cnt})
            </button>
          ))}
        </div>
      )}

      {loading ? (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {[1, 2, 3].map((idx) => (
            <div key={idx} className="studio-card h-56 animate-pulse rounded-2xl p-4" />
          ))}
        </div>
      ) : filtered.length === 0 ? (
        <div className="studio-card flex flex-col items-center rounded-2xl py-12 text-center">
          <BookOpen className="h-7 w-7 text-[var(--text-muted)]" />
          <p className="mt-2 text-xs font-medium text-[var(--text-primary)]">未找到匹配的大师提示词</p>
          <p className="mt-1 text-[11px] text-[var(--text-muted)]">尝试切换全部分类或缩短检索关键词。</p>
        </div>
      ) : (
        <>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
            {pagedItems.map((item) => (
              <MasterPromptCard key={item.id} item={item} onUsePrompt={onUsePrompt} />
            ))}
          </div>
          {filtered.length > PAGE_SIZE && (
            <div className="flex items-center justify-between pt-2 text-xs">
              <span className="text-[var(--text-muted)]">第 {safePage} / {totalPages} 页（共 {filtered.length} 条）</span>
              <div className="flex items-center gap-1.5">
                <button type="button" disabled={safePage <= 1} onClick={() => setPage((p) => p - 1)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 disabled:opacity-40">
                  <ChevronLeft className="h-3.5 w-3.5" />上一页
                </button>
                <button type="button" disabled={safePage >= totalPages} onClick={() => setPage((p) => p + 1)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 disabled:opacity-40">
                  下一页<ChevronRight className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          )}
        </>
      )}
    </section>
  );
};
