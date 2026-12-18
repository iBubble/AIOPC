import React, { useCallback, useEffect, useState } from 'react';
import { RefreshCw, Sliders } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import type { LlmPolicyConfig, SrvorNodeItem, SystemModelProviderItem } from '@/types/adminSettings';
import { hasAdminPermission } from '../adminNav';
import {
  createModelProvider,
  deleteModelProvider,
  fetchProviderRemoteModels,
  getModelPolicy,
  listModelProviders,
  testModelProvider,
  updateModelPolicy,
  updateModelProvider,
  type ModelProviderUpsertPayload,
} from '../api/modelsApi';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage } from '../shared/formatUtils';
import { ProviderFormModal } from './ProviderFormModal';
import { ProviderTablePanel } from './ProviderTablePanel';
import { RoutingPolicyCard } from './RoutingPolicyCard';
import { SrvorNodesPanel } from './SrvorNodesPanel';

/** 后台管理 · 大模型设置与全驱渠道池 */
export const AdminModelsPage: React.FC = () => {
  const { user, refreshBootstrap } = useAuth();
  const canManage = hasAdminPermission(user, 'admin:models:manage');

  const [policy, setPolicy] = useState<LlmPolicyConfig>({
    allow_user_override: true,
    default_route_mode: 'user_first',
    fallback_to_srvor: true,
  });
  const [srvorNodes, setSrvorNodes] = useState<SrvorNodeItem[]>([]);
  const [providers, setProviders] = useState<SystemModelProviderItem[]>([]);
  const [activeCardType, setActiveCardType] = useState<string>('all');
  const [loading, setLoading] = useState(true);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<SystemModelProviderItem | null>(null);

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      const [policyRes, provRes] = await Promise.all([getModelPolicy(), listModelProviders()]);
      setPolicy(policyRes.policy);
      setSrvorNodes(policyRes.srvor_nodes);
      setProviders(provRes.items);
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '加载大模型配置失败') });
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleSavePolicy = async (next: LlmPolicyConfig) => {
    try {
      const updated = await updateModelPolicy(next);
      setPolicy(updated);
      await refreshBootstrap();
      setFeedback({ type: 'ok', text: '路由策略已保存，已同步刷新前台 API 接入入口可见状态。' });
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '保存路由策略失败') });
      throw err;
    }
  };

  const handleSaveProvider = async (payload: ModelProviderUpsertPayload, editingId?: string) => {
    if (editingId) {
      await updateModelProvider(editingId, payload);
      setFeedback({ type: 'ok', text: `渠道「${payload.display_name}」已更新。` });
    } else {
      await createModelProvider(payload);
      setFeedback({ type: 'ok', text: `渠道「${payload.display_name}」已创建。` });
    }
    const provRes = await listModelProviders();
    setProviders(provRes.items);
  };

  const handleDeleteProvider = async (id: string) => {
    try {
      await deleteModelProvider(id);
      setProviders((prev) => prev.filter((item) => item.id !== id));
      setFeedback({ type: 'ok', text: '模型渠道已删除。' });
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '删除模型渠道失败') });
    }
  };

  const handleApplyModelId = async (item: SystemModelProviderItem, modelId: string) => {
    try {
      await updateModelProvider(item.id, {
        card_type: item.card_type,
        display_name: item.display_name,
        provider_vendor: item.provider_vendor,
        base_url: item.base_url,
        model_id: modelId,
        protocol: item.protocol,
        is_default: item.is_default,
        enabled: item.enabled,
        priority: item.priority,
      });
      setProviders((prev) => prev.map((p) => (p.id === item.id ? { ...p, model_id: modelId } : p)));
      setFeedback({ type: 'ok', text: `已将「${item.display_name}」的 Model ID 更新为 ${modelId}。` });
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '应用远端模型 ID 失败') });
    }
  };

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="ADMIN · MODEL ROUTING"
        title="大模型设置与全驱渠道池"
        subtitle="统筹管理平台级外部模型通道、用户私有覆盖总开关、故障回落 SRVOR 策略及本机算力节点健康状态。"
        badge={
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            <Sliders className="h-3 w-3" />10 类全模态通道
          </span>
        }
        actions={
          <button
            type="button"
            disabled={loading}
            onClick={() => void loadAll()}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            <span>刷新全部</span>
          </button>
        }
      />

      <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

      <RoutingPolicyCard policy={policy} canManage={canManage} onSave={handleSavePolicy} />

      <ProviderTablePanel
        providers={providers}
        activeCardType={activeCardType}
        canManage={canManage}
        onSelectCardType={setActiveCardType}
        onCreate={() => { setEditing(null); setModalOpen(true); }}
        onEdit={(item) => { setEditing(item); setModalOpen(true); }}
        onDelete={handleDeleteProvider}
        onTest={(id) => testModelProvider(id)}
        onFetchModels={async (id) => {
          try {
            const res = await fetchProviderRemoteModels(id);
            if (res.models.length === 0) {
              setFeedback({ type: 'warn', text: '远端接口未返回可选模型列表，请检查 Base URL 或手动编辑 Model ID。' });
            }
            return res.models;
          } catch (err) {
            setFeedback({ type: 'err', text: extractErrorMessage(err, '拉取远端模型列表失败') });
            return [];
          }
        }}
        onApplyModelId={handleApplyModelId}
      />

      <SrvorNodesPanel nodes={srvorNodes} loading={loading} onRefresh={() => void loadAll()} />

      <ProviderFormModal
        open={modalOpen}
        editing={editing}
        defaultCardType={activeCardType}
        onClose={() => setModalOpen(false)}
        onSubmit={handleSaveProvider}
      />
    </div>
  );
};

export default AdminModelsPage;
