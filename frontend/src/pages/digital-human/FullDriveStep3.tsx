import React from 'react';
import { Loader2, Plus, Sparkles, Trash2 } from 'lucide-react';
import {
  LOCAL_LIVING_ENGINES,
  MOTION_PROMPT_PRESETS,
  type FramingMode,
  type LocalLivingEngine,
  type TimelineCue,
} from './types';
import { MotionTemplatePicker } from './MotionTemplatePicker';

export type FullDriveVisibleBody = 'full_body' | 'head_shoulders' | 'upper_body' | 'upper_body_hands';

interface FullDriveStep3Props {
  driverEngine: LocalLivingEngine;
  onDriverEngineChange: (e: LocalLivingEngine) => void;
  resolution: '720p' | '1080p' | '2k';
  onResolutionChange: (r: '720p' | '1080p' | '2k') => void;
  visibleBody: FullDriveVisibleBody;
  onVisibleBodyChange: (v: FullDriveVisibleBody) => void;
  framing: FramingMode;
  onFramingChange: (f: FramingMode) => void;
  motionTemplateId: string;
  onMotionTemplateChange: (id: string, promptHint?: string) => void;
  performancePrompt: string;
  onPerformancePromptChange: (p: string) => void;
  motionMode: 'auto' | 'timeline';
  onMotionModeChange: (m: 'auto' | 'timeline') => void;
  timeline: TimelineCue[];
  onTimelineChange: (next: TimelineCue[]) => void;
  summary?: {
    avatarName: string;
    voiceLabel: string;
    scriptText: string;
  };
  submitting: boolean;
  error: string | null;
  onSubmit: () => void;
}

