import React, { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { BookmarkPlus, Check, ChevronDown, ChevronRight, Copy, ExternalLink, Loader2, Users } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import { saveCharacterBibleToLibrary } from './api';
import type { CharacterBibleItem } from './types';

interface CharacterBiblePanelProps {
  characters: CharacterBibleItem[];
  projectTitle?: string;
}

/**
 * 区块 2：角色圣经与正/侧/背三视图可折叠面板（支持提示词复制与一键入库 character-lib）
 */
export const CharacterBiblePanel: React.FC<CharacterBiblePanelProps> = ({
  characters,
  projectTitle = '短剧角色圣经',
}) => {
  const navigate = useNavigate();
  const [expandedIds, setExpandedIds] = useState<Record<string, boolean>>(() =>
    characters[0] ? { [characters[0].id]: true } : {},
  );
  const [copiedKey, setCopiedKey] = useState<string>('');
  const [savingId, setSavingId] = useState<string | null>(null);
  const [savedIds, setSavedIds] = useState<Record<string, string>>({});
  const [saveNotice, setSaveNotice] = useState<{ ok: boolean; text: string } | null>(null);

  const handleSaveOne = async (ch: CharacterBibleItem) => {
    setSavingId(ch.id);
    setSaveNotice(null);
    try {
      const created = await saveCharacterBibleToLibrary(ch, projectTitle);
      setSavedIds((prev) => ({ ...prev, [ch.id]: created.id || 'saved' }));
      setSaveNotice({ ok: true, text: `角色「${ch.name}」三视图圣经已入库 character-lib（可在 @角色 中直接引用）` });
    } catch (err) {
      setSaveNotice({ ok: false, text: err instanceof Error ? err.message : '入库角色资源库失败' });
    } finally {
      setSavingId(null);
    }
  };

  const handleSaveAll = async () => {
    for (const ch of characters) {
      if (!savedIds[ch.id]) {
        await handleSaveOne(ch);
      }
    }
  };

  const toggleExpand = (id: string) => {
    setExpandedIds((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const copyPrompt = async (key: string, text: string) => {
    if (await copyTextToClipboard(text)) {
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey((cur) => (cur === key ? '' : cur)), 1800);
    }
  };

  return (
    <section className="studio-card rounded-2xl p-5 space-y-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Users className="h-4 w-4 text-[var(--avatar-accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">
            二、角色圣经与正/侧/背三视图提示词（{characters.length} 位）
          </h3>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {characters.length > 0 && (
            <button
              type="button"
              disabled={savingId !== null}
              onClick={() => void handleSaveAll()}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)] hover:opacity-90 disabled:opacity-50"
            >
              <BookmarkPlus className="h-3.5 w-3.5" />
              <span>全部三视图入库角色库</span>
            </button>
          )}
          <button
            type="button"
            onClick={() => navigate('/character-lib?tab=portrait')}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <span>角色库</span>
            <ExternalLink className="h-3 w-3" />
          </button>
        </div>
      </div>

      {saveNotice && (
        <div
          className={`flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3 py-2 text-xs ${
            saveNotice.ok
              ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
              : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
          }`}
        >
          <span>{saveNotice.text}</span>
          {saveNotice.ok && (
            <button
              type="button"
              onClick={() => navigate('/character-lib?tab=portrait')}
              className="underline font-medium"
            >
              前往角色资源库查看 →
            </button>
          )}
        </div>
      )}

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
              <div className="flex w-full items-center justify-between gap-2 px-4 py-3 hover:bg-[var(--bg-hover)]">
                <button
                  type="button"
                  onClick={() => toggleExpand(ch.id)}
                  className="flex min-w-0 flex-1 items-center gap-2.5 text-left"
                >
                  {isOpen ? (
                    <ChevronDown className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                  ) : (
                    <ChevronRight className="h-4 w-4 shrink-0 text-[var(--text-muted)]" />
                  )}
                  <span className="truncate text-sm font-semibold text-[var(--text-primary)]">{ch.name}</span>
                  <span className="rounded-md bg-[var(--avatar-surface)] px-2 py-0.5 text-[11px] font-medium text-[var(--avatar-accent)]">
                    {ch.role}
                  </span>
                </button>
                <div className="flex shrink-0 items-center gap-2">
                  <button
                    type="button"
                    disabled={savingId === ch.id}
                    onClick={() => void handleSaveOne(ch)}
                    className={`inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] font-medium transition-colors ${
                      savedIds[ch.id]
                        ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                        : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] hover:opacity-90'
                    }`}
                  >
                    {savingId === ch.id ? (
                      <Loader2 className="h-3 w-3 animate-spin" />
                    ) : savedIds[ch.id] ? (
                      <Check className="h-3 w-3" />
                    ) : (
                      <BookmarkPlus className="h-3 w-3" />
                    )}
                    <span>{savedIds[ch.id] ? '已入库 character-lib' : '三视图一键入库'}</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => toggleExpand(ch.id)}
                    className="text-[11px] text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                  >
                    {isOpen ? '收起' : '展开'}
                  </button>
                </div>
              </div>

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
