import React, { useEffect, useRef, useState } from 'react';
import { Check, Copy, Download, FileAudio, History, Loader2, Music4, Trash2, Upload } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import { copyTextToClipboard } from '@/lib/clipboard';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { uploadFileChunked, uploadFileDirect } from '@/lib/uploader';
import { formatDuration, type MusicChordEvent, type TranscribeResult } from './types';

interface TranscribeHistoryEntry {
  id: string;
  filename: string;
  createdAt: string;
  result: TranscribeResult;
}

function loadTranscribeHistory(key: string): TranscribeHistoryEntry[] {
  try {
    const raw = window.localStorage.getItem(key);
    const parsed = raw ? (JSON.parse(raw) as unknown) : [];
    return Array.isArray(parsed) ? (parsed as TranscribeHistoryEntry[]).slice(0, 5) : [];
  } catch {
    return [];
  }
}

function normalizeTranscribe(raw: Record<string, unknown>, melodyOnly: boolean): TranscribeResult {
  const nested =
    raw.result && typeof raw.result === 'object' ? (raw.result as Record<string, unknown>) : {};
  const src: Record<string, unknown> = { ...nested, ...raw };
  const bpmRaw = src.bpm ?? src.tempo ?? nested.bpm ?? nested.tempo;
  const bpm = typeof bpmRaw === 'number' ? Math.round(bpmRaw * 10) / 10 : Number(bpmRaw) || null;
  const key = String(src.key ?? src.tonality ?? src.scale ?? nested.key ?? nested.tonality ?? '未检出');
  const timeSignature = String(src.time_signature ?? src.meter ?? nested.time_signature ?? '4/4');
  const abcNotation = String(src.abc ?? src.abc_notation ?? src.score_abc ?? src.sheet_abc ?? nested.abc ?? '');
  const rawChords = Array.isArray(src.chords)
    ? src.chords
    : Array.isArray(src.chord_progression)
      ? src.chord_progression
      : Array.isArray(nested.chords)
        ? nested.chords
        : [];
  const chords: MusicChordEvent[] = rawChords.map((item, idx) => {
    if (typeof item === 'string') return { chord: item, startSec: idx * 2, measure: idx + 1 };
    const obj = item as Record<string, unknown>;
    return {
      chord: String(obj.chord ?? obj.label ?? obj.symbol ?? 'N.C.'),
      startSec: Number(obj.start_sec ?? obj.start ?? obj.time ?? idx * 2),
      endSec: obj.end_sec !== undefined ? Number(obj.end_sec) : obj.end !== undefined ? Number(obj.end) : undefined,
      measure: obj.measure !== undefined ? Number(obj.measure) : idx + 1,
    };
  });
  return { bpm, key, timeSignature, chords, abcNotation, melodyOnly };
}

