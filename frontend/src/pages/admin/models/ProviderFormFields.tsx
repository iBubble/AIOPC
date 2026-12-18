import React, { useState } from 'react';
import { DownloadCloud, Eye, EyeOff, KeyRound, Lock } from 'lucide-react';
import { ADMIN_CARD_TYPES, PROTOCOL_OPTIONS, VENDOR_OPTIONS, getCardTypeSpec } from './constants';

export interface ProviderFormState {
  card_type: string;
  display_name: string;
  provider_vendor: string;
  base_url: string;
  model_id: string;
  protocol: string;
  api_key: string;
  clear_api_key: boolean;
  is_default: boolean;
  enabled: boolean;
  priority: number;
  app_id: string;
  openclaw_url: string;
}

interface ProviderFormFieldsProps {
  form: ProviderFormState;
  isEditing: boolean;
  hasApiKey: boolean;
  apiKeyMasked: string;
  fetchedModels: string[];
  fetchingModels: boolean;
  onChange: (patch: Partial<ProviderFormState>) => void;
  onFetchModels?: () => void;
}

/** 全局模型渠道新增/编辑弹窗表单字段 */
export const ProviderFormFields: React.FC<ProviderFormFieldsProps> = ({
  form,
  isEditing,
  hasApiKey,
  apiKeyMasked,
  fetchedModels,
  fetchingModels,
  onChange,
  onFetchModels,
}) => {
  const [showKey, setShowKey] = useState(false);
  const spec = getCardTypeSpec(form.card_type);

  return (
    <div className="space-y-3.5 text-xs">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">渠道卡片类型 *</span>
          <select
            disabled={isEditing}
            value={form.card_type}
            onChange={(e) => {
              const nextSpec = getCardTypeSpec(e.target.value);
              onChange({
                card_type: e.target.value,
                protocol: nextSpec?.defaultProtocol ?? form.protocol,
                display_name: form.display_name || nextSpec?.label || '',
              });
            }}
            className="studio-input w-full rounded-lg px-2.5 py-2 disabled:opacity-60"
          >
            {ADMIN_CARD_TYPES.map((ct) => (
              <option key={ct.card_type} value={ct.card_type}>
                {ct.label} ({ct.card_type})
              </option>
            ))}
          </select>
        </label>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">渠道显示名称 *</span>
          <input
            required
            value={form.display_name}
            onChange={(e) => onChange({ display_name: e.target.value })}
            placeholder={spec?.label || '例如：主力 OpenAI 通道'}
            className="studio-input w-full rounded-lg px-3 py-2"
          />
        </label>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">供应商标识</span>
          <select
            value={form.provider_vendor}
            onChange={(e) => onChange({ provider_vendor: e.target.value })}
            className="studio-input w-full rounded-lg px-2.5 py-2"
          >
            {VENDOR_OPTIONS.map((v) => (
              <option key={v.value} value={v.value}>{v.label}</option>
            ))}
          </select>
        </label>
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">接入协议</span>
          <select
            value={form.protocol}
            onChange={(e) => onChange({ protocol: e.target.value })}
            className="studio-input w-full rounded-lg px-2.5 py-2"
          >
            {PROTOCOL_OPTIONS.map((p) => (
              <option key={p.value} value={p.value}>{p.label}</option>
            ))}
          </select>
        </label>
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">调度优先级（越小越优先）</span>
          <input
            type="number"
            min={1}
            max={9999}
            value={form.priority}
            onChange={(e) => onChange({ priority: Number(e.target.value) || 100 })}
            className="studio-input w-full rounded-lg px-3 py-2 font-mono"
          />
        </label>
      </div>

      <label className="block space-y-1">
        <span className="font-medium text-[var(--text-secondary)]">接口 Base URL</span>
        <input
          type="url"
          value={form.base_url}
          onChange={(e) => onChange({ base_url: e.target.value })}
          placeholder={spec?.baseUrlPlaceholder || 'https://api.openai.com/v1'}
          className="studio-input w-full rounded-lg px-3 py-2 font-mono"
        />
      </label>

      <div className="space-y-1.5">
        <span className="block font-medium text-[var(--text-secondary)]">模型标识（Model ID）</span>
        <div className="flex gap-2">
          <input
            value={form.model_id}
            onChange={(e) => onChange({ model_id: e.target.value })}
            placeholder={spec?.modelPlaceholder || '输入或拉取远端模型 ID'}
            className="studio-input min-w-0 flex-1 rounded-lg px-3 py-2 font-mono"
          />
          {isEditing && onFetchModels && (
            <button
              type="button"
              disabled={fetchingModels}
              onClick={onFetchModels}
              className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50"
            >
              <DownloadCloud className={`h-3.5 w-3.5 text-[var(--accent)] ${fetchingModels ? 'animate-pulse' : ''}`} />
              <span>{fetchingModels ? '拉取中...' : '拉取远端模型'}</span>
            </button>
          )}
        </div>
        {fetchedModels.length > 0 && (
          <select
            value={fetchedModels.includes(form.model_id) ? form.model_id : ''}
            onChange={(e) => { if (e.target.value) onChange({ model_id: e.target.value }); }}
            className="studio-input w-full rounded-lg px-2.5 py-1.5 font-mono"
          >
            <option value="">已拉取 {fetchedModels.length} 个模型，点击回填 Model ID...</option>
            {fetchedModels.map((m) => <option key={m} value={m}>{m}</option>)}
          </select>
        )}
      </div>

      <div className="space-y-1.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="inline-flex items-center gap-1 font-medium text-[var(--text-secondary)]">
            <KeyRound className="h-3.5 w-3.5" /> API Key（AES-256-GCM 加密托管）
          </span>
          {hasApiKey && (
            <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--status-ok)]">
              <Lock className="h-2.5 w-2.5" /> 当前掩码：{apiKeyMasked || 'sk-****'}
            </span>
          )}
        </div>
        <div className="relative">
          <input
            type={showKey ? 'text' : 'password'}
            autoComplete="new-password"
            value={form.api_key}
            onChange={(e) => onChange({ api_key: e.target.value, clear_api_key: false })}
            placeholder={hasApiKey ? '留空不修改原密钥，输入新密钥则覆盖更新' : '请输入外部服务 API Key'}
            className="studio-input w-full rounded-lg py-2 pr-9 pl-3 font-mono"
          />
          <button
            type="button"
            onClick={() => setShowKey((s) => !s)}
            aria-label={showKey ? '隐藏密钥' : '显示密钥'}
            className="absolute top-1/2 right-2.5 -translate-y-1/2 text-[var(--text-muted)]"
          >
            {showKey ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
          </button>
        </div>
        {hasApiKey && (
          <label className="inline-flex items-center gap-2 text-[11px] text-[var(--status-err)]">
            <input
              type="checkbox"
              checked={form.clear_api_key}
              onChange={(e) => onChange({ clear_api_key: e.target.checked, api_key: e.target.checked ? '' : form.api_key })}
              className="accent-[var(--status-err)]"
            />
            <span>清空原密钥（保存后将移除服务端已托管密文）</span>
          </label>
        )}
      </div>

      {form.card_type === 'volc_tts_v3' && (
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">火山引擎 AppID（extra_config.app_id）</span>
          <input
            value={form.app_id}
            onChange={(e) => onChange({ app_id: e.target.value })}
            placeholder="输入 X-Api-App-Id"
            className="studio-input w-full rounded-lg px-3 py-2 font-mono"
          />
        </label>
      )}

      {form.card_type === 'super_agent' && (
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">OpenClaw 网关地址（可选）</span>
          <input
            value={form.openclaw_url}
            onChange={(e) => onChange({ openclaw_url: e.target.value })}
            placeholder="https://openclaw.example.com/v1"
            className="studio-input w-full rounded-lg px-3 py-2 font-mono"
          />
        </label>
      )}
    </div>
  );
};
