import React, { useCallback, useEffect, useState } from 'react';
import { ArrowRight, CheckCircle2, ClipboardCheck, RefreshCw } from 'lucide-react';
import { api } from '@/lib/api';
import { unwrapItems } from './utils';
import type { KfChannelConfig, KfPreflightCheckItem, KfReplyRule, PrimaryTabId } from './types';

interface DebugPreflightPanelProps {
  channelConfig?: KfChannelConfig;
  modelVerified?: boolean;
  onJumpTab?: (tab: PrimaryTabId) => void;
}

interface PreflightApiResponse {
  items?: Array<{ key?: string; title?: string; detail?: string; passed?: boolean; ok?: boolean }>;
  checks?: Array<{ key?: string; title?: string; detail?: string; passed?: boolean; ok?: boolean }>;
  channel_ready?: boolean;
  model_ready?: boolean;
  rules_enabled_count?: number;
  enabled_rules_count?: number;
}

/** 联调测试右侧栏：上线前检查项（官方渠道 / 模型参数 / 确定话术 / 人工值守） */
export const DebugPreflightPanel: React.FC<DebugPreflightPanelProps> = ({
  channelConfig,
  modelVerified = false,
  onJumpTab,
}) => {
  const [loading, setLoading] = useState(false);
  const [enabledRulesCount, setEnabledRulesCount] = useState(0);
  const [remoteChecks, setRemoteChecks] = useState<KfPreflightCheckItem[] | null>(null);

  const loadChecklist = useCallback(async () => {
    setLoading(true);
    try {
      const [preflightRes, rulesRes] = await Promise.all([
        api.get<PreflightApiResponse>('/api/v1/kf/preflight').catch(() => null),
        api.get<unknown>('/api/v1/kf/rules').catch(() => null),
      ]);
      if (rulesRes) {
        const list = unwrapItems<KfReplyRule>(rulesRes);
        setEnabledRulesCount(list.filter((r) => r.enabled).length);
      }
      const rawItems = preflightRes?.items || preflightRes?.checks;
      if (Array.isArray(rawItems) && rawItems.length > 0) {
        const tabMap: Record<string, PrimaryTabId> = {
          channel: 'channel',
          model: 'llm-brain',
          rules: 'rules',
          human: 'conversations',
          human_duty: 'auto-reply',
        };
        setRemoteChecks(
          rawItems.map((it, idx) => ({
            key: it.key || `check_${idx}`,
            title: it.title || `检查项 ${idx + 1}`,
            detail: it.detail || '',
            passed: Boolean(it.passed ?? it.ok),
            targetTab: it.key ? tabMap[it.key] : undefined,
          })),
        );
      } else {
        setRemoteChecks(null);
      }
      if (typeof (preflightRes?.enabled_rules_count ?? preflightRes?.rules_enabled_count) === 'number') {
        setEnabledRulesCount((preflightRes?.enabled_rules_count ?? preflightRes?.rules_enabled_count) as number);
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadChecklist();
  }, [loadChecklist]);

  const channelReady = Boolean(
    channelConfig?.corp_id &&
      channelConfig?.open_kfid &&
      channelConfig?.has_secret &&
      channelConfig?.has_callback_token &&
      channelConfig?.has_encoding_aes_key,
  );
  const modelReady = Boolean(channelConfig?.llm_model?.trim()) || modelVerified;
  const rulesReady = enabledRulesCount > 0;

  const fallbackChecks: KfPreflightCheckItem[] = [
    {
      key: 'channel',
      title: '官方渠道',
      detail: channelReady
        ? '企业 API 凭证已验证，账号与回调参数已配置'
        : '请到「渠道接入」填齐 CorpID、OpenKFID、Secret、Token 与 43 位 AESKey',
      passed: channelReady,
      targetTab: 'channel',
    },
    {
      key: 'model',
      title: '模型参数',
      detail: modelVerified
        ? `直连已验证通过（${channelConfig?.llm_model || 'qwen3.8-27b'}）`
        : `当前模型 ${channelConfig?.llm_model || 'qwen3.8-27b'} 已配好；请运行左侧直连测试`,
      passed: modelReady,
      targetTab: 'llm-brain',
    },
    {
      key: 'rules',
      title: '确定话术',
      detail: rulesReady
        ? `已启用 ${enabledRulesCount} 条高频问题可审计话术`
        : '尚未启用关键词话术，建议前往「基础话术」补充高频固定答复',
      passed: rulesReady,
      targetTab: 'rules',
    },
    {
      key: 'human',
      title: '人工值守',
      detail: '明确退款、赔付、合同及特殊折扣类问题的值守接管人',
      passed: Boolean(channelConfig?.fallback_reply?.trim()),
      targetTab: 'conversations',
    },
  ];

  const items = remoteChecks && remoteChecks.length > 0 ? remoteChecks : fallbackChecks;
  const passedCount = items.filter((i) => i.passed).length;

  return (
    <aside className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <ClipboardCheck className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">上线前检查项</h3>
        </div>
        <div className="flex items-center gap-2">
          <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
            {passedCount}/{items.length}
          </span>
          <button
            type="button"
            disabled={loading}
            onClick={() => void loadChecklist()}
            title="刷新检查项"
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1 text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      <p className="text-[11px] leading-relaxed text-[var(--text-muted)]">
        先验证左栏模型直连，再跑中间消息模拟，最后逐项核对以下 4 项准入清单。
      </p>

      <ul className="space-y-2.5">
        {items.map((item, idx) => (
          <li
            key={item.key}
            className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3"
          >
            <div className="flex items-start gap-2.5">
              <span
                className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-bold ${
                  item.passed
                    ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                    : 'bg-[var(--bg-surface)] text-[var(--text-muted)] border border-[var(--border-subtle)]'
                }`}
              >
                {item.passed ? <CheckCircle2 className="h-3.5 w-3.5" /> : idx + 1}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs font-semibold text-[var(--text-primary)]">{item.title}</span>
                  {item.targetTab && onJumpTab && (
                    <button
                      type="button"
                      onClick={() => onJumpTab(item.targetTab!)}
                      className="inline-flex items-center gap-0.5 text-[10px] font-medium text-[var(--accent)] hover:underline"
                    >
                      <span>前往配置</span>
                      <ArrowRight className="h-2.5 w-2.5" />
                    </button>
                  )}
                </div>
                <p className="mt-1 text-[11px] leading-relaxed text-[var(--text-secondary)]">{item.detail}</p>
              </div>
            </div>
          </li>
        ))}
      </ul>
    </aside>
  );
};
