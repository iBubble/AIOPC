import React from 'react';
import { useNavigate } from 'react-router-dom';
import { AlertCircle, ArrowUpRight, CheckCircle2, Loader2, Sparkles, Wrench } from 'lucide-react';
import { buildHandoffNavigationState, resolveHandoffRoute } from './handoffUtils';
import type { ChatHandoffCard, ChatToolCall } from './types';

const TOOL_LABELS: Record<string, string> = {
  search_assets: '检索工作空间素材库',
  list_assets: '检索工作空间素材库',
  search_characters: '查询角色资产库',
  query_characters: '查询角色资产库',
  search_director_strategies: '检索影视导演策略库',
  query_director_strategies: '检索影视导演策略库',
  query_tasks: '查询实时任务进度',
  get_task_progress: '查询实时任务进度',
  create_handoff: '生成工作台 Handoff 卡片',
  handoff_workbench: '生成工作台 Handoff 卡片',
};

export const ToolCallProgressList: React.FC<{ toolCalls?: ChatToolCall[] }> = ({ toolCalls }) => {
  if (!toolCalls || toolCalls.length === 0) return null;
  return (
    <div className="mb-2.5 space-y-1.5">
      {toolCalls.map((tc) => {
        const pct = Math.max(0, Math.min(100, tc.progress ?? (tc.status === 'completed' ? 100 : 45)));
        const title = tc.title || TOOL_LABELS[tc.tool_name] || tc.tool_name;
        return (
          <div
            key={tc.id}
            className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs"
          >
            <div className="flex items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-1.5">
                {tc.status === 'running' ? (
                  <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-[var(--accent)]" />
                ) : tc.status === 'completed' ? (
                  <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-[var(--status-ok)]" />
                ) : (
                  <AlertCircle className="h-3.5 w-3.5 shrink-0 text-[var(--status-err)]" />
                )}
                <Wrench className="h-3 w-3 shrink-0 text-[var(--text-muted)]" />
                <span className="truncate font-medium text-[var(--text-primary)]">{title}</span>
                <span className="hidden font-mono text-[10px] text-[var(--text-muted)] sm:inline">
                  {tc.tool_name}
                </span>
              </div>
              <span className="shrink-0 font-mono text-[10px] text-[var(--text-muted)]">
                {tc.status === 'running' ? `${pct}%` : tc.status === 'completed' ? '已完成' : '异常'}
              </span>
            </div>
            <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-[var(--bg-input)]">
              <div
                className={`h-full transition-[width] duration-300 ${
                  tc.status === 'failed'
                    ? 'bg-[var(--status-err)]'
                    : tc.status === 'completed'
                      ? 'bg-[var(--status-ok)]'
                      : 'animate-pulse bg-[var(--accent)]'
                }`}
                style={{ width: `${pct}%` }}
              />
            </div>
            {tc.summary && (
              <p className="mt-1 text-[11px] leading-relaxed text-[var(--text-secondary)]">{tc.summary}</p>
            )}
          </div>
        );
      })}
    </div>
  );
};

export const HandoffActionList: React.FC<{ cards?: ChatHandoffCard[] }> = ({ cards }) => {
  const navigate = useNavigate();
  if (!cards || cards.length === 0) return null;

  return (
    <div className="mt-2.5 grid grid-cols-1 gap-2.5 sm:grid-cols-2">
      {cards.map((card) => {
        const targetRoute = resolveHandoffRoute(card);
        const paramEntries = Object.entries(card.prefill_params || {}).slice(0, 4);
        return (
          <div
            key={card.id}
            className="flex flex-col justify-between rounded-xl border border-[var(--accent-border)] bg-[var(--bg-surface)] p-3.5 shadow-[var(--shadow-card)]"
          >
            <div>
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                  <Sparkles className="h-3 w-3" />
                  <span>{card.target_module}</span>
                </span>
                <span className="truncate font-mono text-[10px] text-[var(--text-muted)]">{targetRoute}</span>
              </div>
              <h4 className="mt-2 text-xs font-semibold text-[var(--text-primary)]">{card.title}</h4>
              {card.summary && (
                <p className="mt-1 line-clamp-2 text-[11px] leading-relaxed text-[var(--text-secondary)]">
                  {card.summary}
                </p>
              )}
              {paramEntries.length > 0 && (
                <div className="mt-2 flex flex-wrap gap-1">
                  {paramEntries.map(([k, v]) => (
                    <span
                      key={k}
                      className="max-w-[180px] truncate rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-muted)]"
                    >
                      {k}: {typeof v === 'string' ? v : JSON.stringify(v)}
                    </span>
                  ))}
                </div>
              )}
            </div>

            <button
              type="button"
              onClick={() => navigate(targetRoute, { state: buildHandoffNavigationState(card) })}
              className="mt-3 inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)]"
            >
              <span>{card.button_label || '一键跳转工作台'}</span>
              <ArrowUpRight className="h-3.5 w-3.5" />
            </button>
          </div>
        );
      })}
    </div>
  );
};
