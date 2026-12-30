import React, { useCallback, useEffect, useState } from 'react';
import { Clapperboard, Edit3, Plus, Search } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import type { AdminDirectorScriptItem } from '@/types/adminResources';
import {
  createAdminDirectorScript,
  deleteAdminDirectorScript,
  listAdminDirectorScripts,
  updateAdminDirectorScript,
} from '../api/promptsApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage } from '../shared/formatUtils';
import { SCRIPT_KIND_OPTIONS } from './constants';
import { DirectorScriptModal } from './DirectorScriptModal';

interface DirectorScriptsTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

/** Tab 3：AI 影视导演分镜剧本模板维护 */
export const DirectorScriptsTab: React.FC<DirectorScriptsTabProps> = ({ canManage, onFeedback }) => {
  const [scriptKind, setScriptKind] = useState('all');
  const [category, setCategory] = useState('');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(16);
  const [items, setItems] = useState<AdminDirectorScriptItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AdminDirectorScriptItem | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAdminDirectorScripts({ script_kind: scriptKind, category, q: keyword, page, page_size: pageSize });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载导演分镜模板失败') });
    } finally {
      setLoading(false);
    }
  }, [scriptKind, category, keyword, page, pageSize, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const handleSave = async (payload: Partial<AdminDirectorScriptItem>, editingId?: string) => {
    if (editingId) {
      await updateAdminDirectorScript(editingId, payload);
      onFeedback({ type: 'ok', text: `分镜模板「${payload.title}」已更新。` });
    } else {
      await createAdminDirectorScript(payload);
      onFeedback({ type: 'ok', text: `分镜模板「${payload.title}」已创建。` });
    }
    await loadData();
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteAdminDirectorScript(id);
      onFeedback({ type: 'ok', text: '分镜模板已删除。' });
      await loadData();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '删除分镜模板失败') });
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center gap-1.5">
          {SCRIPT_KIND_OPTIONS.map((opt) => (
            <button
              key={opt.value}
              type="button"
              onClick={() => { setScriptKind(opt.value); setPage(1); }}
              className={`rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors ${
                scriptKind === opt.value
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <input
            value={category}
            onChange={(e) => { setCategory(e.target.value); setPage(1); }}
            placeholder="过滤分类..."
            className="studio-input w-32 rounded-xl px-3 py-1.5 text-xs"
          />
          <div className="relative">
            <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
            <input
              value={keyword}
              onChange={(e) => { setKeyword(e.target.value); setPage(1); }}
              placeholder="检索标题、分类或钩子策略..."
              className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs"
            />
          </div>
          {canManage && (
            <button
              type="button"
              onClick={() => { setEditing(null); setModalOpen(true); }}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Plus className="h-3.5 w-3.5" /><span>新建剧本模板</span>
            </button>
          )}
        </div>
      </div>

      <AdminPagination
        position="top"
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        pageSizeOptions={[12, 16, 24, 36, 50, 100]}
        onChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />

      {loading ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载导演分镜模板...</div>
      ) : items.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的导演分镜剧本。</div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-2">
          {items.map((script) => (
            <article key={script.id} className="studio-card flex flex-col justify-between rounded-2xl p-4">
              <div className="space-y-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="inline-flex items-center gap-1 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                      <Clapperboard className="h-3 w-3" />{script.script_kind || 'template'}
                    </span>
                    {script.category && (
                      <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">
                        {script.category}
                      </span>
                    )}
                    <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                      {script.aspect_ratio} · {script.h3_mode}
                    </span>
                  </div>
                  <span className="font-mono text-[11px] text-[var(--text-muted)]">
                    {script.total_duration_sec ?? '--'}s · {Array.isArray(script.segments) ? script.segments.length : 0} 镜
                  </span>
                </div>
                <h3 className="text-sm font-semibold text-[var(--text-primary)]">{script.title}</h3>
                {script.hook_strategy && (
                  <p className="line-clamp-2 rounded-lg bg-[var(--bg-elevated)] p-2 text-xs text-[var(--text-secondary)]">
                    钩子策略：{script.hook_strategy}
                  </p>
                )}
              </div>

              {canManage && (
                <div className="mt-3 flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
                  <button
                    type="button"
                    onClick={() => { setEditing(script); setModalOpen(true); }}
                    className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
                  >
                    <Edit3 className="h-3.5 w-3.5" /><span>编辑</span>
                  </button>
                  <InlineDeleteConfirm onConfirm={() => handleDelete(script.id)} label="删除" />
                </div>
              )}
            </article>
          ))}
        </div>
      )}

      <AdminPagination
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        pageSizeOptions={[12, 16, 24, 36, 50, 100]}
        onChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />
      <DirectorScriptModal open={modalOpen} editing={editing} onClose={() => setModalOpen(false)} onSubmit={handleSave} />
    </div>
  );
};
