import React, { useEffect, useMemo, useState } from 'react';
import {
  Activity,
  BarChart3,
  Brain,
  CheckCircle2,
  Cpu,
  Edit3,
  ExternalLink,
  Loader2,
  Plus,
  Sparkles,
  TrendingUp,
} from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { PLATFORMS } from './constants';
import {
  clipV2Api,
  type AnalyticsDiagnosis,
  type AnalyticsLineageInfo,
  type ClipProjectV2,
  type PublishAnalyticV2,
} from './typesV2';

interface AnalyticsTabProps {
  projects: ClipProjectV2[];
  prefillProjectId?: string | null;
  onJumpProject: (projectId: string) => void;
}

const PLATFORM_MAP: Record<string, string> = Object.fromEntries(PLATFORMS.map((p) => [p.id, p.label]));

const EMPTY_FORM = (projectId: string) => ({
  clip_project_id: projectId,
  platform: 'douyin' as PublishAnalyticV2['platform'],
  account_name: '',
  post_url: '',
  metric_scope: '7d',
  views: 0,
  valid_views: 0,
  watch_total_sec: 0,
  ctr_rate: 0,
  completion_rate: 0,
  conversion_count: 0,
  likes: 0,
  comments: 0,
  shares: 0,
  revenue_amount: 0,
  revenue_currency: 'CNY' as PublishAnalyticV2['revenue_currency'],
  notes: '',
});

