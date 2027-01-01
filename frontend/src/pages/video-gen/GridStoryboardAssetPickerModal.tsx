import React, { useCallback, useEffect, useRef, useState } from 'react';
import { FolderOpen, Grid3X3, Loader2, Search, Sparkles, X } from 'lucide-react';
import { extractPageTotal } from '@/components/common/assetPickerUtils';
import { api } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { appendAssetAuthToken, unwrapVideoList } from './helpers';

const GRID_PICKER_PAGE_SIZE = 36;

interface LibrarySheetCandidate {
  id: string;
  filename: string;
  url: string;
  thumbnail_url?: string;
  width?: number;
  height?: number;
  is_storyboard_sheet?: boolean;
  grid_count?: number;
  aspect_ratio?: string;
  title?: string;
  shots_count?: number;
  updated_at?: number;
}

interface GridStoryboardAssetPickerModalProps {
  open: boolean;
  onClose: () => void;
  onSelect: (assetId: string) => void;
}

/** 宫格工作台「导入素材库分镜」弹窗：支持已带分镜提示词的宫格整图与普通图片素材 */
export const GridStoryboardAssetPickerModal: React.FC<GridStoryboardAssetPickerModalProps> = ({ open, onClose, onSelect }) => {
  const [scope, setScope] = useState<'sheets' | 'all'>('sheets');
  const [keyword, setKeyword] = useState('');
  const [debouncedKeyword, setDebouncedKeyword] = useState('');
  const [items, setItems] = useState<LibrarySheetCandidate[]>([]);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const reqSeqRef = useRef(0);

  useEscapeKey(open, onClose);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedKeyword(keyword.trim()), 180);
    return () => window.clearTimeout(t);
  }, [keyword]);

  const loadList = useCallback(async (targetPage = 1, append = false, kw = debouncedKeyword) => {
    if (!open) return;
    const seq = ++reqSeqRef.current;
    if (append) setLoadingMore(true);
    else setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/images/grid-storyboard/library', {
        query: {
          include_all: scope === 'all' ? 1 : 0,
          q: kw || undefined,
          page: targetPage,
          page_size: GRID_PICKER_PAGE_SIZE,
        },
      });
      if (seq !== reqSeqRef.current) return;
      const list = unwrapVideoList<LibrarySheetCandidate>(res);
      const totalCount = extractPageTotal(res, list.length);
      setTotal(totalCount);
      setPage(targetPage);
      setItems((prev) => {
        if (!append) return list;
        const seen = new Set(prev.map((x) => x.id));
        return [...prev, ...list.filter((x) => !seen.has(x.id))];
      });
    } catch {
      if (seq === reqSeqRef.current && !append) {
        setItems([]);
        setTotal(0);
      }
    } finally {
      if (seq === reqSeqRef.current) {
        setLoading(false);
        setLoadingMore(false);
      }
    }
  }, [open, scope, debouncedKeyword]);

  useEffect(() => {
    void loadList(1, false, debouncedKeyword);
  }, [loadList]);

  const hasMore = items.length < total;

  if (!open) return null;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="导入素材库分镜"
      className="fixed inset-0 z-[80] flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card flex max-h-[85vh] w-full max-w-3xl flex-col overflow-hidden rounded-2xl shadow-[var(--shadow-popover)]"
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="flex items-center gap-2">
            <FolderOpen className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">
              导入素材库分镜（自动识别 6/9/18/25 宫格并调出分镜提示词）
            </h3>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-5 py-2.5">
          <div className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-0.5 text-xs">
            <button
              type="button"
              onClick={() => setScope('sheets')}
              className={`rounded-lg px-3 py-1 font-medium ${scope === 'sheets' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
            >
              宫格分镜整图（含提示词）
            </button>
            <button
              type="button"
              onClick={() => setScope('all')}
              className={`rounded-lg px-3 py-1 font-medium ${scope === 'all' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
            >
              全部图片素材库
            </button>
          </div>
          <div className="relative w-56">
            <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-[var(--text-muted)]" />
            <input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="搜索标题或文件名..."
              className="studio-input w-full rounded-xl py-1.5 pl-8 pr-2.5 text-xs"
            />
          </div>
        </div>

        <div
          onScroll={(e) => {
            if (!hasMore || loading || loadingMore) return;
            const el = e.currentTarget;
            if (el.scrollHeight - el.scrollTop - el.clientHeight <= 120) {
              void loadList(page + 1, true, debouncedKeyword);
            }
          }}
          className="flex-1 overflow-y-auto p-5"
        >
          {loading ? (
            <div className="flex items-center justify-center gap-2 py-16 text-xs text-[var(--text-muted)]">
              <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" /> 加载素材库分镜中...
            </div>
          ) : items.length === 0 ? (
            <div className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-14 text-center text-xs text-[var(--text-muted)]">
              {scope === 'sheets'
                ? '暂无已生成的宫格分镜整图；可切换右侧「全部图片素材库」选择本地上传图自动识别拆格。'
                : '暂无匹配的素材库图片。'}
            </div>
          ) : (
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
              {items.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => {
                    onSelect(item.id);
                    onClose();
                  }}
                  className="group overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2 text-left transition-colors hover:border-[var(--accent)]"
                >
                  <img
                    key={`${item.id}-${item.updated_at || 0}`}
                    src={appendAssetAuthToken(item.thumbnail_url || item.url)}
                    alt={item.title || item.filename}
                    className="aspect-video w-full rounded-lg bg-[var(--bg-surface)] object-cover"
                  />
                  <div className="mt-1.5 flex items-center justify-between gap-1">
                    <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{item.title || item.filename}</span>
                    {Boolean(item.grid_count) && (
                      <span className="inline-flex shrink-0 items-center gap-0.5 rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                        <Grid3X3 className="h-2.5 w-2.5" /> {item.grid_count}格
                      </span>
                    )}
                  </div>
                  <div className="mt-1 flex flex-wrap items-center justify-between gap-1 text-[10px] text-[var(--text-muted)]">
                    <span className="font-mono">{item.width && item.height ? `${item.width}×${item.height}` : item.aspect_ratio || '图片'}</span>
                    {Boolean(item.shots_count) && (
                      <span className="inline-flex items-center gap-0.5 rounded bg-[var(--status-ok-soft)] px-1.5 py-0.5 text-[var(--status-ok)]">
                        <Sparkles className="h-2.5 w-2.5" /> 含 {item.shots_count} 镜提示词
                      </span>
                    )}
                  </div>
                </button>
              ))}
              <div className="col-span-full flex items-center justify-center py-2 text-[11px] text-[var(--text-muted)]">
                {loadingMore ? (
                  <span className="inline-flex items-center gap-1.5">
                    <Loader2 className="h-3.5 w-3.5 animate-spin text-[var(--accent)]" /> 正在加载更多...
                  </span>
                ) : hasMore ? (
                  <button
                    type="button"
                    onClick={() => void loadList(page + 1, true, debouncedKeyword)}
                    className="rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1 text-xs font-medium text-[var(--accent)] hover:opacity-90"
                  >
                    加载更多（已显示 {items.length} / 共 {total} 项）
                  </button>
                ) : (
                  <span>已显示全部 {total || items.length} 项</span>
                )}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
