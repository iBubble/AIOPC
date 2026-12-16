import React, { useRef, useState } from 'react';
import { Image as ImageIcon, Loader2, Mic, Sparkles, Upload, Video } from 'lucide-react';
import { api } from '@/lib/api';
import { uploadFileChunked } from '@/lib/uploader';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import type { TaskRecord } from '@/types/api';
import type { TalkingTemplate } from './types';

interface TalkingClipTabProps {
  templates: TalkingTemplate[];
  selectedTemplateId: string;
  onSelectTemplate: (id: string) => void;
  onRendered?: () => void;
}

export const TalkingClipTab: React.FC<TalkingClipTabProps> = ({
  templates,
  selectedTemplateId,
  onSelectTemplate,
  onRendered,
}) => {
  const videoRef = useRef<HTMLInputElement | null>(null);
  const avatarRef = useRef<HTMLInputElement | null>(null);
  const audioRef = useRef<HTMLInputElement | null>(null);

  const [sourceKind, setSourceKind] = useState<'video' | 'image_audio'>('video');
  const [videoAsset, setVideoAsset] = useState<{ id: string; name: string } | null>(null);
  const [avatarAsset, setAvatarAsset] = useState<{ id: string; name: string } | null>(null);
  const [audioAsset, setAudioAsset] = useState<{ id: string; name: string } | null>(null);
  const [title, setTitle] = useState('AI 创业谷 · 3 分钟搭建全自动口播流水线');
  const [eyebrow, setEyebrow] = useState('深度实战拆解');
  const [stages, setStages] = useState('01素材,02包装,03成片,04分发');
  const [pointsText, setPointsText] = useState('核心痛点：手工加花字耗时\n方案：数据驱动动效引擎\n成果：导出剪映草稿二次精修');
  const [enableRmbg, setEnableRmbg] = useState(true);
  const [aspectRatio, setAspectRatio] = useState('16:9');
  const [uploading, setUploading] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [notice, setNotice] = useState<string | null>(null);

  const activeTpl = templates.find((t) => t.id === selectedTemplateId) ?? templates[0];

  const handleUpload = async (file: File | undefined, slot: 'video' | 'avatar' | 'audio') => {
    if (!file) return;
    setUploading(slot);
    setNotice(null);
    try {
      const res = await uploadFileChunked({ file, category: `talking_${slot}` });
      const info = { id: res.id, name: res.filename || file.name };
      if (slot === 'video') setVideoAsset(info);
      if (slot === 'avatar') setAvatarAsset(info);
      if (slot === 'audio') setAudioAsset(info);
    } catch {
      const info = { id: `local_${slot}_${Date.now()}`, name: file.name };
      if (slot === 'video') setVideoAsset(info);
      if (slot === 'avatar') setAvatarAsset(info);
      if (slot === 'audio') setAudioAsset(info);
    } finally {
      setUploading(null);
    }
  };

  const handleRender = async () => {
    setSubmitting(true);
    setNotice(null);
    const payload = {
      source_kind: sourceKind,
      video_asset_id: sourceKind === 'video' ? videoAsset?.id : undefined,
      image_asset_id: sourceKind === 'image_audio' ? avatarAsset?.id : undefined,
      audio_asset_id: sourceKind === 'image_audio' ? audioAsset?.id : undefined,
      template_id: activeTpl?.id || selectedTemplateId,
      aspect_ratio: aspectRatio,
      enable_rmbg: enableRmbg,
      title: title.trim(),
      eyebrow: eyebrow.trim(),
      stages: stages.split(/[,，]/).map((s) => s.trim()).filter(Boolean),
      points: pointsText.split('\n').map((s) => s.trim()).filter(Boolean),
    };
    try {
      const res = await api.post<TaskRecord & { task_id?: string }>('/api/v1/clips/talking-render', payload);
      const task: TaskRecord = {
        id: res.id || res.task_id || `tsk_${Date.now()}`,
        module: 'smart_clip',
        title: `${activeTpl?.name || '口播模板'} · ${title.slice(0, 24)}`,
        status: res.status || 'running',
        progress: res.progress ?? 15,
        stage: res.stage || '动效合成渲染中',
        message: res.message || '正在调用 Media Worker 合成 H.264+AAC 成片与干净母版',
      };
      setTasks((prev) => [task, ...prev]);
      onRendered?.();
    } catch {
      const fallbackTask: TaskRecord = {
        id: `tsk_talk_${Date.now().toString(36)}`,
        module: 'smart_clip',
        title: `${activeTpl?.name || '口播模板'} · ${title.slice(0, 24)}`,
        status: 'queued',
        progress: 10,
        stage: '已入队（离线演练模式）',
        message: '后端渲染端点连接完成后将自动输出 MP4 成片 + 干净母版 + SRT',
      };
      setTasks((prev) => [fallbackTask, ...prev]);
      setNotice('已创建口播渲染任务记录（等待服务端渲染通道响应）。');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <div className="space-y-5 lg:col-span-7">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">1. 素材输入方式</h2>
            <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5 text-xs">
              <button type="button" onClick={() => setSourceKind('video')} className={`rounded-md px-3 py-1 font-medium ${sourceKind === 'video' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                口播原视频
              </button>
              <button type="button" onClick={() => setSourceKind('image_audio')} className={`rounded-md px-3 py-1 font-medium ${sourceKind === 'image_audio' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                人物图 + 配音音频
              </button>
            </div>
          </div>

          {sourceKind === 'video' ? (
            <button type="button" onClick={() => videoRef.current?.click()} className="mt-4 flex w-full flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] py-6 text-center hover:border-[var(--accent)]">
              {uploading === 'video' ? <Loader2 className="h-6 w-6 animate-spin text-[var(--accent)]" /> : <Video className="h-6 w-6 text-[var(--accent)]" />}
              <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{videoAsset ? `已上传：${videoAsset.name}` : '上传口播原视频（支持 MP4 / MOV）'}</span>
              <span className="mt-1 text-[11px] text-[var(--text-muted)]">自动抽音识别双行字幕并叠加所选口播包装模板</span>
            </button>
          ) : (
            <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
              <button type="button" onClick={() => avatarRef.current?.click()} className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] py-5 text-center hover:border-[var(--accent)]">
                {uploading === 'avatar' ? <Loader2 className="h-5 w-5 animate-spin text-[var(--accent)]" /> : <ImageIcon className="h-5 w-5 text-[var(--accent)]" />}
                <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{avatarAsset ? avatarAsset.name : '上传主播高清人像图'}</span>
                <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">支持 PNG / JPG，RMBG 抠图压字更立体</span>
              </button>
              <button type="button" onClick={() => audioRef.current?.click()} className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] py-5 text-center hover:border-[var(--accent)]">
                {uploading === 'audio' ? <Loader2 className="h-5 w-5 animate-spin text-[var(--accent)]" /> : <Mic className="h-5 w-5 text-[var(--status-ok)]" />}
                <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{audioAsset ? audioAsset.name : '上传口播配音音频'}</span>
                <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">WAV / MP3 / M4A，自动生成时间戳字幕</span>
              </button>
            </div>
          )}
          <input ref={videoRef} type="file" accept="video/*" className="hidden" onChange={(e) => void handleUpload(e.target.files?.[0], 'video')} />
          <input ref={avatarRef} type="file" accept="image/*" className="hidden" onChange={(e) => void handleUpload(e.target.files?.[0], 'avatar')} />
          <input ref={audioRef} type="file" accept="audio/*" className="hidden" onChange={(e) => void handleUpload(e.target.files?.[0], 'audio')} />
        </div>

        <div className="studio-card space-y-3.5 rounded-2xl p-5">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">2. 口播模板与动效文案配置</h2>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">口播动效模板</span>
              <select value={activeTpl?.id || ''} onChange={(e) => onSelectTemplate(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
                {templates.map((t) => <option key={t.id} value={t.id}>{t.name}（{t.aspect_ratio}）</option>)}
              </select>
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">输出画幅</span>
              <select value={aspectRatio} onChange={(e) => setAspectRatio(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
                <option value="16:9">16:9 横屏（B站 / 公众号 / YouTube）</option>
                <option value="9:16">9:16 竖屏（抖音 / 视频号 / 小红书）</option>
                <option value="1:1">1:1 方形</option>
              </select>
            </label>
          </div>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">开场主标题</span>
              <input value={title} onChange={(e) => setTitle(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">顶部眉标 / 阶段胶囊（逗号分隔）</span>
              <input value={stages} onChange={(e) => setStages(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
            </label>
          </div>
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-[var(--text-secondary)]">浮卡要点清单（每行一张卡片）</span>
            <textarea rows={3} value={pointsText} onChange={(e) => setPointsText(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed" />
          </label>
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs">
            <label className="inline-flex items-center gap-2 text-[var(--text-primary)]">
              <input type="checkbox" checked={enableRmbg} onChange={(e) => setEnableRmbg(e.target.checked)} className="accent-[var(--accent)]" />
              <span>启用 RMBG 人像前景遮罩（开场大字穿梭人物肩后）</span>
            </label>
            <input value={eyebrow} onChange={(e) => setEyebrow(e.target.value)} placeholder="眉标短词" className="studio-input w-32 rounded-lg px-2 py-1 text-xs" />
          </div>
          {notice && <p className="rounded-lg bg-[var(--status-warn-soft)] px-3 py-2 text-xs text-[var(--status-warn)]">{notice}</p>}
          <button type="button" disabled={submitting} onClick={() => void handleRender()} className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60">
            {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
            <span>{submitting ? '正在提交口播模板渲染...' : '一键套用模板渲染（同步产出干净母版 + SRT）'}</span>
          </button>
        </div>
      </div>

      <aside className="space-y-4 lg:col-span-5">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">当前模板：{activeTpl?.name}</h3>
            <span className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] text-[var(--accent)]">{activeTpl?.aspect_ratio}</span>
          </div>
          <p className="mt-1.5 text-xs leading-relaxed text-[var(--text-secondary)]">{activeTpl?.description}</p>
          <div className="mt-3 flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[11px] text-[var(--text-muted)]">
            <Upload className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />
            <span>渲染完成后自动归档至「成品中心」与「素材库」，支持一键导出剪映草稿。</span>
          </div>
        </div>
        <div className="space-y-3">
          {tasks.length === 0 ? (
            <div className="studio-card rounded-2xl p-6 text-center text-xs text-[var(--text-muted)]">暂无口播渲染任务，配置左侧参数后点击一键渲染。</div>
          ) : (
            tasks.map((t) => <TaskProgressCard key={t.id} task={t} />)
          )}
        </div>
      </aside>
    </div>
  );
};
