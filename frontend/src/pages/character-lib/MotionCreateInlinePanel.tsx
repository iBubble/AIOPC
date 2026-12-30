import React, { useRef, useState } from 'react';
import { FolderOpen, Loader2, UploadCloud, Wand2 } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { uploadFileChunked, type UploadProgress } from '@/lib/uploader';

interface MotionCreateInlinePanelProps {
  onCreated: () => void;
}

/** 视频模板库 · 子页 2：页内嵌入式「从视频制作白模/深度模板」 */
export const MotionCreateInlinePanel: React.FC<MotionCreateInlinePanelProps> = ({ onCreated }) => {
  const [name, setName] = useState('');
  const [templateType, setTemplateType] = useState<'white_model' | 'depth'>('white_model');
  const [longSide, setLongSide] = useState<512 | 768>(512);
  const [windowSec, setWindowSec] = useState<5 | 8>(5);
  const [assetId, setAssetId] = useState('');
  const [filename, setFilename] = useState('');
  const [uploadProg, setUploadProg] = useState<UploadProgress | null>(null);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const handleUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setMsg(null);
    try {
      const asset = await uploadFileChunked({ file, category: 'motion_source', onProgress: setUploadProg });
      setAssetId(asset.id);
      setFilename(asset.filename || file.name);
      if (!name) setName(file.name.replace(/\.[^.]+$/, ''));
    } catch (err) {
      setMsg({ ok: false, text: err instanceof Error ? err.message : '原片上传失败' });
    } finally {
      setUploading(false);
      if (inputRef.current) inputRef.current.value = '';
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!assetId) return setMsg({ ok: false, text: '请先上传或从素材库选择彩色动作原片' });
    setSubmitting(true);
    setMsg(null);
    try {
      await api.post('/api/v1/motion-templates/from-video', {
        name: name.trim() || filename,
        video_asset_id: assetId,
        template_type: templateType,
        long_side: longSide,
        window_sec: windowSec,
      });
      setName('');
      setAssetId('');
      setFilename('');
      setUploadProg(null);
      setMsg({ ok: true, text: '白模提取任务已加入队列，完成后可在下方队列验收并保存到「我的模板」。' });
      onCreated();
    } catch (err) {
      setMsg({ ok: false, text: err instanceof Error ? err.message : '提交提取任务失败' });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={handleSubmit} className="studio-card space-y-4 rounded-2xl p-5">
      <div>
        <h3 className="text-sm font-semibold text-[var(--text-primary)]">从彩色原片制作动作白模 / 深度模板</h3>
        <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
          支持 MP4 / MOV / MKV / WebM / AVI。提取完成后请对照原片核对动作、肢体与切点，勾选验收后正式入库。
        </p>
      </div>

      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder="模板名称（多段或留空时沿用原文件名）" className="studio-input rounded-xl px-3 py-2 text-xs" />
        <div className="grid grid-cols-2 gap-2">
          {([['white_model', '人体白模模板'], ['depth', '黑白深度模板']] as const).map(([k, lbl]) => (
            <button key={k} type="button" onClick={() => setTemplateType(k)} className={`rounded-xl border py-2 text-xs font-medium ${templateType === k ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{lbl}</button>
          ))}
        </div>
      </div>

      <div className="rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-4 text-center">
        <input ref={inputRef} type="file" accept="video/*" onChange={handleUpload} className="hidden" />
        <UploadCloud className="mx-auto h-6 w-6 text-[var(--accent)]" />
        <p className="mt-1 text-xs text-[var(--text-secondary)]">{filename ? `已选原片：${filename}` : '上传已获授权的彩色动作原片（自动 10MB 分片续传）'}</p>
        <div className="mt-2.5 flex flex-wrap items-center justify-center gap-2">
          <button type="button" disabled={uploading} onClick={() => inputRef.current?.click()} className="rounded-lg bg-[var(--accent)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] disabled:opacity-50">
            {uploading ? '上传中...' : '选择本地视频'}
          </button>
          <button type="button" onClick={() => setPickerOpen(true)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent)]">
            <FolderOpen className="h-3.5 w-3.5" /> 从素材库选择
          </button>
        </div>
        {uploadProg && <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]"><div className="h-full bg-[var(--accent)]" style={{ width: `${uploadProg.percent}%` }} /></div>}
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">处理长边分辨率</span>
          <div className="grid grid-cols-2 gap-2">
            {([512, 768] as const).map((sz) => (
              <button key={sz} type="button" onClick={() => setLongSide(sz)} className={`rounded-lg border py-1.5 font-mono text-xs ${longSide === sz ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{sz}px {sz === 512 ? '预览' : '标准'}</button>
            ))}
          </div>
        </div>
        <div className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">分段窗口设置</span>
          <div className="grid grid-cols-2 gap-2">
            {([5, 8] as const).map((sec) => (
              <button key={sec} type="button" onClick={() => setWindowSec(sec)} className={`rounded-lg border py-1.5 font-mono text-xs ${windowSec === sec ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{sec} 秒窗口</button>
            ))}
          </div>
        </div>
      </div>

      {msg && (
        <div className={`rounded-xl px-3.5 py-2 text-xs ${msg.ok ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
          {msg.text}
        </div>
      )}

      <button type="submit" disabled={submitting || uploading || !assetId} className="inline-flex items-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-45">
        {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Wand2 className="h-3.5 w-3.5" />}
        <span>开始制作白模</span>
        <PointsCostBadge pricingKey="character_lib" variant="on-accent" />
      </button>

      <AssetLibraryPickerModal open={pickerOpen} title="从素材库选择动作原片" category="video" selectedId={assetId || null} onClose={() => setPickerOpen(false)} onSelect={(a) => { setAssetId(a.id); setFilename(a.filename || a.id); if (!name) setName((a.filename || a.id).replace(/\.[^.]+$/, '')); }} />
    </form>
  );
};
