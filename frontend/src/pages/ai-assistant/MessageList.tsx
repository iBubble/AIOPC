import React, { useEffect, useRef, useState } from 'react';
import {
  Bot,
  Brain,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  FileText,
  Image as ImageIcon,
  Paperclip,
  RotateCcw,
  Sparkles,
  UserRound,
} from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import { PRESET_MODES, type ChatMessage } from './types';
import { HandoffActionList, ToolCallProgressList } from './ToolHandoffCards';

function formatReadableContent(raw: string): string {
  return String(raw || '').replace(
    /@\[(?:character|asset|motion|voice|director_strategy|image|video|audio):([^|\]]+)\|([^\]]+)\]/gi,
    (_m, _id, label) => `@${label}`,
  );
}

interface MessageListProps {
  messages: ChatMessage[];
  loading: boolean;
  onQuickPrompt: (prompt: string, mode: (typeof PRESET_MODES)[number]['id']) => void;
  onRetry: (message: ChatMessage) => void;
}

const ReasoningCollapse: React.FC<{ text: string; streaming: boolean }> = ({ text, streaming }) => {
  const [open, setOpen] = useState(streaming);
  useEffect(() => {
    if (streaming) setOpen(true);
  }, [streaming]);

  return (
    <div className="mb-2.5 overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center gap-2 px-3 py-2 text-left text-xs font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]"
      >
        <Brain className="h-3.5 w-3.5 text-[var(--accent)]" />
        <span>{streaming ? '深度思考链推导中...' : '查看深度思考过程'}</span>
        <span className="font-mono text-[10px] text-[var(--text-muted)]">{text.length} 字</span>
        <span className="ml-auto text-[var(--text-muted)]">
          {open ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
        </span>
      </button>
      {open && (
        <div className="border-t border-[var(--border-subtle)] px-3 py-2.5 font-mono text-xs leading-relaxed text-[var(--text-muted)] whitespace-pre-wrap">
          {text}
        </div>
      )}
    </div>
  );
};

export const MessageList: React.FC<MessageListProps> = ({
  messages,
  loading,
  onQuickPrompt,
  onRetry,
}) => {
  const endRef = useRef<HTMLDivElement | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
  }, [messages.length, messages[messages.length - 1]?.content]);

  const handleCopy = async (msg: ChatMessage) => {
    if (await copyTextToClipboard(msg.content)) {
      setCopiedId(msg.id);
      window.setTimeout(() => setCopiedId(null), 1600);
    }
  };

  if (loading && messages.length === 0) {
    return (
      <div className="flex flex-1 items-center justify-center text-xs text-[var(--text-muted)]">
        正在载入对话上下文...
      </div>
    );
  }

  if (messages.length === 0) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center px-4 py-8">
        <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]">
          <Sparkles className="h-6 w-6" />
        </div>
        <h2 className="mt-4 text-base font-semibold text-[var(--text-primary)]">
          AI 智能助手 · 多模态创作中枢
        </h2>
        <p className="mt-1 max-w-md text-center text-xs leading-relaxed text-[var(--text-secondary)]">
          直连本地 Qwen3.8-27B 与 OpenClaw 远程网关，支持粘贴/拖拽最多 8 个图片、视频与文档附件。
        </p>

        <div className="mt-6 grid w-full max-w-2xl grid-cols-1 gap-3 sm:grid-cols-2">
          {PRESET_MODES.map((m) => (
            <button
              key={m.id}
              type="button"
              onClick={() => onQuickPrompt(m.samplePrompt, m.id)}
              className="group rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 text-left transition-all hover:border-[var(--accent-border)] hover:bg-[var(--bg-surface)]"
            >
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-[var(--text-primary)]">{m.label}</span>
                <span className="text-[11px] text-[var(--accent)] opacity-0 transition-opacity group-hover:opacity-100">
                  立即发送 →
                </span>
              </div>
              <p className="mt-1 text-[11px] text-[var(--text-muted)]">{m.desc}</p>
              <p className="mt-2 line-clamp-2 text-xs leading-relaxed text-[var(--text-secondary)]">
                {m.samplePrompt}
              </p>
            </button>
          ))}
        </div>
      </div>
    );
  }

  return (
    <div className="flex-1 space-y-5 overflow-y-auto overscroll-y-contain px-4 py-5 sm:px-6">
      {messages.map((msg) => {
        const isUser = msg.role === 'user';
        return (
          <div key={msg.id} className={`flex gap-3 ${isUser ? 'flex-row-reverse' : 'flex-row'}`}>
            <div
              className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-xl border ${
                isUser
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-primary)]'
              }`}
            >
              {isUser ? <UserRound className="h-4 w-4" /> : <Bot className="h-4 w-4" />}
            </div>

            <div className={`min-w-0 max-w-[84%] ${isUser ? 'items-end text-right' : 'flex-1'}`}>
              {!isUser && msg.reasoning_content && (
                <ReasoningCollapse text={msg.reasoning_content} streaming={msg.status === 'streaming'} />
              )}

              {!isUser && <ToolCallProgressList toolCalls={msg.tool_calls} />}

              {msg.attachments && msg.attachments.length > 0 && (
                <div className={`mb-2 flex flex-wrap gap-1.5 ${isUser ? 'justify-end' : 'justify-start'}`}>
                  {msg.attachments.map((att) => (
                    <span
                      key={att.id}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)]"
                    >
                      {att.mime_type.startsWith('image/') ? (
                        <ImageIcon className="h-3.5 w-3.5 text-[var(--accent)]" />
                      ) : att.mime_type.includes('text') ? (
                        <FileText className="h-3.5 w-3.5 text-[var(--status-ok)]" />
                      ) : (
                        <Paperclip className="h-3.5 w-3.5 text-[var(--text-muted)]" />
                      )}
                      <span className="max-w-[160px] truncate">{att.filename}</span>
                    </span>
                  ))}
                </div>
              )}

              <div
                className={`inline-block rounded-2xl px-4 py-3 text-left text-sm leading-relaxed whitespace-pre-wrap break-words ${
                  isUser
                    ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                    : 'border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-primary)]'
                }`}
              >
                {formatReadableContent(msg.content) || (msg.status === 'streaming' ? '正在执行智能分析与回复...' : '')}
                {msg.status === 'streaming' && (
                  <span className="ml-1 inline-block h-3.5 w-1.5 animate-pulse rounded-sm bg-[var(--accent)] align-middle" />
                )}
              </div>

              {!isUser && <HandoffActionList cards={msg.handoff_cards} />}

              {!isUser && msg.status !== 'streaming' && (
                <div className="mt-1.5 flex items-center gap-2 text-[11px] text-[var(--text-muted)]">
                  {msg.status === 'stopped' && (
                    <span className="rounded bg-[var(--status-warn-soft)] px-1.5 py-0.5 text-[var(--status-warn)]">
                      已手动停止
                    </span>
                  )}
                  {msg.status === 'failed' && (
                    <span className="rounded bg-[var(--status-err-soft)] px-1.5 py-0.5 text-[var(--status-err)]">
                      生成失败
                    </span>
                  )}
                  <button
                    type="button"
                    onClick={() => handleCopy(msg)}
                    className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  >
                    {copiedId === msg.id ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
                    <span>{copiedId === msg.id ? '已复制' : '复制'}</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => onRetry(msg)}
                    className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 hover:bg-[var(--bg-hover)] hover:text-[var(--accent)]"
                  >
                    <RotateCcw className="h-3 w-3" />
                    <span>重试</span>
                  </button>
                </div>
              )}
            </div>
          </div>
        );
      })}
      <div ref={endRef} />
    </div>
  );
};
