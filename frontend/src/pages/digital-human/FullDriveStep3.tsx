import React, { useMemo, useRef, useState } from 'react';
import { Loader2, Play, Plus, Sparkles, Trash2, Volume2, Wand2 } from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { PromptCraftTriggerButton } from '@/components/common/PromptCraftTriggerButton';
import { api, getAuthToken } from '@/lib/api';
import type { StitchedAudioClip } from './audioMixer';
import {
  LOCAL_LIVING_ENGINES,
  MOTION_PROMPT_PRESETS,
  type FramingMode,
  type FullDriveChannelChoice,
  type LocalLivingEngine,
  type TimelineCue,
} from './types';
import { MotionTemplatePicker } from './MotionTemplatePicker';

export type FullDriveVisibleBody = 'full_body' | 'head_shoulders' | 'upper_body' | 'upper_body_hands';

interface FullDriveStep3Props {
  channelChoice: FullDriveChannelChoice;
  onChannelChoiceChange: (c: FullDriveChannelChoice) => void;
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
  matchAudioAssetId?: string;
  matchAudioPreviewUrl?: string;
  matchClips?: StitchedAudioClip[];
  matchAudioDurationSec?: number;
  matchScriptFallback?: string;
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
  channelChoice,
  onChannelChoiceChange,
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
  matchAudioAssetId,
  matchAudioPreviewUrl,
  matchClips,
  matchAudioDurationSec,
  matchScriptFallback,
  summary,
  submitting,
  error,
  onSubmit,
}) => {
  const [matching, setMatching] = useState(false);
  const [matchMsg, setMatchMsg] = useState<string | null>(null);
  const [currentPlaySec, setCurrentPlaySec] = useState<number | null>(null);
  const [isPlaying, setIsPlaying] = useState(false);
  const previewAudioRef = useRef<HTMLAudioElement | null>(null);

  const audioSrc = useMemo(() => {
    if (matchAudioPreviewUrl) return matchAudioPreviewUrl;
    if (!matchAudioAssetId) return '';
    const base = `/api/v1/assets/${encodeURIComponent(matchAudioAssetId)}/download?inline=1`;
    const token = getAuthToken();
    return token ? `${base}&token=${encodeURIComponent(token)}` : base;
  }, [matchAudioPreviewUrl, matchAudioAssetId]);

  const seekAndPlay = (sec: number) => {
    const el = previewAudioRef.current;
    if (!el || !audioSrc) return;
    el.currentTime = Math.max(0, sec);
    setCurrentPlaySec(Math.max(0, sec));
    void el.play().catch(() => undefined);
  };

  const handleAiMatchActions = async () => {
    if (!matchAudioAssetId && !matchScriptFallback?.trim()) {
      setMatchMsg('请先在第 2 步合成试听音频或上传本地音频后再编排动作');
      return;
    }
    setMatching(true);
    setMatchMsg(null);
    try {
      const visibilityParam =
        visibleBody === 'head_shoulders'
          ? 'head_shoulders'
          : visibleBody === 'upper_body'
            ? 'upper_no_hands'
            : 'upper_with_hands';
      interface MatchActionItem {
        start_sec?: number;
        end_sec?: number;
        start?: number;
        stop?: number;
        action?: string;
        text?: string;
        quote?: string;
        line_id?: string;
      }
      const res = await api.post<{
        actions?: MatchActionItem[];
        timeline_actions?: MatchActionItem[];
        fallback?: boolean;
      }>('/api/v1/digital-human/full-drive/match-actions', {
        audio_asset_id: matchAudioAssetId || undefined,
        script: matchScriptFallback?.trim() || undefined,
        proofread_script: matchScriptFallback?.trim() || undefined,
        clips: matchClips && matchClips.length > 0 ? matchClips : undefined,
        duration: matchAudioDurationSec && matchAudioDurationSec > 0 ? matchAudioDurationSec : undefined,
        duration_sec: matchAudioDurationSec && matchAudioDurationSec > 0 ? matchAudioDurationSec : undefined,
        visibility: visibilityParam,
        visible_body: visibleBody,
      });
      const raw = res.actions ?? res.timeline_actions ?? [];
      if (raw.length === 0) {
        setMatchMsg('当前口播暂未匹配到显著动作落点，可保留自动动作或手动新增节拍');
        return;
      }
      const mapped: TimelineCue[] = raw.map((it, idx) => ({
        id: `ai_${Date.now()}_${idx}`,
        start_sec: Math.max(0, Math.round(Number(it.start_sec ?? it.start ?? 0))),
        end_sec: Math.max(1, Math.round(Number(it.end_sec ?? it.stop ?? 2))),
        action: String(it.action ?? it.text ?? '').trim() || '自然微笑并配合手势讲解',
        quote: typeof it.quote === 'string' && it.quote.trim() ? it.quote.trim() : undefined,
        line_id: typeof it.line_id === 'string' ? it.line_id : undefined,
      }));
      onTimelineChange(mapped);
      onMotionModeChange('timeline');
      setMatchMsg(
        res.fallback
          ? `已采用本地规则生成 ${mapped.length} 条表演节拍（模型服务降级），可点击试听并微调`
          : `已智能编排 ${mapped.length} 条表演节拍轨，点击节拍可定位试听`,
      );
    } catch (e) {
      setMatchMsg(e instanceof Error ? e.message : '台词智能编排失败，请先确认已生成/上传音频');
    } finally {
      setMatching(false);
    }
  };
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
        <label className="mb-2 block text-xs font-medium text-[var(--text-secondary)]">生成引擎与运行通道（默认本地免费引擎）</label>
        <div className="grid grid-cols-3 gap-1.5">
          {([
            ['local', '本地免费引擎'],
            ['main', '云端主通道'],
            ['relay', '云端扩展通道'],
          ] as const).map(([ch, lbl]) => (
            <button
              key={ch}
              type="button"
              onClick={() => onChannelChoiceChange(ch)}
              className={`rounded-xl border px-2 py-2 text-[11px] font-semibold transition-colors ${
                channelChoice === ch
                  ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              {lbl}
            </button>
          ))}
        </div>
      </div>

      {channelChoice === 'local' && (
        <div>
          <label className="mb-2 block text-xs font-medium text-[var(--text-secondary)]">本地活体驱动引擎</label>
          <div className="grid grid-cols-1 gap-2">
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
      )}

      <div className="grid grid-cols-1 gap-3">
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
              ['full_body', 'full_body', '全身站姿（推荐）'],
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
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
          <label className="text-xs font-medium text-[var(--text-secondary)]">表演节拍轨</label>
          <div className="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              disabled={matching}
              onClick={() => void handleAiMatchActions()}
              className="inline-flex items-center gap-1 rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] px-2.5 py-1 text-[11px] font-semibold text-[var(--avatar-accent)] hover:opacity-90 disabled:opacity-45"
            >
              {matching ? <Loader2 className="h-3 w-3 animate-spin" /> : <Wand2 className="h-3 w-3" />}
              <span>{matching ? '智能编排中...' : '台词智能编排'}</span>
            </button>
            <div className="inline-flex rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] p-0.5">
              <button
                type="button"
                onClick={() => onMotionModeChange('auto')}
                className={`rounded-lg px-2.5 py-1 text-xs font-medium ${motionMode === 'auto' ? 'bg-[var(--avatar-accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
              >
                自动智能动作
              </button>
              <button
                type="button"
                onClick={() => onMotionModeChange('timeline')}
                className={`rounded-lg px-2.5 py-1 text-xs font-medium ${motionMode === 'timeline' ? 'bg-[var(--avatar-accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
              >
                自定义表演节拍轨
              </button>
            </div>
          </div>
        </div>
        {matchMsg && <p className="mb-2 text-xs text-[var(--avatar-accent)]">{matchMsg}</p>}

        {motionMode === 'auto' ? (
          <div className="space-y-3 rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] px-4 py-3 text-xs leading-relaxed text-[var(--text-secondary)]">
            <div>
              未配置外部云端密钥时，默认自动采用本地 <strong className="font-semibold text-[var(--avatar-accent)]">Wan2.2-S2V-14B</strong> 全身活体数字人引擎（支持全身/半身手势、身体重心律动与可选姿态迁移）。
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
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
              <PromptCraftTriggerButton
                label="微表情与动作词库"
                defaultDomain="expression"
                moduleFilter="digital-human"
                onInsert={(txt) =>
                  onPerformancePromptChange(performancePrompt.trim() ? `${performancePrompt.trim()}，${txt}` : txt)
                }
              />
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
            {audioSrc && (
              <div className="flex items-center gap-2 rounded-xl border border-[var(--avatar-border)] bg-[var(--bg-surface)] px-3 py-1.5">
                <Volume2 className="h-3.5 w-3.5 shrink-0 text-[var(--avatar-accent)]" />
                <audio
                  ref={previewAudioRef}
                  src={audioSrc}
                  controls
                  onPlay={() => setIsPlaying(true)}
                  onPause={() => setIsPlaying(false)}
                  onEnded={() => { setIsPlaying(false); setCurrentPlaySec(null); }}
                  onTimeUpdate={(e) => setCurrentPlaySec(e.currentTarget.currentTime)}
                  className="h-7 w-full"
                />
              </div>
            )}
            {timeline.map((cue, idx) => {
              const isActiveCue =
                isPlaying &&
                currentPlaySec !== null &&
                currentPlaySec >= cue.start_sec &&
                currentPlaySec < cue.end_sec;
              const startGap = idx > 0 ? cue.start_sec - timeline[idx - 1].start_sec : null;
              const hasTightGap =
                startGap !== null && cue.start_sec >= timeline[idx - 1].end_sec && startGap < 5;
              return (
                <div
                  key={cue.id}
                  className={`rounded-xl border p-2.5 transition-colors ${
                    isActiveCue
                      ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] ring-1 ring-[var(--avatar-border)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-surface)]'
                  }`}
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-[11px] font-semibold text-[var(--avatar-accent)]">#{idx + 1}</span>
                    {audioSrc && (
                      <button
                        type="button"
                        onClick={() => seekAndPlay(cue.start_sec)}
                        title={`定位至 ${cue.start_sec}s 试听本段台词`}
                        className="inline-flex items-center gap-1 rounded-md border border-[var(--avatar-border)] bg-[var(--avatar-surface)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--avatar-accent)] hover:opacity-90"
                      >
                        <Play className="h-2.5 w-2.5 fill-current" />
                        <span>试听</span>
                      </button>
                    )}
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
                      className="studio-input min-w-[140px] flex-1 rounded-lg px-2.5 py-1 text-xs"
                    />
                    <button type="button" onClick={() => removeCue(cue.id)} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--status-err)]">
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                  {cue.quote && (
                    <div
                      onClick={() => audioSrc && seekAndPlay(cue.start_sec)}
                      className={`mt-1.5 border-t border-[var(--border-subtle)]/60 pt-1.5 text-[11px] leading-relaxed text-[var(--text-secondary)] ${audioSrc ? 'cursor-pointer hover:text-[var(--avatar-accent)]' : ''}`}
                    >
                      <span className="font-medium text-[var(--text-muted)]">原台词：</span>“{cue.quote}”
                    </div>
                  )}
                  {hasTightGap && (
                    <div className="mt-1 text-[10px] text-[var(--status-warn)]">
                      间距轻提示：距上一节拍起点仅 {startGap}s（建议 ≥5s 以免动作过密）
                    </div>
                  )}
                </div>
              );
            })}
            <button type="button" onClick={addCue} className="inline-flex items-center gap-1.5 rounded-xl border border-dashed border-[var(--avatar-border)] px-3 py-1.5 text-xs font-medium text-[var(--avatar-accent)] hover:bg-[var(--avatar-surface)]">
              <Plus className="h-3.5 w-3.5" />
              <span>新增表演节拍片段</span>
            </button>
            {hasInvalidCue && (
              <p className="text-xs text-[var(--status-err)]">请确保每个表演节拍轨片段均为递增整秒、结束秒大于起始秒且无区间重叠。</p>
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
        <PointsCostBadge pricingKey="digital_human_fulldrive" variant="on-accent" />
      </button>
    </div>
  );
};
