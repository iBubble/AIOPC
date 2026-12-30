import React, { useMemo, useRef, useState } from 'react';
import { FileText, Image as ImageIcon, Loader2, Paperclip, Send, Square, X } from 'lucide-react';
import {
  AtMentionComposer,
  type PickedLibraryAsset,
  type UploadedMediaSlotItem,
} from '@/components/common/AtMentionComposer';
import { PromptCraftTriggerButton } from '@/components/common/PromptCraftTriggerButton';
import type { MentionOption } from '@/types/api';
import {
  MAX_ATTACHMENT_BYTES,
  MAX_ATTACHMENTS,
  MODEL_OPTIONS,
  type AgentView,
  type ChatAttachment,
} from './types';

interface ChatComposerProps {
  agentView: AgentView;
  modelId: string;
  onModelChange: (id: string) => void;
  input: string;
  onInputChange: (v: string) => void;
  mentionOptions: MentionOption[];
  attachments: ChatAttachment[];
  onAddFiles: (files: File[]) => void;
  onRemoveAttachment: (id: string) => void;
  streaming: boolean;
  onSend: () => void;
  onStop: () => void;
}

export const ChatComposer: React.FC<ChatComposerProps> = ({
  agentView,
  modelId,
  onModelChange,
  input,
  onInputChange,
  mentionOptions,
  attachments,
  onAddFiles,
  onRemoveAttachment,
  streaming,
  onSend,
  onStop,
}) => {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [dragging, setDragging] = useState(false);
  const [tip, setTip] = useState<string | null>(null);
  const [pickedOptions, setPickedOptions] = useState<MentionOption[]>([]);

  const visibleModels = MODEL_OPTIONS.filter((m) => m.view === agentView);
  const uploadingAny = attachments.some((a) => a.uploading);
  const mergedOptions = useMemo(() => {
    const seen = new Set(mentionOptions.map((o) => o.id));
    return [...mentionOptions, ...pickedOptions.filter((o) => !seen.has(o.id))];
  }, [mentionOptions, pickedOptions]);

  const handleAttachLibraryAsset = (picked: PickedLibraryAsset) => {
    const id = (picked.assetId || picked.id || '').trim();
    if (!id) return;
    setPickedOptions((prev) =>
      prev.some((o) => o.id === id)
        ? prev
        : [...prev, { id, type: picked.type === 'character' ? 'character' : picked.type === 'motion' ? 'motion' : picked.type === 'voice' ? 'voice' : 'asset', label: picked.label, subtitle: picked.subtitle, thumbnail_url: picked.thumbnailUrl }],
    );
  };

  const uploadedMedia = useMemo<UploadedMediaSlotItem[]>(
    () =>
      attachments.map((att, idx) => ({
        kind: att.mime_type.startsWith('video/') ? 'video' : att.mime_type.startsWith('audio/') ? 'audio' : 'image',
        index: idx,
        id: att.id,
        assetId: att.asset_id,
        label: att.filename,
        thumbnailUrl: att.preview_url || att.url,
      })),
    [attachments],
  );

  const handleFiles = (rawList: FileList | File[]) => {
    const incoming = Array.from(rawList);
    if (attachments.length + incoming.length > MAX_ATTACHMENTS) {
      setTip(`单条消息最多附加 ${MAX_ATTACHMENTS} 个文件`);
      return;
    }
    const oversized = incoming.find((f) => f.size > MAX_ATTACHMENT_BYTES);
    if (oversized) {
      setTip(`文件「${oversized.name}」超出 64MB 限制`);
      return;
    }
    setTip(null);
    onAddFiles(incoming);
  };

  const handlePaste = (ev: React.ClipboardEvent<HTMLDivElement>) => {
    const files = Array.from(ev.clipboardData.files || []);
    if (files.length > 0) {
      ev.preventDefault();
      handleFiles(files);
    }
  };

  const handleDrop = (ev: React.DragEvent<HTMLDivElement>) => {
    ev.preventDefault();
    setDragging(false);
    if (ev.dataTransfer.files?.length) {
      handleFiles(ev.dataTransfer.files);
    }
  };

  return (
    <div
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={handleDrop}
      className={`border-t border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5 transition-colors ${
        dragging ? 'ring-2 ring-inset ring-[var(--accent)] bg-[var(--accent-soft)]' : ''
      }`}
    >
      {tip && (
        <div className="mb-2 flex items-center justify-between rounded-lg bg-[var(--status-warn-soft)] px-3 py-1.5 text-xs text-[var(--status-warn)]">
          <span>{tip}</span>
          <button type="button" onClick={() => setTip(null)} className="ml-2">
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      )}

      {attachments.length > 0 && (
        <div className="mb-2.5 flex flex-wrap gap-2">
          {attachments.map((att) => (
            <div
              key={att.id}
              className="flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs"
            >
              {att.preview_url ? (
                <img src={att.preview_url} alt={att.filename} className="h-7 w-7 rounded object-cover" />
              ) : att.mime_type.startsWith('image/') ? (
                <ImageIcon className="h-4 w-4 text-[var(--accent)]" />
              ) : (
                <FileText className="h-4 w-4 text-[var(--text-secondary)]" />
              )}
              <div className="max-w-[140px]">
                <div className="truncate font-medium text-[var(--text-primary)]">{att.filename}</div>
                <div className="font-mono text-[10px] text-[var(--text-muted)]">
                  {att.uploading ? `上传 ${att.progress ?? 0}%` : att.error ? '上传失败' : `${(att.size / 1024).toFixed(0)} KB`}
                </div>
              </div>
              {att.uploading ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin text-[var(--accent)]" />
              ) : (
                <button
                  type="button"
                  onClick={() => onRemoveAttachment(att.id)}
                  className="rounded p-0.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--status-err)]"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
          ))}
        </div>
      )}

      <div
        onPaste={handlePaste}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.shiftKey && !e.defaultPrevented && !e.nativeEvent.isComposing) {
            e.preventDefault();
            if (!streaming && !uploadingAny) onSend();
          }
        }}
        className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2 focus-within:border-[var(--accent)] focus-within:ring-2 focus-within:ring-[var(--accent-soft)]"
      >
        <AtMentionComposer
          rows={3}
          value={input}
          onChange={(nextVal) => onInputChange(nextVal)}
          options={mergedOptions}
          uploadedMedia={uploadedMedia}
          onAttachMedia={handleAttachLibraryAsset}
          disabled={streaming}
          ariaLabel="AI 智能助手提示词编辑器"
          placeholder={
            agentView === 'openclaw'
              ? '输入 OpenClaw 远程网关指令，键入 @ 引用素材/角色/导演策略（支持拖拽最多 8×64MB 附件）...'
              : '输入问题、脚本要求或键入 @ 直接引用素材/角色/导演策略（支持拖拽最多 8×64MB 附件，Enter 发送）...'
          }
        />

        <div className="mt-2 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2">
          <div className="flex flex-wrap items-center gap-2">
            <input
              ref={fileRef}
              type="file"
              multiple
              className="hidden"
              onChange={(e) => {
                if (e.target.files?.length) handleFiles(e.target.files);
                e.target.value = '';
              }}
            />
            <button
              type="button"
              disabled={attachments.length >= MAX_ATTACHMENTS}
              onClick={() => fileRef.current?.click()}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)] disabled:opacity-45"
            >
              <Paperclip className="h-3.5 w-3.5" />
              <span>附件 {attachments.length}/{MAX_ATTACHMENTS} (≤64MB)</span>
            </button>

            <PromptCraftTriggerButton
              label="技能指令库"
              title="新媒体文案、短剧脚本与表演运镜技能指令"
              defaultDomain="new_media_skill"
              moduleFilter="ai-assistant"
              onInsert={(txt) => onInputChange(input.trim() ? `${input.trim()}\n\n${txt}` : txt)}
            />

            <select
              value={modelId}
              onChange={(e) => onModelChange(e.target.value)}
              className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-primary)] focus:border-[var(--accent)] focus:outline-none"
            >
              {visibleModels.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.label} ({m.tag})
                </option>
              ))}
            </select>
          </div>

          {streaming ? (
            <button
              type="button"
              onClick={onStop}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--status-err)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:opacity-90"
            >
              <Square className="h-3.5 w-3.5 fill-current" />
              <span>停止生成</span>
            </button>
          ) : (
            <button
              type="button"
              disabled={uploadingAny || (!input.trim() && attachments.length === 0)}
              onClick={onSend}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-45"
            >
              <Send className="h-3.5 w-3.5" />
              <span>发送</span>
            </button>
          )}
        </div>
      </div>
    </div>
  );
};
