import React, { useEffect, useState } from 'react';
import { Loader2, Save } from 'lucide-react';
import type { SystemModelProviderItem } from '@/types/adminSettings';
import { fetchProviderRemoteModels, type ModelProviderUpsertPayload } from '../api/modelsApi';
import { AdminModal } from '../shared/AdminModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage } from '../shared/formatUtils';
import { getCardTypeSpec } from './constants';
import { ProviderFormFields, type ProviderFormState } from './ProviderFormFields';

interface ProviderFormModalProps {
  open: boolean;
  editing: SystemModelProviderItem | null;
  defaultCardType: string;
  onClose: () => void;
  onSubmit: (payload: ModelProviderUpsertPayload, editingId?: string) => Promise<void>;
}

function toInitialForm(editing: SystemModelProviderItem | null, defaultCardType: string): ProviderFormState {
  const ct = editing?.card_type || (defaultCardType !== 'all' ? defaultCardType : 'super_agent');
  const spec = getCardTypeSpec(ct);
  const extra = (editing?.extra_config ?? {}) as Record<string, unknown>;
  return {
    card_type: ct,
    display_name: editing?.display_name || spec?.label || '',
    provider_vendor: editing?.provider_vendor || 'openai_compatible',
    base_url: editing?.base_url || '',
    model_id: editing?.model_id || '',
    protocol: editing?.protocol || spec?.defaultProtocol || 'chat_completions',
    api_key: '',
    clear_api_key: false,
    is_default: editing?.is_default ?? true,
    enabled: editing?.enabled ?? true,
    priority: editing?.priority ?? 100,
    app_id: String(extra.app_id ?? ''),
    openclaw_url: String(extra.openclaw_url ?? ''),
  };
}

/** 新建与编辑全局大模型渠道弹窗 */
export const ProviderFormModal: React.FC<ProviderFormModalProps> = ({
  open,
  editing,
  defaultCardType,
  onClose,
  onSubmit,
}) => {
  const [form, setForm] = useState<ProviderFormState>(() => toInitialForm(editing, defaultCardType));
  const [saving, setSaving] = useState(false);
  const [fetchingModels, setFetchingModels] = useState(false);
  const [fetchedModels, setFetchedModels] = useState<string[]>([]);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!open) return;
    setForm(toInitialForm(editing, defaultCardType));
    setFetchedModels([]);
    setFeedback(null);
  }, [open, editing, defaultCardType]);

  const handleFetchModels = async () => {
    if (!editing?.id || fetchingModels) return;
    setFetchingModels(true);
    setFeedback(null);
    try {
      const res = await fetchProviderRemoteModels(editing.id, {
        base_url: form.base_url.trim() || undefined,
        api_key: form.api_key.trim() || undefined,
      });
      setFetchedModels(res.models);
      setFeedback(
        res.models.length > 0
          ? { type: 'ok', text: `成功拉取 ${res.models.length} 个远端模型，请在下方下拉选择回填。` }
          : { type: 'warn', text: '远端接口未返回模型列表，请手动填写 Model ID。' },
      );
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '拉取远端模型失败') });
    } finally {
      setFetchingModels(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (saving) return;
    setSaving(true);
    setFeedback(null);
    try {
      const extra: Record<string, unknown> = { ...(editing?.extra_config ?? {}) };
      if (form.app_id.trim()) extra.app_id = form.app_id.trim();
      else delete extra.app_id;
      if (form.openclaw_url.trim()) extra.openclaw_url = form.openclaw_url.trim();
      else delete extra.openclaw_url;

      const payload: ModelProviderUpsertPayload = {
        card_type: form.card_type,
        display_name: form.display_name.trim(),
        provider_vendor: form.provider_vendor,
        base_url: form.base_url.trim(),
        model_id: form.model_id.trim(),
        protocol: form.protocol,
        is_default: form.is_default,
        enabled: form.enabled,
        priority: form.priority,
        extra_config: extra,
      };
      if (form.api_key.trim()) payload.api_key = form.api_key.trim();
      else if (form.clear_api_key) payload.clear_api_key = true;

      await onSubmit(payload, editing?.id);
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '保存模型渠道失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal
      open={open}
      onClose={onClose}
      title={editing ? `编辑模型渠道 · ${editing.display_name}` : '新建全局模型渠道'}
      subtitle="API Key 由服务端使用 AES-256-GCM 加密入库，编辑留空不会覆盖原密钥"
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

        <ProviderFormFields
          form={form}
          isEditing={Boolean(editing)}
          hasApiKey={Boolean(editing?.has_api_key || editing?.api_key_masked)}
          apiKeyMasked={editing?.api_key_masked ?? ''}
          fetchedModels={fetchedModels}
          fetchingModels={fetchingModels}
          onChange={(patch) => setForm((prev) => ({ ...prev, ...patch }))}
          onFetchModels={editing ? () => void handleFetchModels() : undefined}
        />

        <div className="grid grid-cols-1 gap-2.5 border-t border-[var(--border-subtle)] pt-3 sm:grid-cols-2">
          <label className="flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs">
            <input
              type="checkbox"
              checked={form.is_default}
              onChange={(e) => setForm((prev) => ({ ...prev, is_default: e.target.checked }))}
              className="accent-[var(--accent)]"
            />
            <span className="font-medium text-[var(--text-primary)]">设为该卡片类型默认通道</span>
          </label>
          <label className="flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs">
            <input
              type="checkbox"
              checked={form.enabled}
              onChange={(e) => setForm((prev) => ({ ...prev, enabled: e.target.checked }))}
              className="accent-[var(--accent)]"
            />
            <span className="font-medium text-[var(--text-primary)]">启用当前渠道参与调度</span>
          </label>
        </div>

        <div className="flex justify-end gap-2 pt-1">
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            取消
          </button>
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : editing ? '保存修改' : '确认创建'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
