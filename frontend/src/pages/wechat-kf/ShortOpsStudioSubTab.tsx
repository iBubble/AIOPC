import React, { useEffect, useRef, useState } from 'react';
import { api } from '@/lib/api';
import { uploadFileChunked, type UploadProgress } from '@/lib/uploader';
import type { TaskRecord } from '@/types/api';
import { ShortOpsUploadCard } from './ShortOpsUploadCard';
import { ShortOpsPublishPanel } from './ShortOpsPublishPanel';
import type { AudioMixMode, NoticeState, OpsTemplate, PublishTask, SocialAccount } from './types';

interface ShortOpsStudioSubTabProps {
  templates: OpsTemplate[];
  accounts: SocialAccount[];
  selectedTemplateId: string;
  onSelectTemplate: (code: string) => void;
  onGoAccounts: () => void;
  onTaskCreated: (task: PublishTask) => void;
  onNotice: (n: NoticeState) => void;
}

function parseSubtitleLines(raw: string): Array<{ start_sec: number; end_sec: number; text: string }> {
  const lines = raw
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean);
  return lines.map((text, idx) => ({
    start_sec: Number((idx * 3).toFixed(2)),
    end_sec: Number(((idx + 1) * 3).toFixed(2)),
    text,
  }));
}

/** 短视频运营 2.1：制作与发布主视图 */
export const ShortOpsStudioSubTab: React.FC<ShortOpsStudioSubTabProps> = ({
  templates, accounts, selectedTemplateId, onSelectTemplate, onGoAccounts, onTaskCreated, onNotice,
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
  const [voiceAssetId, setVoiceAssetId] = useState('');
  const [voiceFilename, setVoiceFilename] = useState('');
  const [autoSubtitles, setAutoSubtitles] = useState(true);
  const [subtitlesText, setSubtitlesText] = useState('');
  const [uploadProgress, setUploadProgress] = useState<UploadProgress | null>(null);
  const [uploading, setUploading] = useState(false);
  const [uploadingVoice, setUploadingVoice] = useState(false);
  const [rendering, setRendering] = useState(false);
  const [renderTaskId, setRenderTaskId] = useState('');
  const [renderProgress, setRenderProgress] = useState(0);
  const [renderStage, setRenderStage] = useState('');
  const [renderedAssetId, setRenderedAssetId] = useState('');
  const [publishing, setPublishing] = useState(false);
  const pollTimerRef = useRef<number | null>(null);

  useEffect(() => {
    setAccountId((prev) => (prev && accounts.some((a) => a.id === prev) ? prev : accounts[0]?.id ?? ''));
  }, [accounts]);

  useEffect(() => () => {
    if (pollTimerRef.current) window.clearTimeout(pollTimerRef.current);
  }, []);

  const pollRenderTask = (taskId: string) => {
    if (pollTimerRef.current) window.clearTimeout(pollTimerRef.current);
    const check = async () => {
      try {
        const task = await api.get<TaskRecord>(`/api/v1/tasks/${encodeURIComponent(taskId)}`);
        const status = task?.status || 'running';
        setRenderProgress(task?.progress ?? 0);
        setRenderStage(task?.stage || task?.message || '正在合成 9:16 竖屏成片...');
        if (status === 'completed') {
          const payload = (task?.result_payload ?? {}) as Record<string, unknown>;
          const outAssetId =
            task?.output_asset_id || (typeof payload.output_asset_id === 'string' ? payload.output_asset_id : '');
          setRendering(false);
          setRenderTaskId('');
          if (outAssetId) {
            setRenderedAssetId(outAssetId);
            onNotice({ tone: 'ok', text: `9:16 竖屏成片合成完成，真实成片资产已就绪（${outAssetId}）` });
          } else {
            onNotice({ tone: 'err', text: '渲染任务已完成但未返回有效的 output_asset_id，请在素材库核查。' });
          }
          return;
        }
        if (status === 'failed' || status === 'cancelled') {
          setRendering(false);
          setRenderTaskId('');
          onNotice({ tone: 'err', text: task?.error_message || task?.message || '9:16 竖屏成片合成失败' });
          return;
        }
        pollTimerRef.current = window.setTimeout(() => void check(), 2000);
      } catch (err) {
        setRendering(false);
        setRenderTaskId('');
        onNotice({ tone: 'err', text: err instanceof Error ? err.message : '查询渲染任务进度失败' });
      }
    };
    pollTimerRef.current = window.setTimeout(() => void check(), 1500);
  };

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    try {
      const asset = await uploadFileChunked({ file, category: 'short_ops', onProgress: setUploadProgress });
      setSourceAssetId(asset.id);
      setSourceFilename(file.name);
      setRenderedAssetId('');
      onNotice({ tone: 'ok', text: `主素材「${file.name}」分片上传完成（${asset.id}）` });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '主素材上传失败，请检查登录状态后重试' });
    } finally {
      setUploading(false);
      e.target.value = '';
    }
  };

  const handleVoiceChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploadingVoice(true);
    try {
      const asset = await uploadFileChunked({ file, category: 'short_ops_voice' });
      setVoiceAssetId(asset.id);
      setVoiceFilename(file.name);
      onNotice({ tone: 'ok', text: `配音素材「${file.name}」上传完成（${asset.id}）` });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '配音上传失败' });
    } finally {
      setUploadingVoice(false);
      e.target.value = '';
    }
  };

  const addTag = () => {
    const clean = tagInput.trim().replace(/^#/, '');
    if (clean && !tags.includes(clean)) setTags((prev) => [...prev, clean]);
    setTagInput('');
  };

  const handleRender = async () => {
    if (!sourceAssetId) {
      onNotice({ tone: 'warn', text: '请先上传主视频或图片素材，再合成 9:16 竖屏成片。' });
      return;
    }
    setRendering(true);
    setRenderedAssetId('');
    setRenderProgress(5);
    setRenderStage('已提交 9:16 竖屏渲染队列...');
    try {
      const cues = parseSubtitleLines(subtitlesText);
      const res = await api.post<{ rendered_asset_id?: string; output_asset_id?: string; task_id?: string }>(
        '/api/v1/ops/videos/render',
        {
          source_asset_id: sourceAssetId,
          voice_asset_id: voiceAssetId || undefined,
          template_id: selectedTemplateId,
          audio_mix_mode: audioMix,
          title: title.trim(),
          tags,
          subtitles: cues.length > 0 ? cues : undefined,
          auto_subtitles: autoSubtitles && cues.length === 0,
        },
      );
      const directAsset = res.rendered_asset_id || res.output_asset_id || '';
      if (directAsset) {
        setRenderedAssetId(directAsset);
        setRendering(false);
        setRenderProgress(100);
        onNotice({ tone: 'ok', text: `9:16 竖屏成片已生成（${directAsset}）` });
        return;
      }
      if (res.task_id) {
        setRenderTaskId(res.task_id);
        onNotice({ tone: 'info', text: `渲染任务 ${res.task_id} 已入队，正在等待成片产出真实资产 ID...` });
        pollRenderTask(res.task_id);
        return;
      }
      setRendering(false);
      onNotice({ tone: 'err', text: '渲染接口未返回 task_id 或成片资产 ID' });
    } catch (err) {
      setRendering(false);
      setRenderTaskId('');
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '提交视频合成失败' });
    }
  };

  const handlePublish = async () => {
    if (!title.trim()) { onNotice({ tone: 'warn', text: '请先填写短视频发布标题' }); return; }
    if (rendering) { onNotice({ tone: 'warn', text: '9:16 成片仍在合成中，请等待完成获取真实成片资产后再提交发布。' }); return; }
    const targetAcc = accounts.find((a) => a.id === accountId) ?? accounts[0];
    if (!targetAcc) {
      onNotice({ tone: 'warn', text: '尚未绑定真实运营账号，请先前往「账号矩阵」新建账号。' });
      return;
    }
    const platform = targetAcc.platform;
    const sched = publishMode === 'schedule' && scheduleAt ? new Date(scheduleAt).toISOString() : undefined;
    const defaultStatus = platform === 'wechat_channels' ? 'manual_export' : publishMode === 'schedule' ? 'scheduled' : 'queued';
    setPublishing(true);
    try {
      const created = await api.post<Partial<PublishTask>>('/api/v1/ops/publish-tasks', {
        account_id: targetAcc.id, platform, title: title.trim(), tags,
        source_asset_id: sourceAssetId || undefined, rendered_asset_id: renderedAssetId || undefined,
        template_id: selectedTemplateId, audio_mix_mode: audioMix, schedule_at: sched,
      });
      onTaskCreated({
        id: created.id || `pub_${Date.now()}`, account_id: targetAcc.id, account_name: targetAcc.account_name,
        platform, title: title.trim(), tags, source_asset_id: sourceAssetId || undefined,
        rendered_asset_id: renderedAssetId || undefined, template_id: selectedTemplateId, audio_mix_mode: audioMix,
        schedule_at: sched, status: created.status || defaultStatus,
        package_asset_id: created.package_asset_id, package_download_url: created.package_download_url,
        meta: created.meta, created_at: created.created_at || new Date().toISOString(),
      });
      onNotice({ tone: 'ok', text: '发布任务已创建并进入任务中心队列' });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '创建发布任务失败' });
    } finally {
      setPublishing(false);
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <ShortOpsUploadCard
        sourceAssetId={sourceAssetId}
        renderedAssetId={renderedAssetId} sourceFilename={sourceFilename} uploading={uploading}
        uploadProgress={uploadProgress} voiceAssetId={voiceAssetId} voiceFilename={voiceFilename} uploadingVoice={uploadingVoice}
        autoSubtitles={autoSubtitles} subtitlesText={subtitlesText}
        rendering={rendering} renderTaskId={renderTaskId} renderProgress={renderProgress} renderStage={renderStage}
        title={title} tags={tags} tagInput={tagInput}
        onFileChange={(e) => void handleFileChange(e)}
        onSelectSourceAsset={(asset) => {
          setSourceAssetId(asset.id);
          setSourceFilename(asset.filename || asset.id);
          setRenderedAssetId('');
          onNotice({ tone: 'ok', text: `已从素材库选用主素材「${asset.filename || asset.id}」` });
        }}
        onVoiceChange={(e) => void handleVoiceChange(e)}
        onSelectVoiceAsset={(asset) => {
          setVoiceAssetId(asset.id);
          setVoiceFilename(asset.filename || asset.id);
          onNotice({ tone: 'ok', text: `已从素材库选用配音「${asset.filename || asset.id}」` });
        }}
        onClearVoice={() => { setVoiceAssetId(''); setVoiceFilename(''); }}
        onAutoSubtitlesChange={setAutoSubtitles}
        onSubtitlesTextChange={setSubtitlesText}
        onTitleChange={setTitle} onTagInputChange={setTagInput}
        onAddTag={addTag} onRemoveTag={(tag) => setTags((prev) => prev.filter((t) => t !== tag))}
      />
      <ShortOpsPublishPanel
        templates={templates} accounts={accounts} selectedTemplateId={selectedTemplateId}
        audioMix={audioMix} accountId={accountId} publishMode={publishMode} scheduleAt={scheduleAt}
        rendering={rendering} publishing={publishing} onSelectTemplate={onSelectTemplate}
        onAudioMixChange={setAudioMix} onAccountChange={setAccountId} onGoAccounts={onGoAccounts}
        onPublishModeChange={setPublishMode} onScheduleAtChange={setScheduleAt}
        onRender={() => void handleRender()} onPublish={() => void handlePublish()}
      />
    </div>
  );
};
