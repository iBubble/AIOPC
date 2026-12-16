import React from 'react';
import { Plus, Upload, X } from 'lucide-react';
import type { UploadProgress } from '@/lib/uploader';

interface ShortOpsUploadCardProps {
  renderedAssetId: string;
  sourceFilename: string;
  uploading: boolean;
  uploadProgress: UploadProgress | null;
  title: string;
  tags: string[];
  tagInput: string;
  onFileChange: (e: React.ChangeEvent<HTMLInputElement>) => void;
  onTitleChange: (val: string) => void;
  onTagInputChange: (val: string) => void;
  onAddTag: () => void;
  onRemoveTag: (tag: string) => void;
}

/** 制作与发布左侧栏：视频素材分片上传、发布标题与话题标签编辑 */
export const ShortOpsUploadCard: React.FC<ShortOpsUploadCardProps> = ({
  renderedAssetId, sourceFilename, uploading, uploadProgress,
  title, tags, tagInput, onFileChange, onTitleChange, onTagInputChange, onAddTag, onRemoveTag,
}) => (
  <div className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-7">
    <div className="flex items-center justify-between">
      <h3 className="text-sm font-semibold text-[var(--text-primary)]">1. 素材上传与文案配置</h3>
      {renderedAssetId && (
        <span className="rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 font-mono text-[11px] text-[var(--status-ok)]">
          成片就绪：{renderedAssetId}
        </span>
      )}
    </div>

    <label className="flex cursor-pointer flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-4 py-5 text-center transition-colors hover:border-[var(--accent)]">
      <Upload className="h-5 w-5 text-[var(--accent)]" />
      <span className="mt-1.5 text-xs font-medium text-[var(--text-primary)]">
        {sourceFilename ? `已选素材：${sourceFilename}` : '点击选择视频素材（支持 10MB 分片上传与断点续传）'}
      </span>
      <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">支持 MP4 / MOV / WebM，建议 9:16 竖屏原始素材</span>
      <input type="file" accept="video/*" onChange={onFileChange} className="hidden" />
    </label>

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
