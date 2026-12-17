import React, { useState } from 'react';
import { Download, ExternalLink, FolderOpen, Loader2, Mic, Plus, Subtitles, Trash2, Upload, X } from 'lucide-react';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { getAuthToken } from '@/lib/api';
import type { UploadProgress } from '@/lib/uploader';
import type { MediaAsset } from '@/types/api';

interface ShortOpsUploadCardProps {
  sourceAssetId: string;
  renderedAssetId: string;
  sourceFilename: string;
  uploading: boolean;
  uploadProgress: UploadProgress | null;
  voiceAssetId: string;
  voiceFilename: string;
  uploadingVoice: boolean;
  autoSubtitles: boolean;
  subtitlesText: string;
  rendering: boolean;
  renderTaskId: string;
  renderProgress: number;
  renderStage: string;
  title: string;
  tags: string[];
  tagInput: string;
  onFileChange: (e: React.ChangeEvent<HTMLInputElement>) => void;
  onSelectSourceAsset: (asset: MediaAsset) => void;
  onVoiceChange: (e: React.ChangeEvent<HTMLInputElement>) => void;
  onSelectVoiceAsset: (asset: MediaAsset) => void;
  onClearVoice: () => void;
  onAutoSubtitlesChange: (val: boolean) => void;
  onSubtitlesTextChange: (val: string) => void;
  onTitleChange: (val: string) => void;
  onTagInputChange: (val: string) => void;
  onAddTag: () => void;
  onRemoveTag: (tag: string) => void;
}

