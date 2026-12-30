import {
  FALLBACK_AD_PROFILES_7,
  FALLBACK_PRINCIPLES_5,
  FALLBACK_PROD_TEMPLATES_9,
} from './catalogFallbacks';
import type {
  AssetBible,
  DirectorAdProfile,
  DirectorCatalogData,
  DirectorProductionTemplate,
  DirectorScript,
  DirectorSegment,
  DirectorTeachingWork,
  ResearchSourceItem,
  SegmentKeyframeState,
} from './types';

function toLines(val: unknown): string[] {
  if (Array.isArray(val)) return val.map((v) => String(v || '').trim()).filter(Boolean);
  if (typeof val === 'string' && val.trim()) return [val.trim()];
  return [];
}

export function normalizeAssetBibleSections(bible?: AssetBible | null): Array<{ key: string; label: string; items: string[] }> {
  if (!bible || typeof bible !== 'object') return [];
  const candidates: Array<{ key: string; label: string; items: string[] }> = [
    { key: 'characters', label: '角色锁定', items: toLines(bible.characters) },
    { key: 'locations', label: '空间场景', items: toLines(bible.locations ?? bible.scenes) },
    { key: 'props', label: '核心道具 / 品牌', items: toLines(bible.props) },
    { key: 'visual', label: '视觉与光影规则', items: toLines(bible.visual ?? bible.lighting) },
    { key: 'sound', label: '声景与音效规则', items: toLines(bible.sound ?? bible.sound_rules) },
  ];
  return candidates.filter((c) => c.items.length > 0);
}

export function extractBibleTextList(bible?: AssetBible | null): string[] {
  return normalizeAssetBibleSections(bible).flatMap((sec) => sec.items.map((it) => `${sec.label}：${it}`));
}

