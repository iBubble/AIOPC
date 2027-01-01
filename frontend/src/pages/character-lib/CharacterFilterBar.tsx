import React from 'react';
import { Plus, Search } from 'lucide-react';
import { COSTUME_COLORS_22, POSE_ANGLES_5 } from './galleryUtils';
import {
  OUTFIT_CATEGORIES,
  PORTRAIT_GENDERS,
  PORTRAIT_HAIRSTYLES,
  PORTRAIT_REGIONS,
  type CharacterKind,
} from './types';

export interface FacetOption {
  key: string;
  label: string;
  count?: number;
}

interface CharacterFilterBarProps {
  kind: CharacterKind;
  sourceMode: 'gallery' | 'workspace';
  onSourceModeChange: (m: 'gallery' | 'workspace') => void;
  keyword: string;
  onKeywordChange: (v: string) => void;
  angleKey: string;
  onAngleChange: (v: string) => void;
  primaryFilter: string;
  onPrimaryChange: (v: string) => void;
  secondaryFilter: string;
  onSecondaryChange: (v: string) => void;
  colorFilter: string;
  onColorChange: (v: string) => void;
  genderFilter: string;
  onGenderChange: (v: string) => void;
  primaryOptions?: FacetOption[];
  secondaryOptions?: FacetOption[];
  colorOptions?: FacetOption[];
  genderOptions?: string[];
  onOpenCreate: () => void;
}

