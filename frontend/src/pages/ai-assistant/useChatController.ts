import { useCallback, useEffect, useRef, useState } from 'react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { getAuthToken } from '@/lib/api';
import type { MentionOption } from '@/types/api';
import {
  createSession,
  deleteSession,
  exportSessionMarkdown,
  listMessages,
  listSessions,
  retryChatMessage,
  streamCompletion,
  uploadChatAttachment,
} from './api';
import { fetchAssistantMentions } from './mentionsHelper';
import type { AgentView, ChatAttachment, ChatHandoffCard, ChatMessage, ChatSession, ChatToolCall, PresetMode } from './types';

function mergeToolCalls(prev: ChatToolCall[] | undefined, next: ChatToolCall): ChatToolCall[] {
  const list = [...(prev ?? [])];
  const idx = list.findIndex((t) => t.id === next.id || (t.tool_name === next.tool_name && t.status === 'running'));
  if (idx >= 0) {
    list[idx] = { ...list[idx], ...next };
    return list;
  }
  return [...list, next];
}

function mergeHandoffCards(prev: ChatHandoffCard[] | undefined, next: ChatHandoffCard): ChatHandoffCard[] {
  const list = [...(prev ?? [])];
  if (list.some((c) => c.id === next.id)) return list;
  return [...list, next];
}

