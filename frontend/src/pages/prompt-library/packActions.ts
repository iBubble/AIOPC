import { api, getAuthToken } from '@/lib/api';
import { FALLBACK_DIRECTOR_PACKS, FALLBACK_MASTER_PROMPTS } from './fallbackData';
import {
  normalizePromptsResponse,
  type DirectorPack,
  type MasterPromptItem,
} from './types';

function extractPacks(data: unknown): DirectorPack[] | null {
  if (Array.isArray(data)) return data as DirectorPack[];
  if (data && typeof data === 'object' && Array.isArray((data as { items?: unknown }).items)) {
    return (data as { items: DirectorPack[] }).items;
  }
  return null;
}

export async function fetchPromptLibraryData(): Promise<{
  packs: DirectorPack[];
  prompts: MasterPromptItem[];
  usingFallback: boolean;
}> {
  let fallback = false;
  let packs: DirectorPack[] = FALLBACK_DIRECTOR_PACKS;
  let prompts: MasterPromptItem[] = FALLBACK_MASTER_PROMPTS;

  try {
    const packRes = await api.get<unknown>('/api/v1/prompt-library/packs');
    const parsed = extractPacks(packRes);
    if (parsed) packs = parsed;
    else fallback = true;
  } catch {
    fallback = true;
  }

  try {
    const promptRes = await api.get<unknown>('/api/v1/prompt-library/prompts', {
      query: { page_size: 200 },
    });
    const parsed = normalizePromptsResponse(promptRes);
    if (parsed && parsed.length > 0) prompts = parsed;
    else fallback = true;
  } catch {
    fallback = true;
  }

  return { packs, prompts, usingFallback: fallback };
}

export async function exportDirectorPackZip(
  pack: DirectorPack,
): Promise<{ tone: 'ok' | 'warn'; message: string }> {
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
  } catch {
    // 进入本地 JSON 清单回退
  }

  const blob = new Blob([JSON.stringify(pack, null, 2)], {
    type: 'application/json;charset=utf-8',
  });
  triggerDownload(blob, `${pack.id}-director-pack.json`);
  return {
    tone: 'warn',
    message: '服务端 ZIP 打包通道暂未联机，已回退导出导演包 JSON 清单。',
  };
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
