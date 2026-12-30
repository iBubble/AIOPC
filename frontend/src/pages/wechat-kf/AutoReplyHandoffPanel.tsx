import React, { useEffect, useState } from 'react';
import { AlertTriangle, Plus, RotateCcw, Trash2 } from 'lucide-react';
import { api } from '@/lib/api';
import type { KfHandoffRuleItem } from './types';

export const DEFAULT_HANDOFF_RULES: KfHandoffRuleItem[] = [
  {
    id: 'ho_refund_contract',
    title: '退款、赔付与合同承诺',
    description: '涉及退款退货、违约赔付、发票与正式合同承诺时建议由人工客服确认',
    keywords: ['退款', '退货', '赔付', '赔偿', '合同', '发票', '违约'],
    action: 'suggest_handoff',
    enabled: true,
  },
  {
    id: 'ho_special_discount',
    title: '特殊价格和超权限折扣',
    description: '涉及超权限折扣、底价特批、代理返点或大额商务报价时建议转人工',
    keywords: ['折扣', '优惠价', '底价', '特批', '代理价', '返点'],
    action: 'suggest_handoff',
    enabled: true,
  },
  {
    id: 'ho_complaint_emotion',
    title: '持续负面情绪或投诉升级',
    description: '客户表达强烈不满、投诉维权或明确要求人工接待时建议或自动转接人工',
    keywords: ['投诉', '举报', '差评', '骗子', '欺诈', '消协', '转人工'],
    action: 'auto_handoff',
    enabled: true,
  },
  {
    id: 'ho_inventory_policy',
    title: '模型无法确认的库存、物流或政策',
    description: '涉及实时库存、加急物流或最新未公告政策时由工作人员核实',
    keywords: ['库存', '物流', '加急发货', '定制政策', '线下签约'],
    action: 'suggest_handoff',
    enabled: true,
  },
];

interface AutoReplyHandoffPanelProps {
  rules: KfHandoffRuleItem[];
  onChange: (next: KfHandoffRuleItem[]) => void;
  onResetDefault: () => void;
}

/** 自动回复右栏顶部：建议转人工的场景条件规则面板 */
export const AutoReplyHandoffPanel: React.FC<AutoReplyHandoffPanelProps> = ({
  rules,
  onChange,
  onResetDefault,
}) => {
  const [titleInput, setTitleInput] = useState('');
  const [kwInput, setKwInput] = useState('');
  const [actionType, setActionType] = useState<'suggest_handoff' | 'auto_handoff'>('suggest_handoff');

  useEffect(() => {
    api
      .get<{ items?: KfHandoffRuleItem[] }>('/api/v1/kf/handoff-rules')
      .then((res) => {
        if (Array.isArray(res?.items) && res.items.length > 0) onChange(res.items);
      })
      .catch(() => undefined);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleAdd = () => {
    const title = titleInput.trim();
    const keywords = kwInput.split(/[,，\s]+/).map((k) => k.trim()).filter(Boolean);
    if (!title || keywords.length === 0) return;
    onChange([
      ...rules,
      { id: `ho_${Date.now()}`, title, keywords, action: actionType, enabled: true },
    ]);
    setTitleInput('');
    setKwInput('');
  };

  return (
    <div className="studio-card space-y-3 rounded-2xl p-5">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <AlertTriangle className="h-4 w-4 text-[var(--status-warn)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">建议转人工的场景</h3>
        </div>
        <button
          type="button"
          onClick={onResetDefault}
          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[10px] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          <RotateCcw className="h-3 w-3" /><span>恢复默认</span>
        </button>
      </div>

      <div className="space-y-2">
        {rules.map((rule) => (
          <div key={rule.id} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5 text-xs">
            <div className="flex items-center justify-between gap-2">
              <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={rule.enabled}
                  onChange={() => onChange(rules.map((r) => (r.id === rule.id ? { ...r, enabled: !r.enabled } : r)))}
                  className="accent-[var(--accent)]"
                />
                <span className="truncate font-semibold text-[var(--text-primary)]">{rule.title}</span>
              </label>
              <div className="flex shrink-0 items-center gap-1.5">
                <span className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${rule.action === 'auto_handoff' ? 'bg-[var(--status-err-soft)] text-[var(--status-err)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                  {rule.action === 'auto_handoff' ? '自动转接' : '建议转人工'}
                </span>
                {rules.length > 1 && (
                  <button type="button" onClick={() => onChange(rules.filter((r) => r.id !== rule.id))} aria-label={`删除 ${rule.title}`} className="text-[var(--text-muted)] hover:text-[var(--status-err)]">
                    <Trash2 className="h-3 w-3" />
                  </button>
                )}
              </div>
            </div>
            <div className="mt-1.5 flex flex-wrap gap-1">
              {rule.keywords.map((kw) => (
                <span key={kw} className="rounded bg-[var(--bg-surface)] px-1.5 py-0.5 text-[10px] text-[var(--text-secondary)]">
                  {kw}
                </span>
              ))}
            </div>
          </div>
        ))}
      </div>

      <div className="space-y-2 border-t border-[var(--border-subtle)] pt-2.5">
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
          <input type="text" value={titleInput} onChange={(e) => setTitleInput(e.target.value)} placeholder="场景名称（如：大客户询价）" className="studio-input rounded-lg px-2.5 py-1.5 text-xs sm:col-span-2" />
          <select value={actionType} onChange={(e) => setActionType(e.target.value as 'suggest_handoff' | 'auto_handoff')} className="studio-input rounded-lg px-2 py-1.5 text-xs">
            <option value="suggest_handoff">建议转人工</option>
            <option value="auto_handoff">自动转接</option>
          </select>
        </div>
        <div className="flex gap-2">
          <input type="text" value={kwInput} onChange={(e) => setKwInput(e.target.value)} onKeyDown={(e) => e.key === 'Enter' && (e.preventDefault(), handleAdd())} placeholder="触发关键词（空格或逗号分隔）" className="studio-input flex-1 rounded-lg px-2.5 py-1.5 text-xs" />
          <button type="button" onClick={handleAdd} disabled={!titleInput.trim() || !kwInput.trim()} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs text-[var(--text-primary)] disabled:opacity-50">
            <Plus className="h-3 w-3" />添加
          </button>
        </div>
      </div>
    </div>
  );
};
