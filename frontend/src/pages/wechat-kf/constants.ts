import type { AudioMixMode, KfChannelConfig, KfMatchMode, PrimaryTabId, ShortOpsSubTabId } from './types';
export { FALLBACK_TEMPLATES } from './templateCatalog';

export const CALLBACK_PUBLIC_URL = 'https://opc.liukun.com/api/v1/wechat-agent/callback';

export interface PrimaryTabMeta {
  id: PrimaryTabId;
  label: string;
  desc: string;
}

export const PRIMARY_TABS: PrimaryTabMeta[] = [
  { id: 'conversations', label: '会话工作台', desc: '实时客服会话、人工接管与交还 AI、SSE 增量推送' },
  { id: 'short-ops', label: '短视频运营', desc: '制作发布、抖音/视频号账号矩阵、8 套竖屏模板与定时任务' },
  { id: 'wechat-login', label: '个人微信登录', desc: '个人微信网页扫码绑定状态、二维码刷新倒计时与配置指引' },
  { id: 'channel', label: '渠道接入', desc: '企业微信公网 HTTPS 回调、凭证加密托管与连接探活测试' },
  { id: 'auto-reply', label: '自动回复', desc: '自动回复总开关、延迟与上下文窗口、兜底话术与优先级链路' },
  { id: 'llm-brain', label: '模型大脑', desc: '客服系统角色人设 Prompt、推理模型与 Temperature 调优' },
  { id: 'rules', label: '基础话术', desc: '多优先级关键词规则配置，支持 4 种匹配模式与实时启停' },
  { id: 'debug', label: '联调测试', desc: '模型直连测试台与全链路客服消息模拟联调' },
];

export const TAB_ALIASES: Record<string, PrimaryTabId> = {
  'channel-rules': 'channel',
  'debug-sim': 'debug',
};

export const SHORT_OPS_SUB_TABS: { id: ShortOpsSubTabId; label: string }[] = [
  { id: 'studio', label: '制作与发布' },
  { id: 'accounts', label: '账号矩阵' },
  { id: 'templates', label: '8套竖屏模板' },
  { id: 'tasks', label: '定时任务中心' },
];

export const MATCH_MODE_META: Record<KfMatchMode, { label: string; hint: string }> = {
  any: { label: '任一包含', hint: '消息包含任意一个关键词即命中' },
  all: { label: '全部包含', hint: '消息需同时包含所有关键词' },
  exact: { label: '精确匹配', hint: '消息内容与关键词完全一致' },
  prefix: { label: '前缀匹配', hint: '消息以任意关键词开头即命中' },
};

export const AUDIO_MIX_OPTIONS: { value: AudioMixMode; label: string; hint: string }[] = [
  { value: 'keep_original', label: '保留原声', hint: '完整保留素材原生人声与环境音' },
  { value: 'duck_original', label: '压低原声', hint: '人声清晰优先，自动闪避压低背景配乐' },
  { value: 'replace_original', label: '替换原声', hint: '静音原轨道，使用配音或模板音乐轨道' },
];

export const LLM_MODEL_OPTIONS: { value: string; label: string; note: string }[] = [
  { value: 'qwen3.8-27b', label: 'qwen3.8-27b（本地算力默认）', note: '本机 SRVOR 低延迟中文客服主力' },
  { value: 'deepseek-r1-70b', label: 'deepseek-r1-70b（深度推理）', note: '复杂政策解答与多轮售前顾问' },
  { value: 'kf_llm', label: 'kf_llm（自定义外部渠道）', note: '复用 API 接入模块中配置的客服专用模型' },
];

export const PROMPT_PRESETS: { id: string; title: string; content: string }[] = [
  {
    id: 'consultant',
    title: '企业产品顾问',
    content:
      '你是 AI-OPC 创业谷官方智能客服顾问。回答保持专业、克制、条理清晰，单次回复控制在 150 字以内。遇到报价定制、发票开具或私有化部署需求时，先总结客户诉求并引导转接人工顾问。',
  },
  {
    id: 'ecommerce',
    title: '短视频获客转化',
    content:
      '你是短视频内容团队的售前转化专员，热情简洁，善于围绕体验课、服务套餐与案例交付进行解答。每次回复给出一句明确的下一步行动建议，严禁承诺未经核实的折扣与交付时间。',
  },
  {
    id: 'support',
    title: '技术工单初筛',
    content:
      '你是技术支持一线客服，遇到系统报错或配置问题时，优先按步骤收集：1) 发生模块；2) 报错提示；3) 发生时间。能直接解决的给出 3 步以内的排查指南，复杂故障建议人工接管。',
  },
];

export const DEFAULT_CHANNEL_CONFIG: KfChannelConfig = {
  corp_id: '',
  open_kfid: '',
  callback_url: CALLBACK_PUBLIC_URL,
  has_secret: false,
  has_callback_token: false,
  has_encoding_aes_key: false,
  auto_reply_enabled: true,
  reply_delay_ms: 1500,
  context_window: 10,
  fallback_reply: '您好，已收到您的咨询，人工客服顾问正在为您接入，请稍候片刻。',
  system_prompt: PROMPT_PRESETS[0].content,
  llm_model: 'qwen3.8-27b',
  temperature: 0.3,
  wechat_open_appid: '',
  has_wechat_open_secret: false,
};
