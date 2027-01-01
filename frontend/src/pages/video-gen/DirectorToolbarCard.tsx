import React, { useState } from 'react';
import { DIRECTOR_MODES, DIRECTOR_WORKFLOWS } from './constants';
import { DirectorAdvancedPanel } from './DirectorAdvancedPanel';
import type {
  DirectorAdvancedParams,
  DirectorEnhancements,
  DirectorMode,
  DirectorWorkflowId,
} from './types';

interface DirectorToolbarCardProps {
  title: string;
  mode: DirectorMode;
  workflowId: DirectorWorkflowId;
  aspectRatio: string;
  enhancements: DirectorEnhancements;
  advanced: DirectorAdvancedParams;
  onTitleChange: (v: string) => void;
  onModeChange: (m: DirectorMode) => void;
  onWorkflowChange: (w: DirectorWorkflowId) => void;
  onAspectRatioChange: (r: string) => void;
  onEnhancementsChange: (patch: Partial<DirectorEnhancements>) => void;
  onAdvancedChange: (patch: Partial<DirectorAdvancedParams>) => void;
}

/** 导演台顶部核心配置卡片：6 模式 + 5 工作流 + 随机种子 + 节点参数与新版导演台增强 */
export const DirectorToolbarCard: React.FC<DirectorToolbarCardProps> = ({
  title,
  mode,
  workflowId,
  aspectRatio,
  enhancements,
  advanced,
  onTitleChange,
  onModeChange,
  onWorkflowChange,
  onAspectRatioChange,
  onEnhancementsChange,
  onAdvancedChange,
}) => {
  const [advancedOpen, setAdvancedOpen] = useState(false);

  return (
    <div className="studio-card space-y-4 rounded-2xl p-4">
      <div className="flex flex-wrap items-center gap-2.5">
        <input
          value={title}
          onChange={(e) => onTitleChange(e.target.value)}
          placeholder="导演台项目标题（如：新品发布会 30s 多镜头宣传片）"
          className="studio-input min-w-[220px] flex-1 rounded-xl px-3 py-2 text-xs font-medium"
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
        <label className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-1.5 text-xs">
          <span className="text-[11px] text-[var(--text-muted)]">Seed</span>
          <input
            value={advanced.seed}
            onChange={(e) => onAdvancedChange({ seed: e.target.value })}
            className="w-16 bg-transparent font-mono text-xs text-[var(--text-primary)] outline-none"
          />
        </label>
      </div>

      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6 xl:grid-cols-3 2xl:grid-cols-6">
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

      <DirectorAdvancedPanel
        open={advancedOpen}
        mode={mode}
        enhancements={enhancements}
        advanced={advanced}
        onToggleOpen={() => setAdvancedOpen((o) => !o)}
        onEnhancementsChange={onEnhancementsChange}
        onAdvancedChange={onAdvancedChange}
      />
    </div>
  );
};
