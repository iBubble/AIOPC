import React from 'react';
import { Sliders } from 'lucide-react';
import { DIRECTOR_MODES, DIRECTOR_WORKFLOWS } from './constants';
import type { DirectorEnhancements, DirectorMode, DirectorWorkflowId } from './types';

interface DirectorToolbarCardProps {
  title: string;
  mode: DirectorMode;
  workflowId: DirectorWorkflowId;
  aspectRatio: string;
  enhancements: DirectorEnhancements;
  onTitleChange: (v: string) => void;
  onModeChange: (m: DirectorMode) => void;
  onWorkflowChange: (w: DirectorWorkflowId) => void;
  onAspectRatioChange: (r: string) => void;
  onEnhancementsChange: (patch: Partial<DirectorEnhancements>) => void;
}

const ENHANCE_ITEMS: { key: keyof DirectorEnhancements; label: string }[] = [
  { key: 'qualityEnhance', label: '画质增强' },
  { key: 'audioSync', label: '音画同步' },
  { key: 'deflicker', label: '时序去闪烁' },
  { key: 'antiCrop', label: '主体防裁切' },
];

/** 导演台顶部核心配置卡片：6 模式切换 + 5 工作流方案 + 4 增强开关 */
export const DirectorToolbarCard: React.FC<DirectorToolbarCardProps> = ({
  title,
  mode,
  workflowId,
  aspectRatio,
  enhancements,
  onTitleChange,
  onModeChange,
  onWorkflowChange,
  onAspectRatioChange,
  onEnhancementsChange,
}) => (
  <div className="studio-card space-y-4 rounded-2xl p-4">
    <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
      <div className="flex flex-1 flex-wrap items-center gap-2.5">
        <input
          value={title}
          onChange={(e) => onTitleChange(e.target.value)}
          placeholder="导演台项目标题（如：新品发布会 30s 多镜头宣传片）"
          className="studio-input min-w-[240px] flex-1 rounded-xl px-3 py-2 text-xs font-medium"
        />
        <select
          value={aspectRatio}
          onChange={(e) => onAspectRatioChange(e.target.value)}
          className="studio-input rounded-xl px-3 py-2 font-mono text-xs"
        >
          {['16:9', '9:16', '1:1', '4:3', '3:4'].map((r) => (
            <option key={r} value={r}>画幅 {r}</option>
          ))}
        </select>
        <select
          value={workflowId}
          onChange={(e) => onWorkflowChange(e.target.value as DirectorWorkflowId)}
          className="studio-input rounded-xl px-3 py-2 text-xs font-medium"
        >
          {DIRECTOR_WORKFLOWS.map((w) => (
            <option key={w.id} value={w.id}>{w.name}</option>
          ))}
        </select>
      </div>
    </div>

    {/* 6 模式切换 */}
    <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
      {DIRECTOR_MODES.map((m) => (
        <button
          key={m.id}
          type="button"
          onClick={() => onModeChange(m.id)}
          className={`rounded-xl border px-3 py-2 text-left transition-colors ${
            mode === m.id
              ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
              : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
          }`}
        >
          <div className="font-mono text-xs font-semibold text-[var(--text-primary)]">{m.label}</div>
          <div className="mt-0.5 truncate text-[10px] text-[var(--text-muted)]">{m.desc}</div>
        </button>
      ))}
    </div>

    {/* 增强开关 */}
    <div className="flex flex-wrap items-center gap-2 border-t border-[var(--border-subtle)] pt-3">
      <span className="inline-flex items-center gap-1 text-xs font-medium text-[var(--text-secondary)]">
        <Sliders className="h-3.5 w-3.5 text-[var(--accent)]" />
        <span>增强引擎开关：</span>
      </span>
      {ENHANCE_ITEMS.map((item) => {
        const active = enhancements[item.key];
        return (
          <button
            key={item.key}
            type="button"
            onClick={() => onEnhancementsChange({ [item.key]: !active })}
            className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
              active
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-muted)]'
            }`}
          >
            {active ? '✓ ' : ''}{item.label}
          </button>
        );
      })}
    </div>
  </div>
);
