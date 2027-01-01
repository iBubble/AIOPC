export interface AdminCardTypeSpec {
  card_type: string;
  label: string;
  category: string;
  defaultProtocol: string;
  baseUrlPlaceholder: string;
  modelPlaceholder: string;
  localFallback: string;
  isAvatar?: boolean;
}

/** 10 种全局大模型与全驱数字人通道卡片类型清单 */
export const ADMIN_CARD_TYPES: AdminCardTypeSpec[] = [
  {
    card_type: 'super_agent',
    label: '超级智能体 LLM',
    category: '对话推理',
    defaultProtocol: 'chat_completions',
    baseUrlPlaceholder: 'https://api.openai.com/v1',
    modelPlaceholder: 'gpt-4.1 / qwen3.8-27b',
    localFallback: '本机 SRVOR Qwen3.8-27B (:29101)',
  },
  {
    card_type: 'image_std',
    label: '标准图像生成',
    category: '图像生成',
    defaultProtocol: 'openai_image',
    baseUrlPlaceholder: 'https://api.openai.com/v1',
    modelPlaceholder: 'gpt-image-1 / z-image-turbo',
    localFallback: '本机 SRVOR Z-Image-Turbo (:29103)',
  },
  {
    card_type: 'image_26',
    label: 'Image 2.6 高精生图',
    category: '图像生成',
    defaultProtocol: 'openai_image',
    baseUrlPlaceholder: 'https://api.provider.example/v1',
    modelPlaceholder: 'image-2.6-pro',
    localFallback: '本机 SRVOR Qwen-Edit-2511 (:29105)',
  },
  {
    card_type: 'image_async',
    label: 'GPT Image 异步通道',
    category: '图像生成',
    defaultProtocol: 'async_task',
    baseUrlPlaceholder: 'https://api.async-image.example/v1',
    modelPlaceholder: 'gpt-image-1-async',
    localFallback: '本机 SRVOR Z-Image-Turbo (:29103)',
  },
  {
    card_type: 'video_api',
    label: '外部视频生成 API',
    category: '视频生成',
    defaultProtocol: 'async_task',
    baseUrlPlaceholder: 'https://api.video-cloud.example/v1',
    modelPlaceholder: 'minimax-video-h3 / sora-2',
    localFallback: '本机 SRVOR MiniMax-H3 (:29102)',
  },
  {
    card_type: 'director_m4',
    label: '导演分镜 MiniMax-M4',
    category: '导演分镜',
    defaultProtocol: 'chat_completions',
    baseUrlPlaceholder: 'https://api.minimax.chat/v1',
    modelPlaceholder: 'MiniMax-M4 / abab6.5s',
    localFallback: '本机 SRVOR Qwen3.8-27B (:29101)',
  },
  {
    card_type: 'volc_tts_v3',
    label: '火山豆包语音 V3',
    category: '语音合成',
    defaultProtocol: 'async_task',
    baseUrlPlaceholder: 'https://openspeech.bytedance.com/api/v3/tts/unidirectional',
    modelPlaceholder: 'volc_tts_v3_streaming',
    localFallback: '本机 SRVOR VoiceClone (:29110)',
  },
  {
    card_type: 'kf_llm',
    label: '微信客服大脑 LLM',
    category: '智能客服',
    defaultProtocol: 'chat_completions',
    baseUrlPlaceholder: 'https://api.openai.com/v1',
    modelPlaceholder: 'deepseek-chat / qwen3.8-27b',
    localFallback: '本机 SRVOR Qwen3.8-27B (:29101)',
  },
  {
    card_type: 'avatar_main',
    label: '全驱数字人·云端主通道',
    category: '全驱数字人',
    defaultProtocol: 'async_task',
    baseUrlPlaceholder: 'https://a.apivip.vip',
    modelPlaceholder: 'avatar-omni-main',
    localFallback: '本机 MiniMax-H3 Ref2VA + Lipsync',
    isAvatar: true,
  },
  {
    card_type: 'avatar_relay',
    label: '全驱数字人·云端扩展通道',
    category: '全驱数字人',
    defaultProtocol: 'async_task',
    baseUrlPlaceholder: 'https://api.cnsora2.com',
    modelPlaceholder: 'avatar-omni-relay',
    localFallback: '本机 MiniMax-H3 Ref2VA + Lipsync',
    isAvatar: true,
  },
];

export const ROUTE_MODE_OPTIONS = [
  { value: 'user_first', label: '用户私有覆盖优先（User > Global > SRVOR）' },
  { value: 'global_first', label: '后台全局默认优先（Global > SRVOR）' },
  { value: 'srvor_only', label: '严格锁定本机 SRVOR 算力底座' },
] as const;

export const PROTOCOL_OPTIONS = [
  { value: 'chat_completions', label: 'chat_completions · OpenAI 对话兼容' },
  { value: 'responses', label: 'responses · Responses 推理协议' },
  { value: 'openai_image', label: 'openai_image · 同步生图协议' },
  { value: 'async_task', label: 'async_task · 异步轮询任务协议' },
] as const;

export const VENDOR_OPTIONS = [
  { value: 'openai_compatible', label: 'OpenAI 兼容网关' },
  { value: 'minimax', label: 'MiniMax 开放平台' },
  { value: 'volcengine', label: '火山引擎豆包语音' },
  { value: 'avatar_cloud', label: '全驱数字人云端通道' },
  { value: 'custom', label: '自定义外部服务' },
] as const;

export function getCardTypeSpec(cardType: string): AdminCardTypeSpec | undefined {
  return ADMIN_CARD_TYPES.find((item) => item.card_type === cardType);
}
