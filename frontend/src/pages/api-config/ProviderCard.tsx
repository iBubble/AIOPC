import React, { useEffect, useState } from 'react';
import { Activity, CheckCircle2, Save, Server, ShieldCheck, XCircle } from 'lucide-react';
import { api } from '@/lib/api';
import { ProviderCardFields } from './ProviderCardFields';
import {
  LOCAL_SRVOR_DEFAULTS,
  type ProviderCardConfig,
  type ProviderCardSpec,
  type ProviderProtocol,
  type ProviderTestResult,
} from './types';

interface ProviderCardProps {
  spec: ProviderCardSpec;
  initialConfig?: ProviderCardConfig;
  allowOverride?: boolean;
  onSaved: (updated: ProviderCardConfig) => void;
}

function parseModelList(res: unknown): string[] {
  if (Array.isArray(res)) {
    return res.map((m) => (typeof m === 'string' ? m : String((m as { id?: string })?.id ?? ''))).filter(Boolean);
  }
  if (res && typeof res === 'object') {
    const obj = res as { models?: unknown; items?: unknown; data?: unknown };
    const arr = obj.models ?? obj.items ?? obj.data;
    if (Array.isArray(arr)) {
      return arr
        .map((m) => (typeof m === 'string' ? m : String((m as { id?: string; name?: string })?.id ?? (m as { name?: string })?.name ?? '')))
        .filter(Boolean);
    }
  }
  return [];
}

