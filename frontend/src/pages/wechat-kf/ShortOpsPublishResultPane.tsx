import React, { useState } from 'react';
import { CalendarClock, Download, Film, Play, RefreshCw, Send, Trash2 } from 'lucide-react';
import { api, getAuthToken } from '@/lib/api';
import { AUDIO_MIX_OPTIONS } from './constants';
import { formatShortTime } from './utils';
import type { NoticeState, PublishTask, PublishTaskStatus } from './types';

interface ShortOpsPublishResultPaneProps {
  tasks: PublishTask[];
  loading: boolean;
  onRefresh: () => void;
  onTaskDeleted: (id: string) => void;
  onNotice: (n: NoticeState) => void;
}

const STATUS_META: Record<PublishTaskStatus | string, { label: string; cls: string }> = {
  queued: { label: '排队中', cls: 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]' },
  rendering: { label: '处理中', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  scheduled: { label: '已定时', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  publishing: { label: '平台审核中', cls: 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' },
  submitted_for_review: { label: '平台审核中', cls: 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' },
  published: { label: '已发布', cls: 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' },
  manual_export: { label: '需人工处理', cls: 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' },
  ready_to_publish: { label: '发布包就绪 · 待人工发布', cls: 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' },
  failed: { label: '发布失败', cls: 'bg-[var(--status-err-soft)] text-[var(--status-err)]' },
};

function resolvePackageUrl(task: PublishTask): string {
  const direct = task.package_download_url || (task.meta?.package_download_url as string) || '';
  if (direct.trim()) return direct.trim();
  const assetId = task.package_asset_id || (task.meta?.package_asset_id as string) || '';
  return assetId.trim() ? `/api/v1/assets/${encodeURIComponent(assetId.trim())}/download` : '';
}

function resolveVideoUrls(task: PublishTask): { previewUrl: string; downloadUrl: string } {
  const meta = task.meta ?? {};
  const assetId = (
    task.rendered_asset_id || task.video_asset_id || (meta.rendered_asset_id as string) ||
    (meta.output_asset_id as string) || task.source_asset_id || ''
  ).trim();
  if (assetId) {
    const base = `/api/v1/assets/${encodeURIComponent(assetId)}/download`;
    return { previewUrl: `${base}?inline=1`, downloadUrl: base };
  }
  const url = (task.video_url || (meta.video_url as string) || '').trim();
  return { previewUrl: url, downloadUrl: url };
}

function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url; a.download = filename; a.click();
  URL.revokeObjectURL(url);
}

/** 任务中心右栏：账号矩阵发布结果（区分已定时 / 平台审核中 / 已发布 / 需人工处理与失败原因） */
export const ShortOpsPublishResultPane: React.FC<ShortOpsPublishResultPaneProps> = ({
  tasks, loading, onRefresh, onTaskDeleted, onNotice,
}) => {
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [previewId, setPreviewId] = useState<string | null>(null);

  const downloadAuthed = async (url: string, filename: string) => {
    const token = getAuthToken();
    const resp = await fetch(url, { credentials: 'same-origin', headers: token ? { Authorization: `Bearer ${token}` } : {} });
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    saveBlob(await resp.blob(), filename);
  };

  const handleExportPack = async (task: PublishTask) => {
    const pkgUrl = resolvePackageUrl(task);
    if (pkgUrl) {
      try {
        await downloadAuthed(pkgUrl, `${task.platform}_${task.id}.zip`);
        onNotice({ tone: 'ok', text: `已下载发布包 ZIP：${task.platform}_${task.id}.zip` });
        return;
      } catch { /* 回退清单 JSON */ }
    }
    const manifest = {
      export_type: 'wechat_channels_manual_publish_package',
      task_id: task.id, account: task.account_name || task.account_id || '视频号人工档案',
      title: task.title, hashtags: task.tags.map((t) => `#${t}`).join(' '),
      rendered_asset_id: task.rendered_asset_id || task.source_asset_id || '',
    };
    saveBlob(new Blob([JSON.stringify(manifest, null, 2)], { type: 'application/json;charset=utf-8' }), `channels-pack-${task.id}.json`);
    onNotice({ tone: 'ok', text: `已导出人工发布清单：channels-pack-${task.id}.json` });
  };

  return (
    <section className="studio-card flex flex-col overflow-hidden rounded-2xl xl:h-full">
      <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
        <div className="flex items-center gap-2">
          <Send className="h-4 w-4 text-[var(--accent)]" />
          <div>
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">账号矩阵发布结果</h3>
            <p className="text-[11px] text-[var(--text-muted)]">共 {tasks.length} 条 · 逐账号核对已定时 / 平台审核中 / 已发布 / 人工处理</p>
          </div>
        </div>
        <button type="button" disabled={loading} onClick={onRefresh} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50">
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /><span>刷新</span>
        </button>
      </div>

      {tasks.length === 0 ? (
        <div className="flex flex-1 items-center justify-center p-10 text-center text-xs text-[var(--text-muted)]">暂无矩阵发布记录，请在「制作与发布」选择成片并提交账号。</div>
      ) : (
        <div className="min-h-0 flex-1 divide-y divide-[var(--border-subtle)] overflow-y-auto overscroll-y-contain">
          {tasks.map((task) => {
            const st = STATUS_META[task.status] ?? STATUS_META.queued;
            const isChannels = task.platform === 'wechat_channels';
            const deliveries = task.deliveries || task.results || task.targets || [];
            const mixLabel = AUDIO_MIX_OPTIONS.find((o) => o.value === task.audio_mix_mode)?.label ?? task.audio_mix_mode;
            const { previewUrl, downloadUrl } = resolveVideoUrls(task);

            return (
              <div key={task.id} className="space-y-2.5 px-5 py-4">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--text-primary)]">
                        {isChannels ? '视频号' : '抖音'} {task.account_name ? `· ${task.account_name}` : ''}
                      </span>
                      <span className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${st.cls}`}>{st.label}</span>
                      <h4 className="truncate text-xs font-semibold text-[var(--text-primary)]">{task.title}</h4>
                    </div>
                    <div className="flex flex-wrap items-center gap-2.5 text-[10px] text-[var(--text-muted)]">
                      <span>模板：{task.template_id}</span><span>混音：{mixLabel}</span>
                      <span className="inline-flex items-center gap-0.5 font-mono"><CalendarClock className="h-3 w-3" />{task.schedule_at ? formatShortTime(task.schedule_at) : '即时'}</span>
                      {task.remote_item_id && <span className="font-mono text-[var(--status-ok)]">作品ID: {task.remote_item_id}</span>}
                    </div>
                    {task.error_message && <p className="text-[11px] text-[var(--status-err)]">失败原因：{task.error_message}</p>}
                    {deliveries.length > 0 && (
                      <ul className="mt-1 space-y-1 rounded-lg bg-[var(--bg-elevated)] p-2 text-[11px]">
                        {deliveries.map((d, idx) => {
                          const dSt = STATUS_META[d.status || ''] ?? { label: d.status || '处理中', cls: 'bg-[var(--bg-surface)] text-[var(--text-secondary)]' };
                          return (
                            <li key={d.account_id || d.accountId || idx} className="flex flex-wrap items-center justify-between gap-2">
                              <span className="font-medium text-[var(--text-primary)]">{d.account_name || d.accountName || d.platform || `账号 #${idx + 1}`}</span>
                              <span className={`rounded-full px-2 py-0.5 text-[10px] ${dSt.cls}`}>{dSt.label}</span>
                              {(d.error || d.error_message) && <span className="w-full text-[10px] text-[var(--status-err)]">{d.error || d.error_message}</span>}
                            </li>
                          );
                        })}
                      </ul>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    {previewUrl && (
                      <>
                        <button type="button" onClick={() => setPreviewId(previewId === task.id ? null : task.id)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                          <Play className="h-3 w-3" /><span>{previewId === task.id ? '收起' : '成片'}</span>
                        </button>
                        <button type="button" onClick={() => void downloadAuthed(downloadUrl, `${task.title || task.id}.mp4`).catch(() => window.open(downloadUrl, '_blank'))} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--text-primary)]">
                          <Film className="h-3 w-3 text-[var(--accent)]" /><span>MP4</span>
                        </button>
                      </>
                    )}
                    {(isChannels || Boolean(resolvePackageUrl(task))) && (
                      <button type="button" onClick={() => void handleExportPack(task)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-1 text-[11px] font-medium text-[var(--accent)]">
                        <Download className="h-3 w-3" /><span>{resolvePackageUrl(task) ? '发布包 ZIP' : '导出发布包'}</span>
                      </button>
                    )}
                    {confirmId === task.id ? (
                      <span className="inline-flex items-center gap-1">
                        <button type="button" disabled={busyId === task.id} onClick={() => { setBusyId(task.id); void api.delete(`/api/v1/ops/publish-tasks/${encodeURIComponent(task.id)}`).then(() => { onTaskDeleted(task.id); onNotice({ tone: 'ok', text: '已删除发布任务' }); }).finally(() => { setBusyId(null); setConfirmId(null); }); }} className="rounded bg-[var(--status-err)] px-2 py-0.5 text-[10px] text-[var(--accent-fg)]">确认</button>
                        <button type="button" onClick={() => setConfirmId(null)} className="rounded border border-[var(--border-subtle)] px-1.5 py-0.5 text-[10px] text-[var(--text-secondary)]">取消</button>
                      </span>
                    ) : (
                      <button type="button" onClick={() => setConfirmId(task.id)} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1 text-[var(--text-muted)] hover:text-[var(--status-err)]" aria-label="删除发布任务"><Trash2 className="h-3.5 w-3.5" /></button>
                    )}
                  </div>
                </div>
                {previewUrl && previewId === task.id && (
                  <video src={previewUrl} controls playsInline preload="metadata" className="max-h-64 w-full rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] object-contain" />
                )}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
};
