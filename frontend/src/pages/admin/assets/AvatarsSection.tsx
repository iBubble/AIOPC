import React, { useEffect, useState } from 'react';
import { Edit3, Globe, UserCheck } from 'lucide-react';
import { BatchSelectCheckbox } from '@/components/common/BatchSelectionToolbar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import type { AdminAvatarRoleItem } from '@/types/adminResources';
import { normalizeMediaSrc } from '../shared/formatUtils';

interface AvatarsSectionProps {
  avatars: AdminAvatarRoleItem[];
  canManage: boolean;
  selectedIds?: Set<string>;
  onToggleSelect?: (id: string, shiftKey?: boolean) => void;
  onEdit: (avatar: AdminAvatarRoleItem) => void;
  onDelete: (id: string) => Promise<void>;
}

/** 公共与自定义数字人主播形象卡片列表 */
export const AvatarsSection: React.FC<AvatarsSectionProps> = ({
  avatars,
  canManage,
  selectedIds,
  onToggleSelect,
  onEdit,
  onDelete,
}) => {
  const [failedIds, setFailedIds] = useState<Record<string, boolean>>({});

  useEffect(() => {
    setFailedIds({});
  }, [avatars]);

  if (avatars.length === 0) {
    return (
      <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">
        暂无数字人主播形象记录。
      </div>
    );
  }

  return (
    <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
      {avatars.map((av) => {
        const img = normalizeMediaSrc(av.image_url || av.public_image_url || av.image_path);
        const checked = Boolean(selectedIds?.has(av.id));
        return (
          <article
            key={av.id}
            className={`studio-card flex flex-col justify-between overflow-hidden rounded-2xl transition-colors ${
              checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : ''
            }`}
          >
            <div>
              <div className="relative flex h-44 items-center justify-center bg-[var(--bg-input)]">
                {img && !failedIds[av.id] ? (
                  <img
                    src={img}
                    alt={av.name}
                    loading="lazy"
                    onError={() => setFailedIds((prev) => ({ ...prev, [av.id]: true }))}
                    className="h-full w-full object-cover"
                  />
                ) : (
                  <UserCheck className="h-10 w-10 text-[var(--text-muted)]" />
                )}
                {canManage && onToggleSelect && (
                  <BatchSelectCheckbox
                    checked={checked}
                    label={`选择主播 ${av.name}`}
                    onToggle={(shiftKey) => onToggleSelect(av.id, shiftKey)}
                    className="absolute top-2 left-2 z-10"
                  />
                )}
                <span
                  className={`absolute top-2 right-2 inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium ${
                    av.is_public
                      ? 'bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                      : 'bg-[var(--bg-surface)] text-[var(--text-secondary)]'
                  }`}
                >
                  <Globe className="h-2.5 w-2.5" />
                  {av.is_public ? '公共主播' : '工作空间私有'}
                </span>
              </div>
              <div className="space-y-1 p-3.5">
                <div className="flex items-center justify-between gap-2">
                  <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{av.name}</h3>
                  {av.framing && <span className="font-mono text-[10px] text-[var(--text-muted)]">{av.framing}</span>}
                </div>
                {(av.scene_desc || av.scene) && (
                  <p className="line-clamp-2 text-xs text-[var(--text-secondary)]">{av.scene_desc || av.scene}</p>
                )}
              </div>
            </div>

            {canManage && (
              <div className="flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] px-3.5 py-2.5">
                <button
                  type="button"
                  onClick={() => onEdit(av)}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--avatar-accent)]"
                >
                  <Edit3 className="h-3.5 w-3.5" />
                  <span>编辑</span>
                </button>
                <InlineDeleteConfirm onConfirm={() => onDelete(av.id)} label="删除" />
              </div>
            )}
          </article>
        );
      })}
    </div>
  );
};
