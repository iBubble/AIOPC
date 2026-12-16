import React, { useState } from 'react';
import { Check, ChevronDown, ChevronRight, Copy, Users } from 'lucide-react';
import type { CharacterBibleItem } from './types';

interface CharacterBiblePanelProps {
  characters: CharacterBibleItem[];
}

/**
 * 区块 2：角色圣经与正/侧/背三视图可折叠面板（每张视角提示词卡带一键复制）
 */
export const CharacterBiblePanel: React.FC<CharacterBiblePanelProps> = ({ characters }) => {
  const [expandedIds, setExpandedIds] = useState<Record<string, boolean>>(() =>
    characters[0] ? { [characters[0].id]: true } : {},
  );
  const [copiedKey, setCopiedKey] = useState<string>('');

  const toggleExpand = (id: string) => {
    setExpandedIds((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const copyPrompt = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      // 忽略剪贴板权限异常
    }
    setCopiedKey(key);
    window.setTimeout(() => setCopiedKey((cur) => (cur === key ? '' : cur)), 1800);
  };

  return (
    <section className="studio-card rounded-2xl p-5 space-y-3.5">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <Users className="h-4 w-4 text-[var(--avatar-accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">
            二、角色圣经与正/侧/背三视图提示词（{characters.length} 位）
          </h3>
        </div>
        <span className="font-mono text-[11px] text-[var(--text-muted)]">CHARACTER BIBLE</span>
      </div>

      <div className="space-y-3">
        {characters.map((ch, idx) => {
          const isOpen = expandedIds[ch.id] ?? idx === 0;
          const views = [
            { id: 'front', badge: '正面视图 · FRONT', prompt: ch.front_prompt },
            { id: 'side', badge: '侧面视图 · SIDE', prompt: ch.side_prompt },
            { id: 'back', badge: '背面视图 · BACK', prompt: ch.back_prompt },
          ];

          return (
            <div
              key={ch.id}
              className="overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]"
            >
              <button
                type="button"
                onClick={() => toggleExpand(ch.id)}
                className="flex w-full items-center justify-between gap-2 px-4 py-3 text-left transition-colors hover:bg-[var(--bg-hover)]"
              >
                <div className="flex items-center gap-2.5 min-w-0">
                  {isOpen ? (
                    <ChevronDown className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                  ) : (
                    <ChevronRight className="h-4 w-4 shrink-0 text-[var(--text-muted)]" />
                  )}
                  <span className="truncate text-sm font-semibold text-[var(--text-primary)]">{ch.name}</span>
                  <span className="rounded-md bg-[var(--avatar-surface)] px-2 py-0.5 text-[11px] font-medium text-[var(--avatar-accent)]">
                    {ch.role}
                  </span>
                </div>
                <span className="shrink-0 text-[11px] text-[var(--text-muted)]">
                  {isOpen ? '收起三视图' : '展开三视图'}
                </span>
              </button>

              {isOpen && (
                <div className="border-t border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 space-y-3.5">
                  <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                    <div className="rounded-xl bg-[var(--bg-input)] p-3 text-xs">
                      <div className="mb-1 text-[11px] font-semibold text-[var(--text-muted)]">外貌与气质特征</div>
                      <p className="leading-relaxed text-[var(--text-primary)]">{ch.appearance}</p>
                    </div>
                    <div className="rounded-xl bg-[var(--bg-input)] p-3 text-xs">
                      <div className="mb-1 text-[11px] font-semibold text-[var(--text-muted)]">服装造型与核心道具</div>
                      <p className="leading-relaxed text-[var(--text-primary)]">{ch.costume_props}</p>
                    </div>
                  </div>

                  {/* 正 / 侧 / 背 三视图提示词卡片 */}
                  <div className="grid grid-cols-1 gap-3 lg:grid-cols-3">
                    {views.map((v) => {
                      const cKey = `${ch.id}-${v.id}`;
                      const copied = copiedKey === cKey;
                      return (
                        <div
                          key={v.id}
                          className="flex flex-col justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3"
                        >
                          <div>
                            <div className="mb-2 flex items-center justify-between gap-2">
                              <span className="font-mono text-[10px] font-semibold tracking-wide text-[var(--accent)]">
                                {v.badge}
                              </span>
                              <button
                                type="button"
                                onClick={() => void copyPrompt(cKey, v.prompt)}
                                className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
                              >
                                {copied ? (
                                  <>
                                    <Check className="h-3 w-3 text-[var(--status-ok)]" />
                                    <span className="text-[var(--status-ok)]">已复制</span>
                                  </>
                                ) : (
                                  <>
                                    <Copy className="h-3 w-3" />
                                    <span>复制</span>
                                  </>
                                )}
                              </button>
                            </div>
                            <p className="font-mono text-[11px] leading-relaxed text-[var(--text-secondary)] break-words">
                              {v.prompt}
                            </p>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>
          );
        })}
      </div>
    </section>
  );
};
