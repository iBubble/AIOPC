import React, { useState } from 'react';
import { api } from '@/lib/api';
import { uploadFileChunked, type UploadProgress } from '@/lib/uploader';
import { isGracefulFallbackError } from './demoData';
import { ShortOpsUploadCard } from './ShortOpsUploadCard';
import { ShortOpsPublishPanel } from './ShortOpsPublishPanel';
import type { AudioMixMode, NoticeState, OpsTemplate, PublishTask, SocialAccount } from './types';

interface ShortOpsStudioSubTabProps {
  templates: OpsTemplate[];
  accounts: SocialAccount[];
  selectedTemplateId: string;
  onSelectTemplate: (code: string) => void;
  onTaskCreated: (task: PublishTask) => void;
  onNotice: (n: NoticeState) => void;
}

/** 短视频运营 2.1：制作与发布主视图 */
export const ShortOpsStudioSubTab: React.FC<ShortOpsStudioSubTabProps> = ({
  templates, accounts, selectedTemplateId, onSelectTemplate, onTaskCreated, onNotice,
}) => {
  const [title, setTitle] = useState('');
  const [tagInput, setTagInput] = useState('');
  const [tags, setTags] = useState<string[]>(['AI效率', '短视频运营']);
  const [audioMix, setAudioMix] = useState<AudioMixMode>('duck_original');
  const [accountId, setAccountId] = useState(accounts[0]?.id ?? '');
  const [publishMode, setPublishMode] = useState<'now' | 'schedule'>('now');
  const [scheduleAt, setScheduleAt] = useState('');
  const [sourceAssetId, setSourceAssetId] = useState('');
  const [sourceFilename, setSourceFilename] = useState('');
  const [uploadProgress, setUploadProgress] = useState<UploadProgress | null>(null);
  const [uploading, setUploading] = useState(false);
  const [rendering, setRendering] = useState(false);
  const [renderedAssetId, setRenderedAssetId] = useState('');
  const [publishing, setPublishing] = useState(false);

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setSourceFilename(file.name);
    try {
      const asset = await uploadFileChunked({ file, category: 'short_ops', onProgress: setUploadProgress });
      setSourceAssetId(asset.id);
      onNotice({ tone: 'ok', text: `素材「${file.name}」分片上传完成（${asset.id}）` });
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        setSourceAssetId(`ast_local_${Date.now()}`);
        onNotice({ tone: 'warn', text: `上传接口暂未联机，已暂存本地素材引用：${file.name}` });
      } else {
        onNotice({ tone: 'err', text: err instanceof Error ? err.message : '素材上传失败' });
      }
    } finally {
      setUploading(false);
    }
  };

  const addTag = () => {
    const clean = tagInput.trim().replace(/^#/, '');
    if (clean && !tags.includes(clean)) setTags((prev) => [...prev, clean]);
    setTagInput('');
  };

  const handleRender = async () => {
    setRendering(true);
    try {
      const res = await api.post<{ rendered_asset_id?: string; asset_id?: string; task_id?: string }>(
        '/api/v1/ops/videos/render',
        { source_asset_id: sourceAssetId, template_id: selectedTemplateId, audio_mix_mode: audioMix, title, tags },
      );
      const outId = res.rendered_asset_id || res.asset_id || res.task_id || `rnd_${Date.now()}`;
      setRenderedAssetId(outId);
      onNotice({ tone: 'ok', text: `9:16 竖屏成片合成已提交（${outId}）` });
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        const mockId = `rnd_demo_${Date.now()}`;
        setRenderedAssetId(mockId);
        onNotice({ tone: 'warn', text: `渲染接口未联机，已模拟生成竖屏成片编号：${mockId}` });
      } else {
        onNotice({ tone: 'err', text: err instanceof Error ? err.message : '视频合成失败' });
      }
    } finally {
      setRendering(false);
    }
  };

  const handlePublish = async () => {
    if (!title.trim()) { onNotice({ tone: 'warn', text: '请先填写短视频发布标题' }); return; }
    const targetAcc = accounts.find((a) => a.id === accountId) ?? accounts[0];
    const platform = targetAcc?.platform ?? 'douyin';
    const sched = publishMode === 'schedule' && scheduleAt ? new Date(scheduleAt).toISOString() : undefined;
    const defaultStatus = platform === 'wechat_channels' ? 'manual_export' : publishMode === 'schedule' ? 'scheduled' : 'queued';
    setPublishing(true);
    try {
      const created = await api.post<Partial<PublishTask>>('/api/v1/ops/publish-tasks', {
        account_id: targetAcc?.id ?? '', platform, title: title.trim(), tags,
        source_asset_id: sourceAssetId || undefined, rendered_asset_id: renderedAssetId || undefined,
        template_id: selectedTemplateId, audio_mix_mode: audioMix, schedule_at: sched,
      });
      onTaskCreated({
        id: created.id || `pub_${Date.now()}`, account_id: targetAcc?.id, account_name: targetAcc?.account_name,
        platform, title: title.trim(), tags, template_id: selectedTemplateId, audio_mix_mode: audioMix,
        schedule_at: sched, status: created.status || defaultStatus, meta: created.meta, created_at: created.created_at || new Date().toISOString(),
      });
      onNotice({ tone: 'ok', text: '发布任务已创建并进入任务中心队列' });
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        onTaskCreated({
          id: `pub_demo_${Date.now()}`, account_id: targetAcc?.id, account_name: targetAcc?.account_name ?? '默认运营账号',
          platform, title: title.trim(), tags, template_id: selectedTemplateId, audio_mix_mode: audioMix,
          schedule_at: sched, status: defaultStatus, created_at: new Date().toISOString(),
        });
        onNotice({ tone: 'warn', text: '发布接口未联机，已在定时任务中心创建本地演示任务。' });
      } else {
        onNotice({ tone: 'err', text: err instanceof Error ? err.message : '创建发布任务失败' });
      }
    } finally {
      setPublishing(false);
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <ShortOpsUploadCard
        renderedAssetId={renderedAssetId} sourceFilename={sourceFilename} uploading={uploading}
        uploadProgress={uploadProgress} title={title} tags={tags} tagInput={tagInput}
        onFileChange={(e) => void handleFileChange(e)} onTitleChange={setTitle} onTagInputChange={setTagInput}
        onAddTag={addTag} onRemoveTag={(tag) => setTags((prev) => prev.filter((t) => t !== tag))}
      />
      <ShortOpsPublishPanel
        templates={templates} accounts={accounts} selectedTemplateId={selectedTemplateId}
        audioMix={audioMix} accountId={accountId} publishMode={publishMode} scheduleAt={scheduleAt}
        rendering={rendering} publishing={publishing} onSelectTemplate={onSelectTemplate}
        onAudioMixChange={setAudioMix} onAccountChange={setAccountId} onPublishModeChange={setPublishMode}
        onScheduleAtChange={setScheduleAt} onRender={() => void handleRender()} onPublish={() => void handlePublish()}
      />
    </div>
  );
};
