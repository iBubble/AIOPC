import React, { useCallback, useEffect, useRef, useState } from 'react';
import { ChevronLeft, ChevronRight, Loader2, Mic, Square } from 'lucide-react';
import { api } from '@/lib/api';
import { copyTextToClipboard } from '@/lib/clipboard';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { insertTextIntoInput, isTextInputTarget } from '@/lib/inputInsert';

const FAB_DOCKED_KEY = 'opc-voice-fab-docked';

type VoiceState = 'idle' | 'recording' | 'transcribing';

interface SttResponse {
  text?: string;
  transcript?: string;
}

/**
 * 全局右下角语音悬浮球：品牌靛蓝呼吸光效 + 全局 F1（非密码框）录音转文字并回填焦点输入框
 */
export const GlobalVoiceFab: React.FC = () => {
  const [state, setState] = useState<VoiceState>('idle');
  const [notice, setNotice] = useState<string>('');
  const [elapsedSec, setElapsedSec] = useState<number>(0);
  const [docked, setDocked] = useState<boolean>(() => {
    try {
      return window.localStorage.getItem(FAB_DOCKED_KEY) !== '0';
    } catch {
      return true;
    }
  });

  const toggleDocked = useCallback(() => {
    setDocked((prev) => {
      const next = !prev;
      try {
        window.localStorage.setItem(FAB_DOCKED_KEY, next ? '1' : '0');
      } catch {
        // 静默忽略存储配额限制
      }
      return next;
    });
  }, []);

  const recorderRef = useRef<MediaRecorder | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const chunksRef = useRef<BlobPart[]>([]);
  const lastInputRef = useRef<HTMLInputElement | HTMLTextAreaElement | null>(null);
  const f1HeldRef = useRef(false);
  const startRequestIdRef = useRef(0);
  const startingRef = useRef(false);
  const stateRef = useRef<VoiceState>('idle');
  stateRef.current = state;

  const showNotice = useCallback((msg: string) => {
    setNotice(msg);
    window.setTimeout(() => {
      setNotice((curr) => (curr === msg ? '' : curr));
    }, 3200);
  }, []);

  // 记录最近聚焦的非密码输入控件，便于点击悬浮球时仍能精准回填
  useEffect(() => {
    const onFocusIn = (ev: FocusEvent) => {
      if (isTextInputTarget(ev.target as Element | null)) {
        lastInputRef.current = ev.target as HTMLInputElement | HTMLTextAreaElement;
      }
    };
    document.addEventListener('focusin', onFocusIn);
    return () => document.removeEventListener('focusin', onFocusIn);
  }, []);

  // 录音秒表
  useEffect(() => {
    if (state !== 'recording') {
      setElapsedSec(0);
      return undefined;
    }
    const timer = window.setInterval(() => setElapsedSec((s) => s + 1), 1000);
    return () => window.clearInterval(timer);
  }, [state]);

  const stopRecording = useCallback(() => {
    // 若仍在等待 getUserMedia 权限返回，推进请求序号使其落盘后自动停止释放麦克风
    startRequestIdRef.current += 1;
    startingRef.current = false;
    const rec = recorderRef.current;
    if (rec && rec.state !== 'inactive') {
      rec.stop();
    } else if (streamRef.current) {
      streamRef.current.getTracks().forEach((t) => t.stop());
      streamRef.current = null;
      setState('idle');
    }
  }, []);

  const uploadAndFill = useCallback(
    async (blob: Blob) => {
      setState('transcribing');
      try {
        const form = new FormData();
        form.append('file', blob, 'voice-input.webm');
        form.append('language', 'zh');
        const res = await api.post<SttResponse>('/api/v1/audio/stt', form);
        const text = (res.text || res.transcript || '').trim();
        if (!text) {
          showNotice('未识别到清晰语音，请重试');
          return;
        }
        const active = document.activeElement;
        const target = isTextInputTarget(active) ? active : lastInputRef.current;
        if (target && document.contains(target)) {
          insertTextIntoInput(target, text);
          showNotice(`已回填：${text.slice(0, 24)}${text.length > 24 ? '…' : ''}`);
        } else {
          const copied = await copyTextToClipboard(text);
          showNotice(copied ? `已识别并复制：${text.slice(0, 24)}` : `已识别：${text.slice(0, 24)}`);
        }
      } catch (err) {
        const msg = err instanceof Error ? err.message : '语音识别服务暂不可用';
        showNotice(msg);
      } finally {
        setState('idle');
      }
    },
    [showNotice],
  );

  const startRecording = useCallback(async (fromF1 = false) => {
    if (stateRef.current !== 'idle' || startingRef.current) return;
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === 'undefined') {
      showNotice('当前浏览器环境不支持麦克风录音');
      return;
    }
    const reqId = ++startRequestIdRef.current;
    startingRef.current = true;
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      startingRef.current = false;
      // 若在异步授权期间用户已松开 F1 或取消，立即释放音轨并复位非录音态，绝不卡死
      if (reqId !== startRequestIdRef.current || (fromF1 && !f1HeldRef.current)) {
        stream.getTracks().forEach((t) => t.stop());
        setState('idle');
        return;
      }
      streamRef.current = stream;
      chunksRef.current = [];
      const rec = new MediaRecorder(stream);
      recorderRef.current = rec;
      rec.ondataavailable = (ev) => {
        if (ev.data.size > 0) chunksRef.current.push(ev.data);
      };
      rec.onstop = () => {
        stream.getTracks().forEach((t) => t.stop());
        streamRef.current = null;
        recorderRef.current = null;
        const blob = new Blob(chunksRef.current, { type: rec.mimeType || 'audio/webm' });
        if (blob.size > 0) {
          void uploadAndFill(blob);
        } else {
          setState('idle');
        }
      };
      rec.start();
      setState('recording');
    } catch {
      startingRef.current = false;
      showNotice('麦克风权限被拒绝或未检测到录音设备');
      setState('idle');
    }
  }, [showNotice, uploadAndFill]);

  // 组件卸载时释放麦克风资源
  useEffect(() => {
    return () => {
      startRequestIdRef.current += 1;
      const rec = recorderRef.current;
      if (rec && rec.state !== 'inactive') rec.stop();
      streamRef.current?.getTracks().forEach((t) => t.stop());
    };
  }, []);

  // 全局监听 F1（按住录音、松开提交；密码框不拦截）
  useEffect(() => {
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key !== 'F1') return;
      const active = document.activeElement;
      if (active instanceof HTMLInputElement && active.type.toLowerCase() === 'password') return;
      ev.preventDefault();
      if (!f1HeldRef.current && stateRef.current === 'idle' && !startingRef.current) {
        f1HeldRef.current = true;
        void startRecording(true);
      }
    };
    const onKeyUp = (ev: KeyboardEvent) => {
      if (ev.key !== 'F1' || !f1HeldRef.current) return;
      ev.preventDefault();
      f1HeldRef.current = false;
      if (stateRef.current === 'recording' || startingRef.current) stopRecording();
    };
    window.addEventListener('keydown', onKeyDown);
    window.addEventListener('keyup', onKeyUp);
    return () => {
      window.removeEventListener('keydown', onKeyDown);
      window.removeEventListener('keyup', onKeyUp);
    };
  }, [startRecording, stopRecording]);

  const handleClick = () => {
    if (state === 'idle') void startRecording();
    else if (state === 'recording') stopRecording();
  };

  const showExpanded = !docked || state !== 'idle';

  return (
    <div
      className={`fixed bottom-24 z-40 flex flex-col items-end gap-2 transition-all duration-200 ${
        showExpanded ? 'right-4' : 'right-0'
      }`}
    >
      {(notice || state !== 'idle') && (
        <div className="mr-1 max-w-[260px] flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs text-[var(--text-primary)] shadow-[var(--shadow-popover)]">
          <span>
            {state === 'recording'
              ? `正在录音 ${elapsedSec}s（松开 F1 或点击结束）`
              : state === 'transcribing'
                ? '正在调用中文 STT 识别...'
                : notice}
          </span>
          <PointsCostBadge pricingKey="audio_stt" variant="subtle" />
        </div>
      )}

      {showExpanded ? (
        <div className="flex items-center gap-1.5">
          {state === 'idle' && (
            <PointsCostBadge pricingKey="audio_stt" variant="subtle" />
          )}
          {state === 'idle' && (
            <button
              type="button"
              onClick={toggleDocked}
              aria-label="收起语音悬浮球至右边缘"
              title="贴边收起，避免遮挡操作区"
              className="flex h-7 w-7 items-center justify-center rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-muted)] shadow-[var(--shadow-card)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
            >
              <ChevronRight className="h-3.5 w-3.5" />
            </button>
          )}
          <button
            type="button"
            onClick={handleClick}
            aria-label="全局语音输入（快捷键 F1）"
            title="点击或按住 F1 语音输入，自动回填当前输入框"
            className="group relative flex h-11 w-11 items-center justify-center rounded-full bg-[var(--accent)] text-[var(--accent-fg)] shadow-[var(--shadow-fab)] transition-transform hover:scale-105 hover:bg-[var(--accent-hover)] active:scale-95"
          >
            <span
              aria-hidden="true"
              className={`pointer-events-none absolute inset-0 rounded-full border-2 border-[var(--accent)] ${
                state === 'recording' ? 'animate-ping opacity-60' : 'animate-voice-pulse'
              }`}
            />
            {state === 'transcribing' ? (
              <Loader2 className="h-5 w-5 animate-spin" />
            ) : state === 'recording' ? (
              <Square className="h-4 w-4 fill-current" />
            ) : (
              <Mic className="h-5 w-5" />
            )}
            <span className="pointer-events-none absolute -top-1.5 -right-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1 py-0.5 font-mono text-[9px] font-semibold text-[var(--accent)] shadow-sm">
              F1
            </span>
          </button>
        </div>
      ) : (
        <button
          type="button"
          onClick={toggleDocked}
          aria-label="展开 F1 语音输入悬浮球"
          title="展开全局 F1 语音悬浮球（按住 F1 也可直接录音）"
          className="flex items-center gap-1 rounded-l-xl border border-r-0 border-[var(--border-subtle)] bg-[var(--bg-surface)] py-2 pl-2 pr-1.5 text-[var(--text-secondary)] shadow-[var(--shadow-card)] transition-colors hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
        >
          <ChevronLeft className="h-3.5 w-3.5" />
          <Mic className="h-4 w-4 text-[var(--accent)]" />
        </button>
      )}
    </div>
  );
};
