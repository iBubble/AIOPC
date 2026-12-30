import { api, getAuthToken } from '@/lib/api';
import {
  normalizePromptsResponse,
  type DirectorPack,
  type MasterPromptItem,
} from './types';

function extractPacks(data: unknown): DirectorPack[] {
  if (Array.isArray(data)) return data as DirectorPack[];
  if (data && typeof data === 'object' && Array.isArray((data as { items?: unknown }).items)) {
    return (data as { items: DirectorPack[] }).items;
  }
  return [];
}

export async function fetchPromptLibraryData(): Promise<{
  packs: DirectorPack[];
  prompts: MasterPromptItem[];
  error?: string;
}> {
  let packs: DirectorPack[] = [];
  let prompts: MasterPromptItem[] = [];
  const errors: string[] = [];

  try {
    const packRes = await api.get<unknown>('/api/v1/prompt-library/packs');
    packs = extractPacks(packRes);
  } catch (err) {
    errors.push(err instanceof Error ? err.message : '加载导演包列表失败');
  }

  try {
    let page = 1;
    const allPrompts: MasterPromptItem[] = [];
    while (page <= 10) {
      const promptRes = await api.get<unknown>('/api/v1/prompt-library/prompts', {
        query: { page, page_size: 100 },
      });
      const chunk = normalizePromptsResponse(promptRes) ?? [];
      allPrompts.push(...chunk);
      const total =
        promptRes && typeof promptRes === 'object' && typeof (promptRes as { total?: unknown }).total === 'number'
          ? Number((promptRes as { total: number }).total)
          : allPrompts.length;
      if (chunk.length === 0 || allPrompts.length >= total) break;
      page += 1;
    }
    prompts = allPrompts;
  } catch (err) {
    errors.push(err instanceof Error ? err.message : '加载大师提示词库失败');
  }

  return { packs, prompts, error: errors.length > 0 ? errors.join('；') : undefined };
}

export async function deleteDirectorPack(packId: string): Promise<void> {
  await api.delete(`/api/v1/prompt-library/packs/${encodeURIComponent(packId)}`);
}

export async function exportDirectorPackZip(
  pack: DirectorPack,
): Promise<{ tone: 'ok' | 'err'; message: string }> {
  try {
    const token = getAuthToken();
    const headers = new Headers();
    if (token) headers.set('Authorization', `Bearer ${token}`);
    const resp = await fetch(`/api/v1/prompt-library/packs/${encodeURIComponent(pack.id)}/export`, {
      headers,
    });
    const ct = resp.headers.get('content-type') || '';
    if (resp.ok && !ct.includes('application/json')) {
      const blob = await resp.blob();
      triggerDownload(blob, `${pack.name || pack.id}.zip`);
      return { tone: 'ok', message: `已导出导演包压缩包 ${pack.name || pack.id}.zip` };
    }
    return { tone: 'err', message: `导出导演包 ZIP 失败（HTTP ${resp.status}）` };
  } catch (err) {
    return {
      tone: 'err',
      message: err instanceof Error ? `导出失败：${err.message}` : '导出导演包 ZIP 失败，请检查网络连接。',
    };
  }
}

function triggerDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1500);
}
