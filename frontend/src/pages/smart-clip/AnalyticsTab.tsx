import React, { useEffect, useMemo, useState } from 'react';
import { BarChart3, ExternalLink, Plus, Trash2 } from 'lucide-react';
import { api } from '@/lib/api';
import { PLATFORMS } from './constants';
import type { ClipProject, PublishAnalytic } from './types';

interface AnalyticsTabProps {
  projects: ClipProject[];
  prefillProjectId?: string | null;
  onJumpProject: (projectId: string) => void;
}

const PLATFORM_MAP: Record<string, string> = Object.fromEntries(PLATFORMS.map((p) => [p.id, p.label]));

export const AnalyticsTab: React.FC<AnalyticsTabProps> = ({ projects, prefillProjectId, onJumpProject }) => {
  const [items, setItems] = useState<PublishAnalytic[]>([]);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [platformFilter, setPlatformFilter] = useState('all');
  const [showForm, setShowForm] = useState(Boolean(prefillProjectId));
  const [form, setForm] = useState({
    clip_project_id: prefillProjectId || projects[0]?.id || '',
    platform: 'douyin' as PublishAnalytic['platform'],
    account_name: '',
    post_url: '',
    metric_scope: '7d',
    views: 0,
    valid_views: 0,
    watch_total_sec: 0,
    likes: 0,
    comments: 0,
    shares: 0,
    revenue_amount: 0,
    revenue_currency: 'CNY' as PublishAnalytic['revenue_currency'],
    notes: '',
  });

  useEffect(() => {
    if (prefillProjectId) {
      setShowForm(true);
      setForm((prev) => ({ ...prev, clip_project_id: prefillProjectId }));
    }
  }, [prefillProjectId]);

  useEffect(() => {
    void api
      .get<{ items?: PublishAnalytic[] } | PublishAnalytic[]>('/api/v1/clips/analytics')
      .then((res) => {
        const list = Array.isArray(res) ? res : res.items ?? [];
        setItems(list);
        setErrorMsg(null);
      })
      .catch((err) => {
        setItems([]);
        setErrorMsg(err instanceof Error ? err.message : '加载分发复盘数据失败');
      });
  }, []);

  const filtered = useMemo(
    () => (platformFilter === 'all' ? items : items.filter((i) => i.platform === platformFilter)),
    [items, platformFilter],
  );

  const summary = useMemo(() => {
    const views = filtered.reduce((s, r) => s + (r.views || 0), 0);
    const valid = filtered.reduce((s, r) => s + (r.valid_views || 0), 0);
    const engage = filtered.reduce((s, r) => s + (r.likes || 0) + (r.comments || 0) + (r.shares || 0), 0);
    const rev = filtered.reduce((s, r) => s + Number(r.revenue_amount || 0), 0);
    return { views, validRate: views > 0 ? Math.round((valid / views) * 100) : 0, engage, rev };
  }, [filtered]);

  const handleCreate = async (ev: React.FormEvent) => {
    ev.preventDefault();
    setErrorMsg(null);
    try {
      const created = await api.post<PublishAnalytic>('/api/v1/clips/analytics', form);
      setItems((prev) => [created, ...prev]);
      setShowForm(false);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '保存复盘记录失败，请检查输入并重试');
    }
  };

  const handleDelete = async (id: string) => {
    setErrorMsg(null);
    setDeletingId(id);
    try {
      await api.delete(`/api/v1/clips/analytics/${encodeURIComponent(id)}`);
      setItems((prev) => prev.filter((x) => x.id !== id));
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '删除复盘记录失败');
    } finally {
      setDeletingId(null);
      setConfirmDeleteId(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {[
          ['累计总播放', summary.views.toLocaleString()],
          ['平均有效观看率', `${summary.validRate}%`],
          ['累计互动（赞评转）', summary.engage.toLocaleString()],
          ['累计归因收入', `¥ ${summary.rev.toLocaleString()}`],
        ].map(([label, val]) => (
          <div key={label} className="studio-card rounded-2xl p-4">
            <div className="text-xs text-[var(--text-muted)]">{label}</div>
            <div className="mt-1.5 font-mono text-xl font-semibold text-[var(--text-primary)]">{val}</div>
          </div>
        ))}
      </div>

      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center gap-1.5">
          <button type="button" onClick={() => setPlatformFilter('all')} className={`rounded-lg px-3 py-1.5 text-xs font-medium ${platformFilter === 'all' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>全部平台</button>
          {PLATFORMS.map((p) => (
            <button key={p.id} type="button" onClick={() => setPlatformFilter(p.id)} className={`rounded-lg px-3 py-1.5 text-xs font-medium ${platformFilter === p.id ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
              {p.label}
            </button>
          ))}
        </div>
        <button type="button" onClick={() => setShowForm((s) => !s)} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]">
          <Plus className="h-3.5 w-3.5" />{showForm ? '收起登记表单' : '登记分发指标'}
        </button>
      </div>

      {showForm && (
        <form onSubmit={(e) => void handleCreate(e)} className="studio-card grid grid-cols-1 gap-3 rounded-2xl p-5 sm:grid-cols-2 lg:grid-cols-4">
          <select value={form.clip_project_id} onChange={(e) => setForm({ ...form, clip_project_id: e.target.value })} className="studio-input rounded-xl px-3 py-2 text-xs">
            <option value="">关联剪辑工程（可选）</option>
            {projects.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
          <select value={form.platform} onChange={(e) => setForm({ ...form, platform: e.target.value as PublishAnalytic['platform'] })} className="studio-input rounded-xl px-3 py-2 text-xs">
            {PLATFORMS.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}
          </select>
          <input required value={form.account_name} onChange={(e) => setForm({ ...form, account_name: e.target.value })} placeholder="发布账号名称" className="studio-input rounded-xl px-3 py-2 text-xs" />
          <input value={form.post_url} onChange={(e) => setForm({ ...form, post_url: e.target.value })} placeholder="作品链接 https://..." className="studio-input rounded-xl px-3 py-2 text-xs" />
          <input type="number" min={0} value={form.views} onChange={(e) => setForm({ ...form, views: Number(e.target.value) })} placeholder="播放量" className="studio-input rounded-xl px-3 py-2 text-xs" />
          <input type="number" min={0} value={form.valid_views} onChange={(e) => setForm({ ...form, valid_views: Number(e.target.value) })} placeholder="有效观看" className="studio-input rounded-xl px-3 py-2 text-xs" />
          <input type="number" min={0} value={form.likes} onChange={(e) => setForm({ ...form, likes: Number(e.target.value) })} placeholder="点赞数" className="studio-input rounded-xl px-3 py-2 text-xs" />
          <input type="number" min={0} value={form.revenue_amount} onChange={(e) => setForm({ ...form, revenue_amount: Number(e.target.value) })} placeholder="转化收入 (CNY)" className="studio-input rounded-xl px-3 py-2 text-xs" />
          <input value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} placeholder="复盘结论备注（如完播率、钩子表现）" className="studio-input rounded-xl px-3 py-2 text-xs sm:col-span-3" />
          <button type="submit" className="rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)]">保存复盘记录</button>
        </form>
      )}

      {errorMsg && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2 text-xs text-[var(--status-err)]">
          {errorMsg}
        </div>
      )}

      <div className="studio-card overflow-x-auto rounded-2xl">
        {filtered.length === 0 ? (
          <div className="p-8 text-center text-xs text-[var(--text-muted)]">
            暂无分发复盘记录，点击右上角「登记分发指标」录入各平台真实播放与收益数据。
          </div>
        ) : (
        <table className="w-full min-w-[780px] text-left text-xs">
          <thead className="border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] text-[var(--text-muted)]">
            <tr>
              <th className="px-4 py-3 font-medium">平台 / 账号</th>
              <th className="px-4 py-3 font-medium">播放 / 有效观看</th>
              <th className="px-4 py-3 font-medium">赞 / 评 / 转</th>
              <th className="px-4 py-3 font-medium">归因收入</th>
              <th className="px-4 py-3 font-medium">复盘备注</th>
              <th className="px-4 py-3 text-right font-medium">原工程溯源 / 操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {filtered.map((row) => (
              <tr key={row.id} className="hover:bg-[var(--bg-hover)]">
                <td className="px-4 py-3">
                  <div className="font-semibold text-[var(--text-primary)]">{row.account_name}</div>
                  <div className="text-[11px] text-[var(--text-muted)]">{PLATFORM_MAP[row.platform] || row.platform} · {row.metric_scope}</div>
                </td>
                <td className="px-4 py-3 font-mono text-[var(--text-primary)]">
                  {row.views.toLocaleString()} <span className="text-[var(--text-muted)]">/ {row.valid_views.toLocaleString()}</span>
                </td>
                <td className="px-4 py-3 font-mono text-[var(--text-secondary)]">{row.likes} / {row.comments} / {row.shares}</td>
                <td className="px-4 py-3 font-mono font-semibold text-[var(--status-ok)]">{row.revenue_currency} {Number(row.revenue_amount).toLocaleString()}</td>
                <td className="max-w-[200px] truncate px-4 py-3 text-[var(--text-secondary)]" title={row.notes}>{row.notes || '—'}</td>
                <td className="px-4 py-3 text-right">
                  <div className="inline-flex items-center gap-2">
                    {row.clip_project_id && (
                      <button type="button" onClick={() => onJumpProject(row.clip_project_id!)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)]">
                        <BarChart3 className="h-3 w-3" />原工程
                      </button>
                    )}
                    {row.post_url && (
                      <a href={row.post_url} target="_blank" rel="noreferrer" className="text-[var(--text-muted)] hover:text-[var(--text-primary)]"><ExternalLink className="h-3.5 w-3.5" /></a>
                    )}
                    {confirmDeleteId === row.id ? (
                      <div className="inline-flex items-center gap-1">
                        <button
                          type="button"
                          disabled={deletingId === row.id}
                          onClick={() => void handleDelete(row.id)}
                          className="rounded-md bg-[var(--status-err)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                        >
                          {deletingId === row.id ? '删除中' : '确认删除'}
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDeleteId(null)}
                          className="rounded-md border border-[var(--border-subtle)] px-2 py-0.5 text-[10px] text-[var(--text-secondary)]"
                        >
                          取消
                        </button>
                      </div>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmDeleteId(row.id)}
                        className="text-[var(--text-muted)] hover:text-[var(--status-err)]"
                        aria-label="删除复盘记录"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        )}
      </div>
    </div>
  );
};
