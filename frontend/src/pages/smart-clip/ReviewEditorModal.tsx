import React, { useEffect, useRef, useState } from 'react';
import { CheckCircle2, History, Loader2, Play, RotateCcw, Save, SlidersHorizontal, X, XCircle } from 'lucide-react';
import { api } from '@/lib/api';
import { formatFrameTimecode } from './constants';
import { ReviewEditorControls } from './ReviewEditorControls';
import type { AudioBalanceConfig, ClipCandidate, ClipProject, ClipVersion, FramingMode, SubtitleCue } from './types';

interface ReviewEditorModalProps {
  project: ClipProject;
  candidate: ClipCandidate;
  onClose: () => void;
  onUpdated: (next: ClipCandidate) => void;
  onReload?: () => void;
  onTriggerRender: (projectId: string) => void;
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
  const [startFrame, setStartFrame] = useState(candidate.start_frame);
  const [endFrame, setEndFrame] = useState(candidate.end_frame);
  const [context20s, setContext20s] = useState(false);
  const [currentSec, setCurrentSec] = useState(candidate.start_frame / fps);
  const [cues, setCues] = useState<SubtitleCue[]>(candidate.subtitle_cues ?? []);
  const [framing, setFraming] = useState<FramingMode>(candidate.framing_mode || 'keep_full');
  const [audio, setAudio] = useState<AudioBalanceConfig>(
    candidate.audio_config ?? { voice_gain_db: 0, bgm_gain_db: -16, sfx_gain_db: -6, normalize_lufs: -14 },
  );
  const [camOffsetMs, setCamOffsetMs] = useState(project.multicam_sync?.tracks?.[1]?.offset_ms ?? 0);
  const [versions, setVersions] = useState<ClipVersion[]>([]);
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
    setStartFrame(candidate.start_frame);
    setEndFrame(candidate.end_frame);
    setCues(candidate.subtitle_cues ?? []);
    setFraming(candidate.framing_mode || 'keep_full');
    if (candidate.audio_config) setAudio(candidate.audio_config);
  }, [candidate]);

  useEffect(() => {
    void api
      .get<{ items?: ClipVersion[] } | ClipVersion[]>(`/api/v1/clips/projects/${encodeURIComponent(project.id)}/versions`)
      .then((res) => setVersions(Array.isArray(res) ? res : res.items ?? []))
      .catch(() => setVersions([]));
  }, [project.id]);

  const primaryAssetId =
    project.source_assets?.find((a) => a.role === 'primary')?.asset_id || project.source_assets?.[0]?.asset_id || '';
  const videoSrc =
    candidate.source_video_url ||
    (primaryAssetId && !primaryAssetId.startsWith('local_')
      ? `/api/v1/assets/${encodeURIComponent(primaryAssetId)}/download?inline=1`
      : '');

  const startSec = startFrame / fps;
  const endSec = endFrame / fps;
  const playStart = Math.max(0, startSec - (context20s ? 20 : 0));
  const playEnd = endSec + (context20s ? 20 : 0);

  const nudgeFrame = (edge: 'start' | 'end', delta: number) => {
    if (edge === 'start') {
      setStartFrame((prev) => Math.max(0, Math.min(endFrame - fps, prev + delta)));
    } else {
      setEndFrame((prev) => Math.max(startFrame + fps, prev + delta));
    }
  };

  const seekTo = (sec: number) => {
    setCurrentSec(sec);
    if (videoRef.current) {
      videoRef.current.currentTime = sec;
      void videoRef.current.play().catch(() => undefined);
    }
  };

  const saveCandidate = async (approval?: ClipCandidate['approval_status']): Promise<boolean> => {
    setSaving(true);
    setFeedback(null);
    const nextApproval = approval ?? candidate.approval_status;
    const payload = {
      start_frame: startFrame,
      end_frame: endFrame,
      subtitle_cues: cues,
      framing_mode: framing,
      audio_config: audio,
      multicam_offset_ms: camOffsetMs,
      approval_status: nextApproval,
    };
    try {
      await api.patch(`/api/v1/clips/candidates/${encodeURIComponent(candidate.id)}`, payload);
      onUpdated({ ...candidate, ...payload });
      setFeedback({ ok: true, text: approval === 'approved' ? '已审批通过并保存全部帧级修订' : '帧级修订已保存' });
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
    const note = `v${nextNo} 审片微调 (${formatFrameTimecode(startFrame, fps)}-${formatFrameTimecode(endFrame, fps)})`;
    try {
      const created = await api.post<ClipVersion>(`/api/v1/clips/projects/${encodeURIComponent(project.id)}/versions`, {
        action: 'create',
        note,
        snapshot: { candidate_id: candidate.id, start_frame: startFrame, end_frame: endFrame, cues, framing, audio, camOffsetMs },
      });
      setVersions((prev) => [created, ...prev]);
      setFeedback({ ok: true, text: `已保存版本快照 ${note}` });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '保存版本快照失败' });
    }
  };

  const restoreVersion = async (ver: ClipVersion) => {
    try {
      await api.post(`/api/v1/clips/projects/${encodeURIComponent(project.id)}/versions`, { action: 'restore', version_id: ver.id });
      onReload?.();
      setFeedback({ ok: true, text: `已恢复至快照 v${ver.version_no}（${ver.note}），已同步刷新工程候选。` });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '恢复版本快照失败' });
    }
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-3 sm:p-5"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card flex max-h-[92vh] w-full max-w-6xl flex-col overflow-hidden rounded-2xl"
      >
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="min-w-0">
            <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">深度审片编辑器 · {candidate.title}</h3>
            <p className="text-[11px] text-[var(--text-muted)]">工程：{project.name} · 30fps 帧级时间码精修</p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button type="button" onClick={() => void saveSnapshot()} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
              <History className="h-3.5 w-3.5" />保存快照
            </button>
            <button type="button" disabled={saving} onClick={() => void saveCandidate()} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-xs font-medium text-[var(--accent)]">
              {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}保存修改
            </button>
            <button
              type="button"
              disabled={saving}
              onClick={async () => {
                const ok = await saveCandidate('approved');
                if (ok) onTriggerRender(project.id);
              }}
              className="inline-flex items-center gap-1 rounded-lg bg-[var(--status-ok)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-60"
            >
              <CheckCircle2 className="h-3.5 w-3.5" />审批交付渲染
            </button>
            <button type="button" onClick={() => void saveCandidate('rejected')} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] px-2.5 py-1.5 text-xs font-medium text-[var(--status-err)]">
              <XCircle className="h-3.5 w-3.5" />驳回
            </button>
            <button type="button" onClick={onClose} className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]"><X className="h-4 w-4" /></button>
          </div>
        </div>

        <div className="grid flex-1 grid-cols-1 gap-5 overflow-y-auto p-5 lg:grid-cols-12">
          <div className="space-y-4 lg:col-span-7">
            <div className="overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
              {videoSrc ? (
                <div>
                  <video
                    ref={videoRef}
                    src={videoSrc}
                    controls
                    playsInline
                    preload="metadata"
                    className="aspect-video w-full bg-[var(--bg-input)]"
                    onTimeUpdate={(e) => setCurrentSec(e.currentTarget.currentTime)}
                  />
                  <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs">
                    <span className="font-mono text-[var(--text-secondary)]">
                      当前：{formatFrameTimecode(Math.round(currentSec * fps), fps)} · 试听区间 {playStart.toFixed(1)}s–{playEnd.toFixed(1)}s
                    </span>
                    <button
                      type="button"
                      onClick={() => seekTo(playStart)}
                      className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent-fg)]"
                    >
                      <Play className="h-3 w-3" />从 {playStart.toFixed(1)}s 试听
                    </button>
                  </div>
                </div>
              ) : (
                <div className="flex aspect-video flex-col items-center justify-center p-6 text-center">
                  <div className="font-mono text-lg font-semibold text-[var(--accent)]">{formatFrameTimecode(Math.round(currentSec * fps), fps)}</div>
                  <p className="mt-1 text-xs text-[var(--text-secondary)]">
                    当前候选未关联可播放源视频 URL，请确认主素材已上传入库。
                  </p>
                </div>
              )}
            </div>

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs font-semibold text-[var(--text-primary)]">30fps 帧级入出点精修</span>
                <label className="inline-flex items-center gap-1.5 text-xs text-[var(--text-secondary)]">
                  <input type="checkbox" checked={context20s} onChange={(e) => setContext20s(e.target.checked)} className="accent-[var(--accent)]" />
                  <span>前后 20s 上下文试听</span>
                </label>
              </div>
              <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
                {([
                  ['入点 (IN)', 'start', startFrame],
                  ['出点 (OUT)', 'end', endFrame],
                ] as const).map(([label, edge, val]) => (
                  <div key={edge} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3">
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-[var(--text-secondary)]">{label}</span>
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
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
                <div className="flex items-center justify-between text-xs font-semibold text-[var(--text-primary)]">
                  <span className="inline-flex items-center gap-1.5"><SlidersHorizontal className="h-3.5 w-3.5 text-[var(--accent)]" />多机位音频偏移校准</span>
                  <span className="font-mono text-[var(--accent)]">{camOffsetMs} ms</span>
                </div>
                <input type="range" min={-500} max={500} step={1} value={camOffsetMs} onChange={(e) => setCamOffsetMs(Number(e.target.value))} className="mt-2.5 w-full accent-[var(--accent)]" />
                <p className="mt-1 text-[11px] text-[var(--text-muted)]">辅机位声轨相对主机位偏移（支持 ±500ms 逐毫秒微调）</p>
              </div>
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
                <div className="mb-2 text-xs font-semibold text-[var(--text-primary)]">版本快照历史（{versions.length}）</div>
                <div className="max-h-24 space-y-1.5 overflow-y-auto">
                  {versions.map((v) => (
                    <div key={v.id} className="flex items-center justify-between gap-2 rounded-lg bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px]">
                      <span className="truncate text-[var(--text-secondary)]">v{v.version_no} · {v.note}</span>
                      <button type="button" onClick={() => void restoreVersion(v)} className="inline-flex shrink-0 items-center gap-0.5 text-[var(--accent)] hover:underline">
                        <RotateCcw className="h-3 w-3" />恢复
                      </button>
                    </div>
                  ))}
                </div>
              </div>
            </div>
            {feedback && (
              <p
                className={`rounded-xl px-3.5 py-2 text-xs ${
                  feedback.ok
                    ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                    : 'border border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
                }`}
              >
                {feedback.text}
              </p>
            )}
          </div>

          <div className="lg:col-span-5">
            <ReviewEditorControls
              cues={cues}
              onChangeCues={setCues}
              framing={framing}
              onChangeFraming={setFraming}
              audio={audio}
              onChangeAudio={setAudio}
              onSeekSec={seekTo}
            />
          </div>
        </div>
      </div>
    </div>
  );
};
