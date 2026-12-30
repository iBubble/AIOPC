import React, { useMemo, useRef } from 'react';
import { ChevronLeft, ChevronRight } from 'lucide-react';

export interface PaginationBarProps {
  page: number;
  pageSize: number;
  total: number;
  loading?: boolean;
  pageSizeOptions?: number[];
  variant?: 'card' | 'inline';
  position?: 'top' | 'bottom';
  scrollToTopOnChange?: boolean;
  onPageChange: (nextPage: number) => void;
  onPageSizeChange?: (nextPageSize: number) => void;
}

const DEFAULT_PAGE_SIZE_OPTIONS = [12, 18, 24, 36, 50, 100];

/** 沿父级链路精准查找实际滚动容器（如 AppShell / AdminLayout 的 main）与窗口并平滑回到页首 */
function scrollToPageTop(anchorEl: HTMLElement | null): void {
  let scrolled = false;
  let cur: HTMLElement | null = anchorEl?.parentElement ?? null;
  while (cur) {
    const style = window.getComputedStyle(cur);
    const overflowY = style.overflowY;
    if (
      cur.scrollTop > 0 ||
      ((overflowY === 'auto' || overflowY === 'scroll' || overflowY === 'overlay') &&
        cur.scrollHeight > cur.clientHeight)
    ) {
      cur.scrollTo({ top: 0, behavior: 'smooth' });
      scrolled = true;
    }
    cur = cur.parentElement;
  }
  const mainEl = document.querySelector('main');
  if (mainEl && mainEl.scrollTop > 0) {
    mainEl.scrollTo({ top: 0, behavior: 'smooth' });
    scrolled = true;
  }
  if (!scrolled || window.scrollY > 0) {
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }
}

/** 全站通用分页栏：支持上下双分页展示、每页条数选择、下拉直达指定页与翻页自动回到页首 */
export const PaginationBar: React.FC<PaginationBarProps> = ({
  page,
  pageSize,
  total,
  loading = false,
  pageSizeOptions = DEFAULT_PAGE_SIZE_OPTIONS,
  variant = 'card',
  position = 'bottom',
  scrollToTopOnChange = true,
  onPageChange,
  onPageSizeChange,
}) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const totalPages = Math.max(1, Math.ceil(total / Math.max(1, pageSize)));
  const currentPage = Math.min(Math.max(1, page), totalPages);

  const normalizedSizeOptions = useMemo(() => {
    const merged = new Set<number>([...pageSizeOptions, pageSize].filter((n) => Number.isFinite(n) && n > 0));
    return Array.from(merged).sort((a, b) => a - b);
  }, [pageSizeOptions, pageSize]);

  const pageJumpOptions = useMemo(() => {
    if (totalPages <= 500) {
      return Array.from({ length: totalPages }, (_, idx) => idx + 1);
    }
    const set = new Set<number>();
    for (let i = 1; i <= 50; i++) set.add(i);
    for (let i = Math.max(1, currentPage - 50); i <= Math.min(totalPages, currentPage + 50); i++) set.add(i);
    for (let i = Math.max(1, totalPages - 49); i <= totalPages; i++) set.add(i);
    return Array.from(set).sort((a, b) => a - b);
  }, [totalPages, currentPage]);

  if (variant === 'card' && total <= 0) return null;

  const triggerScrollTop = () => {
    if (scrollToTopOnChange) {
      scrollToPageTop(containerRef.current);
    }
  };

  const handlePageChange = (nextPage: number) => {
    triggerScrollTop();
    onPageChange(nextPage);
  };

  const handlePageSizeChange = (nextSize: number) => {
    if (!onPageSizeChange) return;
    triggerScrollTop();
    onPageSizeChange(nextSize);
  };

  const borderCls = position === 'top' ? 'border-b' : 'border-t';
  const containerCls =
    variant === 'card'
      ? 'flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 py-2.5 text-xs text-[var(--text-secondary)]'
      : `flex flex-wrap items-center justify-between gap-3 ${borderCls} border-[var(--border-subtle)] px-4 py-3 text-xs text-[var(--text-secondary)]`;

  return (
    <div ref={containerRef} className={containerCls}>
      <div className="flex flex-wrap items-center gap-2.5">
        <span>
          共 <strong className="font-mono text-[var(--text-primary)]">{total}</strong> 条 · 第{' '}
          <strong className="font-mono text-[var(--text-primary)]">{currentPage}</strong> /{' '}
          <span className="font-mono">{totalPages}</span> 页
        </span>

        {onPageSizeChange && (
          <label className="inline-flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
            <span>每页</span>
            <select
              aria-label="选择每页显示条数"
              value={pageSize}
              disabled={loading}
              onChange={(e) => {
                const next = Number(e.target.value);
                if (Number.isFinite(next) && next > 0 && next !== pageSize) {
                  handlePageSizeChange(next);
                }
              }}
              className="studio-input rounded-lg px-2 py-1 font-mono text-xs text-[var(--text-primary)] disabled:opacity-50"
            >
              {normalizedSizeOptions.map((sz) => (
                <option key={sz} value={sz}>
                  {sz} 条
                </option>
              ))}
            </select>
          </label>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <label className="inline-flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
          <span>跳至</span>
          <select
            aria-label="下拉跳转到指定页"
            value={currentPage}
            disabled={loading || totalPages <= 1}
            onChange={(e) => {
              const target = Number(e.target.value);
              if (Number.isFinite(target) && target >= 1 && target <= totalPages && target !== currentPage) {
                handlePageChange(target);
              }
            }}
            className="studio-input rounded-lg px-2 py-1 font-mono text-xs text-[var(--text-primary)] disabled:cursor-not-allowed disabled:opacity-50"
          >
            {pageJumpOptions.map((pNum) => (
              <option key={pNum} value={pNum}>
                第 {pNum} 页
              </option>
            ))}
          </select>
        </label>

        <div className="flex items-center gap-1.5">
          <button
            type="button"
            disabled={loading || currentPage <= 1}
            onClick={() => handlePageChange(currentPage - 1)}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:cursor-not-allowed disabled:opacity-45 transition-colors"
          >
            <ChevronLeft className="h-3.5 w-3.5" />
            <span>上一页</span>
          </button>
          <button
            type="button"
            disabled={loading || currentPage >= totalPages}
            onClick={() => handlePageChange(currentPage + 1)}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:cursor-not-allowed disabled:opacity-45 transition-colors"
          >
            <span>下一页</span>
            <ChevronRight className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>
    </div>
  );
};