/** 制作与发布左侧栏：主素材/配音分片上传与素材库选取、烧录字幕、发布标题与话题标签编辑 */
export const ShortOpsUploadCard: React.FC<ShortOpsUploadCardProps> = ({
  sourceAssetId, renderedAssetId, sourceFilename, uploading, uploadProgress,
  voiceAssetId, voiceFilename, uploadingVoice, autoSubtitles, subtitlesText,
  rendering, renderTaskId, renderProgress, renderStage,
  title, tags, tagInput,
  onFileChange, onSelectSourceAsset, onVoiceChange, onSelectVoiceAsset, onClearVoice,
  onAutoSubtitlesChange, onSubtitlesTextChange,
  onTitleChange, onTagInputChange, onAddTag, onRemoveTag,
}) => {
  const [libraryPicker, setLibraryPicker] = useState<'source' | 'voice' | null>(null);
  const [downloadingRendered, setDownloadingRendered] = useState(false);

  const handleDownloadRenderedMp4 = async () => {
    if (!renderedAssetId || downloadingRendered) return;
    setDownloadingRendered(true);
    const dlUrl = `/api/v1/assets/${encodeURIComponent(renderedAssetId)}/download`;
    try {
      const token = getAuthToken();
      const resp = await fetch(dlUrl, {
        credentials: 'same-origin',
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
      const blob = await resp.blob();
      const objectUrl = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = objectUrl;
      const safeName = (title.trim() || `short_ops_${renderedAssetId}`).replace(/[^\u4e00-\u9fa5\w-]+/g, '_');
      a.download = `${safeName}.mp4`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.setTimeout(() => URL.revokeObjectURL(objectUrl), 2000);
    } catch {
      window.open(dlUrl, '_blank', 'noopener,noreferrer');
    } finally {
      setDownloadingRendered(false);
    }
  };

  return (
  <div className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-7">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h3 className="text-sm font-semibold text-[var(--text-primary)]">1. 素材上传、配音与烧录字幕配置</h3>
      {renderedAssetId && (
        <span className="rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 font-mono text-[11px] text-[var(--status-ok)]">
          真实成片就绪：{renderedAssetId}
        </span>
      )}
    </div>

    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
      <div className="flex flex-col justify-between rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-4 py-4 text-center">
        <label className="flex cursor-pointer flex-col items-center justify-center transition-colors hover:text-[var(--accent)]">
          <Upload className="h-5 w-5 text-[var(--accent)]" />
          <span className="mt-1.5 text-xs font-medium text-[var(--text-primary)]">
            {sourceFilename ? `主素材：${sourceFilename}` : '上传视频/图片主素材（10MB 分片）'}
          </span>
          <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">MP4 / MOV / WebM，建议 9:16 竖屏</span>
          <input type="file" accept="video/*,image/*" onChange={onFileChange} className="hidden" />
        </label>
        <button
          type="button"
          onClick={() => setLibraryPicker((prev) => (prev === 'source' ? null : 'source'))}
          className="mt-2.5 inline-flex items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
        >
          <FolderOpen className="h-3 w-3" />
          <span>{libraryPicker === 'source' ? '收起主素材库' : '从素材库选取主素材（可预览）'}</span>
        </button>
      </div>

      <div className="flex flex-col justify-between rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-4 text-center">
        <label className="flex cursor-pointer flex-col items-center justify-center">
          {uploadingVoice ? <Loader2 className="h-5 w-5 animate-spin text-[var(--accent)]" /> : <Mic className="h-5 w-5 text-[var(--status-ok)]" />}
          <span className="mt-1.5 text-xs font-medium text-[var(--text-primary)]">
            {voiceFilename ? `配音：${voiceFilename}` : '可选上传配音资产（用于混音/替换原声）'}
          </span>
          <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">MP3 / WAV / M4A，匹配右侧混音策略</span>
          <input type="file" accept="audio/*" onChange={onVoiceChange} className="hidden" />
        </label>
        <div className="mt-2.5 flex items-center justify-center gap-2">
          <button
            type="button"
            onClick={() => setLibraryPicker((prev) => (prev === 'voice' ? null : 'voice'))}
            className="inline-flex items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
          >
            <FolderOpen className="h-3 w-3" />
            <span>{libraryPicker === 'voice' ? '收起音频库' : '从素材库选配音（可试听）'}</span>
          </button>
          {voiceFilename && (
            <button
              type="button"
              onClick={onClearVoice}
              className="inline-flex items-center justify-center gap-1 text-[11px] text-[var(--status-err)] hover:underline"
            >
              <Trash2 className="h-3 w-3" />移除
            </button>
          )}
        </div>
      </div>
    </div>

    {libraryPicker === 'source' && (
      <AssetLibraryPicker
        category="all"
        selectedId={sourceAssetId || null}
        onSelect={(asset) => {
          onSelectSourceAsset(asset);
          setLibraryPicker(null);
        }}
        gridClassName="grid-cols-2 sm:grid-cols-3"
        maxHeightClass="max-h-56"
        emptyText="素材库暂无视频或图片，请先本地上传"
      />
    )}

    {libraryPicker === 'voice' && (
      <AssetLibraryPicker
        category="audio"
        selectedId={voiceAssetId || null}
        onSelect={(asset) => {
          onSelectVoiceAsset(asset);
          setLibraryPicker(null);
        }}
        gridClassName="grid-cols-2 sm:grid-cols-3"
        maxHeightClass="max-h-48"
        emptyText="素材库暂无音频，请先本地上传"
      />
    )}

    {uploading && uploadProgress && (
      <div className="space-y-1">
        <div className="flex justify-between text-[11px] text-[var(--text-secondary)]">
          <span>分片上传中（{uploadProgress.completedChunks}/{uploadProgress.totalChunks} 片）</span>
          <span className="font-mono">{uploadProgress.percent}%</span>
        </div>
        <div className="h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]">
          <div className="h-full bg-[var(--accent)] transition-all" style={{ width: `${uploadProgress.percent}%` }} />
        </div>
      </div>
    )}

    {rendering && (
      <div className="space-y-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3 text-xs text-[var(--accent)]">
        <div className="flex items-center justify-between gap-2">
          <span className="inline-flex items-center gap-1.5 font-medium">
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
            <span>{renderStage || '正在合成 9:16 竖屏成片...'}</span>
          </span>
          <span className="font-mono">{renderProgress}%</span>
        </div>
        {renderTaskId && <div className="font-mono text-[10px] opacity-80">渲染任务 ID: {renderTaskId}（完成后自动回填真实成片资产 ID）</div>}
        <div className="h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]">
          <div className="h-full bg-[var(--accent)] transition-all" style={{ width: `${Math.max(5, renderProgress)}%` }} />
        </div>
      </div>
    )}

    {renderedAssetId && (
      <div className="space-y-2 overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2.5">
        <video
          src={`/api/v1/assets/${encodeURIComponent(renderedAssetId)}/download?inline=1`}
          controls
          playsInline
          preload="metadata"
          className="max-h-60 w-full rounded-lg object-contain"
        />
        <div className="flex flex-wrap items-center justify-end gap-2">
          <button
            type="button"
            disabled={downloadingRendered}
            onClick={() => void handleDownloadRenderedMp4()}
            className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60"
          >
            <Download className="h-3.5 w-3.5" />
            <span>{downloadingRendered ? '正在下载...' : '下载 MP4'}</span>
          </button>
          <a
            href={`/api/v1/assets/${encodeURIComponent(renderedAssetId)}/download?inline=1`}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <ExternalLink className="h-3.5 w-3.5" />
            <span>新窗口打开</span>
          </a>
        </div>
      </div>
    )}

    <div>
      <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
        <label className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--text-secondary)]">
          <Subtitles className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>烧录字幕文本（每行一句，留空时可走自动 ASR）</span>
        </label>
        <label className="inline-flex items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
          <input
            type="checkbox"
            checked={autoSubtitles}
            onChange={(e) => onAutoSubtitlesChange(e.target.checked)}
            className="accent-[var(--accent)]"
          />
          <span>无手写字幕时自动 ASR 抽字幕</span>
        </label>
      </div>
      <textarea
        rows={3}
        value={subtitlesText}
        onChange={(e) => onSubtitlesTextChange(e.target.value)}
        placeholder={'可选输入逐行烧录字幕，例如：\n3 分钟搭建企业微信 AI 智能客服\n支持自动回复与人工无缝接管'}
        className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed"
      />
    </div>

    <div>
      <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">发布标题</label>
      <input
        type="text" value={title} onChange={(e) => onTitleChange(e.target.value)}
        placeholder="例如：企业微信 AI 客服 3 分钟极速部署指南"
        className="studio-input w-full rounded-xl px-3 py-2 text-xs"
      />
    </div>

    <div>
      <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">话题标签（Hashtags）</label>
      <div className="mb-2 flex flex-wrap gap-1.5">
        {tags.map((tag) => (
          <span key={tag} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-xs text-[var(--accent)]">
            <span>#{tag}</span>
            <button type="button" onClick={() => onRemoveTag(tag)} aria-label={`移除 ${tag}`}><X className="h-3 w-3" /></button>
          </span>
        ))}
      </div>
      <div className="flex gap-2">
        <input
          type="text" value={tagInput} onChange={(e) => onTagInputChange(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && (e.preventDefault(), onAddTag())}
          placeholder="输入话题后按回车添加..."
          className="studio-input flex-1 rounded-xl px-3 py-1.5 text-xs"
        />
        <button type="button" onClick={onAddTag} className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--text-primary)]">
          <Plus className="h-3.5 w-3.5" />添加
        </button>
      </div>
    </div>
  </div>
  );
};
