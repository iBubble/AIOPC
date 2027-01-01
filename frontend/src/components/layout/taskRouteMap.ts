import type { TaskRecord } from '@/types/api';

export interface TaskRouteInfo {
  moduleLabel: string;
  path: string;
}

const DH_SUBMODE_MAP: Record<string, { label: string; tab: string }> = {
  text_avatar: { label: '数字人·文字口播', tab: 'text-avatar' },
  long_audio: { label: '数字人·长音频', tab: 'long-audio' },
  video_avatar: { label: '数字人·视频口播', tab: 'video-avatar' },
  faceless_dubbing: { label: '数字人·不露脸解说', tab: 'faceless-dubbing' },
  hd_fixed: { label: '数字人·高清固定', tab: 'hd-fixed' },
  full_drive: { label: '数字人·全驱API', tab: 'full-drive' },
};

/** 将任意后端异步任务精准映射至前端模块路由与子 Tab */
export function resolveTaskRoute(task: TaskRecord): TaskRouteInfo {
  const mod = String(task.module ?? '').toLowerCase();
  const sub = String(task.sub_mode ?? '').toLowerCase();

  if (mod === 'image' || mod === 'image_gen' || mod === 'image_edit') {
    if (sub === 'grid_storyboard') {
      return { moduleLabel: '宫格分镜图制作', path: '/video-gen?tab=grid-storyboard' };
    }
    return { moduleLabel: '智能图片', path: '/image-gen?tab=smart-image' };
  }
  if (mod === 'ecommerce' || mod === 'ecommerce_pack') {
    return { moduleLabel: '电商制图', path: '/image-gen?tab=ecommerce' };
  }
  if (mod === 'video' || mod === 'video_gen' || mod === 'video_grid') {
    if (sub.startsWith('director')) {
      return { moduleLabel: '全功能导演台', path: '/video-gen?tab=director-console' };
    }
    return { moduleLabel: '智能视频', path: '/video-gen?tab=smart-video' };
  }
  if (mod === 'director' || mod === 'video_director') {
    return { moduleLabel: '全功能导演台', path: '/video-gen?tab=director-console' };
  }
  if (mod === 'orbit_360' || mod === 'product_360') {
    return { moduleLabel: '360°商品展示', path: '/product-360' };
  }
  if (mod === 'digital_human' || mod === 'avatar') {
    const exact = DH_SUBMODE_MAP[sub];
    if (exact) return { moduleLabel: exact.label, path: `/digital-human?tab=${exact.tab}` };
    const prefixMatch = Object.entries(DH_SUBMODE_MAP).find(([k]) => sub.startsWith(k));
    if (prefixMatch) return { moduleLabel: prefixMatch[1].label, path: `/digital-human?tab=${prefixMatch[1].tab}` };
    return { moduleLabel: '数字人创作', path: '/digital-human' };
  }
  if (mod === 'music' || mod === 'music_studio') {
    return { moduleLabel: '音乐创作', path: '/music-studio?tab=compose' };
  }
  if (mod === 'upscale' || mod === 'video_hd') {
    const isReview = task.status === 'pending_review';
    return {
      moduleLabel: isReview ? '高清处理·待验收' : '视频高清处理',
      path: isReview ? '/video-hd?tab=review' : '/video-hd?tab=queue',
    };
  }
  if (mod === 'clip' || mod === 'smart_clip') {
    if (sub.startsWith('short_ops')) {
      return { moduleLabel: '短视频运营', path: '/wechat-kf?tab=short-ops' };
    }
    const isTalking = sub.includes('talking') || sub.includes('oral') || sub.includes('template');
    return {
      moduleLabel: isTalking ? '智能剪辑·口播' : '智能剪辑',
      path: isTalking ? '/smart-clip?tab=talking-clip' : '/smart-clip?tab=tasks',
    };
  }
  if (mod === 'analysis' || mod === 'video_analysis') {
    if (sub.startsWith('motion_replica')) {
      return { moduleLabel: '视频分析·动作复刻', path: '/video-analysis?tab=motion-replica' };
    }
    return { moduleLabel: '视频分析', path: '/video-analysis' };
  }
  if (mod === 'replica' || mod === 'video_replica') {
    const isSource = sub.includes('source') || sub.includes('person') || sub.includes('replace');
    return {
      moduleLabel: '视频复刻',
      path: isSource ? '/video-replica?tab=source-video' : '/video-replica?tab=white-model',
    };
  }
  if (mod === 'drama' || mod === 'drama_workshop') {
    return { moduleLabel: '短剧复刻工坊', path: '/drama-workshop' };
  }
  if (mod === 'character_lib' || mod === 'motion_template' || mod === 'motion') {
    return { moduleLabel: '白模视频模板', path: '/character-lib?tab=motion' };
  }
  if (mod === 'short_ops' || mod === 'ops' || mod === 'wechat_kf') {
    return { moduleLabel: '短视频运营', path: '/wechat-kf?tab=short-ops' };
  }
  if (mod === 'voice' || mod === 'voice_lab') {
    return { moduleLabel: '语音实验室', path: '/voice-lab' };
  }
  return { moduleLabel: mod || '系统任务', path: '/asset-lib' };
}

export function isActiveTask(status?: string): boolean {
  return status === 'queued' || status === 'running' || status === 'segmented';
}

export function formatElapsedSec(iso?: string, nowMs = Date.now()): string {
  if (!iso) return '';
  const ts = Date.parse(iso);
  if (!Number.isFinite(ts)) return '';
  const sec = Math.max(0, Math.floor((nowMs - ts) / 1000));
  if (sec < 60) return `${sec}s`;
  const m = Math.floor(sec / 60);
  if (m < 60) return `${m}m ${sec % 60}s`;
  return `${Math.floor(m / 60)}h ${m % 60}m`;
}

export function formatShortTime(iso?: string): string {
  if (!iso) return '';
  const ts = Date.parse(iso);
  if (!Number.isFinite(ts)) return '';
  const diff = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diff < 60) return '刚刚';
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`;
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`;
  const d = new Date(ts);
  return `${d.getMonth() + 1}/${d.getDate()} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}
