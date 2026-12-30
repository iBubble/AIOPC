import React from 'react';
import { CalendarClock, CheckCircle2, Film, QrCode, Rocket, ShieldAlert, Sparkles } from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { AUDIO_MIX_OPTIONS } from './constants';
import { getDouyinAuthState } from './ShortOpsAccountsSubTab';
import type { AudioMixMode, OpsTemplate, SocialAccount } from './types';

interface ShortOpsPublishPanelProps {
  templates: OpsTemplate[];
  accounts: SocialAccount[];
  selectedTemplateId: string;
  audioMix: AudioMixMode;
  accountId: string;
  publishMode: 'now' | 'schedule';
  scheduleAt: string;
  renderedAssetId: string;
  sourceAssetId: string;
  recentRenderAsset?: { assetId: string; title: string } | null;
  rendering: boolean;
  publishing: boolean;
  onSelectTemplate: (code: string) => void;
  onAudioMixChange: (mode: AudioMixMode) => void;
  onAccountChange: (id: string) => void;
  onGoAccounts: () => void;
  onPublishModeChange: (mode: 'now' | 'schedule') => void;
  onScheduleAtChange: (val: string) => void;
  onUseRecentRender?: () => void;
  onAuthorizeDouyinPublish?: (acc: SocialAccount) => void;
  onRender: () => void;
  onPublish: () => void;
}

