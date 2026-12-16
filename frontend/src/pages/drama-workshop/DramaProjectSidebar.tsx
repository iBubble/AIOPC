import React, { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Download, ExternalLink, Film, History, Link2, RefreshCw, Search } from 'lucide-react';
import { downloadDramaProjectJson } from './api';
import type { DramaProjectDetail } from './types';

interface DramaProjectSidebarProps {
  projects: DramaProjectDetail[];
  selectedId: string;
  loadingDetail: boolean;
  fallbackMode: boolean;
  onSelect: (project: DramaProjectDetail) => void;
  onRefresh: () => void;
}

/**
 * 历史短剧拆解工程列表侧栏：支持点击还原详情、导出 JSON 与一键跳转历史项目归档
 */
export const DramaProjectSidebar: React.FC<DramaProjectSidebarProps> = ({
  projects,
  selectedId,
  loadingDetail,
  fallbackMode,
  onSelect,
  onRefresh,
}) => {
  const navigate = useNavigate();
  const [keyword, setKeyword] = useState('');

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    if (!q) return projects;
    return projects.filter((p) => `${p.title} ${p.id}`.toLowerCase().includes(q));
  }, [keyword, projects]);

  return (
    <aside className="studio-card rounded-2xl p-4 space-y-3">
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

      {fallbackMode && (
        <div className="rounded-lg bg-[var(--bg-elevated)] px-2.5 py-1.5 text-[11px] text-[var(--text-muted)]">
          当前展示内置演示拆解档案（服务端上线后自动同步）
        </div>
      )}

      <div className="space-y-2 max-h-[540px] overflow-y-auto pr-0.5">
        {filtered.map((item) => {
          const active = item.id === selectedId;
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
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    downloadDramaProjectJson(item);
                  }}
                  className="shrink-0 rounded-md p-1 text-[var(--text-muted)] hover:bg-[var(--bg-surface)] hover:text-[var(--accent)]"
                  title="导出完整 JSON"
                >
                  <Download className="h-3.5 w-3.5" />
                </button>
              </div>
              <div className="mt-2 flex flex-wrap items-center gap-2 font-mono text-[10px] text-[var(--text-muted)]">
                <span className="inline-flex items-center gap-1">
                  {item.input_type === 'video_url' ? <Link2 className="h-3 w-3" /> : <Film className="h-3 w-3" />}
                  {item.input_type === 'video_url' ? '链接' : '本地'}
                </span>
                <span>· {item.target_segment_sec}s/段</span>
                <span>· {item.storyboard.length} 镜</span>
              </div>
              <div className="mt-1 font-mono text-[10px] text-[var(--text-muted)]">{item.created_at}</div>
            </div>
          );
        })}
      </div>

      {loadingDetail && (
        <div className="text-center text-[11px] text-[var(--accent)]">正在还原短剧拆解详情...</div>
      )}
    </aside>
  );
};
