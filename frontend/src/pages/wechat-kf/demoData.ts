import type { KfConversation, KfMessage, KfReplyRule, PublishTask, SocialAccount } from './types';
export { formatShortTime, isGracefulFallbackError, unwrapItems } from './utils';

export const FALLBACK_CONVERSATIONS: KfConversation[] = [
  {
    id: 'conv_demo_01', external_user_id: 'wm_opc_8831', customer_name: '林致远 · 电商运营总监',
    status: 'ai', unread_count: 2, handover_note: '意向了解私有化部署与短视频矩阵托管方案',
    last_message_preview: '请问企业版支持同时绑定多少个抖音和视频号矩阵账号？',
    last_message_at: '2026-12-17T00:48:00Z',
  },
  {
    id: 'conv_demo_02', external_user_id: 'wm_opc_5190', customer_name: '陈晓宁 · MCN 制作人',
    status: 'human', unread_count: 0, handover_note: '已进入报价沟通阶段，需确认季度服务合同模板',
    last_message_preview: '好的，我这边等您发一下标准合同和开票信息。',
    last_message_at: '2026-12-17T00:35:00Z',
  },
  {
    id: 'conv_demo_03', external_user_id: 'wm_opc_3042', customer_name: '周明哲 · 品牌主理人',
    status: 'ai', unread_count: 1, handover_note: '',
    last_message_preview: '怎么配置企业微信客服回调 URL 和 EncodingAESKey？',
    last_message_at: '2026-12-16T23:55:00Z',
  },
];

export const FALLBACK_MESSAGES: Record<string, KfMessage[]> = {
  conv_demo_01: [
    {
      id: 'msg_demo_101', conversation_id: 'conv_demo_01', direction: 'inbound', source: 'customer',
      msg_type: 'text', content: '你好，想了解一下你们的短视频矩阵和微信智能客服价格方案。',
      created_at: '2026-12-17T00:44:00Z',
    },
    {
      id: 'msg_demo_102', conversation_id: 'conv_demo_01', direction: 'outbound', source: 'rule_reply',
      msg_type: 'text', content: '您好！AI-OPC 创业谷提供个人创作者版、工作室版与企业私有化版，支持微信客服托管与短视频批量制作。请问您团队大概的账号规模是多少？',
      created_at: '2026-12-17T00:44:02Z',
    },
    {
      id: 'msg_demo_103', conversation_id: 'conv_demo_01', direction: 'inbound', source: 'customer',
      msg_type: 'text', content: '请问企业版支持同时绑定多少个抖音和视频号矩阵账号？',
      created_at: '2026-12-17T00:48:00Z',
    },
    {
      id: 'msg_demo_104', conversation_id: 'conv_demo_01', direction: 'outbound', source: 'ai_agent',
      msg_type: 'text', content: '企业版按工作空间隔离，支持绑定不限数量的抖音 OAuth 授权账号与微信视频号人工档案，并可统一编排定时发布任务。需要我为您安排专属顾问演示吗？',
      created_at: '2026-12-17T00:48:03Z',
    },
  ],
  conv_demo_02: [
    {
      id: 'msg_demo_201', conversation_id: 'conv_demo_02', direction: 'inbound', source: 'customer',
      msg_type: 'text', content: '我们打算先签约一个季度，可以开 6% 增值税专票吗？',
      created_at: '2026-12-17T00:31:00Z',
    },
    {
      id: 'msg_demo_202', conversation_id: 'conv_demo_02', direction: 'outbound', source: 'human_agent',
      msg_type: 'text', content: '可以的，我们支持开具 6% 信息技术服务类增值税专用发票，我现在把标准合同和开票资料清单发给您。',
      created_at: '2026-12-17T00:33:00Z',
    },
    {
      id: 'msg_demo_203', conversation_id: 'conv_demo_02', direction: 'inbound', source: 'customer',
      msg_type: 'text', content: '好的，我这边等您发一下标准合同和开票信息。',
      created_at: '2026-12-17T00:35:00Z',
    },
  ],
  conv_demo_03: [
    {
      id: 'msg_demo_301', conversation_id: 'conv_demo_03', direction: 'inbound', source: 'customer',
      msg_type: 'text', content: '怎么配置企业微信客服回调 URL 和 EncodingAESKey？',
      created_at: '2026-12-16T23:55:00Z',
    },
  ],
};

export const FALLBACK_RULES: KfReplyRule[] = [
  {
    id: 'rule_demo_01', priority: 1, match_mode: 'any', keywords: ['价格', '报价', '多少钱', '收费'],
    reply_text: '您好！AI-OPC 创业谷提供创作者版、工作室版与企业私有化版，可根据账号规模与算力并发灵活配置。回复「人工」可立刻转接商务顾问获取详细报价单。',
    enabled: true,
  },
  {
    id: 'rule_demo_02', priority: 5, match_mode: 'prefix', keywords: ['转人工', '人工客服', '找客服'],
    reply_text: '已为您标记人工接入请求，在线顾问将在 1 分钟内为您响应，请稍候。',
    enabled: true,
  },
  {
    id: 'rule_demo_03', priority: 12, match_mode: 'all', keywords: ['发票', '专票'],
    reply_text: '支持开具 6% 增值税电子专用发票与普通发票，请在付款后提供抬头、税号与接收邮箱。',
    enabled: true,
  },
];

export const FALLBACK_ACCOUNTS: SocialAccount[] = [
  {
    id: 'acc_demo_dy_01', platform: 'douyin', account_name: 'AI-OPC 创业谷官方号',
    open_id: 'dy_open_9a72f1c4', client_key: 'aw9k2m7x01p8',
    scopes: ['video.create', 'video.data', 'user_info'], status: 'connected',
    token_expires_at: '2027-01-15T00:00:00Z',
  },
  {
    id: 'acc_demo_wx_01', platform: 'wechat_channels', account_name: '创业谷短视频实验室（视频号）',
    open_id: 'sph_manual_01', scopes: ['manual_package_export'], status: 'manual_only',
  },
];

export const FALLBACK_PUBLISH_TASKS: PublishTask[] = [
  {
    id: 'pub_demo_01', account_id: 'acc_demo_dy_01', account_name: 'AI-OPC 创业谷官方号',
    platform: 'douyin', title: '3 分钟搭好企业微信 AI 客服：自动回复 + 人工无缝接管',
    tags: ['AI客服', '企业微信', '效率工具'], template_id: 'ops_knowledge_blue',
    audio_mix_mode: 'duck_original', schedule_at: '2026-12-17T18:30:00Z',
    status: 'scheduled', created_at: '2026-12-17T00:20:00Z',
  },
  {
    id: 'pub_demo_02', account_id: 'acc_demo_wx_01', account_name: '创业谷短视频实验室（视频号）',
    platform: 'wechat_channels', title: '单人团队如何靠 8 套竖屏模板日更 5 条高质量干货？',
    tags: ['短视频运营', '视频号', '内容矩阵'], template_id: 'ops_ecom_pitch',
    audio_mix_mode: 'keep_original', status: 'manual_export',
    created_at: '2026-12-16T22:10:00Z',
  },
];
