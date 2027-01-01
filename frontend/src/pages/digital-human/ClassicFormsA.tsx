import React, { useEffect, useMemo, useState } from 'react';
import { Loader2, Play, RotateCcw, Sparkles, Volume2 } from 'lucide-react';
import { VoiceLibrarySelector } from '@/components/common/VoiceLibrarySelector';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { filterVoicesByCategory, findVoiceCategory } from '@/lib/voiceCatalog';
import { MediaUploadField, type UploadedRef } from './MediaUploadField';
import {
  buildDefaultPerformancePrompt,
  DURATION_PRESETS_SEC,
  EXPRESSION_STYLES_6,
  FRAMING_OPTIONS,
  inferAvatarGender,
  LANGUAGES_11,
  LOCAL_LIVING_ENGINES,
  MOTION_PROMPT_PRESETS,
  normalizeDriverEngine,
  normalizeFraming,
  pickVoiceForGender,
  recommendDurationByChars,
  TEXT_AVATAR_ENGINES,
  type FramingMode,
  type LivingAvatarEngine,
  type LocalLivingEngine,
  type VoiceItem,
} from './types';
import { synthesizeMultilineWav } from './audioMixer';
import { MotionTemplatePicker } from './MotionTemplatePicker';

interface FormProps {
  voices: VoiceItem[];
  reuseSeed?: Record<string, unknown> | null;
  onSubmitted: () => void;
}

