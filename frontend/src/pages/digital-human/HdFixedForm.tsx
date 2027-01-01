import React, { useEffect, useState } from 'react';
import { Loader2, Play, RotateCcw, Sparkles, Volume2 } from 'lucide-react';
import { VoiceLibrarySelector } from '@/components/common/VoiceLibrarySelector';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { filterVoicesByCategory } from '@/lib/voiceCatalog';
import { MediaUploadField, type UploadedRef } from './MediaUploadField';
import { synthesizeMultilineWav } from './audioMixer';
import {
  buildDefaultPerformancePrompt,
  EXPRESSION_STYLES_6,
  LANGUAGES_11,
  TEXT_AVATAR_ENGINES,
  type LivingAvatarEngine,
  type VoiceItem,
} from './types';

interface HdFixedFormProps {
  voices?: VoiceItem[];
  onSubmitted: () => void;
}

export const HdFixedForm: React.FC<HdFixedFormProps> = ({ voices = [], onSubmitted }) => {
  const [mainImg, setMainImg] = useState<UploadedRef | null>(null);
  const [sideImg, setSideImg] = useState<UploadedRef | null>(null);
  const [speechMode, setSpeechMode] = useState<'audio' | 'text'>('audio');
  const [audio, setAudio] = useState<UploadedRef | null>(null);
  const [language, setLanguage] = useState('zh');
  const [voiceMode, setVoiceMode] = useState<'shared' | 'system' | 'temp'>('shared');
  const [voiceId, setVoiceId] = useState(voices[0]?.id || 'default_zh_female');
  const [tempAudio, setTempAudio] = useState<UploadedRef | null>(null);
  const [script, setScript] = useState('');
  const [ttsPreviewUrl, setTtsPreviewUrl] = useState<string | null>(null);
  const [ttsDurSec, setTtsDurSec] = useState<number | null>(null);
  const [synthesizing, setSynthesizing] = useState(false);
  const [driverEngine, setDriverEngine] = useState<LivingAvatarEngine>('wan22_s2v');
  const [expressionStyle, setExpressionStyle] = useState('natural');
  const [performancePrompt, setPerformancePrompt] = useState(() => buildDefaultPerformancePrompt('natural'));
  const [aspectRatio, setAspectRatio] = useState('2:3');
  const [samplingMode, setSamplingMode] = useState<'spatial_tile' | 'full_stream' | 'full_frame' | 'full_offload'>('spatial_tile');
  const [durationSec, setDurationSec] = useState(8);
  const [autoMatch24Fps, setAutoMatch24Fps] = useState(true);
  const [seed, setSeed] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (voiceMode === 'temp') return;
    const list = filterVoicesByCategory(voices, voiceMode);
    if (list.length > 0 && !list.some((v) => v.id === voiceId)) setVoiceId(list[0].id);
  }, [voices, voiceMode, voiceId]);

  const handleSynthAndPreview = async () => {
    if (!script.trim()) return setError('请输入 3–12 秒口播台词');
    setSynthesizing(true);
    setError(null);
    try {
      const res = await synthesizeMultilineWav({ script: script.trim(), lockedLang: language, voiceId });
      if (res.durationSec > 0 && (res.durationSec < 3 || res.durationSec > 12)) {
        setError(`合成口播约 ${res.durationSec.toFixed(1)} 秒，高清固定镜头仅支持 3–12 秒，请增减文字`);
      }
      setTtsPreviewUrl((prev) => { if (prev) URL.revokeObjectURL(prev); return res.previewUrl; });
      if (res.durationSec > 0) setTtsDurSec(res.durationSec);
    } catch (err) {
      setError(err instanceof Error ? err.message : '合成口播试听失败');
    } finally {
      setSynthesizing(false);
    }
  };

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!mainImg) return setError('请上传正面人物主图');
    if (speechMode === 'audio' && !audio) return setError('请上传 3–12s 口播音频');
    if (speechMode === 'text' && !script.trim()) return setError('请填写口播台词');
    if (speechMode === 'text' && voiceMode === 'temp' && !tempAudio) return setError('请上传临时参考音色音频');
    setSubmitting(true);
    setError(null);
    const seedNum = seed.trim() !== '' ? Number(seed.trim()) : undefined;
    try {
      await api.post('/api/v1/digital-human/hd-fixed', {
        main_image_asset_id: mainImg.assetId,
        side_image_asset_id: sideImg?.assetId,
        aux_face_asset_id: sideImg?.assetId,
        audio_asset_id: speechMode === 'audio' ? audio?.assetId : undefined,
        script: speechMode === 'text' ? script.trim() : undefined,
        language,
        voice_source: speechMode === 'text' ? voiceMode : undefined,
        voice_id: speechMode === 'text' && voiceMode !== 'temp' ? voiceId : undefined,
        temp_audio_asset_id: speechMode === 'text' && voiceMode === 'temp' ? tempAudio?.assetId : undefined,
        expression_style: expressionStyle,
        performance_prompt: performancePrompt.trim() || undefined,
        driver_engine: driverEngine,
        resolution: '720p',
        sampling_mode: samplingMode,
        aspect_ratio: aspectRatio,
        auto_duration_match_24fps: autoMatch24Fps,
        duration_sec: autoMatch24Fps ? undefined : durationSec,
        seed: seedNum !== undefined && Number.isFinite(seedNum) ? seedNum : undefined,
      });
      revokeBlobUrl(mainImg.previewUrl);
      revokeBlobUrl(sideImg?.previewUrl);
      revokeBlobUrl(audio?.previewUrl);
      revokeBlobUrl(tempAudio?.previewUrl);
      revokeBlobUrl(ttsPreviewUrl);
      setMainImg(null);
      setSideImg(null);
      setSpeechMode('audio');
      setAudio(null);
      setTempAudio(null);
      setVoiceMode('shared');
      setScript('');
      setTtsPreviewUrl(null);
      setTtsDurSec(null);
      setDriverEngine('wan22_s2v');
      setExpressionStyle('natural');
      setPerformancePrompt(buildDefaultPerformancePrompt('natural'));
      setAspectRatio('2:3');
      setSamplingMode('spatial_tile');
      setDurationSec(8);
      setAutoMatch24Fps(true);
      setSeed('');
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
        主图锚定首尾构图，严格按 <strong className="font-semibold text-[var(--accent)]">24fps (4k+1 帧)</strong> 对齐完整口播，支持文字合成试听与引擎切换。
      </div>
      <MediaUploadField label="人物正面主图" accept="image/*" kind="image" maxMb={25} value={mainImg} onChange={setMainImg} />
      <MediaUploadField label="同一人的辅助侧脸参考图（选填，仅提供外观细节）" accept="image/*" kind="image" maxMb={25} value={sideImg} onChange={setSideImg} />

      <div className="grid grid-cols-2 gap-2">
        {([['audio', '上传完整口播音频'], ['text', '输入文字 · 合成试听']] as const).map(([k, lbl]) => (
          <button key={k} type="button" onClick={() => setSpeechMode(k)} className={`rounded-xl border py-1.5 text-xs font-medium ${speechMode === k ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{lbl}</button>
        ))}
      </div>

      {speechMode === 'audio' ? (
        <MediaUploadField label="驱动口播音频（3–12s）" accept="audio/*" kind="audio" maxMb={25} value={audio} onChange={setAudio} />
      ) : (
        <div className="space-y-2">
          <select value={language} onChange={(e) => setLanguage(e.target.value)} className="studio-input w-full rounded-xl px-2.5 py-2 text-xs">
            {LANGUAGES_11.map((l) => <option key={l.code} value={l.code}>{l.label}</option>)}
          </select>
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
          <textarea rows={3} maxLength={200} value={script} onChange={(e) => setScript(e.target.value)} placeholder="输入 3–12 秒台词，点下方按钮生成口播音频并试听..." className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          <div className="flex flex-wrap items-center justify-between gap-2">
            <button type="button" disabled={synthesizing || !script.trim()} onClick={() => void handleSynthAndPreview()} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] disabled:opacity-50">
              {synthesizing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
              <span>生成口播音频并试听</span>
            </button>
            {ttsDurSec !== null && <span className="font-mono text-[11px] text-[var(--text-muted)]">实测时长：{ttsDurSec.toFixed(1)}s</span>}
          </div>
          {ttsPreviewUrl && (
            <div className="flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5">
              <Volume2 className="h-4 w-4 text-[var(--accent)]" />
              <audio src={ttsPreviewUrl} controls className="h-8 flex-1" />
            </div>
          )}
        </div>
      )}

      <div className="grid grid-cols-2 gap-2">
        <select value={driverEngine} onChange={(e) => setDriverEngine(e.target.value as LivingAvatarEngine)} className="studio-input col-span-2 rounded-xl px-3 py-2 text-xs">
          {TEXT_AVATAR_ENGINES.map((e) => <option key={e.id} value={e.id}>{e.label}</option>)}
        </select>
        <select value={expressionStyle} onChange={(e) => { setExpressionStyle(e.target.value); setPerformancePrompt(buildDefaultPerformancePrompt(e.target.value)); }} className="studio-input rounded-xl px-2.5 py-2 text-xs">
          {EXPRESSION_STYLES_6.map((s) => <option key={s.id} value={s.id}>风格：{s.label}</option>)}
        </select>
        <select value={aspectRatio} onChange={(e) => setAspectRatio(e.target.value)} className="studio-input rounded-xl px-2.5 py-2 text-xs">
          {['2:3', '9:16', '16:9', '1:1'].map((r) => <option key={r} value={r}>画幅 {r}</option>)}
        </select>
      </div>

      <div className="space-y-1">
        <div className="flex items-center justify-between text-[11px]">
          <span className="text-[var(--text-secondary)]">表演描述（≤6000 字）</span>
          <button type="button" onClick={() => setPerformancePrompt(buildDefaultPerformancePrompt(expressionStyle))} className="inline-flex items-center gap-1 text-[var(--accent)] hover:underline">
            <RotateCcw className="h-3 w-3" /> 恢复当前风格模板
          </button>
        </div>
        <textarea rows={2} maxLength={6000} value={performancePrompt} onChange={(e) => setPerformancePrompt(e.target.value)} className="studio-input w-full rounded-xl px-3 py-1.5 text-xs" />
      </div>

      <div className="grid grid-cols-2 gap-2">
        <select value={samplingMode} onChange={(e) => setSamplingMode(e.target.value as typeof samplingMode)} className="studio-input rounded-xl px-2.5 py-2 text-xs">
          <option value="spatial_tile">空间分块（推荐）</option>
          <option value="full_stream">全画面流式</option>
          <option value="full_frame">全画面高保真</option>
          <option value="full_offload">全画面·内存卸载</option>
        </select>
        <input type="number" value={seed} onChange={(e) => setSeed(e.target.value)} placeholder="随机种子（留空随机）" className="studio-input rounded-xl px-2.5 py-2 font-mono text-xs" />
      </div>

      <div className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs">
        <label className="flex items-center gap-2 text-[var(--text-primary)]">
          <input type="checkbox" checked={autoMatch24Fps} onChange={(e) => setAutoMatch24Fps(e.target.checked)} className="accent-[var(--accent)]" />
          <span>按完整口播自动匹配 24fps 时长</span>
        </label>
        {!autoMatch24Fps && (
          <select value={durationSec} onChange={(e) => setDurationSec(Number(e.target.value))} className="studio-input rounded-lg px-2 py-1 font-mono text-xs">
            {[4, 5, 6, 8, 10, 12].map((s) => <option key={s} value={s}>{s} 秒</option>)}
          </select>
        )}
      </div>

      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
      <button type="submit" disabled={submitting} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>生成固定镜头数字人</span>
        <PointsCostBadge pricingKey="digital_human" variant="on-accent" />
      </button>
    </form>
  );
};
