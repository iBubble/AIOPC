import type { TaskRecord } from '@/types/api';
import type { FourDimBreakdown, FourDimCurvePoint, FourDimShotItem, HardwareCapabilityItem } from './types';

function asStr(val: unknown): string {
  return typeof val === 'string' ? val.trim() : '';
}

function asAssetUrl(val: unknown): string {
  const s = asStr(val);
  if (!s) return '';
  if (s.startsWith('http://') || s.startsWith('https://') || s.startsWith('/')) return s;
  return `/api/v1/assets/${encodeURIComponent(s)}/download?inline=1`;
}

export function resolveFourDimBreakdown(task?: TaskRecord): FourDimBreakdown | null {
  if (!task || task.status !== 'completed') return null;
  const p = (task.result_payload ?? {}) as Record<string, unknown>;
  const sub = String(task.sub_mode ?? p.extract_type ?? '').toLowerCase();
  const mainUrl = asStr(p.output_url || task.output_url || asAssetUrl(p.output_asset_id || task.output_asset_id));

  const depthObj = (p.depth && typeof p.depth === 'object' ? p.depth : {}) as Record<string, unknown>;
  const clayObj = (p.clay_white_model && typeof p.clay_white_model === 'object' ? p.clay_white_model : {}) as Record<string, unknown>;

  const depthUrl =
    asStr(depthObj.video_url || p.depth_video_url || p.depth_url || asAssetUrl(depthObj.output_asset_id || p.depth_asset_id)) ||
    (sub === 'depth' ? mainUrl : '');
  const clayUrl =
    asStr(clayObj.video_url || p.clay_white_model_url || p.white_model_url || asAssetUrl(clayObj.output_asset_id || p.clay_asset_id || p.white_model_asset_id)) ||
    (sub === 'white_model' || sub === 'clay_white_model' ? mainUrl : '');

  const cm = (p.camera_motion && typeof p.camera_motion === 'object' ? p.camera_motion : {}) as Record<string, unknown>;
  const rawCurve = Array.isArray(cm.curve_points)
    ? cm.curve_points
    : Array.isArray(cm.motion_curve)
      ? cm.motion_curve
      : Array.isArray(p.motion_curve)
        ? p.motion_curve
        : Array.isArray(p.curve_points)
          ? p.curve_points
          : [];
  const curve_points: FourDimCurvePoint[] = rawCurve.map((pt, idx) => {
    const o = (pt && typeof pt === 'object' ? pt : {}) as Record<string, unknown>;
    const rawInt = Number(o.motion_intensity ?? o.intensity ?? o.energy ?? 50);
    const scaledInt = rawInt > 0 && rawInt <= 1 ? Math.round(rawInt * 100) : rawInt;
    return {
      time_sec: Number(o.time_sec ?? o.t ?? idx * 1.5),
      motion_intensity: scaledInt,
      camera_speed: typeof o.camera_speed === 'number' ? o.camera_speed : undefined,
      label: asStr(o.label || o.action),
    };
  });

  const asb = (p.audio_storyboard && typeof p.audio_storyboard === 'object'
    ? p.audio_storyboard
    : {}) as Record<string, unknown>;
  const rawShots = Array.isArray(asb.shots)
    ? asb.shots
    : Array.isArray(p.shots)
      ? p.shots
      : Array.isArray(p.storyboard)
        ? p.storyboard
        : [];
  const shots: FourDimShotItem[] = rawShots.map((s, idx) => {
    const o = (s && typeof s === 'object' ? s : {}) as Record<string, unknown>;
    const tr = asStr(o.time_range);
    const m = tr.match(/([\d.]+)\s*[-–~]\s*([\d.]+)/);
    const startSec = o.start_sec !== undefined ? Number(o.start_sec) : m ? Number(m[1]) : idx * 2;
    const endSec = o.end_sec !== undefined ? Number(o.end_sec) : m ? Number(m[2]) : (idx + 1) * 2;
    return {
      shot_no: Number(o.shot_no ?? idx + 1),
      start_sec: Number.isFinite(startSec) ? startSec : idx * 2,
      end_sec: Number.isFinite(endSec) ? endSec : (idx + 1) * 2,
      shot_size: asStr(o.shot_size),
      camera_movement: asStr(o.camera_movement || o.camera),
      visual_desc: asStr(o.visual_desc || o.visual || o.summary || o.desc),
      audio_cue: asStr(o.audio_cue || o.sound || o.audio),
    };
  });

  const engine = asStr(p.engine) || (sub === 'depth' ? 'srvor_depth_onnx' : 'srvor_whitemodel_onnx');
  return {
    engine,
    degraded: Boolean(p.degraded),
    degraded_reason: asStr(p.degraded_reason),
    depth_video_url: depthUrl || undefined,
    clay_white_model_url: clayUrl || undefined,
    camera_summary: asStr(cm.movement_summary || cm.summary || p.camera_summary),
    camera_type: asStr(cm.camera_type || p.camera_type),
    curve_points,
    asr_summary: asStr(asb.asr_transcript || asb.asr_text || asb.summary || p.asr_summary),
    audio_rhythm: asStr(asb.bgm_rhythm || p.audio_rhythm),
    shots,
  };
}

export const DEFAULT_HARDWARE_CAPABILITIES: HardwareCapabilityItem[] = [
  {
    id: 'whitemodel_29196',
    name: ':29196 粘土白模 ONNX (RMBG-1.4 + Clay)',
    runtime: 'http://127.0.0.1:29196/v1/whitemodel/generate',
    status: 'onnx_ready',
    latency_note: '常驻 3 workers × 12 threads（15s 视频实测 ~191s）',
    fallback_note: '离线时自动降级至 media-worker CPU cpu_clay_normal_ao (Sobel 法线 + 双光源 AO)',
  },
  {
    id: 'depth_29196',
    name: ':29196 Depth-Anything-V2-Small Q8 ONNX',
    runtime: 'depth_anything_v2_small_q8.onnx (26MB)',
    status: 'onnx_ready',
    latency_note: 'ORT 实测 322.0 ms/帧（24 线程最低 258.9 ms/帧）',
    fallback_note: '离线时自动降级至 media-worker CPU cpu_temporal_depth',
  },
  {
    id: 'h3_ref2va_29102',
    name: ':29102 MiniMax-H3 Ref2VA + 11 PEFT LoRA',
    runtime: 'NPU 6–7 (input_references ≤9图+≤3视+≤3音, 单 lora)',
    status: 'npu_ready',
    latency_note: '支持 <Picture i><Video 1><Audio 1>，参考视频 2–15s / ≤50MB',
    fallback_note: '不支持 images[] / loras[] 数组 / AddGuide / TST / subject_reference',
  },
  {
    id: 'missing_weights',
    name: 'SeedVR2 / VACE / Real-ESRGAN',
    runtime: '本地未挂载权重（NPU 显存已满载分配）',
    status: 'unavailable',
    latency_note: '严禁强行加载以免阻塞生产 NPU',
    fallback_note: '视频超分统一走 FFmpeg 4.2.4 多档增强 + 可选 NPU 5 qwen2511-upscale-2k 关键帧精修',
  },
];
