import React, { useEffect, useRef, useState } from 'react';
import { Check, Copy, FileAudio, History, Keyboard, Loader2, Mic, Square, Trash2, Upload } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { copyTextToClipboard } from '@/lib/clipboard';
import { useAudioRecorder } from './useAudioRecorder';

interface SttApiResponse {
  text?: string;
  transcript?: string;
  duration_ms?: number;
  elapsed_ms?: number;
  language?: string;
}

interface SttHistoryEntry {
  id: string;
  filename: string;
  text: string;
  elapsedMs: number;
  createdAt: string;
}

function loadSttHistory(storageKey: string): SttHistoryEntry[] {
  try {
    const raw = window.localStorage.getItem(storageKey);
    const parsed = raw ? (JSON.parse(raw) as unknown) : [];
    return Array.isArray(parsed) ? (parsed as SttHistoryEntry[]).slice(0, 5) : [];
  } catch {
    return [];
  }
}

/** 工具 ①：页内中文语音转文字 STT 测试卡（上传或录音 + 识别耗时 + 一键复制 + 全局 F1 快捷键引导） */
export const SttTestPanel: React.FC = () => {
  const { user } = useAuth();
  const storageKey = `opc-voice-stt-history:${user?.id || 'guest'}`;
  const fileRef = useRef<HTMLInputElement | null>(null);
  const recorder = useAudioRecorder('stt-recording.webm');
  const [running, setRunning] = useState(false);
  const [history, setHistory] = useState<SttHistoryEntry[]>(() => loadSttHistory(storageKey));
  const [text, setText] = useState(() => loadSttHistory(storageKey)[0]?.text ?? '');
  const [elapsedMs, setElapsedMs] = useState<number | null>(() => loadSttHistory(storageKey)[0]?.elapsedMs ?? null);
  const [errorMsg, setErrorMsg] = useState('');
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    const list = loadSttHistory(storageKey);
    setHistory(list);
    if (list[0]) {
      setText(list[0].text);
      setElapsedMs(list[0].elapsedMs);
    }
  }, [storageKey]);

  const persistHistory = (next: SttHistoryEntry[]) => {
    const trimmed = next.slice(0, 5);
    setHistory(trimmed);
    try {
      window.localStorage.setItem(storageKey, JSON.stringify(trimmed));
    } catch {
      // 忽略配额限制
    }
  };

  const runStt = async () => {
    if (!recorder.audioFile) {
      setErrorMsg('请先上传音频或使用麦克风录制语音');
      return;
    }
    setRunning(true);
    setErrorMsg('');
    const t0 = performance.now();
    try {
      const form = new FormData();
      form.append('file', recorder.audioFile, recorder.audioFile.name);
      form.append('language', 'zh');
      const res = await api.post<SttApiResponse>('/api/v1/audio/stt', form);
      const out = (res?.text || res?.transcript || '').trim();
      const finalText = out || '（未检出清晰中文语音）';
      const costMs = Math.round(res?.elapsed_ms ?? res?.duration_ms ?? performance.now() - t0);
      setText(finalText);
      setElapsedMs(costMs);
      recorder.clear();
      if (fileRef.current) fileRef.current.value = '';
      if (out) {
        persistHistory([
          {
            id: `stt_${Date.now()}`,
            filename: recorder.audioFile.name,
            text: out,
            elapsedMs: costMs,
            createdAt: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
          },
          ...history,
        ]);
      }
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '中文 STT 语音识别失败');
    } finally {
      setRunning(false);
    }
  };

  const copyResult = async () => {
    if (!text) return;
    if (await copyTextToClipboard(text)) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    }
  };

  return (
    <div className="studio-card space-y-4 rounded-2xl p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h3 className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
            <Mic className="h-4 w-4 text-[var(--accent)]" />
            <span>中文语音转文字（STT · Faster-Whisper）</span>
          </h3>
          <p className="mt-1 text-xs text-[var(--text-secondary)]">
            支持本地音频上传或麦克风即录即转，快速测试高精度中文识别速度与断句质量。
          </p>
        </div>

        {/* 全局 F1 悬浮球快捷键提示 */}
        <div className="flex items-center gap-2 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs text-[var(--text-primary)]">
          <Keyboard className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <span>
            全站任意输入框按住{' '}
            <kbd className="rounded border border-[var(--accent-border)] bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[11px] font-semibold text-[var(--accent)]">
              F1
            </kbd>{' '}
            或点击右下角悬浮球即可实时语音回填
          </span>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
        <div className="space-y-3 lg:col-span-5">
          <input
            ref={fileRef}
            type="file"
            accept=".wav,.mp3,.m4a,.webm,.ogg,audio/*"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) void recorder.setExternalFile(f);
            }}
          />
          <div className="grid grid-cols-2 gap-2">
            <button
              type="button"
              onClick={() => fileRef.current?.click()}
              disabled={recorder.recording}
              className="flex items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
            >
              <Upload className="h-4 w-4 text-[var(--accent)]" />
              <span>上传音频</span>
            </button>
            <button
              type="button"
              onClick={() => (recorder.recording ? recorder.stop() : void recorder.start())}
              className={`flex items-center justify-center gap-1.5 rounded-xl border px-3 py-2.5 text-xs font-medium ${
                recorder.recording
                  ? 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-primary)] hover:border-[var(--accent)]'
              }`}
            >
              {recorder.recording ? <Square className="h-3.5 w-3.5 fill-current" /> : <Mic className="h-4 w-4 text-[var(--accent)]" />}
              <span>{recorder.recording ? `停止 (${recorder.elapsedSec}s)` : '麦克风录音'}</span>
            </button>
          </div>

          {recorder.audioFile && (
            <div className="flex items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)]">
              <span className="flex items-center gap-1.5 truncate">
                <FileAudio className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />
                <span className="truncate">{recorder.audioFile.name}</span>
              </span>
              {recorder.durationSec && <span className="font-mono text-[11px]">{recorder.durationSec}s</span>}
            </div>
          )}

          {(errorMsg || recorder.error) && (
            <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
              {errorMsg || recorder.error}
            </div>
          )}

          <button
            type="button"
            disabled={running || !recorder.audioFile || recorder.recording}
            onClick={() => void runStt()}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            {running ? <Loader2 className="h-4 w-4 animate-spin" /> : <Mic className="h-4 w-4" />}
            <span>{running ? '正在识别中文语音...' : '开始中文 STT 识别'}</span>
            <PointsCostBadge pricingKey="audio_stt" variant="on-accent" />
          </button>
        </div>

        <div className="space-y-2 lg:col-span-7">
          <div className="flex items-center justify-between text-xs">
            <span className="font-medium text-[var(--text-secondary)]">
              识别结果 {elapsedMs !== null && <span className="ml-2 font-mono text-[var(--status-ok)]">耗时 {elapsedMs} ms</span>}
            </span>
            <button
              type="button"
              disabled={!text}
              onClick={() => void copyResult()}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-45"
            >
              {copied ? <Check className="h-3.5 w-3.5 text-[var(--status-ok)]" /> : <Copy className="h-3.5 w-3.5" />}
              <span>{copied ? '已复制' : '一键复制'}</span>
            </button>
          </div>
          <textarea
            readOnly
            rows={5}
            value={text}
            placeholder="识别出的中文文本将在此展示..."
            className="studio-input w-full resize-none rounded-xl p-3 text-xs leading-relaxed"
          />
          {history.length > 0 && (
            <div className="space-y-1.5 pt-1">
              <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
                <span className="inline-flex items-center gap-1 font-medium">
                  <History className="h-3 w-3 text-[var(--accent)]" /> 最近识别记录（{history.length}/5）
                </span>
                <button
                  type="button"
                  onClick={() => persistHistory([])}
                  className="inline-flex items-center gap-0.5 hover:text-[var(--status-err)]"
                >
                  <Trash2 className="h-3 w-3" /> 清空
                </button>
              </div>
              <div className="space-y-1">
                {history.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => {
                      setText(item.text);
                      setElapsedMs(item.elapsedMs);
                    }}
                    className="flex w-full items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-left text-[11px] hover:border-[var(--accent-border)]"
                  >
                    <span className="truncate text-[var(--text-primary)]">{item.text}</span>
                    <span className="shrink-0 font-mono text-[10px] text-[var(--text-muted)]">{item.createdAt}</span>
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
