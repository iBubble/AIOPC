import React, { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Download, ExternalLink, Film, History, Link2, RefreshCw, Search, Trash2 } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import type { DramaProjectDetail } from './types';

interface DramaProjectSidebarProps {
  projects: DramaProjectDetail[];
  selectedId: string;
  loadingDetail: boolean;
  onSelect: (project: DramaProjectDetail) => void;
  onExport: (project: DramaProjectDetail) => void;
  onDelete: (id: string) => Promise<void>;
  onRefresh: () => void;
}

const STATUS_TAG: Record<DramaProjectDetail['status'], { label: string; cls: string }> = {
  queued: { label: '排队中', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  running: { label: '拆解中', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  completed: { label: '已完成', cls: 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' },
  failed: { label: '失败', cls: 'bg-[var(--status-err-soft)] text-[var(--status-err)]' },
};

/**
 * 历史短剧拆解工程列表侧栏：支持点击还原详情、导出完整 JSON、安全删除与跳转历史项目归档
 */
export const DramaProjectSidebar: React.FC<DramaProjectSidebarProps> = ({
  projects,
  selectedId,
  loadingDetail,
  onSelect,
  onExport,
  onDelete,
  onRefresh,
}) => {
  const navigate = useNavigate();
  const [keyword, setKeyword] = useState('');
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    if (!q) return projects;
    return projects.filter((p) => `${p.title} ${p.id}`.toLowerCase().includes(q));
  }, [keyword, projects]);

  return (
    <aside className="studio-card space-y-3 rounded-2xl p-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
          <History className="h-4 w-4 text-[var(--accent)]" />
          <span>历史拆解档案（{projects.length}）</span>
        </div>
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={onRefresh}
            className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            title="刷新历史拆解列表"
          >
            <RefreshCw className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => navigate('/history-projects')}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
          >
            <span>历史中心</span>
            <ExternalLink className="h-3 w-3" />
          </button>
        </div>
      </div>

      <div className="relative">
        <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
        <input
          type="text"
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          placeholder="搜索历史短剧工程..."
          className="studio-input w-full rounded-xl py-1.5 pl-8 pr-3 text-xs"
        />
      </div>

      {filtered.length === 0 ? (
        <div className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-input)] px-3 py-8 text-center text-xs text-[var(--text-muted)]">
          暂无短剧拆解记录
        </div>
      ) : (
        <div className="max-h-[540px] space-y-2 overflow-y-auto pr-0.5">
          {filtered.map((item) => {
            const active = item.id === selectedId;
            const st = STATUS_TAG[item.status] ?? STATUS_TAG.completed;
            const shotCount = item.shot_count ?? item.storyboard.length;
            return (
              <div
                key={item.id}
                onClick={() => onSelect(item)}
                className={`cursor-pointer rounded-xl border p-3 transition-colors ${
                  active
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                }`}
              >
                <div className="flex items-start justify-between gap-2">
                  <h4 className="line-clamp-2 text-xs font-semibold text-[var(--text-primary)]">{item.title}</h4>
                  <div className="flex shrink-0 items-center gap-1">
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        onExport(item);
                      }}
                      className="rounded-md p-1 text-[var(--text-muted)] hover:bg-[var(--bg-surface)] hover:text-[var(--accent)]"
                      title="导出完整 JSON"
                    >
                      <Download className="h-3.5 w-3.5" />
                    </button>
                    {confirmId !== item.id && (
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          setConfirmId(item.id);
                        }}
                        className="rounded-md p-1 text-[var(--text-muted)] hover:bg-[var(--bg-surface)] hover:text-[var(--status-err)]"
                        title="删除短剧拆解工程"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>
                </div>
                <div className="mt-2 flex flex-wrap items-center gap-1.5 font-mono text-[10px] text-[var(--text-muted)]">
                  <span className={`rounded px-1.5 py-0.5 font-sans font-medium ${st.cls}`}>{st.label}</span>
                  <span className="inline-flex items-center gap-0.5">
                    {item.input_type === 'video_url' ? <Link2 className="h-3 w-3" /> : <Film className="h-3 w-3" />}
                    {item.input_type === 'video_url' ? '链接' : '本地'}
                  </span>
                  <span>· {item.target_segment_sec}s/段</span>
                  <span>· {shotCount} 镜</span>
                </div>
                <div className="mt-1 font-mono text-[10px] text-[var(--text-muted)]">{item.created_at}</div>
                <GenerationTimingBar
                  startedAt={item.started_at}
                  finishedAt={item.finished_at}
                  activeDurationMs={item.active_duration_ms}
                  generationDurationMs={item.generation_duration_ms}
                  status={item.status}
                  variant="compact"
                />
                {confirmId === item.id && (
                  <div
                    onClick={(e) => e.stopPropagation()}
                    className="mt-2 flex items-center justify-end gap-1.5 border-t border-[var(--border-subtle)] pt-2"
                  >
                    <button
                      type="button"
                      disabled={deletingId === item.id}
                      onClick={async () => {
                        setDeletingId(item.id);
                        try {
                          await onDelete(item.id);
                        } finally {
                          setDeletingId(null);
                          setConfirmId(null);
                        }
                      }}
                      className="rounded-md bg-[var(--status-err)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                    >
                      {deletingId === item.id ? '删除中...' : '确认删除'}
                    </button>
                    <button
                      type="button"
                      onClick={() => setConfirmId(null)}
                      className="rounded-md border border-[var(--border-subtle)] px-2 py-0.5 text-[10px] text-[var(--text-secondary)]"
                    >
                      取消
                    </button>
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      {loadingDetail && (
        <div className="text-center text-[11px] text-[var(--accent)]">正在还原短剧拆解详情...</div>
      )}
    </aside>
  );
};
