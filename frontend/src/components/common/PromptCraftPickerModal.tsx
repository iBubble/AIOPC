import React, { useEffect, useMemo, useState } from 'react';
import { ChevronLeft, ChevronRight, Layers, Search, Sparkles, X } from 'lucide-react';
import {
  fetchPromptCraftList,
  PROMPT_CRAFT_DOMAIN_META,
  PROMPT_CRAFT_DOMAINS_ORDER,
  type PromptCraftDomain,
  type PromptCraftItem,
} from '@/lib/promptCraftApi';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { PromptCraftItemRow } from './PromptCraftItemRow';

interface PromptCraftPickerModalProps {
  open: boolean;
  title?: string;
  defaultDomain?: PromptCraftDomain | 'all';
  moduleFilter?: string;
  onClose: () => void;
  onInsert: (text: string, items: PromptCraftItem[]) => void;
}

export const PromptCraftPickerModal: React.FC<PromptCraftPickerModalProps> = ({
  open,
  title = '表演、运镜与技能技法库',
  defaultDomain = 'all',
  moduleFilter,
  onClose,
  onInsert,
}) => {
  const [domain, setDomain] = useState<string>(defaultDomain);
  const [category, setCategory] = useState('');
  const [keyword, setKeyword] = useState('');
  const [onlyModule, setOnlyModule] = useState(Boolean(moduleFilter));
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  const [items, setItems] = useState<PromptCraftItem[]>([]);
  const [total, setTotal] = useState(0);
  const [domainCounts, setDomainCounts] = useState<Record<string, number>>({});
  const [catsByDomain, setCatsByDomain] = useState<Record<string, Record<string, number>>>({});
  const [selectedMap, setSelectedMap] = useState<Map<string, PromptCraftItem>>(new Map());
  const [insertLang, setInsertLang] = useState<'zh' | 'en'>('zh');

  useEscapeKey(open, onClose);

  useEffect(() => {
    if (open) {
      setDomain(defaultDomain);
      setCategory('');
      setPage(1);
    }
  }, [open, defaultDomain]);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    setLoading(true);
    fetchPromptCraftList({
      domain,
      category,
      module: onlyModule ? moduleFilter : undefined,
      q: keyword,
      page,
      page_size: 16,
    })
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
  }, [open, domain, category, keyword, onlyModule, moduleFilter, page]);

  const categories = useMemo(() => {
    if (domain === 'all') return [];
    return Object.entries(catsByDomain[domain] ?? {});
  }, [domain, catsByDomain]);

  if (!open) return null;

  const totalPages = Math.max(1, Math.ceil(total / 16));
  const selectedList = Array.from(selectedMap.values());

  const toggleSelect = (it: PromptCraftItem) => {
    setSelectedMap((prev) => {
      const next = new Map(prev);
      if (next.has(it.id)) next.delete(it.id);
      else next.set(it.id, it);
      return next;
    });
  };

  const handleBatchInsert = () => {
    if (selectedList.length === 0) return;
    const text = selectedList
      .map((it) => (insertLang === 'en' && it.prompt_en ? it.prompt_en : it.prompt_zh || it.prompt_en))
      .filter(Boolean)
      .join('\n');
    onInsert(text, selectedList);
    setSelectedMap(new Map());
    onClose();
  };

  return (
    <div className="fixed inset-0 z-[65] flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm" onClick={onClose}>
      <div className="flex max-h-[88vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="flex items-center gap-2">
            <Sparkles className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">{title}</h3>
            <span className="rounded-full bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
              {total} 条匹配
            </span>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-2.5 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-5 py-3">
          <div className="flex flex-wrap items-center gap-1.5">
            <button type="button" onClick={() => { setDomain('all'); setCategory(''); setPage(1); }} className={`rounded-lg px-2.5 py-1 text-xs font-medium ${domain === 'all' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'bg-[var(--bg-surface)] text-[var(--text-secondary)]'}`}>全部</button>
            {PROMPT_CRAFT_DOMAINS_ORDER.map((domId) => (
              <button
                key={domId}
                type="button"
                onClick={() => { setDomain(domId); setCategory(''); setPage(1); }}
                className={`inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium ${
                  domain === domId ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'bg-[var(--bg-surface)] text-[var(--text-secondary)]'
                }`}
              >
                <span>{PROMPT_CRAFT_DOMAIN_META[domId].shortLabel}</span>
                <span className="font-mono text-[10px] opacity-80">{domainCounts[domId] ?? 0}</span>
              </button>
            ))}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-[200px] flex-1">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
              <input
                type="text"
                value={keyword}
                onChange={(e) => { setKeyword(e.target.value); setPage(1); }}
                placeholder="检索喜怒哀乐、运镜动作、电影风格或指令关键词..."
                className="studio-input w-full rounded-lg py-1.5 pr-3 pl-8 text-xs"
              />
            </div>
            {moduleFilter && (
              <label className="flex cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px] text-[var(--text-secondary)]">
                <input type="checkbox" checked={onlyModule} onChange={(e) => { setOnlyModule(e.target.checked); setPage(1); }} className="accent-[var(--accent)]" />
                <span>仅看当前场景适配</span>
              </label>
            )}
          </div>

          {categories.length > 0 && (
            <div className="flex flex-wrap gap-1">
              <button type="button" onClick={() => { setCategory(''); setPage(1); }} className={`rounded-md px-2 py-0.5 text-[11px] ${!category ? 'bg-[var(--accent-soft)] font-semibold text-[var(--accent)]' : 'bg-[var(--bg-surface)] text-[var(--text-muted)]'}`}>全部分类</button>
              {categories.map(([cat, cnt]) => (
                <button key={cat} type="button" onClick={() => { setCategory(cat); setPage(1); }} className={`rounded-md px-2 py-0.5 text-[11px] ${category === cat ? 'bg-[var(--accent-soft)] font-semibold text-[var(--accent)]' : 'bg-[var(--bg-surface)] text-[var(--text-muted)]'}`}>
                  {cat} ({cnt})
                </button>
              ))}
            </div>
          )}
        </div>

        <div className="flex-1 space-y-2.5 overflow-y-auto p-4">
          {loading ? (
            <div className="py-12 text-center text-xs text-[var(--text-muted)]">正在检索技法库...</div>
          ) : items.length === 0 ? (
            <div className="py-12 text-center text-xs text-[var(--text-muted)]">未找到匹配条目，请放宽关键词或取消“仅看当前场景适配”。</div>
          ) : (
            items.map((it) => (
              <PromptCraftItemRow
                key={it.id}
                item={it}
                selected={selectedMap.has(it.id)}
                onToggleSelect={() => toggleSelect(it)}
                onQuickInsert={(txt, row) => { onInsert(txt, [row]); onClose(); }}
              />
            ))
          )}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-5 py-3 text-xs">
          <div className="flex items-center gap-2">
            <button type="button" disabled={page <= 1} onClick={() => setPage((p) => p - 1)} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1.5 disabled:opacity-40"><ChevronLeft className="h-3.5 w-3.5" /></button>
            <span className="font-mono text-[11px] text-[var(--text-secondary)]">{page} / {totalPages}</span>
            <button type="button" disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1.5 disabled:opacity-40"><ChevronRight className="h-3.5 w-3.5" /></button>
          </div>

          <div className="flex items-center gap-2">
            <select value={insertLang} onChange={(e) => setInsertLang(e.target.value as 'zh' | 'en')} className="studio-input rounded-lg px-2 py-1 text-[11px]">
              <option value="zh">组合优先中文</option>
              <option value="en">组合优先英文(EN)</option>
            </select>
            <button
              type="button"
              disabled={selectedList.length === 0}
              onClick={handleBatchInsert}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-40"
            >
              <Layers className="h-3.5 w-3.5" />
              <span>组合插入已选 ({selectedList.length})</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};