export const CharacterFilterBar: React.FC<CharacterFilterBarProps> = ({
  kind, sourceMode, onSourceModeChange, keyword, onKeywordChange,
  angleKey, onAngleChange, primaryFilter, onPrimaryChange,
  secondaryFilter, onSecondaryChange, colorFilter, onColorChange,
  genderFilter, onGenderChange, primaryOptions, secondaryOptions,
  colorOptions, genderOptions, onOpenCreate,
}) => {
  const pillCls = (active: boolean) =>
    `inline-flex items-center gap-1 rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
      active
        ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
        : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
    }`;

  const fallbackPrimary: FacetOption[] =
    kind === 'pose'
      ? [{ key: '全部', label: '全部动作' }, { key: '站姿', label: '站姿' }, { key: '坐姿', label: '坐姿' }, { key: '跪立・四肢着地', label: '跪立' }, { key: '趴卧', label: '趴卧' }]
      : kind === 'outfit'
        ? OUTFIT_CATEGORIES.map((c) => ({ key: c, label: c }))
        : PORTRAIT_REGIONS.map((r) => ({ key: r, label: r }));
  const activePrimary = primaryOptions && primaryOptions.length > 1 ? primaryOptions : fallbackPrimary;
  const activeSecondary: FacetOption[] =
    secondaryOptions && secondaryOptions.length > 1
      ? secondaryOptions
      : PORTRAIT_HAIRSTYLES.map((h) => ({ key: h, label: h }));

  return (
    <div className="studio-card space-y-3 rounded-2xl p-4">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5 text-xs">
          <button type="button" onClick={() => onSourceModeChange('gallery')} className={`rounded-lg px-3 py-1.5 font-medium ${sourceMode === 'gallery' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
            4,070 参考图库
          </button>
          <button type="button" onClick={() => onSourceModeChange('workspace')} className={`rounded-lg px-3 py-1.5 font-medium ${sourceMode === 'workspace' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
            工作空间 / 私有资产
          </button>
        </div>

        <div className="relative min-w-[200px] flex-1">
          <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-[var(--text-muted)]" />
          <input value={keyword} onChange={(e) => onKeywordChange(e.target.value)} placeholder="按名称、编码、标签或提示词检索..." className="studio-input w-full rounded-xl py-2 pr-3 pl-8 text-xs" />
        </div>
        <button type="button" onClick={onOpenCreate} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
          <Plus className="h-3.5 w-3.5" /> 新增私有{kind === 'pose' ? '姿态' : kind === 'outfit' ? '服饰' : '人像'}
        </button>
      </div>

      {kind === 'pose' && (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="mr-1 text-[11px] text-[var(--text-muted)]">5 视角切换：</span>
          {POSE_ANGLES_5.map((a) => (
            <button key={a.key} type="button" onClick={() => onAngleChange(a.key)} className={pillCls(angleKey === a.key)}>
              {a.label}
            </button>
          ))}
        </div>
      )}

      {kind === 'pose' && sourceMode === 'gallery' && secondaryOptions && secondaryOptions.length > 1 && (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="mr-1 text-[11px] text-[var(--text-muted)]">构图系列：</span>
          {secondaryOptions.map((opt) => (
            <button key={opt.key} type="button" onClick={() => onSecondaryChange(opt.key)} className={pillCls(secondaryFilter === opt.key)}>
              <span>{opt.label}</span>
              {opt.count !== undefined && <span className="font-mono text-[10px] opacity-70">{opt.count}</span>}
            </button>
          ))}
        </div>
      )}

      <div className="flex flex-wrap items-center gap-1.5">
        <span className="mr-1 text-[11px] text-[var(--text-muted)]">
          {kind === 'pose' ? '动作分类：' : kind === 'outfit' ? '季节 / 分类：' : '脸部 / 造型分区：'}
        </span>
        {activePrimary.map((opt) => (
          <button key={opt.key} type="button" onClick={() => onPrimaryChange(opt.key)} className={pillCls(primaryFilter === opt.key)}>
            <span>{opt.label}</span>
            {opt.count !== undefined && <span className="font-mono text-[10px] opacity-70">{opt.count}</span>}
          </button>
        ))}
      </div>

      {kind === 'outfit' && (
        <>
          {secondaryOptions && secondaryOptions.length > 1 && (
            <div className="flex flex-wrap items-center gap-1.5 border-t border-[var(--border-subtle)] pt-2">
              <span className="mr-1 text-[11px] text-[var(--text-muted)]">部位 / 单品：</span>
              {secondaryOptions.map((g) => (
                <button key={g.key} type="button" onClick={() => onSecondaryChange(g.key)} className={pillCls(secondaryFilter === g.key)}>
                  <span>{g.label}</span>
                  {g.count !== undefined && <span className="font-mono text-[10px] opacity-70">{g.count}</span>}
                </button>
              ))}
            </div>
          )}
          <div className="flex flex-wrap items-center gap-1.5 border-t border-[var(--border-subtle)] pt-2">
            <span className="mr-1 text-[11px] text-[var(--text-muted)]">22 色系：</span>
            <button type="button" onClick={() => onColorChange('全部')} className={pillCls(colorFilter === '全部')}>全部</button>
            {(colorOptions && colorOptions.length > 0 ? colorOptions : COSTUME_COLORS_22.map((c) => ({ key: c.key, label: c.label }))).map((c) => {
              const dot = COSTUME_COLORS_22.find((x) => x.key === c.key || x.label === c.label)?.hex;
              return (
                <button key={c.key} type="button" onClick={() => onColorChange(c.key)} className={pillCls(colorFilter === c.key)}>
                  {dot && <span className="h-2.5 w-2.5 rounded-full border border-[var(--border-strong)]" style={{ backgroundColor: dot }} />}
                  <span>{c.label}</span>
                </button>
              );
            })}
          </div>
        </>
      )}

      {kind === 'portrait' && (
        <div className="flex flex-wrap items-center gap-3 border-t border-[var(--border-subtle)] pt-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="text-[11px] text-[var(--text-muted)]">发型：</span>
            {activeSecondary.map((h) => (
              <button key={h.key} type="button" onClick={() => onSecondaryChange(h.key)} className={pillCls(secondaryFilter === h.key)}>
                <span>{h.label}</span>
                {h.count !== undefined && <span className="font-mono text-[10px] opacity-70">{h.count}</span>}
              </button>
            ))}
          </div>
          {sourceMode === 'workspace' && (
            <div className="flex items-center gap-1.5">
              <span className="text-[11px] text-[var(--text-muted)]">性别：</span>
              {(genderOptions && genderOptions.length > 1 ? genderOptions : PORTRAIT_GENDERS).map((g) => (
                <button key={g} type="button" onClick={() => onGenderChange(g)} className={pillCls(genderFilter === g)}>{g}</button>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