export const TextAvatarForm: React.FC<FormProps> = ({ voices, reuseSeed, onSubmitted }) => {
  const [portrait, setPortrait] = useState<UploadedRef | null>(null);
  const [scriptText, setScriptText] = useState('');
  const [voiceMode, setVoiceMode] = useState<'shared' | 'system' | 'temp'>('shared');
  const [voiceId, setVoiceId] = useState(voices[0]?.id || 'default_zh_female');
  const [voiceManualPicked, setVoiceManualPicked] = useState(false);
  const [tempAudio, setTempAudio] = useState<UploadedRef | null>(null);
  const [language, setLanguage] = useState('zh');
  const [expressionStyle, setExpressionStyle] = useState('natural');
  const [aspectRatio, setAspectRatio] = useState('9:16');
  const [autoDuration, setAutoDuration] = useState(true);
  const [durationSec, setDurationSec] = useState(8);
  const [seed, setSeed] = useState('');
  const [engine, setEngine] = useState<LivingAvatarEngine>('wan22_s2v');
  const [framing, setFraming] = useState<FramingMode>('full_body');
  const [performancePrompt, setPerformancePrompt] = useState(() => buildDefaultPerformancePrompt('natural'));
  const [motionTemplateId, setMotionTemplateId] = useState('');
  const [auditionUrl, setAuditionUrl] = useState<string | null>(null);
  const [auditioning, setAuditioning] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const filteredVoices = useMemo(() => {
    if (voiceMode === 'temp') return [];
    return filterVoicesByCategory(voices, voiceMode);
  }, [voices, voiceMode]);

  useEffect(() => {
    if (filteredVoices.length === 0) return;
    if (!voiceManualPicked && portrait) {
      const inferred = inferAvatarGender({ id: portrait.assetId, name: portrait.filename });
      if (inferred) {
        const matched = pickVoiceForGender(filteredVoices, inferred);
        if (matched && matched.id !== voiceId) {
          setVoiceId(matched.id);
          return;
        }
      }
    }
    if (!filteredVoices.some((v) => v.id === voiceId)) {
      setVoiceId(filteredVoices[0].id);
    }
  }, [filteredVoices, voiceId, voiceManualPicked, portrait]);

  useEffect(() => {
    if (!reuseSeed) return;
    const textVal =
      typeof reuseSeed.script === 'string' && reuseSeed.script.trim()
        ? reuseSeed.script
        : typeof reuseSeed.text === 'string'
          ? reuseSeed.text
          : '';
    if (textVal) setScriptText(textVal);
    if (typeof reuseSeed.voice_id === 'string' && reuseSeed.voice_id) {
      setVoiceManualPicked(true);
      setVoiceId(reuseSeed.voice_id);
      const inferredCat =
        reuseSeed.voice_source === 'system' || reuseSeed.voice_source === 'shared'
          ? reuseSeed.voice_source
          : findVoiceCategory(voices, reuseSeed.voice_id);
      if (inferredCat) setVoiceMode(inferredCat);
    } else if (reuseSeed.voice_source === 'temp') {
      setVoiceMode('temp');
    }
    if (typeof reuseSeed.language === 'string' && reuseSeed.language) setLanguage(reuseSeed.language);
    if (typeof reuseSeed.expression_style === 'string' && reuseSeed.expression_style) setExpressionStyle(reuseSeed.expression_style);
    if (typeof reuseSeed.aspect_ratio === 'string' && reuseSeed.aspect_ratio) setAspectRatio(reuseSeed.aspect_ratio);
    if (typeof reuseSeed.duration_sec === 'number' && reuseSeed.duration_sec > 0) {
      setAutoDuration(false);
      setDurationSec(reuseSeed.duration_sec);
    }
    if (reuseSeed.seed !== undefined && reuseSeed.seed !== null) setSeed(String(reuseSeed.seed));
    if (reuseSeed.driver_engine) {
      setEngine(normalizeDriverEngine(reuseSeed.driver_engine));
    }
    if (reuseSeed.framing) setFraming(normalizeFraming(reuseSeed.framing, 'full_body'));
    if (typeof reuseSeed.performance_prompt === 'string' && reuseSeed.performance_prompt) setPerformancePrompt(reuseSeed.performance_prompt);
    if (typeof reuseSeed.motion_template_id === 'string') setMotionTemplateId(reuseSeed.motion_template_id);
  }, [reuseSeed]);

  const charCount = Array.from(scriptText.trim()).length;
  const recommendedSec = recommendDurationByChars(scriptText, language);
  const activeDurationSec = autoDuration ? recommendedSec : durationSec;

  const handleAuditionText = async () => {
    if (!charCount || charCount > 200) return setError('口播台词需在 1–200 字之间');
    setAuditioning(true);
    setError(null);
    try {
      const res = await synthesizeMultilineWav({ script: scriptText.trim(), lockedLang: language, voiceId });
      setAuditionUrl((prev) => { if (prev) URL.revokeObjectURL(prev); return res.previewUrl; });
    } catch (err) {
      setError(err instanceof Error ? err.message : '台词试听合成失败');
    } finally {
      setAuditioning(false);
    }
  };

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!portrait) return setError('请先上传清晰正面半身人像图');
    if (!charCount || charCount > 200) return setError('口播台词需在 1–200 字之间');
    if (performancePrompt.length > 6000) return setError('表演提示词不能超过 6000 字');
    setSubmitting(true);
    setError(null);
    const seedNum = seed.trim() !== '' ? Number(seed.trim()) : undefined;
    try {
      await api.post('/api/v1/digital-human/text-avatar', {
        image_asset_id: portrait.assetId,
        script: scriptText.trim(),
        text: scriptText.trim(),
        voice_source: voiceMode,
        voice_id: voiceMode === 'temp' ? undefined : voiceId,
        temp_audio_asset_id: voiceMode === 'temp' ? tempAudio?.assetId : undefined,
        language,
        expression_style: expressionStyle,
        auto_duration_by_chars: autoDuration,
        aspect_ratio: aspectRatio,
        driver_engine: engine,
        framing,
        performance_prompt: performancePrompt.trim() || undefined,
        motion_template_id: engine === 'wan22_s2v' && motionTemplateId ? motionTemplateId : undefined,
        duration_sec: activeDurationSec,
        seed: seedNum !== undefined && Number.isFinite(seedNum) ? seedNum : undefined,
      });
      revokeBlobUrl(portrait.previewUrl);
      revokeBlobUrl(tempAudio?.previewUrl);
      revokeBlobUrl(auditionUrl);
      setPortrait(null);
      setScriptText('');
      setVoiceMode('shared');
      setVoiceManualPicked(false);
      setTempAudio(null);
      setLanguage('zh');
      setExpressionStyle('natural');
      setAspectRatio('9:16');
      setAutoDuration(true);
      setDurationSec(8);
      setSeed('');
      setEngine('wan22_s2v');
      setFraming('full_body');
      setPerformancePrompt(buildDefaultPerformancePrompt('natural'));
      setMotionTemplateId('');
      setAuditionUrl(null);
      onSubmitted();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} className="studio-card space-y-3.5 rounded-2xl p-4">
      <MediaUploadField label="主理人正面人像（口部无遮挡）" accept="image/*" kind="image" maxMb={20} value={portrait} onChange={setPortrait} />

      <div>
        <div className="mb-1.5 flex items-center justify-between text-xs">
          <label className="font-medium text-[var(--text-secondary)]">口播台词（≤200 字）</label>
          <span className={`font-mono text-[11px] ${charCount > 200 ? 'text-[var(--status-err)]' : 'text-[var(--text-muted)]'}`}>
            {charCount}/200 字 · 推荐时长 ≈ {recommendedSec}s
          </span>
        </div>
        <textarea
          rows={4}
          value={scriptText}
          onChange={(e) => setScriptText(e.target.value)}
          placeholder="输入清晰口播台词，选择外语时将自动经 Qwen3.8 润色翻译并配音..."
          className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed"
        />
      </div>

      <VoiceLibrarySelector
        label="口播音色"
        voices={voices}
        voiceMode={voiceMode}
        onVoiceModeChange={(m) => {
          if (m === 'shared' || m === 'system' || m === 'temp') setVoiceMode(m);
        }}
        voiceId={voiceId}
        onVoiceIdChange={(id) => {
          setVoiceManualPicked(true);
          setVoiceId(id);
        }}
        tempSlot={
          <MediaUploadField
            label="临时参考音频（3–15s 清晰人声）"
            accept="audio/*"
            kind="audio"
            maxMb={20}
            value={tempAudio}
            onChange={setTempAudio}
          />
        }
      />

      <div className="grid grid-cols-2 gap-2">
        <select value={language} onChange={(e) => setLanguage(e.target.value)} className="studio-input rounded-xl px-2.5 py-2 text-xs">
          {LANGUAGES_11.map((l) => <option key={l.code} value={l.code}>{l.label}</option>)}
        </select>
        <select
          value={expressionStyle}
          onChange={(e) => {
            setExpressionStyle(e.target.value);
            setPerformancePrompt(buildDefaultPerformancePrompt(e.target.value));
          }}
          className="studio-input rounded-xl px-2.5 py-2 text-xs"
        >
          {EXPRESSION_STYLES_6.map((s) => <option key={s.id} value={s.id}>风格：{s.label}</option>)}
        </select>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          disabled={auditioning || !charCount || voiceMode === 'temp'}
          onClick={() => void handleAuditionText()}
          className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] disabled:opacity-45"
        >
          {auditioning ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
          <span>合成台词试听</span>
        </button>
        <select
          value={engine}
          onChange={(e) => setEngine(e.target.value as LivingAvatarEngine)}
          className="studio-input min-w-0 flex-1 rounded-xl px-2.5 py-1.5 text-xs"
        >
          {TEXT_AVATAR_ENGINES.map((item) => (
            <option key={item.id} value={item.id}>{item.label}</option>
          ))}
        </select>
      </div>

      {auditionUrl && (
        <div className="flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5">
          <Volume2 className="h-4 w-4 text-[var(--accent)]" />
          <audio src={auditionUrl} controls className="h-8 flex-1" />
        </div>
      )}

      <div className="grid grid-cols-3 gap-2">
        <select value={aspectRatio} onChange={(e) => setAspectRatio(e.target.value)} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
          <option value="9:16">9:16 竖屏</option>
          <option value="16:9">16:9 横屏</option>
          <option value="1:1">1:1 方形</option>
        </select>
        <select
          value={activeDurationSec}
          onChange={(e) => {
            setAutoDuration(false);
            setDurationSec(Number(e.target.value));
          }}
          className="studio-input rounded-xl px-2.5 py-1.5 font-mono text-xs"
        >
          {DURATION_PRESETS_SEC.map((sec) => <option key={sec} value={sec}>{sec} 秒</option>)}
        </select>
        <input
          type="number"
          value={seed}
          onChange={(e) => setSeed(e.target.value)}
          placeholder="随机种子"
          className="studio-input rounded-xl px-2.5 py-1.5 font-mono text-xs"
        />
      </div>

      <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs">
        <span className="flex items-center gap-2 text-[var(--text-primary)]">
          <input type="checkbox" checked={autoDuration} onChange={(e) => setAutoDuration(e.target.checked)} className="accent-[var(--accent)]" />
          <span>按字数推荐时长</span>
        </span>
        <span className="font-mono text-[11px] text-[var(--accent)]">建议 {recommendedSec} 秒</span>
      </label>

      <div>
        <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">镜头景别与肢体幅度</label>
        <div className="grid grid-cols-3 gap-2">
          {FRAMING_OPTIONS.map((opt) => (
            <button
              key={opt.id}
              type="button"
              onClick={() => setFraming(opt.id)}
              title={opt.desc}
              className={`rounded-xl border px-2.5 py-2 text-xs font-medium transition-colors ${
                framing === opt.id
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      <div className="space-y-1.5">
        <div className="flex items-center justify-between text-xs">
          <label className="font-medium text-[var(--text-secondary)]">数字人表演提示词（{performancePrompt.length}/6000）</label>
          <button
            type="button"
            onClick={() => setPerformancePrompt(buildDefaultPerformancePrompt(expressionStyle))}
            className="inline-flex items-center gap-1 text-[11px] text-[var(--accent)] hover:underline"
          >
            <RotateCcw className="h-3 w-3" /> 恢复基础模板
          </button>
        </div>
        <div className="flex flex-wrap gap-1.5">
          {MOTION_PROMPT_PRESETS.map((preset) => (
            <button
              key={preset.id}
              type="button"
              onClick={() => setPerformancePrompt(preset.prompt)}
              className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
            >
              + {preset.label}
            </button>
          ))}
        </div>
        <textarea
          rows={3}
          maxLength={6000}
          value={performancePrompt}
          onChange={(e) => setPerformancePrompt(e.target.value)}
          placeholder="例如：自然抬手讲解产品亮点，微笑点头..."
          className="studio-input w-full rounded-xl px-3 py-2 text-xs"
        />
      </div>

      {engine === 'wan22_s2v' && (
        <MotionTemplatePicker
          value={motionTemplateId}
          onChange={(id, hint) => {
            setMotionTemplateId(id);
            if (id && hint && !performancePrompt.trim()) setPerformancePrompt(hint);
          }}
        />
      )}

      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
      <button type="submit" disabled={submitting} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>生成文字口播数字人</span>
        <PointsCostBadge pricingKey="digital_human" variant="on-accent" />
      </button>
    </form>
  );
};

export const LongAudioForm: React.FC<{ onSubmitted: () => void }> = ({ onSubmitted }) => {
  const [portrait, setPortrait] = useState<UploadedRef | null>(null);
  const [audio, setAudio] = useState<UploadedRef | null>(null);
  const [driverEngine, setDriverEngine] = useState<LocalLivingEngine>('wan22_s2v');
  const [framing, setFraming] = useState<FramingMode>('full_body');
  const [performancePrompt, setPerformancePrompt] = useState('');
  const [motionTemplateId, setMotionTemplateId] = useState('');
  const [style, setStyle] = useState<'calm' | 'passionate'>('calm');
  const [fixedCam, setFixedCam] = useState(true);
  const [quality, setQuality] = useState<'balanced' | 'detail'>('detail');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!portrait || !audio) return setError('请同时上传半身/全身人像图与完整口播录音');
    setSubmitting(true);
    setError(null);
    try {
      await api.post('/api/v1/digital-human/long-audio', {
        image_asset_id: portrait.assetId,
        audio_asset_id: audio.assetId,
        driver_engine: driverEngine,
        framing,
        performance_prompt: performancePrompt.trim() || undefined,
        motion_template_id: driverEngine === 'wan22_s2v' && motionTemplateId ? motionTemplateId : undefined,
        performance_style: style,
        fixed_camera: fixedCam,
        quality,
      });
      revokeBlobUrl(portrait.previewUrl);
      revokeBlobUrl(audio.previewUrl);
      setPortrait(null);
      setAudio(null);
      setDriverEngine('wan22_s2v');
      setFraming('full_body');
      setPerformancePrompt('');
      setMotionTemplateId('');
      setStyle('calm');
      setFixedCam(true);
      setQuality('detail');
      onSubmitted();
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交长音频分段任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} className="studio-card space-y-3.5 rounded-2xl p-4">
      <MediaUploadField label="半身人像图片" accept="image/*" kind="image" maxMb={20} value={portrait} onChange={setPortrait} />
      <MediaUploadField label="完整长音频录音（WAV/MP3/M4A）" hint="≤150MB · 跨窗无缝续接 · 100% 保留原声" accept="audio/*" kind="audio" maxMb={150} value={audio} onChange={setAudio} />

      <div>
        <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">活体驱动引擎（支持跨窗无缝续接）</label>
        <div className="grid grid-cols-1 gap-2">
          {LOCAL_LIVING_ENGINES.map((opt) => {
            const active = driverEngine === opt.id;
            return (
              <button
                key={opt.id}
                type="button"
                onClick={() => setDriverEngine(opt.id)}
                className={`rounded-xl border px-3 py-2 text-left transition-colors ${
                  active
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                }`}
              >
                <div className={`text-xs font-semibold ${active ? 'text-[var(--accent)]' : 'text-[var(--text-primary)]'}`}>
                  {opt.label}
                </div>
                <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">{opt.desc}</div>
              </button>
            );
          })}
        </div>
      </div>

      <div className="grid grid-cols-2 gap-3">
        <div>
          <label className="mb-1 block text-xs text-[var(--text-secondary)]">表演风格</label>
          <select value={style} onChange={(e) => setStyle(e.target.value as 'calm' | 'passionate')} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
            <option value="calm">自然沉稳口播讲解</option>
            <option value="passionate">热情带货表达</option>
          </select>
        </div>
        <div>
          <label className="mb-1 block text-xs text-[var(--text-secondary)]">渲染画质档位</label>
          <select value={quality} onChange={(e) => setQuality(e.target.value as 'balanced' | 'detail')} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
            <option value="detail">旗舰精绘（Wan2.2-S2V 全身活体细节）</option>
            <option value="balanced">极速均衡（低延迟快速出片）</option>
          </select>
        </div>
      </div>

      <div>
        <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">镜头景别与肢体幅度</label>
        <div className="grid grid-cols-3 gap-2">
          {FRAMING_OPTIONS.map((opt) => (
            <button
              key={opt.id}
              type="button"
              onClick={() => setFraming(opt.id)}
              className={`rounded-xl border px-2.5 py-2 text-xs font-medium transition-colors ${
                framing === opt.id
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      <div className="space-y-1.5">
        <div className="flex flex-wrap gap-1.5">
          {MOTION_PROMPT_PRESETS.map((preset) => (
            <button
              key={preset.id}
              type="button"
              onClick={() => setPerformancePrompt(preset.prompt)}
              className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
            >
              + {preset.label}
            </button>
          ))}
        </div>
        <input
          type="text"
          value={performancePrompt}
          onChange={(e) => setPerformancePrompt(e.target.value)}
          placeholder="可选：填写肢体/手势表演指令..."
          className="studio-input w-full rounded-xl px-3 py-2 text-xs"
        />
      </div>

      {driverEngine === 'wan22_s2v' && (
        <MotionTemplatePicker
          value={motionTemplateId}
          onChange={(id, hint) => {
            setMotionTemplateId(id);
            if (id && hint && !performancePrompt.trim()) setPerformancePrompt(hint);
          }}
        />
      )}

      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2.5 text-xs">
        <label className="flex items-center gap-2 text-[var(--text-primary)]">
          <input type="checkbox" checked={fixedCam} onChange={(e) => setFixedCam(e.target.checked)} className="accent-[var(--accent)]" />
          <span>锁定固定机位防止背景抖动（≤45s 跨窗无缝一步直出，默认 100% 保留原声）</span>
        </label>
      </div>

      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
      <button type="submit" disabled={submitting} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>启动智能切段与无缝原声合成</span>
        <PointsCostBadge pricingKey="digital_human" variant="on-accent" />
      </button>
    </form>
  );
};
