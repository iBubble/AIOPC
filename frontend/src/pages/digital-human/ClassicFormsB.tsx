import React, { useEffect, useState } from 'react';
import { Loader2, Sparkles } from 'lucide-react';
import { VoiceAuditionButton } from '@/components/common/VoiceAuditionButton';
import { api } from '@/lib/api';
import { MediaUploadField, type UploadedRef } from './MediaUploadField';
import type { VoiceItem } from './types';

export const VideoAvatarForm: React.FC<{ voices: VoiceItem[]; onSubmitted: () => void }> = ({ voices, onSubmitted }) => {
  const [subMode, setSubMode] = useState<'video_motion' | 'first_frame_segmented'>('video_motion');
  const [video, setVideo] = useState<UploadedRef | null>(null);
  const [dubMode, setDubMode] = useState<'audio' | 'text'>('audio');
  const [audio, setAudio] = useState<UploadedRef | null>(null);
  const [text, setText] = useState('');
  const [voiceId, setVoiceId] = useState(voices[0]?.id || 'default_zh_female');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (voices.length > 0 && !voices.some((v) => v.id === voiceId)) setVoiceId(voices[0].id);
  }, [voices, voiceId]);
  const selectedVoice = voices.find((v) => v.id === voiceId) ?? null;

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!video) return setError('请先上传包含人物的原视频');
    if (dubMode === 'audio' && !audio) return setError('请上传替换口播配音');
    if (dubMode === 'text' && !text.trim()) return setError('请输入需合成的口播台词');
    setSubmitting(true);
    setError(null);
    try {
      await api.post('/api/v1/digital-human/video-avatar', {
        drive_mode: subMode,
        video_asset_id: video.assetId,
        audio_asset_id: dubMode === 'audio' ? audio?.assetId : undefined,
        script: dubMode === 'text' ? text.trim() : undefined,
        voice_source: dubMode === 'text' ? 'shared' : undefined,
        voice_id: dubMode === 'text' ? voiceId : undefined,
        lipsync_mode: 'strong',
      });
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
        {([['video_motion', '原视频动作参考（配音 ≤5s）'], ['first_frame_segmented', '首帧完整音频分段']] as const).map(([k, lbl]) => (
          <button key={k} type="button" onClick={() => setSubMode(k)} className={`rounded-xl border px-3 py-2 text-xs font-medium ${subMode === k ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
            {lbl}
          </button>
        ))}
      </div>
      <MediaUploadField label="人物口播底片视频（MP4/MOV）" accept="video/*" kind="video" maxMb={150} value={video} onChange={setVideo} />
      <div className="flex gap-2">
        <button type="button" onClick={() => setDubMode('audio')} className={`flex-1 rounded-lg border py-1.5 text-xs ${dubMode === 'audio' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] text-[var(--text-secondary)]'}`}>上传音频文件</button>
        <button type="button" onClick={() => setDubMode('text')} className={`flex-1 rounded-lg border py-1.5 text-xs ${dubMode === 'text' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] text-[var(--text-secondary)]'}`}>文字合成配音</button>
      </div>
      {dubMode === 'audio' ? (
        <MediaUploadField label="目标配音音频" hint={subMode === 'video_motion' ? '≤5s 且不长于原片' : '支持长音频分段'} accept="audio/*" kind="audio" maxMb={100} value={audio} onChange={setAudio} />
      ) : (
        <div className="space-y-2">
          <div className="flex items-center gap-2">
            <select value={voiceId} onChange={(e) => setVoiceId(e.target.value)} className="studio-input min-w-0 flex-1 rounded-xl px-3 py-2 text-xs">
              {voices.length === 0 && <option value="default_zh_female">共享默认女声</option>}
              {voices.map((v) => <option key={v.id} value={v.id}>{v.name} {v.dialect ? `· ${v.dialect}` : ''}</option>)}
            </select>
            <VoiceAuditionButton voice={selectedVoice} voiceId={voiceId} />
          </div>
          <textarea rows={3} value={text} onChange={(e) => setText(e.target.value)} placeholder="输入新台词..." className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
        </div>
      )}
      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
      <button type="submit" disabled={submitting} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>开始视频人物对口型驱动</span>
      </button>
    </form>
  );
};

export const FacelessDubbingForm: React.FC<{ voices: VoiceItem[]; onSubmitted: () => void }> = ({ voices, onSubmitted }) => {
  const [video, setVideo] = useState<UploadedRef | null>(null);
  const [useAudio, setUseAudio] = useState(true);
  const [audio, setAudio] = useState<UploadedRef | null>(null);
  const [text, setText] = useState('');
  const [voiceId, setVoiceId] = useState(voices[0]?.id || 'default_zh_female');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (voices.length > 0 && !voices.some((v) => v.id === voiceId)) setVoiceId(voices[0].id);
  }, [voices, voiceId]);
  const selectedVoice = voices.find((v) => v.id === voiceId) ?? null;

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!video) return setError('请先上传需要配音解说的原视频');
    if (useAudio && !audio) return setError('请上传解说音轨');
    if (!useAudio && !text.trim()) return setError('请输入解说词');
    setSubmitting(true);
    setError(null);
    try {
      await api.post('/api/v1/digital-human/faceless-dubbing', {
        video_asset_id: video.assetId,
        audio_asset_id: useAudio ? audio?.assetId : undefined,
        script: useAudio ? undefined : text.trim(),
        voice_source: useAudio ? undefined : 'shared',
        voice_id: useAudio ? undefined : voiceId,
      });
      onSubmitted();
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交不露脸配音解说失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} className="studio-card space-y-3.5 rounded-2xl p-4">
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)]">
        自动对齐策略：画面短于旁白自动无缝循环，画面长于旁白自动智能截短，替换音轨且不重画口型。
      </div>
      <MediaUploadField label="B-Roll / 产品展示视频（≤10分钟 ≤150MB）" accept="video/*" kind="video" maxMb={150} value={video} onChange={setVideo} />
      <div className="flex gap-2">
        <button type="button" onClick={() => setUseAudio(true)} className={`flex-1 rounded-lg border py-1.5 text-xs ${useAudio ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] text-[var(--text-secondary)]'}`}>上传解说音频</button>
        <button type="button" onClick={() => setUseAudio(false)} className={`flex-1 rounded-lg border py-1.5 text-xs ${!useAudio ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] text-[var(--text-secondary)]'}`}>共享音色文字配音</button>
      </div>
      {useAudio ? (
        <MediaUploadField label="旁白解说音轨" accept="audio/*" kind="audio" maxMb={100} value={audio} onChange={setAudio} />
      ) : (
        <div className="space-y-2">
          <div className="flex items-center gap-2">
            <select value={voiceId} onChange={(e) => setVoiceId(e.target.value)} className="studio-input min-w-0 flex-1 rounded-xl px-3 py-2 text-xs">
              {voices.length === 0 && <option value="default_zh_female">共享默认女声</option>}
              {voices.map((v) => <option key={v.id} value={v.id}>{v.name} {v.dialect ? `· ${v.dialect}` : ''}</option>)}
            </select>
            <VoiceAuditionButton voice={selectedVoice} voiceId={voiceId} />
          </div>
          <textarea rows={4} value={text} onChange={(e) => setText(e.target.value)} placeholder="输入完整产品解说旁白..." className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
        </div>
      )}
      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
      <button type="submit" disabled={submitting} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>对齐音画并合成配音解说</span>
      </button>
    </form>
  );
};

