import { api } from '@/lib/api';
import { GRID_PRESET_MAP } from './constants';
import { appendAssetAuthToken, unwrapVideoList } from './helpers';
import type { GridCellItem } from './types';

export interface InspectedShotPromptSeed {
  index?: number;
  asset_id?: string;
  url?: string;
  title?: string;
  duration_sec?: number;
  visual_prompt?: string;
  motion_prompt?: string;
}

export function buildGridCellsFromResponse(
  res: unknown,
  gridCount: 6 | 9 | 18 | 25,
  removeBadge: boolean,
  presetShots?: InspectedShotPromptSeed[],
): GridCellItem[] {
  const preset = GRID_PRESET_MAP[gridCount];
  const rawCells = unwrapVideoList<Record<string, unknown>>(res);
  const byIdx = new Map<number, InspectedShotPromptSeed>();
  if (Array.isArray(presetShots)) {
    for (const s of presetShots) {
      if (s.index) byIdx.set(s.index, s);
    }
  }
  return rawCells.map((c, idx) => {
    const shotNo = Number(c.index ?? idx + 1);
    const seed = byIdx.get(shotNo);
    const assetId = typeof c.asset_id === 'string' ? c.asset_id : undefined;
    const rawUrl = String(c.url ?? c.image_url ?? '');
    const url = rawUrl && !rawUrl.includes('/media/s/')
      ? appendAssetAuthToken(rawUrl)
      : assetId
        ? appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`)
        : rawUrl;
    const dur = seed?.duration_sec === 1 ? 1 : seed?.duration_sec === 2 ? 2 : preset.longShots.includes(shotNo) ? 2 : 1;
    return {
      id: String(c.id ?? `cell_${shotNo}`),
      index: shotNo,
      url,
      asset_id: assetId,
      durationSec: dur,
      excluded: false,
      skipWriting: false,
      editPrompt: seed?.motion_prompt?.trim() || '',
      visualPrompt: seed?.visual_prompt?.trim() || undefined,
      shotTitle: seed?.title?.trim() || undefined,
      inpaintPrompt: '',
      badgeRemoved: Boolean(c.badge_removed ?? removeBadge),
      writeError: '',
      failedWriter: null,
      needsReplacement: false,
      repairOriginal: null,
      repairComplete: false,
    };
  });
}

export function buildGridCellsFromInspect(
  shots: InspectedShotPromptSeed[],
  gridCount: 6 | 9 | 18 | 25,
): GridCellItem[] {
  const preset = GRID_PRESET_MAP[gridCount];
  return shots.map((s, idx) => {
    const shotNo = Number(s.index ?? idx + 1);
    const assetId = typeof s.asset_id === 'string' ? s.asset_id : undefined;
    const rawUrl = String(s.url ?? '');
    const url = rawUrl
      ? appendAssetAuthToken(rawUrl)
      : assetId
        ? appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`)
        : '';
    return {
      id: `inspect_${shotNo}_${assetId || idx}`,
      index: shotNo,
      url,
      asset_id: assetId,
      durationSec: s.duration_sec === 1 ? 1 : s.duration_sec === 2 ? 2 : preset.longShots.includes(shotNo) ? 2 : 1,
      excluded: false,
      skipWriting: false,
      editPrompt: s.motion_prompt?.trim() || '',
      visualPrompt: s.visual_prompt?.trim() || undefined,
      shotTitle: s.title?.trim() || undefined,
      inpaintPrompt: '',
      badgeRemoved: false,
      writeError: '',
      failedWriter: null,
      needsReplacement: false,
      repairOriginal: null,
      repairComplete: false,
    };
  });
}

export function getPendingAiShots(cells: GridCellItem[], writer: string): GridCellItem[] {
  return cells.filter(
    (c) =>
      !c.excluded &&
      !c.editPrompt.trim() &&
      !c.skipWriting &&
      !c.needsReplacement &&
      c.failedWriter !== writer,
  );
}

export function computeShotTimeline(cells: GridCellItem[]): Array<{ cell: GridCellItem; startSec: number; endSec: number }> {
  let cursor = 0;
  return cells.map((cell) => {
    const startSec = cursor;
    const endSec = cursor + (cell.excluded ? 0 : cell.durationSec);
    cursor = endSec;
    return { cell, startSec, endSec };
  });
}

