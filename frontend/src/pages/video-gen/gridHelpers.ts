import { api } from '@/lib/api';
import type { TaskRecord } from '@/types/api';
import { GRID_PRESET_MAP } from './constants';
import { appendAssetAuthToken, unwrapVideoList } from './helpers';
import type { GridCellItem } from './types';

export interface InspectedShotPromptSeed {
  index?: number;
  asset_id?: string;
  url?: string;
  title?: string;
  duration_sec?: number;
  continuous_with_prev?: boolean;
  visual_prompt?: string;
  motion_prompt?: string;
}

export function normalizeGridCellDuration(rawDur: unknown, gridCount: number, shotNo: number): number {
  const n = Math.round(Number(rawDur));
  if (Number.isFinite(n) && n >= 1 && n <= 10) return n;
  const preset = GRID_PRESET_MAP[gridCount as 6 | 9 | 18 | 25];
  if (preset?.longShots?.includes(shotNo)) return gridCount > 9 ? 4 : 5;
  return gridCount > 9 ? 3 : 4;
}

/** 识别旧版固定 1–2s 遗留分镜模板（镜头数 >= 4 且全部已填时长落在 1–2s 区间） */
export function hasOnlyLegacyShortDurations(shots: Array<{ duration_sec?: unknown } | { durationSec?: unknown }>): boolean {
  const valid = shots
    .map((s) => Number('duration_sec' in s ? s.duration_sec : 'durationSec' in s ? s.durationSec : NaN))
    .filter((d) => Number.isFinite(d) && d > 0);
  return valid.length >= 4 && valid.every((d) => d >= 1 && d <= 2);
}

/** 将旧版全 1–2s 分镜平滑升级为 4–5s 原生节奏，防止一镜到底下触发 2×~4.5× 鬼畜快进 */
export function upgradeLegacyShortCells(cells: GridCellItem[]): { cells: GridCellItem[]; upgraded: boolean } {
  if (!hasOnlyLegacyShortDurations(cells)) {
    return { cells, upgraded: false };
  }
  return {
    upgraded: true,
    cells: cells.map((c) => ({
      ...c,
      durationSec: c.durationSec >= 2 ? 5 : 4,
    })),
  };
}

export function detectAspectRatioFromSize(w?: number, h?: number): string {
  const width = Number(w);
  const height = Number(h);
  if (!Number.isFinite(width) || !Number.isFinite(height) || width < 64 || height < 64) {
    return '';
  }
  const ratio = width / height;
  const cands: Array<[string, number]> = [
    ['16:9', 16 / 9],
    ['9:16', 9 / 16],
    ['4:3', 4 / 3],
    ['3:4', 3 / 4],
    ['1:1', 1],
    ['21:9', 21 / 9],
  ];
  let best = '';
  let bestDiff = Infinity;
  for (const [label, val] of cands) {
    const diff = Math.abs(ratio - val);
    if (diff < bestDiff) {
      bestDiff = diff;
      best = label;
    }
  }
  return best;
}

