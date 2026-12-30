import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { CheckCircle2, Film, Layers, RefreshCw, Search, ShieldCheck, Sparkles } from 'lucide-react';
import { api } from '@/lib/api';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage } from '../shared/formatUtils';

interface ClipTemplateOverviewItem {
  id: string;
  name: string;
  category?: string;
  template_group?: string;
  is_official?: boolean;
  renderer?: string;
  pack?: string;
  scene?: string;
  cover_url?: string;
  preview_vertical_url?: string;
  preview_horizontal_url?: string;
  description?: string;
}

interface TalkingAuditEntry { id: string; resource_id: string; summary: string; operator_username: string; created_at: string; }

interface Props { canManage?: boolean; onFeedback: (fb: FeedbackState | null) => void; }

/** 后台展示与审计：19+ 全量官方口播模板体系（对接 /admin/assets/talking-overview） */
export const OfficialTalkingOverviewPanel: React.FC<Props> = ({ canManage = false, onFeedback }) => {
  const [items, setItems] = useState<ClipTemplateOverviewItem[]>([]);
  const [audits, setAudits] = useState<TalkingAuditEntry[]>([]);
  const [officialCount, setOfficialCount] = useState(19);
  const [loading, setLoading] = useState(false);
  const [auditingId, setAuditingId] = useState<string | null>(null);
  const [keyword, setKeyword] = useState('');
  const [groupFilter, setGroupFilter] = useState<'all' | 'official' | 'custom'>('all');

  const loadTemplates = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<Record<string, unknown>>('/api/v1/admin/assets/talking-overview', {
        query: keyword.trim() ? { q: keyword.trim() } : undefined,
      }).catch(() => api.get<Record<string, unknown>>('/api/v1/clips/templates'));
      const list = Array.isArray(res?.items) ? (res.items as ClipTemplateOverviewItem[]) : [];
      setItems(list);
      setAudits(Array.isArray(res?.audit_logs) ? (res.audit_logs as TalkingAuditEntry[]) : []);
      if (typeof res?.official_count === 'number') setOfficialCount(res.official_count);
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载 19+ 口播模板目录失败') });
    } finally { setLoading(false); }
  }, [keyword, onFeedback]);

  useEffect(() => { void loadTemplates(); }, [loadTemplates]);

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return items.filter((t) => {
      const isOff = Boolean(t.is_official || t.template_group === 'official');
      if (groupFilter === 'official' && !isOff) return false;
      if (groupFilter === 'custom' && isOff) return false;
      return !q || `${t.name} ${t.id} ${t.renderer || ''} ${t.pack || ''} ${t.scene || ''}`.toLowerCase().includes(q);
    });
  }, [items, keyword, groupFilter]);

  const markAudited = async (tpl: ClipTemplateOverviewItem) => {
    setAuditingId(tpl.id);
    try {
      await api.post(`/api/v1/admin/assets/talking-overview/${encodeURIComponent(tpl.id)}/audit`, { status: 'verified', note: '后台核验可用' });
      onFeedback({ type: 'ok', text: `已记录口播模板「${tpl.name}」的核验审计记录。` });
      void loadTemplates();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '提交审计记录失败') });
    } finally { setAuditingId(null); }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center gap-2">
          {([['all', `全部 (${items.length})`], ['official', `原版官方 (${officialCount})`], ['custom', `扩展定制 (${Math.max(0, items.length - officialCount)})`]] as const).map(([k, lbl]) => (
            <button key={k} type="button" onClick={() => setGroupFilter(k)} className={`rounded-lg border px-2.5 py-1.5 text-xs font-medium ${groupFilter === k ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{lbl}</button>
          ))}
        </div>
        <div className="flex items-center gap-2">
          <div className="relative"><Search className="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" /><input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="检索模板、renderer 或 pack..." className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs" /></div>
          <button type="button" onClick={() => void loadTemplates()} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2 text-[var(--text-secondary)]"><RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /></button>
        </div>
      </div>

      {audits.length > 0 && (
        <div className="studio-card rounded-2xl p-3.5 text-xs">
          <div className="mb-1.5 flex items-center gap-1.5 font-semibold text-[var(--text-primary)]"><ShieldCheck className="h-3.5 w-3.5 text-[var(--status-ok)]" /><span>最近口播模板审计台账 ({audits.length})</span></div>
          <div className="grid grid-cols-1 gap-1 sm:grid-cols-2">
            {audits.slice(0, 4).map((a) => <div key={a.id} className="truncate text-[11px] text-[var(--text-secondary)]">{a.summary} · {a.operator_username}</div>)}
          </div>
        </div>
      )}

      {loading ? <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载 19+ 口播模板体系...</div> : (
        <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2 xl:grid-cols-3">
          {filtered.map((tpl) => {
            const isOff = Boolean(tpl.is_official || tpl.template_group === 'official');
            return (
              <article key={tpl.id} className="studio-card flex flex-col justify-between overflow-hidden rounded-2xl p-4 space-y-2.5">
                <div className="space-y-2">
                  {tpl.cover_url && <div className="aspect-video overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]"><img src={tpl.cover_url} alt={tpl.name} loading="lazy" className="h-full w-full object-cover" /></div>}
                  <div className="flex flex-wrap items-center justify-between gap-1.5">
                    <span className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10px] font-semibold ${isOff ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{isOff ? <Sparkles className="h-3 w-3" /> : <Layers className="h-3 w-3" />}{isOff ? '官方 19 套' : '扩展模板'}</span>
                    <span className="font-mono text-[10px] text-[var(--text-muted)]">{tpl.renderer || tpl.category || 'template'}</span>
                  </div>
                  <h4 className="truncate text-sm font-semibold text-[var(--text-primary)]">{tpl.name}</h4>
                  <p className="line-clamp-2 text-xs text-[var(--text-secondary)]">{tpl.description || `${tpl.pack || ''} ${tpl.scene || ''}`}</p>
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2 text-[11px]">
                  <div className="flex items-center gap-2"><Film className="h-3.5 w-3.5 text-[var(--accent)]" />{tpl.preview_vertical_url && <a href={tpl.preview_vertical_url} target="_blank" rel="noreferrer" className="text-[var(--accent)] hover:underline">竖屏</a>}{tpl.preview_horizontal_url && <a href={tpl.preview_horizontal_url} target="_blank" rel="noreferrer" className="text-[var(--accent)] hover:underline">横屏</a>}</div>
                  {canManage && <button type="button" disabled={auditingId === tpl.id} onClick={() => void markAudited(tpl)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[10px] font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"><CheckCircle2 className="h-3 w-3 text-[var(--status-ok)]" /><span>{auditingId === tpl.id ? '记录中' : '核验登记'}</span></button>}
                </div>
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
};