export function validateGridComposeReady(
  cells: GridCellItem[],
  gridCount: 6 | 9 | 18 | 25,
  scope: 'all' | 'kept',
): { ok: boolean; reason?: string; activeDuration: number; targetDuration: number } {
  const targetDuration = GRID_PRESET_MAP[gridCount]?.seconds ?? 15;
  if (cells.length === 0) return { ok: false, reason: '请先拆格分镜图', activeDuration: 0, targetDuration };
  const active = scope === 'all' ? cells : cells.filter((c) => !c.excluded);
  if (active.length === 0) return { ok: false, reason: '至少保留 1 个有效镜头', activeDuration: 0, targetDuration };
  if (scope === 'all' && cells.some((c) => c.excluded)) {
    return { ok: false, reason: '当前存在已排除镜头，请使用「生成保留镜头」或恢复全部镜头', activeDuration: 0, targetDuration };
  }
  const activeDuration = active.reduce((acc, c) => acc + c.durationSec, 0);
  if (active.some((c) => !c.editPrompt.trim() || c.needsReplacement || (!c.asset_id && !c.url))) {
    return { ok: false, reason: '请先补齐全部保留镜头的动作描述（或处理需换图镜头）', activeDuration, targetDuration };
  }
  if (activeDuration > targetDuration) {
    return { ok: false, reason: `成片总时长 ${activeDuration}s 超出模板上限 ${targetDuration}s`, activeDuration, targetDuration };
  }
  if (scope === 'all' && activeDuration !== targetDuration) {
    return { ok: false, reason: `完整成片总时长需等于 ${targetDuration}s（当前 ${activeDuration}s）`, activeDuration, targetDuration };
  }
  return { ok: true, activeDuration, targetDuration };
}

export async function runBatchStoryboardAiWrite(
  cells: GridCellItem[],
  brief: string,
  writer: 'qwen_local' | 'director_m4',
  onStatus: (text: string) => void,
  onBatchWritten: (shots: Array<{ index: number; action: string }>) => void,
  onShotFailed: (index: number, msg: string, needsReplacement: boolean) => void,
): Promise<void> {
  const pending = getPendingAiShots(cells, writer);
  const queue: GridCellItem[][] = [];
  for (let i = 0; i < pending.length; i += 5) queue.push(pending.slice(i, i + 5));
  const actionMap = new Map<number, string>(
    cells.filter((c) => !c.excluded && c.editPrompt.trim()).map((c) => [c.index, c.editPrompt.trim()]),
  );

  while (queue.length > 0) {
    const batch = queue.shift()!;
    onStatus(`AI 看图写词 · 第 ${batch.map((b) => String(b.index).padStart(2, '0')).join('、')} 镜`);
    const prevCell = [...cells].reverse().find((c) => !c.excluded && c.index < batch[0].index && actionMap.has(c.index));
    const previousShot = prevCell ? { index: prevCell.index, action: actionMap.get(prevCell.index)! } : undefined;
    try {
      const res = await api.post<{ shots?: Array<{ index: number; action: string }> }>('/api/v1/director/storyboard-shots', {
        brief: brief.trim(),
        writer,
        previous_shot: previousShot,
        shots: batch.map((b) => ({
          index: b.index,
          duration: b.durationSec,
          asset_id: b.asset_id,
          image: b.url,
        })),
      });
      const written = Array.isArray(res.shots) ? res.shots : [];
      for (const s of written) actionMap.set(s.index, s.action);
      onBatchWritten(written);
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'AI 看图写作失败';
      const details = (err as { details?: { isolate?: boolean; code?: string; failed_indices?: number[] } } | null)?.details;
      if (details?.isolate && batch.length > 1) {
        const mid = Math.ceil(batch.length / 2);
        queue.unshift(batch.slice(0, mid), batch.slice(mid));
        continue;
      }
      if (Array.isArray(details?.failed_indices) && details.failed_indices.length > 0) {
        for (const fIdx of details.failed_indices) {
          onShotFailed(fIdx, msg, details?.code === 'DIRECTOR_PROVIDER_CONTENT_FILTERED');
        }
        continue;
      }
      if (batch.length === 1) {
        onShotFailed(batch[0].index, msg, details?.code === 'DIRECTOR_PROVIDER_CONTENT_FILTERED');
      } else {
        throw err;
      }
    }
  }
}
