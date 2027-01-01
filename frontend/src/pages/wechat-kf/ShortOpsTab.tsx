import React, { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { PaginatedData, TaskProgressEvent, TaskRecord } from '@/types/api';
import { FALLBACK_TEMPLATES, SHORT_OPS_SUB_TABS } from './constants';
import { unwrapItems } from './utils';
import { NoticeBanner } from './NoticeBanner';
import { ShortOpsStudioSubTab } from './ShortOpsStudioSubTab';
import { ShortOpsAccountsSubTab } from './ShortOpsAccountsSubTab';
import { ShortOpsTemplatesSubTab } from './ShortOpsTemplatesSubTab';
import { ShortOpsTasksSubTab } from './ShortOpsTasksSubTab';
import type { NoticeState, OpsTemplate, PublishTask, ShortOpsSubTabId, SocialAccount } from './types';

function resolveSubTab(raw: string | null): ShortOpsSubTabId {
  return raw && SHORT_OPS_SUB_TABS.some((t) => t.id === raw) ? (raw as ShortOpsSubTabId) : 'studio';
}

/** 02-2 短视频运营主容器：统筹 4 个二级子 Tab 及模板/账号/制作/发布双任务共享状态 */
export const ShortOpsTab: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const [subTab, setSubTab] = useState<ShortOpsSubTabId>(() => resolveSubTab(searchParams.get('sub')));
  const [templates, setTemplates] = useState<OpsTemplate[]>(FALLBACK_TEMPLATES);
  const [selectedTemplateId, setSelectedTemplateId] = useState(FALLBACK_TEMPLATES[0].id);
  const [accounts, setAccounts] = useState<SocialAccount[]>([]);
  const [tasks, setTasks] = useState<PublishTask[]>([]);
  const [renderHistory, setRenderHistory] = useState<TaskRecord[]>([]);
  const [loadingTasks, setLoadingTasks] = useState(false);
  const [pickedAsset, setPickedAsset] = useState<{ assetId: string; title: string }>({ assetId: '', title: '' });
  const [notice, setNotice] = useState<NoticeState | null>(null);

  useEffect(() => { setSubTab(resolveSubTab(searchParams.get('sub'))); }, [searchParams]);

  const switchSubTab = (next: ShortOpsSubTabId) => {
    setSubTab(next);
    const params = new URLSearchParams(searchParams);
    params.set('tab', 'short-ops');
    params.set('sub', next);
    setSearchParams(params, { replace: true });
  };

  const loadRenderHistory = useCallback(async () => {
    try {
      const res = await api.get<PaginatedData<TaskRecord> | TaskRecord[]>('/api/v1/tasks', { query: { module: 'clip', page_size: 40 } });
      const list = Array.isArray(res) ? res : res?.items ?? [];
      setRenderHistory(list.filter((t) => t.sub_mode === 'short_ops_render'));
    } catch { /* 保持现有渲染队列 */ }
  }, []);

  const loadAll = useCallback(async () => {
    setLoadingTasks(true);
    const errors: string[] = [];
    await Promise.all([
      api.get<unknown>('/api/v1/ops/templates')
        .then((res) => { const list = unwrapItems<OpsTemplate>(res); if (list.length > 0) setTemplates(list.map((t) => ({ ...t, highlights: t.highlights ?? ['9:16 竖屏', '自动排版'] }))); })
        .catch(() => undefined),
      api.get<unknown>('/api/v1/ops/accounts')
        .then((res) => setAccounts(unwrapItems<SocialAccount>(res)))
        .catch((err) => { setAccounts([]); errors.push(err instanceof Error ? err.message : '加载运营账号失败'); }),
      api.get<unknown>('/api/v1/ops/publish-tasks')
        .then((res) => setTasks(unwrapItems<PublishTask>(res)))
        .catch((err) => { setTasks([]); errors.push(err instanceof Error ? err.message : '加载发布队列失败'); }),
      loadRenderHistory(),
    ]);
    if (errors.length > 0) setNotice({ tone: 'err', text: errors[0] });
    setLoadingTasks(false);
  }, [loadRenderHistory]);

  useEffect(() => { void loadAll(); }, [loadAll]);
  useAuthRefresh(() => { setNotice(null); void loadAll(); });
  useActiveTaskPolling([...tasks, ...renderHistory], loadAll, { intervalMs: 2500 });

  useEffect(() => {
    const sse = subscribeWorkspaceEvents((eventName, raw) => {
      if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
      const ev = raw as TaskProgressEvent;
      if (ev.module && ev.module !== 'clip' && ev.module !== 'smart_clip') return;
      setRenderHistory((prev) =>
        prev.map((t) =>
          (t.id || t.task_id) === ev.task_id
            ? {
                ...t,
                ...mergeTaskTimingFromEvent(t, ev),
                status: ev.status,
                progress: ev.progress ?? t.progress,
                stage: ev.stage ?? t.stage,
                message: ev.message ?? t.message,
                error_message: ev.error_message ?? t.error_message,
                updated_at: ev.updated_at || t.updated_at,
              }
            : t,
        ),
      );
      if (eventName === 'task.created' || eventName === 'task.completed' || eventName === 'task.failed' || eventName === 'task.cancelled') {
        void loadRenderHistory();
      }
    });
    return () => sse.close();
  }, [loadRenderHistory]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1.5">
        {SHORT_OPS_SUB_TABS.map((item) => (
          <button key={item.id} type="button" onClick={() => switchSubTab(item.id)} className={`rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${subTab === item.id ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'}`}>
            {item.label}
          </button>
        ))}
      </div>

      <NoticeBanner notice={notice} onClose={() => setNotice(null)} />

      {subTab === 'studio' && (
        <ShortOpsStudioSubTab
          templates={templates} accounts={accounts} selectedTemplateId={selectedTemplateId}
          renderHistory={renderHistory} loadingHistory={loadingTasks}
          initialRenderedAssetId={pickedAsset.assetId} initialTitle={pickedAsset.title}
          onSelectTemplate={setSelectedTemplateId} onRefreshHistory={() => void loadRenderHistory()}
          onRefreshAccounts={() => void loadAll()}
          onGoAccounts={() => switchSubTab('accounts')}
          onTaskCreated={(task) => { setTasks((prev) => [task, ...prev]); switchSubTab('tasks'); }}
          onNotice={setNotice}
        />
      )}
      {subTab === 'accounts' && (
        <ShortOpsAccountsSubTab
          accounts={accounts}
          onAccountAdded={(acc) => setAccounts((prev) => [acc, ...prev])}
          onAccountDeleted={(id) => setAccounts((prev) => prev.filter((a) => a.id !== id))}
          onRefreshAccounts={() => void loadAll()}
          onGoStudio={() => switchSubTab('studio')}
          onNotice={setNotice}
        />
      )}
      {subTab === 'templates' && (
        <ShortOpsTemplatesSubTab
          templates={templates} selectedTemplateId={selectedTemplateId}
          onUseTemplate={(code) => { setSelectedTemplateId(code); switchSubTab('studio'); setNotice({ tone: 'ok', text: `已选用竖屏模板「${code}」，请继续选素材并合成` }); }}
        />
      )}
      {subTab === 'tasks' && (
        <ShortOpsTasksSubTab
          tasks={tasks} renderTasks={renderHistory} loading={loadingTasks}
          onRefresh={() => void loadAll()}
          onTaskDeleted={(id) => setTasks((prev) => prev.filter((t) => t.id !== id))}
          onReuseForPublish={(assetId, t) => { setPickedAsset({ assetId, title: t || '' }); switchSubTab('studio'); setNotice({ tone: 'ok', text: `已带入成片（${assetId}）到发布台` }); }}
          onNotice={setNotice}
        />
      )}
    </div>
  );
};