export function downloadJsonFile(data: unknown, filename: string): void {
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename.replace(/[\\/:*?"<>|]/g, '_');
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 5000);
}

export function formatTeachingWorkCopyText(work: DirectorTeachingWork, researchSources: ResearchSourceItem[]): string {
  const totalSec = work.spec?.totalDuration ?? work.total_sec ?? work.bucket_sec ?? 0;
  const segSec = work.spec?.segmentDuration ?? work.segment_sec ?? 10;
  const ratio = work.spec?.aspectRatio ?? work.aspect_ratio ?? '16:9';
  const mode = work.spec?.mode ?? work.h3_mode ?? 'T2VA';
  const lines: string[] = [
    `${work.title}`,
    `总时长：${totalSec} 秒 · ${work.segments.length} 段 × ${segSec} 秒 · ${ratio} · ${work.spec?.model || 'MiniMax H3'} ${mode}`,
  ];
  if (work.creativeThesis) lines.push(`导演命题：${work.creativeThesis}`);
  work.segments.forEach((seg, idx) => {
    const segId = seg.id || `SEG-${String(idx + 1).padStart(2, '0')}`;
    const dur = seg.duration ?? seg.duration_s ?? segSec;
    const range = seg.editRange || seg.time_range || `${dur}s`;
    const entry = seg.entryState || seg.entry_state || seg.start_state || '';
    const exit = seg.exitState || seg.exit_state || seg.end_state || '';
    const kf = seg.keyframePrompt || seg.hero_frame_prompt || '';
    const vp = seg.videoPrompt || seg.video_prompt || seg.prompt_en || seg.prompt_zh || '';
    const neg = seg.negativePrompt || (seg.negative_constraints ?? []).join('，');
    const audio = seg.audioEdit || seg.audio_edit || seg.audio_bgm || '';
    lines.push(
      [
        `${segId} · ${range} · ${dur} 秒`,
        seg.purpose ? `镜头目的：${seg.purpose}` : '',
        entry ? `入口状态：${entry}` : '',
        exit ? `出口状态：${exit}` : '',
        kf ? `关键帧计划：\n${kf}` : '',
        vp ? `视频提示词：\n${vp}` : '',
        neg ? `独立负面约束：\n${neg}` : '',
        audio ? `声音与剪辑：${audio}` : '',
      ].filter(Boolean).join('\n\n'),
    );
  });
  if (work.customizationTips?.length) lines.push(`改成自己的内容：\n${work.customizationTips.join('\n')}`);
  if (work.qc?.length) lines.push(`质检与制作说明：\n${work.qc.join('\n')}`);
  if (work.learningSources?.length) {
    const lsText = work.learningSources
      .map((ls) => {
        const src = researchSources.find((r) => r.id === ls.sourceId);
        return src ? `${src.title}\n${src.url || ''}\n${ls.lesson}` : ls.lesson;
      })
      .filter(Boolean)
      .join('\n\n');
    if (lsText) lines.push(`学习来源（方法参考）：\n${lsText}`);
  }
  return lines.join('\n\n──────────\n\n');
}

export function normalizeH3ToConsoleMode(h3Mode?: string): 't2v' | 'i2v' | 'fl2v' | 'r2v' {
  const m = String(h3Mode || 't2va').toLowerCase();
  if (m.includes('ref2v') || m === 'r2v') return 'r2v';
  if (m.includes('fl2v') || m.includes('l2v') || m === 'fl2v') return 'fl2v';
  if (m.includes('i2v')) return 'i2v';
  return 't2v';
}

export function resolveConsoleModeWithKeyframes(
  h3Mode?: string,
  keyframes?: Record<string, SegmentKeyframeState>,
): { h3Mode: string; mode: 't2v' | 'i2v' | 'fl2v' | 'r2v' } {
  const hasKeyframes = Boolean(
    keyframes && Object.values(keyframes).some((k) => Boolean(k?.imageUrl || k?.assetId)),
  );
  const consoleMode = normalizeH3ToConsoleMode(h3Mode);
  if (hasKeyframes && consoleMode === 't2v') {
    return { h3Mode: 'i2va', mode: 'i2v' };
  }
  return { h3Mode: h3Mode || 't2va', mode: consoleMode };
}

export function mapSegmentsForConsole(
  segments: DirectorSegment[],
  keyframes?: Record<string, SegmentKeyframeState>,
): Array<Record<string, unknown>> {
  const out: Array<Record<string, unknown>> = [];
  segments.forEach((seg, idx) => {
    const rawDur = Number(seg.duration_s ?? seg.duration ?? 8) || 8;
    const prompt = seg.video_prompt || seg.videoPrompt || seg.prompt_en || seg.prompt_zh || seg.action || '';
    const negText = (seg.negative_constraints?.length ? seg.negative_constraints.join('，') : seg.negativePrompt) || '';
    const segKey = seg.id || `seg-${seg.index ?? idx + 1}`;
    const kf = keyframes?.[segKey];
    const kfRefs =
      kf && (kf.assetId || kf.imageUrl)
        ? [{ id: kf.assetId || segKey, assetId: kf.assetId || '', name: `${segKey} 首帧`, url: kf.imageUrl, kind: 'image' as const }]
        : [];
    const kfIds = kf?.assetId ? [kf.assetId] : [];
    if (rawDur > 10) {
      const firstHalf = Math.min(5, Math.max(3, Math.floor(rawDur / 3)));
      const secondHalf = Math.min(10, Math.max(3, rawDur - firstHalf));
      out.push({
        duration: firstHalf,
        prompt: `${prompt} [Part 1: 0s-${firstHalf}s]`,
        promptZh: seg.prompt_zh || seg.purpose,
        negative_prompt: negText || undefined,
        shot_size: seg.shot_size || '中景',
        camera: seg.camera_movement || '',
        first_frame_asset_id: kf?.assetId,
        first_frame_url: kf?.imageUrl,
        reference_asset_ids: kfIds.length ? kfIds : undefined,
        referenceAssets: kfRefs.length ? kfRefs : undefined,
        enabled: true,
      });
      out.push({
        duration: secondHalf,
        prompt: `${prompt} [Part 2: ${firstHalf}s-${rawDur}s]`,
        promptZh: seg.prompt_zh || seg.purpose,
        negative_prompt: negText || undefined,
        shot_size: seg.shot_size || '特写',
        camera: seg.camera_movement || '',
        enabled: true,
      });
    } else {
      out.push({
        duration: Math.min(10, Math.max(3, rawDur)),
        prompt,
        promptZh: seg.prompt_zh || seg.purpose,
        negative_prompt: negText || undefined,
        shot_size: seg.shot_size || '中景',
        camera: seg.camera_movement || '',
        first_frame_asset_id: kf?.assetId,
        first_frame_url: kf?.imageUrl,
        reference_asset_ids: kfIds.length ? kfIds : undefined,
        referenceAssets: kfRefs.length ? kfRefs : undefined,
        enabled: true,
      });
    }
  });
  return out;
}

export function normalizeDirectorCatalog(
  tplRes?: Record<string, unknown> | null,
  worksRes?: Record<string, unknown> | null,
): DirectorCatalogData {
  const srcTpl = tplRes && typeof tplRes === 'object' ? tplRes : {};
  const srcWorks = worksRes && typeof worksRes === 'object' ? worksRes : {};
  const pickArr = <T>(keyA: string, keyB?: string): T[] => {
    const cand = [srcTpl[keyA], keyB ? srcTpl[keyB] : undefined, srcWorks[keyA], keyB ? srcWorks[keyB] : undefined];
    for (const c of cand) {
      if (Array.isArray(c) && c.length > 0) return c as T[];
    }
    return [];
  };
  const principles = pickArr<string>('principles');
  const adProfiles = pickArr<DirectorAdProfile>('ad_profiles', 'creative_strategies');
  const prodTemplates = pickArr<DirectorProductionTemplate>('production_templates', 'templates');
  const referenceTemplates = pickArr<DirectorTeachingWork>('reference_templates', 'duration_templates');
  const scripts = Array.isArray(srcTpl.scripts) ? (srcTpl.scripts as DirectorScript[]) : [];
  const works = Array.isArray(srcWorks.works) ? (srcWorks.works as DirectorTeachingWork[]) : [];
  const researchSources = pickArr<ResearchSourceItem>('research_sources', 'open_resources');

  return {
    principles: principles.length ? principles : FALLBACK_PRINCIPLES_5,
    adProfiles: adProfiles.length ? adProfiles : FALLBACK_AD_PROFILES_7,
    productionTemplates: prodTemplates.length ? prodTemplates : FALLBACK_PROD_TEMPLATES_9,
    referenceTemplates,
    scripts,
    works,
    researchSources,
    writingMethod:
      typeof srcWorks.writing_method === 'string' && srcWorks.writing_method.trim()
        ? srcWorks.writing_method.trim()
        : '先定来源台账与资产圣经（人物/场景/道具/视觉/声音五锁定）-> 再拆 ≤10s 因果段落（每段明确入口/出口状态与 0.000 连续镜头表）-> 同步编译并校验中英文 MiniMax-H3 音画提示词。',
    localDirectorNote:
      typeof srcTpl.local_director_note === 'string' && srcTpl.local_director_note.trim()
        ? srcTpl.local_director_note.trim()
        : '所有分段时长均 <= 10 秒，可直接一键送入本地全功能导演台（15s 单段模板送入时自动拆分为 5s+10s）。',
  };
}

export function teachingWorkToConsoleState(
  work: DirectorTeachingWork,
  keyframes?: Record<string, SegmentKeyframeState>,
): {
  title: string;
  aspect_ratio: string;
  h3_mode: string;
  asset_bible?: AssetBible;
  segments: DirectorSegment[];
  keyframes?: Record<string, SegmentKeyframeState>;
} {
  return {
    title: work.title,
    aspect_ratio: work.spec?.aspectRatio || work.aspect_ratio || '16:9',
    h3_mode: String(work.spec?.mode || work.h3_mode || 't2va').toLowerCase().split('→')[0].trim(),
    asset_bible: work.assetBible,
    segments: work.segments || [],
    keyframes,
  };
}

