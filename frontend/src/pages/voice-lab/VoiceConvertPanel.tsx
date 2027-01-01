import React, { useEffect, useRef, useState } from 'react';
import { AudioWaveform, Loader2, Upload, Wand2 } from 'lucide-react';
import { VoiceAuditionButton } from '@/components/common/VoiceAuditionButton';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { AudioMiniPlayer } from './AudioMiniPlayer';
import { postAudioEndpoint } from './audioApi';
import type { VoiceProfile } from './types';
import { VoiceHistoryList } from './VoiceHistoryList';

interface VoiceConvertPanelProps {
  voices: VoiceProfile[];
}

/** 工具 ②：歌声 / 人声变声（源音频 + 目标音色 + 音高微调半音滑块 -12~+12） */
export const VoiceConvertPanel: React.FC<VoiceConvertPanelProps> = ({ voices }) => {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [sourceFile, setSourceFile] = useState<File | null>(null);
  const [targetVoiceId, setTargetVoiceId] = useState('');
  const [pitchShift, setPitchShift] = useState(0);
  const [separateBgm, setSeparateBgm] = useState(true);
  const [running, setRunning] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [resultUrl, setResultUrl] = useState('');
  const [resultIsBlob, setResultIsBlob] = useState(false);
  const [historyRefresh, setHistoryRefresh] = useState(0);

  useEffect(() => {
    return () => {
      if (resultIsBlob && resultUrl) URL.revokeObjectURL(resultUrl);
    };
  }, [resultIsBlob, resultUrl]);

  useEffect(() => {
    if (!targetVoiceId && voices.length > 0) setTargetVoiceId(voices[0].id);
  }, [targetVoiceId, voices]);

  const handleConvert = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!sourceFile || !targetVoiceId) {
      setErrorMsg('请先上传源音频并选择目标音色');
      return;
    }
    setRunning(true);
    setErrorMsg('');
    try {
      const form = new FormData();
      form.append('song', sourceFile, sourceFile.name);
      form.append('voice_id', targetVoiceId);
      form.append('target_voice_id', targetVoiceId);
      form.append('pitch_shift', String(pitchShift));
      form.append('semitone_shift', String(pitchShift));
      form.append('separate_bgm', String(separateBgm));
      form.append('output_format', 'mp3');

      const res = await postAudioEndpoint('/api/v1/voices/convert', form);
      if (!res.url) throw new Error('变声完成但未返回可播放音频');
      setResultIsBlob(res.isBlobUrl);
      setResultUrl(res.url);
      setSourceFile(null);
      setPitchShift(0);
      setSeparateBgm(true);
      if (fileRef.current) fileRef.current.value = '';
      setHistoryRefresh((n) => n + 1);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '歌声/人声变声处理失败');
    } finally {
      setRunning(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleConvert(e)} className="studio-card space-y-4 rounded-2xl p-5">
      <div>
        <h3 className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
          <Wand2 className="h-4 w-4 text-[var(--accent)]" />
          <span>歌声 / 人声变声（Voice Conversion）</span>
        </h3>
        <p className="mt-1 text-xs text-[var(--text-secondary)]">
          将源音频人声替换为指定音色，支持半音级音高微调与原伴奏保留。
        </p>
      </div>

      <input
        ref={fileRef}
        type="file"
        accept=".mp3,.wav,.m4a,.flac,audio/*"
        className="hidden"
        onChange={(e) => {
          setSourceFile(e.target.files?.[0] ?? null);
          setErrorMsg('');
        }}
      />
      <button
        type="button"
        onClick={() => fileRef.current?.click()}
        className="flex w-full items-center justify-between rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3.5 py-3 text-xs hover:border-[var(--accent)]"
      >
        <span className="flex items-center gap-2 truncate text-[var(--text-primary)]">
          <Upload className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <span className="truncate">{sourceFile ? sourceFile.name : '点击上传源音频（人声或带伴奏歌曲）'}</span>
        </span>
        {sourceFile && (
          <span className="shrink-0 font-mono text-[11px] text-[var(--text-muted)]">
            {(sourceFile.size / 1024 / 1024).toFixed(2)} MB
          </span>
        )}
      </button>

      <div>
        <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">目标音色</label>
        <div className="flex items-center gap-2">
          <select
            value={targetVoiceId}
            onChange={(e) => setTargetVoiceId(e.target.value)}
            className="studio-input min-w-0 flex-1 rounded-xl px-3 py-2 text-xs"
          >
            {voices.length === 0 && <option value="">暂无可用音色</option>}
            {voices.map((v) => (
              <option key={v.id} value={v.id}>{v.name}</option>
            ))}
          </select>
          <VoiceAuditionButton
            voice={voices.find((v) => v.id === targetVoiceId) ?? null}
            voiceId={targetVoiceId}
          />
        </div>
      </div>

      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
        <div className="flex items-center justify-between text-xs">
          <span className="font-medium text-[var(--text-secondary)]">音高微调（半音 Semitones）</span>
          <span className="font-mono font-semibold text-[var(--accent)]">
            {pitchShift > 0 ? `+${pitchShift}` : pitchShift} st
          </span>
        </div>
        <input
          type="range"
          min={-12}
          max={12}
          step={1}
          value={pitchShift}
          onChange={(e) => setPitchShift(Number(e.target.value))}
          className="mt-2 h-1.5 w-full cursor-pointer accent-[var(--accent)]"
        />
        <div className="mt-1 flex justify-between font-mono text-[10px] text-[var(--text-muted)]">
          <span>-12（低八度）</span>
          <span>0（原调）</span>
          <span>+12（高八度）</span>
        </div>
      </div>

      <label className="flex cursor-pointer items-center justify-between text-xs text-[var(--text-secondary)]">
        <span>自动分离并保留原伴奏（separate_bgm）</span>
        <input
          type="checkbox"
          checked={separateBgm}
          onChange={(e) => setSeparateBgm(e.target.checked)}
          className="h-4 w-4 accent-[var(--accent)]"
        />
      </label>

      {errorMsg && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
          {errorMsg}
        </div>
      )}

      <button
        type="submit"
        disabled={running || !sourceFile || !targetVoiceId}
        className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        {running ? <Loader2 className="h-4 w-4 animate-spin" /> : <AudioWaveform className="h-4 w-4" />}
        <span>{running ? '正在执行音色转换...' : '开始歌声 / 人声变声'}</span>
        <PointsCostBadge pricingKey="voice_convert" variant="on-accent" />
      </button>

      {resultUrl && (
        <AudioMiniPlayer src={resultUrl} label="变声输出音频" downloadName="converted-voice.mp3" autoPlay />
      )}

      <VoiceHistoryList mode="convert" title="近期变声成品" refreshKey={historyRefresh} />
    </form>
  );
};
