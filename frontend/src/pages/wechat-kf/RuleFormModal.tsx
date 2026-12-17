import React, { useEffect, useState } from 'react';
import { Plus, Save, X } from 'lucide-react';
import { MATCH_MODE_META } from './constants';
import type { KfMatchMode, KfReplyRule } from './types';

interface RuleFormModalProps {
  initial?: KfReplyRule | null;
  saving: boolean;
  onCancel: () => void;
  onSubmit: (payload: Omit<KfReplyRule, 'id' | 'updated_at'>) => void;
}

const MATCH_MODES: KfMatchMode[] = ['any', 'all', 'exact', 'prefix'];

/** 关键词基础话术新增/编辑面板 */
export const RuleFormModal: React.FC<RuleFormModalProps> = ({ initial, saving, onCancel, onSubmit }) => {
  const [priority, setPriority] = useState(initial?.priority ?? 10);
  const [matchMode, setMatchMode] = useState<KfMatchMode>(initial?.match_mode ?? 'any');
  const [keywords, setKeywords] = useState<string[]>(initial?.keywords ?? []);
  const [kwInput, setKwInput] = useState('');
  const [replyText, setReplyText] = useState(initial?.reply_text ?? '');
  const [enabled, setEnabled] = useState(initial?.enabled ?? true);
  const [errorText, setErrorText] = useState('');

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onCancel();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onCancel]);

  const addKeyword = () => {
    const parts = kwInput.split(/[,，\s]+/).map((s) => s.trim()).filter(Boolean);
    if (parts.length === 0) return;
    setKeywords((prev) => Array.from(new Set([...prev, ...parts])));
    setKwInput('');
    setErrorText('');
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const pending = kwInput.trim();
    const finalKeywords = pending ? Array.from(new Set([...keywords, pending])) : keywords;
    if (finalKeywords.length === 0) { setErrorText('请至少添加 1 个触发关键词'); return; }
    if (!replyText.trim()) { setErrorText('请填写命中后的回复文案'); return; }
    onSubmit({
      priority: Math.max(0, Math.min(9999, Number.isNaN(priority) ? 10 : priority)),
      match_mode: matchMode,
      keywords: finalKeywords,
      reply_text: replyText.trim(),
      enabled,
    });
  };

  return (
    <div
      onClick={onCancel}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-[2px]"
    >
      <form
        onSubmit={handleSubmit}
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-lg space-y-4 rounded-2xl p-5"
        style={{ boxShadow: 'var(--shadow-popover)' }}
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] pb-3">
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">{initial ? '编辑关键词话术规则' : '新增关键词话术规则'}</h3>
          <button type="button" onClick={onCancel} className="rounded p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]"><X className="h-4 w-4" /></button>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">优先级（数值越小越优先）</label>
            <input type="number" min={0} max={9999} value={priority} onChange={(e) => setPriority(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">匹配模式</label>
            <select value={matchMode} onChange={(e) => setMatchMode(e.target.value as KfMatchMode)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
              {MATCH_MODES.map((m) => <option key={m} value={m}>{MATCH_MODE_META[m].label}（{m}）</option>)}
            </select>
          </div>
        </div>
        <p className="text-[11px] text-[var(--text-muted)]">{MATCH_MODE_META[matchMode].hint}</p>

        <div>
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">触发关键词标签</label>
          <div className="mb-2 flex flex-wrap gap-1.5">
            {keywords.map((kw) => (
              <span key={kw} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-xs text-[var(--accent)]">
                <span>{kw}</span>
                <button type="button" onClick={() => setKeywords((prev) => prev.filter((k) => k !== kw))}><X className="h-3 w-3" /></button>
              </span>
            ))}
          </div>
          <div className="flex gap-2">
            <input type="text" value={kwInput} onChange={(e) => setKwInput(e.target.value)} onKeyDown={(e) => e.key === 'Enter' && (e.preventDefault(), addKeyword())} placeholder="输入关键词按回车添加（支持逗号分隔）" className="studio-input flex-1 rounded-xl px-3 py-1.5 text-xs" />
            <button type="button" onClick={addKeyword} className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--text-primary)]"><Plus className="h-3.5 w-3.5" />添加</button>
          </div>
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">命中回复文案</label>
          <textarea rows={4} value={replyText} onChange={(e) => { setReplyText(e.target.value); setErrorText(''); }} placeholder="请输入命中该规则后立即下发给客户的标准回复文案..." className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed" />
        </div>

        <label className="flex items-center gap-2 text-xs text-[var(--text-secondary)]">
          <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="accent-[var(--accent)]" />
          <span>保存后立即启用此规则</span>
        </label>
        {errorText && <p className="text-xs text-[var(--status-err)]">{errorText}</p>}

        <div className="flex justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button type="button" onClick={onCancel} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            <Save className="h-3.5 w-3.5" /><span>{saving ? '保存中...' : '保存规则'}</span>
          </button>
        </div>
      </form>
    </div>
  );
};