export const HdFixedForm: React.FC<{ onSubmitted: () => void }> = ({ onSubmitted }) => {
  const [mainImg, setMainImg] = useState<UploadedRef | null>(null);
  const [sideImg, setSideImg] = useState<UploadedRef | null>(null);
  const [audio, setAudio] = useState<UploadedRef | null>(null);
  const [samplingMode, setSamplingMode] = useState<'spatial_tile' | 'full_stream' | 'full_frame' | 'full_offload'>('spatial_tile');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!mainImg || !audio) return setError('请上传正面主图与 3–12s 口播音频');
    setSubmitting(true);
    setError(null);
    try {
      await api.post('/api/v1/digital-human/hd-fixed', {
        main_image_asset_id: mainImg.assetId,
        side_image_asset_id: sideImg?.assetId,
        audio_asset_id: audio.assetId,
        driver_engine: 'wan22_s2v',
        resolution: '720p',
        sampling_mode: samplingMode,
        aspect_ratio: '2:3',
      });
      onSubmitted();
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交高清固定镜头失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} className="studio-card space-y-3.5 rounded-2xl p-4">
      <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2.5 text-xs leading-relaxed text-[var(--text-primary)]">
        默认采用 <strong className="font-semibold text-[var(--accent)]">Wan2.2-S2V-14B</strong> 固定机位全身/半身活体渲染与高清超分：锁定画面构图、自然头眼呼吸手势、精准口型对齐且严格零乱码字幕。
      </div>
      <MediaUploadField label="高清正面主图" accept="image/*" kind="image" maxMb={20} value={mainImg} onChange={setMainImg} />
      <MediaUploadField label="辅助侧脸人像（可选，提升转头立体一致性）" accept="image/*" kind="image" maxMb={20} value={sideImg} onChange={setSideImg} />
      <MediaUploadField label="驱动口播音频（3–12s，自动按 24fps 帧数对齐）" accept="audio/*" kind="audio" maxMb={50} value={audio} onChange={setAudio} />
      <div>
        <label className="mb-1.5 block text-xs text-[var(--text-secondary)]">采样策略（24fps 帧对齐 · 默认 2:3）</label>
        <select
          value={samplingMode}
          onChange={(e) => setSamplingMode(e.target.value as 'spatial_tile' | 'full_stream' | 'full_frame' | 'full_offload')}
          className="studio-input w-full rounded-xl px-3 py-2 text-xs"
        >
          <option value="spatial_tile">spatial_tile（空间分块 · 推荐稳态）</option>
          <option value="full_stream">full_stream（全流式低延迟）</option>
          <option value="full_frame">full_frame（整帧高保真）</option>
          <option value="full_offload">full_offload（显存卸载稳态）</option>
        </select>
      </div>
      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
      <button type="submit" disabled={submitting} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>生成高清固定镜头试用成片</span>
      </button>
    </form>
  );
};
