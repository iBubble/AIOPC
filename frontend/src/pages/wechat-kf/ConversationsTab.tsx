import React, { useMemo, useState } from 'react';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { NoticeBanner } from './NoticeBanner';
import { ConversationListPane, type ConversationFilter } from './ConversationListPane';
import { ConversationChatPane } from './ConversationChatPane';
import { useConversations } from './useConversations';

/** 02-1 会话工作台：实时会话列表、人工接管/交还 AI、交接备注与 SSE 增量消息 */
export const ConversationsTab: React.FC = () => {
  const [filter, setFilter] = useState<ConversationFilter>('all');
  const [search, setSearch] = useState('');
  const [draftReply, setDraftReply] = useState('');
  const state = useConversations();

  const filteredConversations = useMemo(() => {
    const q = search.trim().toLowerCase();
    return state.conversations.filter((c) => {
      if (filter === 'unread' && c.unread_count <= 0) return false;
      if (filter === 'human' && c.status !== 'human') return false;
      if (!q) return true;
      return (
        c.customer_name.toLowerCase().includes(q) ||
        c.external_user_id.toLowerCase().includes(q) ||
        c.last_message_preview.toLowerCase().includes(q)
      );
    });
  }, [state.conversations, filter, search]);

  const activeConversation = useMemo(
    () => state.conversations.find((c) => c.id === state.selectedId) ?? null,
    [state.conversations, state.selectedId],
  );

  const handleSend = async () => {
    if (!activeConversation || !draftReply.trim()) return;
    const ok = await state.sendReply(activeConversation.id, draftReply.trim());
    if (ok) setDraftReply('');
  };

  return (
    <div className="space-y-4">
      <NoticeBanner notice={state.notice} onClose={() => state.setNotice(null)} />
      <SplitScrollGrid breakpoint="lg" gap="4">
        <SplitScrollPane innerScroll className="lg:col-span-4">
          <ConversationListPane
            conversations={filteredConversations}
            selectedId={state.selectedId}
            filter={filter}
            search={search}
            loading={state.loadingList}
            sseConnected={state.sseConnected}
            onFilterChange={setFilter}
            onSearchChange={setSearch}
            onSelect={state.selectConversation}
            onRefresh={() => void state.loadConversations()}
          />
        </SplitScrollPane>
        <SplitScrollPane innerScroll className="lg:col-span-8">
          <ConversationChatPane
            conversation={activeConversation}
            messages={state.messages}
            loadingMessages={state.loadingMessages}
            handoverNote={state.handoverNote}
            draftReply={draftReply}
            submittingTakeover={state.submittingTakeover}
            sendingReply={state.sendingReply}
            onHandoverNoteChange={state.setHandoverNote}
            onSaveNote={() => {
              if (!activeConversation) return;
              void state.takeover(activeConversation.id, activeConversation.status === 'human' ? 'human' : 'ai', true);
            }}
            onToggleTakeover={(mode) => {
              if (!activeConversation) return;
              void state.takeover(activeConversation.id, mode);
            }}
            onDraftReplyChange={setDraftReply}
            onReloadMessages={state.reloadMessages}
            onSendReply={() => void handleSend()}
          />
        </SplitScrollPane>
      </SplitScrollGrid>
    </div>
  );
};
