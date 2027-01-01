import React from 'react';
import { Radio, RefreshCw, Search } from 'lucide-react';
import type { KfConversation } from './types';
import { formatShortTime } from './demoData';

export type ConversationFilter = 'all' | 'unread' | 'human';

interface ConversationListPaneProps {
  conversations: KfConversation[];
  selectedId: string;
  filter: ConversationFilter;
  search: string;
  loading: boolean;
  sseConnected: boolean;
  onFilterChange: (next: ConversationFilter) => void;
  onSearchChange: (val: string) => void;
  onSelect: (id: string) => void;
  onRefresh: () => void;
}

const FILTER_OPTIONS: { id: ConversationFilter; label: string }[] = [
  { id: 'all', label: '全部' },
  { id: 'unread', label: '未读' },
  { id: 'human', label: '人工中' },
];

/** 会话工作台左侧列表面板 */
export const ConversationListPane: React.FC<ConversationListPaneProps> = ({
  conversations, selectedId, filter, search, loading, sseConnected,
  onFilterChange, onSearchChange, onSelect, onRefresh,
}) => (
  <aside className="studio-card flex h-[460px] flex-col overflow-hidden rounded-2xl lg:h-full">
    <div className="space-y-3 border-b border-[var(--border-subtle)] p-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">客户会话</h2>
          <span
            className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium ${
              sseConnected
                ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                : 'bg-[var(--bg-elevated)] text-[var(--text-muted)]'
            }`}
          >
            <Radio className="h-2.5 w-2.5" />
            <span>{sseConnected ? 'SSE 实时中' : 'SSE 待联机'}</span>
          </span>
        </div>
        <button
          type="button"
          onClick={onRefresh}
          disabled={loading}
          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50"
        >
          <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />
          <span>刷新</span>
        </button>
      </div>

      <div className="relative">
        <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
        <input
          type="text"
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder="搜索客户名称 / External ID..."
          className="studio-input w-full rounded-lg py-1.5 pl-8 pr-3 text-xs"
        />
      </div>

      <div className="flex items-center gap-1.5">
        {FILTER_OPTIONS.map((opt) => (
          <button
            key={opt.id}
            type="button"
            onClick={() => onFilterChange(opt.id)}
            className={`flex-1 rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors ${
              filter === opt.id
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
            }`}
          >
            {opt.label}
          </button>
        ))}
      </div>
    </div>

    <div className="flex-1 divide-y divide-[var(--border-subtle)] overflow-y-auto overscroll-y-contain">
      {conversations.length === 0 ? (
        <div className="flex h-full items-center justify-center p-6 text-center text-xs text-[var(--text-muted)]">
          暂无符合筛选条件的客户会话
        </div>
      ) : (
        conversations.map((conv) => {
          const isHuman = conv.status === 'human';
          return (
            <button
              key={conv.id}
              type="button"
              onClick={() => onSelect(conv.id)}
              className={`w-full px-4 py-3 text-left transition-colors ${
                conv.id === selectedId ? 'bg-[var(--accent-soft)]' : 'hover:bg-[var(--bg-hover)]'
              }`}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-xs font-semibold text-[var(--text-primary)]">
                  {conv.customer_name || conv.external_user_id}
                </span>
                <span className="shrink-0 font-mono text-[10px] text-[var(--text-muted)]">
                  {formatShortTime(conv.last_message_at)}
                </span>
              </div>
              <div className="mt-1 flex items-center justify-between gap-2">
                <p className="truncate text-xs text-[var(--text-secondary)]">{conv.last_message_preview || '暂无消息'}</p>
                <div className="flex shrink-0 items-center gap-1.5">
                  <span className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${isHuman ? 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' : 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'}`}>
                    {isHuman ? '人工中' : 'AI托管'}
                  </span>
                  {conv.unread_count > 0 && (
                    <span className="inline-flex h-4 min-w-[16px] items-center justify-center rounded-full bg-[var(--accent)] px-1 text-[10px] font-semibold text-[var(--accent-fg)]">
                      {conv.unread_count}
                    </span>
                  )}
                </div>
              </div>
            </button>
          );
        })
      )}
    </div>
  </aside>
);
