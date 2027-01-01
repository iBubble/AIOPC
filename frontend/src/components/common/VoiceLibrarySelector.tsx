import React, { useEffect, useMemo, useState } from 'react';
import { ExternalLink, Search } from 'lucide-react';
import { Link } from 'react-router-dom';
import { VoiceAuditionButton } from '@/components/common/VoiceAuditionButton';
import {
  countVoicesByCategory,
  filterVoicesByCategory,
  getVoiceLangBucket,
  isVoiceFemale,
  isVoiceMale,
  type CatalogVoiceItem,
  type VoiceLangBucket,
} from '@/lib/voiceCatalog';

export type VoiceSelectorMode = 'auto' | 'shared' | 'system' | 'temp';

interface VoiceLibrarySelectorProps {
  voices: CatalogVoiceItem[];
  voiceMode: VoiceSelectorMode;
  onVoiceModeChange: (mode: VoiceSelectorMode) => void;
  voiceId: string;
  onVoiceIdChange: (id: string) => void;
  allowAuto?: boolean;
  autoLabel?: string;
  autoHint?: string;
  allowTemp?: boolean;
  tempLabel?: string;
  tempSlot?: React.ReactNode;
  variant?: 'default' | 'purple';
  label?: string;
  showLibraryLink?: boolean;
  disabled?: boolean;
}

