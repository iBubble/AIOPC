import React, { useRef, useState } from 'react';
import { AlertTriangle, CheckCircle2, Loader2, Mic, ShieldCheck, Square, Upload } from 'lucide-react';
import { api } from '@/lib/api';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { AudioMiniPlayer } from './AudioMiniPlayer';
import { useAudioRecorder } from './useAudioRecorder';

interface VoiceCloneSectionProps {
  onCloned: (newVoiceId?: string) => void;
  onNotify: (msg: string) => void;
}

/** 左栏：3–20s 声音克隆（支持音频上传/麦克风直录、时长区间检测与强制授权勾选） */
export const VoiceCloneSection: React.FC<VoiceCloneSectionProps> = ({ onCloned, onNotify }) => {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const recorder = useAudioRecorder('voice-clone-sample.webm');
  const [name, setName] = useState('');
  const [authorized, setAuthorized] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  const dur = recorder.recording ? recorder.elapsedSec : recorder.durationSec;
  const durValid = dur === null ? true : dur >= 3 && dur <= 20;
  const durBadge =
    dur === null
      ? { text: '建议 3–20s 清晰单人干声', color: 'var(--text-muted)', bg: 'var(--bg-elevated)' }
      : dur < 3
        ? { text: `当前 ${dur}s（短于 3s，请补充录制）`, color: 'var(--status-warn)', bg: 'var(--status-warn-soft)' }
        : dur > 20
          ? { text: `当前 ${dur}s（超过 20s，建议裁剪至 20s 内）`, color: 'var(--status-err)', bg: 'var(--status-err-soft)' }
          : { text: `当前 ${dur}s · 处于 3–20s 最佳克隆区间`, color: 'var(--status-ok)', bg: 'var(--status-ok-soft)' };

  const canSubmit = Boolean(name.trim() && recorder.audioFile && authorized && durValid && !submitting && !recorder.recording);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!authorized) {
      setErrorMsg('必须先勾选声音主体合法授权声明后方可提交克隆');
      return;
    }
    if (!name.trim() || !recorder.audioFile) {
      setErrorMsg('请填写音色名称并提供 3–20s 清晰人声样本');
      return;
    }
    setSubmitting(true);
    setErrorMsg('');
    try {
      const form = new FormData();
      form.append('name', name.trim());
      form.append('audio', recorder.audioFile, recorder.audioFile.name);
      form.append('authorized_confirmed', 'true');
      if (recorder.durationSec !== null) form.append('duration_sec', String(recorder.durationSec));
      const res = await api.post<Record<string, unknown>>('/api/v1/voices/clone', form);
      const createdId = typeof res?.id === 'string' ? res.id : typeof res?.voice_id === 'string' ? res.voice_id : undefined;
      setName('');
      setAuthorized(false);
      recorder.clear();
      if (fileRef.current) fileRef.current.value = '';
      onNotify('声音克隆成功，已实时同步至共享音色库与数字人模块');
      onCloned(createdId);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '声音克隆失败，请检查音频质量后重试');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="studio-card space-y-4 rounded-2xl p-5">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Mic className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">3–20s 声音克隆入库</h2>
        </div>
        <span className="rounded-full px-2.5 py-0.5 font-mono text-[11px] font-medium" style={{ color: durBadge.color, backgroundColor: durBadge.bg }}>
          {durBadge.text}
        </span>
      </div>

      <div>
        <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">音色档案名称</label>
        <input
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={60}
          placeholder="例如：创始人品牌口播音色 / 主播温润女声"
          className="studio-input w-full rounded-xl px-3.5 py-2 text-sm"
        />
      </div>

      {/* 上传或浏览器麦克风直录 */}
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        <input
          ref={fileRef}
          type="file"
          accept=".wav,.mp3,.m4a,.webm,audio/*"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0];
            if (f) void recorder.setExternalFile(f);
          }}
        />
        <button
          type="button"
          onClick={() => fileRef.current?.click()}
          disabled={recorder.recording}
          className="flex flex-col items-center justify-center gap-1.5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3 py-5 text-xs text-[var(--text-primary)] transition-colors hover:border-[var(--accent)] disabled:opacity-45"
        >
          <Upload className="h-5 w-5 text-[var(--accent)]" />
          <span className="font-medium">上传 3–20s 干声样本</span>
          <span className="text-[11px] text-[var(--text-muted)]">WAV / MP3 / M4A</span>
        </button>

        <button
          type="button"
          onClick={() => (recorder.recording ? recorder.stop() : void recorder.start())}
          className={`flex flex-col items-center justify-center gap-1.5 rounded-xl border px-3 py-5 text-xs transition-colors ${
            recorder.recording
              ? 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
              : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-primary)] hover:border-[var(--accent)]'
          }`}
        >
          {recorder.recording ? <Square className="h-5 w-5 fill-current" /> : <Mic className="h-5 w-5 text-[var(--accent)]" />}
          <span className="font-medium">{recorder.recording ? `点击停止录制（${recorder.elapsedSec}s）` : '麦克风在线直录'}</span>
          <span className="text-[11px] opacity-80">请保持环境安静，语速自然清晰</span>
        </button>
      </div>

      {recorder.previewUrl && (
        <AudioMiniPlayer
          src={recorder.previewUrl}
          label={`样本预览：${recorder.audioFile?.name || '录音片段'}${recorder.durationSec ? ` (${recorder.durationSec}s)` : ''}`}
          downloadName={recorder.audioFile?.name || 'clone-sample.webm'}
        />
      )}

      {/* 强制授权合规复选框 */}
      <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3.5 text-xs leading-relaxed text-[var(--text-primary)]">
        <input
          type="checkbox"
          checked={authorized}
          onChange={(e) => setAuthorized(e.target.checked)}
          className="mt-0.5 h-4 w-4 shrink-0 accent-[var(--accent)]"
        />
        <span>
          <strong className="inline-flex items-center gap-1 text-[var(--accent)]">
            <ShieldCheck className="h-3.5 w-3.5" />
            强制合规授权确认：
          </strong>
          我已获得该声音主体的合法授权，仅用于合规创作（未勾选将禁止提交克隆）。
        </span>
      </label>

      {(errorMsg || recorder.error) && (
        <div className="flex items-start gap-2 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          <span>{errorMsg || recorder.error}</span>
        </div>
      )}

      <button
        type="submit"
        disabled={!canSubmit}
        className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:cursor-not-allowed disabled:opacity-45"
      >
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <CheckCircle2 className="h-4 w-4" />}
        <span>{submitting ? '正在提取声纹并入库...' : '提交声音克隆并同步共享库'}</span>
        <PointsCostBadge pricingKey="voice_clone" variant="on-accent" />
      </button>
    </form>
  );
};
