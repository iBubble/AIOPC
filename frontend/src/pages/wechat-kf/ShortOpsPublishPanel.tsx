import React from 'react';
import { CalendarClock, Film, Rocket } from 'lucide-react';
import { AUDIO_MIX_OPTIONS } from './constants';
import type { AudioMixMode, OpsTemplate, SocialAccount } from './types';

interface ShortOpsPublishPanelProps {
  templates: OpsTemplate[];
  accounts: SocialAccount[];
  selectedTemplateId: string;
  audioMix: AudioMixMode;
  accountId: string;
  publishMode: 'now' | 'schedule';
  scheduleAt: string;
  rendering: boolean;
  publishing: boolean;
  onSelectTemplate: (code: string) => void;
  onAudioMixChange: (mode: AudioMixMode) => void;
  onAccountChange: (id: string) => void;
  onGoAccounts: () => void;
  onPublishModeChange: (mode: 'now' | 'schedule') => void;
  onScheduleAtChange: (val: string) => void;
  onRender: () => void;
  onPublish: () => void;
}

/** 制作与发布右侧栏：竖屏模板、音频混音策略与发布调度提交 */
export const ShortOpsPublishPanel: React.FC<ShortOpsPublishPanelProps> = ({
  templates, accounts, selectedTemplateId, audioMix, accountId, publishMode, scheduleAt,
  rendering, publishing, onSelectTemplate, onAudioMixChange, onAccountChange, onGoAccounts,
  onPublishModeChange, onScheduleAtChange, onRender, onPublish,
}) => (
  <div className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-5">
    <h3 className="text-sm font-semibold text-[var(--text-primary)]">2. 竖屏模板、混音与发布调度</h3>

    <div>
      <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">9:16 竖屏运营模板</label>
      <select
        value={selectedTemplateId}
        onChange={(e) => onSelectTemplate(e.target.value)}
        className="studio-input w-full rounded-xl px-3 py-2 text-xs"
      >
        {templates.map((tpl) => {
          const val = tpl.id || tpl.code || tpl.name;
          return (
            <option key={val} value={val}>
              {tpl.name} · {tpl.badge || tpl.category || '竖屏'} ({tpl.target_fps ?? 30}fps)
            </option>
          );
        })}
      </select>
    </div>

    <div>
      <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">音频混音策略</label>
      <div className="space-y-1.5">
        {AUDIO_MIX_OPTIONS.map((opt) => (
          <button
            key={opt.value}
            type="button"
            onClick={() => onAudioMixChange(opt.value)}
            className={`flex w-full items-center justify-between rounded-xl border px-3 py-2 text-left text-xs transition-colors ${
              audioMix === opt.value
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
            }`}
          >
            <span className="font-medium">{opt.label}</span>
            <span className="text-[11px] opacity-80">{opt.hint}</span>
          </button>
        ))}
      </div>
    </div>

    <div>
      <div className="mb-1.5 flex items-center justify-between">
        <label className="text-xs font-medium text-[var(--text-secondary)]">目标发布账号</label>
        <button type="button" onClick={onGoAccounts} className="text-[11px] font-medium text-[var(--accent)] hover:underline">
          管理 / 新建账号 →
        </button>
      </div>
      {accounts.length === 0 ? (
        <div className="flex items-center justify-between gap-2 rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2.5 text-xs text-[var(--text-muted)]">
          <span>暂无已绑定运营账号，请先新建真实账号</span>
          <button
            type="button"
            onClick={onGoAccounts}
            className="shrink-0 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent-fg)]"
          >
            新建账号
          </button>
        </div>
      ) : (
        <select
          value={accountId}
          onChange={(e) => onAccountChange(e.target.value)}
          className="studio-input w-full rounded-xl px-3 py-2 text-xs"
        >
          {accounts.map((acc) => (
            <option key={acc.id} value={acc.id}>
              [{acc.platform === 'douyin' ? '抖音' : '视频号'}] {acc.account_name}
            </option>
          ))}
        </select>
      )}
    </div>

    <div className="space-y-2">
      <div className="flex gap-2">
        {(['now', 'schedule'] as const).map((m) => (
          <button
            key={m}
            type="button"
            onClick={() => onPublishModeChange(m)}
            className={`flex-1 rounded-lg border py-1.5 text-xs font-medium ${
              publishMode === m
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
            }`}
          >
            {m === 'now' ? '立即发布' : '定时发布'}
          </button>
        ))}
      </div>
      {publishMode === 'schedule' && (
        <div className="flex items-center gap-2">
          <CalendarClock className="h-4 w-4 text-[var(--text-muted)]" />
          <input
            type="datetime-local"
            value={scheduleAt}
            onChange={(e) => onScheduleAtChange(e.target.value)}
            className="studio-input flex-1 rounded-lg px-2.5 py-1.5 text-xs"
          />
        </div>
      )}
    </div>

    <div className="flex gap-2 pt-1">
      <button
        type="button"
        disabled={rendering}
        onClick={onRender}
        className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] disabled:opacity-50"
      >
        <Film className="h-3.5 w-3.5" />
        <span>{rendering ? '合成中...' : '合成 9:16 成片'}</span>
      </button>
      <button
        type="button"
        disabled={publishing || rendering || accounts.length === 0}
        onClick={onPublish}
        className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-3 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        <Rocket className="h-3.5 w-3.5" />
        <span>{publishing ? '提交中...' : rendering ? '等待成片...' : '提交发布任务'}</span>
      </button>
    </div>
  </div>
);
