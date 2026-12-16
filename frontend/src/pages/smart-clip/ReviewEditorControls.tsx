import React from 'react';
import { Crop, Plus, Sliders, Trash2, Volume2 } from 'lucide-react';
import type { AudioBalanceConfig, FramingMode, SubtitleCue } from './types';

interface ReviewEditorControlsProps {
  cues: SubtitleCue[];
  onChangeCues: (next: SubtitleCue[]) => void;
  framing: FramingMode;
  onChangeFraming: (next: FramingMode) => void;
  audio: AudioBalanceConfig;
  onChangeAudio: (next: AudioBalanceConfig) => void;
  onSeekSec: (sec: number) => void;
}

const FRAMING_OPTIONS: { id: FramingMode; label: string; desc: string }[] = [
  { id: 'keep_full', label: '保留全画幅', desc: '原始构图不裁切' },
  { id: 'crop_fill', label: '居中填充', desc: '满屏裁切适配竖屏' },
  { id: 'face_track', label: '人脸追踪', desc: '动态居中锁定主讲人' },
  { id: 'dual_split', label: '双人分屏', desc: '访谈双视角上下/左右构图' },
];

export const ReviewEditorControls: React.FC<ReviewEditorControlsProps> = ({
  cues,
  onChangeCues,
  framing,
  onChangeFraming,
  audio,
  onChangeAudio,
  onSeekSec,
}) => {
  const updateCue = (id: string, patch: Partial<SubtitleCue>) => {
    onChangeCues(cues.map((c) => (c.id === id ? { ...c, ...patch } : c)));
  };

  const addCue = () => {
    const last = cues[cues.length - 1];
    const start = last ? Number(last.end_sec.toFixed(1)) : 0;
    onChangeCues([
      ...cues,
      { id: `cue_${Date.now()}`, start_sec: start, end_sec: Number((start + 3.5).toFixed(1)), text: '新增字幕句...' },
    ]);
  };

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
        <div className="mb-2.5 flex items-center justify-between">
          <span className="text-xs font-semibold text-[var(--text-primary)]">逐句字幕纠错（点击时间轴跳转试听）</span>
          <button type="button" onClick={addCue} className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">
            <Plus className="h-3 w-3" />插句
          </button>
        </div>
        <div className="max-h-56 space-y-2 overflow-y-auto pr-1">
          {cues.map((cue) => (
            <div key={cue.id} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2">
              <div className="mb-1.5 flex items-center justify-between gap-2 text-[11px]">
                <div className="flex items-center gap-1.5 font-mono">
                  <button type="button" onClick={() => onSeekSec(cue.start_sec)} className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 text-[var(--accent)] hover:opacity-80">
                    {cue.start_sec.toFixed(1)}s
                  </button>
                  <span className="text-[var(--text-muted)]">→</span>
                  <input
                    type="number"
                    step={0.1}
                    value={cue.end_sec}
                    onChange={(e) => updateCue(cue.id, { end_sec: Number(e.target.value) })}
                    className="studio-input w-16 rounded px-1.5 py-0.5 font-mono text-[11px]"
                  />
                  <span className="text-[var(--text-muted)]">s</span>
                </div>
                <button type="button" onClick={() => onChangeCues(cues.filter((c) => c.id !== cue.id))} className="text-[var(--text-muted)] hover:text-[var(--status-err)]">
                  <Trash2 className="h-3 w-3" />
                </button>
              </div>
              <textarea
                rows={2}
                value={cue.text}
                onChange={(e) => updateCue(cue.id, { text: e.target.value })}
                className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs leading-relaxed"
              />
            </div>
          ))}
        </div>
      </div>

      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
        <div className="mb-2 flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
          <Crop className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>构图策略</span>
        </div>
        <div className="grid grid-cols-2 gap-2">
          {FRAMING_OPTIONS.map((opt) => (
            <button
              key={opt.id}
              type="button"
              onClick={() => onChangeFraming(opt.id)}
              className={`rounded-lg border p-2 text-left transition-colors ${
                framing === opt.id
                  ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] hover:border-[var(--border-strong)]'
              }`}
            >
              <div className="text-xs font-medium text-[var(--text-primary)]">{opt.label}</div>
              <div className="text-[10px] text-[var(--text-muted)]">{opt.desc}</div>
            </button>
          ))}
        </div>
      </div>

      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
        <div className="mb-2.5 flex items-center justify-between text-xs font-semibold text-[var(--text-primary)]">
          <span className="inline-flex items-center gap-1.5"><Volume2 className="h-3.5 w-3.5 text-[var(--accent)]" />音量平衡与响度标准</span>
          <span className="inline-flex items-center gap-1 font-mono text-[11px] text-[var(--text-muted)]">
            <Sliders className="h-3 w-3" />{audio.normalize_lufs} LUFS
          </span>
        </div>
        <div className="space-y-2.5 text-xs">
          {([
            ['voice_gain_db', '人声主轨增益', -12, 12],
            ['bgm_gain_db', 'BGM 背景音乐压低', -30, 0],
            ['sfx_gain_db', '动效 / 转场音效', -24, 6],
          ] as const).map(([key, label, min, max]) => (
            <label key={key} className="block space-y-1">
              <div className="flex justify-between text-[11px]">
                <span className="text-[var(--text-secondary)]">{label}</span>
                <span className="font-mono text-[var(--text-primary)]">{audio[key] > 0 ? `+${audio[key]}` : audio[key]} dB</span>
              </div>
              <input
                type="range"
                min={min}
                max={max}
                step={0.5}
                value={audio[key]}
                onChange={(e) => onChangeAudio({ ...audio, [key]: Number(e.target.value) })}
                className="w-full accent-[var(--accent)]"
              />
            </label>
          ))}
        </div>
      </div>
    </div>
  );
};
