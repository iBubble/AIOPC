import { useEffect, useRef } from 'react';

/**
 * 通用 Escape 键关闭 Hook，用于弹窗（Modal）、抽屉（Drawer）与下拉菜单
 */
export function useEscapeKey(active: boolean, onEscape: () => void): void {
  const cbRef = useRef(onEscape);
  cbRef.current = onEscape;

  useEffect(() => {
    if (!active) return undefined;
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape' && !ev.isComposing) {
        ev.stopPropagation();
        cbRef.current();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [active]);
}
