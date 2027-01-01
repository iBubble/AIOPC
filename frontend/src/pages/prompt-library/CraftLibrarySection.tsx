import React, { useEffect, useMemo, useState } from 'react';
import { BookOpen, ChevronLeft, ChevronRight, Copy, Eye, Search, Sparkles } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import {
  fetchPromptCraftList,
  PROMPT_CRAFT_DOMAIN_META,
  PROMPT_CRAFT_DOMAINS_ORDER,
  type PromptCraftDomain,
  type PromptCraftItem,
} from '@/lib/promptCraftApi';
import { CraftDetailModal } from './CraftDetailModal';

interface CraftLibrarySectionProps {
  onSendToStudio: (item: PromptCraftItem, route: string) => void;
}

export const CraftLibrarySection: React.FC<CraftLibrarySectionProps> = ({ onSendToStudio }) => {
  const [domain, setDomain] = useState<string>('emotion_arc');
  const [category, setCategory] = useState('');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [items, setItems] = useState<PromptCraftItem[]>([]);
  const [total, setTotal] = useState(0);
  const [domainCounts, setDomainCounts] = useState<Record<string, number>>({});
  const [catsByDomain, setCatsByDomain] = useState<Record<string, Record<string, number>>>({});
  const [detailItem, setDetailItem] = useState<PromptCraftItem | null>(null);
  const [copiedId, setCopiedId] = useState('');

  useEffect(() => {
    let alive = true;
    setLoading(true);
    fetchPromptCraftList({ domain, category, q: keyword, page, page_size: 18 })
      .then((res) => {
        if (!alive) return;
        setItems(res.items);
        setTotal(res.total);
        setDomainCounts(res.domain_counts);
        setCatsByDomain(res.categories_by_domain);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [domain, category, keyword, page]);

  const totalCraftCount = useMemo(
    () => Object.values(domainCounts).reduce((acc, n) => acc + n, 0),
    [domainCounts],
  );
  const categories = useMemo(() => {
    if (domain === 'all') return [];
    return Object.entries(catsByDomain[domain] ?? {});
  }, [domain, catsByDomain]);
  const totalPages = Math.max(1, Math.ceil(total / 18));

  const copyPrompt = async (it: PromptCraftItem) => {
    const txt = it.prompt_zh || it.prompt_en;
    if (!txt) return;
    if (await copyTextToClipboard(txt)) {
      setCopiedId(it.id);
      window.setTimeout(() => setCopiedId(''), 1400);
    }
  };

  return (
    <section id="craft-library" className="space-y-4 border-t border-[var(--border-subtle)] pt-6 scroll-mt-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 className="flex items-center gap-2 text-base font-semibold text-[var(--text-primary)]">
            <Sparkles className="h-4 w-4 text-[var(--accent)]" />
            <span>表演与运镜技法库</span>
            <span className="font-mono text-xs font-normal text-[var(--text-muted)]">({totalCraftCount || 845} 条结构化技法)</span>
          </h2>
          <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
            涵盖 32 组动态情绪弧线、101 喜怒哀乐表情词典、动作特写、电影/漫剧运镜、300+ 电影风格、FACS 规则与新媒体技能。
          </p>
        </div>

        <div className="relative w-full sm:w-72">
          <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
          <input
            type="text"
            value={keyword}
            onChange={(e) => { setKeyword(e.target.value); setPage(1); }}
            placeholder="搜索情绪、表情、运镜、影调或指令..."
            className="studio-input w-full rounded-lg py-1.5 pr-3 pl-8 text-xs"
          />
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          onClick={() => { setDomain('all'); setCategory(''); setPage(1); }}
          className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors ${
            domain === 'all' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
          }`}
        >
          <span>全部技法</span>
          <span className="font-mono text-[10px] opacity-80">{totalCraftCount}</span>
        </button>
        {PROMPT_CRAFT_DOMAINS_ORDER.map((domId) => {
          const active = domain === domId;
          return (
            <button
              key={domId}
              type="button"
              onClick={() => { setDomain(domId); setCategory(''); setPage(1); }}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors ${
                active ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <span>{PROMPT_CRAFT_DOMAIN_META[domId].shortLabel}</span>
              <span className="font-mono text-[10px] opacity-80">{domainCounts[domId] ?? 0}</span>
            </button>
          );
        })}
      </div>

      {categories.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5">
          <button type="button" onClick={() => { setCategory(''); setPage(1); }} className={`rounded-md px-2.5 py-1 text-[11px] ${!category ? 'bg-[var(--accent)] font-medium text-[var(--accent-fg)]' : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
            全部分类
          </button>
          {categories.map(([cat, cnt]) => (
            <button key={cat} type="button" onClick={() => { setCategory(cat); setPage(1); }} className={`rounded-md px-2.5 py-1 text-[11px] ${category === cat ? 'bg-[var(--accent)] font-medium text-[var(--accent-fg)]' : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
              {cat} ({cnt})
            </button>
          ))}
        </div>
      )}

      {loading ? (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          {[1, 2, 3, 4, 5, 6].map((i) => <div key={i} className="studio-card h-40 animate-pulse rounded-2xl p-4" />)}
        </div>
      ) : items.length === 0 ? (
        <div className="studio-card flex flex-col items-center rounded-2xl py-10 text-center">
          <BookOpen className="h-7 w-7 text-[var(--text-muted)]" />
          <p className="mt-2 text-xs font-medium text-[var(--text-primary)]">未找到匹配的表演或运镜技法</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          {items.map((it) => (
            <div key={it.id} className="studio-card flex flex-col justify-between rounded-2xl p-4">
              <div className="space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <span className="rounded bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] font-medium text-[var(--accent)]">
                    {PROMPT_CRAFT_DOMAIN_META[it.domain as PromptCraftDomain]?.shortLabel ?? it.domain} · {it.category}
                  </span>
                  <span className="font-mono text-[10px] text-[var(--text-muted)]">{it.id}</span>
                </div>
                <h3 className="text-sm font-semibold text-[var(--text-primary)]">{it.title}</h3>
                {it.summary && <p className="line-clamp-2 text-[11px] text-[var(--text-secondary)]">{it.summary}</p>}
                <p className="line-clamp-3 rounded-xl bg-[var(--bg-elevated)] p-2.5 text-[11px] leading-relaxed text-[var(--text-primary)]">
                  {it.prompt_zh || it.prompt_en}
                </p>
              </div>
              <div className="mt-3 flex items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2.5">
                <button type="button" onClick={() => setDetailItem(it)} className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--accent)] hover:underline">
                  <Eye className="h-3.5 w-3.5" />
                  <span>查看详情/时间轴</span>
                </button>
                <div className="flex items-center gap-1.5">
                  <button type="button" onClick={() => void copyPrompt(it)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                    <Copy className="h-3 w-3" />
                    <span>{copiedId === it.id ? '已复制' : '复制'}</span>
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {total > 18 && (
        <div className="flex items-center justify-between pt-2 text-xs">
          <span className="text-[var(--text-muted)]">第 {page} / {totalPages} 页（共 {total} 条）</span>
          <div className="flex items-center gap-1.5">
            <button type="button" disabled={page <= 1} onClick={() => setPage((p) => p - 1)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 disabled:opacity-40">
              <ChevronLeft className="h-3.5 w-3.5" />上一页
            </button>
            <button type="button" disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 disabled:opacity-40">
              下一页<ChevronRight className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      )}

      <CraftDetailModal item={detailItem} onClose={() => setDetailItem(null)} onSendToStudio={onSendToStudio} />
    </section>
  );
};
