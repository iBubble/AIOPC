import React, { useCallback, useEffect, useState } from 'react';
import { BookOpen, CheckCircle2, Clapperboard, Film, RefreshCw, Search, ShieldCheck, Sparkles } from 'lucide-react';
import { api } from '@/lib/api';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage } from '../shared/formatUtils';

interface AdProfileItem { id: string; title: string; summary?: string; beatStrategy?: string; shotLanguage?: string; cameraLanguage?: string; soundEdit?: string; claimPolicy?: string; }
interface ProdTemplateItem { id: string; title: string; purpose?: string; summary?: string; directingStrategy?: string; qualityChecks?: string[]; }
interface DirectorWorkItem { id: string; title: string; summary?: string; category?: string; }
interface AuditItem { id: string; summary: string; operator_username: string; }

type PrincipleItem = string | { id?: string; title?: string; detail?: string; summary?: string; text?: string };

interface Props { canManage?: boolean; onFeedback: (fb: FeedbackState | null) => void; }

/** 后台资产治理 Tab：9 套导演与广告创意策略 + 9 套生产母版 + 5 条导演原则 + 作品检索与审计 */
export const DirectorStrategiesTab: React.FC<Props> = ({ canManage = false, onFeedback }) => {
  const [sub, setSub] = useState<'strategies' | 'templates' | 'works' | 'principles'>('strategies');
  const [adProfiles, setAdProfiles] = useState<AdProfileItem[]>([]);
  const [templates, setTemplates] = useState<ProdTemplateItem[]>([]);
  const [works, setWorks] = useState<DirectorWorkItem[]>([]);
  const [principles, setPrinciples] = useState<PrincipleItem[]>([]);
  const [audits, setAudits] = useState<AuditItem[]>([]);
  const [keyword, setKeyword] = useState('');
  const [loading, setLoading] = useState(false);
  const [auditingId, setAuditingId] = useState<string | null>(null);

  const loadCatalog = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<Record<string, unknown>>('/api/v1/admin/assets/director-strategies', {
        query: keyword.trim() ? { q: keyword.trim() } : undefined,
      }).catch(() => api.get<Record<string, unknown>>('/api/v1/director/templates'));
      setAdProfiles(Array.isArray(res?.ad_profiles) ? (res.ad_profiles as AdProfileItem[]) : []);
      setTemplates(Array.isArray(res?.templates) ? (res.templates as ProdTemplateItem[]) : []);
      setWorks(Array.isArray(res?.works) ? (res.works as DirectorWorkItem[]) : []);
      setPrinciples(Array.isArray(res?.principles) ? (res.principles as PrincipleItem[]) : []);
      setAudits(Array.isArray(res?.audit_logs) ? (res.audit_logs as AuditItem[]) : []);
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载导演策略与生产母版失败') });
    } finally { setLoading(false); }
  }, [keyword, onFeedback]);

  useEffect(() => { void loadCatalog(); }, [loadCatalog]);

  const auditStrategy = async (id: string, title: string) => {
    setAuditingId(id);
    try {
      await api.post(`/api/v1/admin/assets/director-strategies/${encodeURIComponent(id)}/audit`, { status: 'verified', note: '后台核验确认' });
      onFeedback({ type: 'ok', text: `已登记导演资产「${title}」的合规审计记录。` });
      void loadCatalog();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '记录导演策略审计失败') });
    } finally { setAuditingId(null); }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap gap-2">
          {([['strategies', `创意策略 (${adProfiles.length})`, Sparkles], ['templates', `生产母版 (${templates.length})`, Clapperboard], ['works', `示范作品 (${works.length})`, Film], ['principles', `导演原则 (${principles.length})`, BookOpen]] as const).map(([k, lbl, Icon]) => (
            <button key={k} type="button" onClick={() => setSub(k)} className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-medium ${sub === k ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
              <Icon className="h-3.5 w-3.5" /><span>{lbl}</span>
            </button>
          ))}
        </div>
        <div className="flex items-center gap-2">
          <div className="relative"><Search className="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" /><input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="检索策略或母版..." className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs" /></div>
          <button type="button" onClick={() => void loadCatalog()} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--text-secondary)]"><RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /><span>刷新</span></button>
        </div>
      </div>

      {audits.length > 0 && (
        <div className="studio-card rounded-2xl p-3.5 text-xs">
          <div className="mb-1 flex items-center gap-1.5 font-semibold text-[var(--text-primary)]"><ShieldCheck className="h-3.5 w-3.5 text-[var(--status-ok)]" /><span>最近导演策略审计台账 ({audits.length})</span></div>
          <div className="grid grid-cols-1 gap-1 sm:grid-cols-2">{audits.slice(0, 4).map((a) => <div key={a.id} className="truncate text-[11px] text-[var(--text-secondary)]">{a.summary} · {a.operator_username}</div>)}</div>
        </div>
      )}

      {loading ? <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载导演策略目录...</div> : sub === 'strategies' ? (
        <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-2">
          {adProfiles.map((p) => (
            <article key={p.id} className="studio-card space-y-2.5 rounded-2xl p-4">
              <div className="flex items-center justify-between gap-2"><h3 className="text-sm font-semibold text-[var(--text-primary)]">{p.title}</h3><span className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--accent)]">{p.id}</span></div>
              {p.summary && <p className="text-xs leading-relaxed text-[var(--text-secondary)]">{p.summary}</p>}
              <div className="grid grid-cols-1 gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-[11px] text-[var(--text-secondary)]">
                {p.beatStrategy && <div><strong className="text-[var(--text-primary)]">节奏：</strong>{p.beatStrategy}</div>}
                {p.shotLanguage && <div><strong className="text-[var(--text-primary)]">景别：</strong>{p.shotLanguage}</div>}
                {p.cameraLanguage && <div><strong className="text-[var(--text-primary)]">运镜：</strong>{p.cameraLanguage}</div>}
                {p.claimPolicy && <div className="flex items-start gap-1 text-[var(--status-ok)]"><ShieldCheck className="mt-0.5 h-3.5 w-3.5 shrink-0" /><span>{p.claimPolicy}</span></div>}
              </div>
              {canManage && <button type="button" disabled={auditingId === p.id} onClick={() => void auditStrategy(p.id, p.title)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"><CheckCircle2 className="h-3 w-3 text-[var(--status-ok)]" /><span>{auditingId === p.id ? '登记中' : '审计确认'}</span></button>}
            </article>
          ))}
        </div>
      ) : sub === 'templates' ? (
        <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-2">
          {templates.map((t) => (
            <article key={t.id} className="studio-card space-y-2 rounded-2xl p-4">
              <div className="flex items-center justify-between gap-2"><h3 className="text-sm font-semibold text-[var(--text-primary)]">{t.title}</h3><span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">{t.id}</span></div>
              <p className="text-xs text-[var(--text-secondary)]">{t.purpose || t.summary}</p>
              {t.directingStrategy && <p className="rounded-xl bg-[var(--bg-elevated)] p-2.5 text-[11px] text-[var(--text-secondary)]">{t.directingStrategy}</p>}
              {Array.isArray(t.qualityChecks) && t.qualityChecks.slice(0, 3).map((q, i) => <div key={i} className="flex items-center gap-1.5 text-[11px] text-[var(--status-ok)]"><CheckCircle2 className="h-3 w-3 shrink-0" /><span>{q}</span></div>)}
              {canManage && <button type="button" disabled={auditingId === t.id} onClick={() => void auditStrategy(t.id, t.title)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"><CheckCircle2 className="h-3 w-3 text-[var(--status-ok)]" /><span>{auditingId === t.id ? '登记中' : '审计确认'}</span></button>}
            </article>
          ))}
        </div>
      ) : sub === 'works' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {works.map((w) => (
            <article key={w.id} className="studio-card space-y-1.5 rounded-2xl p-4">
              <div className="flex items-center justify-between"><span className="text-xs font-semibold text-[var(--text-primary)]">{w.title}</span><span className="font-mono text-[10px] text-[var(--text-muted)]">{w.id}</span></div>
              {w.summary && <p className="text-xs text-[var(--text-secondary)]">{w.summary}</p>}
            </article>
          ))}
        </div>
      ) : (
        <div className="space-y-2.5">
          {principles.map((pr, idx) => {
            const isText = typeof pr === 'string';
            const heading = !isText && pr.title ? `原则 #${idx + 1} · ${pr.title}` : `原则 #${idx + 1}`;
            const body = isText ? pr : (pr.detail || pr.summary || pr.text || pr.title || '');
            return (
              <div key={(!isText && pr.id) || idx} className="studio-card space-y-1 rounded-2xl p-4">
                <div className="text-xs font-semibold text-[var(--accent)]">{heading}</div>
                <p className="text-xs leading-relaxed text-[var(--text-primary)]">{body}</p>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