export const FullDriveStep3: React.FC<FullDriveStep3Props> = ({
  driverEngine,
  onDriverEngineChange,
  resolution,
  onResolutionChange,
  visibleBody,
  onVisibleBodyChange,
  framing,
  onFramingChange,
  motionTemplateId,
  onMotionTemplateChange,
  performancePrompt,
  onPerformancePromptChange,
  motionMode,
  onMotionModeChange,
  timeline,
  onTimelineChange,
  summary,
  submitting,
  error,
  onSubmit,
}) => {
  const addCue = () => {
    const lastEnd = timeline.length > 0 ? timeline[timeline.length - 1].end_sec : 0;
    onTimelineChange([
      ...timeline,
      { id: `cue_${Date.now()}`, start_sec: lastEnd, end_sec: lastEnd + 4, action: '自然微笑并配合手势讲解核心亮点' },
    ]);
  };

  const updateCue = (id: string, patch: Partial<TimelineCue>) => {
    onTimelineChange(timeline.map((c) => (c.id === id ? { ...c, ...patch } : c)));
  };

  const removeCue = (id: string) => {
    onTimelineChange(timeline.filter((c) => c.id !== id));
  };

  const hasInvalidCue = motionMode === 'timeline' && timeline.some((c, i) => {
    if (!Number.isInteger(c.start_sec) || !Number.isInteger(c.end_sec) || c.end_sec <= c.start_sec) return true;
    if (i > 0 && c.start_sec < timeline[i - 1].end_sec) return true;
    return false;
  });

  return (
    <div className="space-y-5">
      <div>
        <label className="mb-2 block text-xs font-medium text-[var(--text-secondary)]">本地活体驱动引擎</label>
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          {LOCAL_LIVING_ENGINES.map((eng) => {
            const active = driverEngine === eng.id;
            return (
              <button
                key={eng.id}
                type="button"
                onClick={() => onDriverEngineChange(eng.id)}
                className={`rounded-xl border px-3.5 py-2.5 text-left transition-colors ${
                  active
                    ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--avatar-border)]'
                }`}
              >
                <div className={`text-xs font-semibold ${active ? 'text-[var(--avatar-accent)]' : 'text-[var(--text-primary)]'}`}>
                  {eng.label}
                </div>
                <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">{eng.desc}</div>
              </button>
            );
          })}
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div>
          <label className="mb-2 block text-xs font-medium text-[var(--text-secondary)]">输出画质规格</label>
          <div className="grid grid-cols-3 gap-2">
            {([['720p', '720P 极速'], ['1080p', '1080P 高清'], ['2k', '2K 旗舰']] as const).map(([v, lbl]) => (
              <button
                key={v}
                type="button"
                onClick={() => onResolutionChange(v)}
                className={`rounded-xl border py-2.5 text-xs font-semibold transition-colors ${
                  resolution === v
                    ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                }`}
              >
                {lbl}
              </button>
            ))}
          </div>
        </div>

        <div>
          <label className="mb-2 block text-xs font-medium text-[var(--text-secondary)]">景别与可见部位构图</label>
          <div className="grid grid-cols-3 gap-2">
            {([
              ['full_body', 'full_body', '全身站姿动作'],
              ['half_body', 'upper_body_hands', '半身含双手'],
              ['portrait', 'head_shoulders', '头肩特写'],
            ] as const).map(([fr, vb, lbl]) => {
              const active = framing === fr || visibleBody === vb;
              return (
                <button
                  key={fr}
                  type="button"
                  onClick={() => {
                    onFramingChange(fr);
                    onVisibleBodyChange(vb);
                  }}
                  className={`rounded-xl border py-2.5 text-xs font-medium transition-colors ${
                    active
                      ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                  }`}
                >
                  {lbl}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      <div>
        <div className="mb-2 flex items-center justify-between">
          <label className="text-xs font-medium text-[var(--text-secondary)]">动作驱动编排</label>
          <div className="inline-flex rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] p-0.5">
            <button
              type="button"
              onClick={() => onMotionModeChange('auto')}
              className={`rounded-lg px-3 py-1 text-xs font-medium ${motionMode === 'auto' ? 'bg-[var(--avatar-accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
            >
              自动智能动作
            </button>
            <button
              type="button"
              onClick={() => onMotionModeChange('timeline')}
              className={`rounded-lg px-3 py-1 text-xs font-medium ${motionMode === 'timeline' ? 'bg-[var(--avatar-accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
            >
              自定义整秒时间轴
            </button>
          </div>
        </div>

        {motionMode === 'auto' ? (
          <div className="space-y-3 rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] px-4 py-3 text-xs leading-relaxed text-[var(--text-secondary)]">
            <div>
              未配置外部云端密钥时，默认自动采用本地 <strong className="font-semibold text-[var(--avatar-accent)]">Wan2.2-S2V-14B</strong> 全身活体数字人引擎（支持全身/半身手势、身体重心律动与可选姿态迁移）。
            </div>
            <div className="flex flex-wrap gap-1.5">
              {MOTION_PROMPT_PRESETS.map((preset) => (
                <button
                  key={preset.id}
                  type="button"
                  onClick={() => onPerformancePromptChange(preset.prompt)}
                  className="rounded-lg border border-[var(--avatar-border)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] text-[var(--text-primary)] hover:border-[var(--avatar-accent)]"
                >
                  + {preset.label}
                </button>
              ))}
            </div>
            <input
              type="text"
              value={performancePrompt}
              onChange={(e) => onPerformancePromptChange(e.target.value)}
              placeholder="可选：补充肢体手势提示词，或从下方选择动作姿态模板..."
              className="studio-input w-full rounded-xl px-3 py-1.5 text-xs"
            />
          </div>
        ) : (
          <div className="space-y-2.5 rounded-2xl border border-[var(--avatar-border)] bg-[var(--bg-elevated)] p-3.5">
            {timeline.map((cue, idx) => (
              <div key={cue.id} className="flex flex-wrap items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5">
                <span className="font-mono text-[11px] font-semibold text-[var(--avatar-accent)]">#{idx + 1}</span>
                <input
                  type="number"
                  min={0}
                  step={1}
                  value={cue.start_sec}
                  onChange={(e) => updateCue(cue.id, { start_sec: Math.max(0, Math.round(Number(e.target.value))) })}
                  className="studio-input w-16 rounded-lg px-2 py-1 font-mono text-xs"
                />
                <span className="text-xs text-[var(--text-muted)]">s —</span>
                <input
                  type="number"
                  min={1}
                  step={1}
                  value={cue.end_sec}
                  onChange={(e) => updateCue(cue.id, { end_sec: Math.max(1, Math.round(Number(e.target.value))) })}
                  className="studio-input w-16 rounded-lg px-2 py-1 font-mono text-xs"
                />
                <span className="text-xs text-[var(--text-muted)]">s</span>
                <input
                  type="text"
                  value={cue.action}
                  onChange={(e) => updateCue(cue.id, { action: e.target.value })}
                  placeholder="描述该整秒区间的表情与手势动作..."
                  className="studio-input min-w-[180px] flex-1 rounded-lg px-2.5 py-1 text-xs"
                />
                <button type="button" onClick={() => removeCue(cue.id)} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--status-err)]">
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            ))}
            <button type="button" onClick={addCue} className="inline-flex items-center gap-1.5 rounded-xl border border-dashed border-[var(--avatar-border)] px-3 py-1.5 text-xs font-medium text-[var(--avatar-accent)] hover:bg-[var(--avatar-surface)]">
              <Plus className="h-3.5 w-3.5" />
              <span>新增整秒动作片段</span>
            </button>
            {hasInvalidCue && (
              <p className="text-xs text-[var(--status-err)]">请确保每个时间轴片段均为递增整秒、结束秒大于起始秒且无区间重叠。</p>
            )}
          </div>
        )}
      </div>

      {driverEngine === 'wan22_s2v' && (
        <MotionTemplatePicker value={motionTemplateId} onChange={onMotionTemplateChange} purple />
      )}

      {summary && (
        <div
          data-testid="full-drive-submit-summary"
          className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs"
        >
          <span className="rounded-md bg-[var(--avatar-surface)] px-2 py-0.5 font-medium text-[var(--avatar-accent)]">
            形象：{summary.avatarName}
          </span>
          <span className="text-[var(--text-muted)]">·</span>
          <span className="font-medium text-[var(--text-primary)]">音色：{summary.voiceLabel}</span>
          <span className="text-[var(--text-muted)]">·</span>
          {summary.scriptText ? (
            <span className="min-w-0 flex-1 truncate text-[var(--text-secondary)]" title={summary.scriptText}>
              文案：「{summary.scriptText.slice(0, 24)}{summary.scriptText.length > 24 ? '…' : ''}」
              <span className="ml-1 font-mono text-[11px] text-[var(--text-muted)]">（共 {summary.scriptText.length} 字）</span>
            </span>
          ) : (
            <span className="font-medium text-[var(--status-warn)]">尚未填写口播文案（请返回第 2 步补充）</span>
          )}
        </div>
      )}

      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3.5 py-2.5 text-xs text-[var(--status-err)]">{error}</div>}

      <button
        type="button"
        disabled={submitting || hasInvalidCue}
        onClick={onSubmit}
        className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--avatar-accent)] py-3 text-xs font-semibold text-[var(--accent-fg)] shadow-sm transition-opacity hover:opacity-90 disabled:opacity-45"
      >
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>{submitting ? '正在提交全驱数字人渲染任务...' : '立即提交全驱数字人生产任务'}</span>
      </button>
    </div>
  );
};
