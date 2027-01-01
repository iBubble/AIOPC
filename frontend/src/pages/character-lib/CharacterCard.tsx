import React, { useEffect, useState } from 'react';
import { AtSign, Check, Clapperboard, Eye, Image as ImageIcon, Sparkles } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { copyTextToClipboard } from '@/lib/clipboard';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import type { CharacterItem } from './types';

interface CharacterCardProps {
  item: CharacterItem;
  onPreview: (item: CharacterItem) => void;
  onUseInImageGen: (item: CharacterItem) => void;
  onUseInVideoGen?: (item: CharacterItem) => void;
  onDelete?: (item: CharacterItem) => Promise<void> | void;
}

/** 角色资源库卡片：适配姿态/服饰/人像三类元数据展示与快捷联动 */
export const CharacterCard: React.FC<CharacterCardProps> = ({ item, onPreview, onUseInImageGen, onUseInVideoGen, onDelete }) => {
  const [imgFailed, setImgFailed] = useState(false);
  const [copied, setCopied] = useState(false);
  const displayImg = item.thumbUrl || toThumbnailUrl(item.imageUrl);

  useEffect(() => {
    setImgFailed(false);
  }, [displayImg]);

  const handleCopyToken = async (e: React.MouseEvent) => {
    e.stopPropagation();
    if (await copyTextToClipboard(`@[character:${item.id}|${item.name}]`)) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } else {
      setCopied(false);
    }
  };

  const badges = [item.view_angle, item.category, item.color_tone, item.region, item.hairstyle, item.gender].filter(Boolean);

  return (
    <div className="studio-card group flex flex-col overflow-hidden rounded-2xl transition-colors hover:border-[var(--border-strong)]">
      <div onClick={() => onPreview(item)} className="relative aspect-[4/5] cursor-pointer overflow-hidden bg-[var(--bg-input)]">
        {displayImg && !imgFailed ? (
          <img src={displayImg} alt={item.name} loading="lazy" onError={() => setImgFailed(true)} className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]" />
        ) : (
          <div className="flex h-full flex-col items-center justify-center gap-2 p-4 text-center text-[var(--text-muted)]">
            <ImageIcon className="h-7 w-7 opacity-60" />
            <span className="font-mono text-[10px] uppercase">{item.code || item.kind}</span>
          </div>
        )}

        <div className="absolute left-2.5 top-2.5 flex flex-wrap gap-1">
          <span className="rounded-md px-2 py-0.5 text-[10px] font-medium" style={{ backgroundColor: item.isPublic ? 'var(--bg-overlay)' : 'var(--accent)', color: 'var(--accent-fg)' }}>
            {item.source === 'gallery' ? '参考图库' : item.isPublic ? '平台资产' : '私有'}
          </span>
          {item.view_angle && <span className="rounded-md bg-[var(--bg-surface)] px-2 py-0.5 text-[10px] font-medium text-[var(--text-primary)]">{item.view_angle}</span>}
        </div>

        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onPreview(item);
          }}
          title="预览详情"
          className="absolute right-2.5 top-2.5 rounded-lg bg-[var(--bg-overlay)] p-1.5 text-[var(--accent-fg)] opacity-0 transition-opacity group-hover:opacity-100"
        >
          <Eye className="h-3.5 w-3.5" />
        </button>
      </div>

      <div className="flex flex-1 flex-col p-3.5">
        <div className="flex items-start justify-between gap-2">
          <h3 className="truncate text-xs font-semibold text-[var(--text-primary)]" title={item.name}>{item.name}</h3>
          {!item.isPublic && onDelete && (
            <InlineDeleteConfirm
              compact
              title={`删除私有资产「${item.name}」`}
              confirmLabel="删"
              onConfirm={() => onDelete(item)}
            />
          )}
        </div>

        {badges.length > 0 && (
          <div className="mt-1.5 flex flex-wrap gap-1">
            {badges.slice(0, 3).map((b) => (
              <span key={b} className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] text-[var(--text-secondary)]">{b}</span>
            ))}
          </div>
        )}

        <p className="mt-2 line-clamp-2 flex-1 text-[11px] leading-relaxed text-[var(--text-muted)]">
          {item.skeletonSummary || item.promptZh || '点击查看详细骨架与提示词参数'}
        </p>

        <div className="mt-3 flex items-center gap-1.5 border-t border-[var(--border-subtle)] pt-2">
          <button type="button" onClick={() => onUseInImageGen(item)} className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg bg-[var(--accent-soft)] px-2 py-1.5 text-[11px] font-medium text-[var(--accent)] transition-colors hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]">
            <Sparkles className="h-3 w-3" /> 生图
          </button>
          {onUseInVideoGen && (
            <button type="button" onClick={() => onUseInVideoGen(item)} title="带参送入视频生成" className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1.5 text-[11px] font-medium text-[var(--text-primary)] transition-colors hover:border-[var(--accent)] hover:text-[var(--accent)]">
              <Clapperboard className="h-3 w-3" /> 视频
            </button>
          )}
          {item.kind === 'portrait' && (
            <button type="button" onClick={handleCopyToken} title={`复制 @[character:${item.id}|${item.name}]`} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1.5 text-[11px] text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
              {copied ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <AtSign className="h-3 w-3" />}
            </button>
          )}
        </div>
      </div>
    </div>
  );
};
