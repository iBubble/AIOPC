import React, { useState } from 'react';
import { Archive, CheckCircle2, Clock, Download, FileCode2, Film, Loader2, Plus, Sparkles, Trash2 } from 'lucide-react';
import { getAuthToken } from '@/lib/api';
import type { ClipProject } from './types';

interface FinishedExportsTabProps {
  projects: ClipProject[];
  onGoCreate: () => void;
  onGoTasks: () => void;
  onDeleteProject: (projectId: string) => Promise<void>;
  onGoAnalytics: (projectId: string) => void;
}

function resolveProjectOutputUrl(project: ClipProject): string {
  if (project.output_url) return project.output_url;
  const rc = (project.render_config ?? {}) as Record<string, unknown>;
  const id = project.output_asset_id || (typeof rc.output_asset_id === 'string' ? rc.output_asset_id : '');
  return id ? `/api/v1/assets/${encodeURIComponent(id)}/download?inline=1` : '';
}

export const FinishedExportsTab: React.FC<FinishedExportsTabProps> = ({
  projects,
  onGoCreate,
  onGoTasks,
  onDeleteProject,
  onGoAnalytics,
}) => {
  const [exportingKey, setExportingKey] = useState<string | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [toast, setToast] = useState<{ ok: boolean; text: string } | null>(null);

  const triggerDownload = (blob: Blob, filename: string) => {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  const handleExport = async (project: ClipProject, format: 'jianying' | 'otio') => {
    const key = `${project.id}:${format}`;
    setExportingKey(key);
    setToast(null);
    const endpoint = `/api/v1/clips/projects/${encodeURIComponent(project.id)}/export/${format}`;
    const ext = format === 'jianying' ? 'zip' : 'otio';
    const filename = `${project.id}_${format}.${ext}`;

    try {
      const token = getAuthToken();
      const resp = await fetch(endpoint, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        body: JSON.stringify({ project_id: project.id, include_clean_master: true, bundle_media: true }),
      });
      const ct = resp.headers.get('content-type') || '';
      if (resp.ok && !ct.includes('application/json')) {
        triggerDownload(await resp.blob(), filename);
        setToast({ ok: true, text: `已成功下载 ${filename}` });
        return;
      }
      if (resp.ok && ct.includes('application/json')) {
        const json = (await resp.json()) as {
          message?: string;
          data?: { download_url?: string; otio?: unknown };
        };
        if (json.data?.download_url) {
          window.open(json.data.download_url, '_blank', 'noopener,noreferrer');
          setToast({ ok: true, text: `已触发下载：${filename}` });
          return;
        }
        if (format === 'otio' && json.data?.otio) {
          triggerDownload(new Blob([JSON.stringify(json.data.otio, null, 2)], { type: 'application/json' }), filename);
          setToast({ ok: true, text: `已导出标准 OpenTimelineIO 文件：${filename}` });
          return;
        }
        throw new Error(json.message || '服务端未返回有效导出文件');
      }
      const errBody = await resp.text().catch(() => '');
      throw new Error(errBody ? `导出失败（HTTP ${resp.status}）` : `导出接口异常（HTTP ${resp.status}）`);
    } catch (err) {
      setToast({
        ok: false,
        text: err instanceof Error ? err.message : `导出 ${format === 'jianying' ? '剪映草稿 ZIP' : '.otio'} 失败，请重试。`,
      });
    } finally {
      setExportingKey(null);
    }
  };

  const handleDownloadMp4 = async (project: ClipProject, url: string) => {
    try {
      const token = getAuthToken();
      const resp = await fetch(url, {
        headers: token ? { Authorization: `Bearer ${token}` } : undefined,
      });
      if (!resp.ok) throw new Error(`下载失败（HTTP ${resp.status}）`);
      triggerDownload(await resp.blob(), `${project.name.replace(/[^\u4e00-\u9fa5\w-]+/g, '_') || project.id}.mp4`);
      setToast({ ok: true, text: `已下载成片 MP4：${project.name}` });
    } catch (err) {
      setToast({ ok: false, text: err instanceof Error ? err.message : '成片 MP4 下载失败' });
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div>
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">成品交付与专业非编导出</h2>
          <p className="mt-0.5 text-xs text-[var(--text-secondary)]">同时保留包装成片、无字幕干净母版与 SRT；支持一键导出剪映专业版草稿 ZIP 与标准 OpenTimelineIO（.otio）</p>
        </div>
        {toast && (
          <span
            className={`rounded-lg px-3 py-1.5 text-xs font-medium ${
              toast.ok
                ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                : 'border border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
            }`}
          >
            {toast.text}
          </span>
        )}
      </div>

      {projects.length === 0 ? (
        <div className="studio-card flex flex-col items-center justify-center gap-3 rounded-2xl p-10 text-center">
          <Film className="h-8 w-8 text-[var(--accent)]" />
          <div className="text-sm font-semibold text-[var(--text-primary)]">暂无剪辑成品工程</div>
          <p className="max-w-md text-xs text-[var(--text-muted)]">
            请先新建剪辑工程并在任务中心完成包装渲染，即可在此播放下载 MP4 成片并导出剪映草稿 ZIP 与 .otio。
          </p>
          <button
            type="button"
            onClick={onGoCreate}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>新建剪辑工程</span>
          </button>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {projects.map((project) => {
            const outputUrl = resolveProjectOutputUrl(project);
            const isReady = Boolean(outputUrl) || project.status === 'completed';
            return (
              <div key={project.id} className="studio-card overflow-hidden rounded-2xl">
                <div className="relative aspect-video border-b border-[var(--border-subtle)] bg-[var(--bg-input)]">
                  {outputUrl ? (
                    <video src={outputUrl} controls playsInline preload="metadata" className="h-full w-full object-contain" />
                  ) : (
                    <div className="flex h-full flex-col items-center justify-center p-6 text-center">
                      <Film className="h-8 w-8 text-[var(--accent)]" />
                      <div className="mt-2 text-sm font-semibold text-[var(--text-primary)]">{project.name}</div>
                      <div className="mt-1 flex items-center gap-2 text-xs text-[var(--text-muted)]">
                        <span>{project.aspect_ratio}</span>
                        <span>·</span>
                        <span>{project.resolution}</span>
                        <span>·</span>
                        <span>模板：{project.template_id}</span>
                      </div>
                      <button
                        type="button"
                        onClick={onGoTasks}
                        className="mt-3 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--accent)] hover:border-[var(--accent)]"
                      >
                        前往任务中心启动渲染 →
                      </button>
                    </div>
                  )}
                  <span
                    className={`absolute left-3 top-3 inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${
                      isReady
                        ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                        : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
                    }`}
                  >
                    {isReady ? <CheckCircle2 className="h-3 w-3" /> : <Clock className="h-3 w-3" />}
                    <span>{outputUrl ? '成片 MP4 已就绪' : project.status === 'rendering' ? '正在渲染中' : '尚未渲染成片'}</span>
                  </span>
                </div>

                <div className="space-y-3 p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-sm font-semibold text-[var(--text-primary)]">{project.name}</span>
                    <div className="flex shrink-0 items-center gap-2">
                      <button type="button" onClick={() => onGoAnalytics(project.id)} className="text-xs font-medium text-[var(--accent)] hover:underline">
                        登记分发复盘 →
                      </button>
                      {confirmDeleteId === project.id ? (
                        <div className="inline-flex items-center gap-1">
                          <button
                            type="button"
                            disabled={deletingId === project.id}
                            onClick={async () => {
                              setDeletingId(project.id);
                              try {
                                await onDeleteProject(project.id);
                                setToast({ ok: true, text: `已删除剪辑工程「${project.name}」` });
                              } catch (err) {
                                setToast({ ok: false, text: err instanceof Error ? err.message : '删除剪辑工程失败' });
                              } finally {
                                setDeletingId(null);
                                setConfirmDeleteId(null);
                              }
                            }}
                            className="rounded-md bg-[var(--status-err)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                          >
                            {deletingId === project.id ? '删除中' : '确认删除'}
                          </button>
                          <button
                            type="button"
                            onClick={() => setConfirmDeleteId(null)}
                            className="rounded-md border border-[var(--border-subtle)] px-2 py-0.5 text-[10px] text-[var(--text-secondary)]"
                          >
                            取消
                          </button>
                        </div>
                      ) : (
                        <button
                          type="button"
                          onClick={() => setConfirmDeleteId(project.id)}
                          className="rounded-md p-1 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                          aria-label={`删除工程 ${project.name}`}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      )}
                    </div>
                  </div>
                  <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                    <button
                      type="button"
                      disabled={exportingKey === `${project.id}:jianying`}
                      onClick={() => void handleExport(project, 'jianying')}
                      className="inline-flex items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-3 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60"
                    >
                      {exportingKey === `${project.id}:jianying` ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Archive className="h-3.5 w-3.5" />}
                      <span>剪映草稿 ZIP</span>
                    </button>
                    <button
                      type="button"
                      disabled={exportingKey === `${project.id}:otio`}
                      onClick={() => void handleExport(project, 'otio')}
                      className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-60"
                    >
                      {exportingKey === `${project.id}:otio` ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <FileCode2 className="h-3.5 w-3.5" />}
                      <span>导出 .otio</span>
                    </button>
                    <button
                      type="button"
                      disabled={!outputUrl}
                      onClick={() => outputUrl && void handleDownloadMp4(project, outputUrl)}
                      className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50"
                    >
                      <Download className="h-3.5 w-3.5" />
                      <span>{outputUrl ? '下载成片 MP4' : '待渲染 MP4'}</span>
                    </button>
                  </div>
                  <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
                    <Sparkles className="h-3 w-3 text-[var(--accent)]" />
                    <span>OTIO 0.16 兼容 DaVinci Resolve / Premiere / Final Cut Pro 无损工程导入</span>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
