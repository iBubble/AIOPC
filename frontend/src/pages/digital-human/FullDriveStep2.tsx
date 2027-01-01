import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Download, Loader2, Play, Volume2 } from 'lucide-react';
import { VoiceLibrarySelector } from '@/components/common/VoiceLibrarySelector';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { uploadFileDirect } from '@/lib/uploader';
import { findVoiceCategory } from '@/lib/voiceCatalog';
import { MediaUploadField, type UploadedRef } from './MediaUploadField';
import { InlineVoiceCloneBox } from './InlineVoiceCloneBox';
import { parseMultilingualLines, synthesizeMultilineWav, type StitchedAudioClip, type StitchedAudioSegment } from './audioMixer';
import {
  FULL_DRIVE_LANGUAGES,
  type FullDriveAudioSource,
  type FullDriveChannelChoice,
  type VoiceItem,
} from './types';

export interface SynthesizedSpeechState {
  file: File;
  previewUrl: string;
  assetId?: string;
  segments: StitchedAudioSegment[];
  clips?: StitchedAudioClip[];
  durationSec: number;
}

interface FullDriveStep2Props {
  channelChoice: FullDriveChannelChoice;
  audioSource: FullDriveAudioSource;
  onAudioSourceChange: (s: FullDriveAudioSource) => void;
  language: string;
  onLanguageChange: (lang: string) => void;
  script: string;
  onScriptChange: (text: string) => void;
  voices: VoiceItem[];
  voiceId: string;
  onVoiceChange: (id: string) => void;
  onVoiceCloned: (newId: string) => void;
  uploadedAudio: UploadedRef | null;
  onUploadedAudioChange: (next: UploadedRef | null) => void;
  audioUrl: string;
  onAudioUrlChange: (url: string) => void;
  ttsTaskId: string;
  onTtsTaskIdChange: (id: string) => void;
  synthAudio: SynthesizedSpeechState | null;
  onSynthAudioChange: (next: SynthesizedSpeechState | null) => void;
}

const SOURCE_TABS: Array<{ id: FullDriveAudioSource; label: string }> = [
  { id: 'tts', label: '文案配音' },
  { id: 'upload', label: '本地音频 ≤32M' },
  { id: 'url', label: '公网音频直链' },
  { id: 'tts_task', label: 'TTS 任务编号' },
];

