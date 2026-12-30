export type ProviderCardType =
  | 'super_agent'
  | 'image_std'
  | 'image_26'
  | 'image_async'
  | 'video_api'
  | 'director_m4'
  | 'volc_tts_v3'
  | 'kf_llm';

export type ProviderProtocol =
  | 'chat_completions'
  | 'responses'
  | 'openai_image'
  | 'async_task';

export interface ProviderCardSpec {
  card_type: ProviderCardType;
  title: string;
  subtitle: string;
  description: string;
  defaultProtocol: ProviderProtocol;
  baseUrlPlaceholder: string;
  modelPlaceholder: string;
}

export interface ProviderCardConfig {
  card_type: ProviderCardType;
  display_name?: string;
  category?: string;
  base_url: string;
  model_id: string;
  protocol: ProviderProtocol | string;
  has_api_key: boolean;
  api_key_masked: string;
  enabled: boolean;
  local_fallback?: string;
  extra_config?: Record<string, unknown>;
  updated_at?: string;
}

export const LOCAL_SRVOR_DEFAULTS: Record<ProviderCardType, { model: string; port: string }> = {
  super_agent: { model: 'Qwen3.8-27B', port: ':29101' },
  image_std: { model: 'Z-Image-Turbo', port: ':29103' },
  image_26: { model: 'Qwen-Image-Edit-2511', port: ':29105' },
  image_async: { model: 'Z-Image-Turbo', port: ':29103' },
  video_api: { model: 'MiniMax-H3', port: ':29102' },
  director_m4: { model: 'Qwen3.8-27B', port: ':29101' },
  volc_tts_v3: { model: 'VoiceClone / CosyVoice3', port: ':29110' },
  kf_llm: { model: 'Qwen3.8-27B', port: ':29101' },
};

export interface ProviderTestResult {
  ok: boolean;
  status_code?: number;
  latency_ms?: number;
  mode?: string;
  message: string;
}

export interface LocalReferenceEndpoint {
  module?: string;
  name: string;
  method: string;
  url: string;
  auth?: string;
  curl?: string;
  description?: string;
}

export interface LocalReferenceData {
  public_base: string;
  auth_scheme?: string;
  auth_header?: string;
  sse_query?: string;
  endpoints: LocalReferenceEndpoint[];
}

export const PROTOCOL_OPTIONS: Array<{ value: ProviderProtocol; label: string }> = [
  { value: 'chat_completions', label: 'chat_completions · OpenAI 对话兼容' },
  { value: 'responses', label: 'responses · Responses 推理协议' },
  { value: 'openai_image', label: 'openai_image · 同步生图协议' },
  { value: 'async_task', label: 'async_task · 异步轮询任务协议' },
];

export const PROVIDER_CARD_SPECS: ProviderCardSpec[] = [
  {
    card_type: 'super_agent',
    title: 'AI 智能助手 / 超级智能体 LLM',
    subtitle: 'SUPER AGENT BRAIN',
    description: '驱动模块 01 多模态对话、任务规划与文案策划；未配置时自动使用本机 SRVOR Qwen3.8。',
    defaultProtocol: 'chat_completions',
    baseUrlPlaceholder: 'https://api.openai.com/v1',
    modelPlaceholder: 'gpt-4.1 / qwen3.8-27b',
  },
  {
    card_type: 'image_std',
    title: '标准图像生成 / Z-Image / OpenAI Image',
    subtitle: 'STANDARD IMAGE ENGINE',
    description: '用于文生图与电商主图高速出图；未配置时直连本机 SRVOR Z-Image-Turbo。',
    defaultProtocol: 'openai_image',
    baseUrlPlaceholder: 'https://api.openai.com/v1',
    modelPlaceholder: 'gpt-image-1 / z-image-turbo',
  },
  {
    card_type: 'image_26',
    title: '外部 Image 2.6 高精度生图',
    subtitle: 'EXTERNAL IMAGE 2.6',
    description: '接入外部高精度商业摄影与细粒度文字渲染图像通道。',
    defaultProtocol: 'openai_image',
    baseUrlPlaceholder: 'https://api.provider.example/v1',
    modelPlaceholder: 'image-2.6-pro',
  },
  {
    card_type: 'image_async',
    title: '外部异步生图通道 / GPT Image Async',
    subtitle: 'ASYNC IMAGE PIPELINE',
    description: '高并发套图与多图参考异步队列提交、轮询回调通道。',
    defaultProtocol: 'async_task',
    baseUrlPlaceholder: 'https://api.async-image.example/v1',
    modelPlaceholder: 'gpt-image-1-async',
  },
  {
    card_type: 'video_api',
    title: '外部视频生成 API 通道',
    subtitle: 'EXTERNAL VIDEO API',
    description: '扩展云端图生视频、首尾帧及电影级长镜头异步任务通道。',
    defaultProtocol: 'async_task',
    baseUrlPlaceholder: 'https://api.video-cloud.example/v1',
    modelPlaceholder: 'minimax-video-h3 / sora-2',
  },
  {
    card_type: 'director_m4',
    title: 'AI 导演分镜专用模型 MiniMax-M4',
    subtitle: 'DIRECTOR STORYBOARD M4',
    description: '专用于短剧拆解、黄金钩子脚本与结构化角色圣经 JSON 输出。',
    defaultProtocol: 'chat_completions',
    baseUrlPlaceholder: 'https://api.minimax.chat/v1',
    modelPlaceholder: 'MiniMax-M4 / abab6.5s',
  },
  {
    card_type: 'volc_tts_v3',
    title: '火山豆包云音色 TTS V3',
    subtitle: 'VOLCENGINE TTS V3',
    description: '语音实验室与数字人高自然度中文方言、情绪朗读云音色合成接口。',
    defaultProtocol: 'async_task',
    baseUrlPlaceholder: 'https://openspeech.bytedance.com/api/v3/tts',
    modelPlaceholder: 'volc_tts_v3_streaming',
  },
  {
    card_type: 'kf_llm',
    title: '微信智能客服专用模型大脑',
    subtitle: 'WECHAT KF AGENT LLM',
    description: '企业微信客服独立知识库问答与多轮低延迟自动回复大脑。',
    defaultProtocol: 'chat_completions',
    baseUrlPlaceholder: 'https://api.openai.com/v1',
    modelPlaceholder: 'deepseek-chat / qwen3.8-27b',
  },
];

export const FALLBACK_LOCAL_REFERENCE: LocalReferenceData = {
  public_base: typeof window !== 'undefined' ? window.location.origin : 'https://opc.example.com',
  auth_scheme: 'Authorization: Bearer <YOUR_JWT_TOKEN>',
  endpoints: [
    { name: 'AI 对话流式接口 (SSE)', method: 'POST', url: '/api/v1/chat/sessions/{id}/completions', description: '多模态超级智能体 SSE 增量推流' },
    { name: '智能图片生成', method: 'POST', url: '/api/v1/images/generate', description: '文生图与 LoRA 风格化渲染' },
    { name: '智能视频生成', method: 'POST', url: '/api/v1/videos/generate', description: '单镜头文/图/多图异步视频生成' },
    { name: 'AI 导演分镜生成', method: 'POST', url: '/api/v1/director/generate', description: '输出结构化角色圣经与逐镜分镜' },
    { name: '视频高清超分增强', method: 'POST', url: '/api/v1/video-hd/upscale', description: '720P/1080P/4K 增强任务提交' },
    { name: '历史项目记忆导出', method: 'GET', url: '/api/v1/history/export?format=md', description: '导出 Markdown 或智能体 JSONL' },
  ],
};
