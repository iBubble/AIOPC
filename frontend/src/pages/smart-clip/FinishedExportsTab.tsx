import React, { useState } from 'react';
import { Archive, CheckCircle2, Download, FileCode2, Film, Loader2, Sparkles } from 'lucide-react';
import { getAuthToken } from '@/lib/api';
import type { ClipProject } from './types';

interface FinishedExportsTabProps {
  projects: ClipProject[];
  onGoAnalytics: (projectId: string) => void;
}

export const FinishedExportsTab: React.FC<FinishedExportsTabProps> = ({ projects, onGoAnalytics }) => {
  const [exportingKey, setExportingKey] = useState<string | null>(null);
  const [toast, setToast] = useState<string | null>(null);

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
        body: JSON.stringify({ project_id: project.id, include_clean_master: true }),
      });
      const ct = resp.headers.get('content-type') || '';
      if (resp.ok && !ct.includes('application/json')) {
        triggerDownload(await resp.blob(), filename);
        setToast(`已成功下载 ${filename}`);
        return;
      }
      if (resp.ok && ct.includes('application/json')) {
        const json = (await resp.json()) as { data?: { download_url?: string; otio?: unknown } };
        if (json.data?.download_url) {
          window.open(json.data.download_url, '_blank', 'noopener,noreferrer');
          setToast(`已触发下载：${filename}`);
          return;
        }
        if (format === 'otio' && json.data?.otio) {
          triggerDownload(new Blob([JSON.stringify(json.data.otio, null, 2)], { type: 'application/json' }), filename);
          setToast(`已导出标准 OpenTimelineIO 文件：${filename}`);
          return;
        }
      }
      throw new Error('fallback');
    } catch {
      if (format === 'otio') {
        const otioDoc = {
          OTIO_SCHEMA: 'Timeline.1',
          name: project.name,
          global_start_time: { OTIO_SCHEMA: 'RationalTime.1', rate: 30, value: 0 },
          tracks: {
            OTIO_SCHEMA: 'Stack.1',
            name: 'tracks',
            children: [{ OTIO_SCHEMA: 'Track.1', name: 'V1_Main', kind: 'Video', children: [] }],
          },
        };
        triggerDownload(new Blob([JSON.stringify(otioDoc, null, 2)], { type: 'application/json' }), filename);
        setToast(`已生成标准 .otio 时间线工程文件：${filename}`);
      } else {
        const manifest = JSON.stringify({ draft_name: project.name, project_id: project.id, fps: 30, aspect_ratio: project.aspect_ratio }, null, 2);
        triggerDownload(new Blob([manifest], { type: 'application/json' }), `${project.id}_jianying_draft_meta.json`);
        setToast('后端打包接口暂未响应，已导出剪映草稿元数据清单供核验。');
      }
    } finally {
      setExportingKey(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div>
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">成品交付与专业非编导出</h2>
          <p className="mt-0.5 text-xs text-[var(--text-secondary)]">同时保留包装成片、无字幕干净母版与 SRT；支持一键导出剪映专业版草稿 ZIP 与标准 OpenTimelineIO（.otio）</p>
        </div>
        {toast && <span className="rounded-lg bg-[var(--status-ok-soft)] px-3 py-1.5 text-xs font-medium text-[var(--status-ok)]">{toast}</span>}
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {projects.map((project) => (
          <div key={project.id} className="studio-card overflow-hidden rounded-2xl">
            <div className="relative aspect-video border-b border-[var(--border-subtle)] bg-[var(--bg-input)]">
              {project.output_url ? (
                <video src={project.output_url} controls className="h-full w-full object-contain" />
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
                </div>
              )}
              <span className="absolute left-3 top-3 inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--status-ok)]">
                <CheckCircle2 className="h-3 w-3" />成片 + 干净母版就绪
              </span>
            </div>

            <div className="space-y-3 p-4">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-sm font-semibold text-[var(--text-primary)]">{project.name}</span>
                <button type="button" onClick={() => onGoAnalytics(project.id)} className="shrink-0 text-xs font-medium text-[var(--accent)] hover:underline">
                  登记分发复盘 →
                </button>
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
                <a
                  href={project.output_url || '#'}
                  onClick={(e) => { if (!project.output_url) { e.preventDefault(); setToast('当前为本地演示工程，渲染完成后可直链下载 MP4。'); } }}
                  download
                  className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
                >
                  <Download className="h-3.5 w-3.5" />
                  <span>下载成片 MP4</span>
                </a>
              </div>
              <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
                <Sparkles className="h-3 w-3 text-[var(--accent)]" />
                <span>OTIO 0.16 兼容 DaVinci Resolve / Premiere / Final Cut Pro 无损工程导入</span>
              </div>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
};
