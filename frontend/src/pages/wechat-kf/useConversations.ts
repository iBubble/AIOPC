import { useCallback, useEffect, useState } from 'react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { unwrapItems } from './utils';
import type { KfConversation, KfMessage, NoticeState } from './types';

function pickHandoverNote(c?: Partial<KfConversation>): string {
  return c?.handover_note ?? c?.handoff_note ?? '';
}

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
      const normalized = list.map((c) => ({ ...c, handover_note: pickHandoverNote(c) }));
      setConversations(normalized);
      setSelectedId((prev) => (prev && normalized.some((c) => c.id === prev) ? prev : normalized[0]?.id || ''));
    } catch (err) {
      setConversations([]);
      setSelectedId('');
      setMessages([]);
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '加载会话列表失败，请确认登录状态后重试' });
    } finally { setLoadingList(false); }
  }, []);

  const loadMessages = useCallback(async (convId: string) => {
    if (!convId) return;
    setLoadingMessages(true);
    try {
      const res = await api.get<{ handover_note?: string; handoff_note?: string } | unknown>(
        `/api/v1/kf/conversations/${encodeURIComponent(convId)}/messages`,
      );
      setMessages(unwrapItems<KfMessage>(res));
      if (res && typeof res === 'object') {
        const rec = res as { handover_note?: string; handoff_note?: string };
        if (typeof rec.handover_note === 'string' || typeof rec.handoff_note === 'string') {
          setHandoverNote(rec.handover_note ?? rec.handoff_note ?? '');
        }
      }
    } catch (err) {
      setMessages([]);
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '加载会话消息失败' });
    } finally { setLoadingMessages(false); }
  }, []);

  useEffect(() => { void loadConversations(); }, [loadConversations]);
  useAuthRefresh(() => { setNotice(null); void loadConversations(); });

  useEffect(() => {
    if (!selectedId) return;
    setHandoverNote(pickHandoverNote(conversations.find((c) => c.id === selectedId)));
    void loadMessages(selectedId);
  }, [selectedId, loadMessages]);

  useEffect(() => {
    const client = subscribeWorkspaceEvents(
      (eventName, data) => {
        setSseConnected(true);
        if (eventName !== 'kf.message' || !data || typeof data !== 'object') return;
        const incoming = data as Partial<KfMessage> & {
          conversation_id?: string; event?: string; status?: string;
          handover_note?: string; handoff_note?: string;
        };
        if (!incoming.conversation_id) return;
        if (incoming.event === 'takeover_changed' && incoming.status) {
          const nextNote = incoming.handover_note ?? incoming.handoff_note;
          setConversations((prev) =>
            prev.map((c) => (c.id === incoming.conversation_id
              ? { ...c, status: incoming.status as KfConversation['status'], handover_note: nextNote ?? c.handover_note }
              : c)),
          );
          return;
        }
        if (!incoming.content) return;
        const msg: KfMessage = {
          id: incoming.id || `sse_${Date.now()}`, conversation_id: incoming.conversation_id,
          direction: incoming.direction || 'inbound', source: incoming.source || 'customer',
          msg_type: incoming.msg_type || 'text', content: incoming.content,
          status: incoming.status, delivery_status: incoming.delivery_status,
          error_message: incoming.error_message, delivery_error: incoming.delivery_error,
          created_at: incoming.created_at || new Date().toISOString(),
        };
        setConversations((prev) => prev.map((c) =>
          c.id === msg.conversation_id
            ? { ...c, last_message_preview: msg.content, last_message_at: msg.created_at, unread_count: c.id === selectedId ? 0 : c.unread_count + 1 }
            : c,
        ));
        if (msg.conversation_id === selectedId) {
          setMessages((prev) => (prev.some((m) => m.id === msg.id) ? prev.map((m) => (m.id === msg.id ? { ...m, ...msg } : m)) : [...prev, msg]));
        }
      },
      {
        onOpen: () => { setSseConnected(true); void loadConversations(); if (selectedId) void loadMessages(selectedId); },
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
        action: mode === 'human' ? 'takeover' : 'release',
        status: mode, handover_note: handoverNote, handoff_note: handoverNote,
      });
      setNotice({ tone: 'ok', text: noteOnly ? '交接备注已保存' : mode === 'human' ? '已切换为人工接管中' : '已交还 AI 接待' });
      setConversations((prev) => prev.map((c) => (c.id === convId ? { ...c, status: mode, handover_note: handoverNote } : c)));
    } catch (err) {
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '切换接管状态失败' });
    } finally { setSubmittingTakeover(false); }
  };

  const sendReply = async (convId: string, content: string): Promise<boolean> => {
    setSendingReply(true);
    try {
      const saved = await api.post<Partial<KfMessage>>(`/api/v1/kf/conversations/${encodeURIComponent(convId)}/messages`, { content, msg_type: 'text' });
      const deliveryState = saved?.delivery_status || saved?.status;
      const errDetail = saved?.error || saved?.delivery_error || saved?.error_message;
      const msg: KfMessage = {
        id: saved?.id || `msg_${Date.now()}`, conversation_id: convId,
        direction: saved?.direction || 'outbound', source: saved?.source || 'human_agent',
        msg_type: saved?.msg_type || 'text', content: saved?.content || content,
        status: saved?.status, delivery_status: saved?.delivery_status,
        error: saved?.error, error_message: saved?.error_message, delivery_error: saved?.delivery_error,
        external_msg_id: saved?.external_msg_id, created_at: saved?.created_at || new Date().toISOString(),
      };
      setMessages((prev) => [...prev, msg]);
      if (deliveryState === 'failed') {
        setNotice({ tone: 'err', text: `消息已保存但企微发送失败：${errDetail || '请检查企业微信渠道配置或客户 48h 会话时效'}` });
      } else if (deliveryState === 'accepted') {
        setNotice({ tone: 'ok', text: '人工回复已提交 · 平台已受理' });
      } else {
        setNotice({ tone: 'ok', text: '人工回复消息已提交' });
      }
      return true;
    } catch (err) {
      // 后端落库失败回执（HTTP 502）时立即重新加载消息流展示「发送失败」真实回执
      void loadMessages(convId);
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '发送消息失败' });
      return false;
    } finally { setSendingReply(false); }
  };

  return {
    conversations, selectedId, messages, handoverNote, loadingList, loadingMessages,
    submittingTakeover, sendingReply, sseConnected, notice,
    setHandoverNote, setNotice, loadConversations, reloadMessages: () => void loadMessages(selectedId), selectConversation, takeover, sendReply,
  };
}
