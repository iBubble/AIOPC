import React from 'react';
import { Edit3 } from 'lucide-react';
import { BatchSelectCheckbox } from '@/components/common/BatchSelectionToolbar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { VoiceAuditionButton } from '@/components/common/VoiceAuditionButton';
import type { AdminVoiceProfileItem } from '@/types/adminResources';

interface VoicesSectionProps {
  voices: AdminVoiceProfileItem[];
  canManage: boolean;
  selectedIds?: Set<string>;
  onToggleSelect?: (id: string, shiftKey?: boolean) => void;
  onEdit: (voice: AdminVoiceProfileItem) => void;
  onDelete: (id: string) => Promise<void>;
}

/** 共享音色库列表网格 */
export const VoicesSection: React.FC<VoicesSectionProps> = ({
  voices,
  canManage,
  selectedIds,
  onToggleSelect,
  onEdit,
  onDelete,
}) => {
  if (voices.length === 0) {
    return (
      <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">
        暂无匹配的共享音色记录。
      </div>
    );
  }

  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
      {voices.map((v) => {
        const checked = Boolean(selectedIds?.has(v.id));
        return (
          <article
            key={v.id}
            className={`studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors ${
              checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : ''
            }`}
          >
            <div className="space-y-2">
              <div className="flex items-start justify-between gap-2">
                <div className="flex min-w-0 items-start gap-2.5">
                  {canManage && onToggleSelect && (
                    <BatchSelectCheckbox
                      checked={checked}
                      label={`选择音色 ${v.name}`}
                      onToggle={(shiftKey) => onToggleSelect(v.id, shiftKey)}
                      className="mt-0.5"
                    />
                  )}
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                        {v.source}
                      </span>
                      <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[10px] text-[var(--text-secondary)]">
                        {v.dialect}
                      </span>
                      {v.is_system && (
                        <span className="rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 text-[10px] text-[var(--status-ok)]">
                          系统预置
                        </span>
                      )}
                    </div>
                    <h3 className="mt-1.5 truncate text-sm font-semibold text-[var(--text-primary)]">{v.name}</h3>
                  </div>
                </div>
                <VoiceAuditionButton voice={v} compact />
              </div>

            {v.remote_voice_id && (
              <div className="truncate font-mono text-[11px] text-[var(--text-muted)]">
                Speaker: {v.remote_voice_id}
              </div>
            )}
            {v.description && (
              <p className="line-clamp-2 text-xs text-[var(--text-secondary)]">{v.description}</p>
            )}
          </div>

          {canManage && (
            <div className="mt-3 flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] pt-2.5">
              <button
                type="button"
                onClick={() => onEdit(v)}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
              >
                <Edit3 className="h-3.5 w-3.5" />
                <span>编辑</span>
              </button>
              <InlineDeleteConfirm onConfirm={() => onDelete(v.id)} label="删除" />
            </div>
          )}
        </article>
        );
      })}
    </div>
  );
};
