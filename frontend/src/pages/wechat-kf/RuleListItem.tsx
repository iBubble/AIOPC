import React, { useState } from 'react';
import { Edit3, Trash2 } from 'lucide-react';
import { MATCH_MODE_META } from './constants';
import type { KfReplyRule } from './types';

interface RuleListItemProps {
  rule: KfReplyRule;
  deleting?: boolean;
  onToggle: (rule: KfReplyRule) => void;
  onEdit: (rule: KfReplyRule) => void;
  onDelete: (rule: KfReplyRule) => void;
}

/** 单条关键词话术规则展示行 */
export const RuleListItem: React.FC<RuleListItemProps> = ({ rule, deleting, onToggle, onEdit, onDelete }) => {
  const [confirming, setConfirming] = useState(false);

  return (
  <div className="flex flex-col gap-3 px-5 py-4 sm:flex-row sm:items-start sm:justify-between">
    <div className="min-w-0 flex-1 space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        <span className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-semibold text-[var(--accent)]">
          P{rule.priority}
        </span>
        <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">
          {MATCH_MODE_META[rule.match_mode]?.label ?? rule.match_mode}
        </span>
        <div className="flex flex-wrap gap-1">
          {rule.keywords.map((kw) => (
            <span key={kw} className="rounded bg-[var(--bg-input)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-primary)]">
              {kw}
            </span>
          ))}
        </div>
      </div>
      <p className="text-xs leading-relaxed text-[var(--text-secondary)]">{rule.reply_text}</p>
    </div>

    <div className="flex shrink-0 items-center gap-2">
      <button
        type="button"
        onClick={() => onToggle(rule)}
        className={`rounded-lg px-2.5 py-1 text-[11px] font-medium ${
          rule.enabled
            ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
            : 'bg-[var(--bg-elevated)] text-[var(--text-muted)]'
        }`}
      >
        {rule.enabled ? '已启用' : '已停用'}
      </button>
      <button
        type="button"
        onClick={() => onEdit(rule)}
        className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        aria-label="编辑规则"
      >
        <Edit3 className="h-3.5 w-3.5" />
      </button>
      {confirming ? (
        <div className="inline-flex items-center gap-1">
          <button
            type="button"
            disabled={deleting}
            onClick={(e) => {
              e.stopPropagation();
              setConfirming(false);
              onDelete(rule);
            }}
            className="rounded-lg bg-[var(--status-err)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)] disabled:opacity-45"
          >
            {deleting ? '删除中' : '确认删除'}
          </button>
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              setConfirming(false);
            }}
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--text-secondary)]"
          >
            取消
          </button>
        </div>
      ) : (
        <button
          type="button"
          disabled={deleting}
          onClick={(e) => {
            e.stopPropagation();
            setConfirming(true);
          }}
          className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--status-err)] hover:bg-[var(--status-err-soft)] disabled:opacity-45"
          aria-label="删除规则"
        >
          <Trash2 className="h-3.5 w-3.5" />
        </button>
      )}
    </div>
  </div>
  );
};
