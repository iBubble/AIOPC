import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { CornerDownLeft, Search, X } from 'lucide-react';
import { ALL_MODULES, getGroupById, type ModuleMeta } from '@/routes/modules';
import { getModuleIcon } from '@/routes/icons';

interface CommandPaletteProps {
  open: boolean;
  onClose: () => void;
}

/**
 * 全局 ⌘K / Ctrl+K 快速命令跳转面板
 * 支持按序号、中文名、英文眉标、分组名、子 Tab 模糊检索全部 21 模块与键盘上下导航
 */
export const CommandPalette: React.FC<CommandPaletteProps> = ({ open, onClose }) => {
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const filtered = useMemo<ModuleMeta[]>(() => {
    const q = query.trim().toLowerCase();
    if (!q) return ALL_MODULES;
    const scored: { mod: ModuleMeta; score: number }[] = [];
    for (const mod of ALL_MODULES) {
      const code = mod.code.toLowerCase();
      const name = mod.name.toLowerCase();
      const slug = mod.slug.toLowerCase();
      const eyebrow = mod.eyebrow.toLowerCase();
      const groupName = (getGroupById(mod.group)?.label ?? '').toLowerCase();
      const desc = mod.description.toLowerCase();
      const tabText = mod.tabs.map((t) => `${t.label} ${t.description}`).join(' ').toLowerCase();

      let score = 0;
      if (code === q) score = 100;
      else if (code.startsWith(q)) score = 85;
      else if (name.startsWith(q)) score = 75;
      else if (name.includes(q)) score = 60;
      else if (slug.includes(q)) score = 45;
      else if (groupName.includes(q) || eyebrow.includes(q)) score = 30;
      else if (tabText.includes(q) || desc.includes(q)) score = 15;

      if (score > 0) scored.push({ mod, score });
    }
    scored.sort((a, b) => b.score - a.score);
    return scored.map((s) => s.mod);
  }, [query]);

  useEffect(() => {
    if (open) {
      setQuery('');
      setActiveIndex(0);
      window.setTimeout(() => inputRef.current?.focus(), 10);
    }
  }, [open]);

  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  if (!open) return null;

  const selectModule = (mod: ModuleMeta) => {
    onClose();
    navigate(mod.path);
  };

  const handleKeyDown = (ev: React.KeyboardEvent<HTMLInputElement>) => {
    if (ev.key === 'Escape') {
      ev.preventDefault();
      onClose();
    } else if (ev.key === 'ArrowDown') {
      ev.preventDefault();
      setActiveIndex((idx) => (filtered.length ? (idx + 1) % filtered.length : 0));
    } else if (ev.key === 'ArrowUp') {
      ev.preventDefault();
      setActiveIndex((idx) => (filtered.length ? (idx - 1 + filtered.length) % filtered.length : 0));
    } else if (ev.key === 'Enter' && filtered[activeIndex]) {
      ev.preventDefault();
      selectModule(filtered[activeIndex]);
    }
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="快速跳转工作台模块"
      className="fixed inset-0 z-50 flex items-start justify-center bg-[var(--bg-overlay)] px-4 pt-[12vh] backdrop-blur-[2px]"
      onMouseDown={(ev) => {
        if (ev.target === ev.currentTarget) onClose();
      }}
    >
      <div className="w-full max-w-xl overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]">
        {/* 搜索栏 */}
        <div className="flex items-center gap-3 border-b border-[var(--border-subtle)] px-4 py-3">
          <Search className="h-4 w-4 shrink-0 text-[var(--text-muted)]" />
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder="搜索全部 21 个模块、编号（如 08）或子功能（如 玻璃星轨 / 剪映）..."
            className="flex-1 bg-transparent text-sm text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:outline-none"
          />
          <button
            type="button"
            onClick={onClose}
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* 匹配列表 */}
        <div className="max-h-[380px] overflow-y-auto p-2">
          {filtered.length === 0 ? (
            <div className="py-10 text-center text-sm text-[var(--text-muted)]">
              未找到匹配「{query}」的工作台模块
            </div>
          ) : (
            <ul className="space-y-1">
              {filtered.map((mod, idx) => {
                const Icon = getModuleIcon(mod.icon);
                const group = getGroupById(mod.group);
                const isSelected = idx === activeIndex;
                return (
                  <li key={mod.slug}>
                    <button
                      type="button"
                      onMouseEnter={() => setActiveIndex(idx)}
                      onClick={() => selectModule(mod)}
                      className={`flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left transition-colors ${
                        isSelected
                          ? 'bg-[var(--accent-soft)] text-[var(--text-primary)]'
                          : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]'
                      }`}
                    >
                      <div
                        className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border ${
                          mod.accentVariant === 'avatar'
                            ? 'border-[var(--avatar-border)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                            : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--accent)]'
                        }`}
                      >
                        <Icon className="h-4 w-4" />
                      </div>
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <span className="font-mono text-[11px] text-[var(--text-muted)]">{mod.code}</span>
                          <span className="truncate text-sm font-medium text-[var(--text-primary)]">{mod.name}</span>
                          {group && (
                            <span className="rounded-md bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)]">
                              {group.label}
                            </span>
                          )}
                        </div>
                        <div className="truncate text-xs text-[var(--text-muted)]">{mod.description}</div>
                      </div>
                      {isSelected && <CornerDownLeft className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />}
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>

        {/* 键盘快捷键指引 */}
        <div className="flex items-center justify-between border-t border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 text-[11px] text-[var(--text-muted)]">
          <span>↑↓ 选择模块 · Enter 跳转 · Esc 关闭</span>
          <span className="font-mono">{filtered.length} / {ALL_MODULES.length} 模块</span>
        </div>
      </div>
    </div>
  );
};