export function useChatController() {
  const [sessions, setSessions] = useState<ChatSession[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [loadingSessions, setLoadingSessions] = useState(true);
  const [loadingMsgs, setLoadingMsgs] = useState(false);
  const [agentView, setAgentView] = useState<AgentView>('super_agent');
  const [presetMode, setPresetMode] = useState<PresetMode>('deep_chat');
  const [modelId, setModelId] = useState('qwen3.8-27b');
  const [input, setInput] = useState('');
  const [attachments, setAttachments] = useState<ChatAttachment[]>([]);
  const [streaming, setStreaming] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [mentionOptions, setMentionOptions] = useState<MentionOption[]>([]);
  const abortRef = useRef<AbortController | null>(null);
  const skipLoadSessionIdRef = useRef<string | null>(null);

  const activeSession = sessions.find((s) => s.id === activeId) ?? null;

  const refreshSessions = useCallback(async () => {
    if (!getAuthToken()) {
      setSessions([]);
      setLoadingSessions(false);
      return;
    }
    setLoadingSessions(true);
    try {
      const items = await listSessions();
      setSessions(items);
      if (items.length > 0 && !activeId) {
        setActiveId(items[0].id);
        setAgentView(items[0].agent_view || 'super_agent');
        setPresetMode(items[0].preset_mode || 'deep_chat');
        if (items[0].model_id) setModelId(items[0].model_id);
      }
    } catch {
      setNotice('当前未登录或对话服务暂未就绪，登录后即可同步云端会话历史。');
    } finally {
      setLoadingSessions(false);
    }
  }, [activeId]);

  useEffect(() => {
    void refreshSessions();
    if (getAuthToken()) {
      void fetchAssistantMentions().then(setMentionOptions).catch(() => undefined);
    }
  }, [refreshSessions]);

  useAuthRefresh(() => {
    setNotice(null);
    void refreshSessions();
    if (getAuthToken()) {
      void fetchAssistantMentions().then(setMentionOptions).catch(() => undefined);
    }
  });

  useEffect(() => {
    if (!activeId) {
      setMessages([]);
      return;
    }
    if (skipLoadSessionIdRef.current === activeId) {
      skipLoadSessionIdRef.current = null;
      return;
    }
    let alive = true;
    setLoadingMsgs(true);
    listMessages(activeId)
      .then((list) => {
        if (alive) setMessages(list);
      })
      .catch(() => {
        if (alive) setMessages([]);
      })
      .finally(() => {
        if (alive) setLoadingMsgs(false);
      });
    return () => {
      alive = false;
    };
  }, [activeId]);

  const switchAgentView = (next: AgentView) => {
    setAgentView(next);
    setModelId(next === 'openclaw' ? 'openclaw-gateway' : 'qwen3.8-27b');
  };

  const ensureSession = async (titleHint?: string, modeOverride?: PresetMode): Promise<ChatSession> => {
    if (activeSession && activeSession.agent_view === agentView) return activeSession;
    const created = await createSession({
      title: (titleHint || '新对话').slice(0, 28),
      agent_view: agentView,
      preset_mode: modeOverride ?? presetMode,
      model_id: modelId,
    });
    skipLoadSessionIdRef.current = created.id;
    setSessions((prev) => [created, ...prev]);
    setActiveId(created.id);
    return created;
  };

  const handleCreate = async () => {
    try {
      const created = await createSession({
        title: agentView === 'openclaw' ? 'OpenClaw 网关会话' : '新多模态对话',
        agent_view: agentView,
        preset_mode: presetMode,
        model_id: modelId,
      });
      setSessions((prev) => [created, ...prev]);
      setActiveId(created.id);
      setMessages([]);
      setNotice(null);
    } catch (err) {
      setNotice(err instanceof Error ? err.message : '创建会话失败');
    }
  };

  const handleDelete = async (sess: ChatSession) => {
    try {
      await deleteSession(sess.id);
      setSessions((prev) => prev.filter((s) => s.id !== sess.id));
      if (activeId === sess.id) {
        setActiveId(null);
        setMessages([]);
      }
    } catch (err) {
      setNotice(err instanceof Error ? err.message : '删除会话失败');
    }
  };

  const handleAddFiles = async (files: File[]) => {
    for (const file of files) {
      const tempId = `att_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`;
      const previewUrl = file.type.startsWith('image/') ? URL.createObjectURL(file) : undefined;
      setAttachments((prev) => [
        ...prev,
        { id: tempId, filename: file.name, mime_type: file.type || 'application/octet-stream', size: file.size, preview_url: previewUrl, uploading: true, progress: 5 },
      ]);
      try {
        const asset = await uploadChatAttachment(file, (pct) => {
          setAttachments((prev) => prev.map((a) => (a.id === tempId ? { ...a, progress: pct } : a)));
        });
        setAttachments((prev) =>
          prev.map((a) => (a.id === tempId ? { ...a, asset_id: asset.id, url: asset.url, uploading: false, progress: 100 } : a)),
        );
      } catch (err) {
        setAttachments((prev) =>
          prev.map((a) => (a.id === tempId ? { ...a, uploading: false, error: err instanceof Error ? err.message : '上传失败' } : a)),
        );
      }
    }
  };

  const sendText = async (overrideText?: string, modeOverride?: PresetMode) => {
    const text = (overrideText ?? input).trim();
    const readyAtts = attachments.filter((a) => !a.uploading && !a.error);
    if (!text && readyAtts.length === 0) return;
    if (modeOverride) setPresetMode(modeOverride);
    setNotice(null);
    const modeToUse = modeOverride ?? presetMode;
    try {
      const sess = await ensureSession(text || readyAtts[0]?.filename, modeToUse);
      const userMsg: ChatMessage = {
        id: `usr_${Date.now()}`,
        session_id: sess.id,
        role: 'user',
        content: text,
        attachments: readyAtts,
        status: 'completed',
      };
      const asstId = `asst_${Date.now()}`;
      let currentAsstId = asstId;
      const asstMsg: ChatMessage = { id: asstId, session_id: sess.id, role: 'assistant', content: '', reasoning_content: '', status: 'streaming' };
      setMessages((prev) => [...prev, userMsg, asstMsg]);
      if (!overrideText) setInput('');
      setAttachments([]);
      setStreaming(true);

      const ctrl = new AbortController();
      abortRef.current = ctrl;
      await streamCompletion(
        sess.id,
        { content: text, agent_view: agentView, preset_mode: modeToUse, model_id: modelId, attachments: readyAtts },
        {
          onDelta: ({ content, reasoning, messageId }) => {
            const targetId = currentAsstId;
            const nextId = messageId && messageId !== targetId ? messageId : targetId;
            if (nextId !== currentAsstId) currentAsstId = nextId;
            setMessages((prev) =>
              prev.map((m) =>
                m.id === targetId
                  ? {
                      ...m,
                      id: nextId,
                      content: m.content + (content || ''),
                      reasoning_content: (m.reasoning_content || '') + (reasoning || ''),
                    }
                  : m,
              ),
            );
          },
          onToolCall: (tc) => {
            const targetId = currentAsstId;
            setMessages((prev) =>
              prev.map((m) => (m.id === targetId ? { ...m, tool_calls: mergeToolCalls(m.tool_calls, tc) } : m)),
            );
          },
          onHandoff: (card) => {
            const targetId = currentAsstId;
            setMessages((prev) =>
              prev.map((m) =>
                m.id === targetId ? { ...m, handoff_cards: mergeHandoffCards(m.handoff_cards, card) } : m,
              ),
            );
          },
          onDone: (finalMeta) => {
            const finalId = currentAsstId;
            setMessages((prev) =>
              prev.map((m) =>
                m.id === finalId
                  ? {
                      ...m,
                      status: 'completed',
                      tool_calls: finalMeta?.toolCalls?.length ? finalMeta.toolCalls : m.tool_calls,
                      handoff_cards: finalMeta?.handoffCards?.length ? finalMeta.handoffCards : m.handoff_cards,
                    }
                  : m,
              ),
            );
          },
        },
        ctrl.signal,
      );
    } catch (err) {
      const aborted = err instanceof DOMException && err.name === 'AbortError';
      setMessages((prev) =>
        prev.map((m, idx) =>
          idx === prev.length - 1 && m.role === 'assistant'
            ? { ...m, status: aborted ? 'stopped' : 'failed', content: m.content || (aborted ? '（已手动停止生成）' : `请求失败：${err instanceof Error ? err.message : '未知错误'}`) }
            : m,
        ),
      );
    } finally {
      abortRef.current = null;
      setStreaming(false);
    }
  };

  const handleStop = () => abortRef.current?.abort();

  const handleRetry = async (msg: ChatMessage) => {
    if (streaming) return;
    setStreaming(true);
    setMessages((prev) => prev.map((m) => (m.id === msg.id ? { ...m, content: '', reasoning_content: '', status: 'streaming' } : m)));
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    try {
      await retryChatMessage(
        msg.id,
        {
          onDelta: ({ content, reasoning }) => {
            setMessages((prev) =>
              prev.map((m) =>
                m.id === msg.id
                  ? { ...m, content: m.content + (content || ''), reasoning_content: (m.reasoning_content || '') + (reasoning || '') }
                  : m,
              ),
            );
          },
          onToolCall: (tc) => {
            setMessages((prev) =>
              prev.map((m) => (m.id === msg.id ? { ...m, tool_calls: mergeToolCalls(m.tool_calls, tc) } : m)),
            );
          },
          onHandoff: (card) => {
            setMessages((prev) =>
              prev.map((m) =>
                m.id === msg.id ? { ...m, handoff_cards: mergeHandoffCards(m.handoff_cards, card) } : m,
              ),
            );
          },
          onDone: (finalMeta) =>
            setMessages((prev) =>
              prev.map((m) =>
                m.id === msg.id
                  ? {
                      ...m,
                      status: 'completed',
                      tool_calls: finalMeta?.toolCalls?.length ? finalMeta.toolCalls : m.tool_calls,
                      handoff_cards: finalMeta?.handoffCards?.length ? finalMeta.handoffCards : m.handoff_cards,
                    }
                  : m,
              ),
            ),
        },
        ctrl.signal,
      );
    } catch (err) {
      const aborted = err instanceof DOMException && err.name === 'AbortError';
      setMessages((prev) => prev.map((m) => (m.id === msg.id ? { ...m, status: aborted ? 'stopped' : 'failed' } : m)));
    } finally {
      abortRef.current = null;
      setStreaming(false);
    }
  };

  const handleExport = (sess: ChatSession) => {
    void exportSessionMarkdown(sess, sess.id === activeId ? messages : []);
  };

  return {
    sessions, activeId, activeSession, messages, loadingSessions, loadingMsgs,
    agentView, presetMode, modelId, input, mentionOptions, attachments, streaming, notice,
    setActiveId, setPresetMode, setModelId, setInput, setNotice, switchAgentView,
    handleCreate, handleDelete, handleAddFiles,
    handleRemoveAttachment: (id: string) => setAttachments((prev) => prev.filter((a) => a.id !== id)),
    sendText, handleStop, handleRetry, handleExport,
    selectSession: (s: ChatSession) => {
      setActiveId(s.id);
      setAgentView(s.agent_view || 'super_agent');
      setPresetMode(s.preset_mode || 'deep_chat');
      if (s.model_id) setModelId(s.model_id);
    },
  };
}
