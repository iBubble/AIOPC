import React, { useLayoutEffect, useRef } from 'react';

export type SplitBreakpoint = 'lg' | 'xl';
export type SplitWorkspaceMode = 'viewport' | 'section';

interface SplitHeightOptions {
  mode: SplitWorkspaceMode;
  minHeight: number;
  maxSectionHeight: number;
}

/**
 * 动态测量分栏容器距主视口 `<main>` 顶部的真实偏移，
 * 写入 `--split-pane-h` 变量以在宽屏下精确撑满剩余高度并避免外层滚动穿透。
 */
export function useSplitWorkspaceHeight(
  ref: React.RefObject<HTMLDivElement | null>,
  { mode, minHeight, maxSectionHeight }: SplitHeightOptions,
): void {
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const mainEl = el.closest('main');
    if (!mainEl) return;

    let rafId = 0;
    let lastPx = -1;

    const measure = () => {
      rafId = 0;
      const target = ref.current;
      if (!target) return;
      const mainClientH = mainEl.clientHeight;
      if (mainClientH <= 0) return;

      let nextH: number;
      if (mode === 'section') {
        const available = Math.floor(mainClientH - 120);
        nextH = Math.min(maxSectionHeight, Math.max(minHeight, available));
      } else {
        const mainRect = mainEl.getBoundingClientRect();
        const elRect = target.getBoundingClientRect();
        const offsetTop = elRect.top - mainRect.top + mainEl.scrollTop;
        const padBottom = parseFloat(window.getComputedStyle(mainEl).paddingBottom) || 20;
        const available = Math.floor(mainClientH - offsetTop - padBottom - 2);
        nextH = Math.max(minHeight, available);
      }

      if (Math.abs(nextH - lastPx) >= 2) {
        lastPx = nextH;
        target.style.setProperty('--split-pane-h', `${nextH}px`);
      }
    };

    const scheduleMeasure = () => {
      if (rafId !== 0) return;
      rafId = window.requestAnimationFrame(measure);
    };

    measure();

    window.addEventListener('resize', scheduleMeasure);
    const resizeObs = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(scheduleMeasure) : null;
    resizeObs?.observe(mainEl);
    if (el.parentElement) resizeObs?.observe(el.parentElement);

    const mutObs =
      typeof MutationObserver !== 'undefined' && el.parentElement
        ? new MutationObserver(scheduleMeasure)
        : null;
    if (mutObs && el.parentElement) {
      mutObs.observe(el.parentElement, { childList: true });
    }

    return () => {
      if (rafId !== 0) window.cancelAnimationFrame(rafId);
      window.removeEventListener('resize', scheduleMeasure);
      resizeObs?.disconnect();
      mutObs?.disconnect();
    };
  }, [ref, mode, minHeight, maxSectionHeight]);
}

const GRID_BP_CLASS: Record<SplitBreakpoint, string> = {
  lg: 'lg:grid-cols-12',
  xl: 'xl:grid-cols-12',
};

const FLEX_BP_CLASS: Record<SplitBreakpoint, string> = {
  lg: 'lg:flex-row',
  xl: 'xl:flex-row',
};

const GAP_CLASS: Record<'4' | '5' | '6', string> = {
  '4': 'gap-4',
  '5': 'gap-5',
  '6': 'gap-6',
};

export interface SplitScrollGridProps {
  breakpoint?: SplitBreakpoint;
  mode?: SplitWorkspaceMode;
  gap?: '4' | '5' | '6';
  minHeight?: number;
  maxSectionHeight?: number;
  layout?: 'grid' | 'flex';
  className?: string;
  children: React.ReactNode;
}

/** 自适应视口高度的左右/多栏独立滚动容器 */
export const SplitScrollGrid: React.FC<SplitScrollGridProps> = ({
  breakpoint = 'lg',
  mode = 'viewport',
  gap = '5',
  minHeight = 480,
  maxSectionHeight = 640,
  layout = 'grid',
  className = '',
  children,
}) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  useSplitWorkspaceHeight(containerRef, { mode, minHeight, maxSectionHeight });

  const layoutCls =
    layout === 'flex'
      ? `flex flex-col ${GAP_CLASS[gap]} ${FLEX_BP_CLASS[breakpoint]}`
      : `grid grid-cols-1 ${GAP_CLASS[gap]} ${GRID_BP_CLASS[breakpoint]}`;

  return (
    <div
      ref={containerRef}
      data-split-workspace={mode}
      data-split-bp={breakpoint}
      className={`split-workspace ${layoutCls} ${className}`.trim()}
    >
      {children}
    </div>
  );
};

export interface SplitScrollPaneProps {
  as?: 'div' | 'section' | 'aside';
  innerScroll?: boolean;
  className?: string;
  children: React.ReactNode;
}

/** 独立滚动子栏；`innerScroll=true` 用于内部自带固定顶栏与滚动区的面板 */
export const SplitScrollPane: React.FC<SplitScrollPaneProps> = ({
  as: Tag = 'div',
  innerScroll = false,
  className = '',
  children,
}) => {
  const paneCls = innerScroll ? 'split-pane-fixed' : 'split-pane';
  return <Tag className={`min-w-0 ${paneCls} ${className}`.trim()}>{children}</Tag>;
};
