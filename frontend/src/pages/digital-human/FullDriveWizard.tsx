import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { ChevronLeft, ChevronRight, KeyRound, Search, Sparkles } from 'lucide-react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { FullDriveStep1 } from './FullDriveStep1';
import { FullDriveStep2 } from './FullDriveStep2';
import { FullDriveStep3, type FullDriveVisibleBody } from './FullDriveStep3';
import { FullDriveDrawer } from './FullDriveDrawer';
import {
  FALLBACK_PUBLIC_AVATARS,
  inferAvatarGender,
  normalizeFraming,
  pickVoiceForGender,
  type CustomRole,
  type FramingMode,
  type LocalLivingEngine,
  type PublicAvatar,
  type TimelineCue,
  type VoiceItem,
} from './types';

interface FullDriveWizardProps {
  voices: VoiceItem[];
  onVoicesReload: () => void;
  onSubmitted: () => void;
}

const STEPS = [
  { no: 1, title: '选定主播形象', sub: '16 位全身/半身公共主播 / 我的角色' },
  { no: 2, title: '8 语种文案与音色', sub: '试听配音与 20s 极速克隆' },
  { no: 3, title: '画质与动作时间轴', sub: '720P/1080P/2K · 姿驱/手势编排' },
] as const;

export const FullDriveWizard: React.FC<FullDriveWizardProps> = ({
  voices,
  onVoicesReload,
  onSubmitted,
}) => {
  const [step, setStep] = useState<1 | 2 | 3>(1);
  const [publicAvatars, setPublicAvatars] = useState<PublicAvatar[]>(FALLBACK_PUBLIC_AVATARS);
  const [customRoles, setCustomRoles] = useState<CustomRole[]>([]);
  const [roleType, setRoleType] = useState<'public' | 'custom'>('public');
  const [roleId, setRoleId] = useState(FALLBACK_PUBLIC_AVATARS[0].id);
  const [language, setLanguage] = useState('zh');
  const [script, setScript] = useState('');
  const [voiceId, setVoiceId] = useState(voices[0]?.id || 'default_zh_female');
  const [voiceManualPicked, setVoiceManualPicked] = useState(false);
  const [driverEngine, setDriverEngine] = useState<LocalLivingEngine>('wan22_s2v');
  const [resolution, setResolution] = useState<'720p' | '1080p' | '2k'>('1080p');
  const [framing, setFraming] = useState<FramingMode>('portrait');
  const [visibleBody, setVisibleBody] = useState<FullDriveVisibleBody>('upper_body_hands');
  const [motionTemplateId, setMotionTemplateId] = useState('');
  const [performancePrompt, setPerformancePrompt] = useState('');
  const [motionMode, setMotionMode] = useState<'auto' | 'timeline'>('auto');
  const [timeline, setTimeline] = useState<TimelineCue[]>([
    { id: 'c1', start_sec: 0, end_sec: 4, action: '正面自然微笑开场，轻微点头致意' },
    { id: 'c2', start_sec: 4, end_sec: 9, action: '右手抬至胸前做重点展示讲解手势' },
  ]);
  const [drawer, setDrawer] = useState<'channels' | 'lookup' | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadRoles = useCallback(() => {
    api
      .get<PublicAvatar[] | { items?: PublicAvatar[] }>('/api/v1/digital-human/public-avatars')
      .then((res) => {
        const items = Array.isArray(res) ? res : res?.items ?? [];
        if (items.length > 0) setPublicAvatars(items);
      })
      .catch(() => {});
    api
      .get<CustomRole[] | { items?: CustomRole[] }>('/api/v1/digital-human/custom-roles')
      .then((res) => setCustomRoles(Array.isArray(res) ? res : res?.items ?? []))
      .catch(() => {});
  }, []);

  useEffect(() => { loadRoles(); }, [loadRoles]);
  useAuthRefresh(loadRoles);
  const currentAvatar = useMemo(() => {
    if (roleType === 'public') {
      return publicAvatars.find((a) => a.id === roleId) ?? null;
    }
    return customRoles.find((r) => r.id === roleId) ?? null;
  }, [roleType, roleId, publicAvatars, customRoles]);

  useEffect(() => {
    if (voices.length === 0) return;
    if (!voiceManualPicked) {
      const targetGender = inferAvatarGender(
        currentAvatar
          ? {
              id: currentAvatar.id,
              name: currentAvatar.name,
              gender: 'gender' in currentAvatar ? currentAvatar.gender : undefined,
              role_tag: 'role_tag' in currentAvatar ? currentAvatar.role_tag : undefined,
              recommended_voice: 'recommended_voice' in currentAvatar ? currentAvatar.recommended_voice : undefined,
            }
          : null,
      );
      const matched = pickVoiceForGender(voices, targetGender);
      if (matched && matched.id !== voiceId) {
        setVoiceId(matched.id);
        return;
      }
    }
    if (!voices.some((v) => v.id === voiceId)) {
      setVoiceId(voices[0].id);
    }
  }, [voices, voiceId, voiceManualPicked, currentAvatar]);

  const selectedVoice = useMemo(() => voices.find((v) => v.id === voiceId) ?? null, [voices, voiceId]);
  const voiceSummaryLabel = useMemo(() => {
    if (!selectedVoice) return voiceId || '默认音色';
    const meta = [selectedVoice.gender, selectedVoice.dialect].filter(Boolean).join(' / ');
    return meta ? `${selectedVoice.name}（${meta}）` : selectedVoice.name;
  }, [selectedVoice, voiceId]);

  const handleSubmit = async () => {
    if (!script.trim()) {
      setError('请先在第 2 步填写口播文案');
      setStep(2);
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await api.post('/api/v1/digital-human/full-drive/submit', {
        avatar_id: roleType === 'public' ? roleId : undefined,
        role_id: roleType === 'custom' ? roleId : undefined,
        audio_source: 'tts',
        languages: [language],
        script: script.trim(),
        voice_source: 'shared',
        voice_id: voiceId,
        driver_engine: driverEngine,
        resolution,
        visible_body: visibleBody,
        framing,
        motion_template_id: motionTemplateId || undefined,
        performance_prompt: performancePrompt.trim() || undefined,
        motion_mode: motionMode,
        ai_auto_motion: motionMode === 'auto',
        timeline_actions:
          motionMode === 'timeline'
            ? timeline.map(({ start_sec, end_sec, action }) => ({ start_sec, end_sec, action }))
            : [],
        channel_type: 'auto',
      });
      onSubmitted();
    } catch (e) {
      setError(e instanceof Error ? e.message : '提交全驱数字人任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="overflow-hidden rounded-2xl border border-[var(--avatar-border)] bg-[var(--bg-surface)] shadow-[var(--shadow-card)]">
      {/* 紫韵专属顶栏 */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-[var(--avatar-border)] bg-[var(--avatar-surface)] px-4 py-3">
        <div className="flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-[var(--avatar-accent)] text-[var(--accent-fg)]">
            <Sparkles className="h-4 w-4" />
          </div>
          <div>
            <div className="font-mono text-[10px] font-semibold tracking-[0.14em] uppercase text-[var(--avatar-accent)]">
              AVATAR STUDIO · FULL-DRIVE PIPELINE
            </div>
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">全驱数字人 · 三步向导工作台</h2>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <button type="button" onClick={() => setDrawer('channels')} className="inline-flex items-center gap-1 rounded-xl border border-[var(--avatar-border)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px] font-medium text-[var(--avatar-accent)] hover:opacity-90">
            <KeyRound className="h-3.5 w-3.5" />
            <span>API 渠道设置</span>
          </button>
          <button type="button" onClick={() => setDrawer('lookup')} className="inline-flex items-center gap-1 rounded-xl border border-[var(--avatar-border)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--avatar-accent)]">
            <Search className="h-3.5 w-3.5 text-[var(--avatar-accent)]" />
            <span>我的任务反查</span>
          </button>
        </div>
      </div>

      {/* 三步进度条 */}
      <div className="grid grid-cols-3 gap-1.5 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
        {STEPS.map((s) => {
          const active = step === s.no;
          const done = step > s.no;
          return (
            <button
              key={s.no}
              type="button"
              onClick={() => setStep(s.no)}
              className={`flex items-center gap-2 rounded-xl border px-2.5 py-2 text-left transition-all ${
                active
                  ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] hover:border-[var(--avatar-border)]'
              }`}
            >
              <span
                className={`flex h-6 w-6 shrink-0 items-center justify-center rounded-full font-mono text-[11px] font-bold ${
                  active || done ? 'bg-[var(--avatar-accent)] text-[var(--accent-fg)]' : 'bg-[var(--bg-elevated)] text-[var(--text-muted)]'
                }`}
              >
                {s.no}
              </span>
              <div className="min-w-0">
                <div className="truncate text-[11px] font-semibold text-[var(--text-primary)]">{s.title}</div>
                <div className="hidden truncate text-[10px] text-[var(--text-muted)] 2xl:block">{s.sub}</div>
              </div>
            </button>
          );
        })}
      </div>

      <div className="p-4">
        {step === 1 && (
          <FullDriveStep1
            publicAvatars={publicAvatars}
            customRoles={customRoles}
            selectedType={roleType}
            selectedId={roleId}
            onSelect={(t, id, avatarFraming) => {
              setRoleType(t);
              setRoleId(id);
              if (avatarFraming) {
                const fr = normalizeFraming(avatarFraming, 'portrait');
                setFraming(fr);
                setVisibleBody(fr === 'full_body' ? 'full_body' : fr === 'portrait' ? 'head_shoulders' : 'upper_body_hands');
              }
            }}
            onRefreshCustom={loadRoles}
          />
        )}
        {step === 2 && (
          <FullDriveStep2
            language={language}
            onLanguageChange={setLanguage}
            script={script}
            onScriptChange={setScript}
            voices={voices}
            voiceId={voiceId}
            onVoiceChange={(nextId) => {
              setVoiceManualPicked(true);
              setVoiceId(nextId);
            }}
            onVoiceCloned={(newId) => {
              setVoiceManualPicked(true);
              setVoiceId(newId);
              onVoicesReload();
            }}
          />
        )}
        {step === 3 && (
          <FullDriveStep3
            driverEngine={driverEngine}
            onDriverEngineChange={setDriverEngine}
            resolution={resolution}
            onResolutionChange={setResolution}
            visibleBody={visibleBody}
            onVisibleBodyChange={setVisibleBody}
            framing={framing}
            onFramingChange={setFraming}
            motionTemplateId={motionTemplateId}
            onMotionTemplateChange={(id, hint) => {
              setMotionTemplateId(id);
              if (id && hint && !performancePrompt.trim()) {
                setPerformancePrompt(hint);
              }
            }}
            performancePrompt={performancePrompt}
            onPerformancePromptChange={setPerformancePrompt}
            motionMode={motionMode}
            onMotionModeChange={setMotionMode}
            timeline={timeline}
            onTimelineChange={setTimeline}
            summary={{
              avatarName: currentAvatar?.name || roleId,
              voiceLabel: voiceSummaryLabel,
              scriptText: script.trim(),
            }}
            submitting={submitting}
            error={error}
            onSubmit={() => void handleSubmit()}
          />
        )}

        <div className="mt-5 flex items-center justify-between border-t border-[var(--border-subtle)] pt-4">
          <button
            type="button"
            disabled={step === 1}
            onClick={() => setStep((s) => (s > 1 ? ((s - 1) as 1 | 2 | 3) : 1))}
            className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-secondary)] disabled:opacity-40"
          >
            <ChevronLeft className="h-3.5 w-3.5" />
            <span>上一步</span>
          </button>
          {step < 3 && (
            <button
              type="button"
              onClick={() => setStep((s) => ((s + 1) as 1 | 2 | 3))}
              className="inline-flex items-center gap-1 rounded-xl bg-[var(--avatar-accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:opacity-90"
            >
              <span>下一步</span>
              <ChevronRight className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      </div>

      <FullDriveDrawer mode={drawer} onClose={() => setDrawer(null)} />
    </div>
  );
};