export const ProviderCard: React.FC<ProviderCardProps> = ({
  spec,
  initialConfig,
  allowOverride = true,
  onSaved,
}) => {
  const localDefault = LOCAL_SRVOR_DEFAULTS[spec.card_type];
  const [enabled, setEnabled] = useState(initialConfig?.enabled ?? false);
  const [baseUrl, setBaseUrl] = useState(initialConfig?.base_url ?? '');
  const [protocol, setProtocol] = useState<string>(initialConfig?.protocol || spec.defaultProtocol);
  const [modelId, setModelId] = useState(initialConfig?.model_id ?? '');
  const [apiKeyInput, setApiKeyInput] = useState('');
  const [clearKeyPending, setClearKeyPending] = useState(false);
  const [extraConfig, setExtraConfig] = useState<Record<string, unknown>>(initialConfig?.extra_config ?? {});
  const [hasApiKey, setHasApiKey] = useState(Boolean(initialConfig?.has_api_key || initialConfig?.api_key_masked));
  const [apiKeyMasked, setApiKeyMasked] = useState(initialConfig?.api_key_masked ?? '');
  const [fetchedModels, setFetchedModels] = useState<string[]>([]);
  const [fetchingModels, setFetchingModels] = useState(false);
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testResult, setTestResult] = useState<ProviderTestResult | null>(null);
  const [saveFeedback, setSaveFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    if (!initialConfig) return;
    setEnabled(Boolean(initialConfig.enabled));
    setBaseUrl(initialConfig.base_url ?? '');
    setProtocol(initialConfig.protocol || spec.defaultProtocol);
    setModelId(initialConfig.model_id ?? '');
    setHasApiKey(Boolean(initialConfig.has_api_key || initialConfig.api_key_masked));
    setApiKeyMasked(initialConfig.api_key_masked ?? '');
    setExtraConfig(initialConfig.extra_config ?? {});
    setClearKeyPending(false);
  }, [initialConfig, spec.defaultProtocol]);

  const buildRequestPayload = () => {
    const payload: Record<string, unknown> = {
      card_type: spec.card_type,
      display_name: spec.title,
      base_url: baseUrl.trim(),
      model_id: modelId.trim(),
      protocol,
      enabled,
      extra_config: extraConfig,
    };
    const keyTrimmed = apiKeyInput.trim();
    if (keyTrimmed.length > 0) {
      payload.api_key = keyTrimmed;
    } else if (clearKeyPending) {
      payload.clear_api_key = true;
    }
    return payload;
  };

  const handleFetchModels = async () => {
    setFetchingModels(true);
    setSaveFeedback(null);
    try {
      const res = await api.post<unknown>(`/api/v1/providers/${spec.card_type}/models`, buildRequestPayload());
      const list = parseModelList(res);
      if (list.length > 0) {
        setFetchedModels(list);
        setSaveFeedback({ ok: true, text: `已成功拉取 ${list.length} 个远端模型。` });
      } else {
        setSaveFeedback({ ok: false, text: '远端接口未返回模型清单，可手动填写 Model ID。' });
      }
    } catch (err) {
      setSaveFeedback({ ok: false, text: err instanceof Error ? err.message : '拉取模型列表失败。' });
    } finally {
      setFetchingModels(false);
    }
  };

  const handleTest = async () => {
    setTesting(true);
    setTestResult(null);
    const start = performance.now();
    try {
      const res = await api.post<{
        online?: boolean;
        status_code?: number;
        latency_ms?: number;
        mode?: string;
        message?: string;
      }>(`/api/v1/providers/${spec.card_type}/test`, buildRequestPayload());
      const elapsed = Math.round(res?.latency_ms ?? performance.now() - start);
      const ok = res?.online === true;
      const statusHint =
        !ok && typeof res?.status_code === 'number' && res.status_code > 0
          ? ` (HTTP ${res.status_code})`
          : '';
      setTestResult({
        ok,
        status_code: res?.status_code,
        latency_ms: elapsed,
        mode: res?.mode,
        message: `${res?.message || (ok ? '连接探活成功' : '连接探活失败')}${statusHint}`,
      });
    } catch (err) {
      const elapsed = Math.round(performance.now() - start);
      setTestResult({
        ok: false,
        latency_ms: elapsed,
        message: err instanceof Error ? err.message : '连接探活失败',
      });
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async () => {
    setSaving(true);
    setSaveFeedback(null);
    try {
      const saved = await api.put<Partial<ProviderCardConfig>>(
        `/api/v1/providers/${spec.card_type}`,
        buildRequestPayload(),
      );
      const nextHasKey =
        typeof saved?.has_api_key === 'boolean'
          ? saved.has_api_key
          : clearKeyPending
            ? false
            : Boolean(hasApiKey || apiKeyInput.trim().length > 0);
      const nextMasked = nextHasKey
        ? saved?.api_key_masked ||
          (apiKeyInput.trim()
            ? `${apiKeyInput.trim().slice(0, 3)}****${apiKeyInput.trim().slice(-4)}`
            : apiKeyMasked)
        : '';
      const nextExtra = saved?.extra_config ?? extraConfig;
      setHasApiKey(nextHasKey);
      setApiKeyMasked(nextMasked);
      setApiKeyInput('');
      setClearKeyPending(false);
      setExtraConfig(nextExtra);
      onSaved({
        card_type: spec.card_type,
        display_name: spec.title,
        base_url: saved?.base_url ?? baseUrl.trim(),
        model_id: saved?.model_id ?? modelId.trim(),
        protocol: (saved?.protocol as ProviderProtocol) ?? protocol,
        has_api_key: nextHasKey,
        api_key_masked: nextMasked,
        enabled: saved?.enabled ?? enabled,
        extra_config: nextExtra,
      });
      setSaveFeedback({
        ok: true,
        text: clearKeyPending ? '已清除托管密钥并保存配置。' : '已独立加密保存配置。',
      });
    } catch (err) {
      setSaveFeedback({ ok: false, text: err instanceof Error ? err.message : '保存失败，请检查后端状态。' });
    } finally {
      setSaving(false);
    }
  };

  return (
    <article className="studio-card flex flex-col justify-between rounded-2xl p-5">
      <div className="space-y-4">
        <div className="flex items-start justify-between gap-3 border-b border-[var(--border-subtle)] pb-3.5">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-mono text-[10px] font-semibold tracking-wider text-[var(--accent)]">
                {spec.card_type}
              </span>
              {(hasApiKey || Boolean(baseUrl.trim())) && enabled ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-medium text-[var(--accent)]">
                  <ShieldCheck className="h-3 w-3" />
                  外部覆写 · {apiKeyMasked || '自定义地址'}
                </span>
              ) : (
                <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 text-[10px] font-medium text-[var(--status-ok)]">
                  <Server className="h-3 w-3" />
                  免密钥 · 本机 {localDefault.model} ({localDefault.port})
                </span>
              )}
            </div>
            <h3 className="mt-1.5 text-sm font-semibold text-[var(--text-primary)]">{spec.title}</h3>
            <p className="mt-1 text-xs leading-relaxed text-[var(--text-secondary)]">{spec.description}</p>
            {initialConfig?.local_fallback && (
              <p className="mt-1 font-mono text-[10px] text-[var(--text-muted)]">
                本机默认路由：{initialConfig.local_fallback}
              </p>
            )}
          </div>

          <button
            type="button"
            role="switch"
            aria-checked={enabled}
            aria-label={`启用 ${spec.title}`}
            onClick={() => setEnabled((prev) => !prev)}
            className={`relative mt-0.5 inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors ${
              enabled
                ? 'border-[var(--accent)] bg-[var(--accent)]'
                : 'border-[var(--border-strong)] bg-[var(--bg-input)]'
            }`}
          >
            <span
              className={`inline-block h-3.5 w-3.5 rounded-full bg-[var(--accent-fg)] transition-transform ${
                enabled ? 'translate-x-4' : 'translate-x-0.5'
              }`}
            />
          </button>
        </div>

        <ProviderCardFields
          spec={spec}
          baseUrl={baseUrl}
          protocol={protocol}
          modelId={modelId}
          apiKeyInput={apiKeyInput}
          clearKeyPending={clearKeyPending}
          extraConfig={extraConfig}
          hasApiKey={hasApiKey}
          apiKeyMasked={apiKeyMasked}
          fetchedModels={fetchedModels}
          fetchingModels={fetchingModels}
          onBaseUrlChange={setBaseUrl}
          onProtocolChange={(p) => setProtocol(p)}
          onModelIdChange={setModelId}
          onApiKeyChange={(val) => {
            setApiKeyInput(val);
            if (val.trim()) setClearKeyPending(false);
          }}
          onToggleClearKey={() => setClearKeyPending((prev) => !prev)}
          onExtraConfigChange={(key, val) =>
            setExtraConfig((prev) => ({ ...prev, [key]: val }))
          }
          onFetchModels={() => void handleFetchModels()}
        />
      </div>

      <div className="mt-4 space-y-2.5 border-t border-[var(--border-subtle)] pt-3.5">
        {testResult && (
          <div
            role="status"
            className={`flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-xs font-medium ${
              testResult.ok
                ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
            }`}
          >
            <span className="inline-flex min-w-0 items-center gap-1.5">
              {testResult.ok ? (
                <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
              ) : (
                <XCircle className="h-3.5 w-3.5 shrink-0" />
              )}
              <span className="break-all">{testResult.message}</span>
            </span>
            {typeof testResult.latency_ms === 'number' && (
              <span className="shrink-0 font-mono text-[11px] font-semibold">{testResult.latency_ms} ms</span>
            )}
          </div>
        )}

        {saveFeedback && (
          <div
            className={`rounded-lg px-3 py-1.5 text-xs ${
              saveFeedback.ok
                ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
            }`}
          >
            {saveFeedback.text}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-end gap-2">
          <button
            type="button"
            disabled={testing}
            onClick={() => void handleTest()}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-60"
          >
            <Activity className={`h-3.5 w-3.5 text-[var(--accent)] ${testing ? 'animate-pulse' : ''}`} />
            <span>{testing ? '探活测速中...' : '探活测速'}</span>
          </button>
          <button
            type="button"
            disabled={saving || !allowOverride}
            onClick={() => void handleSave()}
            title={!allowOverride ? '管理员已锁定工作空间外部渠道覆盖，默认走本机 SRVOR' : undefined}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60"
          >
            <Save className="h-3.5 w-3.5" />
            <span>{saving ? '保存中...' : allowOverride ? '独立保存' : '仅管理员可修改'}</span>
          </button>
        </div>
      </div>
    </article>
  );
};