export function buildGridCellsFromResponse(
  res: unknown,
  gridCount: 6 | 9 | 18 | 25,
  removeBadge: boolean,
  presetShots?: InspectedShotPromptSeed[],
): GridCellItem[] {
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
    const dur = normalizeGridCellDuration(seed?.duration_sec, gridCount, shotNo);
    const chainPrev = shotNo > 1 ? seed?.continuous_with_prev === true : false;
    const width = Number(c.width);
    const height = Number(c.height);
    return {
      id: String(c.id ?? `cell_${shotNo}`),
      index: shotNo,
      url,
      asset_id: assetId,
      width: Number.isFinite(width) && width > 0 ? width : undefined,
      height: Number.isFinite(height) && height > 0 ? height : undefined,
      durationSec: dur,
      chainPrev,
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
      durationSec: normalizeGridCellDuration(s.duration_sec, gridCount, shotNo),
      chainPrev: shotNo > 1 ? s.continuous_with_prev === true : false,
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
  _gridCount: 6 | 9 | 18 | 25,
  scope: 'all' | 'kept',
): { ok: boolean; reason?: string; activeDuration: number; targetDuration: number } {
  if (cells.length === 0) return { ok: false, reason: '请先拆格分镜图', activeDuration: 0, targetDuration: 0 };
  const active = scope === 'all' ? cells : cells.filter((c) => !c.excluded);
  const activeDuration = active.reduce((acc, c) => acc + Math.min(10, Math.max(1, Math.round(Number(c.durationSec) || 4))), 0);
  if (active.length === 0) return { ok: false, reason: '至少保留 1 个有效镜头', activeDuration: 0, targetDuration: 0 };
  if (scope === 'all' && cells.some((c) => c.excluded)) {
    return { ok: false, reason: '当前存在已排除镜头，请使用「生成保留镜头」或恢复全部镜头', activeDuration, targetDuration: activeDuration };
  }
  const missingIdx = active.filter((c) => !c.editPrompt.trim() || c.needsReplacement || (!c.asset_id && !c.url)).map((c) => `#${c.index}`);
  if (missingIdx.length > 0) {
    return { ok: false, reason: `请先补齐 ${missingIdx.slice(0, 3).join('、')} 镜的动作提示词（或处理需换图镜头）`, activeDuration, targetDuration: activeDuration };
  }
  if (active.some((c) => c.durationSec < 1 || c.durationSec > 10)) {
    return { ok: false, reason: '单镜时长须在 1–10 秒内', activeDuration, targetDuration: activeDuration };
  }
  if (activeDuration > 250) {
    return { ok: false, reason: `成片总时长 ${activeDuration}s 超出上限 250s`, activeDuration, targetDuration: activeDuration };
  }
  return { ok: true, activeDuration, targetDuration: activeDuration };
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

/** 根据原宫格任务的快照对比当前分镜首帧与动作词变化，自动勾选受影响及连续衔接前驱段 */
export function computeAutoRerunIndices(curCells: GridCellItem[], prevTask: TaskRecord): Set<number> {
  const snap = (prevTask.params_snapshot ?? {}) as Record<string, unknown>;
  const prevShots = Array.isArray(snap.shots) ? (snap.shots as Array<Record<string, unknown>>) : [];
  const prevByIdx = new Map<number, { assetId: string; prompt: string }>();
  for (const s of prevShots) {
    const idx = Number(s.index ?? 0);
    if (idx > 0) prevByIdx.set(idx, { assetId: String(s.asset_id ?? '').trim(), prompt: String(s.prompt ?? '').trim() });
  }
  const res = (prevTask.result_payload ?? {}) as Record<string, unknown>;
  const segList = Array.isArray(res.completed_segments) ? (res.completed_segments as Array<Record<string, unknown>>) : [];
  const doneSet = new Set<number>();
  for (const seg of segList) {
    const idx = Number(seg.seg_index ?? seg.index ?? 0);
    if (idx > 0 && String(seg.asset_id ?? '').trim()) doneSet.add(idx);
  }
  const rerun = new Set<number>();
  curCells.forEach((cell, i) => {
    if (cell.excluded) return;
    const prev = prevByIdx.get(cell.index);
    const changed =
      !doneSet.has(cell.index) ||
      !prev ||
      prev.assetId !== (cell.asset_id || '').trim() ||
      prev.prompt !== cell.editPrompt.trim();
    if (changed) {
      rerun.add(cell.index);
      if (i > 0 && cell.chainPrev && !curCells[i - 1].excluded) {
        rerun.add(curCells[i - 1].index);
      }
    }
  });
  return rerun;
}

/** 从历史宫格任务快照构造可局部重跑的 GridCellItem 列表 */
export function buildCellsFromReuseTask(prevTask: TaskRecord): GridCellItem[] {
  const snap = (prevTask.params_snapshot ?? {}) as Record<string, unknown>;
  const prevShots = Array.isArray(snap.shots) ? (snap.shots as Array<Record<string, unknown>>) : [];
  const gridCnt = Number(snap.grid_count || prevShots.length || 9);
  return prevShots.map((s, idx) => {
    const no = Number(s.index ?? idx + 1);
    const aid = String(s.asset_id ?? '').trim();
    const url = aid ? appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1`) : '';
    return {
      id: `reuse_${prevTask.id}_${no}`,
      index: no,
      url,
      asset_id: aid || undefined,
      durationSec: normalizeGridCellDuration(s.duration_sec, gridCnt, no),
      chainPrev: no > 1 ? Boolean(s.chain_prev) : false,
      excluded: false,
      skipWriting: false,
      editPrompt: String(s.prompt ?? '').trim(),
      visualPrompt: typeof s.visual_prompt === 'string' ? s.visual_prompt : undefined,
      shotTitle: typeof s.title === 'string' ? s.title : undefined,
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
