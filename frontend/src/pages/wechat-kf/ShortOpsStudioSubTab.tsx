import React, { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '@/lib/api';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { uploadFileChunked, type UploadProgress } from '@/lib/uploader';
import type { TaskRecord } from '@/types/api';
import { launchDouyinOAuth, watchDouyinOAuthSession } from './ShortOpsAccountForm';
import { ShortOpsPublishPanel } from './ShortOpsPublishPanel';
import { resolveRenderOutputAssetId, ShortOpsRenderQueuePanel } from './ShortOpsRenderQueuePanel';
import { ShortOpsUploadCard } from './ShortOpsUploadCard';
import type { AudioMixMode, NoticeState, OpsTemplate, PublishTask, SocialAccount } from './types';

interface ShortOpsStudioSubTabProps {
  templates: OpsTemplate[];
  accounts: SocialAccount[];
  selectedTemplateId: string;
  renderHistory: TaskRecord[];
  loadingHistory: boolean;
  initialRenderedAssetId?: string;
  initialTitle?: string;
  onSelectTemplate: (code: string) => void;
  onRefreshHistory: () => void;
  onRefreshAccounts?: () => void;
  onGoAccounts: () => void;
  onTaskCreated: (task: PublishTask) => void;
  onNotice: (n: NoticeState) => void;
}

function parseSubtitleLines(raw: string): Array<{ start_sec: number; end_sec: number; text: string }> {
  return raw.split('\n').map((l) => l.trim()).filter(Boolean).map((text, idx) => ({
    start_sec: Number((idx * 3).toFixed(2)), end_sec: Number(((idx + 1) * 3).toFixed(2)), text,
  }));
}

/** 短视频运营 2.1：制作与发布主视图 */
export const ShortOpsStudioSubTab: React.FC<ShortOpsStudioSubTabProps> = ({
  templates, accounts, selectedTemplateId, renderHistory, loadingHistory,
  initialRenderedAssetId = '', initialTitle = '',
  onSelectTemplate, onRefreshHistory, onRefreshAccounts, onGoAccounts, onTaskCreated, onNotice,
}) => {
  const [title, setTitle] = useState(initialTitle);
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
  const [renderedAssetId, setRenderedAssetId] = useState(initialRenderedAssetId);
  const [publishing, setPublishing] = useState(false);
  const [latestBackendRender, setLatestBackendRender] = useState<{ assetId: string; title: string } | null>(null);
  const pollTimerRef = useRef<number | null>(null);

  useEffect(() => {
    api
      .get<{ found?: boolean; asset_id?: string; title?: string }>('/api/v1/ops/videos/latest')
      .then((res) => {
        if (res?.found && res.asset_id) {
          setLatestBackendRender({ assetId: res.asset_id, title: res.title || '最近完成的模板成片' });
        }
      })
      .catch(() => undefined);
  }, [renderHistory.length]);

  useEffect(() => { if (initialRenderedAssetId) setRenderedAssetId(initialRenderedAssetId); }, [initialRenderedAssetId]);
  useEffect(() => { if (initialTitle) setTitle(initialTitle); }, [initialTitle]);
  useEffect(() => { setAccountId((prev) => (prev && accounts.some((a) => a.id === prev) ? prev : accounts[0]?.id ?? '')); }, [accounts]);
  useEffect(() => () => { if (pollTimerRef.current) window.clearTimeout(pollTimerRef.current); }, []);

  const latestCompleted = renderHistory.find((t) => t.status === 'completed' && resolveRenderOutputAssetId(t));
  const recentRenderAsset = latestCompleted
    ? { assetId: resolveRenderOutputAssetId(latestCompleted), title: latestCompleted.title || '最近完成的模板成片' }
    : latestBackendRender;

  const pollRenderTask = useCallback((taskId: string) => {
    if (pollTimerRef.current) window.clearTimeout(pollTimerRef.current);
    const check = async () => {
      try {
        const task = await api.get<TaskRecord>(`/api/v1/tasks/${encodeURIComponent(taskId)}`);
        setRenderProgress(task?.progress ?? 0);
        setRenderStage(task?.stage || task?.message || '正在合成 9:16 竖屏成片...');
        if (task?.status === 'completed') {
          const outAssetId = resolveRenderOutputAssetId(task);
          setRendering(false); setRenderTaskId('');
          if (outAssetId) {
            setRenderedAssetId(outAssetId);
            onNotice({ tone: 'ok', text: `9:16 竖屏成片已就绪（${outAssetId}）` });
          } else {
            onNotice({ tone: 'err', text: '渲染完成但未返回有效成片 ID' });
          }
          onRefreshHistory();
          return;
        }
        if (task?.status === 'failed' || task?.status === 'cancelled') {
          setRendering(false); setRenderTaskId('');
          onNotice({ tone: 'err', text: task?.error_message || task?.message || '成片合成失败' });
          onRefreshHistory();
          return;
        }
        pollTimerRef.current = window.setTimeout(() => void check(), 2000);
      } catch {
        setRendering(false); setRenderTaskId('');
      }
    };
    pollTimerRef.current = window.setTimeout(() => void check(), 1500);
  }, [onNotice, onRefreshHistory]);

  const resetStudioInputs = useCallback(() => {
    setSourceAssetId('');
    setSourceFilename('');
    setVoiceAssetId('');
    setVoiceFilename('');
    setTitle('');
    setTags(['AI效率', '短视频运营']);
    setSubtitlesText('');
    setAudioMix('duck_original');
    setAutoSubtitles(true);
  }, []);

  const handleRender = async () => {
    if (!sourceAssetId) { onNotice({ tone: 'warn', text: '请先上传或选取主视频/图片素材' }); return; }
    setRendering(true); setRenderedAssetId(''); setRenderProgress(5); setRenderStage('已提交 9:16 竖屏渲染队列...');
    try {
      const cues = parseSubtitleLines(subtitlesText);
      const res = await api.post<{ rendered_asset_id?: string; output_asset_id?: string; task_id?: string }>('/api/v1/ops/videos/render', {
        source_asset_id: sourceAssetId, voice_asset_id: voiceAssetId || undefined,
        template_id: selectedTemplateId, audio_mix_mode: audioMix, title: title.trim(), tags,
        subtitles: cues.length > 0 ? cues : undefined, auto_subtitles: autoSubtitles && cues.length === 0,
      });
      const direct = res.rendered_asset_id || res.output_asset_id || '';
      if (direct) { setRenderedAssetId(direct); setRendering(false); setRenderProgress(100); resetStudioInputs(); onRefreshHistory(); return; }
      if (res.task_id) { setRenderTaskId(res.task_id); resetStudioInputs(); onRefreshHistory(); pollRenderTask(res.task_id); return; }
      setRendering(false);
    } catch (err) {
      setRendering(false); setRenderTaskId('');
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '提交视频合成失败' });
    }
  };

  const handlePublish = async () => {
    if (!title.trim()) { onNotice({ tone: 'warn', text: '请先填写短视频发布标题' }); return; }
    if (tags.length === 0) { onNotice({ tone: 'warn', text: '请至少解析出 1 个发布标签' }); return; }
    const targetAcc = accounts.find((a) => a.id === accountId) ?? accounts[0];
    if (!targetAcc) { onNotice({ tone: 'warn', text: '请先前往「账号矩阵」接入账号' }); return; }
    const sched = publishMode === 'schedule' && scheduleAt ? new Date(scheduleAt).toISOString() : undefined;
    setPublishing(true);
    try {
      const created = await api.post<Partial<PublishTask>>('/api/v1/ops/publish-tasks', {
        account_id: targetAcc.id, platform: targetAcc.platform, title: title.trim(), tags,
        source_asset_id: sourceAssetId || undefined, rendered_asset_id: renderedAssetId || undefined,
        template_id: selectedTemplateId, audio_mix_mode: audioMix, schedule_at: sched,
      });
      onTaskCreated({
        id: created.id || `pub_${Date.now()}`, account_id: targetAcc.id, account_name: targetAcc.account_name,
        platform: targetAcc.platform, title: title.trim(), tags, source_asset_id: sourceAssetId || undefined,
        rendered_asset_id: renderedAssetId || undefined, template_id: selectedTemplateId, audio_mix_mode: audioMix,
        schedule_at: sched, status: created.status || (targetAcc.platform === 'wechat_channels' ? 'manual_export' : 'queued'),
        package_asset_id: created.package_asset_id, package_download_url: created.package_download_url,
        meta: created.meta, created_at: created.created_at || new Date().toISOString(),
      });
      resetStudioInputs();
      setScheduleAt('');
      setPublishMode('now');
      onNotice({ tone: 'ok', text: '发布任务已提交，请在任务中心双栏视图核对结果' });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '提交发布任务失败' });
    } finally { setPublishing(false); }
  };

  return (
    <div className="space-y-5">
      <SplitScrollGrid mode="section" breakpoint="lg" gap="5">
        <SplitScrollPane className="lg:col-span-7">
          <ShortOpsUploadCard
            sourceAssetId={sourceAssetId} renderedAssetId={renderedAssetId} sourceFilename={sourceFilename} uploading={uploading} uploadProgress={uploadProgress}
            voiceAssetId={voiceAssetId} voiceFilename={voiceFilename} uploadingVoice={uploadingVoice} autoSubtitles={autoSubtitles} subtitlesText={subtitlesText}
            rendering={rendering} renderTaskId={renderTaskId} renderProgress={renderProgress} renderStage={renderStage} title={title} tags={tags}
            onFileChange={async (e) => { const f = e.target.files?.[0]; if (!f) return; setUploading(true); try { const a = await uploadFileChunked({ file: f, category: 'short_ops', onProgress: setUploadProgress }); setSourceAssetId(a.id); setSourceFilename(f.name); setRenderedAssetId(''); } catch (err) { onNotice({ tone: 'err', text: err instanceof Error ? err.message : '上传失败' }); } finally { setUploading(false); e.target.value = ''; } }}
            onSelectSourceAsset={(a) => { setSourceAssetId(a.id); setSourceFilename(a.filename || a.id); setRenderedAssetId(''); }}
            onVoiceChange={async (e) => { const f = e.target.files?.[0]; if (!f) return; setUploadingVoice(true); try { const a = await uploadFileChunked({ file: f, category: 'short_ops_voice' }); setVoiceAssetId(a.id); setVoiceFilename(f.name); } catch (err) { onNotice({ tone: 'err', text: err instanceof Error ? err.message : '配音上传失败' }); } finally { setUploadingVoice(false); e.target.value = ''; } }}
            onSelectVoiceAsset={(a) => { setVoiceAssetId(a.id); setVoiceFilename(a.filename || a.id); }}
            onClearVoice={() => { setVoiceAssetId(''); setVoiceFilename(''); }}
            onAutoSubtitlesChange={setAutoSubtitles} onSubtitlesTextChange={setSubtitlesText} onTitleChange={setTitle} onTagsChange={setTags}
            onVoiceGenerated={(aid, fname) => { setVoiceAssetId(aid); setVoiceFilename(fname); onNotice({ tone: 'ok', text: `已生成配音并存入素材库（${fname}）` }); }}
            onErrorNotice={(msg) => onNotice({ tone: 'err', text: msg })}
          />
        </SplitScrollPane>
        <SplitScrollPane className="lg:col-span-5">
          <ShortOpsPublishPanel
            templates={templates} accounts={accounts} selectedTemplateId={selectedTemplateId} audioMix={audioMix} accountId={accountId}
            publishMode={publishMode} scheduleAt={scheduleAt} renderedAssetId={renderedAssetId} sourceAssetId={sourceAssetId}
            recentRenderAsset={recentRenderAsset} rendering={rendering} publishing={publishing} onSelectTemplate={onSelectTemplate}
            onAudioMixChange={(m) => { setAudioMix(m); if (m === 'keep_original') { setVoiceAssetId(''); setVoiceFilename(''); } }}
            onAccountChange={setAccountId} onGoAccounts={onGoAccounts} onPublishModeChange={setPublishMode} onScheduleAtChange={setScheduleAt}
            onUseRecentRender={() => { if (!recentRenderAsset) return; setRenderedAssetId(recentRenderAsset.assetId); if (!title.trim()) setTitle(recentRenderAsset.title); onNotice({ tone: 'ok', text: `已快捷载入最近完成的模板成片（${recentRenderAsset.title}）` }); }}
            onAuthorizeDouyinPublish={(acc) => void launchDouyinOAuth({ stage: acc.status === 'expired' || acc.auth_status === 'reauthorization_required' ? 'login' : 'publish', accountId: acc.id, clientKey: acc.client_key, accountName: acc.account_name }).then(({ url, sessionId }) => { window.open(url, 'douyin_oauth_pub', 'width=640,height=720,noopener=no'); onNotice({ tone: 'ok', text: '已打开抖音官方授权页，扫码后将自动更新状态' }); watchDouyinOAuthSession(sessionId, (ok, msg) => { onNotice({ tone: ok ? 'ok' : 'err', text: msg }); if (ok) onRefreshAccounts?.(); }); }).catch((err) => onNotice({ tone: 'err', text: err instanceof Error ? err.message : '无法打开抖音授权页' }))}
            onRender={() => void handleRender()} onPublish={() => void handlePublish()}
          />
        </SplitScrollPane>
      </SplitScrollGrid>
      <ShortOpsRenderQueuePanel
        renderHistory={renderHistory} loadingHistory={loadingHistory} renderedAssetId={renderedAssetId} onRefresh={onRefreshHistory}
        onPickAsset={(id, t) => { setRenderedAssetId(id); if (!title.trim() && t) setTitle(t); onNotice({ tone: 'ok', text: `已选用历史成片（${id}）` }); }}
        onRemovedAsset={(id) => { if (id === renderedAssetId) setRenderedAssetId(''); }} onNotice={onNotice}
      />
    </div>
  );
};
