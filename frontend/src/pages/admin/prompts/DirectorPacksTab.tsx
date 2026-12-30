import React, { useCallback, useEffect, useState } from 'react';
import { ChevronDown, ChevronUp, Edit3, Globe, Layers, Search, User } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import type { AdminDirectorPackItem } from '@/types/adminResources';
import { deleteAdminDirectorPack, listAdminDirectorPacks, updateAdminDirectorPack } from '../api/promptsApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage, formatDateTime } from '../shared/formatUtils';
import { PackEditModal } from './PackEditModal';

interface DirectorPacksTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

/** Tab 2：全站全局导演包与工作空间导演包治理 */
export const DirectorPacksTab: React.FC<DirectorPacksTabProps> = ({ canManage, onFeedback }) => {
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(16);
  const [items, setItems] = useState<AdminDirectorPackItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [editing, setEditing] = useState<AdminDirectorPackItem | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAdminDirectorPacks({ q: keyword, page, page_size: pageSize });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载导演包失败') });
    } finally {
      setLoading(false);
    }
  }, [keyword, page, pageSize, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const handleUpdate = async (
    id: string,
    payload: Omit<Partial<AdminDirectorPackItem>, 'workspace_id'> & { workspace_id?: string | null },
  ) => {
    await updateAdminDirectorPack(id, payload);
    onFeedback({ type: 'ok', text: `导演包「${payload.name}」已更新。` });
    await loadData();
  };

  const handleDelete = async (id: string) => {
    try {
      await deleteAdminDirectorPack(id);
      onFeedback({ type: 'ok', text: '导演包已删除。' });
      await loadData();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '删除导演包失败') });
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="text-xs text-[var(--text-secondary)]">
          统一检索全站工作空间导演包与公共示范导演包，支持展开分段提示词明细与归属切换。
        </div>
        <div className="relative">
          <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
          <input
            value={keyword}
            onChange={(e) => { setKeyword(e.target.value); setPage(1); }}
            placeholder="搜索导演包名称、描述或分段..."
            className="studio-input w-64 rounded-xl py-1.5 pr-3 pl-8 text-xs"
          />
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
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载导演包列表...</div>
      ) : items.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的导演包记录。</div>
      ) : (
        <div className="space-y-3">
          {items.map((pack) => {
            const isPub = Boolean(pack.is_public || pack.is_builtin || !pack.workspace_id);
            const expanded = expandedId === pack.id;
            const segs = Array.isArray(pack.segments) ? pack.segments : [];
            return (
              <article key={pack.id} className="studio-card rounded-2xl p-4">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 flex-1 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span
                        className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium ${
                          isPub
                            ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                            : 'bg-[var(--accent-soft)] text-[var(--accent)]'
                        }`}
                      >
                        {isPub ? <Globe className="h-3 w-3" /> : <User className="h-3 w-3" />}
                        {isPub ? '公共示范包' : `工作空间：${pack.workspace_id}`}
                      </span>
                      <span className="inline-flex items-center gap-1 rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                        <Layers className="h-3 w-3 text-[var(--accent)]" />{pack.workflow_id}
                      </span>
                      <span className="font-mono text-[11px] text-[var(--text-muted)]">{segs.length} 段分镜</span>
                    </div>
                    <h3 className="text-sm font-semibold text-[var(--text-primary)]">{pack.name}</h3>
                    {pack.description && <p className="text-xs text-[var(--text-secondary)]">{pack.description}</p>}
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      onClick={() => setExpandedId(expanded ? null : pack.id)}
                      className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
                    >
                      <span>{expanded ? '收起分段' : '查看分段明细'}</span>
                      {expanded ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
                    </button>
                    {canManage && (
                      <>
                        <button
                          type="button"
                          onClick={() => setEditing(pack)}
                          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
                        >
                          <Edit3 className="h-3.5 w-3.5" /><span>编辑</span>
                        </button>
                        <InlineDeleteConfirm onConfirm={() => handleDelete(pack.id)} label="删除" />
                      </>
                    )}
                  </div>
                </div>

                {expanded && (
                  <div className="mt-3 space-y-2 border-t border-[var(--border-subtle)] pt-3">
                    <div className="flex flex-wrap justify-between gap-2 text-[11px] text-[var(--text-muted)]">
                      <span className="font-mono">ID: {pack.id}</span>
                      <span>更新时间：{formatDateTime(pack.updated_at || pack.created_at)}</span>
                    </div>
                    {segs.length === 0 ? (
                      <div className="rounded-lg bg-[var(--bg-elevated)] p-3 text-xs text-[var(--text-muted)]">暂无分段内容。</div>
                    ) : (
                      <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
                        {segs.map((seg, idx) => (
                          <div key={idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
                            <div className="flex items-center justify-between font-mono text-[10px] text-[var(--accent)]">
                              <span>分段 #{seg.index ?? idx + 1}</span>
                              <span>{seg.duration_sec}s {seg.camera ? `· ${seg.camera}` : ''}</span>
                            </div>
                            <p className="mt-1 whitespace-pre-wrap text-[var(--text-primary)]">{seg.prompt}</p>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </article>
            );
          })}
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
      <PackEditModal pack={editing} onClose={() => setEditing(null)} onSubmit={handleUpdate} />
    </div>
  );
};
