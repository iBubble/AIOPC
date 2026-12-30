import { api, ApiError, getAuthToken } from '@/lib/api';
import { uploadFileChunked, uploadFileDirect } from '@/lib/uploader';
import type { MediaAsset, PaginatedData } from '@/types/api';
import type { AgentView, ChatAttachment, ChatHandoffCard, ChatMessage, ChatSession, ChatToolCall, PresetMode } from './types';
import { normalizeHandoffCardItem, normalizeToolCallItem } from './handoffUtils';
import { serializeAssistantPrompt } from './mentionsHelper';

function unwrapList<T>(res: T[] | PaginatedData<T> | { items?: T[] } | null | undefined): T[] {
  if (!res) return [];
  if (Array.isArray(res)) return res;
  if (Array.isArray(res.items)) return res.items;
  return [];
}

export async function listSessions(): Promise<ChatSession[]> {
  const res = await api.get<ChatSession[] | PaginatedData<ChatSession>>('/api/v1/chat/sessions');
  return unwrapList(res);
}

export async function createSession(payload: {
  title?: string;
  agent_view: AgentView;
  preset_mode: PresetMode;
  model_id: string;
}): Promise<ChatSession> {
  return api.post<ChatSession>('/api/v1/chat/sessions', payload);
}

export async function deleteSession(id: string): Promise<void> {
  await api.delete(`/api/v1/chat/sessions/${encodeURIComponent(id)}`);
}

export async function listMessages(sessionId: string): Promise<ChatMessage[]> {
  const res = await api.get<Record<string, unknown>[] | PaginatedData<Record<string, unknown>>>(
    `/api/v1/chat/sessions/${encodeURIComponent(sessionId)}/messages`,
  );
  return unwrapList(res).map((raw) => {
    const usage = (raw.token_usage && typeof raw.token_usage === 'object' ? raw.token_usage : {}) as Record<string, unknown>;
    const rawTools = Array.isArray(raw.tool_calls) ? raw.tool_calls : Array.isArray(usage.tool_calls) ? usage.tool_calls : [];
    const rawHandoffs = Array.isArray(raw.handoff_cards) ? raw.handoff_cards : Array.isArray(usage.handoff_cards) ? usage.handoff_cards : [];
    return {
      ...(raw as unknown as ChatMessage),
      tool_calls: rawTools.map((t, i) => normalizeToolCallItem((t || {}) as Record<string, unknown>, i)),
      handoff_cards: rawHandoffs.map((h, i) => normalizeHandoffCardItem((h || {}) as Record<string, unknown>, i)),
    };
  });
}

export async function uploadChatAttachment(
  file: File,
  onProgress?: (pct: number) => void,
): Promise<MediaAsset> {
  if (file.size > 10 * 1024 * 1024) {
    return uploadFileChunked({
      file,
      category: 'chat_attachment',
      onProgress: (p) => onProgress?.(p.percent),
    });
  }
  onProgress?.(35);
  const asset = await uploadFileDirect(file, 'chat_attachment');
  onProgress?.(100);
  return asset;
}

export interface StreamHandlers {
  onDelta: (chunk: { content?: string; reasoning?: string; messageId?: string }) => void;
  onToolCall?: (toolCall: ChatToolCall) => void;
  onHandoff?: (card: ChatHandoffCard) => void;
  onDone?: (meta?: { toolCalls?: ChatToolCall[]; handoffCards?: ChatHandoffCard[] }) => void;
}

