import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Plus, Search } from 'lucide-react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { FALLBACK_RULES, isGracefulFallbackError, unwrapItems } from './demoData';
import { NoticeBanner } from './NoticeBanner';
import { RuleFormModal } from './RuleFormModal';
import { RuleListItem } from './RuleListItem';
import type { KfReplyRule, NoticeState } from './types';

/** 02-7 基础话术：多优先级关键词规则 CRUD 与启停管理 */
export const RulesTab: React.FC = () => {
  const [rules, setRules] = useState<KfReplyRule[]>([]);
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [editingRule, setEditingRule] = useState<KfReplyRule | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [notice, setNotice] = useState<NoticeState | null>(null);

  const loadRules = useCallback(async () => {
    setLoading(true);
    try {
      setRules(unwrapItems<KfReplyRule>(await api.get<unknown>('/api/v1/kf/rules')));
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        setRules((prev) => (prev.length > 0 ? prev : FALLBACK_RULES));
        setNotice({ tone: 'info', text: '基础话术接口待联机，已加载示例优先级规则供配置演练。' });
      } else {
        setNotice({ tone: 'err', text: err instanceof Error ? err.message : '加载话术规则失败' });
      }
    } finally { setLoading(false); }
  }, []);

  useEffect(() => { void loadRules(); }, [loadRules]);
  useAuthRefresh(() => {
    setNotice(null);
    void loadRules();
  });

  const sortedRules = useMemo(() => {
    const q = search.trim().toLowerCase();
    return [...rules]
      .filter((r) => !q || r.reply_text.toLowerCase().includes(q) || r.keywords.some((k) => k.toLowerCase().includes(q)))
      .sort((a, b) => a.priority - b.priority);
  }, [rules, search]);

  const handleSave = async (payload: Omit<KfReplyRule, 'id' | 'updated_at'>) => {
    setSaving(true);
    try {
      if (editingRule) {
        const updated = await api.put<Partial<KfReplyRule>>(`/api/v1/kf/rules/${encodeURIComponent(editingRule.id)}`, payload);
        setRules((prev) => prev.map((r) => (r.id === editingRule.id ? { ...r, ...payload, ...updated } : r)));
        setNotice({ tone: 'ok', text: '关键词话术规则已更新' });
      } else {
        const created = await api.post<Partial<KfReplyRule>>('/api/v1/kf/rules', payload);
        setRules((prev) => [...prev, { id: created.id || `rule_${Date.now()}`, ...payload, ...created }]);
        setNotice({ tone: 'ok', text: '已新增关键词话术规则' });
      }
      setModalOpen(false); setEditingRule(null);
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        setRules((prev) => editingRule ? prev.map((r) => (r.id === editingRule.id ? { ...r, ...payload } : r)) : [...prev, { id: `rule_demo_${Date.now()}`, ...payload }]);
        setModalOpen(false); setEditingRule(null);
        setNotice({ tone: 'warn', text: '话术接口未联机，规则变更已暂存于当前页面状态。' });
      } else {
        setNotice({ tone: 'err', text: err instanceof Error ? err.message : '保存规则失败' });
      }
    } finally { setSaving(false); }
  };

  const handleToggle = async (rule: KfReplyRule) => {
    const next = { ...rule, enabled: !rule.enabled };
    setRules((prev) => prev.map((r) => (r.id === rule.id ? next : r)));
    try {
      await api.put(`/api/v1/kf/rules/${encodeURIComponent(rule.id)}`, next);
    } catch (err) {
      if (!isGracefulFallbackError(err)) {
        setRules((prev) => prev.map((r) => (r.id === rule.id ? rule : r)));
        setNotice({ tone: 'err', text: err instanceof Error ? err.message : '切换启用状态失败' });
      }
    }
  };

  const handleDelete = async (rule: KfReplyRule) => {
    if (deletingId === rule.id) return;
    setDeletingId(rule.id);
    try {
      await api.delete(`/api/v1/kf/rules/${encodeURIComponent(rule.id)}`);
      setRules((prev) => prev.filter((r) => r.id !== rule.id));
      setNotice({ tone: 'ok', text: `已删除优先级 P${rule.priority} 话术规则` });
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        setRules((prev) => prev.filter((r) => r.id !== rule.id));
        setNotice({ tone: 'warn', text: '接口暂未联机，已从本地预览列表移除该规则。' });
      } else {
        setNotice({ tone: 'err', text: err instanceof Error ? err.message : '删除规则失败' });
      }
    } finally {
      setDeletingId((cur) => (cur === rule.id ? null : cur));
    }
  };

  return (
    <div className="space-y-4">
      <NoticeBanner notice={notice} onClose={() => setNotice(null)} />
      <div className="studio-card overflow-hidden rounded-2xl">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] px-5 py-4">
          <div className="relative min-w-[220px] max-w-sm flex-1">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input type="text" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="检索关键词或回复文案..." className="studio-input w-full rounded-xl py-1.5 pl-8 pr-3 text-xs" />
          </div>
          <button type="button" onClick={() => { setEditingRule(null); setModalOpen(true); }} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
            <Plus className="h-3.5 w-3.5" /><span>新增关键词规则</span>
          </button>
        </div>

        {loading ? (
          <div className="p-8 text-center text-xs text-[var(--text-muted)]">正在加载基础话术规则...</div>
        ) : sortedRules.length === 0 ? (
          <div className="p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的关键词规则，点击右上角新增</div>
        ) : (
          <div className="divide-y divide-[var(--border-subtle)]">
            {sortedRules.map((rule) => (
              <RuleListItem
                key={rule.id}
                rule={rule}
                deleting={deletingId === rule.id}
                onToggle={(r) => void handleToggle(r)}
                onEdit={(r) => { setEditingRule(r); setModalOpen(true); }}
                onDelete={(r) => void handleDelete(r)}
              />
            ))}
          </div>
        )}
      </div>

      {modalOpen && (
        <RuleFormModal initial={editingRule} saving={saving} onCancel={() => { setModalOpen(false); setEditingRule(null); }} onSubmit={(payload) => void handleSave(payload)} />
      )}
    </div>
  );
};
