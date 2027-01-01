import React, { useRef, useState } from 'react';
import { AlertCircle, Loader2, Music2, Sparkles, Wand2 } from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { VoiceLibrarySelector } from '@/components/common/VoiceLibrarySelector';
import type { CatalogVoiceItem } from '@/lib/voiceCatalog';
import { MediaUploadField } from '@/pages/digital-human/MediaUploadField';
import { AiLyricsPanel } from './AiLyricsPanel';
import { ComposeAdvancedControls } from './ComposeAdvancedControls';
import {
  LYRIC_STRUCTURE_TAGS,
  MUSIC_PRESETS,
  STYLE_QUICK_TAGS,
  type MusicComposeForm,
} from './types';

const VOCAL_HINT_REGEX = /人声|女声|男声|唱腔|气声|vocal|singer|singing|choir/i;

interface ComposePanelProps {
  form: MusicComposeForm;
  voices: CatalogVoiceItem[];
  polishing: boolean;
  submitting: boolean;
  errorMsg: string;
  onChange: (patch: Partial<MusicComposeForm>) => void;
  onPolishStyle: () => void;
  onSubmit: (e: React.FormEvent) => void;
}

/** 左侧智能作曲工作台：标题、曲风整理预览、情绪标签、结构化歌词编辑器、音色选择与参数 */
export const ComposePanel: React.FC<ComposePanelProps> = ({
  form,
  voices,
  polishing,
  submitting,
  errorMsg,
  onChange,
  onPolishStyle,
  onSubmit,
}) => {
  const lyricsRef = useRef<HTMLTextAreaElement | null>(null);
  const [aiLyricsOpen, setAiLyricsOpen] = useState(false);
  const hasVocalStyleConflict = form.instrumental && VOCAL_HINT_REGEX.test(form.style);

  const appendStyleTag = (tag: string) => {
    const current = form.style.trim();
    if (current.toLowerCase().includes(tag.toLowerCase())) return;
    onChange({ style: current ? `${current}, ${tag}` : tag });
  };

  /** 在歌词编辑器当前光标位置精准插入结构标签 */
  const insertStructureTag = (tag: string) => {
    const el = lyricsRef.current;
    const raw = form.lyrics;
    if (!el) {
      const next = raw ? `${raw.trimEnd()}\n\n${tag}\n` : `${tag}\n`;
      onChange({ lyrics: next });
      return;
    }
    const start = el.selectionStart ?? raw.length;
    const end = el.selectionEnd ?? raw.length;
    const before = raw.slice(0, start);
    const after = raw.slice(end);
    const needLeadingNl = before.length > 0 && !before.endsWith('\n');
    const insertion = `${needLeadingNl ? '\n' : ''}${tag}\n`;
    const nextValue = `${before}${insertion}${after}`;
    onChange({ lyrics: nextValue });

    const caret = before.length + insertion.length;
    window.requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(caret, caret);
    });
  };

  return (
    <form onSubmit={onSubmit} className="studio-card space-y-4 rounded-2xl p-5">
      {/* 标题与快捷灵感样板 */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Music2 className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">YuE2-3B 智能作曲台</h2>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {MUSIC_PRESETS.map((preset) => (
            <button
              key={preset.id}
              type="button"
              onClick={() =>
                onChange({
                  title: preset.title,
                  style: preset.style,
                  lyrics: preset.lyrics,
                  instrumental: preset.instrumental,
                  durationSec: preset.durationSec,
                })
              }
              className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)] transition-colors hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
            >
              示例·{preset.label}
            </button>
          ))}
        </div>
      </div>

      {/* 歌曲标题 */}
      <div>
        <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">
          歌曲标题
        </label>
        <input
          type="text"
          value={form.title}
          onChange={(e) => onChange({ title: e.target.value })}
          placeholder="输入作品名称，例如：烟雨江南 / 破晓星火"
          maxLength={80}
          className="studio-input w-full rounded-xl px-3.5 py-2 text-sm"
        />
      </div>

      {/* 曲风/乐器/人声描述 + 整理曲风预览按钮 */}
      <div>
        <div className="mb-1.5 flex items-center justify-between gap-2">
          <label className="text-xs font-medium text-[var(--text-secondary)]">
            曲风、乐器编排与人声质感
          </label>
          <button
            type="button"
            disabled={polishing || !form.style.trim()}
            onClick={onPolishStyle}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)] transition-opacity hover:opacity-90 disabled:opacity-45"
          >
            {polishing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Wand2 className="h-3.5 w-3.5" />}
            <span>整理曲风预览</span>
            <PointsCostBadge pricingKey="music_polish" variant="pill" />
          </button>
        </div>
        <textarea
          rows={3}
          value={form.style}
          onChange={(e) => onChange({ style: e.target.value })}
          placeholder="描述风格、BPM、主奏乐器与人声（例如：Mandarin pop rock, passionate male vocal, 124 BPM, electric guitar...）"
          className="studio-input w-full resize-y rounded-xl px-3.5 py-2.5 text-xs leading-relaxed"
        />
        {hasVocalStyleConflict && (
          <div
            role="status"
            className="mt-2 flex items-start gap-1.5 rounded-lg border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2.5 py-1.5 text-[11px] leading-relaxed text-[var(--status-warn)]"
          >
            <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span>
              检测到当前曲风描述包含人声词，提交时将自动净化为纯器乐标签；您也可点击上方「整理曲风预览」刷新为纯净器乐标签
            </span>
          </div>
        )}
        <div className="mt-2 flex flex-wrap gap-1.5">
          {STYLE_QUICK_TAGS.map((tag) => (
            <button
              key={tag}
              type="button"
              onClick={() => appendStyleTag(tag)}
              className="rounded-full border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-0.5 text-[11px] text-[var(--text-secondary)] transition-colors hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
            >
              + {tag}
            </button>
          ))}
        </div>
      </div>

      {/* 结构化歌词编辑器 + 纯音乐开关 */}
      <div>
        <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
          <label className="text-xs font-medium text-[var(--text-secondary)]">
            结构化歌词（点击下方标签在光标处插入）
          </label>
          <div className="flex flex-wrap items-center gap-2.5">
            <button
              type="button"
              onClick={() => setAiLyricsOpen((v) => !v)}
              className={`inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] font-medium transition-colors ${
                aiLyricsOpen
                  ? 'border-[var(--accent)] bg-[var(--accent)] text-[var(--accent-fg)]'
                  : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] hover:opacity-90'
              }`}
            >
              <Sparkles className="h-3 w-3" />
              <span>AI 生成歌词</span>
            </button>
            <label className="inline-flex cursor-pointer items-center gap-2 text-xs text-[var(--text-secondary)]">
              <input
                type="checkbox"
                checked={form.instrumental}
                onChange={(e) => onChange({ instrumental: e.target.checked })}
                className="h-3.5 w-3.5 rounded accent-[var(--accent)]"
              />
              <span>纯音乐模式（无人声）</span>
            </label>
          </div>
        </div>

        {aiLyricsOpen && <AiLyricsPanel form={form} onChange={onChange} />}

        {form.instrumental && (
          <div className="mb-2 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-[11px] text-[var(--accent)]">
            已切换为纯音乐模式（无人声）：下方原歌词草稿将为您保留，提交作曲时自动采用纯器乐指令生成。
          </div>
        )}

        <div className="mb-2 flex flex-wrap gap-1.5">
          {LYRIC_STRUCTURE_TAGS.map((tag) => (
            <button
              key={tag}
              type="button"
              disabled={form.instrumental}
              onClick={() => insertStructureTag(tag)}
              className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 font-mono text-[11px] font-medium text-[var(--text-primary)] transition-colors hover:border-[var(--accent-border)] hover:bg-[var(--accent-soft)] hover:text-[var(--accent)] disabled:opacity-40"
            >
              {tag}
            </button>
          ))}
        </div>

        <textarea
          ref={lyricsRef}
          rows={7}
          disabled={form.instrumental}
          value={form.lyrics}
          onChange={(e) => onChange({ lyrics: e.target.value })}
          placeholder={
            form.instrumental
              ? '已开启纯音乐模式，YuE2 将直接依据上方曲风与器乐编排生成无人声伴奏'
              : '[Verse]\n输入主歌歌词...\n\n[Chorus]\n输入副歌高潮...'
          }
          className="studio-input w-full resize-y rounded-xl px-3.5 py-2.5 font-mono text-xs leading-relaxed disabled:opacity-55"
        />
      </div>

      {form.instrumental ? (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-muted)]">
          纯音乐模式（无人声）：已跳过演唱音色选择，将生成纯器乐编排。
        </div>
      ) : (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <VoiceLibrarySelector
            label="演唱音色（与数字人 / 素材库实时同步）"
            voices={voices}
            voiceMode={form.voiceSource}
            onVoiceModeChange={(m) => onChange({ voiceSource: m })}
            voiceId={form.voiceId}
            onVoiceIdChange={(id) => onChange({ voiceId: id })}
            allowAuto
            autoLabel="自动人声"
            autoHint="由 YuE2-3B 根据上方曲风与歌词自动生成演唱人声；选择具体音色将在成曲后自动保留伴奏并转换主唱歌声。"
            allowTemp
            tempSlot={
              <MediaUploadField
                label="临时参考人声（3–15s 清晰清唱或干声）"
                accept="audio/*"
                kind="audio"
                maxMb={20}
                value={form.tempAudio}
                onChange={(next) => onChange({ tempAudio: next })}
              />
            }
          />
        </div>
      )}

      <ComposeAdvancedControls form={form} onChange={onChange} />

      {errorMsg && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2 text-xs text-[var(--status-err)]">
          {errorMsg}
        </div>
      )}

      <button
        type="submit"
        disabled={submitting}
        className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-55"
      >
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>{submitting ? '正在提交 YuE2 异步编曲队列...' : '生成 AI 原创音乐'}</span>
        <PointsCostBadge pricingKey="music" variant="on-accent" />
      </button>
    </form>
  );
};