/** 音频扒谱（SheetSage2）：上传 MP3/WAV/M4A 识别 BPM、调式、和弦时间轴与 ABC 乐谱 */
export const TranscribeTab: React.FC = () => {
  const { user } = useAuth();
  const storageKey = `opc-music-transcribe-history:${user?.id || 'guest'}`;
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [file, setFile] = useState<File | null>(null);
  const [previewUrl, setPreviewUrl] = useState('');
  const [melodyOnly, setMelodyOnly] = useState(false);
  const [uploadPct, setUploadPct] = useState<number | null>(null);
  const [running, setRunning] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [history, setHistory] = useState<TranscribeHistoryEntry[]>(() => loadTranscribeHistory(storageKey));
  const [result, setResult] = useState<TranscribeResult | null>(() => loadTranscribeHistory(storageKey)[0]?.result ?? null);
  const [activeFilename, setActiveFilename] = useState(() => loadTranscribeHistory(storageKey)[0]?.filename ?? '');
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    const list = loadTranscribeHistory(storageKey);
    setHistory(list);
    if (list[0]) {
      setResult(list[0].result);
      setActiveFilename(list[0].filename);
    }
  }, [storageKey]);

  const persistHistory = (next: TranscribeHistoryEntry[]) => {
    const trimmed = next.slice(0, 5);
    setHistory(trimmed);
    try {
      window.localStorage.setItem(storageKey, JSON.stringify(trimmed));
    } catch {
      // 忽略存储限额
    }
  };

  useEffect(() => {
    return () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl);
    };
  }, [previewUrl]);

  const handleFilePick = (picked: File | undefined) => {
    if (!picked) return;
    if (previewUrl) URL.revokeObjectURL(previewUrl);
    setFile(picked);
    setPreviewUrl(URL.createObjectURL(picked));
    setErrorMsg('');
  };

  const handleTranscribe = async () => {
    if (!file) {
      setErrorMsg('请先选择待扒谱的音频文件（MP3 / WAV / M4A）');
      return;
    }
    setRunning(true);
    setErrorMsg('');
    setUploadPct(0);
    try {
      const asset =
        file.size > 50 * 1024 * 1024
          ? await uploadFileChunked({
              file,
              category: 'audio',
              onProgress: (p) => setUploadPct(p.percent),
            })
          : await uploadFileDirect(file, 'audio');
      setUploadPct(100);

      const raw = await api.post<Record<string, unknown>>('/api/v1/music/transcribe', {
        asset_id: asset.id,
        audio_asset_id: asset.id,
        filename: asset.filename || file.name,
        melody_only: melodyOnly,
      });
      const normalized = normalizeTranscribe(raw || {}, melodyOnly);
      const sourceName = asset.filename || file.name;
      setResult(normalized);
      setActiveFilename(sourceName);
      persistHistory([
        {
          id: `tr_${Date.now()}`,
          filename: sourceName,
          createdAt: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
          result: normalized,
        },
        ...history,
      ]);
      revokeBlobUrl(previewUrl);
      setFile(null);
      setPreviewUrl('');
      setMelodyOnly(false);
      if (fileInputRef.current) fileInputRef.current.value = '';
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'SheetSage2 音频扒谱失败，请稍后重试');
    } finally {
      setRunning(false);
      setUploadPct(null);
    }
  };

  const copyAbc = async () => {
    if (!result?.abcNotation) return;
    if (await copyTextToClipboard(result.abcNotation)) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    }
  };

  const downloadAbc = () => {
    if (!result?.abcNotation) return;
    const blob = new Blob([result.abcNotation], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${(file?.name || activeFilename || 'sheetsage-score').replace(/\.[^.]+$/, '')}.abc`;
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      {/* 左侧上传配置卡 */}
      <SplitScrollPane className="lg:col-span-5">
        <section className="studio-card space-y-4 rounded-2xl p-5">
          <div className="flex items-center gap-2">
          <Music4 className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">SheetSage2 音频扒谱</h2>
        </div>
        <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
          上传人声或伴奏音频，自动解析曲速 BPM、主调式、逐小节和弦进行与标准 ABC 记谱法文本。
        </p>

        <input
          ref={fileInputRef}
          type="file"
          accept=".mp3,.wav,.m4a,.flac,audio/*"
          className="hidden"
          onChange={(e) => handleFilePick(e.target.files?.[0])}
        />
        <button
          type="button"
          onClick={() => fileInputRef.current?.click()}
          className="flex w-full flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-4 py-8 text-center transition-colors hover:border-[var(--accent)]"
        >
          <Upload className="mb-2 h-6 w-6 text-[var(--accent)]" />
          <span className="text-xs font-medium text-[var(--text-primary)]">
            {file ? file.name : '点击上传音频文件（MP3 / WAV / M4A）'}
          </span>
          <span className="mt-1 text-[11px] text-[var(--text-muted)]">
            {file
              ? `${(file.size / 1024 / 1024).toFixed(2)} MB · 大于 50MB 自动启用 10MB 分片上传`
              : '支持直传与 10MB 分片断点上传'}
          </span>
        </button>

        {previewUrl && <audio controls src={previewUrl} className="w-full" />}

        <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs text-[var(--text-secondary)]">
          <span>仅提取主旋律（melody_only，跳过和弦推断加速处理）</span>
          <input
            type="checkbox"
            checked={melodyOnly}
            onChange={(e) => setMelodyOnly(e.target.checked)}
            className="h-4 w-4 accent-[var(--accent)]"
          />
        </label>

        {uploadPct !== null && (
          <div className="space-y-1">
            <div className="flex justify-between font-mono text-[11px] text-[var(--text-muted)]">
              <span>音频资产上传进度</span>
              <span>{uploadPct}%</span>
            </div>
            <div className="h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]">
              <div className="h-full bg-[var(--accent)] transition-all" style={{ width: `${uploadPct}%` }} />
            </div>
          </div>
        )}

        {errorMsg && (
          <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
            {errorMsg}
          </div>
        )}

        <button
          type="button"
          disabled={running || !file}
          onClick={() => void handleTranscribe()}
          className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
        >
          {running ? <Loader2 className="h-4 w-4 animate-spin" /> : <FileAudio className="h-4 w-4" />}
          <span>{running ? 'SheetSage2 扒谱解析中...' : '开始音频扒谱'}</span>
          <PointsCostBadge pricingKey="music_transcribe" variant="on-accent" />
        </button>

        {history.length > 0 && (
          <div className="space-y-2 border-t border-[var(--border-subtle)] pt-3">
            <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
              <span className="inline-flex items-center gap-1 font-medium">
                <History className="h-3.5 w-3.5 text-[var(--accent)]" /> 近期扒谱记录（{history.length}/5）
              </span>
              <button
                type="button"
                onClick={() => persistHistory([])}
                className="inline-flex items-center gap-0.5 hover:text-[var(--status-err)]"
              >
                <Trash2 className="h-3 w-3" /> 清空
              </button>
            </div>
            <div className="space-y-1.5">
              {history.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => {
                    setResult(item.result);
                    setActiveFilename(item.filename);
                  }}
                  className="flex w-full items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-left text-xs hover:border-[var(--accent-border)]"
                >
                  <div className="min-w-0 flex-1">
                    <div className="truncate font-medium text-[var(--text-primary)]">{item.filename}</div>
                    <div className="font-mono text-[10px] text-[var(--text-muted)]">
                      {item.result.bpm ? `${item.result.bpm} BPM` : '--'} · {item.result.key} · {item.result.chords.length} 段和弦
                    </div>
                  </div>
                  <span className="shrink-0 font-mono text-[10px] text-[var(--text-muted)]">{item.createdAt}</span>
                </button>
              ))}
            </div>
          </div>
        )}
        </section>
      </SplitScrollPane>

      {/* 右侧乐理指标 + 和弦时间轴 + ABC 乐谱 */}
      <SplitScrollPane as="section" className="space-y-4 lg:col-span-7">
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {[
            { label: 'BPM 速度', value: result?.bpm ? `${result.bpm}` : '--' },
            { label: '识别调式', value: result?.key || '--' },
            { label: '拍号', value: result?.timeSignature || '--' },
            { label: '和弦分段', value: result ? `${result.chords.length} 段` : '--' },
          ].map((stat) => (
            <div key={stat.label} className="studio-card rounded-xl p-3.5">
              <div className="text-[11px] text-[var(--text-muted)]">{stat.label}</div>
              <div className="mt-1 font-mono text-lg font-semibold text-[var(--text-primary)]">
                {stat.value}
              </div>
            </div>
          ))}
        </div>

        <div className="studio-card rounded-2xl p-4">
          <h3 className="mb-3 text-xs font-semibold text-[var(--text-primary)]">和弦进行时间轴</h3>
          {result && result.chords.length > 0 ? (
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-4 md:grid-cols-5">
              {result.chords.map((c, idx) => (
                <div
                  key={`${c.chord}-${idx}`}
                  className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2"
                >
                  <div className="font-mono text-sm font-semibold text-[var(--accent)]">{c.chord}</div>
                  <div className="mt-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                    {formatDuration(c.startSec)}
                    {c.endSec !== undefined ? `–${formatDuration(c.endSec)}` : ` · 小节 ${c.measure ?? idx + 1}`}
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <p className="py-6 text-center text-xs text-[var(--text-muted)]">
              {result ? '当前为仅旋律模式或未检出显著和弦切换' : '完成音频扒谱后将按时间轴展示识别出的和弦卡片'}
            </p>
          )}
        </div>

        <div className="studio-card rounded-2xl p-4">
          <div className="mb-2.5 flex items-center justify-between gap-2">
            <h3 className="text-xs font-semibold text-[var(--text-primary)]">ABC 标准乐谱文本</h3>
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                disabled={!result?.abcNotation}
                onClick={() => void copyAbc()}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-45"
              >
                {copied ? <Check className="h-3.5 w-3.5 text-[var(--status-ok)]" /> : <Copy className="h-3.5 w-3.5" />}
                <span>{copied ? '已复制' : '复制 ABC'}</span>
              </button>
              <button
                type="button"
                disabled={!result?.abcNotation}
                onClick={downloadAbc}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-medium text-[var(--accent)] disabled:opacity-45"
              >
                <Download className="h-3.5 w-3.5" />
                <span>下载 .abc</span>
              </button>
            </div>
          </div>
          <textarea
            readOnly
            rows={8}
            value={result?.abcNotation || ''}
            placeholder="扒谱完成后将在此输出可编辑/可导出的 ABC 记谱法文本（X:1 / T: / M: / K: ...）"
            className="studio-input w-full rounded-xl p-3 font-mono text-xs leading-relaxed"
          />
        </div>
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
