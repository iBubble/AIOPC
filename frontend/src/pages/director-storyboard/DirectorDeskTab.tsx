import React, { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ChevronDown, ChevronUp, Clapperboard, History, KeyRound, Loader2, Sparkles } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import type { PaginatedData } from '@/types/api';
import { CREATIVE_STRATEGIES, PRODUCTION_TEMPLATES, type DirectorScript } from './types';
import { ScriptViewer } from './ScriptViewer';

interface DirectorDeskTabProps {
  selectedScript: DirectorScript | null;
  onSelectScript: (script: DirectorScript | null) => void;
  onSendToConsole: (script: DirectorScript) => void;
}

export const DirectorDeskTab: React.FC<DirectorDeskTabProps> = ({
  selectedScript,
  onSelectScript,
  onSendToConsole,
}) => {
  const navigate = useNavigate();
  const [brief, setBrief] = useState('');
  const [templateId, setTemplateId] = useState(PRODUCTION_TEMPLATES[0].id);
  const [strategyId, setStrategyId] = useState(CREATIVE_STRATEGIES[0].id);
  const [totalSec, setTotalSec] = useState(30);
  const [segSec, setSegSec] = useState(10);
  const [aspectRatio, setAspectRatio] = useState<'9:16' | '16:9'>('16:9');
  const [h3Mode, setH3Mode] = useState<'t2va' | 'fl2va' | 'ref2va'>('t2va');
  const [dialogueRule, setDialogueRule] = useState<'no_dialogue' | 'narration' | 'dialogue'>('no_dialogue');
  const [targetAudience, setTargetAudience] = useState('');
  const [coreGoal, setCoreGoal] = useState('');
  const [styleConstraint, setStyleConstraint] = useState('');
  const [showM4Config, setShowM4Config] = useState(false);
  const [m4ModelOverride, setM4ModelOverride] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [history, setHistory] = useState<DirectorScript[]>([]);

  const loadHistory = useCallback(() => {
    api
      .get<DirectorScript[] | PaginatedData<DirectorScript>>('/api/v1/director/scripts')
      .then((res) => {
        const items = Array.isArray(res) ? res : res?.items ?? [];
        setHistory(items);
        if (!selectedScript && items.length > 0) onSelectScript(items[0]);
      })
      .catch(() => {
        // 未登录或暂无历史方案时保持空态
      });
  }, [onSelectScript, selectedScript]);

  useEffect(() => {
    loadHistory();
  }, []);

  useAuthRefresh(loadHistory);

  const applyTemplatePreset = (id: string) => {
    setTemplateId(id);
    const tpl = PRODUCTION_TEMPLATES.find((t) => t.id === id);
    if (!tpl) return;
    setTotalSec(tpl.duration);
    setSegSec(Math.min(10, tpl.seg));
    setAspectRatio(tpl.ratio as '9:16' | '16:9');
    setH3Mode(tpl.mode as 't2va' | 'fl2va' | 'ref2va');
  };

  const handleGenerate = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!brief.trim()) {
      setError('请输入影片主题、核心产品或故事创意简报');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const created = await api.post<DirectorScript>('/api/v1/director/generate', {
        title: brief.trim().slice(0, 48),
        creative_brief: brief.trim(),
        production_template: templateId,
        creative_strategy: strategyId,
        total_duration_sec: totalSec,
        segment_duration_sec: Math.min(10, Math.max(3, segSec)),
        aspect_ratio: aspectRatio,
        h3_mode: h3Mode,
        dialogue_policy: dialogueRule,
        dialogue_limit: dialogueRule,
        target_audience: targetAudience.trim() || undefined,
        core_goal: coreGoal.trim() || undefined,
        communication_goal: coreGoal.trim() || undefined,
        constraints: styleConstraint.trim() || undefined,
        model: m4ModelOverride.trim() || undefined,
      });
      setHistory((prev) => [created, ...prev.filter((i) => i.id !== created.id)]);
      onSelectScript(created);
    } catch (err) {
      setError(err instanceof Error ? err.message : '生成分镜方案失败，请检查登录状态或模型服务');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDeleteScript = async (item: DirectorScript) => {
    setError(null);
    try {
      await api.delete(`/api/v1/director/scripts/${encodeURIComponent(item.id)}`);
      setHistory((prev) => {
        const next = prev.filter((x) => x.id !== item.id);
        if (selectedScript?.id === item.id) {
          onSelectScript(next[0] ?? null);
        }
        return next;
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除分镜方案失败');
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
      <form onSubmit={handleGenerate} className="studio-card space-y-4 rounded-2xl p-5 xl:col-span-4">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">AI 导演分镜策划台</h2>
          <button
            type="button"
            onClick={() => setShowM4Config((v) => !v)}
            className="inline-flex items-center gap-1 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-medium text-[var(--accent)] hover:opacity-90"
          >
            <KeyRound className="h-3 w-3" />
            <span>M4 密钥设置</span>
            {showM4Config ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
          </button>
        </div>

        {showM4Config && (
          <div className="space-y-2 rounded-xl border border-[var(--accent-border)] bg-[var(--bg-elevated)] p-3 text-xs">
            <div className="flex items-center justify-between gap-2">
              <span className="font-medium text-[var(--text-primary)]">MiniMax-M4 / 本地 Qwen3.8 路由</span>
              <button
                type="button"
                onClick={() => navigate('/api-config')}
                className="text-[11px] font-medium text-[var(--accent)] hover:underline"
              >
                前往 API 接入配置密钥 →
              </button>
            </div>
            <input
              type="text"
              value={m4ModelOverride}
              onChange={(e) => setM4ModelOverride(e.target.value)}
              placeholder="可选：临时覆盖模型标识（留空自动优先 M4 / Qwen3.8）"
              className="studio-input w-full rounded-lg px-2.5 py-1.5 font-mono text-[11px]"
            />
          </div>
        )}

        <div>
          <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">
            创意简报 / 产品卖点 / 故事梗概
          </label>
          <textarea
            rows={4}
            value={brief}
            onChange={(e) => setBrief(e.target.value)}
            placeholder="例如：为一款轻奢国风山茶花精华打造 20 秒竖屏广告片，强调天然原料与 7 天提亮肤色，主角 28 岁都市女性..."
            className="studio-input w-full rounded-xl px-3 py-2.5 text-xs leading-relaxed placeholder:text-[var(--text-muted)]"
          />
        </div>

        <div>
          <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">原厂生产模板</label>
          <select
            value={templateId}
            onChange={(e) => applyTemplatePreset(e.target.value)}
            className="studio-input w-full rounded-xl px-3 py-2 text-xs"
          >
            {PRODUCTION_TEMPLATES.map((t) => (
              <option key={t.id} value={t.id}>{t.label}</option>
            ))}
          </select>
        </div>

        <div>
          <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">广告创意策略</label>
          <div className="grid grid-cols-1 gap-2">
            {CREATIVE_STRATEGIES.map((s) => (
              <button
                key={s.id}
                type="button"
                onClick={() => setStrategyId(s.id)}
                className={`rounded-xl border p-2.5 text-left transition-colors ${
                  strategyId === s.id
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                }`}
              >
                <div className="text-xs font-semibold text-[var(--text-primary)]">{s.label}</div>
                <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">{s.desc}</div>
              </button>
            ))}
          </div>
        </div>

        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">总时长 ({totalSec}s)</label>
            <input type="range" min={5} max={60} step={5} value={totalSec} onChange={(e) => setTotalSec(Number(e.target.value))} className="w-full accent-[var(--accent)]" />
          </div>
          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">单段时长 ({segSec}s ≤10s)</label>
            <input type="range" min={4} max={10} step={1} value={segSec} onChange={(e) => setSegSec(Number(e.target.value))} className="w-full accent-[var(--accent)]" />
          </div>
        </div>

        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">画面比例</label>
            <div className="grid grid-cols-2 gap-1.5">
              {(['9:16', '16:9'] as const).map((r) => (
                <button
                  key={r}
                  type="button"
                  onClick={() => setAspectRatio(r)}
                  className={`rounded-lg border py-1.5 font-mono text-xs font-medium ${
                    aspectRatio === r ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                  }`}
                >
                  {r}
                </button>
              ))}
            </div>
          </div>
          <div>
            <label className="mb-1 block text-xs text-[var(--text-secondary)]">H3 驱动模式</label>
            <select value={h3Mode} onChange={(e) => setH3Mode(e.target.value as 't2va' | 'fl2va' | 'ref2va')} className="studio-input w-full rounded-lg px-2.5 py-1.5 font-mono text-xs">
              <option value="t2va">t2va 文生视频</option>
              <option value="fl2va">fl2va 首尾帧控制</option>
              <option value="ref2va">ref2va 多图主体参考</option>
            </select>
          </div>
        </div>

        <div className="space-y-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
          <div className="grid grid-cols-2 gap-2">
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">对白限制</span>
              <select
                value={dialogueRule}
                onChange={(e) => setDialogueRule(e.target.value as 'no_dialogue' | 'narration' | 'dialogue')}
                className="studio-input w-full rounded-lg px-2 py-1 text-xs"
              >
                <option value="no_dialogue">纯画面+环境拟音（无对白）</option>
                <option value="narration">精简旁白解说</option>
                <option value="dialogue">含人物对白台词</option>
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">目标受众</span>
              <input
                type="text"
                value={targetAudience}
                onChange={(e) => setTargetAudience(e.target.value)}
                placeholder="如：25-35 岁新中产"
                className="studio-input w-full rounded-lg px-2 py-1 text-xs"
              />
            </label>
          </div>
          <div className="grid grid-cols-2 gap-2">
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">传播目标</span>
              <input
                type="text"
                value={coreGoal}
                onChange={(e) => setCoreGoal(e.target.value)}
                placeholder="如：新品种草转化"
                className="studio-input w-full rounded-lg px-2 py-1 text-xs"
              />
            </label>
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">镜头/合规约束</span>
              <input
                type="text"
                value={styleConstraint}
                onChange={(e) => setStyleConstraint(e.target.value)}
                placeholder="如：禁夸大词、自然光"
                className="studio-input w-full rounded-lg px-2 py-1 text-xs"
              />
            </label>
          </div>
        </div>

        {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}

        <button
          type="submit"
          disabled={submitting}
          className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
        >
          {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
          <span>{submitting ? 'AI 导演正在编排资产圣经与逐镜分镜...' : '生成结构化导演分镜方案'}</span>
        </button>

        {history.length > 0 && (
          <div className="border-t border-[var(--border-subtle)] pt-3">
            <div className="mb-2 flex items-center gap-1.5 text-xs font-semibold text-[var(--text-secondary)]">
              <History className="h-3.5 w-3.5" />
              <span>已生成方案 ({history.length})</span>
            </div>
            <div className="max-h-40 space-y-1 overflow-y-auto">
              {history.map((item) => {
                const canDelete = item.script_kind !== 'template' && (Boolean(item.workspace_id) || item.script_kind === 'generated' || !item.id.startsWith('tpl'));
                return (
                  <div
                    key={item.id}
                    role="button"
                    tabIndex={0}
                    onClick={() => onSelectScript(item)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' || e.key === ' ') {
                        e.preventDefault();
                        onSelectScript(item);
                      }
                    }}
                    className={`flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs ${
                      selectedScript?.id === item.id ? 'bg-[var(--accent-soft)] text-[var(--accent)] font-medium' : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]'
                    }`}
                  >
                    <span className="min-w-0 flex-1 truncate">{item.title}</span>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <span className="font-mono text-[10px]">{item.segments?.length ?? 0}镜</span>
                      {canDelete && (
                        <InlineDeleteConfirm
                          compact
                          title="删除该分镜方案"
                          confirmLabel="删"
                          onConfirm={() => handleDeleteScript(item)}
                        />
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        )}
      </form>

      <div className="xl:col-span-8">
        {selectedScript ? (
          <ScriptViewer script={selectedScript} onSendToConsole={onSendToConsole} />
        ) : (
          <div className="studio-card flex min-h-[420px] flex-col items-center justify-center rounded-2xl p-8 text-center">
            <Clapperboard className="h-10 w-10 text-[var(--accent)] opacity-80" />
            <h3 className="mt-3 text-sm font-semibold text-[var(--text-primary)]">等待生成或载入导演分镜方案</h3>
            <p className="mt-1 max-w-md text-xs leading-relaxed text-[var(--text-secondary)]">
              在左侧输入创意简报生成结构化分镜（含黄金钩子、资产圣经、中英双语 H3 提示词），或前往「模板提示词库」选用 30+ 套原厂模板一键载入。
            </p>
          </div>
        )}
      </div>
    </div>
  );
};
