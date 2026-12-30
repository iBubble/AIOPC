import React from 'react';
import { H3_STEP_PRESETS, H3_VIDEO_LORAS } from './constants';
import type { SmartVideoFormState } from './types';

interface SmartVideoEnginePanelProps {
  form: SmartVideoFormState;
  onChange: (patch: Partial<SmartVideoFormState>) => void;
}

/** 推理引擎、Turbo 步数档位、预览短边与 4 款 LoRA 控制面板 */
export const SmartVideoEnginePanel: React.FC<SmartVideoEnginePanelProps> = ({ form, onChange }) => {
  const activeLora = H3_VIDEO_LORAS.find((l) => l.id === form.loraId) ?? null;

  return (
    <div className="space-y-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs font-semibold text-[var(--text-primary)]">推理引擎通道（Local-First）</span>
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
                  <div className="text-[10px] text-[var(--text-muted)]">{supported ? p.note : '仅限对应模式'}</div>
                </button>
              );
            })}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2 text-[11px]">
            <span className="font-medium text-[var(--text-secondary)]">输出画布短边档位</span>
            <div className="flex gap-1">
              {([
                { v: 512 as const, label: '512 极速' },
                { v: 544 as const, label: '544 预览' },
                { v: 768 as const, label: '768 高清' },
                { v: 0 as const, label: '默认' },
              ]).map((opt) => (
                <button
                  key={opt.v}
                  type="button"
                  onClick={() => onChange({ shortEdge: opt.v })}
                  className={`rounded-md border px-2 py-0.5 font-mono text-[10px] ${
                    form.shortEdge === opt.v
                      ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)]'
                  }`}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          <div className="space-y-2 border-t border-[var(--border-subtle)] pt-2.5">
            <div className="flex items-center justify-between text-[11px]">
              <span className="font-medium text-[var(--text-secondary)]">运镜与写实 LoRA（4 款实测）</span>
              {activeLora && <span className="font-mono text-[var(--accent)]">权重 {form.loraScale.toFixed(2)}</span>}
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
  );
};
