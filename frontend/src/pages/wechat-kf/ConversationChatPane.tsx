import React, { useEffect, useRef } from 'react';
import { Bot, Headset, Save, Send, StickyNote, User } from 'lucide-react';
import type { KfConversation, KfMessage, KfMessageSource } from './types';
import { formatShortTime } from './demoData';

interface ConversationChatPaneProps {
  conversation: KfConversation | null;
  messages: KfMessage[];
  loadingMessages: boolean;
  handoverNote: string;
  draftReply: string;
  submittingTakeover: boolean;
  sendingReply: boolean;
  onHandoverNoteChange: (val: string) => void;
  onSaveNote: () => void;
  onToggleTakeover: (targetMode: 'human' | 'ai') => void;
  onDraftReplyChange: (val: string) => void;
  onSendReply: () => void;
}

const SOURCE_META: Record<KfMessageSource, { label: string; tone: string }> = {
  customer: { label: '客户', tone: 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]' },
  rule_reply: { label: '关键词规则', tone: 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' },
  rule: { label: '关键词规则', tone: 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' },
  ai_agent: { label: 'AI 大脑', tone: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  ai: { label: 'AI 大脑', tone: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  human_agent: { label: '人工客服', tone: 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' },
  human: { label: '人工客服', tone: 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' },
};

/** 会话工作台右侧实时对话、交接备注与接管操作区 */
export const ConversationChatPane: React.FC<ConversationChatPaneProps> = ({
  conversation, messages, loadingMessages, handoverNote, draftReply,
  submittingTakeover, sendingReply, onHandoverNoteChange, onSaveNote,
  onToggleTakeover, onDraftReplyChange, onSendReply,
}) => {
  const bottomRef = useRef<HTMLDivElement | null>(null);
  useEffect(() => { bottomRef.current?.scrollIntoView({ behavior: 'smooth' }); }, [messages.length, conversation?.id]);

  if (!conversation) {
    return (
      <section className="studio-card flex h-[600px] items-center justify-center rounded-2xl p-6 lg:col-span-8">
        <p className="text-sm text-[var(--text-muted)]">请从左侧选择一位客户会话查看聊天记录或接管回复</p>
      </section>
    );
  }

  const isHuman = conversation.status === 'human';

  return (
    <section className="studio-card flex h-[600px] flex-col overflow-hidden rounded-2xl lg:col-span-8">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] px-5 py-3.5">
        <div className="flex min-w-0 items-center gap-2">
          <User className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{conversation.customer_name || conversation.external_user_id}</h3>
          <span className="font-mono text-[11px] text-[var(--text-muted)]">{conversation.external_user_id}</span>
        </div>
        <button
          type="button" disabled={submittingTakeover} onClick={() => onToggleTakeover(isHuman ? 'ai' : 'human')}
          className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors disabled:opacity-50 ${
            isHuman
              ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]'
              : 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
          }`}
        >
          {isHuman ? <Bot className="h-3.5 w-3.5" /> : <Headset className="h-3.5 w-3.5" />}
          <span>{isHuman ? '交还 AI 自动回复' : '一键人工接管'}</span>
        </button>
      </div>

      <div className="flex items-center gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-5 py-2">
        <StickyNote className="h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />
        <input type="text" value={handoverNote} onChange={(e) => onHandoverNoteChange(e.target.value)} placeholder="填写人工交接备注（如客户需求阶段、报价约定、跟进事项）..." className="studio-input flex-1 rounded-lg px-2.5 py-1 text-xs" />
        <button type="button" disabled={submittingTakeover} onClick={onSaveNote} className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50">
          <Save className="h-3 w-3" /><span>保存备注</span>
        </button>
      </div>

      <div className="flex-1 space-y-3 overflow-y-auto p-5">
        {loadingMessages ? (
          <div className="py-10 text-center text-xs text-[var(--text-muted)]">正在加载消息记录...</div>
        ) : messages.length === 0 ? (
          <div className="py-10 text-center text-xs text-[var(--text-muted)]">暂无消息记录</div>
        ) : (
          messages.map((msg) => {
            const isOutbound = msg.direction === 'outbound';
            const badge = SOURCE_META[msg.source] ?? SOURCE_META.customer;
            return (
              <div key={msg.id} className={`flex flex-col ${isOutbound ? 'items-end' : 'items-start'}`}>
                <div className="mb-1 flex items-center gap-2">
                  <span className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${badge.tone}`}>{badge.label}</span>
                  <span className="font-mono text-[10px] text-[var(--text-muted)]">{formatShortTime(msg.created_at)}</span>
                </div>
                <div className={`max-w-[78%] whitespace-pre-wrap rounded-2xl px-3.5 py-2.5 text-xs leading-relaxed ${
                  isOutbound ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-primary)]'
                }`}>
                  {msg.content}
                </div>
              </div>
            );
          })
        )}
        <div ref={bottomRef} />
      </div>

      <div className="border-t border-[var(--border-subtle)] p-3.5">
        <div className="flex items-end gap-2">
          <textarea
            rows={2} value={draftReply} onChange={(e) => onDraftReplyChange(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); onSendReply(); } }}
            placeholder={isHuman ? '输入人工回复消息（Enter 发送，Shift+Enter 换行）...' : '输入消息直接回复客户（记录为人工客服回复）...'}
            className="studio-input flex-1 resize-none rounded-xl px-3 py-2 text-xs leading-relaxed"
          />
          <button type="button" disabled={sendingReply || !draftReply.trim()} onClick={onSendReply} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            <Send className="h-3.5 w-3.5" /><span>{sendingReply ? '发送中' : '发送'}</span>
          </button>
        </div>
      </div>
    </section>
  );
};