/** 制作与发布右侧栏：待发布成片快捷选用、竖屏模板、混音策略、两阶段发布授权与调度提交 */
export const ShortOpsPublishPanel: React.FC<ShortOpsPublishPanelProps> = ({
  templates, accounts, selectedTemplateId, audioMix, accountId, publishMode, scheduleAt,
  renderedAssetId, sourceAssetId, recentRenderAsset, rendering, publishing,
  onSelectTemplate, onAudioMixChange, onAccountChange, onGoAccounts,
  onPublishModeChange, onScheduleAtChange, onUseRecentRender, onAuthorizeDouyinPublish,
  onRender, onPublish,
}) => {
  const activeAccount = accounts.find((a) => a.id === accountId) ?? accounts[0];
  const isDouyin = activeAccount?.platform === 'douyin';
  const douyinAuth = activeAccount && isDouyin ? getDouyinAuthState(activeAccount) : null;
  const previewAssetId = renderedAssetId || sourceAssetId;

  return (
    <div className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-5">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-[var(--text-primary)]">2. 模板、混音与矩阵发布</h3>
        {recentRenderAsset && onUseRecentRender && (
          <button
            type="button"
            onClick={onUseRecentRender}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]"
          >
            <Sparkles className="h-3 w-3" />
            <span>使用最近完成的模板成片</span>
          </button>
        )}
      </div>

      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
        <div className="mb-1.5 flex items-center justify-between text-[11px]">
          <span className="font-semibold text-[var(--text-primary)]">待发布成片核对</span>
          <span className="font-mono text-[var(--text-muted)]">
            {renderedAssetId ? '已选模板成片' : sourceAssetId ? '当前为主素材（未套模板）' : '未选成片'}
          </span>
        </div>
        {previewAssetId ? (
          <video
            src={`/api/v1/assets/${encodeURIComponent(previewAssetId)}/download?inline=1`}
            controls
            playsInline
            preload="metadata"
            className="max-h-40 w-full rounded-lg bg-[var(--bg-input)] object-contain"
          />
        ) : (
          <p className="text-[11px] text-[var(--text-muted)]">
            {recentRenderAsset ? `可点击右上角「使用最近完成的模板成片」（${recentRenderAsset.title}），或先在左侧选择主素材合成。` : '请先在左侧选择主素材并合成 9:16 模板成片。'}
          </p>
        )}
      </div>

      <div>
        <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">9:16 竖屏运营模板</label>
        <select value={selectedTemplateId} onChange={(e) => onSelectTemplate(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
          {templates.map((tpl) => {
            const val = tpl.id || tpl.code || tpl.name;
            return <option key={val} value={val}>{tpl.name} · {tpl.badge || tpl.category || '竖屏'} ({tpl.target_fps ?? 30}fps)</option>;
          })}
        </select>
      </div>

      <div className="space-y-1.5">
        <label className="block text-xs font-medium text-[var(--text-secondary)]">音频混音策略</label>
        {AUDIO_MIX_OPTIONS.map((opt) => (
          <button key={opt.value} type="button" onClick={() => onAudioMixChange(opt.value)} className={`flex w-full items-center justify-between rounded-xl border px-3 py-2 text-left text-xs transition-colors ${audioMix === opt.value ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
            <span className="font-medium">{opt.label}</span><span className="text-[11px] opacity-80">{opt.hint}</span>
          </button>
        ))}
      </div>

      <div>
        <div className="mb-1.5 flex items-center justify-between">
          <label className="text-xs font-medium text-[var(--text-secondary)]">目标发布账号</label>
          <button type="button" onClick={onGoAccounts} className="text-[11px] font-medium text-[var(--accent)] hover:underline">管理 / 扫码授权 →</button>
        </div>
        {accounts.length === 0 ? (
          <button type="button" onClick={onGoAccounts} className="w-full rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2.5 text-xs text-[var(--accent)]">暂无绑定账号，前往「账号矩阵」接入 →</button>
        ) : (
          <select value={accountId} onChange={(e) => onAccountChange(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
            {accounts.map((acc) => <option key={acc.id} value={acc.id}>[{acc.platform === 'douyin' ? '抖音' : '视频号'}] {acc.account_name}</option>)}
          </select>
        )}
      </div>

      {activeAccount && isDouyin && douyinAuth && (
        <div className={`flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3 py-2 text-[11px] ${douyinAuth.hasPublishCap ? 'border-[var(--border-subtle)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
          <span className="inline-flex items-center gap-1">
            {douyinAuth.hasPublishCap ? <CheckCircle2 className="h-3.5 w-3.5" /> : <ShieldAlert className="h-3.5 w-3.5" />}
            {douyinAuth.isExpired ? '抖音授权已失效，需重新扫码授权' : douyinAuth.hasPublishCap ? '抖音发布能力已就绪（video.create.bind）' : '已身份登录，待授权本次发布能力'}
          </span>
          {!douyinAuth.hasPublishCap && onAuthorizeDouyinPublish && (
            <button type="button" onClick={() => onAuthorizeDouyinPublish(activeAccount)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[10px] font-semibold text-[var(--accent-fg)]">
              <QrCode className="h-3 w-3" /><span>{douyinAuth.isExpired ? '重新扫码授权' : '授权本次发布能力'}</span>
            </button>
          )}
        </div>
      )}

      <div className="space-y-2">
        <div className="flex gap-2">
          {(['now', 'schedule'] as const).map((m) => (
            <button key={m} type="button" onClick={() => onPublishModeChange(m)} className={`flex-1 rounded-lg border py-1.5 text-xs font-medium ${publishMode === m ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
              {m === 'now' ? '立即发布' : '定时发布'}
            </button>
          ))}
        </div>
        {publishMode === 'schedule' && (
          <div className="flex items-center gap-2"><CalendarClock className="h-4 w-4 text-[var(--text-muted)]" /><input type="datetime-local" value={scheduleAt} onChange={(e) => onScheduleAtChange(e.target.value)} className="studio-input flex-1 rounded-lg px-2.5 py-1.5 text-xs" /></div>
        )}
      </div>

      <div className="flex gap-2 pt-1">
        <button type="button" disabled={rendering} onClick={onRender} className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] disabled:opacity-50">
          <Film className="h-3.5 w-3.5" /><span>{rendering ? '合成中...' : '生成全新视频'}</span><PointsCostBadge pricingKey="short_ops_render" variant="pill" />
        </button>
        <button type="button" disabled={publishing || rendering || accounts.length === 0} onClick={onPublish} className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-3 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
          <Rocket className="h-3.5 w-3.5" /><span>{publishing ? '提交中...' : publishMode === 'schedule' ? '创建定时发布' : '发布到所选账号'}</span>
        </button>
      </div>
    </div>
  );
};
