import React, { useEffect, useMemo, useState } from 'react';
import { Loader2, Sparkles } from 'lucide-react';
import { VoiceAuditionButton } from '@/components/common/VoiceAuditionButton';
import { api } from '@/lib/api';
import { MediaUploadField, type UploadedRef } from './MediaUploadField';
import {
  FRAMING_OPTIONS,
  inferAvatarGender,
  LANGUAGES_8,
  LOCAL_LIVING_ENGINES,
  MOTION_PROMPT_PRESETS,
  normalizeDriverEngine,
  normalizeFraming,
  pickVoiceForGender,
  TEXT_AVATAR_ENGINES,
  type FramingMode,
  type LivingAvatarEngine,
  type LocalLivingEngine,
  type VoiceItem,
} from './types';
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
  const [engine, setEngine] = useState<LivingAvatarEngine>('wan22_s2v');
  const [framing, setFraming] = useState<FramingMode>('half_body');
  const [performancePrompt, setPerformancePrompt] = useState('');
  const [motionTemplateId, setMotionTemplateId] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const filteredVoices = useMemo(() => {
    if (voiceMode === 'system') {
      const sys = voices.filter((v) => v.is_system || v.source === 'system' || v.source === 'preset' || v.source === 'builtin');
      return sys.length > 0 ? sys : voices;
    }
    return voices;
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

  const selectedVoice = useMemo(
    () => filteredVoices.find((v) => v.id === voiceId) ?? voices.find((v) => v.id === voiceId) ?? null,
    [filteredVoices, voices, voiceId],
  );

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
    }
    if (typeof reuseSeed.language === 'string' && reuseSeed.language) setLanguage(reuseSeed.language);
    if (reuseSeed.driver_engine) {
      setEngine(normalizeDriverEngine(reuseSeed.driver_engine));
    }
    if (reuseSeed.framing) setFraming(normalizeFraming(reuseSeed.framing, 'half_body'));
    if (typeof reuseSeed.performance_prompt === 'string') setPerformancePrompt(reuseSeed.performance_prompt);
    if (typeof reuseSeed.motion_template_id === 'string') setMotionTemplateId(reuseSeed.motion_template_id);
  }, [reuseSeed]);

  const charCount = scriptText.trim().length;
  const recommendedSec = Math.max(3, Math.ceil(charCount / 4.2));

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!portrait) return setError('请先上传清晰正面半身人像图');
    if (!charCount || charCount > 200) return setError('口播台词需在 1–200 字之间');
    setSubmitting(true);
    setError(null);
    try {
      await api.post('/api/v1/digital-human/text-avatar', {
        image_asset_id: portrait.assetId,
        script: scriptText.trim(),
        text: scriptText.trim(),
        voice_source: voiceMode,
        voice_id: voiceMode === 'temp' ? undefined : voiceId,
        temp_audio_asset_id: voiceMode === 'temp' ? tempAudio?.assetId : undefined,
        language,
        driver_engine: engine,
        framing,
        performance_prompt: performancePrompt.trim() || undefined,
        motion_template_id: engine === 'wan22_s2v' && motionTemplateId ? motionTemplateId : undefined,
        duration_sec: recommendedSec,
      });
      onSubmitted();
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交文字口播任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} className="studio-card space-y-4 rounded-2xl p-5">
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

      <div className="grid grid-cols-3 gap-1.5">
        {([['shared', '共享音色库'], ['system', '系统预置'], ['temp', '临时 3-15s 参考']] as const).map(([k, lbl]) => (
          <button key={k} type="button" onClick={() => setVoiceMode(k)} className={`rounded-lg border py-1.5 text-xs font-medium ${voiceMode === k ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
            {lbl}
          </button>
        ))}
      </div>

      {voiceMode === 'temp' ? (
        <MediaUploadField label="临时参考音频（3–15s 清晰人声）" accept="audio/*" kind="audio" maxMb={20} value={tempAudio} onChange={setTempAudio} />
      ) : (
        <div className="flex items-center gap-2">
          <select
            value={voiceId}
            onChange={(e) => {
              setVoiceManualPicked(true);
              setVoiceId(e.target.value);
            }}
            className="studio-input min-w-0 flex-1 rounded-xl px-3 py-2 text-xs"
          >
            {filteredVoices.length === 0 && <option value="default_zh_female">甜美知性女声（默认）</option>}
            {filteredVoices.map((v) => (
              <option key={v.id} value={v.id}>
                {v.name}{v.gender ? ` · ${v.gender}` : ''}{v.dialect ? ` · ${v.dialect}` : ''}
              </option>
            ))}
          </select>
          <VoiceAuditionButton voice={selectedVoice} voiceId={voiceId} />
        </div>
      )}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <select value={language} onChange={(e) => setLanguage(e.target.value)} className="studio-input rounded-xl px-3 py-2 text-xs">
          {LANGUAGES_8.map((l) => <option key={l.code} value={l.code}>{l.label}</option>)}
        </select>
        <select
          value={engine}
          onChange={(e) => setEngine(e.target.value as LivingAvatarEngine)}
          className="studio-input rounded-xl px-3 py-2 text-xs"
        >
          {TEXT_AVATAR_ENGINES.map((item) => (
            <option key={item.id} value={item.id}>{item.label}</option>
          ))}
        </select>
      </div>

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
        <label className="block text-xs font-medium text-[var(--text-secondary)]">动作手势提示词（可选 · 点击预设快速填充）</label>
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
      </button>
    </form>
  );
};

export const LongAudioForm: React.FC<{ onSubmitted: () => void }> = ({ onSubmitted }) => {
  const [portrait, setPortrait] = useState<UploadedRef | null>(null);
  const [audio, setAudio] = useState<UploadedRef | null>(null);
  const [driverEngine, setDriverEngine] = useState<LocalLivingEngine>('wan22_s2v');
  const [framing, setFraming] = useState<FramingMode>('half_body');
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
      onSubmitted();
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交长音频分段任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} className="studio-card space-y-4 rounded-2xl p-5">
      <MediaUploadField label="半身人像图片" accept="image/*" kind="image" maxMb={20} value={portrait} onChange={setPortrait} />
      <MediaUploadField label="完整长音频录音（WAV/MP3/M4A）" hint="≤150MB · 跨窗无缝续接 · 100% 保留原声" accept="audio/*" kind="audio" maxMb={150} value={audio} onChange={setAudio} />

      <div>
        <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">活体驱动引擎（支持跨窗无缝续接）</label>
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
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
      </button>
    </form>
  );
};
