import { useCallback, useEffect, useState } from 'react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { FALLBACK_CONVERSATIONS, FALLBACK_MESSAGES, isGracefulFallbackError, unwrapItems } from './demoData';
import type { KfConversation, KfMessage, NoticeState } from './types';

/** 封装会话工作台 REST + SSE 状态管理逻辑 */
export function useConversations() {
  const [conversations, setConversations] = useState<KfConversation[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [messages, setMessages] = useState<KfMessage[]>([]);
  const [handoverNote, setHandoverNote] = useState('');
  const [loadingList, setLoadingList] = useState(false);
  const [loadingMessages, setLoadingMessages] = useState(false);
  const [submittingTakeover, setSubmittingTakeover] = useState(false);
  const [sendingReply, setSendingReply] = useState(false);
  const [sseConnected, setSseConnected] = useState(false);
  const [notice, setNotice] = useState<NoticeState | null>(null);

  const loadConversations = useCallback(async () => {
    setLoadingList(true);
    try {
      const list = unwrapItems<KfConversation>(await api.get<unknown>('/api/v1/kf/conversations'));
      setConversations(list);
      setSelectedId((prev) => prev || list[0]?.id || '');
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        setConversations((prev) => (prev.length > 0 ? prev : FALLBACK_CONVERSATIONS));
        setSelectedId((prev) => prev || FALLBACK_CONVERSATIONS[0].id);
        setNotice({ tone: 'info', text: '后端会话接口暂未联机，当前展示示例会话供界面联调与体验。' });
      } else {
        setNotice({ tone: 'err', text: err instanceof Error ? err.message : '加载会话列表失败' });
      }
    } finally { setLoadingList(false); }
  }, []);

  const loadMessages = useCallback(async (convId: string) => {
    if (!convId) return;
    setLoadingMessages(true);
    try {
      setMessages(unwrapItems<KfMessage>(await api.get<unknown>(`/api/v1/kf/conversations/${encodeURIComponent(convId)}/messages`)));
    } catch (err) {
      if (isGracefulFallbackError(err)) setMessages(FALLBACK_MESSAGES[convId] ?? []);
      else setNotice({ tone: 'err', text: err instanceof Error ? err.message : '加载会话消息失败' });
    } finally { setLoadingMessages(false); }
  }, []);

  useEffect(() => { void loadConversations(); }, [loadConversations]);

  useAuthRefresh(() => {
    setNotice(null);
    void loadConversations();
  });

  useEffect(() => {
    if (!selectedId) return;
    setHandoverNote(conversations.find((c) => c.id === selectedId)?.handover_note ?? '');
    void loadMessages(selectedId);
  }, [selectedId, loadMessages]);

  useEffect(() => {
    const client = subscribeWorkspaceEvents(
      (eventName, data) => {
        setSseConnected(true);
        if (eventName !== 'kf.message' || !data || typeof data !== 'object') return;
        const incoming = data as Partial<KfMessage> & { conversation_id?: string; event?: string; status?: 'ai' | 'human' | 'closed'; handover_note?: string };
        if (!incoming.conversation_id) return;
        if (incoming.event === 'takeover_changed' && incoming.status) {
          setConversations((prev) => prev.map((c) => (c.id === incoming.conversation_id ? { ...c, status: incoming.status!, handover_note: incoming.handover_note ?? c.handover_note } : c)));
          return;
        }
        if (!incoming.content) return;
        const msg: KfMessage = {
          id: incoming.id || `sse_${Date.now()}`, conversation_id: incoming.conversation_id,
          direction: incoming.direction || 'inbound', source: incoming.source || 'customer',
          msg_type: incoming.msg_type || 'text', content: incoming.content,
          created_at: incoming.created_at || new Date().toISOString(),
        };
        setConversations((prev) => prev.map((c) =>
          c.id === msg.conversation_id
            ? { ...c, last_message_preview: msg.content, last_message_at: msg.created_at, unread_count: c.id === selectedId ? 0 : c.unread_count + 1 }
            : c,
        ));
        if (msg.conversation_id === selectedId) {
          setMessages((prev) => (prev.some((m) => m.id === msg.id) ? prev : [...prev, msg]));
        }
      },
      {
        onOpen: () => {
          setSseConnected(true);
          void loadConversations();
          if (selectedId) void loadMessages(selectedId);
        },
        onError: () => setSseConnected(false),
      },
    );
    return () => client.close();
  }, [selectedId, loadConversations, loadMessages]);

  const selectConversation = (id: string) => {
    setSelectedId(id);
    setConversations((prev) => prev.map((c) => (c.id === id ? { ...c, unread_count: 0 } : c)));
  };

  const takeover = async (convId: string, mode: 'human' | 'ai', noteOnly = false) => {
    setSubmittingTakeover(true);
    try {
      await api.post(`/api/v1/kf/conversations/${encodeURIComponent(convId)}/takeover`, {
        action: mode === 'human' ? 'takeover' : 'release', status: mode, handover_note: handoverNote,
      });
      setNotice({ tone: 'ok', text: noteOnly ? '交接备注已保存' : mode === 'human' ? '已切换为人工接管模式' : '已交还 AI 自动回复' });
    } catch (err) {
      if (!isGracefulFallbackError(err)) {
        setNotice({ tone: 'err', text: err instanceof Error ? err.message : '操作失败' });
        setSubmittingTakeover(false);
        return;
      }
      setNotice({ tone: 'warn', text: '服务端暂未就绪，已在本地状态模拟更新接管状态与交接备注。' });
    }
    setConversations((prev) => prev.map((c) => (c.id === convId ? { ...c, status: mode, handover_note: handoverNote } : c)));
    setSubmittingTakeover(false);
  };

  const sendReply = async (convId: string, content: string): Promise<boolean> => {
    setSendingReply(true);
    const localMsg: KfMessage = {
      id: `local_${Date.now()}`, conversation_id: convId, direction: 'outbound',
      source: 'human_agent', msg_type: 'text', content, created_at: new Date().toISOString(),
    };
    try {
      const saved = await api.post<Partial<KfMessage>>(`/api/v1/kf/conversations/${encodeURIComponent(convId)}/messages`, { content, msg_type: 'text' });
      setMessages((prev) => [...prev, { ...localMsg, ...saved, content: saved?.content || content }]);
      setNotice({ tone: 'ok', text: '人工回复消息已发送' });
      return true;
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        setMessages((prev) => [...prev, localMsg]);
        setNotice({ tone: 'warn', text: '服务端暂未就绪，消息已追加至本地对话预览。' });
        return true;
      }
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '发送消息失败' });
      return false;
    } finally { setSendingReply(false); }
  };

  return {
    conversations, selectedId, messages, handoverNote, loadingList, loadingMessages,
    submittingTakeover, sendingReply, sseConnected, notice,
    setHandoverNote, setNotice, loadConversations, selectConversation, takeover, sendReply,
  };
}
