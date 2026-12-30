import type { ChatHandoffCard, ChatToolCall } from './types';

const MODULE_ROUTE_MAP: Record<string, string> = {
  'image-gen': '/image-gen?tab=smart-image',
  image_gen: '/image-gen?tab=smart-image',
  ecommerce: '/image-gen?tab=ecommerce',
  'video-gen': '/video-gen?tab=smart-video',
  video_gen: '/video-gen?tab=smart-video',
  'director-console': '/video-gen?tab=director-console',
  director_console: '/video-gen?tab=director-console',
  'director-storyboard': '/director-storyboard?tab=director-desk',
  director_storyboard: '/director-storyboard?tab=director-desk',
  'smart-clip': '/smart-clip',
  smart_clip: '/smart-clip',
  'digital-human': '/digital-human',
  digital_human: '/digital-human',
  'drama-workshop': '/drama-workshop',
  drama_workshop: '/drama-workshop',
  'video-analysis': '/video-analysis',
  video_analysis: '/video-analysis',
  'video-replica': '/video-replica',
  video_replica: '/video-replica',
  'video-hd': '/video-hd',
  video_hd: '/video-hd',
  'character-lib': '/character-lib',
  character_lib: '/character-lib',
  'asset-lib': '/asset-lib',
  asset_lib: '/asset-lib',
  'music-studio': '/music-studio',
  music_studio: '/music-studio',
  'voice-lab': '/voice-lab',
  voice_lab: '/voice-lab',
  'product-360': '/product-360',
  product_360: '/product-360',
  'wechat-kf': '/wechat-kf',
  wechat_kf: '/wechat-kf',
};

export function resolveHandoffRoute(card: ChatHandoffCard): string {
  const rawRoute = (card.route || '').trim();
  if (rawRoute.startsWith('/')) return rawRoute;
  const modKey = (card.target_module || '').trim().toLowerCase();
  return MODULE_ROUTE_MAP[modKey] || '/video-gen';
}

export function buildHandoffNavigationState(card: ChatHandoffCard): Record<string, unknown> {
  const params = card.prefill_params || {};
  const prompt = String(params.prompt ?? params.prompt_zh ?? params.brief ?? '').trim();
  const route = resolveHandoffRoute(card);
  if (route.startsWith('/image-gen') || route.startsWith('/video-gen')) {
    if (prompt) {
      try {
        window.sessionStorage.setItem(
          'opc-selected-prompt',
          JSON.stringify({
            prompt_zh: prompt,
            prompt_en: String(params.prompt_en ?? ''),
            modality: route.startsWith('/image-gen') ? 't2i' : 't2v',
          }),
        );
      } catch {
        // 忽略本地存储异常
      }
    }
  }
  return {
    fromAiAssistant: card,
    handoffParams: params,
    masterPrompt: prompt
      ? {
          prompt_zh: prompt,
          prompt_en: String(params.prompt_en ?? ''),
          modality: route.startsWith('/image-gen') ? 't2i' : 't2v',
        }
      : undefined,
  };
}

export function normalizeToolCallItem(raw: Record<string, unknown>, idx = 0): ChatToolCall {
  const statusRaw = String(raw.status ?? 'running').toLowerCase();
  const status: ChatToolCall['status'] =
    statusRaw === 'completed' || statusRaw === 'done' || statusRaw === 'ok'
      ? 'completed'
      : statusRaw === 'failed' || statusRaw === 'error'
        ? 'failed'
        : 'running';
  return {
    id: String(raw.tool_call_id ?? raw.id ?? raw.tool_name ?? `tc_${idx}`),
    tool_name: String(raw.tool_name ?? raw.name ?? 'tool'),
    title: typeof raw.title === 'string' ? raw.title : undefined,
    status,
    progress: typeof raw.progress === 'number' ? raw.progress : status === 'completed' ? 100 : undefined,
    summary: typeof raw.summary === 'string' ? raw.summary : undefined,
  };
}

export function normalizeHandoffCardItem(raw: Record<string, unknown>, idx = 0): ChatHandoffCard {
  const prefill =
    raw.prefill_params && typeof raw.prefill_params === 'object'
      ? (raw.prefill_params as Record<string, unknown>)
      : raw.params && typeof raw.params === 'object'
        ? (raw.params as Record<string, unknown>)
        : undefined;
  return {
    id: String(raw.id ?? `hof_${idx}`),
    target_module: String(raw.target_module ?? raw.module ?? 'workspace'),
    route: String(raw.route ?? ''),
    title: String(raw.title ?? '直达创作工作台'),
    summary: typeof raw.summary === 'string' ? raw.summary : typeof raw.description === 'string' ? raw.description : undefined,
    button_label: typeof raw.button_label === 'string' ? raw.button_label : typeof raw.action_label === 'string' ? raw.action_label : '一键跳转并预填参数',
    prefill_params: prefill,
  };
}
