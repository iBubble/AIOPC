import React from 'react';
import { Plus, Search } from 'lucide-react';
import {
  OUTFIT_CATEGORIES,
  OUTFIT_COLORS,
  PORTRAIT_GENDERS,
  PORTRAIT_HAIRSTYLES,
  PORTRAIT_REGIONS,
  POSE_ANGLES,
  type CharacterKind,
} from './types';

interface CharacterFilterBarProps {
  kind: CharacterKind;
  keyword: string;
  onKeywordChange: (v: string) => void;
  primaryFilter: string;
  onPrimaryChange: (v: string) => void;
  secondaryFilter: string;
  onSecondaryChange: (v: string) => void;
  genderFilter: string;
  onGenderChange: (v: string) => void;
  primaryOptions?: string[];
  secondaryOptions?: string[];
  genderOptions?: string[];
  onOpenCreate: () => void;
}

/** 姿态/服饰/人像 多维筛选与关键词检索工具条 */
export const CharacterFilterBar: React.FC<CharacterFilterBarProps> = ({
  kind,
  keyword,
  onKeywordChange,
  primaryFilter,
  onPrimaryChange,
  secondaryFilter,
  onSecondaryChange,
  genderFilter,
  onGenderChange,
  primaryOptions: dynamicPrimary,
  secondaryOptions: dynamicSecondary,
  genderOptions: dynamicGender,
  onOpenCreate,
}) => {
  const fallbackPrimary = kind === 'pose' ? POSE_ANGLES : kind === 'outfit' ? OUTFIT_CATEGORIES : PORTRAIT_REGIONS;
  const primaryOptions = dynamicPrimary && dynamicPrimary.length > 1 ? dynamicPrimary : fallbackPrimary;
  const secondaryOptions =
    dynamicSecondary && dynamicSecondary.length > 1
      ? dynamicSecondary
      : kind === 'outfit'
        ? OUTFIT_COLORS
        : PORTRAIT_HAIRSTYLES;
  const genderOptions = dynamicGender && dynamicGender.length > 1 ? dynamicGender : PORTRAIT_GENDERS;
  const pillCls = (active: boolean) =>
    `rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
      active
        ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
        : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
    }`;

  return (
    <div className="studio-card rounded-2xl p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="relative min-w-[220px] flex-1">
          <Search className="pointer-events-none absolute left-3 top-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
          <input
            value={keyword}
            onChange={(e) => onKeywordChange(e.target.value)}
            placeholder="按名称、编码、骨架描述或提示词检索..."
            className="studio-input w-full rounded-xl py-2 pl-8 pr-3 text-xs"
          />
        </div>
        <button
          type="button"
          onClick={onOpenCreate}
          className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
        >
          <Plus className="h-3.5 w-3.5" /> 新增私有{kind === 'pose' ? '姿态' : kind === 'outfit' ? '服饰' : '人像'}
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        {primaryOptions.map((opt) => (
          <button key={opt} type="button" onClick={() => onPrimaryChange(opt)} className={pillCls(primaryFilter === opt)}>
            {opt}
          </button>
        ))}
      </div>

      {kind === 'outfit' && (
        <div className="flex flex-wrap items-center gap-1.5 border-t border-[var(--border-subtle)] pt-2.5">
          <span className="mr-1 text-[11px] text-[var(--text-muted)]">色系：</span>
          {secondaryOptions.map((c) => (
            <button key={c} type="button" onClick={() => onSecondaryChange(c)} className={pillCls(secondaryFilter === c)}>
              {c}
            </button>
          ))}
        </div>
      )}

      {kind === 'portrait' && (
        <div className="flex flex-wrap items-center gap-3 border-t border-[var(--border-subtle)] pt-2.5">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="text-[11px] text-[var(--text-muted)]">发型：</span>
            {secondaryOptions.map((h) => (
              <button key={h} type="button" onClick={() => onSecondaryChange(h)} className={pillCls(secondaryFilter === h)}>
                {h}
              </button>
            ))}
          </div>
          <div className="flex items-center gap-1.5">
            <span className="text-[11px] text-[var(--text-muted)]">性别：</span>
            {genderOptions.map((g) => (
              <button key={g} type="button" onClick={() => onGenderChange(g)} className={pillCls(genderFilter === g)}>
                {g}
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
};
