import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Globe2, Loader2, Mic2, Play, Plus, RefreshCw, Search, ShieldCheck } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { api } from '@/lib/api';
import { getVoiceLangBucket, type VoiceLangBucket } from '@/lib/voiceCatalog';
import { AudioMiniPlayer } from './AudioMiniPlayer';
import { postAudioEndpoint } from './audioApi';
import {
  classifyVoiceSource,
  sourceBadgeLabel,
  type VoiceProfile,
  type VoiceSourceFilter,
} from './types';

interface VoiceLibraryTabProps {
  voices: VoiceProfile[];
  loading: boolean;
  onRefresh: () => void;
  onQuickDialectTest: (voice: VoiceProfile) => void;
  onGoClone: () => void;
  onNotify: (msg: string) => void;
}

const SOURCE_FILTERS: Array<{ id: VoiceSourceFilter; label: string }> = [
  { id: 'all', label: '全部音色' },
  { id: 'external_shared', label: '外部精选' },
  { id: 'system', label: '系统预置' },
  { id: 'clone', label: '我的克隆' },
  { id: 'volc_v3', label: '火山 V3' },
];

/** 共享音色库（与数字人模块实时同步）：搜索、按来源筛选、内置试听、方言快测与删除自定义音色 */
export const VoiceLibraryTab: React.FC<VoiceLibraryTabProps> = ({
  voices,
  loading,
  onRefresh,
  onQuickDialectTest,
  onGoClone,
  onNotify,
}) => {
  const [keyword, setKeyword] = useState('');
  const [sourceFilter, setSourceFilter] = useState<VoiceSourceFilter>('all');
  const [langBucket, setLangBucket] = useState<VoiceLangBucket>('all');
  const [playingVoice, setPlayingVoice] = useState<{
    id: string;
    name: string;
    url: string;
    isBlob?: boolean;
    seq: number;
    voice?: VoiceProfile;
    fallbackTried?: boolean;
  } | null>(null);
  const [auditioningId, setAuditioningId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState('');
  const lastBlobRef = useRef<string>('');

  useEffect(() => {
    return () => {
      if (lastBlobRef.current) URL.revokeObjectURL(lastBlobRef.current);
    };
  }, []);

  const updatePlaying = (
    next: {
      id: string;
      name: string;
      url: string;
      isBlob?: boolean;
      seq: number;
      voice?: VoiceProfile;
      fallbackTried?: boolean;
    } | null,
  ) => {
    if (lastBlobRef.current && lastBlobRef.current !== next?.url) {
      URL.revokeObjectURL(lastBlobRef.current);
      lastBlobRef.current = '';
    }
    if (next?.isBlob) lastBlobRef.current = next.url;
    setPlayingVoice(next);
  };

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return voices.filter((v) => {
      if (sourceFilter !== 'all' && classifyVoiceSource(v.source, v.isSystem) !== sourceFilter) return false;
      if (langBucket !== 'all' && getVoiceLangBucket(v) !== langBucket) return false;
      if (!q) return true;
      return `${v.name} ${v.dialect} ${v.language} ${v.styleTag || ''} ${v.providerLabel || ''} ${v.description || ''} ${v.remoteVoiceId || ''}`
        .toLowerCase()
        .includes(q);
    });
  }, [voices, keyword, sourceFilter, langBucket]);

  const runRealtimeTtsAudition = async (voice: VoiceProfile) => {
    setAuditioningId(voice.id);
    try {
      const res = await postAudioEndpoint('/api/v1/voices/tts', {
        voice_id: voice.id,
        dialect: voice.dialect || 'standard',
        rate: '+0%',
        text: `你好，我是${voice.name}，当前正在共享音色库进行实时语音试听。`,
      });
      if (!res.url) throw new Error('暂未返回可播放试听音频');
      updatePlaying({
        id: voice.id,
        name: voice.name,
        url: res.url,
        isBlob: res.isBlobUrl,
        seq: Date.now(),
        voice,
        fallbackTried: true,
      });
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '音色试听失败');
    } finally {
      setAuditioningId(null);
    }
  };

  const handleAudition = async (voice: VoiceProfile) => {
    setErrorMsg('');
    if (voice.sampleUrl) {
      updatePlaying({
        id: voice.id,
        name: voice.name,
        url: voice.sampleUrl,
        isBlob: false,
        seq: Date.now(),
        voice,
        fallbackTried: false,
      });
      return;
    }
    await runRealtimeTtsAudition(voice);
  };

  const handleDelete = async (voice: VoiceProfile) => {
    if (voice.isSystem) return;
    setDeletingId(voice.id);
    setErrorMsg('');
    try {
      await api.delete(`/api/v1/voices/${encodeURIComponent(voice.id)}`);
      if (playingVoice?.id === voice.id) updatePlaying(null);
      onNotify(`已删除音色「${voice.name}」并同步数字人音色库`);
      onRefresh();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '删除音色失败');
    } finally {
      setDeletingId(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-col gap-3 rounded-2xl p-4 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex flex-1 flex-wrap items-center gap-2">
          <div className="relative min-w-[200px] flex-1 sm:max-w-xs">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="搜索音色名称、方言或说明..."
              className="studio-input w-full rounded-xl py-1.5 pr-3 pl-8 text-xs"
            />
          </div>
          <div className="flex flex-wrap gap-1.5">
            {SOURCE_FILTERS.map((f) => (
              <button
                key={f.id}
                type="button"
                onClick={() => setSourceFilter(f.id)}
                className={`rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors ${
                  sourceFilter === f.id
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {f.label}
              </button>
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {(
              [
                ['all', '全语种'],
                ['zh', '中文'],
                ['en', '英语'],
                ['ja_ko', '日韩'],
                ['global', '全球多语'],
              ] as const
            ).map(([lid, llabel]) => (
              <button
                key={lid}
                type="button"
                onClick={() => setLangBucket(lid)}
                className={`rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors ${
                  langBucket === lid
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {llabel}
              </button>
            ))}
            <span className="ml-1 text-[11px] text-[var(--text-muted)]">共 {filtered.length} 个音色</span>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--status-ok)]">
            <ShieldCheck className="h-3.5 w-3.5" />
            <span>与数字人实时同步</span>
          </span>
          <button
            type="button"
            onClick={onRefresh}
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            title="刷新音色库"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          </button>
          <button
            type="button"
            onClick={onGoClone}
            className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>克隆音色</span>
          </button>
        </div>
      </div>

      {playingVoice && (
        <AudioMiniPlayer
          src={playingVoice.url}
          label={`正在试听：${playingVoice.name}`}
          downloadName={`${playingVoice.name}.mp3`}
          autoPlay
          playTrigger={playingVoice.seq}
          onLoadError={() => {
            if (!playingVoice.isBlob && !playingVoice.fallbackTried && playingVoice.voice) {
              void runRealtimeTtsAudition(playingVoice.voice);
            }
          }}
        />
      )}

      {errorMsg && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2 text-xs text-[var(--status-err)]">
          {errorMsg}
        </div>
      )}

      {loading && voices.length === 0 ? (
        <div className="studio-card flex items-center justify-center rounded-2xl py-16 text-xs text-[var(--text-muted)]">
          <Loader2 className="mr-2 h-4 w-4 animate-spin text-[var(--accent)]" />
          正在同步系统预置音色与自定义声纹档案...
        </div>
      ) : filtered.length === 0 ? (
        <div className="studio-card rounded-2xl py-14 text-center text-xs text-[var(--text-muted)]">
          未找到符合条件的音色，请调整筛选条件或前往「声音克隆 & 方言」创建新音色。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
          {filtered.map((voice) => {
            const isSystem = voice.isSystem;
            return (
              <div key={voice.id} className="studio-card flex flex-col justify-between gap-3 rounded-2xl p-4">
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-2.5 min-w-0">
                      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--accent-soft)] text-[var(--accent)]">
                        <Mic2 className="h-4 w-4" />
                      </span>
                      <div className="min-w-0">
                        <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{voice.name}</h3>
                        <p className="truncate font-mono text-[11px] text-[var(--text-muted)]">
                          {voice.dialect} · {voice.durationSec ? `${voice.durationSec}s` : voice.language.toUpperCase()}
                        </p>
                      </div>
                    </div>
                    <span className="shrink-0 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[10px] font-medium text-[var(--text-secondary)]">
                      {sourceBadgeLabel(voice.source, isSystem)}
                    </span>
                  </div>
                  {voice.description && (
                    <p className="mt-2 line-clamp-2 text-xs text-[var(--text-secondary)]">{voice.description}</p>
                  )}
                </div>

                <div className="flex items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-3">
                  <div className="flex items-center gap-1.5">
                    <button
                      type="button"
                      disabled={auditioningId === voice.id}
                      onClick={() => void handleAudition(voice)}
                      className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-medium text-[var(--accent)] hover:opacity-90"
                    >
                      {auditioningId === voice.id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
                      <span>试听</span>
                    </button>
                    <button
                      type="button"
                      onClick={() => onQuickDialectTest(voice)}
                      className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                    >
                      <Globe2 className="h-3.5 w-3.5" />
                      <span>方言快测</span>
                    </button>
                  </div>

                  {!isSystem && (
                    <InlineDeleteConfirm
                      compact
                      title={`删除自定义音色「${voice.name}」`}
                      confirmLabel="确认删除"
                      disabled={deletingId === voice.id}
                      onConfirm={() => handleDelete(voice)}
                    />
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
