import React, { useEffect, useRef, useState } from 'react';
import { Eye, EyeOff, Loader2, Play, Sparkles, Volume2, Wand2 } from 'lucide-react';
import { VoiceLibrarySelector } from '@/components/common/VoiceLibrarySelector';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { filterVoicesByCategory } from '@/lib/voiceCatalog';
import { MediaUploadField, type UploadedRef } from './MediaUploadField';
import { probeMediaDurationSec, synthesizeMultilineWav } from './audioMixer';
import { EXPRESSION_STYLES_6, LANGUAGES_11, type VoiceItem } from './types';

export const VideoAvatarForm: React.FC<{ voices: VoiceItem[]; onSubmitted: () => void }> = ({ voices, onSubmitted }) => {
  const [subMode, setSubMode] = useState<'video_motion' | 'first_frame_segmented'>('video_motion');
  const [video, setVideo] = useState<UploadedRef | null>(null);
  const [previewOpen, setPreviewOpen] = useState(false);
  const [previewErr, setPreviewErr] = useState<string | null>(null);
  const [dubMode, setDubMode] = useState<'audio' | 'text'>('audio');
  const [audio, setAudio] = useState<UploadedRef | null>(null);
  const [audioDurSec, setAudioDurSec] = useState<number | null>(null);
  const [text, setText] = useState('');
  const [language, setLanguage] = useState('zh');
  const [expressionStyle, setExpressionStyle] = useState('natural');
  const [voiceMode, setVoiceMode] = useState<'shared' | 'system' | 'temp'>('shared');
  const [voiceId, setVoiceId] = useState(voices[0]?.id || 'default_zh_female');
  const [tempAudio, setTempAudio] = useState<UploadedRef | null>(null);
  const [synthPreviewUrl, setSynthPreviewUrl] = useState<string | null>(null);
  const [synthesizing, setSynthesizing] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const previewUrlRef = useRef<string | null>(null);

  useEffect(() => {
    if (voiceMode === 'temp') return;
    const list = filterVoicesByCategory(voices, voiceMode);
    if (list.length > 0 && !list.some((v) => v.id === voiceId)) setVoiceId(list[0].id);
  }, [voices, voiceMode, voiceId]);

  useEffect(() => () => { if (previewUrlRef.current) URL.revokeObjectURL(previewUrlRef.current); }, []);

  useEffect(() => {
    setPreviewOpen(false);
    setPreviewErr(null);
  }, [video?.assetId]);

  useEffect(() => {
    let active = true;
    if (!audio?.rawFile) { setAudioDurSec(null); return; }
    void probeMediaDurationSec(audio.rawFile).then((d) => {
      if (active && d > 0) setAudioDurSec(d);
    });
    return () => { active = false; };
  }, [audio]);

  const overFiveSec = subMode === 'video_motion' && audioDurSec !== null && audioDurSec > 5;

  const handleSynthPreview = async () => {
    if (!text.trim()) return setError('请输入需合成的口播台词');
    setSynthesizing(true);
    setError(null);
    try {
      const res = await synthesizeMultilineWav({ script: text.trim(), lockedLang: language, voiceId });
      if (previewUrlRef.current) URL.revokeObjectURL(previewUrlRef.current);
      previewUrlRef.current = res.previewUrl;
      setSynthPreviewUrl(res.previewUrl);
      if (res.durationSec > 0) setAudioDurSec(res.durationSec);
    } catch (err) {
      setError(err instanceof Error ? err.message : '口播试听合成失败');
    } finally {
      setSynthesizing(false);
    }
  };

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!video) return setError('请先上传包含人物的原视频');
    if (dubMode === 'audio' && !audio) return setError('请上传替换口播配音');
    if (dubMode === 'text' && !text.trim()) return setError('请输入需合成的口播台词');
    if (dubMode === 'text' && voiceMode === 'temp' && !tempAudio) return setError('请上传临时参考音色音频');
    setSubmitting(true);
    setError(null);
    try {
      await api.post('/api/v1/digital-human/video-avatar', {
        drive_mode: subMode,
        video_asset_id: video.assetId,
        audio_asset_id: dubMode === 'audio' ? audio?.assetId : undefined,
        script: dubMode === 'text' ? text.trim() : undefined,
        language,
        expression_style: expressionStyle,
        voice_source: dubMode === 'text' ? voiceMode : undefined,
        voice_id: dubMode === 'text' && voiceMode !== 'temp' ? voiceId : undefined,
        temp_audio_asset_id: dubMode === 'text' && voiceMode === 'temp' ? tempAudio?.assetId : undefined,
        lipsync_mode: 'strong',
      });
      if (previewUrlRef.current) {
        URL.revokeObjectURL(previewUrlRef.current);
        previewUrlRef.current = null;
      }
      revokeBlobUrl(video.previewUrl);
      revokeBlobUrl(audio?.previewUrl);
      revokeBlobUrl(tempAudio?.previewUrl);
      setSubMode('video_motion');
      setVideo(null);
      setPreviewOpen(false);
      setPreviewErr(null);
      setDubMode('audio');
      setAudio(null);
      setTempAudio(null);
      setVoiceMode('shared');
      setAudioDurSec(null);
      setText('');
      setLanguage('zh');
      setExpressionStyle('natural');
      setSynthPreviewUrl(null);
      onSubmitted();
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交视频人物口播失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} className="studio-card space-y-3.5 rounded-2xl p-4">
      <div className="grid grid-cols-2 gap-2">
        {([['video_motion', '原视频动作参考（配音 ≤5s）'], ['first_frame_segmented', '视频首帧 · 完整音频分段']] as const).map(([k, lbl]) => (
          <button key={k} type="button" onClick={() => setSubMode(k)} className={`rounded-xl border px-3 py-2 text-xs font-medium ${subMode === k ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
            {lbl}
          </button>
        ))}
      </div>
      <MediaUploadField label="人物口播底片视频（MP4/MOV）" accept="video/*" kind="video" maxMb={150} value={video} onChange={setVideo} />
      {video?.previewUrl && (
        <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-[11px] text-[var(--text-muted)]">默认关闭自动解码播放以防闪屏，上传文件已保留</span>
            <button type="button" onClick={() => { setPreviewErr(null); setPreviewOpen((v) => !v); }} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)]">
              {previewOpen ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
              <span>{previewOpen ? '关闭视频预览' : '手动预览视频'}</span>
            </button>
          </div>
          {previewOpen && (
            <video src={video.previewUrl} controls preload="none" className="max-h-48 w-full rounded-lg bg-[var(--bg-input)] object-contain" onError={() => { setPreviewOpen(false); setPreviewErr('此视频解码预览异常，已自动关闭预览，可直接提交生成或转 H.264 MP4。'); }} />
          )}
          {previewErr && <p className="text-[11px] text-[var(--status-warn)]">{previewErr}</p>}
        </div>
      )}
      <div className="flex gap-2">
        <button type="button" onClick={() => setDubMode('audio')} className={`flex-1 rounded-lg border py-1.5 text-xs ${dubMode === 'audio' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] text-[var(--text-secondary)]'}`}>上传音频 · 保留原声</button>
        <button type="button" onClick={() => setDubMode('text')} className={`flex-1 rounded-lg border py-1.5 text-xs ${dubMode === 'text' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] text-[var(--text-secondary)]'}`}>口播文字 · 合成驱动</button>
      </div>
      {dubMode === 'audio' ? (
        <MediaUploadField label="目标配音音频" hint={subMode === 'video_motion' ? '≤5s 且不长于原片' : '支持长音频分段'} accept="audio/*" kind="audio" maxMb={100} value={audio} onChange={setAudio} />
      ) : (
        <div className="space-y-2">
          <div className="grid grid-cols-2 gap-2">
            <select value={language} onChange={(e) => setLanguage(e.target.value)} className="studio-input rounded-xl px-2.5 py-2 text-xs">
              {LANGUAGES_11.map((l) => <option key={l.code} value={l.code}>{l.label}</option>)}
            </select>
            <select value={expressionStyle} onChange={(e) => setExpressionStyle(e.target.value)} className="studio-input rounded-xl px-2.5 py-2 text-xs">
              {EXPRESSION_STYLES_6.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
            </select>
          </div>
          <VoiceLibrarySelector
            label="口播音色"
            voices={voices}
            voiceMode={voiceMode}
            onVoiceModeChange={(m) => {
              if (m === 'shared' || m === 'system' || m === 'temp') setVoiceMode(m);
            }}
            voiceId={voiceId}
            onVoiceIdChange={setVoiceId}
            tempSlot={
              <MediaUploadField label="临时参考音频（3–15s 清晰人声）" accept="audio/*" kind="audio" maxMb={20} value={tempAudio} onChange={setTempAudio} />
            }
          />
          <textarea rows={3} maxLength={200} value={text} onChange={(e) => setText(e.target.value)} placeholder="输入新台词（≤200 字）..." className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          <button type="button" disabled={synthesizing || !text.trim()} onClick={() => void handleSynthPreview()} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] disabled:opacity-50">
            {synthesizing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
            <span>合成试听并检测时长</span>
          </button>
          {synthPreviewUrl && (
            <div className="flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5">
              <Volume2 className="h-4 w-4 text-[var(--accent)]" />
              <audio src={synthPreviewUrl} controls className="h-8 flex-1" />
            </div>
          )}
        </div>
      )}
      {overFiveSec && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-3 py-2 text-xs text-[var(--status-warn)]">
          <span>当前音频时长约 {audioDurSec?.toFixed(1)}s（超过原视频动作参考 5s 限制）</span>
          <button type="button" onClick={() => setSubMode('first_frame_segmented')} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)]">
            <Wand2 className="h-3 w-3" /> 改用视频首帧，保留完整口播
          </button>
        </div>
      )}
      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
      <button type="submit" disabled={submitting} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>{subMode === 'first_frame_segmented' ? '按视频首帧生成完整口播' : '开始视频人物对口型驱动'}</span>
        <PointsCostBadge pricingKey="digital_human" variant="on-accent" />
      </button>
    </form>
  );
};
