import React, { useState } from 'react';
import { CalendarClock, Download, Film, Play, RefreshCw, Trash2 } from 'lucide-react';
import { api, getAuthToken } from '@/lib/api';
import { AUDIO_MIX_OPTIONS } from './constants';
import { formatShortTime } from './utils';
import type { NoticeState, PublishTask, PublishTaskStatus } from './types';

interface ShortOpsTasksSubTabProps {
  tasks: PublishTask[];
  loading: boolean;
  onRefresh: () => void;
  onTaskDeleted: (id: string) => void;
  onNotice: (n: NoticeState) => void;
}

const STATUS_META: Record<PublishTaskStatus, { label: string; cls: string }> = {
  queued: { label: '排队中', cls: 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]' },
  rendering: { label: '渲染中', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  scheduled: { label: '定时待发', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  publishing: { label: '发布中', cls: 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' },
  published: { label: '已发布', cls: 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' },
  manual_export: { label: '待人工发布', cls: 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' },
  ready_to_publish: { label: '发布包就绪', cls: 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' },
  failed: { label: '发布失败', cls: 'bg-[var(--status-err-soft)] text-[var(--status-err)]' },
};

function resolvePackageDownloadUrl(task: PublishTask): string {
  const candidates = [
    task.package_download_url,
    typeof task.meta?.package_download_url === 'string' ? task.meta.package_download_url : '',
    typeof task.meta?.manual_package_download_url === 'string' ? task.meta.manual_package_download_url : '',
  ];
  for (const raw of candidates) {
    const trimmed = (raw || '').trim();
    if (trimmed) return trimmed;
  }
  const assetId =
    task.package_asset_id ||
    (typeof task.meta?.package_asset_id === 'string' ? task.meta.package_asset_id : '') ||
    (typeof task.meta?.manual_package_asset_id === 'string' ? task.meta.manual_package_asset_id : '');
  return assetId.trim() ? `/api/v1/assets/${encodeURIComponent(assetId.trim())}/download` : '';
}

function resolveTaskVideoUrl(task: PublishTask): { previewUrl: string; downloadUrl: string } {
  const meta = task.meta ?? {};
  const directCandidates = [
    task.video_url,
    typeof meta.video_url === 'string' ? meta.video_url : '',
    typeof meta.output_url === 'string' ? meta.output_url : '',
  ];
  for (const raw of directCandidates) {
    const trimmed = (raw || '').trim();
    if (trimmed) {
      const normalized = /^(https?:|data:|blob:|\/)/i.test(trimmed) ? trimmed : `/${trimmed}`;
      const previewUrl =
        normalized.includes('/download') && !/[?&]inline=/.test(normalized)
          ? `${normalized}${normalized.includes('?') ? '&' : '?'}inline=1`
          : normalized;
      const downloadUrl = normalized
        .replace(/([?&])inline=1(&|$)/, (_, sep, tail) => (tail ? sep : ''))
        .replace(/[?&]$/, '');
      return { previewUrl, downloadUrl };
    }
  }
  const assetId = (
    task.rendered_asset_id ||
    task.video_asset_id ||
    (typeof meta.rendered_asset_id === 'string' ? meta.rendered_asset_id : '') ||
    (typeof meta.output_asset_id === 'string' ? meta.output_asset_id : '') ||
    task.source_asset_id ||
    ''
  ).trim();
  if (!assetId) return { previewUrl: '', downloadUrl: '' };
  const base = `/api/v1/assets/${encodeURIComponent(assetId)}/download`;
  return { previewUrl: `${base}?inline=1`, downloadUrl: base };
}

function triggerBlobDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

/** 短视频运营 2.4：定时任务中心与微信视频号人工发布包导出 */
export const ShortOpsTasksSubTab: React.FC<ShortOpsTasksSubTabProps> = ({ tasks, loading, onRefresh, onTaskDeleted, onNotice }) => {
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [expandedPreviewId, setExpandedPreviewId] = useState<string | null>(null);
  const [downloadingVideoId, setDownloadingVideoId] = useState<string | null>(null);

  const handleDownloadTaskVideo = async (task: PublishTask, downloadUrl: string) => {
    if (!downloadUrl || downloadingVideoId === task.id) return;
    setDownloadingVideoId(task.id);
    try {
      const token = getAuthToken();
      const resp = await fetch(downloadUrl, {
        credentials: 'same-origin',
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
      const safeName = (task.title || `short_ops_${task.id}`).replace(/[^\u4e00-\u9fa5\w-]+/g, '_');
      triggerBlobDownload(await resp.blob(), `${safeName}.mp4`);
      onNotice({ tone: 'ok', text: `已下载成片 MP4：${safeName}.mp4` });
    } catch {
      window.open(downloadUrl, '_blank', 'noopener,noreferrer');
    } finally {
      setDownloadingVideoId(null);
    }
  };

  const handleDeleteTask = async (task: PublishTask) => {
    setDeletingId(task.id);
    try {
      await api.delete(`/api/v1/ops/publish-tasks/${encodeURIComponent(task.id)}`);
      onTaskDeleted(task.id);
      onNotice({ tone: 'ok', text: `已删除发布任务「${task.title}」` });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '删除发布任务失败' });
    } finally {
      setDeletingId(null);
      setConfirmDeleteId(null);
    }
  };
  const handleExportManualPackage = async (task: PublishTask) => {
    const remoteZip = resolvePackageDownloadUrl(task);
    if (remoteZip) {
      try {
        const token = getAuthToken();
        const resp = await fetch(remoteZip, {
          credentials: 'same-origin',
          headers: token ? { Authorization: `Bearer ${token}` } : {},
        });
        if (resp.ok) {
          const filename = `${task.platform === 'wechat_channels' ? 'wechat_channels' : 'short_ops'}_${task.id}.zip`;
          triggerBlobDownload(await resp.blob(), filename);
          onNotice({ tone: 'ok', text: `已下载服务端发布包 ZIP：${filename}` });
          return;
        }
      } catch {
        // 服务端打包文件不可用时回退到本地清单包
      }
    }
    const manifest = {
      export_type: 'wechat_channels_manual_publish_package',
      exported_at: new Date().toISOString(),
      task_id: task.id,
      account: task.account_name || task.account_id || '视频号人工档案',
      title: task.title,
      hashtags: task.tags.map((t) => `#${t}`).join(' '),
      template_id: task.template_id,
      audio_mix_mode: task.audio_mix_mode,
      rendered_asset_id: task.rendered_asset_id || task.source_asset_id || '待关联成片资产',
      schedule_at: task.schedule_at || '立即手动发布',
      guide: '请打开微信视频号助手上传对应 9:16 成片，并粘贴 title 与 hashtags 完成发布。',
    };
    triggerBlobDownload(new Blob([JSON.stringify(manifest, null, 2)], { type: 'application/json;charset=utf-8' }), `wechat-channels-pack-${task.id}.json`);
    onNotice({ tone: 'ok', text: `已导出视频号人工发布清单：wechat-channels-pack-${task.id}.json` });
  };

  return (
    <div className="studio-card overflow-hidden rounded-2xl">
      <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
        <div>
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">即时与定时发布队列</h3>
          <p className="text-xs text-[var(--text-muted)]">共 {tasks.length} 条任务；抖音自动按计划触发，视频号支持一键导出人工发布包</p>
        </div>
        <button type="button" disabled={loading} onClick={onRefresh} className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50">
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /><span>刷新队列</span>
        </button>
      </div>

      {tasks.length === 0 ? (
        <div className="p-10 text-center text-xs text-[var(--text-muted)]">暂无发布任务，请前往「制作与发布」提交第一条 9:16 竖屏成片</div>
      ) : (
        <div className="divide-y divide-[var(--border-subtle)]">
          {tasks.map((task) => {
            const st = STATUS_META[task.status] ?? STATUS_META.queued;
            const mixLabel = AUDIO_MIX_OPTIONS.find((o) => o.value === task.audio_mix_mode)?.label ?? task.audio_mix_mode;
            const isWechatChannels = task.platform === 'wechat_channels';
            const { previewUrl, downloadUrl } = resolveTaskVideoUrl(task);
            const hasVideo = Boolean(previewUrl);
            const isPreviewOpen = expandedPreviewId === task.id;
            return (
              <div key={task.id} className="space-y-3 px-5 py-4">
                <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                  <div className="min-w-0 space-y-1.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-primary)]">
                        {isWechatChannels ? '微信视频号' : '抖音矩阵'}
                      </span>
                      <span className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${st.cls}`}>{st.label}</span>
                      <h4 className="truncate text-sm font-semibold text-[var(--text-primary)]">{task.title}</h4>
                    </div>
                    <div className="flex flex-wrap items-center gap-3 text-[11px] text-[var(--text-secondary)]">
                      <span>模板：{task.template_id}</span>
                      <span>混音：{mixLabel}</span>
                      <span className="inline-flex items-center gap-1 font-mono text-[var(--text-muted)]">
                        <CalendarClock className="h-3 w-3" />{task.schedule_at ? `定时：${formatShortTime(task.schedule_at)}` : '即时任务'}
                      </span>
                    </div>
                    {task.tags.length > 0 && (
                      <div className="flex flex-wrap gap-1">
                        {task.tags.map((tag) => (
                          <span key={tag} className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 text-[10px] text-[var(--accent)]">#{tag}</span>
                        ))}
                      </div>
                    )}
                    {task.error_message && <p className="text-xs text-[var(--status-err)]">失败原因：{task.error_message}</p>}
                  </div>
                  <div className="flex flex-wrap shrink-0 items-center gap-2">
                    {hasVideo && (
                      <>
                        <button
                          type="button"
                          onClick={() => setExpandedPreviewId((cur) => (cur === task.id ? null : task.id))}
                          className={`inline-flex shrink-0 items-center gap-1 rounded-xl border px-2.5 py-1.5 text-xs font-medium transition-colors ${
                            isPreviewOpen
                              ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                              : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--text-primary)]'
                          }`}
                        >
                          <Play className="h-3.5 w-3.5" />
                          <span>{isPreviewOpen ? '收起预览' : '预览成片'}</span>
                        </button>
                        <button
                          type="button"
                          disabled={downloadingVideoId === task.id}
                          onClick={() => void handleDownloadTaskVideo(task, downloadUrl)}
                          className="inline-flex shrink-0 items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)] disabled:opacity-50"
                        >
                          <Film className="h-3.5 w-3.5 text-[var(--accent)]" />
                          <span>{downloadingVideoId === task.id ? '下载中...' : '下载成片 MP4'}</span>
                        </button>
                      </>
                    )}
                    {(isWechatChannels || Boolean(resolvePackageDownloadUrl(task))) && (
                      <button type="button" onClick={() => void handleExportManualPackage(task)} className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]">
                        <Download className="h-3.5 w-3.5" />
                        <span>{resolvePackageDownloadUrl(task) ? '下载发布包 ZIP' : '导出视频号发布包'}</span>
                      </button>
                    )}
                    {confirmDeleteId === task.id ? (
                      <div className="inline-flex items-center gap-1">
                        <button
                          type="button"
                          disabled={deletingId === task.id}
                          onClick={() => void handleDeleteTask(task)}
                          className="rounded-lg bg-[var(--status-err)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                        >
                          {deletingId === task.id ? '删除中' : '确认删除'}
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDeleteId(null)}
                          className="rounded-lg border border-[var(--border-subtle)] px-2 py-1 text-[11px] text-[var(--text-secondary)]"
                        >
                          取消
                        </button>
                      </div>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmDeleteId(task.id)}
                        className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                        aria-label={`删除任务 ${task.title}`}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>
                </div>
                {hasVideo && isPreviewOpen && (
                  <div className="overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2.5">
                    <video
                      src={previewUrl}
                      controls
                      playsInline
                      preload="metadata"
                      className="max-h-72 w-full rounded-lg object-contain"
                    />
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
