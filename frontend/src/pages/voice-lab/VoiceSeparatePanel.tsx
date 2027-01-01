import React, { useEffect, useRef, useState } from 'react';
import { Loader2, Scissors, Upload } from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { AudioMiniPlayer } from './AudioMiniPlayer';
import { extractAudioUrlFromJson, postAudioEndpoint } from './audioApi';
import { VoiceHistoryList } from './VoiceHistoryList';

interface SeparateTracks {
  vocalsUrl: string;
  accompanimentUrl: string;
  vocalsIsBlob?: boolean;
}

function resolveSeparateTracks(raw: Record<string, unknown>, fallbackUrl: string): SeparateTracks {
  const vocalAsset = typeof raw.vocals_asset_id === 'string' ? raw.vocals_asset_id : '';
  const bgmAsset = typeof raw.accompaniment_asset_id === 'string'
    ? raw.accompaniment_asset_id
    : typeof raw.instrumental_asset_id === 'string'
      ? raw.instrumental_asset_id
      : '';

  const vocalsUrl =
    (typeof raw.vocals_url === 'string' && raw.vocals_url) ||
    (typeof raw.vocal_url === 'string' && raw.vocal_url) ||
    (vocalAsset ? `/api/v1/assets/${encodeURIComponent(vocalAsset)}/download` : '') ||
    extractAudioUrlFromJson(raw) ||
    fallbackUrl;

  const accompanimentUrl =
    (typeof raw.accompaniment_url === 'string' && raw.accompaniment_url) ||
    (typeof raw.instrumental_url === 'string' && raw.instrumental_url) ||
    (typeof raw.bgm_url === 'string' && raw.bgm_url) ||
    (bgmAsset ? `/api/v1/assets/${encodeURIComponent(bgmAsset)}/download` : '');

  return { vocalsUrl, accompanimentUrl };
}

/** 工具 ③：人声与伴奏分离（调用 POST /api/v1/voices/separate，双轨独立试听与下载） */
export const VoiceSeparatePanel: React.FC = () => {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [sourceFile, setSourceFile] = useState<File | null>(null);
  const [running, setRunning] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [tracks, setTracks] = useState<SeparateTracks | null>(null);
  const [historyRefresh, setHistoryRefresh] = useState(0);

  useEffect(() => {
    return () => {
      if (tracks?.vocalsIsBlob && tracks.vocalsUrl) URL.revokeObjectURL(tracks.vocalsUrl);
    };
  }, [tracks]);

  const handleSeparate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!sourceFile) {
      setErrorMsg('请先上传需要分离的音频文件');
      return;
    }
    setRunning(true);
    setErrorMsg('');
    try {
      const form = new FormData();
      form.append('song', sourceFile, sourceFile.name);
      const res = await postAudioEndpoint('/api/v1/voices/separate', form);
      const parsed: SeparateTracks = res.raw
        ? { ...resolveSeparateTracks(res.raw, res.url), vocalsIsBlob: false }
        : { vocalsUrl: res.url, accompanimentUrl: '', vocalsIsBlob: res.isBlobUrl };
      if (!parsed.vocalsUrl && !parsed.accompanimentUrl) {
        throw new Error('分轨处理完成，但未返回人声或伴奏地址');
      }
      setTracks(parsed);
      setSourceFile(null);
      if (fileRef.current) fileRef.current.value = '';
      setHistoryRefresh((n) => n + 1);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '人声与伴奏分离失败');
    } finally {
      setRunning(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleSeparate(e)} className="studio-card space-y-4 rounded-2xl p-5">
      <div>
        <h3 className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
          <Scissors className="h-4 w-4 text-[var(--accent)]" />
          <span>人声与伴奏分离（Stem Separation）</span>
        </h3>
        <p className="mt-1 text-xs text-[var(--text-secondary)]">
          一键拆分歌曲或视频原声中的纯人声（Vocals）与纯伴奏（Accompaniment），分轨试听与导出 WAV/MP3。
        </p>
      </div>

      <input
        ref={fileRef}
        type="file"
        accept=".mp3,.wav,.m4a,.flac,audio/*"
        className="hidden"
        onChange={(e) => {
          setSourceFile(e.target.files?.[0] ?? null);
          setErrorMsg('');
        }}
      />
      <button
        type="button"
        onClick={() => fileRef.current?.click()}
        className="flex w-full flex-col items-center justify-center gap-1.5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-4 py-6 text-center text-xs hover:border-[var(--accent)]"
      >
        <Upload className="h-5 w-5 text-[var(--accent)]" />
        <span className="font-medium text-[var(--text-primary)]">
          {sourceFile ? sourceFile.name : '点击上传混合音轨（MP3 / WAV / M4A / FLAC）'}
        </span>
        <span className="text-[11px] text-[var(--text-muted)]">
          {sourceFile
            ? `${(sourceFile.size / 1024 / 1024).toFixed(2)} MB · 分离出的纯人声可直接用于声音克隆`
            : '适用于干声提取、伴奏翻唱与播客去背景音乐'}
        </span>
      </button>

      {errorMsg && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
          {errorMsg}
        </div>
      )}

      <button
        type="submit"
        disabled={running || !sourceFile}
        className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        {running ? <Loader2 className="h-4 w-4 animate-spin" /> : <Scissors className="h-4 w-4" />}
        <span>{running ? '正在分离人声与伴奏音轨...' : '开始人声与伴奏分离'}</span>
        <PointsCostBadge pricingKey="voice_separate" variant="on-accent" />
      </button>

      {tracks && (
        <div className="space-y-2.5 pt-1">
          {tracks.vocalsUrl && (
            <AudioMiniPlayer src={tracks.vocalsUrl} label="分轨 1 · 纯人声（Vocals）" downloadName="vocals.wav" />
          )}
          {tracks.accompanimentUrl ? (
            <AudioMiniPlayer
              src={tracks.accompanimentUrl}
              label="分轨 2 · 纯伴奏（Accompaniment）"
              downloadName="accompaniment.wav"
            />
          ) : (
            <p className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[11px] text-[var(--text-muted)]">
              当前引擎已返回纯人声干声轨道；如需伴奏轨，请确认服务端已开启双轨分离输出。
            </p>
          )}
        </div>
      )}

      <VoiceHistoryList mode="separate" title="近期分离人声成品" refreshKey={historyRefresh} />
    </form>
  );
};