async function consumeSseResponse(resp: Response, handlers: StreamHandlers): Promise<void> {
  const ct = resp.headers.get('content-type') || '';
  if (ct.includes('application/json')) {
    const json = (await resp.json()) as {
      code?: number;
      message?: string;
      data?: { content?: string; reasoning_content?: string; id?: string; message_id?: string };
    };
    if (!resp.ok || (typeof json.code === 'number' && json.code !== 0)) {
      throw new ApiError(json.message || `请求失败（HTTP ${resp.status}）`, json.code ?? resp.status, resp.status);
    }
    if (json.data) {
      handlers.onDelta({
        content: json.data.content || '',
        reasoning: json.data.reasoning_content || '',
        messageId: json.data.id || json.data.message_id,
      });
    }
    handlers.onDone?.();
    return;
  }
  if (!resp.ok || !resp.body) {
    throw new ApiError(`流式响应异常（HTTP ${resp.status}）`, resp.status, resp.status);
  }
  const reader = resp.body.getReader();
  const decoder = new TextDecoder('utf-8');
  let buffer = '';
  let currentEvent = 'message';
  let streamErr: string | null = null;
  let doneMeta: { toolCalls?: ChatToolCall[]; handoffCards?: ChatHandoffCard[] } | undefined;

  const parseLine = (raw: string) => {
    const line = raw.trim();
    if (!line) {
      currentEvent = 'message';
      return;
    }
    if (line.startsWith(':')) return;
    if (line.startsWith('event:')) {
      currentEvent = line.slice(6).trim() || 'message';
      return;
    }
    const dataStr = line.startsWith('data:') ? line.slice(5).trim() : line;
    if (!dataStr || dataStr === '[DONE]') return;
    try {
      const obj = JSON.parse(dataStr) as Record<string, unknown>;
      const errText =
        typeof obj.error === 'string'
          ? obj.error
          : obj.status === 'failed' && typeof obj.message === 'string'
            ? obj.message
            : currentEvent === 'chat.error'
              ? String(obj.message ?? obj.detail ?? '模型推理流式返回异常')
              : '';
      if (errText) {
        streamErr = errText;
        return;
      }
      if (
        currentEvent === 'chat.tool_call' ||
        currentEvent === 'chat.tool_result' ||
        currentEvent === 'chat.tool' ||
        currentEvent === 'tool_call'
      ) {
        handlers.onToolCall?.(normalizeToolCallItem(obj));
        return;
      }
      if (currentEvent === 'chat.handoff' || currentEvent === 'handoff') {
        const rawCard = (obj.card && typeof obj.card === 'object' ? obj.card : obj) as Record<string, unknown>;
        handlers.onHandoff?.(normalizeHandoffCardItem(rawCard));
        return;
      }
      if (currentEvent === 'chat.done') {
        const tcs = Array.isArray(obj.tool_calls)
          ? obj.tool_calls.map((t, i) => normalizeToolCallItem((t || {}) as Record<string, unknown>, i))
          : undefined;
        const hcs = Array.isArray(obj.handoff_cards)
          ? obj.handoff_cards.map((h, i) => normalizeHandoffCardItem((h || {}) as Record<string, unknown>, i))
          : undefined;
        if (tcs || hcs) doneMeta = { toolCalls: tcs, handoffCards: hcs };
        return;
      }
      const choices = obj.choices as Array<{ delta?: { content?: string; reasoning_content?: string } }> | undefined;
      const deltaObj = choices?.[0]?.delta;
      const content =
        (typeof obj.content === 'string' ? obj.content : undefined) ??
        (typeof obj.delta === 'string' ? obj.delta : undefined) ??
        deltaObj?.content;
      const reasoning =
        (typeof obj.reasoning_content === 'string' ? obj.reasoning_content : undefined) ??
        (typeof obj.reasoning === 'string' ? obj.reasoning : undefined) ??
        deltaObj?.reasoning_content;
      const messageId =
        (typeof obj.assistant_message_id === 'string' ? obj.assistant_message_id : undefined) ??
        (typeof obj.message_id === 'string' ? obj.message_id : undefined) ??
        (typeof obj.id === 'string' && !String(obj.id).startsWith('chatcmpl') ? obj.id : undefined);
      if (content || reasoning || messageId) {
        handlers.onDelta({ content, reasoning, messageId });
      }
    } catch {
      if (currentEvent === 'chat.error') {
        streamErr = dataStr;
      } else {
        handlers.onDelta({ content: dataStr });
      }
    }
  };

  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const parts = buffer.split(/\r?\n/);
    buffer = parts.pop() ?? '';
    parts.forEach(parseLine);
    if (streamErr) {
      await reader.cancel().catch(() => undefined);
      throw new ApiError(streamErr, 500, 500);
    }
  }
  if (buffer.trim()) parseLine(buffer);
  if (streamErr) throw new ApiError(streamErr, 500, 500);
  handlers.onDone?.(doneMeta);
}

export async function streamCompletion(
  sessionId: string,
  payload: {
    content: string;
    agent_view: AgentView;
    preset_mode: PresetMode;
    model_id: string;
    attachments: ChatAttachment[];
  },
  handlers: StreamHandlers,
  signal: AbortSignal,
): Promise<void> {
  const headers = new Headers({ 'Content-Type': 'application/json', Accept: 'text/event-stream' });
  const token = getAuthToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(`/api/v1/chat/sessions/${encodeURIComponent(sessionId)}/completions`, {
    method: 'POST',
    headers,
    signal,
    body: JSON.stringify({
      ...payload,
      content: serializeAssistantPrompt(payload.content),
      attachments: payload.attachments.map((a) => ({
        asset_id: a.asset_id || a.id,
        filename: a.filename,
        mime_type: a.mime_type,
        size: a.size,
      })),
    }),
  });
  await consumeSseResponse(resp, handlers);
}

export async function retryChatMessage(
  messageId: string,
  handlers: StreamHandlers,
  signal: AbortSignal,
): Promise<void> {
  const headers = new Headers({ Accept: 'text/event-stream' });
  const token = getAuthToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(`/api/v1/chat/messages/${encodeURIComponent(messageId)}/retry`, {
    method: 'POST',
    headers,
    signal,
  });
  await consumeSseResponse(resp, handlers);
}

export async function exportSessionMarkdown(session: ChatSession, fallbackMessages: ChatMessage[]): Promise<void> {
  let markdown = '';
  try {
    const headers = new Headers();
    const token = getAuthToken();
    if (token) headers.set('Authorization', `Bearer ${token}`);
    const resp = await fetch(`/api/v1/chat/sessions/${encodeURIComponent(session.id)}/export`, { headers });
    if (resp.ok) {
      const ct = resp.headers.get('content-type') || '';
      if (ct.includes('application/json')) {
        const j = (await resp.json()) as { data?: { markdown?: string; content?: string } };
        markdown = j.data?.markdown || j.data?.content || '';
      } else {
        markdown = await resp.text();
      }
    }
  } catch {
    // 后端未返回时使用当前会话本地消息兜底导出
  }
  if (!markdown.trim()) {
    markdown = [
      `# ${session.title}`,
      '',
      `- 通道：${session.agent_view === 'openclaw' ? 'OpenClaw 网关' : '超级智能体'}`,
      `- 模式：${session.preset_mode} · 模型：${session.model_id}`,
      '',
      ...fallbackMessages.flatMap((m) => [
        `## ${m.role === 'user' ? '用户' : 'AI 助手'}`,
        ...(m.reasoning_content ? ['> 思考链：', `> ${m.reasoning_content.replace(/\n/g, '\n> ')}`, ''] : []),
        m.content,
        '',
      ]),
    ].join('\n');
  }
  const blob = new Blob([markdown], { type: 'text/markdown;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `${(session.title || 'chat-session').replace(/[\\/:*?"<>|]/g, '_')}.md`;
  a.click();
  URL.revokeObjectURL(url);
}
