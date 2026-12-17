import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Clapperboard, Search, Send, Sparkles } from 'lucide-react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import type { DirectorScript } from './types';

interface TemplatesTabProps {
  onLoadToDesk: (script: DirectorScript) => void;
  onSendToConsole: (script: DirectorScript) => void;
}

export const TemplatesTab: React.FC<TemplatesTabProps> = ({ onLoadToDesk, onSendToConsole }) => {
  const [templates, setTemplates] = useState<DirectorScript[]>([]);
  const [loading, setLoading] = useState(true);
  const [category, setCategory] = useState('全部');
  const [ratio, setRatio] = useState<'ALL' | '9:16' | '16:9'>('ALL');
  const [query, setQuery] = useState('');

  const loadTemplates = useCallback(() => {
    setLoading(true);
    api
      .get<DirectorScript[] | { items?: DirectorScript[]; scripts?: DirectorScript[] }>('/api/v1/director/templates')
      .then((res) => {
        const list = Array.isArray(res) ? res : res?.items ?? res?.scripts ?? [];
        setTemplates(list);
      })
      .catch(() => setTemplates([]))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    loadTemplates();
  }, [loadTemplates]);

  useAuthRefresh(loadTemplates);

  const categories = useMemo(() => {
    const set = new Set<string>(['全部']);
    templates.forEach((t) => {
      if (t.category) set.add(t.category);
    });
    return Array.from(set);
  }, [templates]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return templates.filter((t) => {
      if (category !== '全部' && t.category !== category) return false;
      if (ratio !== 'ALL' && t.aspect_ratio !== ratio) return false;
      if (!q) return true;
      return `${t.title} ${t.category ?? ''} ${t.hook_strategy ?? ''} ${t.h3_mode}`.toLowerCase().includes(q);
    });
  }, [templates, category, ratio, query]);

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center gap-1.5">
          {categories.map((cat) => (
            <button
              key={cat}
              type="button"
              onClick={() => setCategory(cat)}
              className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                category === cat
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {cat}
            </button>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5">
            {(['ALL', '9:16', '16:9'] as const).map((r) => (
              <button
                key={r}
                type="button"
                onClick={() => setRatio(r)}
                className={`rounded-md px-2.5 py-1 font-mono text-[11px] font-medium ${
                  ratio === r ? 'bg-[var(--bg-surface)] text-[var(--accent)] shadow-sm' : 'text-[var(--text-muted)]'
                }`}
              >
                {r === 'ALL' ? '全部画幅' : r}
              </button>
            ))}
          </div>
          <div className="relative w-52">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="搜索模板标题或钩子..."
              className="studio-input w-full rounded-lg py-1.5 pl-8 pr-3 text-xs"
            />
          </div>
        </div>
      </div>

      {loading ? (
        <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
          正在加载模板提示词库...
        </div>
      ) : filtered.length === 0 ? (
        <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
          暂无匹配的模板提示词（请确认后端服务已启动或调整筛选条件）
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {filtered.map((tpl) => {
            const total = tpl.total_duration_sec ?? tpl.duration_s ?? 0;
            return (
              <div key={tpl.id} className="studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors hover:border-[var(--accent-border)]">
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                      {tpl.category || '影视模板'}
                    </span>
                    <span className="font-mono text-[11px] text-[var(--text-muted)]">
                      {total}s · {tpl.aspect_ratio} · {tpl.h3_mode}
                    </span>
                  </div>
                  <h3 className="mt-2.5 text-sm font-semibold text-[var(--text-primary)]">{tpl.title}</h3>
                  {tpl.hook_strategy && (
                    <p className="mt-1.5 line-clamp-3 text-xs leading-relaxed text-[var(--text-secondary)]">
                      {tpl.hook_strategy}
                    </p>
                  )}
                  <div className="mt-3 flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
                    <Clapperboard className="h-3.5 w-3.5 text-[var(--accent)]" />
                    <span>共 {tpl.segments?.length ?? 0} 个标准分镜（每段 ≤10s）</span>
                  </div>
                </div>

                <div className="mt-4 flex items-center gap-2 border-t border-[var(--border-subtle)] pt-3">
                  <button
                    type="button"
                    onClick={() => onLoadToDesk(tpl)}
                    className="flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)]"
                  >
                    <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" />
                    <span>查看全部分镜</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => onSendToConsole(tpl)}
                    className="flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                  >
                    <Send className="h-3.5 w-3.5" />
                    <span>送入导演台</span>
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
