import React, { useState } from 'react';
import {
  Archive,
  CheckCircle2,
  Clock,
  Download,
  FileCode2,
  FileText,
  Film,
  Loader2,
  Plus,
  Sparkles,
  Video,
} from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { getAuthToken, notifyPointsChanged, notifyPointsInsufficient } from '@/lib/api';
import { resolveAssetMediaUrl } from './constants';
import type { ClipProjectV2 } from './typesV2';

interface FinishedExportsTabProps {
  projects: ClipProjectV2[];
  onGoCreate: () => void;
  onGoTasks: () => void;
  onDeleteProject: (projectId: string) => Promise<void>;
  onGoAnalytics: (projectId: string) => void;
}

type ExportKind = 'jianying' | 'otio' | 'clean' | 'srt';

function resolveProjectMediaUrls(project: ClipProjectV2) {
  const rc = (project.render_config ?? {}) as Record<string, unknown>;
  const outId = project.output_asset_id || (typeof rc.output_asset_id === 'string' ? rc.output_asset_id : '');
  const cleanId = project.clean_asset_id || (typeof rc.clean_asset_id === 'string' ? rc.clean_asset_id : '');
  const srtId = project.srt_asset_id || (typeof rc.srt_asset_id === 'string' ? rc.srt_asset_id : '');
  return {
    outputUrl: resolveAssetMediaUrl(project.output_url, outId),
    cleanUrl: resolveAssetMediaUrl(project.clean_url, cleanId),
    srtUrl: resolveAssetMediaUrl(project.srt_url, srtId),
  };
}

function triggerBlobDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 2500);
}

async function fetchAuthedBlobDownload(url: string, filename: string): Promise<void> {
  const token = getAuthToken();
  const resp = await fetch(url, { headers: token ? { Authorization: `Bearer ${token}` } : undefined });
  if (!resp.ok) throw new Error(`下载失败（HTTP ${resp.status}）`);
  triggerBlobDownload(await resp.blob(), filename);
}

