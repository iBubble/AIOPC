import React, { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { FALLBACK_TEMPLATES, SHORT_OPS_SUB_TABS } from './constants';
import { FALLBACK_ACCOUNTS, FALLBACK_PUBLISH_TASKS, isGracefulFallbackError, unwrapItems } from './demoData';
import { NoticeBanner } from './NoticeBanner';
import { ShortOpsStudioSubTab } from './ShortOpsStudioSubTab';
import { ShortOpsAccountsSubTab } from './ShortOpsAccountsSubTab';
import { ShortOpsTemplatesSubTab } from './ShortOpsTemplatesSubTab';
import { ShortOpsTasksSubTab } from './ShortOpsTasksSubTab';
import type { NoticeState, OpsTemplate, PublishTask, ShortOpsSubTabId, SocialAccount } from './types';

function resolveSubTab(raw: string | null): ShortOpsSubTabId {
  return raw && SHORT_OPS_SUB_TABS.some((t) => t.id === raw) ? (raw as ShortOpsSubTabId) : 'studio';
}

/** 02-2 短视频运营主容器：统筹 4 个二级子 Tab 及模板/账号/任务共享状态 */
export const ShortOpsTab: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const [subTab, setSubTab] = useState<ShortOpsSubTabId>(() => resolveSubTab(searchParams.get('sub')));
  const [templates, setTemplates] = useState<OpsTemplate[]>(FALLBACK_TEMPLATES);
  const [selectedTemplateId, setSelectedTemplateId] = useState(FALLBACK_TEMPLATES[0].id);
  const [accounts, setAccounts] = useState<SocialAccount[]>(FALLBACK_ACCOUNTS);
  const [tasks, setTasks] = useState<PublishTask[]>(FALLBACK_PUBLISH_TASKS);
  const [loadingTasks, setLoadingTasks] = useState(false);
  const [notice, setNotice] = useState<NoticeState | null>(null);

  const switchSubTab = (next: ShortOpsSubTabId) => {
    setSubTab(next);
    const params = new URLSearchParams(searchParams);
    params.set('tab', 'short-ops');
    params.set('sub', next);
    setSearchParams(params, { replace: true });
  };

  const loadAll = useCallback(async () => {
    setLoadingTasks(true);
    let fallbackHit = false;
    await Promise.all([
      api.get<unknown>('/api/v1/ops/templates')
        .then((res) => {
          const list = unwrapItems<OpsTemplate>(res);
          if (list.length > 0) setTemplates(list.map((t) => ({ ...t, highlights: t.highlights ?? ['9:16 竖屏', '自动排版'] })));
        })
        .catch((err) => { if (isGracefulFallbackError(err)) fallbackHit = true; }),
      api.get<unknown>('/api/v1/ops/accounts')
        .then((res) => { const list = unwrapItems<SocialAccount>(res); if (list.length > 0) setAccounts(list); })
        .catch((err) => { if (isGracefulFallbackError(err)) fallbackHit = true; }),
      api.get<unknown>('/api/v1/ops/publish-tasks')
        .then((res) => { const list = unwrapItems<PublishTask>(res); if (list.length > 0) setTasks(list); })
        .catch((err) => { if (isGracefulFallbackError(err)) fallbackHit = true; }),
    ]);
    if (fallbackHit) setNotice({ tone: 'info', text: '短视频运营部分接口待联机，已加载 8 套竖屏模板与演示运营队列。' });
    setLoadingTasks(false);
  }, []);

  useEffect(() => { void loadAll(); }, [loadAll]);
  useAuthRefresh(() => {
    setNotice(null);
    void loadAll();
  });
  useActiveTaskPolling(tasks, loadAll, { intervalMs: 2500 });

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1.5">
        {SHORT_OPS_SUB_TABS.map((item) => (
          <button
            key={item.id}
            type="button"
            onClick={() => switchSubTab(item.id)}
            className={`rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
              subTab === item.id
                ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
            }`}
          >
            {item.label}
          </button>
        ))}
      </div>

      <NoticeBanner notice={notice} onClose={() => setNotice(null)} />

      {subTab === 'studio' && (
        <ShortOpsStudioSubTab
          templates={templates} accounts={accounts} selectedTemplateId={selectedTemplateId}
          onSelectTemplate={setSelectedTemplateId}
          onTaskCreated={(task) => { setTasks((prev) => [task, ...prev]); switchSubTab('tasks'); }}
          onNotice={setNotice}
        />
      )}
      {subTab === 'accounts' && (
        <ShortOpsAccountsSubTab
          accounts={accounts}
          onAccountAdded={(acc) => setAccounts((prev) => [acc, ...prev])}
          onNotice={setNotice}
        />
      )}
      {subTab === 'templates' && (
        <ShortOpsTemplatesSubTab
          templates={templates} selectedTemplateId={selectedTemplateId}
          onUseTemplate={(code) => {
            setSelectedTemplateId(code);
            switchSubTab('studio');
            setNotice({ tone: 'ok', text: `已选用竖屏模板「${code}」，请继续上传素材并合成发布` });
          }}
        />
      )}
      {subTab === 'tasks' && (
        <ShortOpsTasksSubTab tasks={tasks} loading={loadingTasks} onRefresh={() => void loadAll()} onNotice={setNotice} />
      )}
    </div>
  );
};
