import React, { useEffect, useId, useMemo, useRef, useState } from 'react';
import { Loader2, Square, Volume2 } from 'lucide-react';
import { getAuthToken } from '@/lib/api';

export interface VoiceAuditionTarget {
  id?: string;
  name?: string;
  sample_url?: string;
  sampleUrl?: string;
  preview_url?: string;
  previewUrl?: string;
  sample_asset_id?: string;
}

export interface VoiceAuditionButtonProps {
  voice?: VoiceAuditionTarget | null;
  voiceId?: string;
  sampleUrl?: string;
  variant?: 'default' | 'purple';
  compact?: boolean;
  className?: string;
  onError?: (msg: string) => void;
}

const AUDITION_BUS_EVENT = 'opc:voice-audition-start';

function normalizeUrl(raw?: string): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  if (/^(https?:\/\/|data:|blob:|\/)/i.test(s)) return s;
  return `/${s}`;
}

function withVoiceAuthParams(rawUrl: string): string {
  if (!rawUrl) return '';
  let out = rawUrl;
  if (out.startsWith('/api/v1/assets/') && out.includes('/download') && !out.includes('inline=')) {
    out = `${out}${out.includes('?') ? '&' : '?'}inline=1`;
  }
  if ((out.startsWith('/api/v1/assets/') || out.startsWith('/api/v1/voices/')) && !out.includes('token=')) {
    const token = getAuthToken();
    if (token) {
      out = `${out}${out.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
    }
  }
  return out;
}

export function resolveVoiceFallbackSampleUrl(
  voice?: VoiceAuditionTarget | null,
  voiceId?: string,
): string {
  const id = (voice?.id || voiceId || '').trim();
  if (id && !id.startsWith('default_')) {
    return withVoiceAuthParams(`/api/v1/voices/${encodeURIComponent(id)}/sample`);
  }
  return '';
}

export function resolveVoiceSampleUrl(
  voice?: VoiceAuditionTarget | null,
  voiceId?: string,
  overrideUrl?: string,
): string {
  const direct = normalizeUrl(
    overrideUrl || voice?.sample_url || voice?.sampleUrl || voice?.preview_url || voice?.previewUrl,
  );
  if (direct) return withVoiceAuthParams(direct);
  if (voice?.sample_asset_id) {
    return withVoiceAuthParams(`/api/v1/assets/${encodeURIComponent(voice.sample_asset_id)}/download?inline=1`);
  }
  return resolveVoiceFallbackSampleUrl(voice, voiceId);
}

/**
 * 全站共享音色秒播试听按钮：
 * 点击秒播预存样音（0.1s 直出），支持停止、多按钮互斥、切换音色/卸载自动停播与双主题样式。
 */
export const VoiceAuditionButton: React.FC<VoiceAuditionButtonProps> = ({
  voice,
  voiceId,
  sampleUrl,
  variant = 'default',
  compact = false,
  className = '',
  onError,
}) => {
  const instanceId = useId();
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const playSeqRef = useRef(0);
  const errTimerRef = useRef<number | null>(null);
  const mountedRef = useRef(true);
  const [state, setState] = useState<'idle' | 'loading' | 'playing'>('idle');
  const [errTip, setErrTip] = useState<string | null>(null);

  const resolvedUrl = useMemo(
    () => resolveVoiceSampleUrl(voice, voiceId, sampleUrl),
    [voice, voiceId, sampleUrl],
  );
  const fallbackUrl = useMemo(
    () => resolveVoiceFallbackSampleUrl(voice, voiceId),
    [voice, voiceId],
  );

  const clearErrTimer = () => {
    if (errTimerRef.current !== null) {
      window.clearTimeout(errTimerRef.current);
      errTimerRef.current = null;
    }
  };

  const showErrTip = (msg: string, ms = 3500) => {
    clearErrTimer();
    setErrTip(msg);
    onError?.(msg);
    errTimerRef.current = window.setTimeout(() => {
      errTimerRef.current = null;
      if (mountedRef.current) {
        setErrTip((c) => (c === msg ? null : c));
      }
    }, ms);
  };

  // 安全销毁音频实例：先递增播放序号并解绑回调，避免 removeAttribute/置空引发过期 onerror 误报
  const disposeAudio = () => {
    playSeqRef.current += 1;
    const el = audioRef.current;
    audioRef.current = null;
    if (el) {
      el.onplaying = null;
      el.onended = null;
      el.onpause = null;
      el.onerror = null;
      el.pause();
      el.removeAttribute('src');
      el.load();
    }
  };

  const stopAudio = () => {
    playSeqRef.current += 1;
    const el = audioRef.current;
    if (el) {
      el.pause();
      el.currentTime = 0;
    }
    setState('idle');
  };

  // 组件卸载时标记失效并彻底释放定时器与音频实例
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      clearErrTimer();
      disposeAudio();
    };
  }, []);

  // 切换音色时清理错误提示并销毁旧实例
  useEffect(() => {
    clearErrTimer();
    setErrTip(null);
    setState('idle');
    disposeAudio();
    return () => {
      disposeAudio();
    };
  }, [resolvedUrl]);

  // 全站多按钮互斥：其他按钮开始播放时自动停止当前实例
  useEffect(() => {
    const onOtherStart = (ev: Event) => {
      const detail = (ev as CustomEvent<string>).detail;
      if (detail && detail !== instanceId) {
        stopAudio();
      }
    };
    window.addEventListener(AUDITION_BUS_EVENT, onOtherStart);
    return () => window.removeEventListener(AUDITION_BUS_EVENT, onOtherStart);
  }, [instanceId]);

  const startPlayback = async (targetUrl: string, allowFallback: boolean) => {
    const seq = ++playSeqRef.current;
    const prevEl = audioRef.current;
    const needFresh = !prevEl || Boolean(prevEl.error) || prevEl.getAttribute('src') !== targetUrl;
    let el: HTMLAudioElement;
    if (needFresh) {
      if (prevEl) {
        prevEl.onplaying = null;
        prevEl.onended = null;
        prevEl.onpause = null;
        prevEl.onerror = null;
        prevEl.pause();
        prevEl.removeAttribute('src');
        prevEl.load();
      }
      el = new Audio();
      el.preload = 'auto';
      audioRef.current = el;
    } else {
      el = prevEl;
    }

    const handleFailure = (tipMsg: string) => {
      if (!mountedRef.current || seq !== playSeqRef.current) return;
      disposeAudio();
      if (allowFallback && fallbackUrl && fallbackUrl !== targetUrl) {
        void startPlayback(fallbackUrl, false);
        return;
      }
      setState('idle');
      showErrTip(tipMsg);
    };

    el.onplaying = () => {
      if (!mountedRef.current || seq !== playSeqRef.current) return;
      setState('playing');
    };
    el.onended = () => {
      if (!mountedRef.current || seq !== playSeqRef.current) return;
      setState('idle');
    };
    el.onpause = () => {
      if (!mountedRef.current || seq !== playSeqRef.current) return;
      setState((prev) => (prev === 'playing' ? 'idle' : prev));
    };
    el.onerror = () => {
      handleFailure('样音暂不可播，请先在语音实验室生成或更换音色');
    };

    try {
      if (needFresh) {
        el.src = targetUrl;
      } else {
        el.currentTime = 0;
      }
      await el.play();
      if (!mountedRef.current || seq !== playSeqRef.current) return;
      setState('playing');
    } catch (err) {
      // 用户主动暂停或切换引起的 AbortError 不应弹窗报错
      if (err instanceof DOMException && err.name === 'AbortError') {
        if (mountedRef.current && seq === playSeqRef.current) setState('idle');
        return;
      }
      handleFailure('样音暂不可播，请先在语音实验室生成或更换音色');
    }
  };

  const handleClick = async () => {
    clearErrTimer();
    setErrTip(null);
    if (state === 'playing' || state === 'loading') {
      stopAudio();
      return;
    }
    if (!resolvedUrl) {
      showErrTip('当前音色暂无可试听参考样音', 3000);
      return;
    }

    window.dispatchEvent(new CustomEvent(AUDITION_BUS_EVENT, { detail: instanceId }));
    setState('loading');
    await startPlayback(resolvedUrl, true);
  };

  const isPurple = variant === 'purple';
  const activeCls = isPurple
    ? 'border-[var(--avatar-accent)] bg-[var(--avatar-accent)] text-[var(--accent-fg)]'
    : 'border-[var(--accent)] bg-[var(--accent)] text-[var(--accent-fg)]';
  const idleCls = isPurple
    ? 'border-[var(--avatar-border)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)] hover:opacity-90'
    : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] hover:opacity-90';

  const label = state === 'playing' ? '停止' : state === 'loading' ? '加载' : '试听';
  const titleText =
    errTip ||
    (state === 'playing'
      ? `停止试听${voice?.name ? `「${voice.name}」` : ''}`
      : `一键试听${voice?.name ? `「${voice.name}」` : '所选音色'}样音`);

  return (
    <span className="relative inline-flex shrink-0 items-center">
      <button
        type="button"
        onClick={() => void handleClick()}
        disabled={!resolvedUrl && state === 'idle'}
        title={titleText}
        aria-label={titleText}
        className={
          className ||
          `inline-flex shrink-0 items-center justify-center gap-1.5 rounded-xl border transition-all disabled:cursor-not-allowed disabled:opacity-45 ${
            compact ? 'px-2.5 py-1.5 text-[11px] font-medium' : 'px-3 py-2 text-xs font-medium'
          } ${state === 'playing' ? activeCls : idleCls}`
        }
      >
        {state === 'loading' ? (
          <Loader2 className="h-3.5 w-3.5 animate-spin" />
        ) : state === 'playing' ? (
          <Square className="h-3 w-3 fill-current" />
        ) : (
          <Volume2 className="h-3.5 w-3.5" />
        )}
        <span>{label}</span>
      </button>
      {errTip && (
        <span
          role="status"
          className="pointer-events-none absolute right-0 top-full z-30 mt-1 whitespace-nowrap rounded-lg border border-[var(--status-err)] bg-[var(--bg-surface)] px-2 py-1 text-[10px] font-medium text-[var(--status-err)] shadow-[var(--shadow-popover)]"
        >
          {errTip}
        </span>
      )}
    </span>
  );
};