export const FinishedExportsTab: React.FC<FinishedExportsTabProps> = ({
  projects,
  onGoCreate,
  onGoTasks,
  onDeleteProject,
  onGoAnalytics,
}) => {
  const [exportingKey, setExportingKey] = useState<string | null>(null);
  const [bundleMediaMap, setBundleMediaMap] = useState<Record<string, boolean>>({});
  const [previewVariantMap, setPreviewVariantMap] = useState<Record<string, 'packaged' | 'clean'>>({});
  const [toast, setToast] = useState<{ ok: boolean; text: string } | null>(null);

  const isBundleMedia = (projectId: string) => bundleMediaMap[projectId] ?? true;

  const handleExport = async (project: ClipProjectV2, format: ExportKind, directUrl?: string) => {
    const key = `${project.id}:${format}`;
    setExportingKey(key);
    setToast(null);
    const safeName = project.name.replace(/[^\u4e00-\u9fa5\w-]+/g, '_') || project.id;
    const extMap: Record<ExportKind, string> = { jianying: 'zip', otio: 'otio', clean: 'mp4', srt: 'srt' };
    const filename = `${safeName}_${format}.${extMap[format]}`;

    try {
      if (directUrl && (format === 'clean' || format === 'srt')) {
        await fetchAuthedBlobDownload(directUrl, filename);
        setToast({ ok: true, text: `已成功下载 ${filename}` });
        return;
      }
      const token = getAuthToken();
      const resp = await fetch(`/api/v1/clips/projects/${encodeURIComponent(project.id)}/export/${format}`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        body: JSON.stringify({
          project_id: project.id,
          bundle_media: format === 'jianying' ? isBundleMedia(project.id) : undefined,
          include_clean_master: true,
        }),
      });
      const ct = resp.headers.get('content-type') || '';
      if (resp.ok && !ct.includes('application/json')) {
        triggerBlobDownload(await resp.blob(), filename);
        notifyPointsChanged();
        setToast({ ok: true, text: `已成功下载 ${filename}` });
        return;
      }
      if (ct.includes('application/json')) {
        const json = (await resp.json()) as {
          code?: number;
          message?: string;
          data?: Record<string, unknown> & { download_url?: string; otio?: unknown; srt?: string };
        };
        if (!resp.ok || (typeof json.code === 'number' && json.code !== 0)) {
          if (json.code === 40201 || resp.status === 402) {
            const d = json.data ?? {};
            notifyPointsInsufficient({
              message: json.message || '当前账号积分不足，请先充值或兑换会员卡密',
              required_points: typeof d.required_points === 'number' ? d.required_points : undefined,
              current_balance: typeof d.current_balance === 'number' ? d.current_balance : undefined,
              shortfall: typeof d.shortfall === 'number' ? d.shortfall : undefined,
              pricing_key: typeof d.pricing_key === 'string' ? d.pricing_key : undefined,
              quantity: typeof d.quantity === 'number' ? d.quantity : undefined,
            });
          }
          throw new Error(json.message || `导出失败（HTTP ${resp.status}）`);
        }
        const dl = json.data?.download_url;
        if (dl) {
          await fetchAuthedBlobDownload(resolveAssetMediaUrl(dl), filename);
          notifyPointsChanged();
          setToast({ ok: true, text: `已成功导出并下载 ${filename}` });
          return;
        }
        if (format === 'otio' && json.data?.otio) {
          triggerBlobDownload(new Blob([JSON.stringify(json.data.otio, null, 2)], { type: 'application/json' }), filename);
          notifyPointsChanged();
          setToast({ ok: true, text: `已导出标准 OpenTimelineIO 文件：${filename}` });
          return;
        }
        if (format === 'srt' && typeof json.data?.srt === 'string') {
          triggerBlobDownload(new Blob([json.data.srt], { type: 'text/plain;charset=utf-8' }), filename);
          setToast({ ok: true, text: `已下载 SRT 字幕：${filename}` });
          return;
        }
        throw new Error(json.message || '服务端未返回有效导出文件');
      }
      throw new Error(`导出接口异常（HTTP ${resp.status}）`);
    } catch (err) {
      setToast({ ok: false, text: err instanceof Error ? err.message : `导出 ${format} 失败，请重试。` });
    } finally {
      setExportingKey(null);
    }
  };

  const handleDownloadMp4 = async (project: ClipProjectV2, url: string) => {
    const safeName = project.name.replace(/[^\u4e00-\u9fa5\w-]+/g, '_') || project.id;
    try {
      await fetchAuthedBlobDownload(url, `${safeName}.mp4`);
      setToast({ ok: true, text: `已下载成片 MP4：${project.name}` });
    } catch (err) {
      setToast({ ok: false, text: err instanceof Error ? err.message : '成片 MP4 下载失败' });
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div>
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">成品中心与专业非编导出</h2>
          <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
            预览包装成片与无字幕洁净版；支持一键导出剪映专业版草稿 ZIP（可选随包打包媒体）、OTIO 时间线与 SRT 字幕
          </p>
        </div>
        {toast && (
          <span className={`rounded-lg px-3 py-1.5 text-xs font-medium ${toast.ok ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
            {toast.text}
          </span>
        )}
      </div>

      {projects.length === 0 ? (
        <div className="studio-card flex flex-col items-center justify-center gap-3 rounded-2xl p-10 text-center">
          <Film className="h-8 w-8 text-[var(--accent)]" />
          <div className="text-sm font-semibold text-[var(--text-primary)]">暂无剪辑成品工程</div>
          <p className="max-w-md text-xs text-[var(--text-muted)]">请先创建剪辑工程并完成审片渲染，即可在此预览并导出成片、洁净版、SRT、剪映草稿与 OTIO。</p>
          <button type="button" onClick={onGoCreate} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)]">
            <Plus className="h-3.5 w-3.5" /><span>新建剪辑工程</span>
          </button>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {projects.map((project) => {
            const { outputUrl, cleanUrl, srtUrl } = resolveProjectMediaUrls(project);
            const activeVariant = previewVariantMap[project.id] === 'clean' && cleanUrl ? 'clean' : 'packaged';
            const playerUrl = activeVariant === 'clean' ? cleanUrl : outputUrl;
            const isReady = Boolean(outputUrl) || project.status === 'completed';
            const bundleChecked = isBundleMedia(project.id);
            return (
              <div key={project.id} className="studio-card overflow-hidden rounded-2xl">
                <div className="relative aspect-video border-b border-[var(--border-subtle)] bg-[var(--bg-input)]">
                  {playerUrl ? (
                    <video key={playerUrl} src={playerUrl} controls playsInline preload="metadata" className="h-full w-full object-contain" />
                  ) : (
                    <div className="flex h-full flex-col items-center justify-center p-6 text-center">
                      <Film className="h-8 w-8 text-[var(--accent)]" />
                      <div className="mt-2 text-sm font-semibold text-[var(--text-primary)]">{project.name}</div>
                      <div className="mt-1 text-xs text-[var(--text-muted)]">{project.aspect_ratio} · {project.resolution} · {project.template_id}</div>
                      <button type="button" onClick={onGoTasks} className="mt-3 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--accent)] hover:border-[var(--accent)]">
                        前往任务中心启动渲染 →
                      </button>
                    </div>
                  )}
                  <span className={`absolute left-3 top-3 inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${isReady ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                    {isReady ? <CheckCircle2 className="h-3 w-3" /> : <Clock className="h-3 w-3" />}
                    <span>{outputUrl ? (activeVariant === 'clean' ? '预览：无字幕洁净版' : '成片 MP4 已就绪') : project.status === 'rendering' ? '正在渲染中' : '尚未渲染成片'}</span>
                  </span>
                  {outputUrl && cleanUrl && (
                    <div className="absolute right-3 top-3 inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-0.5 text-[10px]">
                      <button type="button" onClick={() => setPreviewVariantMap((p) => ({ ...p, [project.id]: 'packaged' }))} className={`rounded px-2 py-0.5 font-medium ${activeVariant === 'packaged' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>成片版</button>
                      <button type="button" onClick={() => setPreviewVariantMap((p) => ({ ...p, [project.id]: 'clean' }))} className={`rounded px-2 py-0.5 font-medium ${activeVariant === 'clean' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>洁净版</button>
                    </div>
                  )}
                </div>

                <div className="space-y-3 p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-sm font-semibold text-[var(--text-primary)]">{project.name}</span>
                    <div className="flex shrink-0 items-center gap-2">
                      <button type="button" onClick={() => onGoAnalytics(project.id)} className="text-xs font-medium text-[var(--accent)] hover:underline">登记分发复盘 →</button>
                      <InlineDeleteConfirm compact title={`删除工程 ${project.name}`} onConfirm={() => onDeleteProject(project.id)} />
                    </div>
                  </div>

                  <label className="flex items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)]">
                    <span>剪映草稿随包打包本地媒体文件（bundle_media）</span>
                    <input type="checkbox" checked={bundleChecked} onChange={(e) => setBundleMediaMap((p) => ({ ...p, [project.id]: e.target.checked }))} className="accent-[var(--accent)]" />
                  </label>

                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                    <button type="button" disabled={exportingKey === `${project.id}:jianying`} onClick={() => void handleExport(project, 'jianying')} className="inline-flex items-center justify-center gap-1 rounded-xl bg-[var(--accent)] px-2.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60 sm:col-span-2">
                      {exportingKey === `${project.id}:jianying` ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Archive className="h-3.5 w-3.5" />}
                      <span>剪映草稿 ZIP</span>
                      <PointsCostBadge pricingKey="clip_export" variant="on-accent" />
                    </button>
                    <button type="button" disabled={exportingKey === `${project.id}:otio`} onClick={() => void handleExport(project, 'otio')} className="inline-flex items-center justify-center gap-1 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-2 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-60">
                      {exportingKey === `${project.id}:otio` ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <FileCode2 className="h-3.5 w-3.5" />}
                      <span>.otio 时间线</span>
                    </button>
                    <button type="button" disabled={!outputUrl} onClick={() => outputUrl && void handleDownloadMp4(project, outputUrl)} className="inline-flex items-center justify-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50">
                      <Download className="h-3.5 w-3.5" /><span>成片 MP4</span>
                    </button>
                    <button type="button" disabled={exportingKey === `${project.id}:clean`} onClick={() => void handleExport(project, 'clean', cleanUrl || undefined)} className="inline-flex items-center justify-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)] disabled:opacity-50">
                      {exportingKey === `${project.id}:clean` ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Video className="h-3.5 w-3.5 text-[var(--accent)]" />}
                      <span>无字幕洁净版</span>
                    </button>
                    <button type="button" disabled={exportingKey === `${project.id}:srt`} onClick={() => void handleExport(project, 'srt', srtUrl || undefined)} className="inline-flex items-center justify-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)] disabled:opacity-50">
                      {exportingKey === `${project.id}:srt` ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <FileText className="h-3.5 w-3.5 text-[var(--accent)]" />}
                      <span>SRT 字幕</span>
                    </button>
                  </div>

                  <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-muted)]">
                    <span className="inline-flex items-center gap-1"><Sparkles className="h-3 w-3 text-[var(--accent)]" />OTIO 0.16 兼容 DaVinci / Premiere / FCP</span>
                    {(project.export_history?.length ?? 0) > 0 && (
                      <span className="font-mono text-[10px]">历史导出 {project.export_history?.length} 次</span>
                    )}
                  </div>
                  <GenerationTimingBar
                    startedAt={project.started_at}
                    finishedAt={project.finished_at}
                    activeDurationMs={project.active_duration_ms}
                    generationDurationMs={project.generation_duration_ms}
                    status={project.status === 'rendering' ? 'running' : project.status}
                    variant="inline"
                  />
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
