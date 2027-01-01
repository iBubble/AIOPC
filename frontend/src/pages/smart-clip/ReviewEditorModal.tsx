import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  CheckCircle2,
  History,
  Layers,
  Loader2,
  Play,
  Plus,
  RotateCcw,
  Save,
  Scissors,
  SlidersHorizontal,
  Trash2,
  Volume2,
  X,
  XCircle,
} from 'lucide-react';
import { formatFrameTimecode, resolveAssetMediaUrl } from './constants';
import { ReviewEditorControls } from './ReviewEditorControls';
import {
  clipV2Api,
  FRAMING_OPTIONS_V2,
  normalizeAudioBalanceV2,
  normalizeCandidateRanges,
  normalizeFramingModeV2,
  normalizeSubtitleCuesV2,
  tokenizeCueSegments,
  type AudioBalanceConfigV2,
  type CandidateRangeItem,
  type ClipCandidateV2,
  type ClipProjectV2,
  type ClipVersionV2,
  type FramingModeV2,
  type RenderProjectPayload,
  type SubtitleCueV2,
} from './typesV2';

interface ReviewEditorModalProps {
  project: ClipProjectV2;
  candidate: ClipCandidateV2;
  onClose: () => void;
  onUpdated: (next: ClipCandidateV2) => void;
  onReload?: () => void;
  onTriggerRender: (projectId: string, opts?: RenderProjectPayload) => void;
}

