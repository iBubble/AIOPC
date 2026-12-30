import React from 'react';
import { AlertTriangle, Eye, EyeOff, ShieldAlert, ShieldCheck } from 'lucide-react';
import { getAuthToken } from '@/lib/api';

export interface GalleryAdminItem {
  id: string;
  raw_id?: string;
  type: string;
  code?: string;
  name: string;
  category?: string;
  group?: string;
  color?: string;
  hair?: string;
  enabled?: boolean;
  nsfw_flag?: boolean;
  raw_nsfw_flag?: boolean;
  proxy_thumb_url?: string;
  local_thumb_url?: string;
}

function buildThumbSrc(item: GalleryAdminItem): string {
  const direct = (item.local_thumb_url || item.proxy_thumb_url || '').trim();
  const base = direct || `/api/v1/characters/gallery/image?id=${encodeURIComponent(item.id)}&variant=thumb&inline=1`;
  const token = getAuthToken();
  if (base.startsWith('/api/v1/') && token && !base.includes('token=')) {
    return `${base}${base.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
  }
  return base;
}

interface ReferenceGalleryCardProps {
  item: GalleryAdminItem;
  canManage: boolean;
  selected: boolean;
  busy: boolean;
  onToggleSelect: (id: string) => void;
  onGovern: (item: GalleryAdminItem, patch: { enabled?: boolean; nsfw_flag?: boolean }) => void;
}

export const ReferenceGalleryCard: React.FC<ReferenceGalleryCardProps> = ({
  item, canManage, selected, busy, onToggleSelect, onGovern,
}) => {
  const isEnabled = item.enabled !== false;
  const isNsfw = Boolean(item.nsfw_flag);

  return (
    <div className={`studio-card flex flex-col justify-between overflow-hidden rounded-xl p-2 space-y-1.5 ${selected ? 'border-[var(--accent)] ring-1 ring-[var(--accent)]' : ''} ${!isEnabled ? 'opacity-65' : ''}`}>
      <div>
        <div className="relative aspect-[4/5] overflow-hidden rounded-lg bg-[var(--bg-input)]">
          <img src={buildThumbSrc(item)} alt={item.name} loading="lazy" className="h-full w-full object-cover" />
          {canManage && (
            <button
              type="button"
              onClick={() => onToggleSelect(item.id)}
              aria-label={`选择 ${item.name}`}
              className={`absolute left-1.5 top-1.5 flex h-5 w-5 items-center justify-center rounded border text-[10px] font-bold ${selected ? 'border-[var(--accent)] bg-[var(--accent)] text-[var(--accent-fg)]' : 'border-[var(--border-strong)] bg-[var(--bg-overlay)] text-[var(--accent-fg)]'}`}
            >
              {selected ? '✓' : ''}
            </button>
          )}
          <div className="absolute right-1.5 top-1.5 flex flex-col items-end gap-1">
            {isNsfw && (
              <span className="inline-flex items-center gap-0.5 rounded bg-[var(--status-err)] px-1.5 py-0.5 text-[9px] font-semibold text-[var(--accent-fg)]">
                <AlertTriangle className="h-2.5 w-2.5" /> 敏感
              </span>
            )}
            {!isEnabled && (
              <span className="rounded bg-[var(--bg-overlay)] px-1.5 py-0.5 text-[9px] font-semibold text-[var(--accent-fg)]">已停用</span>
            )}
          </div>
        </div>
        <div className="mt-1.5 truncate text-[11px] font-semibold text-[var(--text-primary)]" title={item.name}>{item.name}</div>
        <div className="truncate font-mono text-[10px] text-[var(--text-muted)]">{item.code || item.id}</div>
      </div>

      {canManage && (
        <div className="grid grid-cols-2 gap-1 pt-1 border-t border-[var(--border-subtle)] text-[10px]">
          <button
            type="button"
            disabled={busy}
            onClick={() => onGovern(item, { enabled: !isEnabled })}
            className="inline-flex items-center justify-center gap-0.5 rounded border border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-1 text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50"
          >
            {isEnabled ? <EyeOff className="h-2.5 w-2.5" /> : <Eye className="h-2.5 w-2.5" />}
            <span>{isEnabled ? '停用' : '启用'}</span>
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => onGovern(item, { nsfw_flag: !isNsfw })}
            className={`inline-flex items-center justify-center gap-0.5 rounded border py-1 disabled:opacity-50 ${isNsfw ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}
          >
            {isNsfw ? <ShieldCheck className="h-2.5 w-2.5" /> : <ShieldAlert className="h-2.5 w-2.5" />}
            <span>{isNsfw ? '取消敏感' : '标敏感'}</span>
          </button>
        </div>
      )}
    </div>
  );
};
