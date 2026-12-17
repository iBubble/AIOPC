import React, { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { BookOpen, Brain, Bug, Clapperboard, Link2, MessageSquareText, QrCode, SlidersHorizontal } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { DEFAULT_CHANNEL_CONFIG, PRIMARY_TABS, TAB_ALIASES } from './constants';
import { isGracefulFallbackError } from './demoData';
import { NoticeBanner } from './NoticeBanner';
import { ConversationsTab } from './ConversationsTab';
import { ShortOpsTab } from './ShortOpsTab';
import { WechatLoginTab } from './WechatLoginTab';
import { ChannelConfigTab } from './ChannelConfigTab';
import { AutoReplyTab } from './AutoReplyTab';
import { LlmBrainTab } from './LlmBrainTab';
import { RulesTab } from './RulesTab';
import { DebugTab } from './DebugTab';
import type { KfChannelConfig, KfChannelUpdatePayload, NoticeState, PrimaryTabId } from './types';

const TAB_ICONS: Record<PrimaryTabId, React.ComponentType<{ className?: string }>> = {
  conversations: MessageSquareText, 'short-ops': Clapperboard, 'wechat-login': QrCode,
  channel: Link2, 'auto-reply': SlidersHorizontal, 'llm-brain': Brain, rules: BookOpen, debug: Bug,
};

function resolvePrimaryTab(raw: string | null): PrimaryTabId {
  if (!raw) return 'conversations';
  if (PRIMARY_TABS.some((t) => t.id === raw)) return raw as PrimaryTabId;
  return TAB_ALIASES[raw] ?? 'conversations';
}

function mergeChannel(prev: KfChannelConfig, patch: KfChannelUpdatePayload, remote?: Partial<KfChannelConfig>): KfChannelConfig {
  return {
    ...prev, ...patch, ...(remote && typeof remote === 'object' ? remote : {}),
    has_secret: Boolean(patch.secret) || remote?.has_secret || prev.has_secret,
    has_callback_token: Boolean(patch.callback_token) || remote?.has_callback_token || prev.has_callback_token,
    has_encoding_aes_key: Boolean(patch.encoding_aes_key) || remote?.has_encoding_aes_key || prev.has_encoding_aes_key,
  };
}

/** 02 微信智能客服与短视频运营一体化工作台 */
const WechatKfPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<PrimaryTabId>(() => resolvePrimaryTab(searchParams.get('tab')));
  const [channelConfig, setChannelConfig] = useState<KfChannelConfig>(DEFAULT_CHANNEL_CONFIG);
  const [savingChannel, setSavingChannel] = useState(false);
  const [globalNotice, setGlobalNotice] = useState<NoticeState | null>(null);

  useEffect(() => { setActiveTab(resolvePrimaryTab(searchParams.get('tab'))); }, [searchParams]);

  const loadChannelConfig = useCallback(async () => {
    try {
      const data = await api.get<Partial<KfChannelConfig>>('/api/v1/kf/channel');
      if (data && typeof data === 'object') setChannelConfig((prev) => ({ ...prev, ...data }));
    } catch (err) {
      if (!isGracefulFallbackError(err)) setGlobalNotice({ tone: 'err', text: err instanceof Error ? err.message : '加载客服渠道配置失败' });
    }
  }, []);

  useEffect(() => { void loadChannelConfig(); }, [loadChannelConfig]);
  useAuthRefresh(() => {
    setGlobalNotice(null);
    void loadChannelConfig();
  });

  const switchTab = (next: PrimaryTabId) => {
    setActiveTab(next);
    const params = new URLSearchParams(searchParams);
    params.set('tab', next);
    if (next !== 'short-ops') params.delete('sub');
    setSearchParams(params, { replace: true });
  };

  const handleSaveChannel = async (patch: KfChannelUpdatePayload) => {
    setSavingChannel(true);
    try {
      const updated = await api.put<Partial<KfChannelConfig>>('/api/v1/kf/channel', { ...channelConfig, ...patch });
      setChannelConfig((prev) => mergeChannel(prev, patch, updated));
      setGlobalNotice({ tone: 'ok', text: '微信智能客服配置已保存并加密生效' });
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        setChannelConfig((prev) => mergeChannel(prev, patch));
        setGlobalNotice({ tone: 'warn', text: '渠道保存接口暂未联机，已暂存于当前工作台状态。' });
      } else {
        setGlobalNotice({ tone: 'err', text: err instanceof Error ? err.message : '保存配置失败' });
      }
    } finally {
      setSavingChannel(false);
    }
  };

  const currentTabMeta = PRIMARY_TABS.find((t) => t.id === activeTab) ?? PRIMARY_TABS[0];

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="02 · WECHAT KF & SHORT-VIDEO OPS"
        title="微信智能客服与短视频运营"
        subtitle="企业微信智能客服全链路工作台与抖音 / 视频号短视频矩阵运营中枢：会话实时接管、模板合成、渠道加密托管与联调测试。"
        badge={
          <span className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10px] font-medium ${
            channelConfig.auto_reply_enabled ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--bg-elevated)] text-[var(--text-muted)]'
          }`}>
            {channelConfig.auto_reply_enabled ? '自动回复已开启' : '自动回复已暂停'}
          </span>
        }
      />

      <div role="tablist" aria-label="微信智能客服与短视频运营功能模块" className="flex flex-wrap items-center gap-1.5 border-b border-[var(--border-subtle)] pb-3">
        {PRIMARY_TABS.map((tab) => {
          const Icon = TAB_ICONS[tab.id];
          const selected = tab.id === activeTab;
          return (
            <button
              key={tab.id} type="button" role="tab" aria-selected={selected} onClick={() => switchTab(tab.id)}
              className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-medium transition-colors ${
                selected ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" /><span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      <p className="text-xs text-[var(--text-muted)]">{currentTabMeta.desc}</p>
      <NoticeBanner notice={globalNotice} onClose={() => setGlobalNotice(null)} />

      {activeTab === 'conversations' && <ConversationsTab />}
      {activeTab === 'short-ops' && <ShortOpsTab />}
      {activeTab === 'wechat-login' && <WechatLoginTab />}
      {activeTab === 'channel' && <ChannelConfigTab config={channelConfig} saving={savingChannel} onSave={handleSaveChannel} />}
      {activeTab === 'auto-reply' && <AutoReplyTab config={channelConfig} saving={savingChannel} onSave={handleSaveChannel} />}
      {activeTab === 'llm-brain' && <LlmBrainTab config={channelConfig} saving={savingChannel} onSave={handleSaveChannel} />}
      {activeTab === 'rules' && <RulesTab />}
      {activeTab === 'debug' && <DebugTab activeModel={channelConfig.llm_model} />}
    </div>
  );
};

export default WechatKfPage;
