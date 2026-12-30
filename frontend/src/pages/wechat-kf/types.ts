/** 02 微信智能客服与短视频运营模块领域类型定义 */
export * from './opsTypes';

export type PrimaryTabId =
  | 'conversations' | 'short-ops' | 'wechat-login' | 'channel'
  | 'auto-reply' | 'llm-brain' | 'rules' | 'debug';

export type KfConversationStatus = 'ai' | 'human' | 'closed';
export type KfMessageDirection = 'inbound' | 'outbound';
export type KfMessageSource =
  | 'customer' | 'rule_reply' | 'ai_agent' | 'human_agent' | 'rule' | 'ai' | 'human';
export type KfMatchMode = 'any' | 'all' | 'exact' | 'prefix';

export interface NoticeState {
  tone: 'ok' | 'warn' | 'err' | 'info';
  text: string;
}

export interface KfConversation {
  id: string;
  external_user_id: string;
  customer_name: string;
  status: KfConversationStatus;
  unread_count: number;
  handover_note: string;
  handoff_note?: string;
  last_message_preview: string;
  last_message_at: string;
}

export interface KfMessage {
  id: string;
  conversation_id: string;
  direction: KfMessageDirection;
  source: KfMessageSource;
  db_source?: string;
  msg_type: string;
  content: string;
  status?: 'accepted' | 'failed' | 'pending' | 'received' | string;
  delivery_status?: 'accepted' | 'failed' | 'pending' | string;
  error?: string;
  error_message?: string;
  delivery_error?: string;
  external_msg_id?: string;
  created_at: string;
}

export interface KfHandoffRuleItem {
  id: string;
  title: string;
  description?: string;
  keywords: string[];
  action: 'suggest_handoff' | 'auto_handoff' | string;
  enabled: boolean;
}

export interface KfChannelConfig {
  corp_id: string;
  open_kfid: string;
  callback_url?: string;
  sync_cursor?: string;
  last_sync_at?: string;
  has_secret?: boolean;
  secret_masked?: string;
  has_callback_token?: boolean;
  callback_token_masked?: string;
  has_encoding_aes_key?: boolean;
  encoding_aes_masked?: string;
  encoding_aes_key_masked?: string;
  auto_reply_enabled: boolean;
  reply_delay_ms: number;
  context_window: number;
  fallback_reply: string;
  system_prompt: string;
  llm_model: string;
  temperature: number;
  wechat_open_appid?: string;
  has_wechat_open_secret?: boolean;
  handoff_scenarios?: string[];
}

export interface KfChannelUpdatePayload extends Partial<KfChannelConfig> {
  secret?: string;
  callback_token?: string;
  encoding_aes_key?: string;
  wechat_open_secret?: string;
}

export interface KfChannelTestResult {
  ok?: boolean;
  connected?: boolean;
  latency_ms?: number;
  errcode?: number;
  errmsg?: string;
  error?: string;
  aes_key_valid?: boolean;
  message?: string;
}

export interface KfReplyRule {
  id: string;
  priority: number;
  match_mode: KfMatchMode;
  keywords: string[];
  reply_text: string;
  enabled: boolean;
  updated_at?: string;
}

export interface KfDebugChatResult {
  reply: string;
  model?: string;
  latency_ms?: number;
  tokens?: number;
}

export interface KfDebugTraceStep {
  stage: string;
  matched: boolean;
  detail: string;
}

export interface KfDebugSimulateResult {
  hit_source?: 'rule_reply' | 'ai_agent' | 'fallback';
  source?: string;
  db_source?: string;
  matched_rule_id?: string;
  matched_keywords?: string[];
  handoff_suggested?: boolean;
  handoff_rule?: KfHandoffRuleItem;
  reply: string;
  latency_ms?: number;
  trace?: KfDebugTraceStep[];
}

export interface KfPreflightCheckItem {
  key: string;
  title: string;
  detail: string;
  passed: boolean;
  targetTab?: PrimaryTabId;
}
