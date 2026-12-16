import React, { useMemo, useState } from 'react';
import { Download, MessageSquare, Plus, Radio, Search, Sparkles, Trash2 } from 'lucide-react';
import type { ChatSession } from './types';

interface SessionSidebarProps {
  sessions: ChatSession[];
  activeId: string | null;
  loading: boolean;
  onSelect: (session: ChatSession) => void;
  onCreate: () => void;
  onDelete: (session: ChatSession) => void;
  onExport: (session: ChatSession) => void;
}

export const SessionSidebar: React.FC<SessionSidebarProps> = ({
  sessions,
  activeId,
  loading,
  onSelect,
  onCreate,
  onDelete,
  onExport,
}) => {
  const [query, setQuery] = useState('');

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return sessions;
    return sessions.filter((s) => `${s.title} ${s.model_id} ${s.preset_mode}`.toLowerCase().includes(q));
  }, [sessions, query]);

  return (
    <aside className="studio-card flex h-full w-full flex-col rounded-2xl lg:w-[272px] lg:shrink-0">
      <div className="border-b border-[var(--border-subtle)] p-3.5">
        <button
          type="button"
          onClick={onCreate}
          className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-3.5 py-2.5 text-xs font-semibold text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)]"
        >
          <Plus className="h-4 w-4" />
          <span>新建多模态对话</span>
        </button>

        <div className="relative mt-3">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="检索历史会话..."
            className="studio-input w-full rounded-lg py-1.5 pl-8 pr-3 text-xs placeholder:text-[var(--text-muted)]"
          />
        </div>
      </div>

      <div className="flex-1 space-y-1 overflow-y-auto p-2">
        {loading && sessions.length === 0 ? (
          <div className="px-3 py-8 text-center text-xs text-[var(--text-muted)]">正在加载会话...</div>
        ) : filtered.length === 0 ? (
          <div className="px-3 py-10 text-center">
            <MessageSquare className="mx-auto h-6 w-6 text-[var(--text-muted)] opacity-60" />
            <p className="mt-2 text-xs text-[var(--text-muted)]">暂无匹配会话</p>
            <p className="mt-1 text-[11px] text-[var(--text-muted)]">点击上方按钮开启新对话</p>
          </div>
        ) : (
          filtered.map((sess) => {
            const active = sess.id === activeId;
            return (
              <div
                key={sess.id}
                onClick={() => onSelect(sess)}
                className={`group flex cursor-pointer items-center gap-2.5 rounded-xl border px-2.5 py-2 transition-all ${
                  active
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                    : 'border-transparent hover:bg-[var(--bg-hover)]'
                }`}
              >
                <div
                  className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg ${
                    sess.agent_view === 'openclaw'
                      ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                      : 'bg-[var(--bg-elevated)] text-[var(--accent)]'
                  }`}
                >
                  {sess.agent_view === 'openclaw' ? (
                    <Radio className="h-3.5 w-3.5" />
                  ) : (
                    <Sparkles className="h-3.5 w-3.5" />
                  )}
                </div>

                <div className="min-w-0 flex-1">
                  <div className="truncate text-xs font-medium text-[var(--text-primary)]">
                    {sess.title || '未命名会话'}
                  </div>
                  <div className="mt-0.5 flex items-center gap-1.5 text-[10px] text-[var(--text-muted)]">
                    <span>{sess.agent_view === 'openclaw' ? 'OpenClaw' : '超级智能体'}</span>
                    <span>·</span>
                    <span className="truncate font-mono">{sess.model_id}</span>
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-0.5 opacity-0 transition-opacity group-hover:opacity-100">
                  <button
                    type="button"
                    title="导出 Markdown"
                    onClick={(ev) => {
                      ev.stopPropagation();
                      onExport(sess);
                    }}
                    className="rounded-md p-1 text-[var(--text-muted)] hover:bg-[var(--bg-surface)] hover:text-[var(--text-primary)]"
                  >
                    <Download className="h-3.5 w-3.5" />
                  </button>
                  <button
                    type="button"
                    title="删除会话"
                    onClick={(ev) => {
                      ev.stopPropagation();
                      onDelete(sess);
                    }}
                    className="rounded-md p-1 text-[var(--text-muted)] hover:bg-[var(--status-err-soft)] hover:text-[var(--status-err)]"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            );
          })
        )}
      </div>

      <div className="border-t border-[var(--border-subtle)] px-3.5 py-2.5 text-[11px] text-[var(--text-muted)]">
        共 <span className="font-mono font-semibold text-[var(--text-primary)]">{sessions.length}</span> 个会话 ·
        支持导出 .md
      </div>
    </aside>
  );
};