export const AnalyticsTab: React.FC<AnalyticsTabProps> = ({ projects, prefillProjectId, onJumpProject }) => {
  const [items, setItems] = useState<PublishAnalyticV2[]>([]);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [diagnosingId, setDiagnosingId] = useState<string | null>(null);
  const [activeDiagId, setActiveDiagId] = useState<string | null>(null);
  const [lineageMap, setLineageMap] = useState<Record<string, AnalyticsLineageInfo>>({});
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [platformFilter, setPlatformFilter] = useState('all');
  const [showForm, setShowForm] = useState(Boolean(prefillProjectId));
  const [form, setForm] = useState(() => EMPTY_FORM(prefillProjectId || projects[0]?.id || ''));

  const reloadAnalytics = () => {
    void clipV2Api
      .listAnalytics()
      .then((res) => {
        const list = Array.isArray(res) ? res : res.items ?? [];
        setItems(list);
        setErrorMsg(null);
      })
      .catch((err) => {
        setItems([]);
        setErrorMsg(err instanceof Error ? err.message : '加载分发复盘数据失败');
      });
  };

  useEffect(() => {
    if (prefillProjectId) {
      setShowForm(true);
      setEditingId(null);
      setForm(EMPTY_FORM(prefillProjectId));
    }
  }, [prefillProjectId]);

  useEffect(() => {
    reloadAnalytics();
  }, []);

  const filtered = useMemo(
    () => (platformFilter === 'all' ? items : items.filter((i) => i.platform === platformFilter)),
    [items, platformFilter],
  );

  const summary = useMemo(() => {
    const n = filtered.length || 1;
    const views = filtered.reduce((s, r) => s + (r.views || 0), 0);
    const avgCtr = filtered.reduce((s, r) => s + Number(r.ctr_rate || 0), 0) / n;
    const avgComp = filtered.reduce((s, r) => s + Number(r.completion_rate || 0), 0) / n;
    const conversions = filtered.reduce((s, r) => s + (r.conversion_count || 0), 0);
    const engage = filtered.reduce((s, r) => s + (r.likes || 0) + (r.comments || 0) + (r.shares || 0), 0);
    const rev = filtered.reduce((s, r) => s + Number(r.revenue_amount || 0), 0);
    return { views, avgCtr: filtered.length ? avgCtr : 0, avgComp: filtered.length ? avgComp : 0, conversions, engage, rev };
  }, [filtered]);

  const activeDiagRow = useMemo(
    () => items.find((i) => i.id === activeDiagId) ?? items.find((i) => Boolean(i.diagnosis_json?.overall_score || i.diagnosis_json?.hook_diagnosis)) ?? null,
    [items, activeDiagId],
  );

  const handleSubmitForm = async (ev: React.FormEvent) => {
    ev.preventDefault();
    setErrorMsg(null);
    try {
      if (editingId) {
        await clipV2Api.patchAnalytic(editingId, form);
        setEditingId(null);
        setShowForm(false);
        reloadAnalytics();
      } else {
        await clipV2Api.createAnalytic(form);
        setShowForm(false);
        setForm(EMPTY_FORM(projects[0]?.id || ''));
        reloadAnalytics();
      }
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '保存复盘记录失败，请检查输入并重试');
    }
  };

  const startEdit = (row: PublishAnalyticV2) => {
    setEditingId(row.id);
    setShowForm(true);
    setForm({
      clip_project_id: row.clip_project_id || '',
      platform: row.platform,
      account_name: row.account_name || '',
      post_url: row.post_url || '',
      metric_scope: row.metric_scope || '7d',
      views: row.views || 0,
      valid_views: row.valid_views || 0,
      watch_total_sec: row.watch_total_sec || 0,
      ctr_rate: Number(row.ctr_rate || 0),
      completion_rate: Number(row.completion_rate || 0),
      conversion_count: row.conversion_count || 0,
      likes: row.likes || 0,
      comments: row.comments || 0,
      shares: row.shares || 0,
      revenue_amount: Number(row.revenue_amount || 0),
      revenue_currency: row.revenue_currency || 'CNY',
      notes: row.notes || '',
    });
  };

  const handleDiagnose = async (row: PublishAnalyticV2) => {
    setDiagnosingId(row.id);
    setErrorMsg(null);
    try {
      const res = await clipV2Api.diagnoseAnalytic(row.id, { use_external: false });
      const diag: AnalyticsDiagnosis | undefined = res.diagnosis_json ?? res.diagnosis;
      setItems((prev) => prev.map((x) => (x.id === row.id ? { ...x, diagnosis_json: diag } : x)));
      if (res.lineage) setLineageMap((prev) => ({ ...prev, [row.id]: res.lineage! }));
      setActiveDiagId(row.id);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '触发 Local-First AI 复盘诊断失败');
    } finally {
      setDiagnosingId(null);
    }
  };

  const openDiagnosis = async (row: PublishAnalyticV2) => {
    setActiveDiagId(row.id);
    if (lineageMap[row.id]) return;
    try {
      const detail = await clipV2Api.getAnalytic(row.id);
      if (detail?.lineage) setLineageMap((prev) => ({ ...prev, [row.id]: detail.lineage! }));
    } catch {
      // 忽略血缘明细静默拉取失败
    }
  };

  const handleDelete = async (id: string) => {
    setErrorMsg(null);
    await clipV2Api.deleteAnalytic(id);
    setItems((prev) => prev.filter((x) => x.id !== id));
    if (activeDiagId === id) setActiveDiagId(null);
  };

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-6">
        {[
          ['累计总播放', summary.views.toLocaleString()],
          ['平均点击率 (CTR)', `${summary.avgCtr.toFixed(2)}%`],
          ['平均完播率', `${summary.avgComp.toFixed(2)}%`],
          ['累计转化数', summary.conversions.toLocaleString()],
          ['累计互动（赞评转）', summary.engage.toLocaleString()],
          ['累计归因收入', `¥ ${summary.rev.toLocaleString()}`],
        ].map(([label, val]) => (
          <div key={label} className="studio-card rounded-2xl p-3.5">
            <div className="text-[11px] text-[var(--text-muted)]">{label}</div>
            <div className="mt-1 font-mono text-lg font-semibold text-[var(--text-primary)]">{val}</div>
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
        <button
          type="button"
          onClick={() => {
            setEditingId(null);
            setForm(EMPTY_FORM(prefillProjectId || projects[0]?.id || ''));
            setShowForm((s) => !s);
          }}
          className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]"
        >
          <Plus className="h-3.5 w-3.5" />{showForm ? '收起指标表单' : '登记分发指标'}
        </button>
      </div>

      {showForm && (
        <form onSubmit={(e) => void handleSubmitForm(e)} className="studio-card grid grid-cols-1 gap-3 rounded-2xl p-5 sm:grid-cols-2 lg:grid-cols-4">
          <label className="space-y-1 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">关联原剪辑工程</span>
            <select value={form.clip_project_id} onChange={(e) => setForm({ ...form, clip_project_id: e.target.value })} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
              <option value="">关联剪辑工程（可选）</option>
              {projects.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          </label>
          <label className="space-y-1 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">分发平台</span>
            <select value={form.platform} onChange={(e) => setForm({ ...form, platform: e.target.value as PublishAnalyticV2['platform'] })} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
              {PLATFORMS.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}
            </select>
          </label>
          <label className="space-y-1 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">发布账号名称</span>
            <input required value={form.account_name} onChange={(e) => setForm({ ...form, account_name: e.target.value })} placeholder="如：官方主号" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          </label>
          <label className="space-y-1 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">作品链接</span>
            <input value={form.post_url} onChange={(e) => setForm({ ...form, post_url: e.target.value })} placeholder="https://..." className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          </label>
          <label className="space-y-1 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">播放量 / 有效观看</span>
            <div className="flex gap-2">
              <input type="number" min={0} value={form.views} onChange={(e) => setForm({ ...form, views: Number(e.target.value) })} placeholder="播放" className="studio-input w-1/2 rounded-xl px-2.5 py-2 text-xs" />
              <input type="number" min={0} value={form.valid_views} onChange={(e) => setForm({ ...form, valid_views: Number(e.target.value) })} placeholder="有效" className="studio-input w-1/2 rounded-xl px-2.5 py-2 text-xs" />
            </div>
          </label>
          <label className="space-y-1 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">点击率 CTR (%)</span>
            <input type="number" min={0} max={100} step={0.01} value={form.ctr_rate} onChange={(e) => setForm({ ...form, ctr_rate: Number(e.target.value) })} placeholder="如 4.85" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          </label>
          <label className="space-y-1 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">完播率 (%)</span>
            <input type="number" min={0} max={100} step={0.01} value={form.completion_rate} onChange={(e) => setForm({ ...form, completion_rate: Number(e.target.value) })} placeholder="如 32.5" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          </label>
          <label className="space-y-1 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">转化数 (次) / 归因收入</span>
            <div className="flex gap-2">
              <input type="number" min={0} value={form.conversion_count} onChange={(e) => setForm({ ...form, conversion_count: Number(e.target.value) })} placeholder="转化数" className="studio-input w-1/2 rounded-xl px-2.5 py-2 text-xs" />
              <input type="number" min={0} step={0.01} value={form.revenue_amount} onChange={(e) => setForm({ ...form, revenue_amount: Number(e.target.value) })} placeholder="收入 CNY" className="studio-input w-1/2 rounded-xl px-2.5 py-2 text-xs" />
            </div>
          </label>
          <input value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} placeholder="复盘备注（钩子表现、掉粉点、商品转化反馈...）" className="studio-input rounded-xl px-3 py-2 text-xs sm:col-span-2 lg:col-span-3" />
          <button type="submit" className="rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)]">
            {editingId ? '更新复盘指标' : '保存复盘记录'}
          </button>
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
            暂无分发复盘记录，点击右上角「登记分发指标」录入点击率、完播率、转化数后即可触发 Local-First AI 复盘诊断。
          </div>
        ) : (
          <table className="w-full min-w-[920px] text-left text-xs">
            <thead className="border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] text-[var(--text-muted)]">
              <tr>
                <th className="px-4 py-3 font-medium">平台 / 账号</th>
                <th className="px-4 py-3 font-medium">播放 / 有效</th>
                <th className="px-4 py-3 font-medium">点击率 / 完播率</th>
                <th className="px-4 py-3 font-medium">转化数 / 收入</th>
                <th className="px-4 py-3 font-medium">AI 诊断状态</th>
                <th className="px-4 py-3 text-right font-medium">诊断 / 溯源 / 操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]">
              {filtered.map((row) => {
                const hasDiag = Boolean(row.diagnosis_json?.overall_score || row.diagnosis_json?.hook_diagnosis);
                return (
                  <tr key={row.id} className="hover:bg-[var(--bg-hover)]">
                    <td className="px-4 py-3">
                      <div className="font-semibold text-[var(--text-primary)]">{row.account_name}</div>
                      <div className="text-[11px] text-[var(--text-muted)]">{PLATFORM_MAP[row.platform] || row.platform} · {row.metric_scope}</div>
                    </td>
                    <td className="px-4 py-3 font-mono text-[var(--text-primary)]">
                      {row.views.toLocaleString()} <span className="text-[var(--text-muted)]">/ {row.valid_views.toLocaleString()}</span>
                    </td>
                    <td className="px-4 py-3 font-mono text-[var(--text-secondary)]">
                      <span>{Number(row.ctr_rate || 0).toFixed(2)}%</span>
                      <span className="mx-1 text-[var(--text-muted)]">/</span>
                      <span className="text-[var(--accent)]">{Number(row.completion_rate || 0).toFixed(2)}%</span>
                    </td>
                    <td className="px-4 py-3 font-mono">
                      <span className="text-[var(--text-primary)]">{row.conversion_count ?? 0} 次</span>
                      <span className="ml-2 font-semibold text-[var(--status-ok)]">{row.revenue_currency} {Number(row.revenue_amount).toLocaleString()}</span>
                    </td>
                    <td className="px-4 py-3">
                      {hasDiag ? (
                        <button type="button" onClick={() => void openDiagnosis(row)} className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--status-ok)] hover:opacity-80">
                          <CheckCircle2 className="h-3 w-3" />{row.diagnosis_json?.overall_score ?? '已诊断'} 分 · 查看
                        </button>
                      ) : (
                        <span className="text-[11px] text-[var(--text-muted)]">待 AI 诊断</span>
                      )}
                    </td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex items-center gap-1.5">
                        <button type="button" disabled={diagnosingId === row.id} onClick={() => void handleDiagnose(row)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60">
                          {diagnosingId === row.id ? <Loader2 className="h-3 w-3 animate-spin" /> : <Brain className="h-3 w-3" />}
                          <span>AI 诊断</span>
                        </button>
                        {row.clip_project_id && (
                          <button type="button" onClick={() => onJumpProject(row.clip_project_id!)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)]">
                            <BarChart3 className="h-3 w-3" />溯源工程
                          </button>
                        )}
                        <button type="button" onClick={() => startEdit(row)} title="编辑指标" className="rounded-md p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]"><Edit3 className="h-3.5 w-3.5" /></button>
                        {row.post_url && <a href={row.post_url} target="_blank" rel="noreferrer" className="text-[var(--text-muted)] hover:text-[var(--text-primary)]"><ExternalLink className="h-3.5 w-3.5" /></a>}
                        <InlineDeleteConfirm compact title="删除复盘记录" onConfirm={() => handleDelete(row.id)} />
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>

      {activeDiagRow && activeDiagRow.diagnosis_json && (
        <div className="studio-card space-y-4 rounded-2xl p-5">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] pb-3">
            <div className="flex flex-wrap items-center gap-2">
              <Brain className="h-4 w-4 text-[var(--accent)]" />
              <h3 className="text-sm font-semibold text-[var(--text-primary)]">
                Local-First AI 分发复盘诊断报告 · {activeDiagRow.account_name}（{PLATFORM_MAP[activeDiagRow.platform] || activeDiagRow.platform}）
              </h3>
              <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 font-mono text-[11px] font-semibold text-[var(--status-ok)]">
                <Cpu className="h-3 w-3" />{activeDiagRow.diagnosis_json.model || 'Qwen3.8-27B'} · {activeDiagRow.diagnosis_json.overall_score ?? '-'} 分 ({activeDiagRow.diagnosis_json.health_level || '评估完成'})
              </span>
            </div>
            {activeDiagRow.clip_project_id && (
              <button
                type="button"
                onClick={() => onJumpProject(activeDiagRow.clip_project_id!)}
                className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
              >
                <TrendingUp className="h-3.5 w-3.5" />
                <span>一键溯源回跳原剪辑工程</span>
              </button>
            )}
          </div>

          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            {[
              ['黄金 3 秒钩子 / 点击率诊断', activeDiagRow.diagnosis_json.hook_diagnosis],
              ['留存曲线 / 完播率诊断', activeDiagRow.diagnosis_json.retention_diagnosis],
              ['转化路径 / 商业化诊断', activeDiagRow.diagnosis_json.conversion_diagnosis],
            ].map(([title, body]) => (
              <div key={title} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
                <div className="text-xs font-semibold text-[var(--text-primary)]">{title}</div>
                <p className="mt-1.5 text-xs leading-relaxed text-[var(--text-secondary)]">{body || '暂无诊断详情'}</p>
              </div>
            ))}
          </div>

          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
              <div className="text-xs font-semibold text-[var(--status-ok)]">核心亮点</div>
              <ul className="mt-1.5 space-y-1 text-xs text-[var(--text-secondary)]">
                {(activeDiagRow.diagnosis_json.strengths ?? []).map((s, i) => <li key={i}>• {s}</li>)}
              </ul>
            </div>
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
              <div className="text-xs font-semibold text-[var(--status-warn)]">主要瓶颈（{activeDiagRow.diagnosis_json.bottleneck_stage || '待定位'}）</div>
              <ul className="mt-1.5 space-y-1 text-xs text-[var(--text-secondary)]">
                {(activeDiagRow.diagnosis_json.issues ?? []).map((s, i) => <li key={i}>• {s}</li>)}
              </ul>
            </div>
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
              <div className="flex items-center gap-1 text-xs font-semibold text-[var(--accent)]"><Sparkles className="h-3.5 w-3.5" />可执行优化建议</div>
              <ul className="mt-1.5 space-y-1.5 text-xs text-[var(--text-secondary)]">
                {(activeDiagRow.diagnosis_json.action_items ?? []).map((item, i) => (
                  <li key={i}>
                    {typeof item === 'string'
                      ? `• ${item}`
                      : `• ${item.priority ? `[${item.priority}] ` : ''}${item.suggestion || item.target || ''}${item.expected_impact ? `（预期：${item.expected_impact}）` : ''}`}
                  </li>
                ))}
              </ul>
            </div>
          </div>

          {(lineageMap[activeDiagRow.id] || activeDiagRow.clip_project_id) && (() => {
            const lin = lineageMap[activeDiagRow.id];
            const edges = lin?.lineage_edges ?? lin?.edges ?? [];
            const projTitle = activeDiagRow.project_name || lin?.clip_project?.name || lin?.project_name || activeDiagRow.clip_project_id;
            return (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3.5 py-2.5 text-xs text-[var(--text-secondary)]">
                <span className="inline-flex items-center gap-1.5">
                  <Activity className="h-3.5 w-3.5 text-[var(--accent)]" />
                  <span>血缘溯源：{projTitle}</span>
                  <span className="font-mono text-[11px] text-[var(--text-muted)]">（{edges.length} 条资产血缘边）</span>
                </span>
                {activeDiagRow.clip_project_id && (
                  <button type="button" onClick={() => onJumpProject(activeDiagRow.clip_project_id!)} className="font-medium text-[var(--accent)] hover:underline">
                    立即打开原剪辑工程 →
                  </button>
                )}
              </div>
            );
          })()}
        </div>
      )}
    </div>
  );
};
