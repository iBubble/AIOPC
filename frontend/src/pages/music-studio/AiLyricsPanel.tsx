import React, { useState } from 'react';
import { Check, Loader2, Sparkles, Wand2 } from 'lucide-react';
import { api } from '@/lib/api';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import type { MusicComposeForm } from './types';

interface AiLyricsPanelProps {
  form: MusicComposeForm;
  onChange: (patch: Partial<MusicComposeForm>) => void;
}

const LANGUAGES = [
  { id: 'zh', label: '中文' },
  { id: 'en', label: '英文' },
  { id: 'bilingual', label: '中英双语' },
  { id: 'yue', label: '粤语' },
] as const;

interface GenerateLyricsResp {
  title?: string;
  lyrics?: string;
  suggested_style?: string;
  language?: string;
  duration_sec?: number;
}

/** 09 音乐工坊：AI 一键生成/润色结构化歌词面板（对接 POST /api/v1/music/generate-lyrics） */
export const AiLyricsPanel: React.FC<AiLyricsPanelProps> = ({ form, onChange }) => {
  const [theme, setTheme] = useState('');
  const [language, setLanguage] = useState<'zh' | 'en' | 'bilingual' | 'yue'>('zh');
  const [mode, setMode] = useState<'generate' | 'rewrite'>('generate');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [suggestedStyle, setSuggestedStyle] = useState('');

  const handleGenerate = async () => {
    if (loading) return;
    setLoading(true);
    setError('');
    setSuggestedStyle('');
    if (form.instrumental) {
      onChange({ instrumental: false });
    }
    try {
      const res = await api.post<GenerateLyricsResp>('/api/v1/music/generate-lyrics', {
        title: form.title.trim(),
        style: form.style.trim(),
        theme: theme.trim(),
        language,
        duration_sec: form.durationSec,
        existing_lyrics: mode === 'rewrite' ? form.lyrics.trim() : '',
        mode,
      });
      const nextLyrics = (res?.lyrics ?? '').trim();
      if (!nextLyrics) throw new Error('模型未返回有效歌词，请重试或补充主题描述');

      const patch: Partial<MusicComposeForm> = {
        lyrics: nextLyrics,
        instrumental: false,
      };
      if (!form.title.trim() && res?.title?.trim()) {
        patch.title = res.title.trim();
      }
      const aiStyle = (res?.suggested_style ?? '').trim();
      if (!form.style.trim() && aiStyle) {
        patch.style = aiStyle;
      } else if (aiStyle && aiStyle !== form.style.trim()) {
        setSuggestedStyle(aiStyle);
      }
      onChange(patch);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'AI 生成歌词失败，请稍后重试');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="mb-2.5 space-y-2.5 rounded-xl border border-[var(--accent-border)] bg-[var(--bg-elevated)] p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-[11px] font-medium text-[var(--text-secondary)]">语种：</span>
          {LANGUAGES.map((lang) => (
            <button
              key={lang.id}
              type="button"
              onClick={() => setLanguage(lang.id)}
              className={`rounded-md border px-2 py-0.5 text-[11px] font-medium transition-colors ${
                language === lang.id
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {lang.label}
            </button>
          ))}
        </div>

        <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-[11px]">
          <button
            type="button"
            onClick={() => setMode('generate')}
            className={`rounded-md px-2 py-0.5 font-medium ${
              mode === 'generate' ? 'bg-[var(--bg-surface)] text-[var(--text-primary)]' : 'text-[var(--text-muted)]'
            }`}
          >
            从零生成
          </button>
          <button
            type="button"
            onClick={() => setMode('rewrite')}
            className={`rounded-md px-2 py-0.5 font-medium ${
              mode === 'rewrite' ? 'bg-[var(--bg-surface)] text-[var(--text-primary)]' : 'text-[var(--text-muted)]'
            }`}
          >
            润色扩写当前歌词
          </button>
        </div>
      </div>

      <div className="flex flex-col gap-2 sm:flex-row">
        <input
          type="text"
          value={theme}
          onChange={(e) => setTheme(e.target.value)}
          placeholder="可选：输入一句话主题/情绪/画面（留空自动结合标题、曲风与时长生成）"
          className="studio-input min-w-0 flex-1 rounded-lg px-3 py-1.5 text-xs"
        />
        <button
          type="button"
          disabled={loading}
          onClick={() => void handleGenerate()}
          className="inline-flex shrink-0 items-center justify-center gap-1.5 rounded-lg bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
        >
          {loading ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
          <span>{loading ? 'AI 写词中...' : '立即生成歌词'}</span>
          <PointsCostBadge pricingKey="music_lyrics" variant="on-accent" />
        </button>
      </div>

      {suggestedStyle && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px]">
          <span className="min-w-0 flex-1 truncate text-[var(--text-secondary)]">
            <Wand2 className="mr-1 inline h-3 w-3 text-[var(--accent)]" />
            AI 建议曲风：{suggestedStyle}
          </span>
          <button
            type="button"
            onClick={() => {
              onChange({ style: suggestedStyle });
              setSuggestedStyle('');
            }}
            className="inline-flex shrink-0 items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)] hover:opacity-90"
          >
            <Check className="h-3 w-3" /> 采纳 AI 建议曲风
          </button>
        </div>
      )}

      {error && (
        <div className="rounded-lg border border-[var(--status-err)] bg-[var(--status-err-soft)] px-2.5 py-1.5 text-[11px] text-[var(--status-err)]">
          {error}
        </div>
      )}
    </div>
  );
};