/** 全站通用音色选择器（严格对齐「素材库 → 音色库」的共享音色库与系统预置两大分类） */
export const VoiceLibrarySelector: React.FC<VoiceLibrarySelectorProps> = ({
  voices,
  voiceMode,
  onVoiceModeChange,
  voiceId,
  onVoiceIdChange,
  allowAuto = false,
  autoLabel = '自动人声',
  autoHint = '由 YuE2-3B 依据上方曲风与歌词自动决定演唱人声',
  allowTemp = true,
  tempLabel = '临时 3-15s 参考',
  tempSlot,
  variant = 'default',
  label,
  showLibraryLink = true,
  disabled = false,
}) => {
  const [genderFilter, setGenderFilter] = useState<'all' | 'female' | 'male'>('all');
  const [langBucket, setLangBucket] = useState<VoiceLangBucket>('all');
  const [keyword, setKeyword] = useState('');

  const counts = useMemo(() => countVoicesByCategory(voices), [voices]);
  const isPurple = variant === 'purple';

  const langCounts = useMemo(() => {
    const sharedList = filterVoicesByCategory(voices, 'shared');
    const res = { all: sharedList.length, zh: 0, en: 0, ja_ko: 0, global: 0 };
    for (const v of sharedList) {
      res[getVoiceLangBucket(v)] += 1;
    }
    return res;
  }, [voices]);

  const modeButtons = useMemo(() => {
    const btns: Array<{ id: VoiceSelectorMode; label: string }> = [];
    if (allowAuto) btns.push({ id: 'auto', label: autoLabel });
    btns.push({ id: 'shared', label: `共享音色库 (${counts.shared})` });
    btns.push({ id: 'system', label: `系统预置 (${counts.system})` });
    if (allowTemp) btns.push({ id: 'temp', label: tempLabel });
    return btns;
  }, [allowAuto, autoLabel, allowTemp, tempLabel, counts.shared, counts.system]);

  const categoryVoices = useMemo(() => {
    if (voiceMode !== 'shared' && voiceMode !== 'system') return [];
    const byCat = filterVoicesByCategory(voices, voiceMode);
    const q = keyword.trim().toLowerCase();
    return byCat.filter((v) => {
      if (voiceMode === 'shared' && langBucket !== 'all' && getVoiceLangBucket(v) !== langBucket) return false;
      if (genderFilter === 'female' && !isVoiceFemale(v)) return false;
      if (genderFilter === 'male' && !isVoiceMale(v)) return false;
      if (!q) return true;
      return `${v.name} ${v.dialect} ${v.language} ${v.style_tag || ''} ${v.origin_label || ''} ${v.provider_label || ''} ${v.external_voice_code || ''} ${v.description || ''}`
        .toLowerCase()
        .includes(q);
    });
  }, [voices, voiceMode, langBucket, genderFilter, keyword]);

  const groupedShared = useMemo(() => {
    if (voiceMode !== 'shared') return null;
    const mine = categoryVoices.filter((v) => v.origin === 'workspace_clone' || v.origin === 'volc_v3');
    const external = categoryVoices.filter((v) => v.origin === 'external_shared');
    return {
      mine,
      extZh: external.filter((v) => getVoiceLangBucket(v) === 'zh'),
      extEn: external.filter((v) => getVoiceLangBucket(v) === 'en'),
      extJaKo: external.filter((v) => getVoiceLangBucket(v) === 'ja_ko'),
      extGlobal: external.filter((v) => getVoiceLangBucket(v) === 'global'),
    };
  }, [categoryVoices, voiceMode]);

  const activeVoice = useMemo(() => {
    if (voiceMode !== 'shared' && voiceMode !== 'system') return null;
    return categoryVoices.find((v) => v.id === voiceId) ?? voices.find((v) => v.id === voiceId) ?? null;
  }, [categoryVoices, voices, voiceId, voiceMode]);

  useEffect(() => {
    if ((voiceMode === 'shared' || voiceMode === 'system') && categoryVoices.length > 0 && !categoryVoices.some((v) => v.id === voiceId)) {
      onVoiceIdChange(categoryVoices[0].id);
    }
  }, [voiceMode, categoryVoices, voiceId, onVoiceIdChange]);

  const handleModeClick = (next: VoiceSelectorMode) => {
    onVoiceModeChange(next);
    if (next === 'shared' || next === 'system') {
      const list = filterVoicesByCategory(voices, next);
      if (list.length > 0 && !list.some((v) => v.id === voiceId)) {
        onVoiceIdChange(list[0].id);
      }
    }
  };

  const activeBtnCls = isPurple
    ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
    : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]';
  const idleBtnCls =
    'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]';
  const libraryHref =
    voiceMode === 'system' ? '/asset-lib?tab=voices&voice_cat=system' : '/asset-lib?tab=voices&voice_cat=shared';

  return (
    <div className="space-y-2">
      {(label || showLibraryLink) && (
        <div className="flex items-center justify-between gap-2 text-xs">
          <span className="font-medium text-[var(--text-secondary)]">{label || '音色选择'}</span>
          {showLibraryLink && (
            <Link
              to={libraryHref}
              className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--accent)] hover:underline"
            >
              <span>管理音色库</span>
              <ExternalLink className="h-3 w-3" />
            </Link>
          )}
        </div>
      )}

      <div className={`grid gap-1.5 ${modeButtons.length === 4 ? 'grid-cols-2 sm:grid-cols-4' : modeButtons.length === 3 ? 'grid-cols-3' : 'grid-cols-2'}`}>
        {modeButtons.map((b) => (
          <button
            key={b.id}
            type="button"
            disabled={disabled}
            onClick={() => handleModeClick(b.id)}
            className={`rounded-lg border px-2 py-1.5 text-[11px] font-medium transition-colors disabled:opacity-50 ${
              voiceMode === b.id ? activeBtnCls : idleBtnCls
            }`}
          >
            {b.label}
          </button>
        ))}
      </div>

      {voiceMode === 'auto' && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
          {autoHint}
        </div>
      )}

      {voiceMode === 'temp' && tempSlot}

      {(voiceMode === 'shared' || voiceMode === 'system') && (
        <div className="space-y-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <div className="relative min-w-[140px] flex-1">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3 w-3 -translate-y-1/2 text-[var(--text-muted)]" />
              <input
                type="text"
                disabled={disabled}
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                placeholder={`筛选${voiceMode === 'shared' ? '共享音色库' : '系统预置'}名称/风格/方言...`}
                className="studio-input w-full rounded-lg py-1 pr-2.5 pl-7 text-[11px]"
              />
            </div>
            {(['all', 'female', 'male'] as const).map((g) => (
              <button
                key={g}
                type="button"
                disabled={disabled}
                onClick={() => setGenderFilter(g)}
                className={`rounded-lg border px-2 py-1 text-[11px] font-medium ${
                  genderFilter === g ? activeBtnCls : idleBtnCls
                }`}
              >
                {g === 'all' ? '全部' : g === 'female' ? '女声' : '男声'}
              </button>
            ))}
          </div>

          {voiceMode === 'shared' && (
            <div className="flex flex-wrap items-center gap-1">
              {(
                [
                  ['all', `全语种 (${langCounts.all})`],
                  ['zh', `中文 (${langCounts.zh})`],
                  ['en', `英语 (${langCounts.en})`],
                  ['ja_ko', `日韩 (${langCounts.ja_ko})`],
                  ['global', `全球多语 (${langCounts.global})`],
                ] as const
              ).map(([bid, blabel]) => (
                <button
                  key={bid}
                  type="button"
                  disabled={disabled}
                  onClick={() => setLangBucket(bid)}
                  className={`rounded-md border px-2 py-0.5 text-[10px] font-medium transition-colors ${
                    langBucket === bid ? activeBtnCls : idleBtnCls
                  }`}
                >
                  {blabel}
                </button>
              ))}
            </div>
          )}

          <div className="flex items-center gap-2">
            <select
              disabled={disabled}
              value={categoryVoices.some((v) => v.id === voiceId) ? voiceId : categoryVoices[0]?.id || ''}
              onChange={(e) => onVoiceIdChange(e.target.value)}
              className="studio-input min-w-0 flex-1 rounded-xl px-3 py-2 text-xs"
            >
              {categoryVoices.length === 0 && (
                <option value="">
                  {voiceMode === 'shared' ? '当前筛选下暂无共享音色' : '当前筛选下暂无系统预置音色'}
                </option>
              )}
              {groupedShared ? (
                <>
                  {groupedShared.mine.length > 0 && (
                    <optgroup label="我的克隆与云端入库">
                      {groupedShared.mine.map((v) => (
                        <option key={v.id} value={v.id}>
                          {v.name}{v.gender ? ` · ${v.gender}` : ''}{v.dialect ? ` · ${v.dialect}` : ''} · {v.origin_label}
                        </option>
                      ))}
                    </optgroup>
                  )}
                  {(
                    [
                      ['外部精选 · 中文普通话与方言', groupedShared.extZh],
                      ['外部精选 · 英语与跨语种', groupedShared.extEn],
                      ['外部精选 · 日韩精选', groupedShared.extJaKo],
                      ['外部精选 · 欧洲与东南亚/中东多语', groupedShared.extGlobal],
                    ] as const
                  ).map(
                    ([groupLabel, groupItems]) =>
                      groupItems.length > 0 && (
                        <optgroup key={groupLabel} label={`${groupLabel} (${groupItems.length})`}>
                          {groupItems.map((v) => (
                            <option key={v.id} value={v.id}>
                              {v.name}{v.gender ? ` · ${v.gender}` : ''}{v.dialect ? ` · ${v.dialect}` : ''}
                            </option>
                          ))}
                        </optgroup>
                      ),
                  )}
                </>
              ) : (
                categoryVoices.map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.name}{v.gender ? ` · ${v.gender}` : ''}{v.dialect ? ` · ${v.dialect}` : ''}
                  </option>
                ))
              )}
            </select>
            <VoiceAuditionButton
              voice={activeVoice}
              voiceId={activeVoice?.id || voiceId}
              variant={variant}
            />
          </div>

          {activeVoice && (activeVoice.description || activeVoice.style_tag || activeVoice.pitch_label || activeVoice.provider_label) && (
            <div className="flex flex-wrap items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-[11px] text-[var(--text-muted)]">
              <span className="rounded bg-[var(--bg-surface)] px-1.5 py-0.5 font-medium text-[var(--text-secondary)]">
                {activeVoice.provider_label || activeVoice.origin_label}
              </span>
              {activeVoice.style_tag && <span className="text-[var(--accent)]">{activeVoice.style_tag}</span>}
              {activeVoice.pitch_label && <span>· {activeVoice.pitch_label}</span>}
              {activeVoice.description && <span className="truncate">— {activeVoice.description}</span>}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
