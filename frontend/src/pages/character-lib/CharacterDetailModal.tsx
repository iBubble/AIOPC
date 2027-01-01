import React, { useEffect, useState } from 'react';
import { AtSign, Check, ChevronLeft, ChevronRight, Clapperboard, Copy, Image as ImageIcon, Sparkles, X } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { CharacterItem } from './types';

interface CharacterDetailModalProps {
  item: CharacterItem | null;
  items?: CharacterItem[];
  onSelectItem?: (item: CharacterItem) => void;
  onClose: () => void;
  onUseInImageGen: (item: CharacterItem, activeAngle?: string, activeImageUrl?: string) => void;
  onUseInVideoGen?: (item: CharacterItem, activeAngle?: string, activeImageUrl?: string) => void;
}

/** 角色资产（姿态/服饰/人像）详情预览弹窗（支持 5 视角切换、上下张与左右方向键切换） */
export const CharacterDetailModal: React.FC<CharacterDetailModalProps> = ({
  item,
  items = [],
  onSelectItem,
  onClose,
  onUseInImageGen,
  onUseInVideoGen,
}) => {
  const [copiedField, setCopiedField] = useState<'token' | 'prompt' | null>(null);
  const [selectedAngle, setSelectedAngle] = useState<string>('');
  const currentIndex = item ? items.findIndex((x) => x.id === item.id) : -1;
  const canNavigate = Boolean(onSelectItem) && items.length > 1 && currentIndex >= 0;

  useEffect(() => {
    setSelectedAngle(item?.variants?.[0]?.angle || '');
  }, [item?.id]);

  useEscapeKey(Boolean(item), onClose);

  useEffect(() => {
    if (!item || !canNavigate || !onSelectItem) return;
    const onKeyDown = (ev: KeyboardEvent) => {
      const tag = (ev.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (ev.key === 'ArrowLeft') {
        ev.preventDefault();
        onSelectItem(items[(currentIndex - 1 + items.length) % items.length]);
      } else if (ev.key === 'ArrowRight') {
        ev.preventDefault();
        onSelectItem(items[(currentIndex + 1) % items.length]);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [item, canNavigate, onSelectItem, items, currentIndex]);

  if (!item) return null;

  const activeVariant = item.variants?.find((v) => v.angle === selectedAngle) || item.variants?.[0];
  const displayUrl = activeVariant?.imageUrl || item.imageUrl;
  const activeAngleLabel = activeVariant?.label || item.view_angle;
  const mentionToken = `@[character:${item.id}|${item.name}]`;

  const copyText = async (text: string, field: 'token' | 'prompt') => {
    if (await copyTextToClipboard(text)) {
      setCopiedField(field);
      window.setTimeout(() => setCopiedField(null), 1600);
    } else {
      setCopiedField(null);
    }
  };

  const metaRows: [string, string | undefined][] = [
    ['编码 / ID', item.code || item.id],
    ['拍摄视角', activeAngleLabel],
    ['业务品类', item.category],
    ['部位/分组', item.group],
    ['主色调色系', item.color_tone],
    ['风格分区', item.region || item.section],
    ['发型特征', item.hairstyle],
    ['性别', item.gender],
  ];

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        className="studio-card grid max-h-[90vh] w-full max-w-3xl grid-cols-1 overflow-hidden rounded-2xl md:grid-cols-12"
        style={{ boxShadow: 'var(--shadow-popover)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="relative flex items-center justify-center bg-[var(--bg-input)] p-4 md:col-span-5">
          {canNavigate && (
            <span className="absolute left-3 top-3 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--text-primary)]">
              {currentIndex + 1} / {items.length}
            </span>
          )}
          {canNavigate && onSelectItem && (
            <button
              type="button"
              onClick={() => onSelectItem(items[(currentIndex - 1 + items.length) % items.length])}
              aria-label="上一张"
              title="上一张 (←)"
              className="absolute left-2.5 top-1/2 z-10 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-card)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <ChevronLeft className="h-4 w-4" />
            </button>
          )}
          {displayUrl ? (
            <img src={displayUrl} alt={item.name} className="max-h-[420px] w-full rounded-xl object-contain" />
          ) : (
            <div className="flex h-64 flex-col items-center justify-center text-[var(--text-muted)]">
              <ImageIcon className="h-8 w-8" />
              <span className="mt-2 text-xs">暂无预览图</span>
            </div>
          )}
          {canNavigate && onSelectItem && (
            <button
              type="button"
              onClick={() => onSelectItem(items[(currentIndex + 1) % items.length])}
              aria-label="下一张"
              title="下一张 (→)"
              className="absolute right-2.5 top-1/2 z-10 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-card)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <ChevronRight className="h-4 w-4" />
            </button>
          )}
        </div>

        <div className="flex min-h-0 flex-col justify-between overflow-y-auto overscroll-y-contain p-5 md:col-span-7 space-y-4">
          <div className="space-y-3">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h3 className="text-base font-semibold text-[var(--text-primary)]">{item.name}</h3>
                <p className="font-mono text-[11px] text-[var(--text-muted)]">{mentionToken}</p>
              </div>
              <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]">
                <X className="h-4 w-4" />
              </button>
            </div>

            {item.variants && item.variants.length > 1 && (
              <div className="space-y-1.5">
                <div className="text-[11px] font-medium text-[var(--text-secondary)]">5 视角即时切换</div>
                <div className="flex flex-wrap gap-1.5">
                  {item.variants.map((v) => (
                    <button
                      key={v.angle}
                      type="button"
                      onClick={() => setSelectedAngle(v.angle)}
                      className={`rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors ${
                        (selectedAngle || item.variants?.[0]?.angle) === v.angle
                          ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                          : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                      }`}
                    >
                      {v.label}
                    </button>
                  ))}
                </div>
              </div>
            )}

            <div className="grid grid-cols-2 gap-2">
              {metaRows
                .filter(([, v]) => Boolean(v))
                .map(([label, value]) => (
                  <div key={label} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5">
                    <div className="text-[10px] text-[var(--text-muted)]">{label}</div>
                    <div className="text-xs font-medium text-[var(--text-primary)]">{value}</div>
                  </div>
                ))}
            </div>

            {item.skeletonSummary && (
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                <div className="text-[11px] font-medium text-[var(--text-secondary)]">姿态骨架 / 构图说明</div>
                <p className="mt-1 text-xs leading-relaxed text-[var(--text-primary)]">{item.skeletonSummary}</p>
              </div>
            )}

            {item.promptZh && (
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
                <div className="flex items-center justify-between">
                  <span className="text-[11px] font-medium text-[var(--text-secondary)]">关联中文提示词</span>
                  <button
                    type="button"
                    onClick={() => void copyText(item.promptZh, 'prompt')}
                    className="inline-flex items-center gap-1 text-[11px] text-[var(--accent)]"
                  >
                    {copiedField === 'prompt' ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                    {copiedField === 'prompt' ? '已复制' : '复制'}
                  </button>
                </div>
                <p className="mt-1 text-xs leading-relaxed text-[var(--text-primary)]">{item.promptZh}</p>
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
            <button
              type="button"
              onClick={() => void copyText(mentionToken, 'token')}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              {copiedField === 'token' ? <Check className="h-3.5 w-3.5 text-[var(--status-ok)]" /> : <AtSign className="h-3.5 w-3.5" />}
              {copiedField === 'token' ? '已复制 @ 令牌' : '复制 @ 令牌'}
            </button>
            {onUseInVideoGen && (
              <button
                type="button"
                onClick={() => onUseInVideoGen(item, activeVariant?.angle, displayUrl)}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] transition-colors"
              >
                <Clapperboard className="h-3.5 w-3.5" /> 一键送入视频生成
              </button>
            )}
            <button
              type="button"
              onClick={() => onUseInImageGen(item, activeVariant?.angle, displayUrl)}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Sparkles className="h-3.5 w-3.5" /> 一键用于图片生成
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};