export const FullDriveStep2: React.FC<FullDriveStep2Props> = (props) => {
  const {
    channelChoice, audioSource, onAudioSourceChange, language, onLanguageChange,
    script, onScriptChange, voices, voiceId, onVoiceChange, onVoiceCloned,
    uploadedAudio, onUploadedAudioChange, audioUrl, onAudioUrlChange,
    ttsTaskId, onTtsTaskIdChange, synthAudio, onSynthAudioChange,
  } = props;
  const [synthLoading, setSynthLoading] = useState(false);
  const [voiceMode, setVoiceMode] = useState<'shared' | 'system'>(() => findVoiceCategory(voices, voiceId) ?? 'shared');
  const [msg, setMsg] = useState<string | null>(null);
  const audioRef = useRef<HTMLAudioElement | null>(null);

  useEffect(() => {
    const cat = findVoiceCategory(voices, voiceId);
    if (cat) setVoiceMode(cat);
  }, [voices, voiceId]);

  const currentLang = FULL_DRIVE_LANGUAGES.find((l) => l.code === language);
  const parsedChunks = useMemo(() => {
    if (audioSource !== 'tts' || !script.trim()) return [];
    return parseMultilingualLines(script, language || undefined);
  }, [audioSource, script, language]);
  const hasThai = language === 'th' || parsedChunks.some((c) => c.language === 'th');

  const handleSynthPreview = async () => {
    if (!script.trim()) return setMsg('请先输入口播文案再合成试听');
    setSynthLoading(true);
    setMsg('正在切分多语种片段并合成...');
    try {
      const res = await synthesizeMultilineWav({
        script,
        lockedLang: language || undefined,
        voiceId,
        onProgress: setMsg,
      });
      const uploaded = await uploadFileDirect(res.file, 'dh_tts_stitched').catch(() => null);
      if (synthAudio?.previewUrl) URL.revokeObjectURL(synthAudio.previewUrl);
      onSynthAudioChange({
        file: res.file,
        previewUrl: res.previewUrl,
        assetId: uploaded?.id,
        segments: res.segments,
        clips: res.clips,
        durationSec: res.durationSec,
      });
      setMsg(`已以 0.22s 静音间隔拼接为单条 WAV（共 ${res.segments.length} 个语段），可试听或前往下一步执行台词智能编排`);
    } catch (e) {
      setMsg(e instanceof Error ? e.message : '多语种合成试听失败');
    } finally {
      setSynthLoading(false);
    }
  };

  const handleDirectAudioFromClone = async (file: File) => {
    if (file.size > 32 * 1024 * 1024) return setMsg('录音样本不能超过 32 MiB');
    setMsg('正在上传原声录音直用...');
    try {
      const asset = await uploadFileDirect(file, 'dh_audio');
      onUploadedAudioChange({
        assetId: asset.id,
        filename: asset.filename || file.name,
        size: asset.size || file.size,
        previewUrl: URL.createObjectURL(file),
        rawFile: file,
      });
      onAudioSourceChange('upload');
      setMsg('已切换为「本地音频 · 原声直用」，保留原节奏与台词');
    } catch (e) {
      setMsg(e instanceof Error ? e.message : '上传直用录音失败');
    }
  };

  const jumpToSeg = (startSec: number) => {
    if (!audioRef.current) return;
    audioRef.current.currentTime = startSec;
    void audioRef.current.play().catch(() => {});
  };

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-4">
        {SOURCE_TABS.map((t) => (
          <button key={t.id} type="button" onClick={() => onAudioSourceChange(t.id)} className={`rounded-xl border px-2 py-2 text-[11px] font-semibold transition-colors ${audioSource === t.id ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
            {t.label}
          </button>
        ))}
      </div>

      {audioSource === 'tts' && (
        <div className="space-y-3">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">口播语言（选「自动识别」支持单文本框按行混排）</label>
            <select value={language} onChange={(e) => onLanguageChange(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
              {FULL_DRIVE_LANGUAGES.map((l) => <option key={l.code || 'auto'} value={l.code}>{l.label}</option>)}
            </select>
            {(currentLang?.hint || hasThai) && (
              <p className="mt-1.5 rounded-lg bg-[var(--avatar-surface)] px-3 py-1.5 text-[11px] text-[var(--avatar-accent)]">
                {currentLang?.hint || '检测到泰语（th）混排：将由独立 MMS 音色通道合成，仅限非商业测试使用。'}
              </p>
            )}
          </div>
          <div>
            <div className="mb-1 flex items-center justify-between text-xs">
              <label className="font-medium text-[var(--text-secondary)]">口播文案（支持如 中文：...\n英语：... 按行混排）</label>
              <span className="font-mono text-[11px] text-[var(--text-muted)]">{script.length} 字 · {parsedChunks.length} 块</span>
            </div>
            <textarea rows={4} value={script} onChange={(e) => { onScriptChange(e.target.value); if (synthAudio) onSynthAudioChange(null); }} placeholder={'支持单语种或按行混排示例：\n中文：欢迎来到 OPC工作站。\n英语：Welcome to our digital human studio.'} className="studio-input w-full rounded-xl px-3.5 py-2.5 text-xs leading-relaxed" />
          </div>
          <VoiceLibrarySelector
            label="配音音色"
            variant="purple"
            allowTemp={false}
            voices={voices}
            voiceMode={voiceMode}
            onVoiceModeChange={(m) => {
              if (m === 'shared' || m === 'system') setVoiceMode(m);
            }}
            voiceId={voiceId}
            onVoiceIdChange={onVoiceChange}
          />
          <div className="flex flex-wrap items-center justify-end gap-2">
            <button type="button" onClick={() => void handleSynthPreview()} disabled={synthLoading} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--avatar-border)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--avatar-accent)] hover:text-[var(--avatar-accent)]">
              {synthLoading ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
              <span>合成配音试听</span>
              <PointsCostBadge pricingKey="voice_tts" variant="subtle" />
            </button>
          </div>
          {synthAudio && (
            <div className="space-y-2 rounded-xl border border-[var(--avatar-border)] bg-[var(--bg-elevated)] p-3">
              <div className="flex items-center justify-between text-xs">
                <span className="inline-flex items-center gap-1.5 font-medium text-[var(--avatar-accent)]"><Volume2 className="h-4 w-4" /> 拼接 WAV 试听（0.22s 静音衔接）</span>
                <a href={synthAudio.previewUrl} download="口播录音.wav" className="inline-flex items-center gap-1 text-[11px] text-[var(--text-primary)] hover:underline"><Download className="h-3 w-3" /> 保存配音</a>
              </div>
              <audio ref={audioRef} src={synthAudio.previewUrl} controls className="h-8 w-full" />
              {synthAudio.segments.length > 1 && (
                <div className="flex flex-wrap gap-1.5">
                  {synthAudio.segments.map((s, idx) => (
                    <button key={`${s.label}-${idx}`} type="button" onClick={() => jumpToSeg(s.startSec)} className="rounded-md border border-[var(--avatar-border)] bg-[var(--bg-surface)] px-2 py-0.5 text-[10px] text-[var(--avatar-accent)]">{s.label} ({s.startSec.toFixed(1)}s)</button>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>
      )}

      {audioSource === 'upload' && (
        <div className="space-y-2.5">
          <MediaUploadField label="上传本地口播音频（WAV/MP3/M4A，≤32 MiB）" hint="保留原节奏 · 最长 60 分钟" accept="audio/*" kind="audio" maxMb={32} value={uploadedAudio} onChange={onUploadedAudioChange} purple />
          {uploadedAudio?.previewUrl && <audio src={uploadedAudio.previewUrl} controls className="h-8 w-full" />}
          <input
            type="text"
            value={script}
            onChange={(e) => onScriptChange(e.target.value)}
            placeholder="可选：填入原音校对文案（第 3 步「台词智能编排」可免二次语音识别直接对齐节拍）"
            className="studio-input w-full rounded-xl px-3 py-1.5 text-xs"
          />
        </div>
      )}

      {audioSource === 'url' && (
        <div className="space-y-2">
          <label className="block text-xs font-medium text-[var(--text-secondary)]">公网音频直链（仅限 http/https 直指音频文件，端口限 80/443）</label>
          <input type="url" value={audioUrl} onChange={(e) => onAudioUrlChange(e.target.value)} placeholder="https://example.com/audio/speech.mp3" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          {/^https?:\/\/\S+/i.test(audioUrl.trim()) && <audio src={audioUrl.trim()} controls preload="none" className="h-8 w-full" />}
        </div>
      )}

      {audioSource === 'tts_task' && (
        <div className="space-y-2">
          <label className="block text-xs font-medium text-[var(--text-secondary)]">云端通道 / 本机已完成的 TTS 配音任务编号</label>
          <input type="text" value={ttsTaskId} onChange={(e) => onTtsTaskIdChange(e.target.value)} placeholder="填入同账户已完成的 tts_task_id（勿填视频任务编号）" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          <p className="text-[11px] text-[var(--text-muted)]">仅限当前账户与渠道已完成的配音任务编号，可免上传直接复用云端音频。</p>
        </div>
      )}

      <InlineVoiceCloneBox language={language || 'zh'} channelChoice={channelChoice} onDirectAudio={handleDirectAudioFromClone} onVoiceCloned={onVoiceCloned} />
      {msg && <p className="text-xs text-[var(--avatar-accent)]">{msg}</p>}
    </div>
  );
};
