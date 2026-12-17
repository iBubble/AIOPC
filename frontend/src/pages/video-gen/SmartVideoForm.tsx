import React from 'react';
import { Clapperboard, Loader2, Sparkles } from 'lucide-react';
import { AtMentionComposer } from '@/components/common/AtMentionComposer';
import type { MentionOption } from '@/types/api';
import { H3_STEP_PRESETS, H3_VIDEO_LORAS, SMART_VIDEO_MODES } from './constants';
import { SmartVideoFramePicker } from './SmartVideoFramePicker';
import type { SmartVideoFormState } from './types';

interface SmartVideoFormProps {
  form: SmartVideoFormState;
  mentionOptions: MentionOption[];
  submitting: boolean;
  errorMsg: string | null;
  onChange: (patch: Partial<SmartVideoFormState>) => void;
  onSubmit: () => void;
}

/** 智能视频生成参数工作台：3 模式 + MiniMax-H3 本地 Turbo/LoRA 或外部 API */
export const SmartVideoForm: React.FC<SmartVideoFormProps> = ({
  form,
  mentionOptions,
  submitting,
  errorMsg,
  onChange,
  onSubmit,
}) => {
  const activeLora = H3_VIDEO_LORAS.find((l) => l.id === form.loraId) ?? null;

  return (
    <div className="studio-card space-y-4 rounded-2xl p-5">
      {/* 模式切换 */}
      <div className="grid grid-cols-3 gap-2">
        {SMART_VIDEO_MODES.map((m) => (
          <button
            key={m.id}
            type="button"
            onClick={() => {
              const currPreset = H3_STEP_PRESETS.find((p) => p.id === form.stepPreset);
              const nextPreset =
                currPreset && currPreset.supportedModes.includes(m.id)
                  ? form.stepPreset
                  : m.id === 'fl2va'
                    ? 'turbo_4'
                    : m.id === 'ref2va'
                      ? 'turbo_8'
                      : 'std_28';
              onChange({ mode: m.id, stepPreset: nextPreset });
            }}
            className={`rounded-xl border p-2.5 text-left transition-colors ${
              form.mode === m.id
                ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
            }`}
          >
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold text-[var(--text-primary)]">{m.label}</span>
              <span className="font-mono text-[10px] text-[var(--accent)]">{m.badge}</span>
            </div>
            <p className="mt-0.5 text-[10px] text-[var(--text-muted)]">{m.desc}</p>
          </button>
        ))}
      </div>

      {/* 首尾帧 / 多图参考 */}
      <SmartVideoFramePicker
        mode={form.mode}
        firstFrame={form.firstFrame}
        lastFrame={form.lastFrame}
        refImages={form.refImages}
        onFirstFrame={(firstFrame) => onChange({ firstFrame })}
        onLastFrame={(lastFrame) => onChange({ lastFrame })}
        onRefImages={(refImages) => onChange({ refImages })}
      />

      {/* 引擎与步数 / LoRA */}
      <div className="space-y-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-xs font-semibold text-[var(--text-primary)]">推理引擎通道</span>
          <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-0.5 text-xs">
            <button
              type="button"
              onClick={() => onChange({ engine: 'minimax_h3_local' })}
              className={`rounded-md px-2.5 py-1 font-medium ${
                form.engine === 'minimax_h3_local' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
              }`}
            >
              MiniMax-H3 本地
            </button>
            <button
              type="button"
              onClick={() => onChange({ engine: 'external_video_api' })}
              className={`rounded-md px-2.5 py-1 font-medium ${
                form.engine === 'external_video_api' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
              }`}
            >
              外部视频 API
            </button>
          </div>
        </div>

        {form.engine === 'minimax_h3_local' ? (
          <>
            <div className="grid grid-cols-3 gap-1.5">
              {H3_STEP_PRESETS.map((p) => {
                const supported = p.supportedModes.includes(form.mode);
                return (
                  <button
                    key={p.id}
                    type="button"
                    disabled={!supported}
                    onClick={() => supported && onChange({ stepPreset: p.id })}
                    title={supported ? p.note : '当前生成模式不支持此 Turbo 档位'}
                    className={`rounded-lg border px-2 py-1.5 text-left transition-opacity ${
                      form.stepPreset === p.id && supported
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-surface)]'
                    } ${!supported ? 'cursor-not-allowed opacity-45' : ''}`}
                  >
                    <div className="text-[11px] font-semibold text-[var(--text-primary)]">{p.label}</div>
                    <div className="text-[10px] text-[var(--text-muted)]">
                      {supported ? p.note : '仅限对应模式'}
                    </div>
                  </button>
                );
              })}
            </div>

            <div className="space-y-2 border-t border-[var(--border-subtle)] pt-2.5">
              <div className="flex items-center justify-between text-[11px]">
                <span className="font-medium text-[var(--text-secondary)]">运镜与写实 LoRA（4 款实测）</span>
                {activeLora && (
                  <span className="font-mono text-[var(--accent)]">权重 {form.loraScale.toFixed(2)}</span>
                )}
              </div>
              <div className="grid grid-cols-2 gap-1.5">
                {H3_VIDEO_LORAS.map((lora) => {
                  const active = form.loraId === lora.id;
                  return (
                    <button
                      key={lora.id}
                      type="button"
                      onClick={() =>
                        onChange(active ? { loraId: '', loraScale: 1.0 } : { loraId: lora.id, loraScale: lora.defaultScale })
                      }
                      className={`rounded-lg border px-2.5 py-1.5 text-left ${
                        active ? 'border-[var(--accent)] bg-[var(--accent-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-surface)]'
                      }`}
                    >
                      <div className="text-[11px] font-semibold text-[var(--text-primary)]">{lora.label}</div>
                      <div className="truncate text-[10px] text-[var(--text-muted)]">{lora.desc}</div>
                    </button>
                  );
                })}
              </div>
              {activeLora && (
                <input
                  type="range"
                  min={activeLora.min}
                  max={activeLora.max}
                  step={0.05}
                  value={form.loraScale}
                  onChange={(e) => onChange({ loraScale: Number(e.target.value) })}
                  className="h-1.5 w-full cursor-pointer accent-[var(--accent)]"
                />
              )}
            </div>
          </>
        ) : (
          <input
            value={form.externalModel}
            onChange={(e) => onChange({ externalModel: e.target.value })}
            placeholder="外部 API 模型标识（默认读取 API 接入 video_api 卡片）"
            className="studio-input w-full rounded-lg px-3 py-2 text-xs"
          />
        )}
      </div>

      {/* 时长 / 画幅 / 帧率 / 原生音效 */}
      <div className="grid grid-cols-2 gap-2.5 text-xs sm:grid-cols-4">
        <label className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">时长（秒）</span>
          <select
            value={form.duration}
            onChange={(e) => onChange({ duration: Number(e.target.value) })}
            className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
          >
            {[4, 5, 6, 8, 10].map((s) => <option key={s} value={s}>{s} 秒</option>)}
          </select>
        </label>
        <label className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">画幅比例</span>
          <select
            value={form.aspectRatio}
            onChange={(e) => onChange({ aspectRatio: e.target.value as SmartVideoFormState['aspectRatio'] })}
            className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
          >
            {(['16:9', '9:16', '1:1', '4:3', '3:4'] as const).map((r) => <option key={r} value={r}>{r}</option>)}
          </select>
        </label>
        <label className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">输出帧率</span>
          <select
            value={form.fps}
            onChange={(e) => onChange({ fps: Number(e.target.value) })}
            className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
          >
            {[24, 25, 30].map((f) => <option key={f} value={f}>{f} fps</option>)}
          </select>
        </label>
        <label className="flex cursor-pointer items-center gap-2 self-end rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5">
          <input
            type="checkbox"
            checked={form.generateSound}
            onChange={(e) => onChange({ generateSound: e.target.checked })}
            className="accent-[var(--accent)]"
          />
          <span className="text-[11px] font-medium text-[var(--text-primary)]">原生音效</span>
        </label>
      </div>

      {/* 提示词 */}
      <AtMentionComposer
        rows={3}
        value={form.prompt}
        options={mentionOptions}
        onChange={(prompt) => onChange({ prompt })}
        placeholder="输入镜头动作、运镜轨迹与环境音效，键入 @ 引用角色或资产..."
      />

      {errorMsg && <p className="text-xs text-[var(--status-err)]">{errorMsg}</p>}

      <button
        type="button"
        disabled={submitting || !form.prompt.trim()}
        onClick={onSubmit}
        className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-sm font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Clapperboard className="h-4 w-4" />}
        <span>提交视频渲染任务</span>
        <Sparkles className="h-3.5 w-3.5 opacity-80" />
      </button>
    </div>
  );
};
