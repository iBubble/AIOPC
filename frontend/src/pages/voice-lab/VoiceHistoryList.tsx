import React, { useCallback, useEffect, useState } from 'react';
import { Download, History, Loader2, RefreshCw } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api, getAuthToken } from '@/lib/api';
import { extractMetaTiming } from '@/lib/generationTiming';

export type VoiceHistoryMode = 'tts' | 'convert' | 'separate';

interface AudioAssetRecord {
  id: string;
  filename: string;
  url: string;
  downloadUrl: string;
  durationSec: number;
  fileSize: number;
  startedAt?: string | null;
  finishedAt?: string | null;
  generationDurationMs?: number | null;
  createdAt?: string;
  meta: Record<string, unknown>;
}

function matchVoiceMode(item: AudioAssetRecord, mode: VoiceHistoryMode): boolean {
  const op = String(item.meta.op ?? '').toLowerCase();
  const usage = String(item.meta.usage ?? '').toLowerCase();
  const fn = item.filename.toLowerCase();
  if (usage === 'voice_clone_sample') return false;

  if (mode === 'convert') {
    return op === 'convert' || fn.startsWith('converted.');
  }
  if (mode === 'separate') {
    return op === 'separate_vocals' || op === 'separate' || fn.includes('vocals') || fn.includes('accompaniment');
  }
  // tts
  if (op === 'convert' || op === 'separate_vocals' || op === 'separate') return false;
  return op === 'tts' || Boolean(item.meta.dialect) || fn.startsWith('tts_') || fn.startsWith('cosy_tts');
}

function normalizeAudioList(res: unknown): AudioAssetRecord[] {
  const raw = Array.isArray(res)
    ? res
    : res && typeof res === 'object' && Array.isArray((res as Record<string, unknown>).items)
      ? ((res as Record<string, unknown>).items as unknown[])
      : [];
  return raw
    .filter((x): x is Record<string, unknown> => Boolean(x && typeof x === 'object'))
    .map((r) => {
      const id = String(r.id ?? '');
      const dl = id ? `/api/v1/assets/${encodeURIComponent(id)}/download` : String(r.download_url ?? r.url ?? '');
      const inlineUrl = id ? `${dl}?inline=1` : String(r.url ?? '');
      const meta = r.meta && typeof r.meta === 'object' ? (r.meta as Record<string, unknown>) : {};
      const metaTiming = extractMetaTiming(meta);
      return {
        id,
        filename: String(r.filename ?? id),
        url: inlineUrl,
        downloadUrl: dl,
        durationSec: Number(r.duration_sec ?? r.duration ?? 0),
        fileSize: Number(r.file_size ?? r.size ?? 0),
        startedAt: (r.started_at ? String(r.started_at) : null) ?? metaTiming.started_at,
        finishedAt: (r.finished_at ? String(r.finished_at) : null) ?? metaTiming.finished_at,
        generationDurationMs: typeof r.generation_duration_ms === 'number' ? r.generation_duration_ms : metaTiming.generation_duration_ms,
        createdAt: r.created_at ? String(r.created_at) : undefined,
        meta,
      };
    })
    .filter((x) => Boolean(x.id));
}

async function downloadAudioAuth(url: string, filename: string): Promise<void> {
  const headers = new Headers();
  const token = getAuthToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(url, { headers, credentials: 'same-origin' });
  if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
  const blob = await resp.blob();
  const objUrl = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = objUrl;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(objUrl), 2500);
}

interface VoiceHistoryListProps {
  mode: VoiceHistoryMode;
  title: string;
  refreshKey: number;
}

/** 语音实验室子功能持久化历史成品列表（从 /api/v1/assets?category=audio 加载，刷新/切 Tab 不丢失） */
export const VoiceHistoryList: React.FC<VoiceHistoryListProps> = ({ mode, title, refreshKey }) => {
  const [items, setItems] = useState<AudioAssetRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [errMsg, setErrMsg] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/assets', {
        query: { category: 'audio', source_tag: 'voice', page_size: 40 },
      });
      setItems(normalizeAudioList(res).filter((a) => matchVoiceMode(a, mode)).slice(0, 8));
    } catch {
      // 保持既有记录
    } finally {
      setLoading(false);
    }
  }, [mode]);

  useEffect(() => {
    void load();
  }, [load, refreshKey]);

  useAuthRefresh(() => void load());

  const handleDelete = async (id: string) => {
    setErrMsg('');
    try {
      await api.delete(`/api/v1/assets/${encodeURIComponent(id)}`);
      setItems((prev) => prev.filter((x) => x.id !== id));
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : '删除音频成品失败');
    }
  };

  return (
    <div className="space-y-2.5 border-t border-[var(--border-subtle)] pt-3.5">
      <div className="flex items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-secondary)]">
          <History className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>{title}（{items.length}）</span>
        </span>
        <button
          type="button"
          onClick={() => void load()}
          disabled={loading}
          className="inline-flex items-center gap-1 text-[11px] text-[var(--text-muted)] hover:text-[var(--text-primary)]"
        >
          <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />
          <span>刷新</span>
        </button>
      </div>
      {errMsg && <p className="text-[11px] text-[var(--status-err)]">{errMsg}</p>}
      {items.length === 0 ? (
        <p className="rounded-xl border border-dashed border-[var(--border-subtle)] py-4 text-center text-[11px] text-[var(--text-muted)]">
          {loading ? '正在加载历史音频成品...' : '暂无历史音频成品，生成后将永久保存在此与素材库音频资产中'}
        </p>
      ) : (
        <div className="max-h-64 space-y-2 overflow-y-auto pr-1">
          {items.map((it) => (
            <div key={it.id} className="space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
              <div className="flex items-center justify-between gap-2 text-[11px]">
                <span className="truncate font-medium text-[var(--text-primary)]" title={it.filename}>{it.filename}</span>
                <div className="flex shrink-0 items-center gap-1.5">
                  {it.durationSec > 0 && <span className="font-mono text-[10px] text-[var(--text-muted)]">{it.durationSec.toFixed(1)}s</span>}
                  <button
                    type="button"
                    disabled={downloadingId === it.id}
                    onClick={() => {
                      setDownloadingId(it.id);
                      void downloadAudioAuth(it.downloadUrl, it.filename).finally(() => setDownloadingId(null));
                    }}
                    className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[10px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
                  >
                    {downloadingId === it.id ? <Loader2 className="h-3 w-3 animate-spin" /> : <Download className="h-3 w-3" />}
                    <span>下载</span>
                  </button>
                  <InlineDeleteConfirm compact title={`删除音频成品「${it.filename}」`} confirmLabel="删" onConfirm={() => handleDelete(it.id)} />
                </div>
              </div>
              <audio controls preload="metadata" src={it.url} className="h-8 w-full" />
              <GenerationTimingBar
                startedAt={it.startedAt}
                finishedAt={it.finishedAt}
                generationDurationMs={it.generationDurationMs}
                variant="compact"
              />
            </div>
          ))}
        </div>
      )}
    </div>
  );
};
