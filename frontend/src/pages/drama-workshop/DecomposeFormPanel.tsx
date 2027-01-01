import React, { useState } from 'react';
import { FolderOpen, Link2, Sparkles, Upload } from 'lucide-react';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { uploadFileChunked } from '@/lib/uploader';
import type { DramaInputType, DramaProjectDetail } from './types';
import { submitDramaDecompose } from './api';

interface DecomposeFormPanelProps {
  onProjectCreated: (project: DramaProjectDetail) => void;
}

/**
 * 短剧导入与拆解提交面板：本地短剧上传（10MB 分片）/ 短剧链接粘贴 + 3–30s 单段时长滑块
 */
export const DecomposeFormPanel: React.FC<DecomposeFormPanelProps> = ({ onProjectCreated }) => {
  const [inputType, setInputType] = useState<DramaInputType>('local_video');
  const [sourceChannel, setSourceChannel] = useState<'upload' | 'library'>('upload');
  const [title, setTitle] = useState('');
  const [videoUrl, setVideoUrl] = useState('');
  const [fileName, setFileName] = useState('');
  const [assetId, setAssetId] = useState<string | undefined>(undefined);
  const [uploadPct, setUploadPct] = useState(0);
  const [uploading, setUploading] = useState(false);
  const [targetSegSec, setTargetSegSec] = useState<number>(8);
  const [submitting, setSubmitting] = useState(false);
  const [hint, setHint] = useState<{ ok: boolean; text: string } | null>(null);

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setHint(null);
    try {
      const asset = await uploadFileChunked({
        file,
        category: 'drama_source',
        onProgress: (p) => setUploadPct(p.percent),
      });
      setAssetId(asset.id);
      setFileName(asset.filename || file.name);
      if (!title.trim()) setTitle(file.name.replace(/\.[^.]+$/, ''));
      setHint({ ok: true, text: `短剧视频「${file.name}」上传完成，可点击开始拆解。` });
    } catch (err) {
      setAssetId(undefined);
      setHint({ ok: false, text: err instanceof Error ? err.message : '短剧视频分片上传失败，请检查登录状态后重试' });
    } finally {
      setUploading(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (inputType === 'local_video' && !assetId) {
      setHint({ ok: false, text: '请先上传本地短剧视频文件，再启动智能拆解。' });
      return;
    }
    if (inputType === 'video_url' && !videoUrl.trim()) {
      setHint({ ok: false, text: '请粘贴有效的短剧视频直链或分享链接。' });
      return;
    }
    setSubmitting(true);
    setHint(null);
    try {
      const project = await submitDramaDecompose({
        title: title.trim() || (inputType === 'local_video' ? fileName || '本地短剧拆解工程' : '短剧链接拆解工程'),
        input_type: inputType,
        source_asset_id: inputType === 'local_video' ? assetId : undefined,
        source_url: inputType === 'video_url' ? videoUrl.trim() : undefined,
        target_segment_sec: targetSegSec,
      });
      onProjectCreated(project);
      setTitle('');
      setVideoUrl('');
      setFileName('');
      setAssetId(undefined);
      setUploadPct(0);
      setTargetSegSec(8);
      setHint({
        ok: true,
        text: `工程「${project.title}」拆解任务已提交（状态：${project.status}），输入已重置，正在实时解析导演思维与逐镜分镜...`,
      });
    } catch (err) {
      setHint({ ok: false, text: err instanceof Error ? err.message : '提交短剧拆解失败，请检查视频链接或登录状态' });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={handleSubmit} className="studio-card rounded-2xl p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Sparkles className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">导入短剧并触发导演级拆解</h2>
        </div>

        <div className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-xs">
          <button
            type="button"
            onClick={() => { setInputType('local_video'); setSourceChannel('upload'); }}
            className={`inline-flex items-center gap-1 rounded-lg px-3 py-1 font-medium transition-colors ${
              inputType === 'local_video' && sourceChannel === 'upload' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
            }`}
          >
            <Upload className="h-3.5 w-3.5" />
            <span>本地短剧上传</span>
          </button>
          <button
            type="button"
            onClick={() => { setInputType('local_video'); setSourceChannel('library'); }}
            className={`inline-flex items-center gap-1 rounded-lg px-3 py-1 font-medium transition-colors ${
              inputType === 'local_video' && sourceChannel === 'library' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
            }`}
          >
            <FolderOpen className="h-3.5 w-3.5" />
            <span>从素材库选取</span>
          </button>
          <button
            type="button"
            onClick={() => setInputType('video_url')}
            className={`inline-flex items-center gap-1 rounded-lg px-3 py-1 font-medium transition-colors ${
              inputType === 'video_url' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
            }`}
          >
            <Link2 className="h-3.5 w-3.5" />
            <span>视频 URL (yt-dlp)</span>
          </button>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
        <div className="space-y-3 lg:col-span-5">
          <div>
            <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">拆解工程标题</label>
            <input
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="例如：豪门逆袭第 1 集 · 开篇黄金 30 秒"
              className="studio-input w-full rounded-xl px-3 py-2 text-xs"
            />
          </div>

          <div>
            <div className="mb-1 flex items-center justify-between text-xs">
              <span className="font-medium text-[var(--text-secondary)]">目标单段时长（3–30 秒）</span>
              <span className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-xs font-semibold text-[var(--accent)]">
                {targetSegSec} 秒 / 段
              </span>
            </div>
            <input
              type="range"
              min={3}
              max={30}
              step={1}
              value={targetSegSec}
              onChange={(e) => setTargetSegSec(Number(e.target.value))}
              aria-label="目标单段时长滑块"
              className="h-1.5 w-full cursor-pointer accent-[var(--accent)]"
            />
            <div className="mt-1 flex justify-between text-[10px] text-[var(--text-muted)]">
              <span>3s 快切</span>
              <span>{targetSegSec <= 10 ? '✓ 适配本地 H3 导演台单段直出' : '适合长镜叙事分段'}</span>
              <span>30s 长镜</span>
            </div>
            <div className="mt-2 flex flex-wrap gap-1.5">
              {[3, 5, 8, 10, 15, 30].map((sec) => (
                <button
                  key={sec}
                  type="button"
                  onClick={() => setTargetSegSec(sec)}
                  className={`rounded-md border px-2 py-0.5 font-mono text-[10px] transition-colors ${
                    targetSegSec === sec
                      ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-muted)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  {sec}s
                </button>
              ))}
            </div>
          </div>
        </div>

        <div className="flex flex-col justify-between gap-3 lg:col-span-7">
          {inputType === 'local_video' ? (
            sourceChannel === 'upload' ? (
              <label className="flex flex-1 cursor-pointer flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] p-4 text-center hover:border-[var(--accent)]">
                <Upload className="mb-1.5 h-5 w-5 text-[var(--accent)]" />
                <span className="text-xs font-medium text-[var(--text-primary)]">
                  {fileName || '点击选择本地短剧 MP4 / MOV（支持 10MB 断点分片上传）'}
                </span>
                <span className="mt-1 font-mono text-[11px] text-[var(--text-muted)]">
                  {uploading ? `正在上传分片 · ${uploadPct}%` : '自动抽取关键帧、台词节奏、人物三视图与 H3 分镜提示词'}
                </span>
                <input type="file" accept="video/*" onChange={handleFileChange} className="hidden" />
              </label>
            ) : (
              <AssetLibraryPicker
                category="video"
                selectedId={assetId ?? null}
                onSelect={(asset) => {
                  setAssetId(asset.id);
                  setFileName(asset.filename || asset.id);
                  if (!title.trim() && asset.filename) setTitle(asset.filename.replace(/\.[^.]+$/, ''));
                  setHint({ ok: true, text: `已从素材库选用短剧视频「${asset.filename || asset.id}」，可点击开始拆解。` });
                }}
                gridClassName="grid-cols-2 sm:grid-cols-3"
                maxHeightClass="max-h-52"
                emptyText="素材库暂无视频，请切回本地短剧上传"
              />
            )
          ) : (
            <div className="flex flex-1 flex-col justify-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <label className="text-xs font-medium text-[var(--text-secondary)]">
                  粘贴视频 URL（yt-dlp 安全解析：抖音 / 小红书 / B站 / YouTube / MP4 直链）
                </label>
                <span className="rounded-md bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--status-ok)]">
                  HTTP/HTTPS · 防 SSRF · ≤3600s · ≤500MB
                </span>
              </div>
              <input
                type="url"
                value={videoUrl}
                onChange={(e) => setVideoUrl(e.target.value)}
                placeholder="https://v.douyin.com/... 或 https://example.com/drama.mp4"
                className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs"
              />
              <p className="text-[11px] text-[var(--text-muted)]">
                后端通过 media-worker <code className="font-mono">yt-dlp</code> 安全下载抽帧（屏蔽内网与保留地址），并自动提取 ASR 台词与导演分镜。
              </p>
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className={`text-xs ${hint ? (hint.ok ? 'text-[var(--status-ok)]' : 'text-[var(--status-err)]') : 'text-[var(--text-secondary)]'}`}>
              {hint?.text || ''}
            </span>
            <button
              type="submit"
              disabled={submitting || uploading}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              <Sparkles className="h-3.5 w-3.5" />
              <span>{submitting ? 'AI 导演拆解中...' : '开始短剧智能拆解'}</span>
              <PointsCostBadge pricingKey="drama" variant="on-accent" />
            </button>
          </div>
        </div>
      </div>
    </form>
  );
};
