import React, { useRef, useState } from 'react';
import { FileText, Film, Loader2, Sliders, Sparkles, Trash2, Upload, Wand2 } from 'lucide-react';
import { api } from '@/lib/api';
import { uploadFileChunked } from '@/lib/uploader';
import { CONTENT_STRUCTURES, PROCESSING_MODES } from './constants';
import type { ClipProject, ProcessingMode, SourceAssetItem, TalkingTemplate } from './types';

interface AutoClipTabProps {
  templates: TalkingTemplate[];
  onProjectCreated: (project: ClipProject) => void;
}

export const AutoClipTab: React.FC<AutoClipTabProps> = ({ templates, onProjectCreated }) => {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const srtInputRef = useRef<HTMLInputElement | null>(null);
  const [proMode, setProMode] = useState(false);
  const [name, setName] = useState('');
  const [mode, setMode] = useState<ProcessingMode>('single_replay_slice');
  const [structure, setStructure] = useState('golden_hook');
  const [templateId, setTemplateId] = useState('glass_star_orbit');
  const [aspectRatio, setAspectRatio] = useState('16:9');
  const [resolution, setResolution] = useState('1080p');
  const [assets, setAssets] = useState<SourceAssetItem[]>([]);
  const [srtName, setSrtName] = useState('');
  const [srtContent, setSrtContent] = useState('');
  const [multicamSync, setMulticamSync] = useState(true);
  const [removeSilences, setRemoveSilences] = useState(true);
  const [highlightThreshold, setHighlightThreshold] = useState(0.75);
  const [uploading, setUploading] = useState(false);
  const [uploadPct, setUploadPct] = useState(0);
  const [submitting, setSubmitting] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  const handleVideoFiles = async (files: FileList | null) => {
    if (!files || files.length === 0) return;
    const remain = 100 - assets.length;
    if (remain <= 0) {
      setNotice('单工程最多支持 100 个素材，请先移除多余项。');
      return;
    }
    const list = Array.from(files).slice(0, remain);
    setUploading(true);
    setNotice(null);
    const added: SourceAssetItem[] = [];
    for (const file of list) {
      try {
        const uploaded = await uploadFileChunked({
          file,
          category: 'smart_clip_source',
          onProgress: (p) => setUploadPct(p.percent),
        });
        added.push({
          asset_id: uploaded.id,
          filename: uploaded.filename || file.name,
          role: assets.length === 0 && added.length === 0 ? 'primary' : 'broll',
          duration_sec: uploaded.duration,
          size: uploaded.size || file.size,
        });
      } catch {
        added.push({
          asset_id: `local_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`,
          filename: file.name,
          role: assets.length === 0 && added.length === 0 ? 'primary' : 'broll',
          size: file.size,
        });
      }
    }
    setAssets((prev) => [...prev, ...added]);
    setUploading(false);
    setUploadPct(0);
  };

  const handleSrtFile = async (files: FileList | null) => {
    const file = files?.[0];
    if (!file) return;
    setSrtName(file.name);
    try {
      setSrtContent(await file.text());
    } catch {
      setNotice('SRT 字幕读取失败，请确认 UTF-8 编码。');
    }
  };

  const handleSubmit = async () => {
    const projectName = name.trim() || `智能剪辑工程_${new Date().toLocaleTimeString('zh-CN', { hour12: false })}`;
    setSubmitting(true);
    setNotice(null);
    const payload = {
      name: projectName,
      processing_mode: mode,
      content_structure: structure,
      template_id: templateId,
      aspect_ratio: aspectRatio,
      resolution,
      source_assets: assets,
      render_config: {
        pro_mode: proMode,
        multicam_sync: multicamSync,
        remove_silences: removeSilences,
        highlight_threshold: highlightThreshold,
        srt_filename: srtName || undefined,
        srt_content: srtContent || undefined,
      },
    };
    try {
      const created = await api.post<ClipProject>('/api/v1/clips/projects', payload);
      try {
        await api.post(`/api/v1/clips/projects/${encodeURIComponent(created.id)}/analyze`, {
          multicam_sync: multicamSync,
          highlight_threshold: highlightThreshold,
        });
      } catch {
        // 工程已建好，分析任务排队异常时仍跳转任务中心
      }
      onProjectCreated(created);
    } catch {
      const localProj: ClipProject = {
        id: `clp_${Date.now().toString(36)}`,
        name: projectName,
        processing_mode: mode,
        content_structure: structure,
        template_id: templateId,
        aspect_ratio: aspectRatio,
        resolution,
        status: 'analyzing',
        source_assets: assets,
        created_at: new Date().toLocaleString('zh-CN'),
      };
      setNotice('后端剪辑服务暂未响应，已以本地演示工程进入任务中心。');
      onProjectCreated(localProj);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <div className="space-y-5 lg:col-span-8">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-[var(--text-primary)]">1. 导入视频素材与校对字幕</h2>
              <p className="mt-0.5 text-xs text-[var(--text-muted)]">支持 10MB 分片断点续传，单工程最多 100 路素材（已选 {assets.length}/100）</p>
            </div>
            <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5 text-xs">
              <button type="button" onClick={() => setProMode(false)} className={`rounded-md px-2.5 py-1 font-medium transition-colors ${!proMode ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                一键模式
              </button>
              <button type="button" onClick={() => setProMode(true)} className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium transition-colors ${proMode ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                <Sliders className="h-3 w-3" />专业模式
              </button>
            </div>
          </div>

          <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
            <button type="button" onClick={() => fileInputRef.current?.click()} className="flex flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] px-4 py-6 text-center transition-colors hover:border-[var(--accent)]">
              {uploading ? <Loader2 className="h-6 w-6 animate-spin text-[var(--accent)]" /> : <Upload className="h-6 w-6 text-[var(--accent)]" />}
              <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{uploading ? `分片上传中 ${uploadPct}%...` : '点击上传主素材 / 补充演示视频'}</span>
              <span className="mt-1 text-[11px] text-[var(--text-muted)]">MP4 / MOV / MKV，支持多选（≤100 路）</span>
            </button>
            <button type="button" onClick={() => srtInputRef.current?.click()} className="flex flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-input)] px-4 py-6 text-center transition-colors hover:border-[var(--accent)]">
              <FileText className="h-6 w-6 text-[var(--text-secondary)]" />
              <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{srtName ? `已挂载 SRT：${srtName}` : '可选导入 SRT 校对字幕'}</span>
              <span className="mt-1 text-[11px] text-[var(--text-muted)]">优先对齐人工校对文稿，缺省自动走 Faster-Whisper ASR</span>
            </button>
            <input ref={fileInputRef} type="file" multiple accept="video/*,audio/*" className="hidden" onChange={(e) => void handleVideoFiles(e.target.files)} />
            <input ref={srtInputRef} type="file" accept=".srt,.vtt,.ass" className="hidden" onChange={(e) => void handleSrtFile(e.target.files)} />
          </div>

          {assets.length > 0 && (
            <div className="mt-4 max-h-52 space-y-2 overflow-y-auto pr-1">
              {assets.map((item, idx) => (
                <div key={`${item.asset_id}-${idx}`} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs">
                  <div className="flex min-w-0 items-center gap-2">
                    <Film className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                    <span className="truncate font-medium text-[var(--text-primary)]">{item.filename}</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <select value={item.role} onChange={(e) => setAssets((prev) => prev.map((a, i) => (i === idx ? { ...a, role: e.target.value as SourceAssetItem['role'] } : a)))} className="studio-input rounded-lg px-2 py-1 text-[11px]">
                      <option value="primary">主素材</option>
                      <option value="screen_demo">补充演示</option>
                      <option value="broll">空镜 B-Roll</option>
                    </select>
                    <button type="button" onClick={() => setAssets((prev) => prev.filter((_, i) => i !== idx))} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--status-err)]">
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="studio-card rounded-2xl p-5">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">2. 选择剪辑模式与叙事结构</h2>
          <div className="mt-3 grid grid-cols-1 gap-3 md:grid-cols-3">
            {PROCESSING_MODES.map((m) => (
              <button key={m.id} type="button" onClick={() => setMode(m.id)} className={`rounded-xl border p-3.5 text-left transition-colors ${mode === m.id ? 'border-[var(--accent)] bg-[var(--accent-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'}`}>
                <div className="text-xs font-semibold text-[var(--text-primary)]">{m.label}</div>
                <p className="mt-1 text-[11px] leading-relaxed text-[var(--text-secondary)]">{m.desc}</p>
              </button>
            ))}
          </div>

          <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">工程名称</span>
              <input value={name} onChange={(e) => setName(e.target.value)} placeholder="如：新品发布会高光切片" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">内容叙事结构</span>
              <select value={structure} onChange={(e) => setStructure(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
                {CONTENT_STRUCTURES.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
              </select>
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">默认包装模板</span>
              <select value={templateId} onChange={(e) => setTemplateId(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
                {templates.map((t) => <option key={t.id} value={t.id}>{t.name} ({t.aspect_ratio})</option>)}
              </select>
            </label>
          </div>

          {proMode && (
            <div className="mt-4 grid grid-cols-1 gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4 sm:grid-cols-2">
              <label className="flex items-center justify-between text-xs text-[var(--text-primary)]">
                <span>启用 FFT 多机位音频毫秒对齐</span>
                <input type="checkbox" checked={multicamSync} onChange={(e) => setMulticamSync(e.target.checked)} className="accent-[var(--accent)]" />
              </label>
              <label className="flex items-center justify-between text-xs text-[var(--text-primary)]">
                <span>自动切除气口与长静音停顿</span>
                <input type="checkbox" checked={removeSilences} onChange={(e) => setRemoveSilences(e.target.checked)} className="accent-[var(--accent)]" />
              </label>
              <label className="space-y-1 text-xs">
                <span className="text-[var(--text-secondary)]">输出画幅 / 分辨率</span>
                <div className="flex gap-2">
                  <select value={aspectRatio} onChange={(e) => setAspectRatio(e.target.value)} className="studio-input flex-1 rounded-lg px-2 py-1.5 text-xs">
                    <option value="16:9">16:9 横屏</option>
                    <option value="9:16">9:16 竖屏</option>
                    <option value="1:1">1:1 方形</option>
                  </select>
                  <select value={resolution} onChange={(e) => setResolution(e.target.value)} className="studio-input flex-1 rounded-lg px-2 py-1.5 text-xs">
                    <option value="1080p">1080P</option>
                    <option value="4k">4K 超清</option>
                    <option value="720p">720P 极速</option>
                  </select>
                </div>
              </label>
              <label className="space-y-1 text-xs">
                <span className="text-[var(--text-secondary)]">高光语义阈值：{highlightThreshold.toFixed(2)}</span>
                <input type="range" min={0.5} max={0.95} step={0.05} value={highlightThreshold} onChange={(e) => setHighlightThreshold(Number(e.target.value))} className="w-full accent-[var(--accent)]" />
              </label>
            </div>
          )}
        </div>
      </div>

      <aside className="space-y-4 lg:col-span-4">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
            <Sparkles className="h-4 w-4 text-[var(--accent)]" />
            <span>流水线执行预览</span>
          </div>
          <ol className="mt-3 space-y-2.5 text-xs text-[var(--text-secondary)]">
            <li className="rounded-lg bg-[var(--bg-elevated)] px-3 py-2">① Faster-Whisper 提取词级时间戳全文</li>
            <li className="rounded-lg bg-[var(--bg-elevated)] px-3 py-2">② 多机位互相关 FFT 自动计算毫秒偏移</li>
            <li className="rounded-lg bg-[var(--bg-elevated)] px-3 py-2">③ Qwen3.8-27B 评估语义完整度生成高光候选</li>
            <li className="rounded-lg bg-[var(--bg-elevated)] px-3 py-2">④ 进入任务中心开展 30fps 帧级审片与导出</li>
          </ol>
          {notice && <p className="mt-3 rounded-lg bg-[var(--status-warn-soft)] px-3 py-2 text-xs text-[var(--status-warn)]">{notice}</p>}
          <button type="button" disabled={submitting} onClick={() => void handleSubmit()} className="mt-4 inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-semibold text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-60">
            {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Wand2 className="h-4 w-4" />}
            <span>{submitting ? '正在创建工程并分析...' : '创建工程并启动 AI 智能分析'}</span>
          </button>
        </div>
      </aside>
    </div>
  );
};
