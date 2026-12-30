import React, { useEffect, useMemo, useRef, useState } from 'react';
import { BookmarkPlus, Download, Loader2, Play, Sparkles, Volume2 } from 'lucide-react';
import { VoiceAuditionButton } from '@/components/common/VoiceAuditionButton';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { MediaUploadField, type UploadedRef } from './MediaUploadField';
import { synthesizeMultilineWav } from './audioMixer';
import { LANGUAGES_11, type VoiceItem } from './types';

interface FacelessDubbingFormProps {
  voices: VoiceItem[];
  onVoicesReload?: () => void;
  onSubmitted: () => void;
}

export const FacelessDubbingForm: React.FC<FacelessDubbingFormProps> = ({ voices, onVoicesReload, onSubmitted }) => {
  const [video, setVideo] = useState<UploadedRef | null>(null);
  const [useAudio, setUseAudio] = useState(true);
  const [audio, setAudio] = useState<UploadedRef | null>(null);
  const [voiceMode, setVoiceMode] = useState<'system' | 'shared' | 'temp'>('shared');
  const [voiceId, setVoiceId] = useState(voices[0]?.id || 'default_zh_female');
  const [tempAudio, setTempAudio] = useState<UploadedRef | null>(null);
  const [language, setLanguage] = useState('zh');
  const [text, setText] = useState('');
  const [dubPreviewUrl, setDubPreviewUrl] = useState<string | null>(null);
  const [synthesizing, setSynthesizing] = useState(false);
  const [savingVoice, setSavingVoice] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const previewBlobRef = useRef<string | null>(null);

  const filteredVoices = useMemo(() => {
    if (voiceMode === 'system') {
      const sys = voices.filter((v) => v.is_system || v.source === 'system' || v.source === 'preset' || v.source === 'builtin');
      return sys.length > 0 ? sys : voices;
    }
    return voices;
  }, [voices, voiceMode]);

  useEffect(() => {
    if (filteredVoices.length > 0 && !filteredVoices.some((v) => v.id === voiceId)) {
      setVoiceId(filteredVoices[0].id);
    }
  }, [filteredVoices, voiceId]);

  useEffect(() => () => { if (previewBlobRef.current) URL.revokeObjectURL(previewBlobRef.current); }, []);
  const selectedVoice = filteredVoices.find((v) => v.id === voiceId) ?? null;

  const handleGenerateDub = async () => {
    if (!text.trim()) return setError('请输入解说文字');
    setSynthesizing(true);
    setError(null);
    setNotice(null);
    try {
      const res = await synthesizeMultilineWav({ script: text.trim(), lockedLang: language, voiceId });
      if (previewBlobRef.current) URL.revokeObjectURL(previewBlobRef.current);
      previewBlobRef.current = res.previewUrl;
      setDubPreviewUrl(res.previewUrl);
      setNotice('解说音频已生成，可在线试听、下载或直接对齐视频合成。');
    } catch (err) {
      setError(err instanceof Error ? err.message : '生成解说音频失败');
    } finally {
      setSynthesizing(false);
    }
  };

  const handleSaveTempToShared = async () => {
    if (!tempAudio) return;
    setSavingVoice(true);
    setError(null);
    setNotice(null);
    try {
      const created = await api.post<{ id?: string; voice_id?: string }>('/api/v1/digital-human/faceless-dubbing/save-voice', {
        name: tempAudio.filename.replace(/\.[^.]+$/, '') || '解说克隆音色',
        temp_audio_asset_id: tempAudio.assetId,
        dialect: 'standard',
        authorized_confirmed: true,
        authorized: true,
        language,
      });
      const newId = created.id || created.voice_id;
      onVoicesReload?.();
      if (newId) setVoiceId(newId);
      setVoiceMode('shared');
      setNotice('已将该临时音色保存到共享音色库并自动选中');
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存到共享音色库失败');
    } finally {
      setSavingVoice(false);
    }
  };

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!video) return setError('请先上传需要配音解说的原视频');
    if (useAudio && !audio) return setError('请上传解说音轨');
    if (!useAudio && !text.trim()) return setError('请输入解说词');
    if (!useAudio && voiceMode === 'temp' && !tempAudio) return setError('请上传临时参考音色音频');
    setSubmitting(true);
    setError(null);
    try {
      await api.post('/api/v1/digital-human/faceless-dubbing', {
        video_asset_id: video.assetId,
        audio_asset_id: useAudio ? audio?.assetId : undefined,
        script: useAudio ? undefined : text.trim(),
        language: useAudio ? undefined : language,
        voice_source: useAudio ? undefined : voiceMode,
        voice_id: useAudio || voiceMode === 'temp' ? undefined : voiceId,
        temp_audio_asset_id: !useAudio && voiceMode === 'temp' ? tempAudio?.assetId : undefined,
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
        <button type="button" onClick={() => setUseAudio(false)} className={`flex-1 rounded-lg border py-1.5 text-xs ${!useAudio ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] text-[var(--text-secondary)]'}`}>输入文字 · 11 语种配音</button>
      </div>
      {useAudio ? (
        <MediaUploadField label="旁白解说音轨" accept="audio/*" kind="audio" maxMb={100} value={audio} onChange={setAudio} />
      ) : (
        <div className="space-y-2.5">
          <div className="grid grid-cols-3 gap-1.5">
            {([['system', '系统内置'], ['shared', '共享音色库'], ['temp', '临时参考音色']] as const).map(([k, lbl]) => (
              <button key={k} type="button" onClick={() => setVoiceMode(k)} className={`rounded-lg border py-1.5 text-[11px] font-medium ${voiceMode === k ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{lbl}</button>
            ))}
          </div>
          {voiceMode === 'temp' ? (
            <div className="space-y-2">
              <MediaUploadField label="上传参考人声（3–20s 授权单人语音）" accept="audio/*" kind="audio" maxMb={80} value={tempAudio} onChange={setTempAudio} />
              {tempAudio && (
                <button type="button" disabled={savingVoice} onClick={() => void handleSaveTempToShared()} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] disabled:opacity-50">
                  {savingVoice ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <BookmarkPlus className="h-3.5 w-3.5" />}
                  <span>将此临时音色保存到共享音色库</span>
                </button>
              )}
            </div>
          ) : (
            <div className="flex items-center gap-2">
              <select value={voiceId} onChange={(e) => setVoiceId(e.target.value)} className="studio-input min-w-0 flex-1 rounded-xl px-3 py-2 text-xs">
                {filteredVoices.length === 0 && <option value="default_zh_female">共享默认女声</option>}
                {filteredVoices.map((v) => <option key={v.id} value={v.id}>{v.name} {v.dialect ? `· ${v.dialect}` : ''}</option>)}
              </select>
              <VoiceAuditionButton voice={selectedVoice} voiceId={voiceId} />
            </div>
          )}
          <select value={language} onChange={(e) => setLanguage(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
            {LANGUAGES_11.map((l) => <option key={l.code} value={l.code}>{l.label}</option>)}
          </select>
          <textarea rows={4} maxLength={200} value={text} onChange={(e) => setText(e.target.value)} placeholder="输入完整产品解说旁白（≤200 字，支持翻译为目标语言）..." className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          <div className="flex flex-wrap items-center gap-2">
            <button type="button" disabled={synthesizing || !text.trim()} onClick={() => void handleGenerateDub()} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] disabled:opacity-50">
              {synthesizing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
              <span>生成解说音频并试听</span>
            </button>
            {dubPreviewUrl && (
              <a href={dubPreviewUrl} download="解说音频.wav" className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)]">
                <Download className="h-3.5 w-3.5" /> <span>下载解说音频</span>
              </a>
            )}
          </div>
          {dubPreviewUrl && (
            <div className="flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5">
              <Volume2 className="h-4 w-4 text-[var(--accent)]" />
              <audio src={dubPreviewUrl} controls className="h-8 flex-1" />
            </div>
          )}
        </div>
      )}
      {notice && <div className="rounded-xl bg-[var(--status-ok-soft)] px-3 py-2 text-xs text-[var(--status-ok)]">{notice}</div>}
      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
      <button type="submit" disabled={submitting} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>对齐音画并合成配音解说</span>
        <PointsCostBadge pricingKey="digital_human_faceless" variant="on-accent" />
      </button>
    </form>
  );
};
