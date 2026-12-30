export type AgentView = 'super_agent' | 'openclaw';

export type PresetMode = 'deep_chat' | 'task_plan' | 'content_create' | 'doc_analysis';

export interface ChatAttachment {
  id: string;
  asset_id?: string;
  filename: string;
  mime_type: string;
  size: number;
  url?: string;
  preview_url?: string;
  uploading?: boolean;
  progress?: number;
  error?: string;
}

export interface ChatSession {
  id: string;
  title: string;
  agent_view: AgentView;
  preset_mode: PresetMode;
  model_id: string;
  created_at?: string;
  updated_at?: string;
}

export interface ChatToolCall {
  id: string;
  tool_name: string;
  title?: string;
  status: 'running' | 'completed' | 'failed';
  progress?: number;
  summary?: string;
}

export interface ChatHandoffCard {
  id: string;
  target_module: string;
  route: string;
  title: string;
  summary?: string;
  button_label?: string;
  prefill_params?: Record<string, unknown>;
}

export interface ChatMessage {
  id: string;
  session_id: string;
  role: 'system' | 'user' | 'assistant';
  content: string;
  reasoning_content?: string;
  attachments?: ChatAttachment[];
  tool_calls?: ChatToolCall[];
  handoff_cards?: ChatHandoffCard[];
  status: 'streaming' | 'completed' | 'stopped' | 'failed';
  created_at?: string;
}

export interface PresetModeMeta {
  id: PresetMode;
  label: string;
  desc: string;
  samplePrompt: string;
}

export const PRESET_MODES: PresetModeMeta[] = [
  {
    id: 'deep_chat',
    label: '深度对话',
    desc: '多轮深度推理与业务问答',
    samplePrompt: '请结合 AI-OPC 全模态创作链路，设计一套单人创作者日更 3 条商业短视频的高效 SOP。',
  },
  {
    id: 'task_plan',
    label: '任务规划',
    desc: '拆解里程碑、资源与排期',
    samplePrompt: '帮我制定 7 天新品冷启动全案：包含电商 15 张套图、3 条数字人口播视频与抖音矩阵分发节奏。',
  },
  {
    id: 'content_create',
    label: '内容创作',
    desc: '爆款口播脚本、文案与分镜',
    samplePrompt: '为一款国产轻奢防晒精华写 3 版 45 秒强钩子口播脚本，标注景别切换与停顿重音。',
  },
  {
    id: 'doc_analysis',
    label: '文档分析',
    desc: '多模态附件解析与信息提炼',
    samplePrompt: '请分析我上传的产品资料与参考视觉图，提炼 5 大核心卖点并输出结构化对比表。',
  },
];

export const MODEL_OPTIONS: { id: string; label: string; tag: string; view: AgentView }[] = [
  { id: 'qwen3.8-27b', label: 'Qwen3.8-27B 多模态', tag: '本地多模态', view: 'super_agent' },
  { id: 'custom-super-agent', label: '自定义外部超级智能体', tag: 'API 接入', view: 'super_agent' },
  { id: 'openclaw-gateway', label: 'OpenClaw 远程智能体网关', tag: 'OpenClaw', view: 'openclaw' },
];

export const MAX_ATTACHMENTS = 8;
export const MAX_ATTACHMENT_BYTES = 64 * 1024 * 1024;
