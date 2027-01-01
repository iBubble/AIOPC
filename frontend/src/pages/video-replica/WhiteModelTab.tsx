import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Dices, Eye, Film, Play, Sparkles, Trash2, UserRound, Volume2, X } from 'lucide-react';
import { AtMentionComposer, type PickedLibraryAsset, type UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import type { MentionOption, TaskRecord } from '@/types/api';
import { fetchReplicaResources, submitWhiteModelReplica } from './api';
import { RefMappingPreviewBar } from './RefMappingPreviewBar';
import { buildReplicaUploadedMedia, mergeReplicaMentionOptions, normalizeReplicaPromptMapping, toPickedReplicaOption } from './refMappingUtils';
import {
  buildMentionOptions,
  resolveCharacterThumb,
  resolveMotionThumbUrl,
  resolveMotionVideoUrl,
  type AspectLockPolicy,
  type CharacterSummary,
  type MotionSummary,
} from './types';

interface WhiteModelTabProps {
  initialMotionId?: string;
  tasks: TaskRecord[];
  onTaskCreated: (task: TaskRecord) => void;
  onCancelTask: (task: TaskRecord) => void;
  onRetryTask: (task: TaskRecord, mode?: 'resume' | 'restart') => void;
  onDeleteTask: (task: TaskRecord) => Promise<void>;
}

export const WhiteModelTab: React.FC<WhiteModelTabProps> = ({
  initialMotionId,
  tasks,
  onTaskCreated,
  onCancelTask,
  onRetryTask,
  onDeleteTask,
}) => {
  const [characters, setCharacters] = useState<CharacterSummary[]>([]);
  const [motions, setMotions] = useState<MotionSummary[]>([]);
  const [selectedCharId, setSelectedCharId] = useState('');
  const [selectedMotionId, setSelectedMotionId] = useState(initialMotionId || '');
  const [whiteModelAssetId, setWhiteModelAssetId] = useState('');
  const [audioAssetId, setAudioAssetId] = useState('');
  const [pickedOptions, setPickedOptions] = useState<MentionOption[]>([]);
  const [pickedMedia, setPickedMedia] = useState<UploadedMediaSlotItem[]>([]);
  const [prompt, setPrompt] = useState('');
  const [keepMotionAudio, setKeepMotionAudio] = useState(true);
  const [aspectPolicy, setAspectPolicy] = useState<AspectLockPolicy>('follow_motion');
  const [consistency, setConsistency] = useState(0.85);
  const [seed, setSeed] = useState(20261216);
  const [loraId, setLoraId] = useState('h3-turbo8-ref2v-v11');
  const [submitting, setSubmitting] = useState(false);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [previewItem, setPreviewItem] = useState<
    { kind: 'character'; item: CharacterSummary } | { kind: 'motion'; item: MotionSummary } | null
  >(null);

  useEffect(() => {
    if (!previewItem) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setPreviewItem(null);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [previewItem]);

  const loadResources = useCallback(() => {
    void fetchReplicaResources().then((res) => {
      setCharacters(res.characters);
      setMotions(res.motions);
      const defaultChar = res.characters[0];
      const targetMotion = res.motions.find((m) => m.id === initialMotionId) || res.motions[0];
      if (defaultChar) setSelectedCharId((prev) => prev || defaultChar.id);
      if (targetMotion) {
        setSelectedMotionId((prev) => prev || targetMotion.id);
        if (initialMotionId) {
          const charTok = defaultChar ? `@[character:${defaultChar.id}|${defaultChar.name}] ` : '';
          setPrompt((prev) =>
            prev || `${charTok}参考 @[motion:${targetMotion.id}|${targetMotion.name}] 的完整全身动作与镜头节奏，保持人物脸部与服饰高一致性。`,
          );
          setNotice({ ok: true, text: `已从视频分析动作库自动带入白模资产「${targetMotion.name}」` });
        }
      }
    });
  }, [initialMotionId]);

  useEffect(() => {
    loadResources();
  }, [loadResources]);

  useAuthRefresh(loadResources);

  const mentionOptions = useMemo(
    () => mergeReplicaMentionOptions(buildMentionOptions(characters, motions), pickedOptions),
    [characters, motions, pickedOptions],
  );
  const selectedCharacter = useMemo(
    () => characters.find((c) => c.id === selectedCharId) ?? null,
    [characters, selectedCharId],
  );
  const selectedMotion = useMemo(
    () => motions.find((m) => m.id === selectedMotionId) ?? null,
    [motions, selectedMotionId],
  );
  const uploadedMedia = useMemo(
    () =>
      buildReplicaUploadedMedia({
        character: selectedCharacter,
        motion: selectedMotion,
        extraPicked: pickedMedia,
      }),
    [selectedCharacter, selectedMotion, pickedMedia],
  );
  const { promptNormalized, mappings } = useMemo(
    () => normalizeReplicaPromptMapping(prompt, uploadedMedia),
    [prompt, uploadedMedia],
  );

  const handleAttachLibraryAsset = (picked: PickedLibraryAsset): UploadedMediaSlotItem | void => {
    const refId = (picked.assetId || picked.id || '').trim();
    if (!refId) return undefined;
    const opt = toPickedReplicaOption(picked);
    setPickedOptions((prev) => (prev.some((o) => o.id === opt.id) ? prev : [...prev, opt]));
    if (picked.kind === 'audio') {
      setAudioAssetId(refId);
      return undefined;
    }
    const slot: UploadedMediaSlotItem = {
      kind: picked.kind === 'video' ? 'video' : 'image',
      index: uploadedMedia.filter((m) => m.kind === (picked.kind === 'video' ? 'video' : 'image')).length,
      id: refId,
      assetId: refId,
      label: picked.label,
      thumbnailUrl: picked.thumbnailUrl || picked.url,
    };
    setPickedMedia((prev) => (prev.some((m) => m.assetId === refId || m.id === refId) ? prev : [...prev, slot]));
    if (picked.kind === 'video') {
      if (motions.some((m) => m.id === refId)) setSelectedMotionId(refId);
      else setWhiteModelAssetId(refId);
    } else if (!selectedCharId) {
      setSelectedCharId(refId);
    }
    return slot;
  };

  const appendToken = (type: 'character' | 'motion', id: string, label: string) => {
    const token = `@[${type}:${id}|${label}]`;
    setPrompt((prev) => (prev.includes(token) ? prev : `${prev ? `${prev.trim()} ` : ''}${token} `));
  };

  const handleSubmit = async () => {
    if (!selectedCharId && !selectedMotionId && !prompt.trim()) {
      setNotice({ ok: false, text: '请先选择目标人物角色、驱动动作白模或输入迁移指令。' });
      return;
    }
    setSubmitting(true);
    setNotice(null);
    try {
      // 聚合所有通过卡片选中及 @提及 引入的多角色与音频资产 ID，防止同时传参时遗漏
      const promptCharIds = Array.from(
        prompt.matchAll(/@\[(?:character|asset|image):([^|\]]+)\|[^\]]+\]/gi),
        (m) => m[1].trim(),
      ).filter(Boolean);
      const promptAudioId = prompt.match(/@\[(?:audio|voice):([^|\]]+)\|[^\]]+\]/i)?.[1]?.trim() || '';
      const extraCharIds = Array.from(
        new Set([
          ...uploadedMedia.filter((m) => m.kind === 'image').map((m) => m.assetId || m.id || '').filter(Boolean),
          ...promptCharIds,
        ]),
      ).slice(0, 9);
      const task = await submitWhiteModelReplica({
        prompt: prompt.trim() || '按所选 @角色 与 @白模 执行全身动作迁移复刻',
        prompt_normalized: promptNormalized || undefined,
        character_id: selectedCharId || extraCharIds[0] || undefined,
        character_asset_ids: extraCharIds.length > 0 ? extraCharIds : undefined,
        motion_template_id: selectedMotionId || undefined,
        white_model_asset_id: whiteModelAssetId || undefined,
        audio_asset_id: audioAssetId || promptAudioId || undefined,
        keep_motion_audio: keepMotionAudio,
        aspect_policy: aspectPolicy,
        consistency_strength: consistency,
        seed,
        lora_id: loraId || undefined,
        lora: loraId
          ? {
              name: loraId,
              local_path: `/mnt/data/srvor/weights/loras/minimax-h3/${loraId}`,
              scale: 1.0,
            }
          : undefined,
      });
      onTaskCreated(task);
      setSelectedCharId('');
      setSelectedMotionId('');
      setWhiteModelAssetId('');
      setAudioAssetId('');
      setPickedOptions([]);
      setPickedMedia([]);
      setPrompt('');
      setKeepMotionAudio(true);
      setAspectPolicy('follow_motion');
      setConsistency(0.85);
      setSeed(20261216);
      setLoraId('h3-turbo8-ref2v-v11');
      setNotice({ ok: true, text: `白模动作迁移任务 ${task.id} 已成功提交，输入参数已重置` });
    } catch (err) {
      setNotice({ ok: false, text: err instanceof Error ? err.message : '提交白模动作迁移失败' });
    } finally {
      setSubmitting(false);
    }
  };

  const handleReuse = (task: TaskRecord) => {
    const snap = task.params_snapshot || {};
    if (typeof snap.character_id === 'string' && snap.character_id) setSelectedCharId(snap.character_id);
    if (typeof snap.motion_template_id === 'string' && snap.motion_template_id) setSelectedMotionId(snap.motion_template_id);
    if (typeof snap.white_model_asset_id === 'string' && snap.white_model_asset_id) setWhiteModelAssetId(snap.white_model_asset_id);
    if (typeof snap.prompt === 'string') setPrompt(snap.prompt);
    if (typeof snap.keep_motion_audio === 'boolean') setKeepMotionAudio(snap.keep_motion_audio);
    if (typeof snap.consistency_strength === 'number') setConsistency(snap.consistency_strength);
    if (typeof snap.seed === 'number') setSeed(snap.seed);
    setNotice({ ok: true, text: `已复用任务 ${task.id} 的迁移配置快照` });
  };

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane as="section" className="space-y-4 lg:col-span-7">
        <div className="studio-card rounded-2xl p-5 space-y-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Sparkles className="h-4 w-4 text-[var(--accent)]" />
              <h2 className="text-sm font-semibold text-[var(--text-primary)]">@角色 + @白模 组合编排</h2>
            </div>
            <span className="text-[11px] text-[var(--text-muted)]">输入 @ 检索资产，或点击下方快捷下拉插入</span>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {/* 目标人物角色（可视化缩略图 + 一键预览） */}
            <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="flex items-center justify-between gap-2">
                <label className="flex items-center gap-1.5 text-xs font-medium text-[var(--text-secondary)]">
                  <UserRound className="h-3.5 w-3.5 text-[var(--avatar-accent)]" />
                  <span>目标人物角色（@角色）</span>
                </label>
                <span className="font-mono text-[10px] text-[var(--text-muted)]">{characters.length} 项</span>
              </div>
              {characters.length === 0 ? (
                <div className="rounded-lg border border-dashed border-[var(--border-subtle)] px-3 py-4 text-center text-[11px] text-[var(--text-muted)]">
                  角色库暂无可用角色
                </div>
              ) : (
                <div className="grid max-h-48 grid-cols-3 gap-1.5 overflow-y-auto pr-0.5">
                  {characters.map((c) => {
                    const active = c.id === selectedCharId;
                    const thumb = toThumbnailUrl(resolveCharacterThumb(c));
                    return (
                      <div
                        key={c.id}
                        className={`group relative overflow-hidden rounded-lg border transition-colors ${
                          active
                            ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                            : 'border-[var(--border-subtle)] bg-[var(--bg-input)] hover:border-[var(--border-strong)]'
                        }`}
                      >
                        <button
                          type="button"
                          onClick={() => {
                            setSelectedCharId(c.id);
                            appendToken('character', c.id, c.name);
                          }}
                          className="block w-full text-left"
                        >
                          <div className="aspect-[3/4] w-full overflow-hidden bg-[var(--bg-surface)]">
                            {thumb ? (
                              <img src={thumb} alt={c.name} loading="lazy" className="h-full w-full object-cover" />
                            ) : (
                              <div className="flex h-full items-center justify-center text-[var(--text-muted)]">
                                <UserRound className="h-5 w-5" />
                              </div>
                            )}
                          </div>
                          <div className="truncate px-1.5 py-1 text-[10px] font-medium text-[var(--text-primary)]">{c.name}</div>
                        </button>
                        <button
                          type="button"
                          title="查看大图预览"
                          onClick={(e) => {
                            e.stopPropagation();
                            setPreviewItem({ kind: 'character', item: c });
                          }}
                          className="absolute right-1 top-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1 text-[var(--text-primary)] opacity-85 hover:border-[var(--accent)] hover:text-[var(--accent)]"
                        >
                          <Eye className="h-3 w-3" />
                        </button>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            {/* 驱动动作白模（可视化封面/视频首帧 + 一键播放预览） */}
            <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="flex items-center justify-between gap-2">
                <label className="flex items-center gap-1.5 text-xs font-medium text-[var(--text-secondary)]">
                  <Film className="h-3.5 w-3.5 text-[var(--accent)]" />
                  <span>驱动动作白模（@白模）</span>
                </label>
                <span className="font-mono text-[10px] text-[var(--text-muted)]">{motions.length} 项</span>
              </div>
              {motions.length === 0 ? (
                <div className="rounded-lg border border-dashed border-[var(--border-subtle)] px-3 py-4 text-center text-[11px] text-[var(--text-muted)]">
                  动作库暂无白模，请先提取或导入
                </div>
              ) : (
                <div className="grid max-h-48 grid-cols-2 gap-1.5 overflow-y-auto pr-0.5">
                  {motions.map((m) => {
                    const active = m.id === selectedMotionId;
                    const thumb = toThumbnailUrl(resolveMotionThumbUrl(m));
                    const videoSrc = resolveMotionVideoUrl(m);
                    return (
                      <div
                        key={m.id}
                        className={`group relative overflow-hidden rounded-lg border transition-colors ${
                          active
                            ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                            : 'border-[var(--border-subtle)] bg-[var(--bg-input)] hover:border-[var(--border-strong)]'
                        }`}
                      >
                        <button
                          type="button"
                          onClick={() => {
                            setSelectedMotionId(m.id);
                            appendToken('motion', m.id, m.name);
                          }}
                          className="block w-full text-left"
                        >
                          <div className="aspect-video w-full overflow-hidden bg-[var(--bg-surface)]">
                            {thumb ? (
                              <img src={thumb} alt={m.name} loading="lazy" className="h-full w-full object-cover" />
                            ) : videoSrc ? (
                              <video
                                src={`${videoSrc}#t=0.1`}
                                preload="metadata"
                                muted
                                playsInline
                                className="h-full w-full object-cover"
                              />
                            ) : (
                              <div className="flex h-full items-center justify-center text-[var(--text-muted)]">
                                <Film className="h-5 w-5" />
                              </div>
                            )}
                          </div>
                          <div className="flex items-center justify-between gap-1 px-1.5 py-1">
                            <span className="truncate text-[10px] font-medium text-[var(--text-primary)]">{m.name}</span>
                            {m.duration_sec ? (
                              <span className="shrink-0 font-mono text-[9px] text-[var(--text-muted)]">{m.duration_sec}s</span>
                            ) : null}
                          </div>
                        </button>
                        <button
                          type="button"
                          title="选前播放预览白模动作"
                          onClick={(e) => {
                            e.stopPropagation();
                            setPreviewItem({ kind: 'motion', item: m });
                          }}
                          className="absolute right-1 top-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1 text-[var(--text-primary)] opacity-85 hover:border-[var(--accent)] hover:text-[var(--accent)]"
                        >
                          <Play className="h-3 w-3" />
                        </button>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </div>

          {previewItem && (
            <div
              onClick={() => setPreviewItem(null)}
              className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4"
            >
              <div
                onClick={(e) => e.stopPropagation()}
                className="studio-card w-full max-w-lg overflow-hidden rounded-2xl p-4 shadow-[var(--shadow-popover)]"
              >
                <div className="mb-3 flex items-center justify-between gap-2">
                  <div className="truncate text-sm font-semibold text-[var(--text-primary)]">
                    {previewItem.kind === 'character' ? `角色预览 · ${previewItem.item.name}` : `白模预览 · ${previewItem.item.name}`}
                  </div>
                  <button
                    type="button"
                    onClick={() => setPreviewItem(null)}
                    className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  >
                    <X className="h-4 w-4" />
                  </button>
                </div>
                {previewItem.kind === 'character' ? (
                  resolveCharacterThumb(previewItem.item) ? (
                    <img
                      src={resolveCharacterThumb(previewItem.item)}
                      alt={previewItem.item.name}
                      className="max-h-[60vh] w-full rounded-xl bg-[var(--bg-input)] object-contain"
                    />
                  ) : (
                    <div className="py-10 text-center text-xs text-[var(--text-muted)]">暂无可预览角色图</div>
                  )
                ) : resolveMotionVideoUrl(previewItem.item) ? (
                  <video
                    src={resolveMotionVideoUrl(previewItem.item)}
                    poster={resolveMotionThumbUrl(previewItem.item) || undefined}
                    controls
                    autoPlay
                    playsInline
                    className="max-h-[60vh] w-full rounded-xl bg-[var(--bg-input)] object-contain"
                  />
                ) : resolveMotionThumbUrl(previewItem.item) ? (
                  <img
                    src={resolveMotionThumbUrl(previewItem.item)}
                    alt={previewItem.item.name}
                    className="max-h-[60vh] w-full rounded-xl bg-[var(--bg-input)] object-contain"
                  />
                ) : (
                  <div className="py-10 text-center text-xs text-[var(--text-muted)]">暂无可播放白模视频</div>
                )}
                <div className="mt-3 flex justify-end gap-2">
                  <button
                    type="button"
                    onClick={() => setPreviewItem(null)}
                    className="rounded-lg border border-[var(--border-subtle)] px-3 py-1.5 text-xs text-[var(--text-secondary)]"
                  >
                    关闭
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      if (previewItem.kind === 'character') {
                        setSelectedCharId(previewItem.item.id);
                        appendToken('character', previewItem.item.id, previewItem.item.name);
                      } else {
                        setSelectedMotionId(previewItem.item.id);
                        appendToken('motion', previewItem.item.id, previewItem.item.name);
                      }
                      setPreviewItem(null);
                    }}
                    className="rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)]"
                  >
                    选用此资产
                  </button>
                </div>
              </div>
            </div>
          )}

          <div>
            <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">迁移导演指令（@角色 + @白模 原子芯片）</label>
            <AtMentionComposer
              value={prompt}
              onChange={(next, refs) => {
                setPrompt(next);
                const charRef = refs?.find(
                  (r) => !r.missing && (r.type === 'character' || r.type === 'image' || (r.type === 'asset' && r.kind !== 'video')),
                );
                const motRef = refs?.find((r) => !r.missing && (r.type === 'motion' || r.type === 'video'));
                if (charRef && charRef.id !== selectedCharId) setSelectedCharId(charRef.id);
                if (motRef) {
                  if (motions.some((m) => m.id === motRef.id) && motRef.id !== selectedMotionId) setSelectedMotionId(motRef.id);
                  else if (motRef.id !== whiteModelAssetId) setWhiteModelAssetId(motRef.id);
                }
              }}
              options={mentionOptions}
              uploadedMedia={uploadedMedia}
              onAttachMedia={handleAttachLibraryAsset}
              rows={3}
              placeholder="键入 @ 快速引入角色或白模动作，系统自动规范化为 <Picture i><Video 1> 参考映射..."
            />
          </div>

          <RefMappingPreviewBar
            mappings={mappings}
            promptNormalized={promptNormalized}
            loraId={loraId}
            onInsertNormalizedPrefix={() => {
              const prefix = mappings.map((m) => m.placeholder).join('');
              if (prefix && !prompt.includes(prefix)) {
                setPrompt((prev) => `${prefix} ${prev.trim()}`.trim());
              }
            }}
          />

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5">
              <span className="flex items-center gap-2 text-xs font-medium text-[var(--text-primary)]">
                <Volume2 className="h-4 w-4 text-[var(--accent)]" />
                <span>保留白模关联原声</span>
              </span>
              <input
                type="checkbox"
                checked={keepMotionAudio}
                onChange={(e) => setKeepMotionAudio(e.target.checked)}
                className="h-4 w-4 accent-[var(--accent)]"
              />
            </label>

            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">画幅锁定策略</label>
              <select
                value={aspectPolicy}
                onChange={(e) => setAspectPolicy(e.target.value as AspectLockPolicy)}
                className="studio-input w-full rounded-xl px-3 py-2 text-xs"
              >
                <option value="follow_motion">跟随白模原始画幅</option>
                <option value="lock_9_16">锁定 9:16 竖屏输出</option>
                <option value="lock_16_9">锁定 16:9 横屏输出</option>
                <option value="lock_1_1">锁定 1:1 方形输出</option>
              </select>
            </div>

            <div className="sm:col-span-2">
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">
                单路 PEFT LoRA（:29102 仅支持单个 JSON 对象）
              </label>
              <select
                value={loraId}
                onChange={(e) => setLoraId(e.target.value)}
                className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs"
              >
                <option value="h3-turbo8-ref2v-v11">h3-turbo8-ref2v-v11 · 8 步动作迁移加速</option>
                <option value="h3-dance-motion">h3-dance-motion · 舞蹈/全身韵律迁移</option>
                <option value="h3-fight-flow">h3-fight-flow · 高速格斗/武打动态</option>
                <option value="">不使用 LoRA（标准 28 步）</option>
              </select>
            </div>

            <div>
              <div className="mb-1 flex justify-between text-xs text-[var(--text-secondary)]">
                <span>人物一致性强度</span>
                <span className="font-mono text-[var(--text-primary)]">{consistency.toFixed(2)}</span>
              </div>
              <input
                type="range"
                min={0.4}
                max={1}
                step={0.05}
                value={consistency}
                onChange={(e) => setConsistency(Number(e.target.value))}
                className="h-1.5 w-full cursor-pointer accent-[var(--accent)]"
              />
            </div>

            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">随机种子（Seed）</label>
              <div className="flex gap-1.5">
                <input
                  type="number"
                  value={seed}
                  onChange={(e) => setSeed(Number(e.target.value) || 0)}
                  className="studio-input flex-1 rounded-xl px-3 py-1.5 font-mono text-xs"
                />
                <button
                  type="button"
                  onClick={() => setSeed(Math.floor(Math.random() * 90000000) + 10000000)}
                  className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 text-[var(--text-secondary)] hover:text-[var(--accent)]"
                  title="生成随机种子"
                >
                  <Dices className="h-4 w-4" />
                </button>
              </div>
            </div>
          </div>

          {notice && (
            <div
              className={`rounded-xl border px-3 py-2 text-xs ${
                notice.ok
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--text-primary)]'
                  : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
              }`}
            >
              {notice.text}
            </div>
          )}

          <button
            type="button"
            disabled={submitting}
            onClick={handleSubmit}
            className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            <Play className="h-4 w-4" />
            <span>{submitting ? '正在提交白模迁移任务...' : '提交白模动作迁移'}</span>
            <PointsCostBadge pricingKey="replica" variant="on-accent" />
          </button>
        </div>
      </SplitScrollPane>

      <SplitScrollPane as="section" className="space-y-3 lg:col-span-5">
        <div className="text-xs font-semibold text-[var(--text-primary)]">白模动作迁移分段队列（{tasks.length}）</div>
        {tasks.length === 0 ? (
          <div className="studio-card rounded-2xl p-5 text-center text-xs text-[var(--text-muted)]">
            暂无迁移任务，配置左侧 @角色 与 @白模 后提交。
          </div>
        ) : (
          tasks.map((task) => {
            const tid = task.id || task.task_id || '';
            return (
              <div key={tid} className="space-y-1.5">
                <TaskProgressCard
                  task={task}
                  onCancel={onCancelTask}
                  onRetry={onRetryTask}
                  onReuse={handleReuse}
                />
                <div className="flex justify-end gap-1.5">
                  {confirmDeleteId === tid ? (
                    <>
                      <button
                        type="button"
                        disabled={deletingId === tid}
                        onClick={async () => {
                          setDeletingId(tid);
                          try {
                            await onDeleteTask(task);
                          } finally {
                            setDeletingId(null);
                            setConfirmDeleteId(null);
                          }
                        }}
                        className="rounded-md bg-[var(--status-err)] px-2 py-0.5 text-[11px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                      >
                        {deletingId === tid ? '删除中...' : '确认删除'}
                      </button>
                      <button
                        type="button"
                        onClick={() => setConfirmDeleteId(null)}
                        className="rounded-md border border-[var(--border-subtle)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]"
                      >
                        取消
                      </button>
                    </>
                  ) : (
                    <button
                      type="button"
                      onClick={() => setConfirmDeleteId(tid)}
                      className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] text-[var(--text-muted)] hover:text-[var(--status-err)]"
                    >
                      <Trash2 className="h-3 w-3" />
                      <span>删除任务</span>
                    </button>
                  )}
                </div>
              </div>
            );
          })
        )}
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
