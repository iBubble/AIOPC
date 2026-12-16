import React, { useState } from 'react';
import { AtSign, Check, Copy, Image as ImageIcon, Sparkles, X } from 'lucide-react';
import type { CharacterItem } from './types';

interface CharacterDetailModalProps {
  item: CharacterItem | null;
  onClose: () => void;
  onUseInImageGen: (item: CharacterItem) => void;
}

/** 角色资产（姿态/服饰/人像）详情预览弹窗 */
export const CharacterDetailModal: React.FC<CharacterDetailModalProps> = ({
  item,
  onClose,
  onUseInImageGen,
}) => {
  const [copiedField, setCopiedField] = useState<'token' | 'prompt' | null>(null);
  if (!item) return null;

  const mentionToken = `@[character:${item.id}|${item.name}]`;

  const copyText = async (text: string, field: 'token' | 'prompt') => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedField(field);
      window.setTimeout(() => setCopiedField(null), 1600);
    } catch {
      setCopiedField(null);
    }
  };

  const metaRows: [string, string | undefined][] = [
    ['编码 / ID', item.code || item.id],
    ['拍摄视角', item.view_angle],
    ['业务品类', item.category],
    ['主色调色系', item.color_tone],
    ['风格分区', item.region],
    ['发型特征', item.hairstyle],
    ['性别', item.gender],
  ];

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        className="studio-card grid w-full max-w-3xl grid-cols-1 overflow-hidden rounded-2xl md:grid-cols-12"
        style={{ boxShadow: 'var(--shadow-popover)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-center bg-[var(--bg-input)] p-4 md:col-span-5">
          {item.imageUrl ? (
            <img src={item.imageUrl} alt={item.name} className="max-h-[420px] w-full rounded-xl object-contain" />
          ) : (
            <div className="flex h-64 flex-col items-center justify-center text-[var(--text-muted)]">
              <ImageIcon className="h-8 w-8" />
              <span className="mt-2 text-xs">暂无预览图</span>
            </div>
          )}
        </div>

        <div className="flex flex-col justify-between p-5 md:col-span-7 space-y-4">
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
            <button
              type="button"
              onClick={() => onUseInImageGen(item)}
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
