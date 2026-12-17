import React, { useState } from 'react';
import { DownloadCloud, Eye, EyeOff, KeyRound, Lock, Trash2 } from 'lucide-react';
import { PROTOCOL_OPTIONS, type ProviderCardSpec, type ProviderProtocol } from './types';

interface ProviderCardFieldsProps {
  spec: ProviderCardSpec;
  baseUrl: string;
  protocol: string;
  modelId: string;
  apiKeyInput: string;
  clearKeyPending?: boolean;
  extraConfig?: Record<string, unknown>;
  hasApiKey: boolean;
  apiKeyMasked: string;
  fetchedModels: string[];
  fetchingModels: boolean;
  onBaseUrlChange: (val: string) => void;
  onProtocolChange: (val: ProviderProtocol) => void;
  onModelIdChange: (val: string) => void;
  onApiKeyChange: (val: string) => void;
  onToggleClearKey?: () => void;
  onExtraConfigChange?: (key: string, val: string) => void;
  onFetchModels: () => void;
}

export const ProviderCardFields: React.FC<ProviderCardFieldsProps> = ({
  spec,
  baseUrl,
  protocol,
  modelId,
  apiKeyInput,
  clearKeyPending = false,
  extraConfig = {},
  hasApiKey,
  apiKeyMasked,
  fetchedModels,
  fetchingModels,
  onBaseUrlChange,
  onProtocolChange,
  onModelIdChange,
  onApiKeyChange,
  onToggleClearKey,
  onExtraConfigChange,
  onFetchModels,
}) => {
  const [showKey, setShowKey] = useState(false);

  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
        <div className="sm:col-span-7">
          <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">
            Base URL
          </label>
          <input
            type="url"
            value={baseUrl}
            onChange={(e) => onBaseUrlChange(e.target.value)}
            placeholder={spec.baseUrlPlaceholder}
            className="studio-input w-full rounded-lg px-3 py-1.5 font-mono text-xs"
          />
        </div>
        <div className="sm:col-span-5">
          <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">
            接入协议
          </label>
          <select
            value={protocol}
            onChange={(e) => onProtocolChange(e.target.value as ProviderProtocol)}
            className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
          >
            {PROTOCOL_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div>
        <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">
          Model ID
        </label>
        <div className="flex gap-2">
          <input
            type="text"
            value={modelId}
            onChange={(e) => onModelIdChange(e.target.value)}
            placeholder={spec.modelPlaceholder}
            className="studio-input min-w-0 flex-1 rounded-lg px-3 py-1.5 font-mono text-xs"
          />
          <button
            type="button"
            disabled={fetchingModels}
            onClick={onFetchModels}
            className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-60"
          >
            <DownloadCloud className={`h-3.5 w-3.5 text-[var(--accent)] ${fetchingModels ? 'animate-pulse' : ''}`} />
            <span>{fetchingModels ? '拉取中...' : '拉取模型列表'}</span>
          </button>
        </div>

        {fetchedModels.length > 0 && (
          <div className="mt-2">
            <select
              aria-label="选择远端拉取的模型"
              value={fetchedModels.includes(modelId) ? modelId : ''}
              onChange={(e) => {
                if (e.target.value) onModelIdChange(e.target.value);
              }}
              className="studio-input w-full rounded-lg px-2.5 py-1.5 font-mono text-xs"
            >
              <option value="">已拉取 {fetchedModels.length} 个可用模型，点击选择回填...</option>
              {fetchedModels.map((m) => (
                <option key={m} value={m}>
                  {m}
                </option>
              ))}
            </select>
          </div>
        )}
      </div>

      <div>
        <div className="mb-1 flex items-center justify-between text-[11px]">
          <label className="inline-flex items-center gap-1 font-medium text-[var(--text-secondary)]">
            <KeyRound className="h-3 w-3" />
            <span>API Key（AES-256-GCM 密文存储）</span>
          </label>
          {hasApiKey && (
            <div className="flex items-center gap-2">
              <span className="inline-flex items-center gap-1 font-mono text-[10px] text-[var(--status-ok)]">
                <Lock className="h-2.5 w-2.5" />
                {apiKeyMasked || 'sk-****'}
              </span>
              {onToggleClearKey && (
                <button
                  type="button"
                  onClick={onToggleClearKey}
                  className={`inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-medium ${
                    clearKeyPending
                      ? 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
                      : 'text-[var(--text-muted)] hover:text-[var(--status-err)]'
                  }`}
                >
                  <Trash2 className="h-2.5 w-2.5" />
                  <span>{clearKeyPending ? '保存时清除密钥（点此取消）' : '清除密钥'}</span>
                </button>
              )}
            </div>
          )}
        </div>
        <div className="relative">
          <input
            type={showKey ? 'text' : 'password'}
            autoComplete="new-password"
            value={apiKeyInput}
            onChange={(e) => onApiKeyChange(e.target.value)}
            placeholder={hasApiKey ? '已配置，留空保持原值' : '输入外部渠道 API Key（留空则使用本机 SRVOR）'}
            className="studio-input w-full rounded-lg py-1.5 pr-9 pl-3 font-mono text-xs"
          />
          <button
            type="button"
            onClick={() => setShowKey((prev) => !prev)}
            aria-label={showKey ? '隐藏 API Key' : '显示 API Key'}
            className="absolute top-1/2 right-2.5 -translate-y-1/2 text-[var(--text-muted)] hover:text-[var(--text-primary)]"
          >
            {showKey ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
          </button>
        </div>
        <p className="mt-1 text-[11px] text-[var(--text-muted)]">
          {clearKeyPending
            ? '已标记清空密钥，点击「独立保存」后将清除服务端密文并回退本机 SRVOR。'
            : hasApiKey
              ? '已配置，留空保持原值；仅在需要轮换新密钥时输入，后端永不返回明文。'
              : '密钥提交后将由服务端加密托管，后续仅展示脱敏掩码。'}
        </p>
      </div>

      {spec.card_type === 'super_agent' && onExtraConfigChange && (
        <div>
          <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">
            OpenClaw 网关地址（可选，供 AI 助手 OpenClaw 视图调用）
          </label>
          <input
            type="text"
            value={String(extraConfig.openclaw_url ?? '')}
            onChange={(e) => onExtraConfigChange('openclaw_url', e.target.value)}
            placeholder="https://openclaw.example.com/v1"
            className="studio-input w-full rounded-lg px-3 py-1.5 font-mono text-xs"
          />
        </div>
      )}

      {spec.card_type === 'volc_tts_v3' && onExtraConfigChange && (
        <div>
          <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">
            火山引擎 AppID（X-Api-App-Id，火山 V3 合成必传）
          </label>
          <input
            type="text"
            value={String(extraConfig.app_id ?? '')}
            onChange={(e) => onExtraConfigChange('app_id', e.target.value)}
            placeholder="输入火山开放平台语音合成 AppID"
            className="studio-input w-full rounded-lg px-3 py-1.5 font-mono text-xs"
          />
        </div>
      )}
    </div>
  );
};
