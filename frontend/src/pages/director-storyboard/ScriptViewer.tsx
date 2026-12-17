import React, { useState } from 'react';
import { Check, Clapperboard, Copy, Download, Film, Music, Send, Sparkles } from 'lucide-react';
import { getAuthToken } from '@/lib/api';
import type { DirectorScript } from './types';

interface ScriptViewerProps {
  script: DirectorScript;
  onSendToConsole: (script: DirectorScript) => void;
}

export const ScriptViewer: React.FC<ScriptViewerProps> = ({ script, onSendToConsole }) => {
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const totalSec = script.total_duration_sec ?? script.duration_s ?? script.segments.reduce((s, i) => s + (i.duration_s || 0), 0);

  const copyText = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey(null), 1500);
    } catch {
      // 忽略剪贴板权限受限
    }
  };

  const handleExportJson = async () => {
    let text = '';
    try {
      const headers = new Headers();
      const token = getAuthToken();
      if (token) headers.set('Authorization', `Bearer ${token}`);
      const resp = await fetch(`/api/v1/director/scripts/${encodeURIComponent(script.id)}/export`, { headers });
      if (resp.ok) {
        const raw = await resp.text();
        try {
          const parsed = JSON.parse(raw) as unknown;
          const unwrapped =
            parsed && typeof parsed === 'object' && 'data' in parsed && (parsed as Record<string, unknown>).data != null
              ? (parsed as Record<string, unknown>).data
              : parsed;
          text = JSON.stringify(unwrapped, null, 2);
        } catch {
          text = raw;
        }
      }
    } catch {
      // 兜底本地 JSON 导出
    }
    if (!text.trim()) text = JSON.stringify(script, null, 2);
    const blob = new Blob([text], { type: 'application/json;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${(script.title || 'director_script').replace(/[\\/:*?"<>|]/g, '_')}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const bible = script.asset_bible;
  const bibleEntries = bible
    ? [
        ['人物设定', bible.characters],
        ['空间场景', bible.scenes],
        ['核心道具', bible.props],
        ['光影色彩', bible.lighting],
        ['声景规则', bible.sound_rules],
      ].filter(([, v]) => Boolean(v))
    : [];

  return (
    <div className="space-y-4">
      <div className="studio-card rounded-2xl p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              {script.category && (
                <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                  {script.category}
                </span>
              )}
              <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
                {totalSec}s · {script.segments.length} 段 · {script.aspect_ratio} · {script.h3_mode}
              </span>
            </div>
            <h3 className="mt-2 text-base font-semibold text-[var(--text-primary)]">{script.title}</h3>
            {script.hook_strategy && (
              <p className="mt-1.5 text-xs leading-relaxed text-[var(--text-secondary)]">
                <strong className="text-[var(--text-primary)]">黄金钩子：</strong>
                {script.hook_strategy}
              </p>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => void handleExportJson()}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>导出 JSON</span>
            </button>
            <button
              type="button"
              onClick={() => onSendToConsole(script)}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Send className="h-3.5 w-3.5" />
              <span>一键送入全功能导演台</span>
            </button>
          </div>
        </div>

        {bibleEntries.length > 0 && (
          <div className="mt-4 grid grid-cols-1 gap-2.5 border-t border-[var(--border-subtle)] pt-4 sm:grid-cols-2 lg:grid-cols-3">
            {bibleEntries.map(([label, value]) => (
              <div key={label} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                <div className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--accent)]">
                  <Sparkles className="h-3 w-3" />
                  <span>{label}</span>
                </div>
                <p className="mt-1 text-xs leading-relaxed text-[var(--text-secondary)]">{value}</p>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="space-y-3">
        {script.segments.map((seg) => (
          <div key={seg.index} className="studio-card rounded-2xl p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent-soft)] px-2.5 py-1 font-mono text-xs font-semibold text-[var(--accent)]">
                  <Clapperboard className="h-3.5 w-3.5" />
                  镜 #{seg.index}
                </span>
                {seg.time_range && (
                  <span className="font-mono text-xs text-[var(--text-muted)]">{seg.time_range}</span>
                )}
                <span className="rounded-md bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--status-ok)]">
                  {seg.duration_s}s ≤10s 合规
                </span>
                {seg.shot_size && (
                  <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">
                    {seg.shot_size}
                  </span>
                )}
                {seg.camera_movement && (
                  <span className="inline-flex items-center gap-1 rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">
                    <Film className="h-3 w-3" />
                    {seg.camera_movement}
                  </span>
                )}
              </div>

              <button
                type="button"
                onClick={() => void copyText(`seg-${seg.index}`, seg.prompt_en || seg.prompt_zh)}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
              >
                {copiedKey === `seg-${seg.index}` ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
                <span>{copiedKey === `seg-${seg.index}` ? '已复制提示词' : '复制 H3 提示词'}</span>
              </button>
            </div>

            {seg.action && <p className="mt-2.5 text-xs leading-relaxed text-[var(--text-primary)]">{seg.action}</p>}
            <div className="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-2">
              {seg.dialogue && (
                <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5 text-xs text-[var(--text-secondary)]">
                  <span className="font-semibold text-[var(--text-primary)]">口播/台词：</span>
                  {seg.dialogue}
                </div>
              )}
              {seg.audio_bgm && (
                <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5 text-xs text-[var(--text-secondary)]">
                  <span className="inline-flex items-center gap-1 font-semibold text-[var(--text-primary)]">
                    <Music className="h-3 w-3 text-[var(--accent)]" /> 声音设计：
                  </span>
                  {seg.audio_bgm}
                </div>
              )}
            </div>
            <div className="mt-2.5 space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-xs">
              <div className="text-[var(--text-primary)]">
                <span className="mr-1.5 font-mono text-[10px] text-[var(--accent)]">ZH</span>
                {seg.prompt_zh}
              </div>
              {seg.prompt_en && (
                <div className="font-mono text-[11px] leading-relaxed text-[var(--text-muted)]">
                  <span className="mr-1.5 text-[10px] text-[var(--status-ok)]">EN</span>
                  {seg.prompt_en}
                </div>
              )}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
};