export const ReviewEditorModal: React.FC<ReviewEditorModalProps> = ({
  project,
  candidate,
  onClose,
  onUpdated,
  onReload,
  onTriggerRender,
}) => {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const fps = candidate.fps || 30;
  const [ranges, setRanges] = useState<CandidateRangeItem[]>(() => normalizeCandidateRanges(candidate));
  const [activeRangeId, setActiveRangeId] = useState<string>(() => normalizeCandidateRanges(candidate)[0]?.id || 'rng_1');
  const [context20s, setContext20s] = useState(false);
  const [currentSec, setCurrentSec] = useState((candidate.start_frame || 0) / fps);
  const [cues, setCues] = useState<SubtitleCueV2[]>(() => normalizeSubtitleCuesV2(candidate.subtitle_cues));
  const [framing, setFraming] = useState<FramingModeV2>(() => normalizeFramingModeV2(candidate.framing_mode));
  const [audio, setAudio] = useState<AudioBalanceConfigV2>(() => normalizeAudioBalanceV2(candidate.audio_config));
  const [camOffsetMs, setCamOffsetMs] = useState(
    candidate.audio_config?.multicam_offset_ms ?? project.multicam_sync?.offsets?.[0]?.offset_ms ?? project.multicam_sync?.tracks?.[1]?.offset_ms ?? 0,
  );
  const [reviewNotes, setReviewNotes] = useState(candidate.review_notes || '');
  const [snapshotNote, setSnapshotNote] = useState('');
  const [renderQuality, setRenderQuality] = useState<'draft' | 'standard' | 'high'>('high');
  const [versions, setVersions] = useState<ClipVersionV2[]>([]);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onClose]);

  useEffect(() => {
    const nextRanges = normalizeCandidateRanges(candidate);
    setRanges(nextRanges);
    setActiveRangeId(nextRanges[0]?.id || 'rng_1');
    setCues(normalizeSubtitleCuesV2(candidate.subtitle_cues));
    setFraming(normalizeFramingModeV2(candidate.framing_mode));
    setAudio(normalizeAudioBalanceV2(candidate.audio_config));
    setReviewNotes(candidate.review_notes || '');
  }, [candidate]);

  useEffect(() => {
    void clipV2Api
      .listVersions(project.id)
      .then((res) => setVersions(Array.isArray(res) ? res : res.items ?? []))
      .catch(() => setVersions([]));
  }, [project.id]);

  const primaryAssetId =
    project.source_assets?.find((a) => a.role === 'primary')?.asset_id || project.source_assets?.[0]?.asset_id || '';
  const videoSrc = resolveAssetMediaUrl(candidate.source_video_url, candidate.source_video_asset_id || primaryAssetId);

  const activeRange = useMemo(
    () => ranges.find((r) => r.id === activeRangeId) ?? ranges[0] ?? null,
    [ranges, activeRangeId],
  );
  const overallStartFrame = useMemo(() => Math.min(...ranges.map((r) => r.start_frame)), [ranges]);
  const overallEndFrame = useMemo(() => Math.max(...ranges.map((r) => r.end_frame)), [ranges]);
  const startSec = (activeRange?.start_frame ?? overallStartFrame) / fps;
  const endSec = (activeRange?.end_frame ?? overallEndFrame) / fps;
  const playStart = Math.max(0, startSec - (context20s ? 20 : 0));
  const playEnd = endSec + (context20s ? 20 : 0);

  const activeCue = useMemo(() => {
    const absStart = overallStartFrame / fps;
    return cues.find((c) => {
      const isAbs = c.start_sec >= absStart - 0.5 && c.end_sec <= overallEndFrame / fps + 1;
      const tStart = isAbs ? c.start_sec : absStart + c.start_sec;
      const tEnd = isAbs ? c.end_sec : absStart + c.end_sec;
      return currentSec >= tStart && currentSec <= tEnd;
    });
  }, [cues, currentSec, overallStartFrame, overallEndFrame, fps]);

  const extraRiskWords = useMemo(() => {
    const out = [...(candidate.risk_flags ?? [])];
    for (const rh of candidate.risk_highlights ?? []) {
      if (rh && typeof rh === 'object' && 'word' in rh && typeof rh.word === 'string') out.push(rh.word);
      else if (typeof rh === 'string') out.push(rh);
    }
    for (const rw of project.asr_transcript?.risk_summary?.words ?? []) {
      if (typeof rw === 'string') out.push(rw);
      else if (rw && typeof rw === 'object' && 'word' in rw && typeof (rw as { word?: unknown }).word === 'string') {
        out.push((rw as { word: string }).word);
      }
    }
    return out;
  }, [candidate.risk_flags, candidate.risk_highlights, project.asr_transcript]);

  const extraHighlightWords = useMemo(
    () => (project.asr_transcript?.words ?? []).filter((w) => w.is_highlight && w.word).map((w) => w.word),
    [project.asr_transcript],
  );

  const activeCueSegments = useMemo(
    () => (activeCue ? tokenizeCueSegments(activeCue, extraRiskWords, extraHighlightWords) : []),
    [activeCue, extraRiskWords, extraHighlightWords],
  );

  const updateRangeById = (id: string, patch: Partial<CandidateRangeItem>) => {
    setRanges((prev) =>
      prev.map((r) => {
        if (r.id !== id) return r;
        const nextSf = patch.start_frame !== undefined ? Math.max(0, patch.start_frame) : r.start_frame;
        const nextEf = patch.end_frame !== undefined ? Math.max(nextSf + 1, patch.end_frame) : Math.max(nextSf + 1, r.end_frame);
        return {
          ...r,
          ...patch,
          start_frame: nextSf,
          end_frame: nextEf,
          start_sec: Number((nextSf / fps).toFixed(3)),
          end_sec: Number((nextEf / fps).toFixed(3)),
        };
      }),
    );
  };

  const nudgeFrame = (edge: 'start' | 'end', delta: number) => {
    if (!activeRange) return;
    if (edge === 'start') {
      updateRangeById(activeRange.id, { start_frame: Math.max(0, Math.min(activeRange.end_frame - 1, activeRange.start_frame + delta)) });
    } else {
      updateRangeById(activeRange.id, { end_frame: Math.max(activeRange.start_frame + 1, activeRange.end_frame + delta) });
    }
  };

  const addRange = () => {
    const last = ranges[ranges.length - 1];
    const sf = Math.max(0, last ? last.end_frame : Math.round(currentSec * fps));
    const ef = sf + Math.round(5 * fps);
    const id = `rng_${Date.now()}`;
    const resolvedAssetId = activeRange?.asset_id || candidate.source_video_asset_id || primaryAssetId || undefined;
    setRanges((prev) => [
      ...prev,
      {
        id,
        asset_id: resolvedAssetId,
        label: `区间 #${prev.length + 1}`,
        start_frame: sf,
        end_frame: ef,
        start_sec: Number((sf / fps).toFixed(3)),
        end_sec: Number((ef / fps).toFixed(3)),
        fps,
        framing_mode: framing,
        volume: audio.volume ?? 1,
      },
    ]);
    setActiveRangeId(id);
  };

  const splitActiveRange = () => {
    if (!activeRange) return;
    const playFrame = Math.round(currentSec * fps);
    const mid = playFrame > activeRange.start_frame + 5 && playFrame < activeRange.end_frame - 5
      ? playFrame
      : Math.floor((activeRange.start_frame + activeRange.end_frame) / 2);
    if (mid <= activeRange.start_frame || mid >= activeRange.end_frame) return;
    const secondId = `rng_${Date.now()}`;
    const resolvedAssetId = activeRange.asset_id || candidate.source_video_asset_id || primaryAssetId || undefined;
    setRanges((prev) => prev.flatMap((r) => (r.id !== activeRange.id ? [r] : [
      { ...r, asset_id: resolvedAssetId, end_frame: mid, end_sec: Number((mid / fps).toFixed(3)) },
      { ...r, asset_id: resolvedAssetId, id: secondId, label: `${r.label || '区间'} (拆分)`, start_frame: mid, start_sec: Number((mid / fps).toFixed(3)) },
    ])));
    setActiveRangeId(secondId);
  };

  const seekTo = (sec: number) => {
    setCurrentSec(sec);
    if (videoRef.current) {
      videoRef.current.currentTime = sec;
      void videoRef.current.play().catch(() => undefined);
    }
  };

  const saveCandidate = async (approval?: ClipCandidateV2['approval_status']): Promise<boolean> => {
    setSaving(true);
    setFeedback(null);
    const nextApproval = approval ?? candidate.approval_status;
    const payload = {
      start_frame: overallStartFrame,
      end_frame: overallEndFrame,
      subtitle_cues: cues,
      framing_mode: framing,
      ranges_json: ranges,
      face_track_meta: { enabled: framing === 'face_track' || framing === 'portrait_follow', mode: framing },
      review_notes: reviewNotes.trim(),
      audio_config: { ...audio, volume: activeRange?.volume ?? audio.volume ?? 1, multicam_offset_ms: camOffsetMs },
      multicam_offset_ms: camOffsetMs,
      approval_status: nextApproval,
    };
    try {
      await clipV2Api.patchCandidate(candidate.id, payload);
      onUpdated({ ...candidate, ...payload });
      setFeedback({ ok: true, text: approval === 'approved' ? '已审批并保存多区间与逐词修订' : '审片多区间与逐词修订已保存' });
      return true;
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '保存帧级修订失败，请重试' });
      return false;
    } finally {
      setSaving(false);
    }
  };

  const saveSnapshot = async () => {
    const nextNo = (versions[0]?.version_no ?? versions.length) + 1;
    const note = snapshotNote.trim() || `v${nextNo} 审片快照 (${ranges.length} 区间)`;
    try {
      const created = await clipV2Api.createVersion(project.id, {
        action: 'create',
        note,
        snapshot: { candidate_id: candidate.id, ranges_json: ranges, cues, framing, audio, camOffsetMs, review_notes: reviewNotes },
      });
      setVersions((prev) => [created, ...prev]);
      setSnapshotNote('');
      setFeedback({ ok: true, text: `已保存版本快照 ${note}` });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '保存版本快照失败' });
    }
  };

  const restoreVersion = async (ver: ClipVersionV2) => {
    try {
      const res = await clipV2Api.restoreVersion(project.id, ver.id);
      onReload?.();
      setFeedback({
        ok: true,
        text: `已一键回滚至 v${res.version_no || ver.version_no}${ver.diff_summary?.summary_text ? `（${ver.diff_summary.summary_text}）` : ''}`,
      });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '回滚版本快照失败' });
    }
  };

  const framingLabel = FRAMING_OPTIONS_V2.find((o) => o.id === (activeRange?.framing_mode ?? framing))?.label ?? framing;

  return (
    <div onClick={onClose} className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-3 sm:p-5">
      <div onClick={(e) => e.stopPropagation()} className="studio-card flex max-h-[94vh] w-full max-w-6xl flex-col overflow-hidden rounded-2xl">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-5 py-3">
          <div className="min-w-0">
            <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">帧级审片工作台 · {candidate.title}</h3>
            <p className="text-[11px] text-[var(--text-muted)]">工程：{project.name} · 多区间 {ranges.length} 段 · 30fps 精修</p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <select value={renderQuality} onChange={(e) => setRenderQuality(e.target.value as 'draft' | 'standard' | 'high')} className="studio-input rounded-lg px-2 py-1 text-xs">
              <option value="high">高质量成片 (1080P/4K)</option>
              <option value="standard">标准渲染</option>
              <option value="draft">草稿极速预览</option>
            </select>
            <button type="button" disabled={saving} onClick={() => void saveCandidate()} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-xs font-medium text-[var(--accent)]">
              {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}保存修改
            </button>
            <button
              type="button"
              disabled={saving}
              onClick={async () => {
                const ok = await saveCandidate();
                if (ok) onTriggerRender(project.id, { candidate_id: candidate.id, candidate_ids: [candidate.id], range_ids: ranges.map((r) => r.id), quality: renderQuality });
              }}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-strong)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
            >
              <Scissors className="h-3.5 w-3.5 text-[var(--accent)]" />局部渲染此段
            </button>
            <button
              type="button"
              disabled={saving}
              onClick={async () => {
                const ok = await saveCandidate('approved');
                if (ok) onTriggerRender(project.id, { quality: renderQuality });
              }}
              className="inline-flex items-center gap-1 rounded-lg bg-[var(--status-ok)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-60"
            >
              <CheckCircle2 className="h-3.5 w-3.5" />审批并整片渲染
            </button>
            <button type="button" onClick={() => void saveCandidate('rejected')} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] px-2.5 py-1.5 text-xs font-medium text-[var(--status-err)]">
              <XCircle className="h-3.5 w-3.5" />驳回
            </button>
            <button type="button" onClick={onClose} className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]"><X className="h-4 w-4" /></button>
          </div>
        </div>

        <div className="grid min-h-0 flex-1 grid-cols-1 gap-5 overflow-y-auto p-5 lg:grid-cols-12 lg:overflow-hidden">
          <div className="space-y-4 lg:col-span-7 lg:h-full lg:min-h-0 lg:overflow-y-auto lg:overscroll-y-contain lg:pr-1">
            <div className="relative overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
              {videoSrc ? (
                <div className="relative">
                  <video
                    ref={videoRef}
                    src={videoSrc}
                    controls
                    playsInline
                    preload="metadata"
                    className="aspect-video w-full bg-[var(--bg-input)]"
                    onTimeUpdate={(e) => setCurrentSec(e.currentTarget.currentTime)}
                  />
                  <span className="pointer-events-none absolute right-3 top-3 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-overlay)] px-2.5 py-0.5 text-[10px] font-medium text-[var(--accent-fg)]">
                    构图：{framingLabel}
                  </span>
                  {activeCue && activeCueSegments.length > 0 && (
                    <div className="pointer-events-none absolute inset-x-4 bottom-12 flex justify-center">
                      <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-center text-xs font-medium shadow-md">
                        {activeCueSegments.map((seg, i) => (
                          <span
                            key={i}
                            className={
                              seg.kind === 'risk'
                                ? 'mx-0.5 rounded bg-[var(--status-warn-soft)] px-1 font-semibold text-[var(--status-warn)] underline decoration-wavy'
                                : seg.kind === 'highlight'
                                  ? 'mx-0.5 rounded bg-[var(--accent-soft)] px-1 font-semibold text-[var(--accent)]'
                                  : 'text-[var(--text-primary)]'
                            }
                          >
                            {seg.text}
                          </span>
                        ))}
                      </div>
                    </div>
                  )}
                  <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs">
                    <span className="font-mono text-[var(--text-secondary)]">
                      当前：{formatFrameTimecode(Math.round(currentSec * fps), fps)} · 试听 {playStart.toFixed(1)}s–{playEnd.toFixed(1)}s
                    </span>
                    <button type="button" onClick={() => seekTo(playStart)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent-fg)]">
                      <Play className="h-3 w-3" />从 {playStart.toFixed(1)}s 试听
                    </button>
                  </div>
                </div>
              ) : (
                <div className="flex aspect-video flex-col items-center justify-center p-6 text-center">
                  <div className="font-mono text-lg font-semibold text-[var(--accent)]">{formatFrameTimecode(Math.round(currentSec * fps), fps)}</div>
                  <p className="mt-1 text-xs text-[var(--text-secondary)]">当前候选未关联可播放源视频 URL，请确认主素材已上传入库。</p>
                </div>
              )}
            </div>

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
                  <Layers className="h-3.5 w-3.5 text-[var(--accent)]" />多区间片段管理（ranges_json · {ranges.length} 段）
                </span>
                <div className="flex items-center gap-1.5">
                  <button type="button" onClick={splitActiveRange} className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]">
                    <Scissors className="h-3 w-3" />在当前帧拆段
                  </button>
                  <button type="button" onClick={addRange} className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-1 text-[11px] font-medium text-[var(--accent)]">
                    <Plus className="h-3 w-3" />新增区间
                  </button>
                </div>
              </div>
              <div className="mt-2.5 flex gap-1.5 overflow-x-auto pb-1">
                {ranges.map((rng) => {
                  const selected = rng.id === activeRange?.id;
                  const fLabel = FRAMING_OPTIONS_V2.find((o) => o.id === rng.framing_mode)?.label ?? '默认';
                  return (
                    <button
                      key={rng.id}
                      type="button"
                      onClick={() => {
                        setActiveRangeId(rng.id);
                        seekTo(rng.start_frame / fps);
                      }}
                      className={`min-w-[140px] flex-1 rounded-lg border px-2.5 py-2 text-left text-[11px] transition-colors ${selected ? 'border-[var(--accent)] bg-[var(--accent-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] hover:border-[var(--border-strong)]'}`}
                    >
                      <div className="flex items-center justify-between gap-1 font-semibold text-[var(--text-primary)]">
                        <span className="truncate">{rng.label || rng.id}</span>
                        <span className="font-mono text-[10px] text-[var(--accent)]">{Math.round((rng.volume ?? 1) * 100)}%</span>
                      </div>
                      <div className="mt-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                        {formatFrameTimecode(rng.start_frame, fps)} → {formatFrameTimecode(rng.end_frame, fps)}
                      </div>
                      <div className="mt-1 text-[10px] text-[var(--text-secondary)]">构图：{fLabel}</div>
                    </button>
                  );
                })}
              </div>
              {activeRange && (
                <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-2 text-xs">
                  <input
                    value={activeRange.label ?? ''}
                    onChange={(e) => updateRangeById(activeRange.id, { label: e.target.value })}
                    placeholder="区间标签"
                    className="studio-input w-36 rounded-md px-2 py-1 text-xs"
                  />
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="inline-flex items-center gap-1 text-[11px] text-[var(--text-secondary)]">
                      <Volume2 className="h-3 w-3 text-[var(--accent)]" />独立音量
                    </span>
                    <input
                      type="range"
                      min={0}
                      max={3}
                      step={0.05}
                      value={activeRange.volume ?? 1}
                      onChange={(e) => updateRangeById(activeRange.id, { volume: Number(e.target.value) })}
                      className="w-24 accent-[var(--accent)]"
                    />
                    <span className="w-10 font-mono text-[11px] text-[var(--text-primary)]">{Math.round((activeRange.volume ?? 1) * 100)}%</span>
                    {ranges.length > 1 && (
                      <button
                        type="button"
                        onClick={() => {
                          const rest = ranges.filter((r) => r.id !== activeRange.id);
                          setRanges(rest);
                          setActiveRangeId(rest[0]?.id || '');
                        }}
                        className="rounded p-1 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                        title="删除当前区间"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>
                </div>
              )}
            </div>

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs font-semibold text-[var(--text-primary)]">
                  30fps 帧级入出点精修（{activeRange?.label || '当前区间'}）
                </span>
                <label className="inline-flex items-center gap-1.5 text-xs text-[var(--text-secondary)]">
                  <input type="checkbox" checked={context20s} onChange={(e) => setContext20s(e.target.checked)} className="accent-[var(--accent)]" />
                  <span>前后 20s 上下文试听</span>
                </label>
              </div>
              <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
                {([
                  ['入点 (IN)', 'start', activeRange?.start_frame ?? overallStartFrame],
                  ['出点 (OUT)', 'end', activeRange?.end_frame ?? overallEndFrame],
                ] as const).map(([label, edge, val]) => (
                  <div key={edge} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3">
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-[var(--text-secondary)]">{label}</span>
                      <button
                        type="button"
                        onClick={() => activeRange && updateRangeById(activeRange.id, edge === 'start' ? { start_frame: Math.round(currentSec * fps) } : { end_frame: Math.round(currentSec * fps) })}
                        className="text-[10px] text-[var(--accent)] hover:underline"
                      >
                        设为当前帧
                      </button>
                      <span className="font-mono font-semibold text-[var(--accent)]">{formatFrameTimecode(val, fps)}</span>
                    </div>
                    <div className="mt-2 grid grid-cols-4 gap-1.5">
                      {[-10, -1, 1, 10].map((d) => (
                        <button key={d} type="button" onClick={() => nudgeFrame(edge, d)} className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-1 font-mono text-[11px] text-[var(--text-primary)] hover:border-[var(--accent)]">
                          {d > 0 ? `+${d}f` : `${d}f`}
                        </button>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="space-y-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
                <div className="flex items-center justify-between text-xs font-semibold text-[var(--text-primary)]">
                  <span className="inline-flex items-center gap-1.5"><SlidersHorizontal className="h-3.5 w-3.5 text-[var(--accent)]" />多机位音频偏移校准</span>
                  <span className="font-mono text-[var(--accent)]">{camOffsetMs} ms</span>
                </div>
                <input type="range" min={-500} max={500} step={1} value={camOffsetMs} onChange={(e) => setCamOffsetMs(Number(e.target.value))} className="w-full accent-[var(--accent)]" />
                <label className="block space-y-1 text-xs">
                  <span className="text-[11px] text-[var(--text-secondary)]">审片批注 (review_notes)</span>
                  <input value={reviewNotes} onChange={(e) => setReviewNotes(e.target.value)} placeholder="记录切点意见、风险词替换备注..." className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs" />
                </label>
              </div>

              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
                <div className="mb-2 flex items-center justify-between gap-2 text-xs font-semibold text-[var(--text-primary)]">
                  <span>审片快照与 diff_summary（{versions.length}）</span>
                </div>
                <div className="mb-2 flex gap-1.5">
                  <input value={snapshotNote} onChange={(e) => setSnapshotNote(e.target.value)} placeholder="快照说明..." className="studio-input min-w-0 flex-1 rounded-lg px-2 py-1 text-[11px]" />
                  <button type="button" onClick={() => void saveSnapshot()} className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent-fg)]">
                    <History className="h-3 w-3" />保存快照
                  </button>
                </div>
                <div className="max-h-28 space-y-1.5 overflow-y-auto pr-0.5">
                  {versions.map((v) => {
                    const diff = v.diff_summary;
                    const diffLabel = diff?.summary_text
                      || (diff && (diff.added_count || diff.modified_count || diff.removed_count)
                        ? `+${diff.added_count ?? 0} / ~${diff.modified_count ?? 0} / -${diff.removed_count ?? 0}`
                        : '');
                    return (
                      <div key={v.id} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px]">
                        <div className="flex items-center justify-between gap-2">
                          <span className="truncate font-medium text-[var(--text-primary)]">v{v.version_no} · {v.note}</span>
                          <button type="button" onClick={() => void restoreVersion(v)} className="inline-flex shrink-0 items-center gap-0.5 font-medium text-[var(--accent)] hover:underline">
                            <RotateCcw className="h-3 w-3" />一键回滚
                          </button>
                        </div>
                        {diffLabel && (
                          <div className="mt-0.5 truncate font-mono text-[10px] text-[var(--text-muted)]" title={diffLabel}>
                            变更摘要：{diffLabel}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              </div>
            </div>

            {feedback && (
              <p className={`rounded-xl px-3.5 py-2 text-xs ${feedback.ok ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
                {feedback.text}
              </p>
            )}
          </div>

          <div className="lg:col-span-5 lg:h-full lg:min-h-0 lg:overflow-y-auto lg:overscroll-y-contain lg:pl-1">
            <ReviewEditorControls
              cues={cues}
              onChangeCues={setCues}
              framing={framing}
              onChangeFraming={setFraming}
              activeRange={activeRange}
              onChangeActiveRange={(patch) => activeRange && updateRangeById(activeRange.id, patch)}
              audio={audio}
              onChangeAudio={setAudio}
              extraRiskWords={extraRiskWords}
              extraHighlightWords={extraHighlightWords}
              onSeekSec={seekTo}
            />
          </div>
        </div>
      </div>
    </div>
  );
};
