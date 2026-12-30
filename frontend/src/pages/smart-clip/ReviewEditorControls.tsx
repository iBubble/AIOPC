import React, { useState } from 'react';
import { AlertTriangle, Crop, Plus, Sliders, Sparkles, Trash2, Volume2 } from 'lucide-react';
import {
  FRAMING_OPTIONS_V2,
  type AudioBalanceConfigV2,
  type CandidateRangeItem,
  type FramingModeV2,
  type SubtitleCueV2,
  type WordTimestampToken,
} from './typesV2';

interface ReviewEditorControlsProps {
  cues: SubtitleCueV2[];
  onChangeCues: (next: SubtitleCueV2[]) => void;
  framing: FramingModeV2;
  onChangeFraming: (next: FramingModeV2) => void;
  activeRange: CandidateRangeItem | null;
  onChangeActiveRange: (patch: Partial<CandidateRangeItem>) => void;
  audio: AudioBalanceConfigV2;
  onChangeAudio: (next: AudioBalanceConfigV2) => void;
  extraRiskWords?: string[];
  extraHighlightWords?: string[];
  onSeekSec: (sec: number) => void;
}

function buildEditableWords(cue: SubtitleCueV2): WordTimestampToken[] {
  if (Array.isArray(cue.words) && cue.words.length > 0) {
    return cue.words;
  }
  const tokens = cue.text.match(/[\u4e00-\u9fff]{1,2}|[A-Za-z0-9_.'-]+|\s+|[^\sA-Za-z0-9_\u4e00-\u9fff]+/g) ?? [];
  const dur = Math.max(0.1, cue.end_sec - cue.start_sec);
  const step = tokens.length > 0 ? dur / tokens.length : dur;
  const riskSet = new Set((cue.risk_words ?? []).map((r) => r.word.trim()).filter(Boolean));
  const hiSet = new Set((cue.highlight_words ?? []).map((w) => w.trim()).filter(Boolean));
  return tokens
    .filter((tk) => tk.trim().length > 0)
    .map((tk, idx) => ({
      word: tk,
      start_sec: Number((cue.start_sec + idx * step).toFixed(2)),
      end_sec: Number((cue.start_sec + (idx + 1) * step).toFixed(2)),
      is_risk: riskSet.has(tk.trim()),
      is_highlight: hiSet.has(tk.trim()),
    }));
}

function joinWordsText(words: WordTimestampToken[]): string {
  return words.reduce((acc, item, idx) => {
    const w = item.word;
    if (idx === 0) return w;
    const prev = words[idx - 1].word;
    const needSpace = /[A-Za-z0-9]$/.test(prev) && /^[A-Za-z0-9]/.test(w);
    return needSpace ? `${acc} ${w}` : `${acc}${w}`;
  }, '');
}

export const ReviewEditorControls: React.FC<ReviewEditorControlsProps> = ({
  cues,
  onChangeCues,
  framing,
  onChangeFraming,
  activeRange,
  onChangeActiveRange,
  audio,
  onChangeAudio,
  extraRiskWords = [],
  extraHighlightWords = [],
  onSeekSec,
}) => {
  const [editingToken, setEditingToken] = useState<{ cueId: string; wordIdx: number; draft: string } | null>(null);

  const updateCue = (id: string, patch: Partial<SubtitleCueV2>) => {
    onChangeCues(cues.map((c) => (c.id === id ? { ...c, ...patch } : c)));
  };

  const commitWordEdit = (cue: SubtitleCueV2, wordIdx: number, nextText: string) => {
    const words = buildEditableWords(cue);
    const trimmed = nextText.trim();
    const nextWords = trimmed
      ? words.map((w, i) => (i === wordIdx ? { ...w, word: trimmed } : w))
      : words.filter((_, i) => i !== wordIdx);
    updateCue(cue.id, { words: nextWords, text: joinWordsText(nextWords) });
    setEditingToken(null);
  };

  const toggleWordTag = (cue: SubtitleCueV2, wordIdx: number, kind: 'risk' | 'highlight') => {
    const words = buildEditableWords(cue);
    const nextWords = words.map((w, i) => {
      if (i !== wordIdx) return w;
      if (kind === 'risk') return { ...w, is_risk: !w.is_risk, risk_level: !w.is_risk ? 'yellow' : undefined };
      return { ...w, is_highlight: !w.is_highlight };
    });
    updateCue(cue.id, {
      words: nextWords,
      has_risk: nextWords.some((w) => w.is_risk || Boolean(w.risk_level)),
      is_highlight: nextWords.some((w) => w.is_highlight),
    });
  };

  const addCue = () => {
    const last = cues[cues.length - 1];
    const start = last ? Number(last.end_sec.toFixed(1)) : 0;
    onChangeCues([
      ...cues,
      { id: `cue_${Date.now()}`, start_sec: start, end_sec: Number((start + 3.5).toFixed(1)), text: '新增字幕句...' },
    ]);
  };

  const extraRiskSet = new Set(extraRiskWords.map((w) => w.trim()).filter(Boolean));
  const extraHiSet = new Set(extraHighlightWords.map((w) => w.trim()).filter(Boolean));
  const activeRangeFraming = activeRange?.framing_mode ?? framing;
  const activeRangeVolume = activeRange?.volume ?? audio.volume ?? 1;

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
        <div className="mb-2.5 flex items-center justify-between gap-2">
          <div>
            <span className="text-xs font-semibold text-[var(--text-primary)]">高光/风险词字幕与逐词纠错</span>
            <p className="text-[10px] text-[var(--text-muted)]">点击词块可改字纠错，右侧标签可切换高光/风险标记</p>
          </div>
          <button type="button" onClick={addCue} className="inline-flex shrink-0 items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">
            <Plus className="h-3 w-3" />插句
          </button>
        </div>
        <div className="max-h-64 space-y-2.5 overflow-y-auto pr-1">
          {cues.map((cue) => {
            const words = buildEditableWords(cue);
            const hasRisk = Boolean(cue.has_risk || (cue.risk_words && cue.risk_words.length > 0) || words.some((w) => w.is_risk || w.risk_level));
            return (
              <div key={cue.id} className={`rounded-lg border p-2.5 ${hasRisk ? 'border-[var(--status-warn)] bg-[var(--status-warn-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-surface)]'}`}>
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
                    {hasRisk && (
                      <span className="inline-flex items-center gap-0.5 rounded bg-[var(--status-warn-soft)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--status-warn)]">
                        <AlertTriangle className="h-2.5 w-2.5" />风险词
                      </span>
                    )}
                  </div>
                  <button type="button" onClick={() => onChangeCues(cues.filter((c) => c.id !== cue.id))} className="text-[var(--text-muted)] hover:text-[var(--status-err)]">
                    <Trash2 className="h-3 w-3" />
                  </button>
                </div>

                <div className="mb-2 flex flex-wrap gap-1">
                  {words.map((w, wIdx) => {
                    const isEditing = editingToken?.cueId === cue.id && editingToken.wordIdx === wIdx;
                    const isRisk = Boolean(w.is_risk || w.risk_level || extraRiskSet.has(w.word.trim()));
                    const isHi = Boolean(w.is_highlight || extraHiSet.has(w.word.trim()));
                    if (isEditing) {
                      return (
                        <input
                          key={`${cue.id}-w-${wIdx}`}
                          autoFocus
                          value={editingToken.draft}
                          onChange={(e) => setEditingToken({ cueId: cue.id, wordIdx: wIdx, draft: e.target.value })}
                          onBlur={() => commitWordEdit(cue, wIdx, editingToken.draft)}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') commitWordEdit(cue, wIdx, editingToken.draft);
                            if (e.key === 'Escape') setEditingToken(null);
                          }}
                          className="studio-input w-20 rounded px-1.5 py-0.5 text-[11px]"
                        />
                      );
                    }
                    return (
                      <span key={`${cue.id}-w-${wIdx}`} className={`inline-flex items-center gap-0.5 rounded-md border px-1.5 py-0.5 text-[11px] ${isRisk ? 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]' : isHi ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-primary)]'}`}>
                        <button type="button" title="点击纠错该词" onClick={() => setEditingToken({ cueId: cue.id, wordIdx: wIdx, draft: w.word })} className="hover:underline">
                          {w.word}
                        </button>
                        <button type="button" title="标记/取消高光词" onClick={() => toggleWordTag(cue, wIdx, 'highlight')} className="opacity-60 hover:opacity-100">
                          <Sparkles className="h-2.5 w-2.5" />
                        </button>
                        <button type="button" title="标记/取消风险词" onClick={() => toggleWordTag(cue, wIdx, 'risk')} className="opacity-60 hover:opacity-100">
                          <AlertTriangle className="h-2.5 w-2.5" />
                        </button>
                      </span>
                    );
                  })}
                </div>

                <textarea
                  rows={2}
                  value={cue.text}
                  onChange={(e) => updateCue(cue.id, { text: e.target.value, words: undefined })}
                  className="studio-input w-full rounded-lg px-2.5 py-1 text-xs leading-relaxed"
                />
              </div>
            );
          })}
        </div>
      </div>

      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
        <div className="mb-2 flex items-center justify-between gap-2 text-xs font-semibold text-[var(--text-primary)]">
          <span className="inline-flex items-center gap-1.5"><Crop className="h-3.5 w-3.5 text-[var(--accent)]" />构图策略切换（5 模式）</span>
          {activeRange && <span className="font-mono text-[10px] text-[var(--accent)]">作用于：{activeRange.label || activeRange.id}</span>}
        </div>
        <div className="grid grid-cols-2 gap-2">
          {FRAMING_OPTIONS_V2.map((opt) => {
            const active = activeRangeFraming === opt.id;
            return (
              <button
                key={opt.id}
                type="button"
                onClick={() => {
                  onChangeFraming(opt.id);
                  if (activeRange) onChangeActiveRange({ framing_mode: opt.id });
                }}
                className={`rounded-lg border p-2 text-left transition-colors ${active ? 'border-[var(--accent)] bg-[var(--accent-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] hover:border-[var(--border-strong)]'}`}
              >
                <div className="text-xs font-medium text-[var(--text-primary)]">{opt.label}</div>
                <div className="text-[10px] text-[var(--text-muted)]">{opt.desc}</div>
              </button>
            );
          })}
        </div>
      </div>

      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
        <div className="mb-2.5 flex items-center justify-between text-xs font-semibold text-[var(--text-primary)]">
          <span className="inline-flex items-center gap-1.5"><Volume2 className="h-3.5 w-3.5 text-[var(--accent)]" />分段独立音量与响度平衡</span>
          <span className="inline-flex items-center gap-1 font-mono text-[11px] text-[var(--text-muted)]">
            <Sliders className="h-3 w-3" />{audio.normalize_lufs} LUFS
          </span>
        </div>
        {activeRange && (
          <label className="mb-3 block space-y-1 rounded-lg border border-[var(--accent-border)] bg-[var(--bg-surface)] p-2.5 text-xs">
            <div className="flex justify-between text-[11px]">
              <span className="font-medium text-[var(--text-primary)]">当前段「{activeRange.label || activeRange.id}」音量倍率</span>
              <span className="font-mono font-semibold text-[var(--accent)]">{Math.round(activeRangeVolume * 100)}% ({activeRangeVolume.toFixed(2)}x)</span>
            </div>
            <input
              type="range"
              min={0}
              max={3}
              step={0.05}
              value={activeRangeVolume}
              onChange={(e) => onChangeActiveRange({ volume: Number(e.target.value) })}
              className="w-full accent-[var(--accent)]"
            />
          </label>
        )}
        <div className="space-y-2 text-xs">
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
              <input type="range" min={min} max={max} step={0.5} value={audio[key]} onChange={(e) => onChangeAudio({ ...audio, [key]: Number(e.target.value) })} className="w-full accent-[var(--accent)]" />
            </label>
          ))}
          <div className="flex flex-wrap gap-4 pt-1 text-[11px] text-[var(--text-secondary)]">
            <label className="inline-flex items-center gap-1.5">
              <input type="checkbox" checked={Boolean(audio.denoise)} onChange={(e) => onChangeAudio({ ...audio, denoise: e.target.checked })} className="accent-[var(--accent)]" />
              <span>人声降噪 (afftdn)</span>
            </label>
            <label className="inline-flex items-center gap-1.5">
              <input type="checkbox" checked={Boolean(audio.loudnorm)} onChange={(e) => onChangeAudio({ ...audio, loudnorm: e.target.checked })} className="accent-[var(--accent)]" />
              <span>广播响度均衡 (-16 LUFS)</span>
            </label>
          </div>
        </div>
      </div>
    </div>
  );
};
