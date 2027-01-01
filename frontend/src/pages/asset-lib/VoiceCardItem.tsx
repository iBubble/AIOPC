import React from 'react';
import { Mic2 } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { VoiceAuditionButton } from '@/components/common/VoiceAuditionButton';
import type { CatalogVoiceItem } from '@/lib/voiceCatalog';

interface VoiceCardItemProps {
  voice: CatalogVoiceItem;
  deleting: boolean;
  onDelete: (voice: CatalogVoiceItem) => Promise<void>;
}

const AGE_LABELS: Record<string, string> = {
  child: '童声',
  teen: '少年/少女',
  young_adult: '青年',
  middle_aged: '中年',
  elderly: '长者',
};

/** 音色库单卡：名称、来源徽标、性别/方言/音域/时长、适用场景与一键试听 */
export const VoiceCardItem: React.FC<VoiceCardItemProps> = ({ voice, deleting, onDelete }) => {
  const ageLabel = voice.age_group ? AGE_LABELS[voice.age_group] || voice.age_group : '';
  return (
    <div className="studio-card flex flex-col justify-between gap-3 rounded-2xl p-4">
      <div className="space-y-2">
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 items-center gap-2.5">
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--accent-soft)] text-[var(--accent)]">
              <Mic2 className="h-4 w-4" />
            </span>
            <div className="min-w-0">
              <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{voice.name}</h3>
              <p className="truncate font-mono text-[11px] text-[var(--text-muted)]">
                {[voice.gender, voice.dialect, ageLabel, voice.duration_sec ? `${voice.duration_sec.toFixed(1)}s` : voice.language.toUpperCase()]
                  .filter(Boolean)
                  .join(' · ')}
              </p>
            </div>
          </div>
          <span
            className={`shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-medium ${
              voice.library_category === 'system'
                ? 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
            }`}
          >
            {voice.origin_label}
          </span>
        </div>

        {(voice.style_tag || voice.pitch_label || voice.provider_label) && (
          <div className="flex flex-wrap items-center gap-1.5 text-[10px]">
            {voice.style_tag && (
              <span className="rounded-md bg-[var(--bg-elevated)] px-1.5 py-0.5 font-medium text-[var(--accent)]">
                {voice.style_tag}
              </span>
            )}
            {voice.pitch_label && (
              <span className="rounded-md bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[var(--text-muted)]">
                {voice.pitch_label}
              </span>
            )}
            {voice.provider_label && (
              <span className="rounded-md bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[var(--text-muted)]">
                {voice.provider_label}
              </span>
            )}
          </div>
        )}

        {voice.description && (
          <p className="line-clamp-2 text-xs leading-relaxed text-[var(--text-secondary)]">{voice.description}</p>
        )}
      </div>

      <div className="flex items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-3">
        <VoiceAuditionButton voice={voice} voiceId={voice.id} />
        {voice.deletable ? (
          <InlineDeleteConfirm
            compact
            title={`删除自定义音色「${voice.name}」`}
            confirmLabel="确认删除"
            disabled={deleting}
            onConfirm={() => onDelete(voice)}
          />
        ) : (
          <span className="text-[11px] text-[var(--text-muted)]">
            {voice.library_category === 'system' ? '系统预置不可删' : '平台共享只读'}
          </span>
        )}
      </div>
    </div>
  );
};
